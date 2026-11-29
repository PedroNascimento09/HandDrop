//go:build windows

package appui

import (
	"math"
	"unsafe"
)

// The entrance is intentionally short: a fade from the paper colour and a
// small lift, eased out. It is enough to make the window feel placed on the
// desktop rather than switched on. The window is ordinary (not layered) again
// as soon as the animation ends, so DWM keeps its rounded corners and shadow.
const (
	entranceTimerID = 1
	entranceSteps   = 18
	entranceAlpha   = 2 // LWA_ALPHA

	gwlExStyle  = ^uintptr(19) // GWL_EXSTYLE (-20) as the pointer-sized value Win32 expects
	wsExLayered = 0x00080000

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpFrameChanged = 0x0020

	spiGetClientAreaAnimation = 0x1042
)

// prepareEntrance makes a restored window invisible before Windows restores
// it, so a minimized window never flashes its fully painted frame before the
// fade begins. It is called from the tray thread; only the layered bits are
// touched, and the window thread still owns the timer and the final reveal.
func prepareEntrance(handle uintptr) {
	if handle == 0 || !clientAnimationsEnabled() {
		return
	}
	style, _, _ := procGetWindowLongPtrW.Call(handle, gwlExStyle)
	if style&wsExLayered == 0 {
		procSetWindowLongPtrW.Call(handle, gwlExStyle, style|wsExLayered)
	}
	procSetLayeredWindowAttributes.Call(handle, 0, 0, entranceAlpha)
}

func (w *Window) beginEntrance() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if !clientAnimationsEnabled() {
		return
	}

	var frame rect
	ok, _, _ := procGetWindowRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&frame)))
	if ok == 0 || frame.right <= frame.left || frame.bottom <= frame.top {
		return
	}

	lift := int32(math.Round(12 * float64(w.currentDPI()) / 96))
	if w.isMaximized() {
		lift = 0
	}

	style, _, _ := procGetWindowLongPtrW.Call(uintptr(w.hwnd), gwlExStyle)
	if style&wsExLayered == 0 {
		procSetWindowLongPtrW.Call(uintptr(w.hwnd), gwlExStyle, style|wsExLayered)
	}
	procSetLayeredWindowAttributes.Call(uintptr(w.hwnd), 0, 0, entranceAlpha)

	w.mu.Lock()
	w.entranceActive = true
	w.entranceFrame = 0
	w.entranceTarget = frame
	w.entranceLift = lift
	w.mu.Unlock()

	procSetWindowPos.Call(
		uintptr(w.hwnd), 0,
		uintptr(frame.left), uintptr(frame.top+lift),
		uintptr(frame.right-frame.left), uintptr(frame.bottom-frame.top),
		swpNoZOrder|swpNoActivate,
	)
	procSetTimer.Call(uintptr(w.hwnd), entranceTimerID, 16, 0)
}

func (w *Window) stepEntrance() {
	if w == nil || w.hwnd == 0 {
		return
	}

	w.mu.Lock()
	if !w.entranceActive {
		w.mu.Unlock()
		return
	}
	frame := w.entranceFrame + 1
	target := w.entranceTarget
	lift := w.entranceLift
	w.entranceFrame = frame
	w.mu.Unlock()

	progress := float64(frame) / entranceSteps
	if progress > 1 {
		progress = 1
	}
	eased := 1 - math.Pow(1-progress, 3)
	alpha := uintptr(math.Round(255 * eased))
	y := target.top + int32(math.Round(float64(lift)*(1-eased)))

	procSetLayeredWindowAttributes.Call(uintptr(w.hwnd), 0, alpha, entranceAlpha)
	procSetWindowPos.Call(
		uintptr(w.hwnd), 0,
		uintptr(target.left), uintptr(y),
		0, 0,
		swpNoZOrder|swpNoActivate|swpNoSize,
	)
	procInvalidateRect.Call(uintptr(w.hwnd), 0, 0)

	if progress >= 1 {
		w.finishEntrance()
	}
}

func (w *Window) finishEntrance() {
	if w == nil || w.hwnd == 0 {
		return
	}

	w.mu.Lock()
	if !w.entranceActive {
		w.mu.Unlock()
		return
	}
	target := w.entranceTarget
	w.entranceActive = false
	w.mu.Unlock()

	procKillTimer.Call(uintptr(w.hwnd), entranceTimerID)
	procSetLayeredWindowAttributes.Call(uintptr(w.hwnd), 0, 255, entranceAlpha)
	procSetWindowPos.Call(
		uintptr(w.hwnd), 0,
		uintptr(target.left), uintptr(target.top),
		uintptr(target.right-target.left), uintptr(target.bottom-target.top),
		swpNoZOrder|swpNoActivate|swpFrameChanged,
	)

	style, _, _ := procGetWindowLongPtrW.Call(uintptr(w.hwnd), gwlExStyle)
	if style&wsExLayered != 0 {
		procSetWindowLongPtrW.Call(uintptr(w.hwnd), gwlExStyle, style&^wsExLayered)
		procSetWindowPos.Call(
			uintptr(w.hwnd), 0, 0, 0, 0, 0,
			swpNoZOrder|swpNoActivate|swpNoMove|swpNoSize|swpFrameChanged,
		)
	}
	w.applyRoundedCorners()
}

func (w *Window) currentDPI() int32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dpi < 96 {
		return 96
	}
	return w.dpi
}

func clientAnimationsEnabled() bool {
	enabled := int32(1)
	procSystemParametersInfoW.Call(
		spiGetClientAreaAnimation,
		0,
		uintptr(unsafe.Pointer(&enabled)),
		0,
	)
	return enabled != 0
}
