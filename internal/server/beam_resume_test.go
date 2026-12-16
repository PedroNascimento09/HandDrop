package server

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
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

	// Two full chunks plus a tail: the first request stops inside the second
	// authenticated frame, so only the first chunk reaches disk.
	pattern := []byte("partes-da-transferencia-cifrada-")
	wholeSize := 2*beamChunkSize + 1000
	whole := bytes.Repeat(pattern, wholeSize/len(pattern)+1)[:wholeSize]
	offerID, sessionKey, token := newTestOffer(t, receiver, receiverHTTP.URL, "partes.bin", len(whole))

	post := func(index int, offset int64, body []byte) (*http.Response, map[string]any) {
		t.Helper()
		return postBeamFrames(t, receiverHTTP.URL, offerID, token, beamE2EVersion, index, offset, body)
	}

	firstChunkFrame := beamFrameHeader + beamChunkSize + beamFrameTag
	firstEncrypted := encryptBeamForTest(t, sessionKey, offerID, 0, 0, whole)
	// A first attempt that stops inside the second frame keeps the first
	// chunk's plaintext and reports it.
	first, reply := post(0, 0, firstEncrypted[:firstChunkFrame+100])
	if first.StatusCode != http.StatusBadRequest {
		t.Fatalf("short part = %d, want 400: %v", first.StatusCode, reply)
	}
	if got := int64(reply["received"].(float64)); got != int64(beamChunkSize) {
		t.Fatalf("short part reported %d bytes, want %d", got, beamChunkSize)
	}

	// A wrong offset is refused with the count on disk.
	wrong, mismatch := post(0, int64(beamChunkSize)+5, firstEncrypted[firstChunkFrame:])
	if wrong.StatusCode != http.StatusConflict {
		t.Fatalf("wrong offset = %d, want 409: %v", wrong.StatusCode, mismatch)
	}
	if got := int64(mismatch["received"].(float64)); got != int64(beamChunkSize) {
		t.Fatalf("mismatch reported %d bytes, want %d", got, beamChunkSize)
	}

	// The right offset from where the first attempt stopped finishes it.
	rest := encryptBeamForTest(t, sessionKey, offerID, 0, 1, whole[beamChunkSize:])
	done, doneReply := post(0, int64(beamChunkSize), rest)
	if done.StatusCode != http.StatusOK || doneReply["complete"] != true {
		t.Fatalf("resumed part = %d %v, want 200 complete", done.StatusCode, doneReply)
	}

	finishReq, _ := http.NewRequest(http.MethodPost, receiverHTTP.URL+"/api/beam/offer/"+offerID+"/finish", nil)
	finishReq.Header.Set("X-Beam-Token", token)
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
