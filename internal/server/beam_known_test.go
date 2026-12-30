package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/drops"
)

// TestBeamRemembersPairedPCsOfflineAndForgetsThem checks that a paired PC
// stays listed when discovery cannot see it, that a send falls back to its
// last known address, and that Forget removes the pairing on both sides.
func TestBeamRemembersPairedPCsOfflineAndForgetsThem(t *testing.T) {
	h := newHarness(t)
	if err := h.server.beam.Remember("pc-far", "Ana PC", "http://192.168.1.50:8778", "token-1"); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if _, err := h.server.beam.Issue("pc-far", "Ana PC"); err != nil {
		t.Fatalf("issue: %v", err)
	}
	h.server.SetPeers(nil)

	peers := h.server.peersPayload()
	if len(peers) != 1 {
		t.Fatalf("peers = %v, want the paired PC alone", peers)
	}
	if peers[0]["id"] != "pc-far" || peers[0]["paired"] != true || peers[0]["offline"] != true {
		t.Fatalf("offline paired peer = %v", peers[0])
	}
	if peers[0]["url"] != "http://192.168.1.50:8778" {
		t.Fatalf("url = %v, want the remembered address", peers[0]["url"])
	}
	peer, ok := h.server.findPeer("pc-far")
	if !ok || peer.URL != "http://192.168.1.50:8778" {
		t.Fatalf("findPeer fallback = %+v, %v", peer, ok)
	}

	// A discovered PC replaces the remembered entry instead of duplicating it.
	h.server.SetPeers([]discovery.Service{{ID: "pc-far", Name: "Ana PC", IP: "192.168.1.77", Port: 8778, Beam: true}})
	peers = h.server.peersPayload()
	if len(peers) != 1 {
		t.Fatalf("peers = %v, want one entry when discovery sees the PC again", peers)
	}
	if peers[0]["url"] != "http://192.168.1.77:8778" {
		t.Fatalf("url = %v, want the live address", peers[0]["url"])
	}
	if _, offline := peers[0]["offline"]; offline {
		t.Fatalf("a discovered PC must not be marked offline: %v", peers[0])
	}

	h.server.SetPeers(nil)
	body, _ := json.Marshal(map[string]string{"peerId": "pc-far"})
	headers := map[string]string{"Content-Type": "application/json"}
	rec := h.local(http.MethodPost, "/api/beam/forget", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("forget: %d %s", rec.Code, rec.Body.String())
	}
	if h.server.beam.Knows("pc-far") || h.server.beam.HasDevice("pc-far") {
		t.Fatal("forget must remove both sides of the pairing")
	}
	if len(h.server.peersPayload()) != 0 {
		t.Fatalf("peers after forget = %v, want none", h.server.peersPayload())
	}

	rec = h.local(http.MethodPost, "/api/beam/forget", body, headers)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second forget: %d, want 404", rec.Code)
	}
}

// TestBeamHealsAStalePairing covers the other PC forgetting this PC: a fresh
// install, a reset beam.json or the Forget button. The sender must drop its
// stale token and offer again, so the receiver shows one Accept and the pair
// works from then on, instead of every send failing with a pairing error.
func TestBeamHealsAStalePairing(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	first := createDrop(t, sender, "primeira.png", []byte("first-batch"))
	startBeam(t, sender, first, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the paired delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, first)
		return state == "done"
	})
	if !sender.server.beam.Knows(receiver.server.BeamID()) {
		t.Fatal("sender did not remember the pair")
	}

	// The receiving PC forgets the sender, like a reinstall would.
	receiver.server.beam.Forget(sender.server.BeamID())

	second := createDrop(t, sender, "segunda.png", []byte("second-batch"))
	startBeam(t, sender, second, receiver)
	waitFor(t, "the offer after the pairing was lost", 8*time.Second, func() bool {
		view := beamState(t, receiver)
		return len(view.Offers) == 1 && view.Offers[0].State == "pending"
	})
	offer = beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept after re-pair: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the healed delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, second)
		return state == "done"
	})
	got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "segunda.png"))
	if err != nil || string(got) != "second-batch" {
		t.Fatalf("second batch = %q, %v", got, err)
	}
	if !sender.server.beam.Knows(receiver.server.BeamID()) {
		t.Fatal("the repaired pair was not remembered")
	}
}

// TestBeamKeepsThePairAtANewAddress checks that a pairing belongs to the two
// PCs, not to the address they met on: a PC that moved to a new DHCP lease is
// still accepted with no click, and its new address is remembered.
func TestBeamKeepsThePairAtANewAddress(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	token, err := receiver.server.beam.Issue(sender.server.BeamID(), "Test PC")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := sender.server.beam.Remember(receiver.server.BeamID(), "Receiver PC", "http://192.0.2.10:8778", token); err != nil {
		t.Fatalf("remember: %v", err)
	}
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	dropID := createDrop(t, sender, "novo-endereco.png", []byte("same-pair-new-address"))
	startBeam(t, sender, dropID, receiver)
	waitFor(t, "the paired delivery at the new address", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})
	if view := beamState(t, receiver); len(view.Offers) != 0 {
		t.Fatalf("a paired PC asked for Accept at its new address: %+v", view.Offers)
	}
	got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "novo-endereco.png"))
	if err != nil || string(got) != "same-pair-new-address" {
		t.Fatalf("saved bytes = %q, %v", got, err)
	}
	known, ok := sender.server.beam.Known(receiver.server.BeamID())
	if !ok || known.URL != receiverHTTP.URL {
		t.Fatalf("remembered address = %q, want %q", known.URL, receiverHTTP.URL)
	}
}

// TestBeamCarriesEmptyFiles checks that a zero-byte file (an empty note, a
// marker) no longer fails the whole batch on the receiving PC.
func TestBeamCarriesEmptyFiles(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	// The phone drop endpoint refuses an empty file, but a batch built by the
	// rest of the app (a text note, a CLI drop) can still carry one. Build the
	// drop the way the server holds it so Beam is tested on its own.
	dir := t.TempDir()
	emptyPath := filepath.Join(dir, "vazio.txt")
	photoPath := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(photoPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	drop := sender.server.drops.Add("drop-vazio", []drops.File{
		{ID: "1", Name: "vazio.txt", Path: emptyPath, Size: 0, Type: "text/plain"},
		{ID: "2", Name: "foto.png", Path: photoPath, Size: int64(len(pngBytes)), Type: "image/png"},
	})

	startBeam(t, sender, drop.ID, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the delivery with an empty file", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, drop.ID)
		return state == "done"
	})
	empty, err := os.ReadFile(filepath.Join(receiver.store.Root(), "vazio.txt"))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty file = %q, %v", empty, err)
	}
	got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "foto.png"))
	if err != nil || !bytes.Equal(got, pngBytes) {
		t.Fatalf("photo beside the empty file changed: %v", err)
	}
}

// TestBeamSameDropToTwoPCsKeepsBothJobs sends one drop first to one PC and,
// while that PC still waits for Accept, to a second PC. Both jobs must stay
// listed and both must finish; the second send used to replace the first.
func TestBeamSameDropToTwoPCsKeepsBothJobs(t *testing.T) {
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

	dropID := createDrop(t, sender, "mesmo-lote.png", []byte("same-batch-both-pcs"))
	headers := map[string]string{"Content-Type": "application/json"}
	for _, receiver := range []*harness{first, second} {
		body, _ := json.Marshal(map[string]string{"dropId": dropID, "peerId": receiver.server.BeamID()})
		if rec := sender.local(http.MethodPost, "/api/beam", body, headers); rec.Code != http.StatusOK {
			t.Fatalf("beam send: %d %s", rec.Code, rec.Body.String())
		}
		waitFor(t, "the pending offer", 5*time.Second, func() bool {
			return len(beamState(t, receiver).Offers) == 1
		})
	}
	if jobs := len(beamState(t, sender).Outbound); jobs != 2 {
		t.Fatalf("outbound jobs = %d, want 2: %+v", jobs, beamState(t, sender).Outbound)
	}
	for _, receiver := range []*harness{first, second} {
		offer := beamState(t, receiver).Offers[0]
		if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
			t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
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
		got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "mesmo-lote.png"))
		if err != nil || !bytes.Equal(got, []byte("same-batch-both-pcs")) {
			t.Fatalf("%s file = %q, %v", name, got, err)
		}
	}
}

// TestBeamAddsAPCByAddressWhenDiscoveryIsOff covers the manual way in: the
// address is probed, listed, usable for a send, and forgotten like any pair.
// Bad input and a service that is not HandDrop are refused in plain words.
func TestBeamAddsAPCByAddressWhenDiscoveryIsOff(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	sender.server.SetPeers(nil)
	headers := map[string]string{"Content-Type": "application/json"}

	address := strings.TrimPrefix(receiverHTTP.URL, "http://")
	body, _ := json.Marshal(map[string]string{"address": address})
	rec := sender.local(http.MethodPost, "/api/peers/add", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("add peer: %d %s", rec.Code, rec.Body.String())
	}
	peers := sender.server.peersPayload()
	if len(peers) != 1 || peers[0]["id"] != receiver.server.BeamID() || peers[0]["manual"] != true {
		t.Fatalf("peers after add = %v", peers)
	}

	dropID := createDrop(t, sender, "manual.png", []byte("added-by-address"))
	startBeam(t, sender, dropID, receiver)
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the delivery to the added PC", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})
	got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "manual.png"))
	if err != nil || string(got) != "added-by-address" {
		t.Fatalf("saved bytes = %q, %v", got, err)
	}

	forget, _ := json.Marshal(map[string]string{"peerId": receiver.server.BeamID()})
	if rec := sender.local(http.MethodPost, "/api/beam/forget", forget, headers); rec.Code != http.StatusOK {
		t.Fatalf("forget manual PC: %d %s", rec.Code, rec.Body.String())
	}
	if len(sender.server.peersPayload()) != 0 {
		t.Fatalf("peers after forget = %v, want none", sender.server.peersPayload())
	}

	for _, raw := range []string{"", "not a host", "ftp://192.168.1.9:8778", "http://192.168.1.9:8778/path"} {
		bad, _ := json.Marshal(map[string]string{"address": raw})
		if rec := sender.local(http.MethodPost, "/api/peers/add", bad, headers); rec.Code != http.StatusBadRequest {
			t.Fatalf("address %q = %d, want 400 (%s)", raw, rec.Code, rec.Body.String())
		}
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not handdrop"))
	}))
	defer web.Close()
	bad, _ := json.Marshal(map[string]string{"address": strings.TrimPrefix(web.URL, "http://")})
	if rec := sender.local(http.MethodPost, "/api/peers/add", bad, headers); rec.Code != http.StatusBadGateway {
		t.Fatalf("a non-HandDrop service = %d, want 502 (%s)", rec.Code, rec.Body.String())
	}
}

// TestBeamFinishAnswersOKAfterDone checks that a finish retry after a lost
// reply cannot turn a saved batch into a failed send.
func TestBeamFinishAnswersOKAfterDone(t *testing.T) {
	h := newHarness(t)
	offer, _, ok := h.server.beam.Create("peer-a", "Ana PC", []beam.File{{Name: "a.txt", Size: 3}}, true, 3)
	if !ok {
		t.Fatal("could not create the offer")
	}
	if !h.server.beam.SetState(offer.ID, beam.StateDone) {
		t.Fatal("could not mark the offer done")
	}
	rec := h.local(http.MethodPost, "/api/beam/offer/"+offer.ID+"/finish", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("finish after done = %d %s", rec.Code, rec.Body.String())
	}
}

type beamTestFile struct {
	name, rel string
	data      []byte
}

func createDropFiles(t *testing.T, h *harness, files []beamTestFile) string {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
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
	rec := h.local(http.MethodPost, "/api/drop", body.Bytes(), map[string]string{"Content-Type": form.FormDataContentType()})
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

func startBeamChoice(t *testing.T, sender *harness, dropID string, receiver *harness, zip bool) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"dropId": dropID, "peerId": receiver.server.BeamID(), "zip": zip})
	rec := sender.local(http.MethodPost, "/api/beam", body, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beam send: %d %s", rec.Code, rec.Body.String())
	}
}

func acceptBeamAndWait(t *testing.T, sender, receiver *harness, dropID string) {
	t.Helper()
	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the delivery", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})
}

func beamRootNames(t *testing.T, h *harness) []string {
	t.Helper()
	entries, err := os.ReadDir(h.store.Root())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func sampleZip(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipPair(t *testing.T, receiveZip bool) (*harness, *harness) {
	t.Helper()
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	t.Cleanup(receiverHTTP.Close)
	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})
	if receiveZip {
		settings, _ := json.Marshal(map[string]any{"receive_zip": true})
		if rec := receiver.local(http.MethodPost, "/api/settings", settings, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusOK {
			t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
		}
	}
	return sender, receiver
}

// TestBeamLooseFilesFollowTheSenderChoice sends two files with the sender's
// "Send as ZIP" tick off while the receiving PC prefers one archive: the
// sender's choice for this batch wins, so the files land side by side loose
// on the receiving PC.
func TestBeamLooseFilesFollowTheSenderChoice(t *testing.T) {
	sender, receiver := zipPair(t, true)
	dropID := createDropFiles(t, sender, []beamTestFile{
		{name: "a.txt", data: []byte("first")},
		{name: "b.txt", data: []byte("second")},
	})
	startBeamChoice(t, sender, dropID, receiver, false)
	acceptBeamAndWait(t, sender, receiver, dropID)

	for name, want := range map[string]string{"a.txt": "first", "b.txt": "second"} {
		got, err := os.ReadFile(filepath.Join(receiver.store.Root(), name))
		if err != nil {
			t.Fatalf("loose %s: %v (root %v)", name, err, beamRootNames(t, receiver))
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
	for _, name := range beamRootNames(t, receiver) {
		if strings.HasSuffix(name, ".zip") {
			t.Fatalf("a ZIP appeared although the sender asked for loose files: %v", beamRootNames(t, receiver))
		}
	}
}

// TestBeamSenderZipChoiceWrapsTheBatch checks the other way: ticking "Send
// as ZIP" on the sender makes one archive even when the receiving PC keeps
// files loose.
func TestBeamSenderZipChoiceWrapsTheBatch(t *testing.T) {
	sender, receiver := zipPair(t, false)
	dropID := createDropFiles(t, sender, []beamTestFile{
		{name: "a.txt", data: []byte("first")},
		{name: "b.txt", data: []byte("second")},
	})
	startBeamChoice(t, sender, dropID, receiver, true)
	acceptBeamAndWait(t, sender, receiver, dropID)

	names := beamRootNames(t, receiver)
	if len(names) != 1 || !strings.HasSuffix(names[0], ".zip") {
		t.Fatalf("root = %v, want one archive", names)
	}
	reader, err := zip.OpenReader(filepath.Join(receiver.store.Root(), names[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	seen := map[string]bool{}
	for _, entry := range reader.File {
		seen[entry.Name] = true
	}
	if !seen["a.txt"] || !seen["b.txt"] || len(seen) != 2 {
		t.Fatalf("archive entries = %v, want a.txt and b.txt", seen)
	}
}

// TestBeamAZipFileLandsUnwrapped sends one .zip while the receiving PC is set
// to wrap batches: the file is already what the sender chose, so it lands
// under its own name instead of becoming a ZIP inside a ZIP.
func TestBeamAZipFileLandsUnwrapped(t *testing.T) {
	sender, receiver := zipPair(t, true)
	archive := sampleZip(t, "dentro.txt", []byte("conteudo"))
	dropID := createDrop(t, sender, "pacote.zip", archive)
	startBeam(t, sender, dropID, receiver)
	acceptBeamAndWait(t, sender, receiver, dropID)

	names := beamRootNames(t, receiver)
	if len(names) != 1 || names[0] != "pacote.zip" {
		t.Fatalf("root = %v, want pacote.zip alone", names)
	}
	got, err := os.ReadFile(filepath.Join(receiver.store.Root(), "pacote.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, archive) {
		t.Fatalf("the ZIP was changed on the way: %d bytes, want %d", len(got), len(archive))
	}
}
