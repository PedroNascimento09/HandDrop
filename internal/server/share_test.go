package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestShareRequiresTheSessionToken(t *testing.T) {
	h := newHarness(t)

	rec := h.request(http.MethodGet, "/api/share", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("share without a token: %d %s", rec.Code, rec.Body.String())
	}
}

func TestShareReturnsTheAddressAndTheAuthorizedURL(t *testing.T) {
	h := newHarness(t)
	h.server.SetBaseURL("http://192.168.1.50:8778")

	rec := h.request(http.MethodGet, "/api/share?t="+url.QueryEscape(h.sess.Token()), nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("share: %d %s", rec.Code, rec.Body.String())
	}

	var reply struct {
		Address string `json:"address"`
		URL     string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("share reply is not JSON: %v", err)
	}
	if reply.Address != "http://192.168.1.50:8778" {
		t.Fatalf("address = %q, want the current base", reply.Address)
	}
	if !strings.HasPrefix(reply.URL, "http://192.168.1.50:8778/?t=") {
		t.Fatalf("url = %q, want an authorized link", reply.URL)
	}
}

func TestShareRefusesTheNetworkWhileSecurityModeIsOn(t *testing.T) {
	h := newHarness(t)
	token := url.QueryEscape(h.sess.Token())

	h.server.security.Store(true)
	defer h.server.security.Store(false)

	rec := h.request(http.MethodGet, "/api/share?t="+token, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a network caller got the share with Security mode on: %d %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		Security bool `json:"security"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("refusal is not JSON: %v", err)
	}
	if !reply.Security {
		t.Fatal("the refusal does not ask the phone for the PIN")
	}

	// The PC's own loopback request is still the owner.
	local := h.local(http.MethodGet, "/api/share?t="+token, nil, nil)
	if local.Code != http.StatusOK {
		t.Fatalf("the loopback request was refused: %d %s", local.Code, local.Body.String())
	}
}
