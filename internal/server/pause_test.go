package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestPauseChangesTheStateETag guards the desktop's cheap polling: a pause
// that kept the old tag would leave the window painting READY indefinitely.
func TestPauseChangesTheStateETag(t *testing.T) {
	h := newHarness(t)

	first := h.local(http.MethodGet, "/api/state", nil, nil)
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("state has no ETag")
	}
	unchanged := h.local(http.MethodGet, "/api/state", nil, map[string]string{"If-None-Match": etag})
	if unchanged.Code != http.StatusNotModified {
		t.Fatalf("an unchanged state answered %d, want 304", unchanged.Code)
	}

	if rec := h.local(http.MethodPost, "/api/settings", []byte(`{"paused":true}`), jsonHeader()); rec.Code != http.StatusOK {
		t.Fatalf("pausing answered %d: %s", rec.Code, rec.Body.String())
	}

	after := h.local(http.MethodGet, "/api/state", nil, map[string]string{"If-None-Match": etag})
	if after.Code != http.StatusOK {
		t.Fatalf("a pause kept the old ETag: answered %d", after.Code)
	}
	var payload struct {
		Paused bool `json:"paused"`
	}
	if err := json.Unmarshal(after.Body.Bytes(), &payload); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	if !payload.Paused {
		t.Fatal("the fresh state does not carry the pause")
	}
}

// TestPausedUploadsExplainThemselvesOnEveryPhonePath keeps the phone pages
// from turning a deliberate pause into a Wi-Fi failure. The status and this
// JSON are the contract every upload surface reads.
func TestPausedUploadsExplainThemselvesOnEveryPhonePath(t *testing.T) {
	h := newHarness(t)
	if rec := h.local(http.MethodPost, "/api/settings", []byte(`{"paused":true}`), jsonHeader()); rec.Code != http.StatusOK {
		t.Fatalf("pausing answered %d: %s", rec.Code, rec.Body.String())
	}

	for _, path := range []string{"/r/any-code/send", "/api/upload", "/api/phone/upload"} {
		rec := h.request(http.MethodPost, path, nil, nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s answered %d while paused; want 503 (%s)", path, rec.Code, rec.Body.String())
		}
		var reply struct {
			Paused bool   `json:"paused"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatalf("%s refusal is not JSON: %v (%s)", path, err, rec.Body.String())
		}
		if !reply.Paused || !strings.Contains(strings.ToLower(reply.Error), "paused") {
			t.Fatalf("%s refusal = %+v; want paused=true and a pause reason", path, reply)
		}
	}
}

func TestPausedTransfersAreRefusedUntilResumed(t *testing.T) {
	h := newHarness(t)

	if rec := h.local(http.MethodPost, "/api/settings", []byte(`{"paused":true}`), jsonHeader()); rec.Code != http.StatusOK {
		t.Fatalf("pausing answered %d: %s", rec.Code, rec.Body.String())
	}

	form, contentType := multipartPhoto(t, "photo.png", pngBytes)
	refused := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if refused.Code != http.StatusServiceUnavailable {
		t.Fatalf("a paused drop was accepted with %d: %s", refused.Code, refused.Body.String())
	}

	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var payload struct {
		Paused bool `json:"paused"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &payload); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	if !payload.Paused {
		t.Fatal("state does not report the pause")
	}

	if rec := h.local(http.MethodPost, "/api/settings", []byte(`{"paused":false}`), jsonHeader()); rec.Code != http.StatusOK {
		t.Fatalf("resuming answered %d: %s", rec.Code, rec.Body.String())
	}
	form, contentType = multipartPhoto(t, "photo.png", pngBytes)
	accepted := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if accepted.Code != http.StatusOK {
		t.Fatalf("a resumed drop answered %d: %s", accepted.Code, accepted.Body.String())
	}
}
