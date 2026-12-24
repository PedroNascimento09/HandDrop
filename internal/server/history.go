package server

import (
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/history"
	"github.com/PedroNascimento09/handdrop/internal/session"
)

// historyPath keeps the list next to config.json, so it survives a restart
// with the rest of the user's settings and a test's isolated config.
func historyPath(tempDir string) string {
	if path, err := config.Path(); err == nil && path != "" {
		return filepath.Join(filepath.Dir(path), "history.jsonl")
	}
	return filepath.Join(tempDir, "history.jsonl")
}

// recordHistory is best effort: a full disk or a locked file must not fail a
// transfer that already reached its destination.
func (s *Server) recordHistory(files []session.File, folder, source string) {
	if s.history == nil || len(files) == 0 {
		return
	}
	entries := make([]history.Entry, 0, len(files))
	for _, file := range files {
		entries = append(entries, history.Entry{
			Name:   file.Name,
			Rel:    file.Rel,
			Path:   file.Path,
			Size:   file.Size,
			Type:   file.Type,
			Source: source,
			Folder: folder,
		})
	}
	if err := s.history.Add(entries); err != nil {
		log.Printf("history: %v", err)
	}
}

// handleHistoryPage is the PC's own page: local-only, because it lists paths.
func (s *Server) handleHistoryPage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.HistoryFS, "frontend/history/index.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

func (s *Server) handleHistoryAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := fs.ReadFile(handdrop.HistoryFS, "frontend/history/"+name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		writeStatic(w, r, body, contentType)
	}
}

type historyRow struct {
	history.Entry
	Exists bool `json:"exists"`
}

func (s *Server) handleHistoryAPI(w http.ResponseWriter, r *http.Request) {
	entries, err := s.history.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not read history"})
		return
	}
	rows := make([]historyRow, 0, len(entries))
	for _, entry := range entries {
		_, statErr := os.Stat(entry.Path)
		rows = append(rows, historyRow{Entry: entry, Exists: statErr == nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "count": len(rows), "folder": s.receiveFolder(), "entries": rows,
	})
}

// handleHistoryOpen only opens a path that this history recorded. It is not a
// general "run this path" endpoint, even on loopback.
func (s *Server) handleHistoryOpen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path   string `json:"path"`
		Reveal bool   `json:"reveal"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	entries, err := s.history.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not read history"})
		return
	}
	known := false
	for _, entry := range entries {
		if entry.Path == body.Path {
			known = true
			break
		}
	}
	if !known {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not in history"})
		return
	}
	// body.Path only opens after matching a history entry.
	// codeql[go/path-injection]
	if _, err := os.Stat(body.Path); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "missing"})
		return
	}
	if err := openPath(body.Path, body.Reveal); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not open"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleHistoryRemove forgets one path from the recorded list. The file on
// disk stays; the page only stops listing it.
func (s *Server) handleHistoryRemove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil ||
		strings.TrimSpace(body.Path) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request"})
		return
	}
	removed, err := s.history.Remove(body.Path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not update history"})
		return
	}
	if removed == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not in history"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": removed})
}

// handleHistoryClear empties the list. Received files stay where they are.
func (s *Server) handleHistoryClear(w http.ResponseWriter, r *http.Request) {
	if err := s.history.Clear(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not clear history"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// openPath opens the file itself or reveals it in the file manager.
func openPath(path string, reveal bool) error {
	switch runtime.GOOS {
	case "windows":
		if reveal {
			return exec.Command("explorer", "/select,"+path).Start()
		}
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	case "darwin":
		if reveal {
			return exec.Command("open", "-R", path).Start()
		}
		return exec.Command("open", path).Start()
	default:
		if reveal {
			return exec.Command("xdg-open", filepath.Dir(path)).Start()
		}
		return exec.Command("xdg-open", path).Start()
	}
}
