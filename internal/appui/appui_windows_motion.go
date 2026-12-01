//go:build windows

package appui

import (
	"math"
	"sync"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

// One timer drives every animation in the window. It starts when something
// needs to move and kills itself at the last frame, so an idle window wakes
// for nothing. Reduced-motion hides are honoured by cutting straight to the
// end state instead of animating it.
const (
	motionTimerID = 20
	motionStep    = 16 // ms, ~60fps
)

// Notify is the window's one way to reach the shell. It is a variable so the
// app can wire the native balloon in and the UI package stays free of it.
var Notify func(title, body string)

// motionMu guards the animation clock alone. The paint path reads these while
// it already holds the window mutex, and a mutex is not reentrant.
var motionMu sync.Mutex

// animationsEnabled is the Windows "show animations" preference. It is a
// variable so the cut-immediately path can be checked without the shell.
var animationsEnabled = clientAnimationsEnabled

func (w *Window) startMotion() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if !animationsEnabled() {
		motionMu.Lock()
		w.slide = 0
		w.successPulse = 0
		w.motionOn = false
		motionMu.Unlock()
		return
	}
	motionMu.Lock()
	running := w.motionOn
	w.motionOn = true
	motionMu.Unlock()

	if !running {
		procSetTimer.Call(uintptr(w.hwnd), motionTimerID, motionStep, 0)
	}
}

// slideIn starts the tab transition: the new pane arrives from a few pixels
// to the right and settles.
func (w *Window) slideIn() {
	if w == nil {
		return
	}
	motionMu.Lock()
	w.slide = 1
	motionMu.Unlock()
	if !animationsEnabled() {
		// Reduced motion: the destination is the first frame.
		motionMu.Lock()
		w.slide = 0
		w.successPulse = 0
		w.motionOn = false
		motionMu.Unlock()
		return
	}
	w.startMotion()
}

// pulseSuccess marks the moment a transfer lands: the content area takes the
// signature colour for a beat and settles back to paper.
func (w *Window) pulseSuccess(count int) {
	if w == nil {
		return
	}
	motionMu.Lock()
	// The first paint only takes a reading: photos that were already there
	// when the window opened are not news, and pulsing for them framed the
	// whole pane on every start.
	changed := w.motionPrimed && count > w.lastReceived
	w.motionPrimed = true
	w.lastReceived = count
	if changed {
		w.successPulse = 1
	}
	motionMu.Unlock()
	if !changed {
		return
	}
	// The paint path must never block on the shell, and a proof render has no
	// business ringing the desktop either.
	if Notify != nil && w.hwnd != 0 && audit == nil {
		go Notify("HandDrop", "The photos landed in your folder.")
	}
	w.startMotion()
}

func (w *Window) stepMotion() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.stepMotionState() {
		procKillTimer.Call(uintptr(w.hwnd), motionTimerID)
	}
	procInvalidateRect.Call(uintptr(w.hwnd), 0, 0)
}

// stepMotionState advances the clock one frame and reports whether everything
// has come to rest. It touches no window handle, so the settle behaviour can
// be checked without a shell.
func (w *Window) stepMotionState() bool {
	motionMu.Lock()
	slide := w.slide - 0.3
	if slide < 0 {
		slide = 0
	}
	pulse := w.successPulse - 0.05
	if pulse < 0 {
		pulse = 0
	}
	w.slide = slide
	w.successPulse = pulse
	idle := slide == 0 && pulse == 0
	if idle {
		w.motionOn = false
	}
	motionMu.Unlock()
	return idle
}

// easedSlide is the pane offset in design units for this frame.
func (w *Window) easedSlide() int32 {
	motionMu.Lock()
	value := w.slide
	motionMu.Unlock()
	if value <= 0 {
		return 0
	}
	eased := 1 - math.Pow(1-value, 3)
	return int32(math.Round(eased * 9))
}

// pulseValue is how strong the success rim is this frame.
func (w *Window) pulseValue() float64 {
	motionMu.Lock()
	defer motionMu.Unlock()
	return w.successPulse
}

func init() {
	// The shell balloon lives in the native layer; the window only needs a
	// way to ask for one.
	Notify = native.Notify
}
