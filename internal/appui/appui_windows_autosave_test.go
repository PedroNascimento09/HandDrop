//go:build windows

package appui

import "testing"

// Auto-save is a real switch in Settings, under One ZIP file, with a label
// and a one-line hint; the frame audit in every language checks it fits.
func TestAutoSaveSwitchLivesInSettings(t *testing.T) {
	w := proofWindow(paneSettings, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := settingsHotspotSet(frame)
	if !ids["settings:autosave"] {
		t.Fatal("Settings has no Auto-save switch")
	}
	texts := settingsTextSet(frame)
	for _, want := range []string{"Auto-save", "Save each phone batch straight to the folder."} {
		if !texts[want] {
			t.Fatalf("Settings never wrote %q", want)
		}
	}
	for _, spot := range frame.audit.hotspots {
		if spot.id != "settings:autosave" {
			continue
		}
		centreX := spot.box.left + (spot.box.right-spot.box.left)/2
		centreY := spot.box.top + (spot.box.bottom-spot.box.top)/2
		if got := w.hotspotAt(centreX, centreY); got != "settings:autosave" {
			t.Fatalf("a click on the Auto-save switch lands on %q", got)
		}
	}
}
