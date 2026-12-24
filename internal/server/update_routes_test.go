package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/update"
)

func TestHotkeyRoutesSuspendAndResume(t *testing.T) {
	h := newHarness(t)
	var paused []bool
	h.server.SetHotkeySuspender(func(p bool) { paused = append(paused, p) })

	if rec := h.local(http.MethodPost, "/api/hotkeys/pause", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("pause: %d %s", rec.Code, rec.Body.String())
	}
	if rec := h.local(http.MethodPost, "/api/hotkeys/resume", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body.String())
	}

	if len(paused) != 2 || !paused[0] || paused[1] {
		t.Fatalf("suspender calls = %v, want [true false]", paused)
	}
}

func TestUpdateApplyRefusesWithoutARelease(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/update/apply", nil, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("apply without a release: %d %s", rec.Code, rec.Body.String())
	}

	var reply struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	if reply.OK || reply.Error == "" {
		t.Fatalf("reply = %#v, want a explained refusal", reply)
	}
}

func TestLocalBuildTurnsUpdatesOff(t *testing.T) {
	h := newHarness(t)

	h.server.refreshUpdate(t.Context())
	info := h.server.updateSnapshot()
	if info == nil || !info.Local || info.Available || info.CanInstall {
		t.Fatalf("local build update state = %#v, want local and not available", info)
	}

	check := h.local(http.MethodPost, "/api/update/check", nil, nil)
	if check.Code != http.StatusOK {
		t.Fatalf("check: %d %s", check.Code, check.Body.String())
	}
	var reply struct {
		OK     bool `json:"ok"`
		Update *struct {
			Local     bool `json:"local"`
			Available bool `json:"available"`
		} `json:"update"`
	}
	if err := json.Unmarshal(check.Body.Bytes(), &reply); err != nil {
		t.Fatalf("check reply is not JSON: %v", err)
	}
	if !reply.OK || reply.Update == nil || !reply.Update.Local || reply.Update.Available {
		t.Fatalf("check reply = %#v, want a local build with no update", reply)
	}

	for _, path := range []string{"/api/update/apply", "/api/update/restart"} {
		rec := h.local(http.MethodPost, path, nil, nil)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s on a local build: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestStateReportsALocalBuild(t *testing.T) {
	h := newHarness(t)
	rec := h.local(http.MethodGet, "/api/state", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("state: %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		LocalBuild bool `json:"local_build"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	if !state.LocalBuild {
		t.Fatal("state does not mark this test binary as a local build")
	}
}

func TestUpdateRestartRefusesWithoutADownloadedInstaller(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/update/restart", nil, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("restart without an installer: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSetUpdateProgressRecordsTheStage(t *testing.T) {
	h := newHarness(t)

	h.server.setUpdateProgress(update.Progress{
		Stage:      update.StageDownloading,
		Downloaded: 3,
		Total:      9,
	}, "connection reset")

	h.server.updateMu.RLock()
	progress := h.server.updateProgress
	message := h.server.updateError
	h.server.updateMu.RUnlock()

	if progress.Stage != update.StageDownloading || progress.Downloaded != 3 || progress.Total != 9 {
		t.Fatalf("progress = %#v, want the values that were set", progress)
	}
	if message != "connection reset" {
		t.Fatalf("error = %q, want the failure that was set", message)
	}

	// A finished stage clears the failure, so a stale error cannot survive a
	// successful retry.
	h.server.setUpdateProgress(update.Progress{Stage: update.StageReady}, "")
	h.server.updateMu.RLock()
	progress, message = h.server.updateProgress, h.server.updateError
	h.server.updateMu.RUnlock()
	if progress.Stage != update.StageReady || message != "" {
		t.Fatalf("after a clean stage: progress = %#v, error = %q", progress, message)
	}
}
