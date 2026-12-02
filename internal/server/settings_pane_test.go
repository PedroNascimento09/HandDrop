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

func TestAnUnknownTabIsRefused(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/settings", []byte(`{"last_pane":"nowhere"}`), jsonHeader())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown tab was accepted with %d", rec.Code)
	}
}
