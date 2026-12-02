//go:build windows && proofs

package appui

// The design proofs in docs/proofs/redesign are part of the review: they are
// how a change to the window is looked at without building and installing it.
// They used to be written by a throwaway test that lived for one session, so
// nobody could reproduce them and the committed images could drift away from
// the code with no way to tell.
//
// This file is that generator, behind its own tag so a normal `go test` never
// touches the repository:
//
//	go test ./internal/appui -tags proofs -run TestLookProofs
//
// They are rendered on the machine that owns the fonts the window asks for, so
// they are a review aid, not a CI pixel gate: two Windows installations can
// rasterise the same string a pixel apart.

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLookProofs(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "proofs", "redesign")
	// The folder is generated output, not source: it is not in the repository,
	// so the run creates it.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create proof folder: %v", err)
	}
	cases := []struct {
		name string
		pane pane
	}{
		{"send", paneSend},
		{"receive", paneReceive},
		{"settings", paneSettings},
	}
	for _, theme := range []string{"light", "dark"} {
		for _, item := range cases {
			w := proofWindow(item.pane, item.pane == paneSettings)
			w.state.Theme = theme
			if item.pane == paneSettings {
				now := clock()
				w.state.Pairs = []pair{
					{ID: "p1", Label: "iPhone", LastSeen: now.Add(-7 * time.Hour).Format(time.RFC3339)},
					{ID: "p2", Label: "iPhone", LastSeen: now.Add(-24 * time.Hour).Format(time.RFC3339)},
					{ID: "p3", Label: "Pixel 8", LastSeen: now.Add(-49 * time.Hour).Format(time.RFC3339)},
					{ID: "p4", Label: "Pixel 8 Pro", LastSeen: now.Add(-72 * time.Hour).Format(time.RFC3339)},
				}
			}
			frame := proofFrame(t, w, 1280, 900, 1)
			if err := frame.save(filepath.Join(dir, "look-"+item.name+"-"+theme+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
}
