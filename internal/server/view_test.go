package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestViewPageIsLocalAndComplete checks the received-video viewer page and
// its assets are served on loopback with the scrubber hooks the script needs.
func TestViewPageIsLocalAndComplete(t *testing.T) {
	h := newHarness(t)
	rec := h.local(http.MethodGet, "/view?id=abc", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("view page: %d %s", rec.Code, rec.Body.String())
	}
	page := rec.Body.String()
	for _, want := range []string{`id="video"`, `id="seek"`, `id="download"`, `id="rail"`, `/view.js`, `/view.css`} {
		if !strings.Contains(page, want) {
			t.Fatalf("view page is missing %q", want)
		}
	}
	script := h.local(http.MethodGet, "/view.js", nil, nil)
	if script.Code != http.StatusOK || !strings.Contains(script.Body.String(), "selectVideo") {
		t.Fatalf("view script: %d", script.Code)
	}
	style := h.local(http.MethodGet, "/view.css", nil, nil)
	if style.Code != http.StatusOK || !strings.Contains(style.Body.String(), ".seek") {
		t.Fatalf("view style: %d", style.Code)
	}

	// A request from the network cannot read the loopback viewer page.
	remote := httptest.NewRequest(http.MethodGet, "http://example.test/view", nil)
	remote.RemoteAddr = "192.168.1.90:4567"
	rec = httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, remote)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Fatalf("network viewer access answered %d, want refusal", rec.Code)
	}
}
