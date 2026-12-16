package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// The PC name typed in Settings is live for phones, offers and the
// HandDrop-only peer lookup, and it never rides on /health or mDNS.
func TestDeviceNameCanBeChangedFromSettingsAndStaysPrivate(t *testing.T) {
	h := newHarness(t)

	saved := h.local(http.MethodPost, "/api/settings", []byte(`{"device_name":"  Sala de Estar  "}`), jsonHeader())
	if saved.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", saved.Code, saved.Body.String())
	}
	var reply map[string]any
	if err := json.Unmarshal(saved.Body.Bytes(), &reply); err != nil {
		t.Fatalf("reply: %v", err)
	}
	if reply["pc"] != "Sala de Estar" || reply["device_name"] != "Sala de Estar" {
		t.Fatalf("rename reply = %v", reply)
	}
	if got := h.sess.Name(); got != "Sala de Estar" {
		t.Fatalf("session name = %q", got)
	}

	// A phone page and the local window still see the chosen name.
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	if !strings.Contains(state.Body.String(), `"pc":"Sala de Estar"`) {
		t.Fatalf("state did not carry the new name: %s", state.Body.String())
	}
	localSession := h.local(http.MethodGet, "/api/session", nil, nil)
	var session map[string]any
	if err := json.Unmarshal(localSession.Body.Bytes(), &session); err != nil {
		t.Fatalf("local session: %v", err)
	}
	if session["pc"] != "Sala de Estar" {
		t.Fatalf("local session pc = %v", session["pc"])
	}

	// A stranger on the same Wi-Fi gets neither the name nor the build.
	health := h.request(http.MethodGet, "/health", nil, nil)
	if strings.Contains(health.Body.String(), "Sala de Estar") || strings.Contains(health.Body.String(), `"pc"`) {
		t.Fatalf("health leaked the PC name: %s", health.Body.String())
	}
	foreignSession := h.request(http.MethodGet, "/api/session", nil, nil)
	if strings.Contains(foreignSession.Body.String(), "Sala de Estar") {
		t.Fatalf("unauthorised session leaked the PC name: %s", foreignSession.Body.String())
	}

	// Another HandDrop PC asks the dedicated endpoint for the friendly name.
	peer := h.request(http.MethodGet, "/api/peer", nil, nil)
	var identity map[string]any
	if err := json.Unmarshal(peer.Body.Bytes(), &identity); err != nil {
		t.Fatalf("peer: %v", err)
	}
	if identity["app"] != "HandDrop" || identity["name"] != "Sala de Estar" || identity["id"] == "" {
		t.Fatalf("peer identity = %v", identity)
	}
}

func TestDeviceNameRejectsEmptyLongAndControlNames(t *testing.T) {
	h := newHarness(t)
	for _, value := range []string{"", "   ", strings.Repeat("a", 33), "Sala\nCozinha"} {
		body, _ := json.Marshal(map[string]string{"device_name": value})
		rec := h.local(http.MethodPost, "/api/settings", body, jsonHeader())
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("name %q accepted with %d: %s", value, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "1 to 32") {
			t.Fatalf("name %q gave an unhelpful error: %s", value, rec.Body.String())
		}
	}
	if got := h.sess.Name(); got != "Test PC" {
		t.Fatalf("a refused rename changed the session to %q", got)
	}
}
