package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Auto-save commits a finished phone batch into its folder without waiting
// for the Save card, reports done, and never stores the same file twice.
func TestAutoSaveCommitsFinishedPhoneBatch(t *testing.T) {
	h := newHarness(t)

	saved := h.local(http.MethodPost, "/api/settings", []byte(`{"auto_save":true}`), jsonHeader())
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), `"auto_save":true`) {
		t.Fatalf("auto_save setting: %d %s", saved.Code, saved.Body.String())
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	if !strings.Contains(state.Body.String(), `"auto_save":true`) {
		t.Fatalf("state does not carry auto_save: %s", state.Body.String())
	}

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d %s", created.Code, created.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatalf("no receive id: %s", created.Body.String())
	}

	form, contentType := multipartPhoto(t, "IMG_9101.png", pngBytes)
	sent := h.request(http.MethodPost, "/r/"+id+"/send", form, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "iPhone",
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("receive send: %d %s", sent.Code, sent.Body.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(h.sess.Received()) == 0 {
		if time.Now().After(deadline) {
			poll := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
			t.Fatalf("auto-save did not commit the batch: %s", poll.Body.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	received := h.sess.Received()
	if len(received) != 1 {
		t.Fatalf("auto-save stored %d files, want 1", len(received))
	}
	if _, err := os.Stat(received[0].Path); err != nil {
		t.Fatalf("auto-saved file is not on disk: %v", err)
	}
	shown := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
	if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), `"done"`) {
		t.Fatalf("auto-saved code is not done: %d %s", shown.Code, shown.Body.String())
	}

	// The Save button after auto-save is a quiet conflict, not a duplicate.
	again := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if again.Code != http.StatusConflict || !strings.Contains(again.Body.String(), `"already saved"`) {
		t.Fatalf("second save after auto-save: %d %s", again.Code, again.Body.String())
	}
	if len(h.sess.Received()) != 1 {
		t.Fatalf("second save duplicated the file: %d received", len(h.sess.Received()))
	}
}

// With Auto-save off, the same finished batch waits for the Save button.
func TestAutoSaveOffStillWaitsForSave(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var body map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	id, _ := body["id"].(string)
	form, contentType := multipartPhoto(t, "IMG_9102.png", pngBytes)
	sent := h.request(http.MethodPost, "/r/"+id+"/send", form, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "Android",
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("receive send: %d %s", sent.Code, sent.Body.String())
	}
	time.Sleep(150 * time.Millisecond)
	poll := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
	if !strings.Contains(poll.Body.String(), `"pending"`) {
		t.Fatalf("batch did not wait for Save: %s", poll.Body.String())
	}
	if len(h.sess.Received()) != 0 {
		t.Fatalf("Auto-save off stored %d files before Save", len(h.sess.Received()))
	}
}
