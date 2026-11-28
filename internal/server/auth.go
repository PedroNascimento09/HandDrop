// Access PIN, attempt budgets, cookies and per-code gates.

package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/inbox"
)

func (s *Server) trusted(r *http.Request) bool {
	cookie, err := r.Cookie(deviceCookie)
	if err != nil {
		return false
	}
	return s.trust.Valid(cookie.Value, s.session.Token())
}

func (s *Server) authorized(r *http.Request) bool {
	if s.session.Authorize(r.URL.Query().Get("t"), r.Header.Get("X-Pin")) {
		return true
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil && s.session.Authorize(cookie.Value, "") {
		return true
	}
	return s.trusted(r)
}

func (s *Server) setSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    s.session.Token(),
		Path:     "/",
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		Expires:  time.Now().Add(30 * 24 * time.Hour),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// remoteAllowed is the opt-in security door for both directions. The PC's
// own loopback requests always pass; a phone proves itself with the six-digit
// Access PIN and receives the normal trusted-device cookie from /api/pin.
func (s *Server) remoteAllowed(r *http.Request) bool {
	if !s.security.Load() || s.isLocal(r) {
		return true
	}
	return s.trusted(r)
}

func (s *Server) requireRemoteAccess(w http.ResponseWriter, r *http.Request) bool {
	if s.remoteAllowed(r) {
		return true
	}
	writeJSON(w, http.StatusUnauthorized, map[string]any{
		"ok": false, "error": "pin required", "security": true,
	})
	return false
}

// pinSet reports that the owner chose a PIN in Settings. The session also
// starts with a random PIN for the legacy share flow, but that generated
// value is deliberately not treated as a configured Access PIN: Settings
// never reveals it, so enabling Security mode cannot depend on it.
func (s *Server) pinSet() bool {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg.PINSet()
}

func (s *Server) setDeviceCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name:     deviceCookie,
		Value:    id,
		Path:     "/",
		MaxAge:   int(s.trust.TTL().Seconds()),
		Expires:  time.Now().Add(s.trust.TTL()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// codeAccessAllowed is intentionally narrower than remoteAllowed. A trusted
// device cookie proves a PIN was entered once, not that it was entered for
// this particular QR. Each code keeps the set of devices that proved its PIN,
// so any number of phones can join, but an old cookie from another transfer
// cannot open this one.
func (s *Server) codeAccessAllowed(r *http.Request, devices map[string]struct{}) bool {
	if !s.security.Load() || s.isLocal(r) {
		return true
	}
	if len(devices) == 0 {
		return false
	}
	cookie, err := r.Cookie(deviceCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	if _, ok := devices[cookie.Value]; !ok {
		return false
	}
	return s.trust.Valid(cookie.Value, s.session.Token())
}

func (s *Server) newAttemptValue() string {
	id := drops.NewID()
	mac := hmac.New(sha256.New, s.attemptSecret)
	mac.Write([]byte(id))
	return id + "." + hex.EncodeToString(mac.Sum(nil)[:16])
}

func (s *Server) validAttemptValue(value string) bool {
	id, signature, ok := strings.Cut(value, ".")
	if !ok || len(id) < 16 || len(id) > 64 || len(signature) != 32 {
		return false
	}
	mac := hmac.New(sha256.New, s.attemptSecret)
	mac.Write([]byte(id))
	expected := hex.EncodeToString(mac.Sum(nil)[:16])
	return hmac.Equal([]byte(signature), []byte(expected))
}

// pinKey returns the budget key for this phone. A browser gets a signed,
// opaque cookie on its first gate request; the source IP is only a fallback
// for clients that do not keep cookies. A blocked fallback address is not
// given a fresh cookie, so it keeps its cooldown until the fallback expires.
func (s *Server) pinKey(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(attemptCookie); err == nil {
		value := strings.TrimSpace(cookie.Value)
		if s.validAttemptValue(value) {
			return "phone:" + value
		}
	}

	ipKey := "ip:" + clientIP(r)
	if blocked, _, _ := s.pinGuard.status(ipKey); blocked {
		return ipKey
	}
	http.SetCookie(w, &http.Cookie{
		Name:     attemptCookie,
		Value:    s.newAttemptValue(),
		Path:     "/",
		MaxAge:   int((24 * time.Hour).Seconds()),
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return ipKey
}

func (s *Server) dropAccessAllowed(r *http.Request, drop drops.Drop) bool {
	if !s.security.Load() || s.isLocal(r) {
		return true
	}
	return drop.Unlocked && s.codeAccessAllowed(r, drop.Devices)
}

func (s *Server) receiveAccessAllowed(r *http.Request, request inbox.Request) bool {
	if !s.security.Load() || s.isLocal(r) {
		return true
	}
	return request.Unlocked && s.codeAccessAllowed(r, request.Devices)
}

// writePINRequired is the answer for a phone that has not proved this code.
// A temporary block belongs to one phone; the code itself is never locked.
func writePINRequired(w http.ResponseWriter, attemptsLeft int, blocked bool, retryAfter time.Duration) {
	if blocked {
		payload := map[string]any{
			"ok":            false,
			"security":      true,
			"blocked":       true,
			"attempts_left": 0,
			"error":         "too many attempts on this phone",
		}
		if retryAfter > 0 {
			payload["retry_after"] = int(retryAfter.Seconds())
		}
		writeJSON(w, http.StatusTooManyRequests, payload)
		return
	}
	payload := map[string]any{
		"ok":            false,
		"security":      true,
		"attempts_left": attemptsLeft,
		"error":         "pin required",
	}
	writeJSON(w, http.StatusUnauthorized, payload)
}

// allowDrop is the common read gate for every phone-visible drop route.
// Expiry and security are separate answers: 410 makes the phone stop, while a
// 401/429 keeps the PIN or this phone's cooldown screen meaningful.
func (s *Server) allowDrop(w http.ResponseWriter, r *http.Request, id string) (drops.Drop, bool) {
	drop, ok := s.drops.Get(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return drops.Drop{}, false
	}
	if !s.dropAccessAllowed(r, drop) {
		blocked, attemptsLeft, retryAfter := s.pinGuard.status(s.pinKey(w, r))
		writePINRequired(w, attemptsLeft, blocked, retryAfter)
		return drops.Drop{}, false
	}
	return drop, true
}

func (s *Server) allowReceive(w http.ResponseWriter, r *http.Request, id string) (inbox.Request, bool) {
	request, ok := s.inbox.Get(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return inbox.Request{}, false
	}
	if !s.receiveAccessAllowed(r, request) {
		blocked, attemptsLeft, retryAfter := s.pinGuard.status(s.pinKey(w, r))
		writePINRequired(w, attemptsLeft, blocked, retryAfter)
		return inbox.Request{}, false
	}
	return request, true
}

func (s *Server) dropGatePayload(drop drops.Drop) map[string]any {
	return map[string]any{
		"scanned":  drop.Scanned,
		"scans":    drop.Scans,
		"unlocked": drop.Unlocked,
		"devices":  len(drop.Devices),
	}
}

func (s *Server) receiveGatePayload(request inbox.Request) map[string]any {
	return map[string]any{
		"scanned":  request.Scanned,
		"scans":    request.Scans,
		"unlocked": request.Unlocked,
		"devices":  len(request.Devices),
	}
}
