package appui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDebugShots(t *testing.T) {
	pinClock(t)
	dir := filepath.Join(os.Getenv("TEMP"), "shots3")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, w *Window, width, height int32, zoom float64) {
		frame, err := w.renderOffscreen(width, height, zoom)
		if err != nil {
			t.Fatal(err)
		}
		if err := frame.save(filepath.Join(dir, name+".png")); err != nil {
			t.Fatal(err)
		}
	}
	settings := proofWindow(paneSettings, true)
	save("settings", settings, 1000, 680, 0)

	red := proofWindow(paneSettings, false)
	red.pinEditing = true
	red.pin = "123"
	red.pinInvalid = true
	red.notice = "Finish the six-digit PIN, or cancel it."
	red.noticeBad = true
	save("red", red, 1000, 680, 0)

	drop := proofWindow(paneSend, true)
	save("drop", drop, 1000, 680, 0)
	save("drop15", drop, 1500, 1020, 1.5)
}
