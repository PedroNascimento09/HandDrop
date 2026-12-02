package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

// pauseReport is the one aggregate the desktop publishes. The server stores
// it opaquely and serves it to the phone; it never derives a second progress
// rule or a second percentage.
type pauseReport struct {
	Paused   bool   `json:"paused"`
	Draining bool   `json:"draining"`
	Percent  int    `json:"percent"`
	Drains   int    `json:"drains"`
	Episode  int    `json:"episode"`
	Line     string `json:"line"`
	Seq      uint64 `json:"seq"`
}

func (s *Server) handlePauseReport(w http.ResponseWriter, r *http.Request) {
	var report pauseReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&report); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid pause report"})
		return
	}
	if report.Percent < 0 || report.Percent > 100 || report.Drains < 0 || report.Episode < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid pause report"})
		return
	}
	report.Line = strings.TrimSpace(report.Line)
	if len(report.Line) > 160 {
		report.Line = report.Line[:160]
	}
	if !report.Paused {
		report.Draining, report.Percent, report.Drains, report.Episode, report.Line = false, 0, 0, 0, ""
	} else if report.Draining && report.Drains <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid pause report"})
		return
	} else if !report.Draining && (report.Drains != 0 || report.Percent != 0 || report.Episode != 0) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid pause report"})
		return
	}

	s.pauseMu.Lock()
	// The window can publish from overlapping polls. A late, older report
	// must not overwrite the newer one and make the phone jump backwards.
	if report.Seq < s.pauseReport.Seq {
		s.pauseMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	s.pauseReport = report
	s.pauseMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) pausePayload() map[string]any {
	s.cfgMu.RLock()
	paused := s.cfg.Paused
	s.cfgMu.RUnlock()
	s.pauseMu.Lock()
	report := s.pauseReport
	s.pauseMu.Unlock()
	if !paused || !report.Paused {
		report = pauseReport{}
	}
	return map[string]any{
		"paused":   report.Paused,
		"draining": report.Draining,
		"percent":  report.Percent,
		"drains":   report.Drains,
		"episode":  report.Episode,
		"line":     report.Line,
	}
}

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
