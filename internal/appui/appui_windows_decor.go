//go:build windows

package appui

import (
	"math"
	"syscall"
	"unsafe"
)

// Windows 11 can round a top-level window in the compositor, which also keeps
// its shadow and antialiasing. The older fallback is a window region; it is
// only used when the DWM attribute is unavailable, because a region cannot
// antialias its corners as cleanly.
const (
	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwcpRound                 = 2
)

var (
	dwmapi                    = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

func (w *Window) applyRoundedCorners() {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.mu.Lock()
	mode := w.cornerMode
	w.mu.Unlock()
	if mode != 0 {
		return
	}

	preference := int32(dwmwcpRound)
	result, _, _ := procDwmSetWindowAttribute.Call(
		uintptr(w.hwnd),
		uintptr(dwmwaWindowCornerPreference),
		uintptr(unsafe.Pointer(&preference)),
		unsafe.Sizeof(preference),
	)
	if int32(result) == 0 {
		w.mu.Lock()
		w.cornerMode = 1
		w.mu.Unlock()
		// DWM's rounded frame replaces any old region.
		procSetWindowRgn.Call(uintptr(w.hwnd), 0, 1)
		return
	}

	w.mu.Lock()
	w.cornerMode = 2
	w.mu.Unlock()
	w.applyCornerRegion()
}

func (w *Window) resizeDecor() {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.mu.Lock()
	mode := w.cornerMode
	w.mu.Unlock()
	if mode == 2 {
		w.applyCornerRegion()
	}
}

func (w *Window) applyCornerRegion() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.isMaximized() {
		procSetWindowRgn.Call(uintptr(w.hwnd), 0, 1)
		return
	}

	var client rect
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&client)))
	if client.right <= 0 || client.bottom <= 0 {
		return
	}
	zoom := w.clientZoom()
	if zoom <= 0 {
		zoom = 1
	}
	radius := int32(math.Round(12 * zoom))
	if radius < 6 {
		radius = 6
	}
	region, _, _ := procCreateRoundRectRgn.Call(
		0, 0,
		uintptr(client.right+1), uintptr(client.bottom+1),
		uintptr(radius*2), uintptr(radius*2),
	)
	if region == 0 {
		return
	}
	if ok, _, _ := procSetWindowRgn.Call(uintptr(w.hwnd), region, 1); ok == 0 {
		procDeleteObject.Call(region)
	}
}

// updateFrameDecor follows the page theme: the compositor's border and its
// dark-mode hint change with the paper, so a dark window does not keep a pale
// outline around it. It is called from compose, after the palette is applied.
func (w *Window) updateFrameDecor(theme string) {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.mu.Lock()
	if w.decorTheme == theme {
		w.mu.Unlock()
		return
	}
	w.decorTheme = theme
	w.mu.Unlock()

	dark := theme == "dark"
	darkMode := int32(0)
	if dark {
		darkMode = 1
	}
	procDwmSetWindowAttribute.Call(
		uintptr(w.hwnd),
		uintptr(dwmwaUseImmersiveDarkMode),
		uintptr(unsafe.Pointer(&darkMode)),
		unsafe.Sizeof(darkMode),
	)

	border := ruleStrong
	if dark {
		border = rule
	}
	borderColor := uint32(border)
	procDwmSetWindowAttribute.Call(
		uintptr(w.hwnd),
		uintptr(dwmwaBorderColor),
		uintptr(unsafe.Pointer(&borderColor)),
		unsafe.Sizeof(borderColor),
	)
}
