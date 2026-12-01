package server

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// heldUpload is one upload parked inside the server: its body is still open,
// so the handler is holding an upload slot exactly as a real phone does while
// its photos are arriving.
type heldUpload struct {
	done    chan *httptest.ResponseRecorder
	release chan struct{}
	once    sync.Once
}

func (u *heldUpload) let() {
	u.once.Do(func() { close(u.release) })
}

func startHeldUpload(t *testing.T, h *harness, name string) *heldUpload {
	t.Helper()

	up := &heldUpload{
		done:    make(chan *httptest.ResponseRecorder, 1),
		release: make(chan struct{}),
	}

	// A synchronous pipe: nothing is buffered behind the writer, so the handler
	// only ever sees the bytes the test has chosen to send.
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	if err := form.SetBoundary("handdrop-gate"); err != nil {
		t.Fatal(err)
	}
	contentType := form.FormDataContentType()

	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/drop", reader)
		req.RemoteAddr = "127.0.0.1:4444"
		req.Host = "127.0.0.1:8778"
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		up.done <- rec
	}()

	go func() {
		part, err := form.CreateFormFile("file", name)
		if err == nil {
			_, err = part.Write(pngBytes)
		}
		if err != nil {
			_ = writer.CloseWithError(err)
			return
		}
		// The handler has read everything sent so far and is waiting for the
		// rest of the batch, which is the state that holds a slot.
		<-up.release
		_ = form.Close()
		_ = writer.Close()
	}()

	return up
}

// slotCountReached reports whether want batches are inside, without failing
// the test: a caller wants to reach its own assertion and say what actually
// happened, not stop at the observation.
func slotCountReached(h *harness, want int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if len(h.server.uploads) == want {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitForSlotCount(t *testing.T, h *harness, want int) {
	t.Helper()
	if !slotCountReached(h, want, 5*time.Second) {
		t.Fatalf("%d upload slots are taken; want %d", len(h.server.uploads), want)
	}
}

// The disk queue is a gate, not a suggestion. While four batches are being
// written the fifth waits for the configured moment and is then refused with a
// retryable answer; the four already inside are never refused and all finish.
// Removing the gate makes the fifth answer 200 at once and this test fail.
func TestUploadGateRefusesTheFifthBatchAfterTheWait(t *testing.T) {
	h := newHarness(t)
	if cap(h.server.uploads) != maxConcurrentUploads {
		t.Fatalf("the server admits %d uploads; want %d", cap(h.server.uploads), maxConcurrentUploads)
	}
	h.server.uploadWait = 150 * time.Millisecond

	var held []*heldUpload
	t.Cleanup(func() {
		for _, up := range held {
			up.let()
		}
	})

	for index := 0; index < maxConcurrentUploads; index++ {
		held = append(held, startHeldUpload(t, h, fmt.Sprintf("held-%d.png", index)))
	}
	if !slotCountReached(h, maxConcurrentUploads, 2*time.Second) {
		t.Errorf("%d upload slots are taken; the gate is not holding the open batches", len(h.server.uploads))
	}

	started := time.Now()
	refused := postDrop(t, h, "fifth.png", pngBytes)
	waited := time.Since(started)

	if refused.Code != http.StatusServiceUnavailable {
		t.Fatalf("the fifth batch answered %d; want 503 (body %s)", refused.Code, refused.Body.String())
	}
	var reply struct {
		OK        bool   `json:"ok"`
		Retryable bool   `json:"retryable"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(refused.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the refusal is not json: %v (%s)", err, refused.Body.String())
	}
	if reply.OK || !reply.Retryable || reply.Error == "" {
		t.Fatalf("refusal = %+v; want ok=false, retryable=true and a message", reply)
	}
	if waited < h.server.uploadWait {
		t.Fatalf("the fifth batch was refused after %v; it must wait %v for a slot", waited, h.server.uploadWait)
	}

	// The four batches that got in are not collateral damage: they finish.
	for _, up := range held {
		up.let()
	}
	for index, up := range held {
		select {
		case rec := <-up.done:
			if rec.Code != http.StatusOK {
				t.Errorf("held batch %d answered %d: %s", index, rec.Code, rec.Body.String())
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("held batch %d never finished", index)
		}
	}
	waitForSlotCount(t, h, 0)
}

// A slot that is free is used at once: the cap is a queue, not a lockout.
func TestUploadGateAdmitsABatchWhileASlotIsFree(t *testing.T) {
	h := newHarness(t)
	h.server.uploadWait = 5 * time.Second
	t.Cleanup(func() {
		for len(h.server.uploads) > 0 {
			<-h.server.uploads
		}
	})

	// Three of the four slots are held by batches already in flight.
	for index := 0; index < maxConcurrentUploads-1; index++ {
		h.server.uploads <- struct{}{}
	}

	started := time.Now()
	rec := postDrop(t, h, "admitted.png", pngBytes)
	if rec.Code != http.StatusOK {
		t.Fatalf("the batch that fitted in a free slot answered %d: %s", rec.Code, rec.Body.String())
	}
	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("an admitted batch waited %v; it should not wait at all", waited)
	}
	if got := len(h.server.uploads); got != maxConcurrentUploads-1 {
		t.Fatalf("%d slots are taken after the batch finished; want %d", got, maxConcurrentUploads-1)
	}
}
