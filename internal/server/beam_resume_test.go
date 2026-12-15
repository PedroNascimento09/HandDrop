package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/discovery"
)

// cutBody serves bytes up to a fixed count and then fails like a Wi-Fi drop:
// the bytes already handed over reach the receiver, the rest never does.
type cutBody struct {
	inner io.ReadCloser
	left  int64
}

func (c *cutBody) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errors.New("connection cut")
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.inner.Read(p)
	c.left -= int64(n)
	return n, err
}

func (c *cutBody) Close() error { return c.inner.Close() }

// cutReceiver forwards to the real receiver and breaks the very first upload
// of the first file after cut bytes. Every later request, including the
// retry and the progress question, is forwarded untouched.
func cutReceiver(t *testing.T, target string, cut int64) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse receiver url: %v", err)
	}
	proxy := httputil.NewSingleHostReverseProxy(parsed)
	var mu sync.Mutex
	var broken atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/file/0") {
			mu.Lock()
			first := !broken.Load()
			if first {
				broken.Store(true)
				r.Body = &cutBody{inner: r.Body, left: cut}
			}
			mu.Unlock()
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server, &broken
}

// A drop in the middle of a file does not restart the batch: the receiver
// keeps the partial bytes, the sender asks how much arrived and continues
// from that exact byte. The saved file must still be byte for byte the
// original, and the transfer ends as done.
func TestBeamResumesAfterCutConnection(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	proxy, broken := cutReceiver(t, receiverHTTP.URL, 400_000)

	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: proxy.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	original := make([]byte, 1_500_000)
	for i := range original {
		original[i] = byte(i*31 + i/251)
	}
	dropID := createDrop(t, sender, "video grande.mp4", original)
	startBeam(t, sender, dropID, receiver)

	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}

	waitFor(t, "the resumed delivery", 20*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})
	if !broken.Load() {
		t.Fatal("the proxy never cut the first upload; the resume path was not exercised")
	}

	saved := filepath.Join(receiver.store.Root(), "video-grande.mp4")
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("saved file: %v", err)
	}
	if !bytes.Equal(got, original) {
		t.Fatalf("saved bytes differ: got %d bytes, want %d", len(got), len(original))
	}
	if view := beamState(t, receiver); len(view.Offers) != 0 {
		t.Fatalf("finished offer still open: %+v", view.Offers)
	}
}

// A sender that asks with a wrong offset is told the count on disk, and the
// next request at that offset completes the file without rewriting it.
func TestBeamPartReportsOffsetAndKeepsPartial(t *testing.T) {
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()

	half := []byte("first-half-of-the-original-")
	rest := []byte("second-half")
	whole := append(append([]byte{}, half...), rest...)

	offerBody, _ := json.Marshal(map[string]any{
		"fromId": "sender-pc", "fromName": "Sender",
		"files": []map[string]any{{"name": "partes.bin", "size": len(whole), "type": "application/octet-stream"}},
	})
	resp, err := http.Post(receiverHTTP.URL+"/api/beam/offer", "application/json", bytes.NewReader(offerBody))
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	var created struct {
		ID string `json:"id"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if decodeErr != nil || created.ID == "" {
		t.Fatalf("offer was not created: %+v %v", created, decodeErr)
	}

	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+created.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	status, err := http.Get(receiverHTTP.URL + "/api/beam/offer/" + created.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var accepted struct {
		UploadToken string `json:"uploadToken"`
	}
	decodeErr = json.NewDecoder(status.Body).Decode(&accepted)
	status.Body.Close()
	if decodeErr != nil || accepted.UploadToken == "" {
		t.Fatalf("status gave no upload token: %+v %v", accepted, decodeErr)
	}

	post := func(index int, offset int64, body []byte) (*http.Response, map[string]any) {
		t.Helper()
		target := receiverHTTP.URL + "/api/beam/offer/" + created.ID + "/file/" + strconv.Itoa(index) +
			"?offset=" + strconv.FormatInt(offset, 10)
		req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		req.Header.Set("X-Beam-Token", accepted.UploadToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("part: %v", err)
		}
		var reply map[string]any
		defer resp.Body.Close()
		if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
			t.Fatalf("part reply: %v", err)
		}
		return resp, reply
	}

	// A first attempt that stops short keeps its bytes and reports them.
	first, reply := post(0, 0, half)
	if first.StatusCode != http.StatusBadRequest {
		t.Fatalf("short part = %d, want 400: %v", first.StatusCode, reply)
	}
	if got := int64(reply["received"].(float64)); got != int64(len(half)) {
		t.Fatalf("short part reported %d bytes, want %d", got, len(half))
	}

	// A wrong offset is refused with the count on disk.
	wrong, mismatch := post(0, int64(len(half))+5, rest)
	if wrong.StatusCode != http.StatusConflict {
		t.Fatalf("wrong offset = %d, want 409: %v", wrong.StatusCode, mismatch)
	}
	if got := int64(mismatch["received"].(float64)); got != int64(len(half)) {
		t.Fatalf("mismatch reported %d bytes, want %d", got, len(half))
	}

	// The right offset from where the first attempt stopped finishes it.
	done, doneReply := post(0, int64(len(half)), rest)
	if done.StatusCode != http.StatusOK || doneReply["complete"] != true {
		t.Fatalf("resumed part = %d %v, want 200 complete", done.StatusCode, doneReply)
	}

	finishReq, _ := http.NewRequest(http.MethodPost, receiverHTTP.URL+"/api/beam/offer/"+created.ID+"/finish", nil)
	finishReq.Header.Set("X-Beam-Token", accepted.UploadToken)
	finishResp, err := http.DefaultClient.Do(finishReq)
	if err != nil {
		t.Fatalf("finish: %v", err)
	}
	defer finishResp.Body.Close()
	if finishResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(finishResp.Body)
		t.Fatalf("finish = %d %s", finishResp.StatusCode, raw)
	}

	saved, err := os.ReadFile(filepath.Join(receiver.store.Root(), "partes.bin"))
	if err != nil {
		t.Fatalf("saved file: %v", err)
	}
	if !bytes.Equal(saved, whole) {
		t.Fatalf("saved bytes differ: %q", saved)
	}
}
