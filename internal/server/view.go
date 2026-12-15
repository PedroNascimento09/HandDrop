// The local received-video viewer: a loopback page with a real scrubber, the
// original bytes and a rail that walks every video of the same batch.

package server

import (
	"io/fs"
	"net/http"

	"github.com/PedroNascimento09/handdrop"
)

func (s *Server) handleViewPage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.ViewFS, "frontend/view/index.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

func (s *Server) handleViewAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := fs.ReadFile(handdrop.ViewFS, "frontend/view/"+name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		writeStatic(w, r, body, contentType)
	}
}
