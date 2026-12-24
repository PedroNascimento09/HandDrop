//go:build windows

package appui

import "testing"

func TestUpdateDialogShowsProgressThenRestart(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.state.Update = &updateInfo{
		Available:  true,
		Current:    "0.1.2",
		Version:    "0.1.3",
		CanInstall: true,
	}
	w.updatePrompt = true

	w.updateState = downloadState{Stage: "downloading", Downloaded: 1 << 20, Total: 5 << 20}
	frame := proofFrame(t, w, 1000, 680, 1)
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	for _, want := range []string{"DOWNLOADING UPDATE", "HandDrop 0.1.3", "1.0 MB of 5.0 MB", "DOWNLOADING…"} {
		if !seen[want] {
			t.Fatalf("the downloading dialog never drew %q", want)
		}
	}
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if ids["update:now"] || ids["update:restart"] {
		t.Fatalf("a download in flight still offered a button: %v", ids)
	}

	w.updateState = downloadState{Stage: "ready", Ready: true, Downloaded: 5 << 20, Total: 5 << 20}
	frame = proofFrame(t, w, 1000, 680, 1)
	seen = map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	for _, want := range []string{"READY TO RESTART", "Downloaded and verified · 5.0 MB", "Restart now"} {
		if !seen[want] {
			t.Fatalf("the ready dialog never drew %q", want)
		}
	}
	ids = map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if !ids["update:restart"] {
		t.Fatalf("the ready dialog has no Restart control: %v", ids)
	}

	w.updateState = downloadState{Stage: "failed", Error: "the connection dropped"}
	frame = proofFrame(t, w, 1000, 680, 1)
	seen = map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	for _, want := range []string{"UPDATE FAILED", "the connection dropped", "Try again"} {
		if !seen[want] {
			t.Fatalf("the failed dialog never drew %q", want)
		}
	}
	ids = map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if !ids["update:now"] {
		t.Fatalf("the failed dialog has no retry control: %v", ids)
	}
}

// A local build shows the warning in the footer and the masthead, and the
// update door is gone so a published installer cannot replace it.
func TestLocalBuildHidesTheUpdateDoor(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.state.LocalBuild = true
	frame := proofFrame(t, w, 1000, 680, 1)
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	if !seen["Local build — updates are off."] {
		t.Fatalf("the settings footer never warns about the local build: %v", seen)
	}
	if !seen["v"+w.state.Version+" · Local build"] {
		t.Fatalf("the masthead does not mark the local build: %v", seen)
	}
	for _, spot := range frame.audit.hotspots {
		if spot.id == "settings:update" {
			t.Fatal("a local build still offers Check for updates")
		}
	}

	w = proofWindow(paneSettings, false)
	frame = proofFrame(t, w, 1000, 680, 1)
	found := false
	for _, spot := range frame.audit.hotspots {
		found = found || spot.id == "settings:update"
	}
	if !found {
		t.Fatal("a release build lost its Check for updates control")
	}
}

func TestUpdateProgressMirrorsTheBackgroundDownload(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.updatePrompt = true

	w.applyUpdateProgress(map[string]any{
		"stage":      "downloading",
		"downloaded": float64(1 << 20),
		"total":      float64(5 << 20),
		"ready":      false,
	})
	if w.updateState.Stage != "downloading" || w.updateState.Downloaded != 1<<20 || w.updateState.Total != 5<<20 || w.updateState.Ready {
		t.Fatalf("downloading progress not mirrored: %+v", w.updateState)
	}

	w.applyUpdateProgress(map[string]any{
		"stage":      "ready",
		"downloaded": float64(5 << 20),
		"total":      float64(5 << 20),
		"ready":      true,
	})
	if w.updateState.Stage != "ready" || !w.updateState.Ready || w.updateState.Downloaded != 5<<20 {
		t.Fatalf("verified installer not mirrored as ready: %+v", w.updateState)
	}
}
