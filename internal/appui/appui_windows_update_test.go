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
