package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// fillUploadSlots takes every slot, so the next batch has to wait for one.
func fillUploadSlots(t *testing.T, h *harness) {
	t.Helper()

	for index := 0; index < maxConcurrentUploads; index++ {
		h.server.uploads <- struct{}{}
	}
	t.Cleanup(func() {
		for len(h.server.uploads) > 0 {
			<-h.server.uploads
		}
	})
	if got := len(h.server.uploads); got != maxConcurrentUploads {
		t.Fatalf("%d slots are taken; want %d", got, maxConcurrentUploads)
	}
}

// The disk cap is one rule, not one route's rule: the Send tab and a linked
// phone write to the same folder as the tray's drop. The gate used to exist in
// the drop alone, so these two answered 200 and any number of batches could
// land on one disk at once. Dropping it from either path fails this test.
func TestUploadGateCoversTheShareTab(t *testing.T) {
	h := newHarness(t)
	h.server.uploadWait = 60 * time.Millisecond
	fillUploadSlots(t, h)

	body, contentType := multipartBody(t, "shared.png", pngBytes)
	started := time.Now()
	rec := h.local(http.MethodPost, "/api/share/upload", body, map[string]string{"Content-Type": contentType})
	waited := time.Since(started)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("the Send tab answered %d while every slot was taken; want 503 (body %s)", rec.Code, rec.Body.String())
	}
	var reply struct {
		OK        bool   `json:"ok"`
		Retryable bool   `json:"retryable"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the refusal is not json: %v (%s)", err, rec.Body.String())
	}
	if reply.OK || !reply.Retryable || reply.Error == "" {
		t.Fatalf("refusal = %+v; want ok=false, retryable=true and a message", reply)
	}
	if waited < h.server.uploadWait {
		t.Fatalf("the Send tab was refused after %v; it must wait %v for a slot", waited, h.server.uploadWait)
	}
	if len(h.sess.Shared()) != 0 {
		t.Fatalf("a refused share upload entered the session: %d", len(h.sess.Shared()))
	}
}

func TestUploadGateCoversALinkedPhone(t *testing.T) {
	h := newHarness(t)
	// Link the phone while a slot is free: completing a receive code is an
	// upload of its own.
	cookie := phoneSend(t, h)

	h.server.uploadWait = 60 * time.Millisecond
	fillUploadSlots(t, h)

	body, contentType := multipartBody(t, "linked.png", append(append([]byte{}, pngBytes...), 7))
	rec := h.requestWithCookie(http.MethodPost, "/api/phone/upload", body, map[string]string{
		"Content-Type": contentType,
	}, cookie)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("a linked phone answered %d while every slot was taken; want 503 (body %s)", rec.Code, rec.Body.String())
	}
}
