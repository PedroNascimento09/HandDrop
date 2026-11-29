// Update checks and the one-click installer. The desktop window reads the
// cached result from /api/state; nothing here downloads until the user asks.
package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/update"
)

const updateEvery = 15 * time.Minute

// WatchUpdates checks once shortly after startup and then every fifteen
// minutes. The first check is delayed so opening the window never waits on
// GitHub, and the short interval means a release installer attached a few
// minutes after its release does not have to wait for the next app launch.
func (s *Server) WatchUpdates(ctx context.Context) {
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.refreshUpdate(ctx)
			timer.Reset(updateEvery)
		}
	}
}

func (s *Server) refreshUpdate(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	info, err := update.Check(ctx, &http.Client{Timeout: 20 * time.Second}, Version)
	s.updateMu.Lock()
	if err == nil {
		s.updateRelease = info
	}
	s.updateMu.Unlock()
}

func (s *Server) updateSnapshot() *update.Info {
	s.updateMu.RLock()
	defer s.updateMu.RUnlock()
	if s.updateRelease == nil {
		return nil
	}
	copy := *s.updateRelease
	return &copy
}

func (s *Server) handleHotkeysPause(w http.ResponseWriter, r *http.Request) {
	s.suspendHotkeys(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleHotkeysResume(w http.ResponseWriter, r *http.Request) {
	s.suspendHotkeys(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	s.refreshUpdate(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "update": s.updateSnapshot()})
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	info := s.updateSnapshot()
	if info == nil || !info.Available || !info.CanInstall {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "There is no installer ready for this update yet.",
		})
		return
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	directory := filepath.Join(cache, "HandDrop", "updates")

	s.updateApplyMu.Lock()
	defer s.updateApplyMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	if err := update.Apply(ctx, &http.Client{Timeout: 10 * time.Minute}, info, directory); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
