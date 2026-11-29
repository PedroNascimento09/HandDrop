package appui

import "testing"

func TestDebugHot2(t *testing.T) {
	pinClock(t)
	w := proofWindow(paneSettings, true)
	frame := proofFrame(t, w, 1000, 680, 1)
	for _, spot := range frame.audit.hotspots {
		t.Logf("%s %+v", spot.id, spot.box)
	}
}
