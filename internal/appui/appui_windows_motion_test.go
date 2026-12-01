//go:build windows

package appui

import "testing"

// With reduced motion the pane must be at its destination on the first frame
// and no timer may be left running.
func TestReducedMotionCutsOnTheFirstFrame(t *testing.T) {
	previous := animationsEnabled
	animationsEnabled = func() bool { return false }
	defer func() { animationsEnabled = previous }()

	w := &Window{}
	w.slideIn()
	if got := w.easedSlide(); got != 0 {
		t.Fatalf("reduced motion left the pane %dpx out", got)
	}
	motionMu.Lock()
	on := w.motionOn
	motionMu.Unlock()
	if on {
		t.Fatal("reduced motion started the animation clock")
	}
}

// The animation clock has to reach zero and switch itself off: a timer that
// never idles keeps waking the window for nothing.
func TestMotionSettlesAndStops(t *testing.T) {
	previous := animationsEnabled
	animationsEnabled = func() bool { return true }
	defer func() { animationsEnabled = previous }()

	w := &Window{}
	motionMu.Lock()
	w.slide = 1
	w.successPulse = 1
	w.motionOn = true
	motionMu.Unlock()

	if got := w.easedSlide(); got != 9 {
		t.Fatalf("a fresh slide should start 9px out, got %d", got)
	}
	frames := 0
	for ; frames < 60; frames++ {
		if w.stepMotionState() {
			frames++
			break
		}
	}
	motionMu.Lock()
	slide, pulse, on := w.slide, w.successPulse, w.motionOn
	motionMu.Unlock()
	if slide != 0 || pulse != 0 || on {
		t.Fatalf("motion did not settle: slide=%v pulse=%v on=%v", slide, pulse, on)
	}
	if frames == 0 || frames > 40 {
		t.Fatalf("the clock took %d frames to stop", frames)
	}
}
