//go:build windows

package appui

import (
	"strings"
	"syscall"
	"unsafe"
)

// The window has no native caption. The masthead is the caption: its spare
// pixels drag the window, its right side carries minimize, maximize and close,
// and the edges still resize. This file owns that non-client behaviour and the
// HICON the taskbar shows.
const (
	chromeButtonW = 38
	chromeButtonH = 30
	chromeTop     = 13
)

// windowWorkArea is the monitor's usable rectangle, including on a secondary
// display. A maximized borderless window must stop at the taskbar, not cover
// it just because the native frame is gone.
func windowWorkArea(hwnd syscall.Handle) rect {
	if procMonitorFromWindow.Find() == nil {
		monitor, _, _ := procMonitorFromWindow.Call(uintptr(hwnd), 2) // MONITOR_DEFAULTTONEAREST
		if monitor != 0 {
			info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
			if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
				if info.work.right > info.work.left && info.work.bottom > info.work.top {
					return info.work
				}
			}
		}
	}
	return workArea()
}

// nonClientHit turns the real pointer position into a caption, a resize edge or
// plain client pixels. Borderless windows otherwise lose every one of those.
func (w *Window) nonClientHit(lParam uintptr) uintptr {
	if w == nil || w.hwnd == 0 {
		return htClient
	}
	var p point
	p.x = int32(int16(lParam & 0xffff))
	p.y = int32(int16((lParam >> 16) & 0xffff))
	procScreenToClient.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&p)))

	var client rect
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&client)))
	if client.right <= 0 || client.bottom <= 0 {
		return htClient
	}

	zoom := w.clientZoom()
	if zoom <= 0 {
		zoom = 1
	}
	edge := max32(3, devicePixels(6, zoom))
	maximized := false
	if procIsZoomed.Find() == nil {
		if value, _, _ := procIsZoomed.Call(uintptr(w.hwnd)); value != 0 {
			maximized = true
		}
	}

	if !maximized {
		left := p.x < edge
		right := p.x >= client.right-edge
		top := p.y < edge
		bottom := p.y >= client.bottom-edge
		switch {
		case top && left:
			return htTopLeft
		case top && right:
			return htTopRight
		case bottom && left:
			return htBottomLeft
		case bottom && right:
			return htBottomRight
		case left:
			return htLeft
		case right:
			return htRight
		case top:
			return htTop
		case bottom:
			return htBottom
		}
	}

	// The masthead is the drag strip and the double-click target. Its buttons
	// must stay buttons, so they answer as client pixels before the caption.
	if p.y < devicePixels(56, zoom) {
		switch id := w.hotspotAt(p.x, p.y); {
		case strings.HasPrefix(id, "win:"), strings.HasPrefix(id, "theme:"):
			return htClient
		}
		return htCaption
	}
	return htClient
}

func (w *Window) isMaximized() bool {
	if w == nil || w.hwnd == 0 || procIsZoomed.Find() != nil {
		return false
	}
	value, _, _ := procIsZoomed.Call(uintptr(w.hwnd))
	return value != 0
}

// windowControls paints minimise, maximise and close at the masthead's right.
// It returns the left edge so the version label and the theme switch sit
// beside it. The three controls share one grammar: a disc appears under the
// pointer, and the glyph answers it — accent for the two that keep the window
// open, red for the one that does not. A bare 1px cross on a rounded square
// was the thing that read as an accident rather than a button.
func (w *Window) windowControls(hdc uintptr, width int32) int32 {
	right := width - 28
	left := right - chromeButtonW*3
	top, bottom := int32(chromeTop), int32(chromeTop+chromeButtonH)
	maximized := w.isMaximized()

	for index, id := range []string{"win:min", "win:max", "win:close"} {
		box := rect{left + int32(index)*chromeButtonW, top, left + int32(index+1)*chromeButtonW, bottom}
		cx, cy := box.centerX(), (box.top+box.bottom)/2
		color := inkSoft
		if id == "win:close" {
			color = ink
		}
		if w.hover == id {
			if id == "win:close" {
				circle(hdc, cx, cy, 15, bad)
				color = paper2
			} else {
				circle(hdc, cx, cy, 15, accentWash)
				color = accent
			}
		}
		// One device pixel: the two-pixel stroke read as a smudge at 100%.
		thick := max32(1, devicePixels(1, gdiZoom))
		switch id {
		case "win:min":
			fill(hdc, rect{cx - 5, cy + 4, cx + 6, cy + 4 + thick}, color)
		case "win:max":
			if maximized {
				// Restore: the sheet behind shows only its top and its outer
				// edge, the way the OS draws it — two full squares read as a
				// smudge at this size.
				fill(hdc, rect{cx - 1, cy - 5, cx + 5, cy - 5 + thick}, color)
				fill(hdc, rect{cx + 5 - thick, cy - 5, cx + 5, cy + 1}, color)
				fill(hdc, rect{cx - 4, cy - 1, cx + 2, cy - 1 + thick}, color)
				fill(hdc, rect{cx - 4, cy + 5 - thick, cx + 2, cy + 5}, color)
				fill(hdc, rect{cx - 4, cy - 1, cx - 4 + thick, cy + 5}, color)
				fill(hdc, rect{cx + 2 - thick, cy - 1, cx + 2, cy + 5}, color)
			} else {
				// A 10x10 square, centred on the same optical middle as the
				// cross beside it.
				fill(hdc, rect{cx - 4, cy - 5, cx + 5, cy - 5 + thick}, color)
				fill(hdc, rect{cx - 4, cy + 4, cx + 5, cy + 4 + thick}, color)
				fill(hdc, rect{cx - 4, cy - 5, cx - 4 + thick, cy + 4 + thick}, color)
				fill(hdc, rect{cx + 4, cy - 5, cx + 4 + thick, cy + 4 + thick}, color)
			}
		case "win:close":
			// A shade smaller than the squares: two diagonals read heavier than
			// an outline at the same span.
			crossMark(hdc, rect{cx - 4, cy - 4, cx + 5, cy + 5}, color, thick)
		}
		w.hit(id, box)
	}
	return left
}

// brandChrome draws the quiet version label, the theme switch and the window
// controls in one place, so their spacing cannot drift apart. The version is
// type, not a chip: it should be available without becoming a second status
// light beside the window buttons.
func (w *Window) brandChrome(hdc uintptr, width int32, state snapshot) {
	controlsLeft := w.windowControls(hdc, width)
	themeLeft := w.themeSwitch(hdc, state, controlsLeft-10)
	if state.Version == "" {
		return
	}
	label := "v" + state.Version
	wide := textWidth(hdc, label, w.fonts.monoBold)
	box := rect{themeLeft - 14 - wide, 15, themeLeft - 14, 43}
	if box.left <= 32+430 {
		return
	}
	color := muted
	if state.Update != nil && state.Update.Available {
		// A small accent dot says there is something new without turning the
		// version into a notification badge. The update card carries the rest.
		circle(hdc, box.left-9, 29, 3, accent)
		color = inkSoft
	}
	drawText(hdc, label, box, w.fonts.monoBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
	if state.Update != nil && state.Update.Available {
		// The dot is the notification; the version is the door to the card
		// that explains it, without a permanent banner anywhere.
		w.hit("settings:update", box)
	}
}

// The class and the taskbar share one cached pair of hand icons, decoded from
// the same artwork the tray, the executable and the pages use.
var classIcons [2]syscall.Handle

func windowIcons() (syscall.Handle, syscall.Handle) {
	if classIcons[iconBig] == 0 {
		classIcons[iconBig] = makeMarkIcon(64)
	}
	if classIcons[iconSmall] == 0 {
		classIcons[iconSmall] = makeMarkIcon(16)
	}
	return classIcons[iconBig], classIcons[iconSmall]
}
