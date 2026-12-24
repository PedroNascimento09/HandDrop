// Update checks and the one-click installer. The desktop window reads the
// cached result from /api/state; nothing here downloads until the user asks.
package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/update"
	"github.com/PedroNascimento09/handdrop/internal/version"
)

const updateEvery = 15 * time.Minute

// errLocalBuild is the answer every update action gives on a local build. A
// published installer would replace the local changes with the release.
var errLocalBuild = errors.New("This is a local build. Automatic updates are off.")

func localUpdate() *update.Info {
	return &update.Info{Current: Version, Local: true}
}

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
			// The Settings switch stops the background question to GitHub.
			// The manual "Check for updates" link still asks on demand.
			if s.updateCheck.Load() {
				s.refreshUpdate(ctx)
			}
			timer.Reset(updateEvery)
		}
	}
}

func (s *Server) refreshUpdate(parent context.Context) {
	if version.IsLocal() {
		s.updateMu.Lock()
		s.updateRelease = localUpdate()
		s.updateProgress = update.Progress{}
		s.updateInstaller = ""
		s.updateInstallerVersion = ""
		s.updateError = ""
		s.updateMu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	info, err := update.Check(ctx, &http.Client{Timeout: 20 * time.Second}, Version)
	s.updateMu.Lock()
	if err == nil {
		// A new release invalidates any installer prepared for the old one.
		if s.updateRelease == nil || s.updateRelease.Version != info.Version {
			s.updateProgress = update.Progress{}
			s.updateInstaller = ""
			s.updateInstallerVersion = ""
			s.updateError = ""
		}
		s.updateRelease = info
	}
	s.updateMu.Unlock()
	if err == nil && info != nil && info.Available && info.CanInstall {
		go s.autoPrepare(info)
	}
}

// autoPrepare downloads and verifies the new installer in the background as
// soon as a release has one, so the update card only waits for the restart.
func (s *Server) autoPrepare(info *update.Info) {
	if version.IsLocal() || info == nil || runtime.GOOS != "windows" {
		return
	}
	if _, _, err := s.prepareUpdate(info); err != nil {
		log.Printf("update download: %v", err)
	}
}

func (s *Server) setUpdateProgress(progress update.Progress, message string) {
	s.updateMu.Lock()
	s.updateProgress = progress
	s.updateError = message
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
	if version.IsLocal() {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": errLocalBuild.Error()})
		return
	}
	info := s.updateSnapshot()
	if info == nil || !info.Available || !info.CanInstall {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "There is no installer ready for this update yet.",
		})
		return
	}
	_, size, err := s.prepareUpdate(info)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stage": update.StageReady, "version": info.Version, "downloaded": size, "total": size})
}

// prepareUpdate downloads and verifies the installer once per release. The
// background download and the Update now button share it: whoever arrives
// second sees the verified file instead of starting the download again.
func (s *Server) prepareUpdate(info *update.Info) (string, int64, error) {
	if version.IsLocal() {
		return "", 0, errLocalBuild
	}
	s.updateApplyMu.Lock()
	defer s.updateApplyMu.Unlock()

	// Downloading twice for the same release is pointless. If the verified
	// installer is already on disk, report ready without touching the network.
	s.updateMu.RLock()
	prepared := s.updateInstaller
	preparedVersion := s.updateInstallerVersion
	s.updateMu.RUnlock()
	if prepared != "" && preparedVersion == info.Version {
		if stat, statErr := os.Stat(prepared); statErr == nil && stat.Mode().IsRegular() {
			s.setUpdateProgress(update.Progress{Stage: update.StageReady, Downloaded: stat.Size(), Total: stat.Size()}, "")
			return prepared, stat.Size(), nil
		}
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	directory := filepath.Join(cache, "HandDrop", "updates")

	s.updateMu.Lock()
	s.updateInstaller = ""
	s.updateInstallerVersion = ""
	s.updateError = ""
	s.updateProgress = update.Progress{Stage: update.StageChecking}
	s.updateMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	installer, err := update.Prepare(ctx, &http.Client{Timeout: 10 * time.Minute}, info, directory, func(progress update.Progress) {
		s.setUpdateProgress(progress, "")
	})
	if err != nil {
		s.setUpdateProgress(update.Progress{Stage: update.StageFailed}, err.Error())
		return "", 0, err
	}

	size := int64(0)
	if stat, statErr := os.Stat(installer); statErr == nil {
		size = stat.Size()
	}
	s.updateMu.Lock()
	s.updateInstaller = installer
	s.updateInstallerVersion = info.Version
	s.updateProgress = update.Progress{Stage: update.StageReady, Downloaded: size, Total: size}
	s.updateError = ""
	s.updateMu.Unlock()
	return installer, size, nil
}

func (s *Server) handleUpdateProgress(w http.ResponseWriter, r *http.Request) {
	s.updateMu.RLock()
	progress := s.updateProgress
	message := s.updateError
	version := s.updateInstallerVersion
	ready := s.updateInstaller != "" && version != "" && s.updateRelease != nil && version == s.updateRelease.Version
	s.updateMu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"stage":      progress.Stage,
		"downloaded": progress.Downloaded,
		"total":      progress.Total,
		"error":      message,
		"ready":      ready,
		"version":    version,
	})
}

func (s *Server) handleUpdateRestart(w http.ResponseWriter, r *http.Request) {
	if version.IsLocal() {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": errLocalBuild.Error()})
		return
	}
	s.updateApplyMu.Lock()
	defer s.updateApplyMu.Unlock()

	s.updateMu.RLock()
	installer := s.updateInstaller
	version := s.updateInstallerVersion
	info := s.updateRelease
	s.updateMu.RUnlock()
	if installer == "" || version == "" || info == nil || version != info.Version {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "The update is not downloaded yet.",
		})
		return
	}
	if _, err := os.Stat(installer); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "The downloaded installer is missing. Download it again.",
		})
		return
	}
	if err := update.Launch(installer); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.setUpdateProgress(update.Progress{Stage: update.StageRestarting}, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
