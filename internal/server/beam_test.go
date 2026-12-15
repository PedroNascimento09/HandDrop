package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/discovery"
)

type beamStateView struct {
	OK     bool `json:"ok"`
	Offers []struct {
		ID       string `json:"id"`
		FromName string `json:"fromName"`
		State    string `json:"state"`
		Count    int    `json:"count"`
	} `json:"offers"`
	Outbound []struct {
		ID    string `json:"id"`
		Peer  string `json:"peerName"`
		State string `json:"state"`
		Error string `json:"error"`
	} `json:"outbound"`
}

func beamState(t *testing.T, h *harness) beamStateView {
	t.Helper()
	rec := h.local(http.MethodGet, "/api/beam", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("beam state: %d %s", rec.Code, rec.Body.String())
	}
	var view beamStateView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("beam state decode: %v", err)
	}
	return view
}

func waitFor(t *testing.T, what string, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func createDrop(t *testing.T, h *harness, name string, body []byte) string {
	t.Helper()
	form, contentType := multipartPhoto(t, name, body)
	rec := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("drop id missing: %s", rec.Body.String())
	}
	return created.ID
}

func startBeam(t *testing.T, sender *harness, dropID string, receiver *harness) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"dropId": dropID, "peerId": receiver.server.BeamID()})
	rec := sender.local(http.MethodPost, "/api/beam", body, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beam send: %d %s", rec.Code, rec.Body.String())
	}
	return dropID
}

func outboundState(t *testing.T, h *harness, id string) (string, string) {
	view := beamState(t, h)
	for _, item := range view.Outbound {
		if item.ID == id {
			return item.State, item.Error
		}
	}
	return "", ""
}

// TestBeamNeedsOneAcceptThenNeverAgain covers the whole PC-to-PC path: a
// first offer waits for Accept and pairs the sender, the bytes land byte for
// byte, and the next batch from the same PC is accepted with no click.
func TestBeamNeedsOneAcceptThenNeverAgain(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()

	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true, Port: 8778,
	}})

	first := []byte("first-batch-original-bytes")
	dropID := createDrop(t, sender, "primeira foto.png", first)
	startBeam(t, sender, dropID, receiver)

	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		view := beamState(t, receiver)
		return len(view.Offers) == 1 && view.Offers[0].State == "pending"
	})
	offer := beamState(t, receiver).Offers[0]
	if offer.FromName != "Test PC" || offer.Count != 1 {
		t.Fatalf("unexpected offer: %+v", offer)
	}

	// Nothing can upload before the receiver accepts.
	denied, _ := http.NewRequest(http.MethodPost, receiverHTTP.URL+"/api/beam/offer/"+offer.ID+"/files", nil)
	resp, err := http.DefaultClient.Do(denied)
	if err != nil {
		t.Fatalf("pre-accept upload: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("upload before accept = %d, want 403", resp.StatusCode)
	}

	rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}

	waitFor(t, "the first delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})
	saved := filepath.Join(receiver.store.Root(), "primeira-foto.png")
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("saved file: %v", err)
	}
	if string(got) != string(first) {
		t.Fatalf("saved bytes changed: %q", got)
	}
	if view := beamState(t, receiver); len(view.Offers) != 0 {
		t.Fatalf("finished offer still open: %+v", view.Offers)
	}
	if !sender.server.beam.Knows(receiver.server.BeamID()) {
		t.Fatal("sender did not remember the receiver pairing")
	}

	// Second batch: no Accept on the receiver.
	second := []byte("second-batch-without-a-click")
	nextDrop := createDrop(t, sender, "segunda.png", second)
	startBeam(t, sender, nextDrop, receiver)
	waitFor(t, "the paired delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, nextDrop)
		return state == "done"
	})
	got, err = os.ReadFile(filepath.Join(receiver.store.Root(), "segunda.png"))
	if err != nil {
		t.Fatalf("second file: %v", err)
	}
	if string(got) != string(second) {
		t.Fatalf("second bytes changed: %q", got)
	}
}

// TestBeamUsesTheReceiverZipChoice checks that "One ZIP file" in the
// receiver's Settings turns a PC batch into an archive, built on the PC.
func TestBeamUsesTheReceiverZipChoice(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	settings, _ := json.Marshal(map[string]any{"receive_zip": true})
	if rec := receiver.local(http.MethodPost, "/api/settings", settings, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusOK {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}

	body := []byte("bytes-for-the-archive")
	dropID := createDrop(t, sender, "arquivo.txt", body)
	startBeam(t, sender, dropID, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d", rec.Code)
	}
	waitFor(t, "the zipped delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})

	entries, err := os.ReadDir(receiver.store.Root())
	if err != nil {
		t.Fatal(err)
	}
	var archive string
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".zip" {
			archive = filepath.Join(receiver.store.Root(), entry.Name())
		}
	}
	if archive == "" {
		t.Fatalf("no archive in %v", entries)
	}
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if len(reader.File) != 1 || reader.File[0].Name != "arquivo.txt" {
		t.Fatalf("unexpected archive entries: %+v", reader.File)
	}
	rc, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if string(data) != string(body) {
		t.Fatalf("archived bytes changed: %q", data)
	}
}

// TestBeamKeepsFolderShapeAndSummary sends a folder batch with relative paths
// and checks that the receiver rebuilds the tree and that the sender's drop
// summary counts the content by kind.
func TestBeamKeepsFolderShapeAndSummary(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	files := []struct {
		name, rel string
		data      []byte
	}{
		{"foto.png", "Trip/foto.png", pngBytes},
		{"outra.png", "Trip/day2/outra.png", pngBytes},
	}
	for _, item := range files {
		if item.rel != "" {
			if err := form.WriteField("path", item.rel); err != nil {
				t.Fatal(err)
			}
		}
		part, err := form.CreateFormFile("file", item.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	rec := sender.local(http.MethodPost, "/api/drop", body.Bytes(), map[string]string{"Content-Type": form.FormDataContentType()})
	if rec.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("drop id missing: %s", rec.Body.String())
	}

	startBeam(t, sender, created.ID, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the folder delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, created.ID)
		return state == "done"
	})

	for _, item := range files {
		saved := filepath.Join(receiver.store.Root(), filepath.FromSlash(item.rel))
		got, err := os.ReadFile(saved)
		if err != nil {
			_ = filepath.Walk(receiver.store.Root(), func(path string, info os.FileInfo, walkErr error) error {
				t.Logf("receiver tree: %s (%v)", path, walkErr)
				return nil
			})
			t.Fatalf("saved %s: %v", item.rel, err)
		}
		if !bytes.Equal(got, item.data) {
			t.Fatalf("%s bytes changed", item.rel)
		}
	}

	status := sender.local(http.MethodGet, "/api/drop/"+created.ID+"/status", nil, nil)
	var view struct {
		Summary struct {
			Photos  int    `json:"photos"`
			Folders int    `json:"folders"`
			Folder  string `json:"folder"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(status.Body.Bytes(), &view); err != nil {
		t.Fatalf("status decode: %v (%s)", err, status.Body.String())
	}
	if view.Summary.Photos != 2 || view.Summary.Folders != 1 || view.Summary.Folder != "Trip" {
		t.Fatalf("unexpected summary: %+v", view.Summary)
	}
}

// TestBeamSendsOneDropToSeveralPCs sends the same drop to two PCs in one
// action. Each receiver gets its own offer and accept, both land the same
// original bytes, and one job finishing does not stop the other.
func TestBeamSendsOneDropToSeveralPCs(t *testing.T) {
	sender := newHarness(t)
	first := newHarness(t)
	second := newHarness(t)
	firstHTTP := httptest.NewServer(first.server.Handler())
	defer firstHTTP.Close()
	secondHTTP := httptest.NewServer(second.server.Handler())
	defer secondHTTP.Close()
	sender.server.SetPeers([]discovery.Service{
		{Name: "First PC", URL: firstHTTP.URL, ID: first.server.BeamID(), Beam: true},
		{Name: "Second PC", URL: secondHTTP.URL, ID: second.server.BeamID(), Beam: true},
	})

	body := []byte("same-original-bytes-to-both-pcs")
	dropID := createDrop(t, sender, "partilha.png", body)
	request, _ := json.Marshal(map[string]any{
		"dropId":  dropID,
		"peerIds": []string{first.server.BeamID(), second.server.BeamID()},
	})
	rec := sender.local(http.MethodPost, "/api/beam", request, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("multi beam send: %d %s", rec.Code, rec.Body.String())
	}

	for name, receiver := range map[string]*harness{"First PC": first, "Second PC": second} {
		waitFor(t, "pending offer on "+name, 5*time.Second, func() bool {
			return len(beamState(t, receiver).Offers) == 1
		})
		offer := beamState(t, receiver).Offers[0]
		if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
			t.Fatalf("accept on %s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	waitFor(t, "both deliveries", 10*time.Second, func() bool {
		done := 0
		for _, job := range beamState(t, sender).Outbound {
			if job.State == "done" {
				done++
			}
		}
		return done == 2
	})
	for name, receiver := range map[string]*harness{"First PC": first, "Second PC": second} {
		got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "partilha.png"))
		if err != nil {
			t.Fatalf("%s saved file: %v", name, err)
		}
		if !bytes.Equal(got, body) {
			t.Fatalf("%s bytes changed: %q", name, got)
		}
	}
}

// TestPeersExposeAddressAndDropDuplicates makes the chooser able to tell two
// PCs apart: each peer carries its address, and one PC that answers on two
// interfaces is listed once.
func TestPeersExposeAddressAndDropDuplicates(t *testing.T) {
	h := newHarness(t)
	h.server.SetPeers([]discovery.Service{
		{Name: "Studio", URL: "http://192.168.1.20:8778", ID: "peer-a", Beam: true, IP: "192.168.1.20"},
		{Name: "Studio", URL: "http://10.0.0.2:8778", ID: "peer-a", Beam: true, IP: "10.0.0.2"},
		{Name: "Other", URL: "http://192.168.1.21:8778", ID: "peer-b", Beam: true},
	})
	rec := h.local(http.MethodGet, "/api/peers", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("peers: %d %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Peers []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			IP   string `json:"ip"`
		} `json:"peers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Peers) != 2 {
		t.Fatalf("want two listed PCs, got %+v", view.Peers)
	}
	addresses := map[string]string{}
	for _, peer := range view.Peers {
		addresses[peer.ID] = peer.IP
	}
	if addresses["peer-a"] != "192.168.1.20" || addresses["peer-b"] != "192.168.1.21" {
		t.Fatalf("unexpected addresses: %+v", addresses)
	}
}

// TestBeamRefusedNeverSaves makes sure a Refuse click ends the offer and
// leaves the receiver folder untouched.
func TestBeamRefusedNeverSaves(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	dropID := createDrop(t, sender, "nao.png", pngBytes)
	startBeam(t, sender, dropID, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/refuse", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("refuse: %d", rec.Code)
	}
	waitFor(t, "the refusal", 5*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "refused"
	})
	entries, _ := os.ReadDir(receiver.store.Root())
	if len(entries) != 0 {
		t.Fatalf("refused batch saved files: %v", entries)
	}
}
