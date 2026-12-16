package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/PedroNascimento09/handdrop/internal/config"
)

// handleLanguage remembers the PC's interface language. The next phone that
// scans a code has no hd_lang cookie yet and receives this choice, so the
// hand-off opens in the language the person picked at the PC. The page's own
// switch still owns its browser afterwards.
func (s *Server) handleLanguage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Language string `json:"language"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	code := strings.TrimSpace(body.Language)
	if !config.ValidLanguage(code) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unsupported language"})
		return
	}

	s.cfgMu.Lock()
	next := s.cfg
	next.Language = code
	err := next.Save()
	if err == nil {
		s.cfg = next
	}
	s.cfgMu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	http.SetCookie(w, &http.Cookie{ // codeql[go/cookie-secure-not-set] Secure cookies are dropped over plain HTTP on the LAN.
		Name: "hd_lang", Value: code, Path: "/", MaxAge: 60 * 60 * 24 * 365,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "language": code})
}
