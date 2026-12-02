package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestLanguageEndpointIsLocalAndFeedsTheNextPhone(t *testing.T) {
	h := newHarness(t)

	foreign := h.request(http.MethodPost, "/api/language", []byte(`{"language":"de"}`), jsonHeader())
	if foreign.Code < 400 {
		t.Fatalf("foreign language change: %d", foreign.Code)
	}
	bad := h.local(http.MethodPost, "/api/language", []byte(`{"language":"xx"}`), jsonHeader())
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unsupported language: %d %s", bad.Code, bad.Body.String())
	}

	chosen := h.local(http.MethodPost, "/api/language", []byte(`{"language":"de"}`), jsonHeader())
	if chosen.Code != http.StatusOK {
		t.Fatalf("language: %d %s", chosen.Code, chosen.Body.String())
	}
	if cookie := cookieNamed(chosen.Result().Cookies(), "hd_lang"); cookie == nil || cookie.Value != "de" {
		t.Fatalf("language cookie = %v", chosen.Result().Cookies())
	}

	// A phone that has never opened HandDrop has no hd_lang cookie. The PC's
	// choice must beat its own Accept-Language, so the scanned page opens in
	// the language the person picked.
	phone := h.request(http.MethodGet, "/health", nil, map[string]string{"Accept-Language": "pt-BR"})
	if cookie := cookieNamed(phone.Result().Cookies(), "hd_lang"); cookie == nil || cookie.Value != "de" {
		t.Fatalf("phone cookie = %v", phone.Result().Cookies())
	}

	state := h.local(http.MethodGet, "/api/state", nil, nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), `"language":"de"`) {
		t.Fatalf("state does not carry the language: %s", state.Body.String())
	}
}

func cookieNamed(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}
