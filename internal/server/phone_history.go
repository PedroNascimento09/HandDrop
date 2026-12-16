package server

import (
	"io/fs"
	"net/http"
	"os"

	"github.com/PedroNascimento09/handdrop"
)

// phoneHistoryRow is the phone-safe form of a history entry: no PC paths,
// no destination folder. The phone can see what arrived, when, how big and
// whether it is still on the PC. It cannot open or copy a PC path.
type phoneHistoryRow struct {
	At     any    `json:"at"`
	Name   string `json:"name"`
	Rel    string `json:"rel,omitempty"`
	Size   int64  `json:"size"`
	Type   string `json:"type,omitempty"`
	Source string `json:"source,omitempty"`
	Exists bool   `json:"exists"`
}

// handlePhoneHistory lists what this PC received. Only a linked phone may
// read it; the response carries no path and no folder.
func (s *Server) handlePhoneHistory(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.phoneDevice(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "not linked"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}
	if s.history == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": 0, "entries": []phoneHistoryRow{}})
		return
	}
	entries, err := s.history.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not read history"})
		return
	}
	rows := make([]phoneHistoryRow, 0, len(entries))
	for _, entry := range entries {
		_, statErr := os.Stat(entry.Path)
		rows = append(rows, phoneHistoryRow{
			At:     entry.At,
			Name:   entry.Name,
			Rel:    entry.Rel,
			Size:   entry.Size,
			Type:   entry.Type,
			Source: entry.Source,
			Exists: statErr == nil,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(rows), "entries": rows})
}

// handlePhoneHistoryPage serves the linked phone's history page.
func (s *Server) handlePhoneHistoryPage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.PhoneFS, "frontend/phone/history.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}
