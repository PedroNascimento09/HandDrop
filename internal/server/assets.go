// Embedded assets: the shared icon, theme and fonts.

package server

import (
	"io/fs"
	"net/http"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/brand"
)

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(handdrop.IconSVG)
}

func (s *Server) handleHand(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, brand.HandPNG, "image/png")
}

func (s *Server) handleIconPNG(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, brand.IconPNG, "image/png")
}

func (s *Server) handleIcon192PNG(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, brand.Icon192PNG, "image/png")
}

func (s *Server) handleTokensCSS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.TokensCSS, "text/css; charset=utf-8")
}

func (s *Server) handleThemeCSS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.ThemeCSS, "text/css; charset=utf-8")
}

func (s *Server) handleThemeJS(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	theme := s.cfg.Theme
	s.cfgMu.RUnlock()
	if theme != "dark" {
		theme = "light"
	}
	// The desktop theme wins when a phone page opens, so the hand-off arrives
	// in the same palette as the window that made the code. The page's own
	// toggle still works for the current visit; a reload follows the PC again.
	body := make([]byte, 0, len(handdrop.ThemeJS)+48)
	body = append(body, `window.HANDDROP_THEME="`+theme+`";`...)
	body = append(body, '\n')
	body = append(body, handdrop.ThemeJS...)
	writeStatic(w, r, body, "text/javascript; charset=utf-8")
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

// handleI18nJS serves the small engine every page loads. The catalogues live
// beside it so the engine stays readable as the language list grows.
func (s *Server) handleI18nJS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.I18nJS, "text/javascript; charset=utf-8")
}

func (s *Server) handleI18nLangsJS(w http.ResponseWriter, r *http.Request) {
	writeStatic(w, r, handdrop.I18nLangsJS, "text/javascript; charset=utf-8")
}
