package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// HTTPS is a switch that takes effect on the next start. The state endpoint
// carries both the saved preference and the running listener, so the window
// can say when the change is still waiting for a restart.
func TestStateReportsSavedAndActiveHTTPS(t *testing.T) {
	h := newHarness(t)
	h.server.https.Store(true)
	before := h.local(http.MethodGet, "/api/state", nil, nil)
	var saved map[string]any
	if err := json.Unmarshal(before.Body.Bytes(), &saved); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if saved["https"] != true || saved["https_active"] != false {
		t.Fatalf("before restart https=%v active=%v, want true/false", saved["https"], saved["https_active"])
	}

	h.server.SetHTTPSActive(true)
	after := h.local(http.MethodGet, "/api/state", nil, nil)
	var active map[string]any
	if err := json.Unmarshal(after.Body.Bytes(), &active); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if active["https_active"] != true {
		t.Fatalf("after TLS listener active=%v, want true", active["https_active"])
	}
}

// A cookie written by a TLS listener carries Secure; on plain HTTP it must
// not, or a LAN phone could never send the session cookie back.
func TestCookiesFollowTheRunningListener(t *testing.T) {
	h := newHarness(t)
	rec := httptest.NewRecorder()
	h.server.putCookie(rec, &http.Cookie{Name: "handdrop_test", Value: "1"})
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Secure {
		t.Fatalf("plain HTTP cookie = %+v, want one cookie without Secure", cookies)
	}

	h.server.SetHTTPSActive(true)
	rec = httptest.NewRecorder()
	h.server.putCookie(rec, &http.Cookie{Name: "handdrop_test", Value: "1"})
	cookies = rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure {
		t.Fatalf("TLS cookie = %+v, want one Secure cookie", cookies)
	}
}

// The scheme helper reads the base URL the server hands out, so Beam links
// and peer URLs follow an HTTPS listener instead of assuming HTTP.
func TestSchemeFollowsTheBaseURL(t *testing.T) {
	h := newHarness(t)
	if got := h.server.scheme(); got != "http" {
		t.Fatalf("plain server scheme = %q", got)
	}
	h.server.SetBaseURL("https://192.168.1.20:8778")
	if got := h.server.scheme(); got != "https" {
		t.Fatalf("https server scheme = %q", got)
	}
}
