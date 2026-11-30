// Loopback trust, header policy and JSON writers.

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// local registers a loopback-only route and records its pattern. The record
// lets one test walk every local route, so a new route cannot be added
// without proving it refuses a foreign peer, Host, Origin or forwarded
// request.
func (s *Server) local(pattern string, handler http.HandlerFunc) {
	s.localRoutes = append(s.localRoutes, pattern)
	s.mux.HandleFunc(pattern, s.localOnly(handler))
}

func (s *Server) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isLocal(r) || !s.hostAllowed(r.Host) || !s.originAllowed(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "local only"})
			return
		}
		next(w, r)
	}
}

func (s *Server) isLocal(r *http.Request) bool {
	// A loopback reverse proxy still has RemoteAddr 127.0.0.1. Treat any
	// forwarded identity as remote: local-only routes must never be reachable
	// through a proxy by accident.
	if r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// hostAllowed blocks DNS rebinding and arbitrary Host headers. The app is
// deliberately reached by a loopback literal, the LAN IP it advertises, or
// localhost; a page on another origin cannot claim one of those names.
func (s *Server) hostAllowed(hostport string) bool {
	host := hostport
	if parsed, _, err := net.SplitHostPort(hostport); err == nil {
		host = parsed
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	if parsed, err := url.Parse(s.base()); err == nil && strings.EqualFold(host, parsed.Hostname()) {
		return true
	}
	if name, err := os.Hostname(); err == nil {
		short := strings.TrimSuffix(strings.ToLower(name), ".local")
		if strings.EqualFold(host, short) || strings.EqualFold(host, short+".local") {
			return true
		}
	}
	return false
}

func (s *Server) originAllowed(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Native tray and curl are loopback clients without an Origin. A browser
		// still sends Sec-Fetch-Site on a cross-site GET, which the check above
		// rejects; same-origin image and fetch requests remain local.
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return s.hostAllowed(parsed.Host)
}

func decodeHeader(value string) string {
	if value == "" {
		return ""
	}
	decoded, err := url.QueryUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// writeStatic serves an embedded text asset with an ETag, so a returning
// phone or window revalidates with a 304 instead of downloading the same
// script again. The content type and the no-cache policy travel together so
// an update is never hidden behind a stale cache.
func writeStatic(w http.ResponseWriter, r *http.Request, body []byte, contentType string) {
	sum := sha256.Sum256(body)
	// Weak for the same reason as writeJSONETag: withCompression may serve
	// these bytes gzipped or untouched depending on Accept-Encoding.
	etag := `W/"` + hex.EncodeToString(sum[:8]) + `"`
	header := w.Header()
	header.Set("Content-Type", contentType)
	header.Set("Cache-Control", "no-cache")
	header.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(body)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

// writeJSONETag lets the desktop poll cheaply: the body is only sent when
// the state really changed, while still carrying no-store so a stale copy
// cannot be reused by the browser cache.
func writeJSONETag(w http.ResponseWriter, r *http.Request, status int, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "encode failed"})
		return
	}
	sum := sha256.Sum256(raw)
	// Weak on purpose: the same JSON may be served gzipped or identity, and a
	// strong validator would have to differ per Content-Encoding.
	etag := `W/"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-store")
	if strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(raw)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
