package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTheWindowRemembersItsLastTab(t *testing.T) {
	h := newHarness(t)

	saved := h.local(http.MethodPost, "/api/settings", []byte(`{"last_pane":"receive"}`), jsonHeader())
	if saved.Code != http.StatusOK {
		t.Fatalf("saving the tab answered %d: %s", saved.Code, saved.Body.String())
	}

	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var payload struct {
		LastPane string `json:"last_pane"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &payload); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	if payload.LastPane != "receive" {
		t.Fatalf("state reports last_pane %q, want receive", payload.LastPane)
	}
}

func TestTheWindowSizeIsSaved(t *testing.T) {
	h := newHarness(t)

	saved := h.local(http.MethodPost, "/api/settings", []byte(`{"window_width":1200,"window_height":800,"window_x":-1600,"window_y":120}`), jsonHeader())
	if saved.Code != http.StatusOK {
		t.Fatalf("saving the size answered %d: %s", saved.Code, saved.Body.String())
	}
	if got := h.server.cfg.WindowWidth; got != 1200 {
		t.Fatalf("saved width = %d, want 1200", got)
	}
	if got := h.server.cfg.WindowHeight; got != 800 {
		t.Fatalf("saved height = %d, want 800", got)
	}
	if got := h.server.cfg.WindowX; got != -1600 {
		t.Fatalf("saved x = %d, want -1600", got)
	}
	if got := h.server.cfg.WindowY; got != 120 {
		t.Fatalf("saved y = %d, want 120", got)
	}
}

func TestAnImpossibleWindowSizeIsRefused(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/settings", []byte(`{"window_width":20000}`), jsonHeader())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an impossible width was accepted with %d", rec.Code)
	}
}

func TestAnUnknownTabIsRefused(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/settings", []byte(`{"last_pane":"nowhere"}`), jsonHeader())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown tab was accepted with %d", rec.Code)
	}
}
