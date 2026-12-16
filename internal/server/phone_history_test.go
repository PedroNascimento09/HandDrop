package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPhoneHistoryNeedsLinkAndHidesPaths(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d", created.Code)
	}
	var code struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &code); err != nil {
		t.Fatalf("decode receive: %v", err)
	}
	body, contentType := multipartBody(t, "first.png", pngBytes)
	rec := h.request(http.MethodPost, "/r/"+code.ID+"/send", body, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "iPhone",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("send: %d %s", rec.Code, rec.Body.String())
	}
	cookie := responseCookie(t, rec, phoneCookie)
	saved := h.local(http.MethodPost, "/api/receive/"+code.ID+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("receive save: %d %s", saved.Code, saved.Body.String())
	}

	denied := h.request(http.MethodGet, "/api/phone/history", nil, nil)
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("unlinked history = %d, want 401", denied.Code)
	}

	hist := h.request(http.MethodGet, "/api/phone/history", nil, map[string]string{
		"Cookie": phoneCookie + "=" + cookie.Value,
	})
	if hist.Code != http.StatusOK {
		t.Fatalf("linked history = %d %s", hist.Code, hist.Body.String())
	}
	raw := hist.Body.String()
	if strings.Contains(raw, `"path"`) {
		t.Fatalf("phone history leaks a PC path: %s", raw)
	}
	var payload struct {
		OK      bool `json:"ok"`
		Count   int  `json:"count"`
		Entries []struct {
			Name   string `json:"name"`
			Exists bool   `json:"exists"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if !payload.OK || payload.Count < 1 || !payload.Entries[0].Exists {
		t.Fatalf("history payload = %+v", payload)
	}

	page := h.request(http.MethodGet, "/phone/history", nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "History") {
		t.Fatalf("history page = %d", page.Code)
	}
}
