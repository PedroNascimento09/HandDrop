package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The App switches on the Settings page: update checks, the Windows sign-in
// entry and closing to the tray. A refused registry write must return 409 and
// leave both the config and the switch unchanged.
func TestAppPreferencesRoundTripAndStartupRefusal(t *testing.T) {
	h := newHarness(t)
	var synced []bool
	refuse := false
	h.server.SetStartupSyncer(func(on bool) error {
		if refuse {
			return errors.New("the sign-in list is locked")
		}
		synced = append(synced, on)
		return nil
	})
	post := func(payload map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		return h.local(http.MethodPost, "/api/settings", body, map[string]string{"Content-Type": "application/json"})
	}

	rec := post(map[string]any{"check_updates": false, "start_with_windows": true, "close_to_tray": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("save preferences: %d %s", rec.Code, rec.Body.String())
	}
	if h.server.updateCheck.Load() {
		t.Fatal("update checks are still on after the switch turned them off")
	}
	if len(synced) != 1 || !synced[0] {
		t.Fatalf("sign-in sync calls = %v, want one write of true", synced)
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var got map[string]any
	if err := json.Unmarshal(state.Body.Bytes(), &got); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if got["check_updates"] != false || got["start_with_windows"] != true || got["close_to_tray"] != true {
		t.Fatalf("state check_updates=%v start_with_windows=%v close_to_tray=%v",
			got["check_updates"], got["start_with_windows"], got["close_to_tray"])
	}

	refuse = true
	rec = post(map[string]any{"start_with_windows": false})
	if rec.Code != http.StatusConflict {
		t.Fatalf("refused sign-in toggle: %d %s, want 409", rec.Code, rec.Body.String())
	}
	h.server.cfgMu.RLock()
	startup := h.server.cfg.StartWithWindows
	h.server.cfgMu.RUnlock()
	if !startup {
		t.Fatal("a refused sign-in toggle was saved anyway")
	}

	refuse = false
	rec = post(map[string]any{"start_with_windows": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("turn sign-in off: %d %s", rec.Code, rec.Body.String())
	}
	if len(synced) != 2 || synced[1] {
		t.Fatalf("sign-in sync calls = %v, want a second write of false", synced)
	}
}

// The Explorer right-click switch follows the same rule as the sign-in entry:
// a refused registry write returns 409 and leaves config and switch unchanged.
func TestContextMenuPreferenceRoundTripAndRefusal(t *testing.T) {
	h := newHarness(t)
	var synced []bool
	refuse := false
	h.server.SetContextMenuSyncer(func(on bool) error {
		if refuse {
			return errors.New("the Explorer menu is locked")
		}
		synced = append(synced, on)
		return nil
	})
	post := func(payload map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		return h.local(http.MethodPost, "/api/settings", body, map[string]string{"Content-Type": "application/json"})
	}

	rec := post(map[string]any{"context_menu": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("save context menu: %d %s", rec.Code, rec.Body.String())
	}
	if len(synced) != 1 || !synced[0] {
		t.Fatalf("Explorer menu sync calls = %v, want one write of true", synced)
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var got map[string]any
	if err := json.Unmarshal(state.Body.Bytes(), &got); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if got["context_menu"] != true {
		t.Fatalf("state context_menu = %v, want true", got["context_menu"])
	}

	refuse = true
	rec = post(map[string]any{"context_menu": false})
	if rec.Code != http.StatusConflict {
		t.Fatalf("refused Explorer menu toggle: %d %s, want 409", rec.Code, rec.Body.String())
	}
	h.server.cfgMu.RLock()
	on := h.server.cfg.ContextMenu
	h.server.cfgMu.RUnlock()
	if !on {
		t.Fatal("a refused Explorer menu toggle was saved anyway")
	}

	refuse = false
	rec = post(map[string]any{"context_menu": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("turn Explorer menu off: %d %s", rec.Code, rec.Body.String())
	}
	if len(synced) != 2 || synced[1] {
		t.Fatalf("Explorer menu sync calls = %v, want a second write of false", synced)
	}
}
