package server

import "net/http"

// pauseRefuses turns away every path that starts a new transfer while the
// window's pause switch is on. Downloads, saves and codes already open keep
// working: pausing stops new arrivals, it does not cut a hand-off in half.
func (s *Server) pauseRefuses(w http.ResponseWriter) bool {
	s.cfgMu.RLock()
	paused := s.cfg.Paused
	s.cfgMu.RUnlock()
	if !paused {
		return false
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"ok":     false,
		"paused": true,
		"error":  "The PC paused transfers. Turn them back on in HandDrop's Settings.",
	})
	return true
}
