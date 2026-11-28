// Embedded assets: the shared icon, theme and fonts.

package server

import (
	"io/fs"
	"net/http"

	"github.com/PedroNascimento09/handdrop"
)

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(handdrop.IconSVG)
}

func (s *Server) handleThemeCSS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.ThemeCSS, "text/css; charset=utf-8")
}

func (s *Server) handleThemeJS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.ThemeJS, "text/javascript; charset=utf-8")
}

func (s *Server) handleFont(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		font, err := fs.ReadFile(handdrop.FontsFS, "frontend/fonts/"+name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Write(font)
	}
}
