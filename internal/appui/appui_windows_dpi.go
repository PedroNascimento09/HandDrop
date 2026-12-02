//go:build windows

package appui

import (
	"sync"
	"syscall"
	"unsafe"
)

// A process that does not declare DPI awareness is rendered at 96 DPI and then
// stretched by the compositor, which is why small type looks soft on a 125% or
// 150% display. Everything here exists to draw at the display's real resolution
// and to keep doing so when the window moves between monitors.
const (
	wmDpiChanged            = 0x02E0
	wmDpiChangedAfterParent = 0x02E3
	wmGetMinMaxInfo         = 0x0024

	spiGetWorkArea = 0x0030
	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
	logPixelsX     = 88

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, which is -4.
	dpiAwarenessPerMonitorV2 = ^uintptr(3)
)

// pointerAt turns a window-message address into a pointer. vet warns about
// integers becoming pointers, which is right in general; here the address is one
// Windows just wrote into lParam and the struct is read immediately.
func pointerAt(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

var awareOnce sync.Once

// enableDPIAwareness must run before the first window is created.
func enableDPIAwareness() {
	awareOnce.Do(func() {
		if procSetProcessDpiAwarenessContext.Find() == nil {
			if ok, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2); ok != 0 {
				return
			}
		}
		if procSetProcessDPIAware.Find() == nil {
			procSetProcessDPIAware.Call()
		}
	})
}

// dpiForWindow reports the scale of the monitor the window is on, in dots per
// inch: 96 for 100%, 120 for 125%, 144 for 150%, and so on.
func dpiForWindow(hwnd syscall.Handle) int32 {
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(uintptr(hwnd)); dpi >= 96 {
			return int32(dpi)
		}
	}
	return screenDPI(hwnd)
}

// screenDPI is the pre-1607 fallback and the answer before a window exists.
func screenDPI(hwnd syscall.Handle) int32 {
	if hwnd == 0 && procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi >= 96 {
			return int32(dpi)
		}
	}
	dc, _, _ := procGetDC.Call(uintptr(hwnd))
	if dc == 0 {
		return 96
	}
	defer procReleaseDC.Call(uintptr(hwnd), dc)
	dpi, _, _ := procGetDeviceCaps.Call(dc, logPixelsX)
	if dpi < 96 {
		return 96
	}
	return int32(dpi)
}

// workArea is the part of the screen the taskbar leaves free.
func workArea() rect {
	var area rect
	if ok, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&area)), 0); ok == 0 {
		return rect{0, 0, 1920, 1080}
	}
	if area.right <= area.left || area.bottom <= area.top {
		return rect{0, 0, 1920, 1080}
	}
	return area
}

// scaleEnv forces the drawing scale: a display that says 150% can be proven
// without one, and an operator can override a misreported monitor.
const scaleEnv = "HANDDROP_SCALE"

// placementScale is the factor a new window is sized for: the forced scale when
// one was asked for, otherwise the monitor's.
func placementScale(forced float64) float64 {
	if forced > 0 {
		return forced
	}
	scale := float64(screenDPI(0)) / 96
	if scale < 0.5 {
		scale = 1
	}
	return scale
}

// initialPlacement centres a window of the design size at the display's scale,
// trimmed to what the screen actually offers, so a first run never opens half
// off-screen on a small or scaled display.
func initialPlacement(width, height int, forced float64, savedW, savedH, savedX, savedY int) (x, y, w, h int32) {
	area := workArea()
	scale := placementScale(forced)

	room := int32(48)
	availableW := area.right - area.left - room
	availableH := area.bottom - area.top - room

	// width and height are the client the layout expects. The custom caption
	// gives every window pixel to the client, so no frame is added around it.
	wantW := devicePixels(int32(width), scale)
	wantH := devicePixels(int32(height), scale)
	if savedW > 0 && savedH > 0 {
		// The saved size is already physical, so restoring it is exact at the
		// same scale and keeps the same area at a different one.
		wantW, wantH = int32(savedW), int32(savedH)
	}
	if minW := devicePixels(minDesignWidth, scale); wantW < minW {
		wantW = minW
	}
	if minH := devicePixels(minDesignHeight, scale); wantH < minH {
		wantH = minH
	}

	if savedW > 0 && savedH > 0 {
		// The size and the position are written together, so a saved size
		// makes even 0,0 a real position rather than "never placed".
		if monitor := placementArea(int32(savedX), int32(savedY), wantW, wantH); monitor.right > monitor.left {
			// Keep the whole window on the monitor it was left on. A display
			// that shrank between launches is handled by the same clamps.
			x, y = int32(savedX), int32(savedY)
			if x+wantW > monitor.right {
				x = monitor.right - wantW
			}
			if y+wantH > monitor.bottom {
				y = monitor.bottom - wantH
			}
			if x < monitor.left {
				x = monitor.left
			}
			if y < monitor.top {
				y = monitor.top
			}
			return x, y, wantW, wantH
		}
	}

	if wantW > availableW {
		wantW = availableW
	}
	if wantH > availableH {
		wantH = availableH
	}
	x = area.left + (area.right-area.left-wantW)/2
	y = area.top + (area.bottom-area.top-wantH)/2
	return x, y, wantW, wantH
}

// placementArea is the usable rectangle of the monitor a saved placement
// intersects. A zero rectangle means that display is gone, so the caller
// centres the window on the primary one instead of stranding it off-screen.
func placementArea(x, y, w, h int32) rect {
	if procMonitorFromRect.Find() != nil {
		return rect{}
	}
	bounds := rect{x, y, x + w, y + h}
	monitor, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&bounds)), 0) // MONITOR_DEFAULTTONULL
	if monitor == 0 {
		return rect{}
	}
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return rect{}
	}
	return info.work
}

// setDPI adopts a new monitor scale. Windows suggests the window rectangle that
// keeps the same physical size; honouring it is what stops the window keeping
// the old size when it is dragged to another display. Before the first drag,
// however, the suggested rectangle can arrive after the entrance with a
// surprising position (notably on per-monitor DPI displays). Keep the window's
// own centre in that phase and only adopt the suggested size.
func (w *Window) setDPI(dpi int32, suggested rect) {
	w.adoptDPI(dpi)

	w.mu.Lock()
	hwnd := w.hwnd
	moved := w.moved
	w.mu.Unlock()
	if hwnd == 0 {
		return
	}
	if suggested.right > suggested.left && suggested.bottom > suggested.top {
		if !moved {
			var current rect
			if ok, _, _ := procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&current))); ok != 0 && current.right > current.left && current.bottom > current.top {
				width := suggested.right - suggested.left
				height := suggested.bottom - suggested.top
				centreX := current.left + (current.right-current.left)/2
				centreY := current.top + (current.bottom-current.top)/2
				suggested.left = centreX - width/2
				suggested.top = centreY - height/2
				suggested.right = suggested.left + width
				suggested.bottom = suggested.top + height
			}
		}
		// The entrance finishes by restoring its saved rectangle. Let it finish
		// at the new scale and position instead of snapping back to the old one.
		w.mu.Lock()
		if w.entranceActive {
			w.entranceTarget = suggested
		}
		w.mu.Unlock()
		procSetWindowPos.Call(uintptr(hwnd), 0,
			uintptr(suggested.left), uintptr(suggested.top),
			uintptr(suggested.right-suggested.left), uintptr(suggested.bottom-suggested.top),
			swpNoZOrder|swpNoActivate)
	}
	w.repaint()
}

// adoptDPI is everything a scale change has to change inside the window: the
// new scale, glyphs cut for it, and no frame buffer left at the old size.
// WM_DPICHANGED arrives at setDPI, which calls this; the hot-scale proofs call
// it too, so the resize-and-repaint path and the measured path are the same
// code. Leaving a stale font cache or surface here is what would make the first
// frame after a monitor change the wrong scale.
func (w *Window) adoptDPI(dpi int32) {
	if dpi < 96 {
		dpi = 96
	}
	w.mu.Lock()
	w.dpi = dpi
	w.mu.Unlock()
	w.dropFonts()
	w.dropSurface()
}

// simulateDpiChange is the display-change hook the window probe uses. It is
// not a second implementation of a monitor move: it works out the suggested
// window rectangle from the client it was asked for and sends this very window
// the WM_DPICHANGED message that a real move sends, so windowProc's own case,
// setDPI and the resize-and-repaint path do all the work.
func (w *Window) simulateDpiChange(dpi, clientW, clientH int32) {
	if w.hwnd == 0 || clientW <= 0 || clientH <= 0 {
		return
	}
	var frame, client rect
	procGetWindowRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&frame)))
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&client)))
	frameW := (frame.right - frame.left) - (client.right - client.left)
	frameH := (frame.bottom - frame.top) - (client.bottom - client.top)
	suggested := rect{frame.left, frame.top, frame.left + clientW + frameW, frame.top + clientH + frameH}
	procSendMessageW.Call(uintptr(w.hwnd), wmDpiChanged,
		uintptr(uint32(dpi)|uint32(dpi)<<16), uintptr(unsafe.Pointer(&suggested)))
}

// minimumSize keeps the window from being resized into a state where the two
// columns collide. It is expressed in design units and converted with the
// monitor's scale, so the limit is the same physical size on every display.
func (w *Window) minimumSize(info uintptr) {
	if info == 0 {
		return
	}
	w.mu.Lock()
	dpi := w.dpi
	forced := w.forced
	w.mu.Unlock()
	scale := float64(dpi) / 96
	if forced > 0 {
		scale = forced
	}
	if scale <= 0 {
		scale = 1
	}

	size := (*minMaxInfo)(pointerAt(info))
	size.minTrack.x = devicePixels(minDesignWidth, scale)
	size.minTrack.y = devicePixels(minDesignHeight, scale)

	// A maximized borderless window must stop at the taskbar. The default
	// maximized rectangle belongs to the native frame we removed.
	area := windowWorkArea(w.hwnd)
	size.maxPosition.x = area.left
	size.maxPosition.y = area.top
	size.maxSize.x = area.right - area.left
	size.maxSize.y = area.bottom - area.top
}
