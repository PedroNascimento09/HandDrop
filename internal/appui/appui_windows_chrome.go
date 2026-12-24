//go:build windows

package appui

import (
	"strings"
	"syscall"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/config"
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
		case strings.HasPrefix(id, "win:"), strings.HasPrefix(id, "theme:"), strings.HasPrefix(id, "lang:"):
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

// brandChrome draws the language chip, the quiet version label, the theme
// switch and the window controls in one place, so their spacing cannot drift
// apart. The version is type, not a chip: it should be available without
// becoming a second status light beside the window buttons. The language is
// the one preference that belongs here: a small rectangle beside the version
// opens the list, so changing language never needs a trip to Settings.
func (w *Window) brandChrome(hdc uintptr, width int32, state snapshot, langOpen bool) {
	controlsLeft := w.windowControls(hdc, width)
	themeLeft := w.themeSwitch(hdc, state, controlsLeft-10)
	if state.Version == "" {
		return
	}
	label := "v" + state.Version
	if state.LocalBuild {
		label += " · " + translateUI("Local build")
	}
	wide := textWidth(hdc, label, w.fonts.mono)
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
	drawText(hdc, label, box, w.fonts.mono, color, dtSingleLine|dtVCenter|dtNoPrefix)
	if state.Update != nil && state.Update.Available {
		// The dot is the notification; the version is the door to the card
		// that explains it, without a permanent banner anywhere.
		w.hit("settings:update", box)
	}
	if chip, ok := w.languageChipBox(hdc, box.left, state); ok {
		w.languageChip(hdc, chip, state.Language, langOpen)
	}
}

// languageCode is the language the window is showing. An empty saved choice
// means "follow the phone", so the window's own resolved locale answers.
func languageCode(saved string) string {
	if saved != "" {
		return saved
	}
	return uiLanguage()
}

// languageChipBox places the language rectangle to the left of the version
// label. ok is false when the masthead is too narrow for both.
func (w *Window) languageChipBox(hdc uintptr, versionLeft int32, state snapshot) (rect, bool) {
	name := uiLanguageName(languageCode(state.Language))
	wide := textWidth(hdc, name, w.fonts.smallBold) + 33
	box := rect{versionLeft - 18 - wide, 16, versionLeft - 18, 42}
	if box.left <= 32+300 {
		return rect{}, false
	}
	return box, true
}

// languageChipAt finds the chip's rectangle from the frame width alone, so the
// open menu can hang directly under it after the masthead has been painted.
func (w *Window) languageChipAt(hdc uintptr, width int32, state snapshot) (rect, bool) {
	if state.Version == "" {
		return rect{}, false
	}
	controlsLeft := width - 28 - chromeButtonW*3
	themeLeft := controlsLeft - 10 - 32
	wide := textWidth(hdc, "v"+state.Version, w.fonts.mono)
	versionLeft := themeLeft - 14 - wide
	if versionLeft <= 32+430 {
		return rect{}, false
	}
	return w.languageChipBox(hdc, versionLeft, state)
}

// languageChip is the small bordered rectangle in the masthead. It shows the
// language's own name so it needs no translation, with a chevron that promises
// a list rather than a cycle.
func (w *Window) languageChip(hdc uintptr, box rect, saved string, open bool) {
	name := uiLanguageName(languageCode(saved))
	fillColor, borderColor, textColor := paper2, ruleStrong, ink
	if w.hover == "lang:menu" || open {
		fillColor, borderColor, textColor = accentWash, accent, accent
	}
	panel(hdc, box, fillColor, borderColor, 8)
	nameWide := textWidth(hdc, name, w.fonts.smallBold)
	drawText(hdc, name, rect{box.left + 10, box.top, box.left + 10 + nameWide + 1, box.bottom},
		w.fonts.smallBold, textColor, dtSingleLine|dtVCenter|dtNoPrefix)
	ax := box.right - 15
	ay := (box.top+box.bottom)/2 - 1
	for i := int32(0); i < 4; i++ {
		fill(hdc, rect{ax - 4 + i, ay - 2 + i, ax + 4 - i, ay - 1 + i}, textColor)
	}
	w.hit("lang:menu", box)
}

// languageMenu is the list that drops under the chip: every shipped language
// by its own name, with the current one ticked. Each row is one hotspot, and
// the click handler closes and switches in the same frame.
func (w *Window) languageMenu(hdc uintptr, width, height int32, state snapshot, focus int) {
	chip, ok := w.languageChipAt(hdc, width, state)
	if !ok {
		return
	}
	codes := config.LanguageCodes
	active := languageCode(state.Language)
	const rowH, padX = int32(30), int32(12)
	widest := int32(0)
	for _, code := range codes {
		if wide := textWidth(hdc, uiLanguageName(code), w.fonts.bodyBold); wide > widest {
			widest = wide
		}
	}
	boxW := widest + 76
	boxH := int32(len(codes))*rowH + 12
	right := chip.right
	if right > width-32 {
		right = width - 32
	}
	left := right - boxW
	if left < 32 {
		left = 32
		right = left + boxW
	}
	top := int32(50)
	if top+boxH > height-24 {
		top = height - 24 - boxH
	}
	if top < 8 {
		top = 8
	}
	box := rect{left, top, right, top + boxH}
	panel(hdc, box, paper2, accentSoft, 12)
	y := top + 6
	for index, code := range codes {
		row := rect{box.left + 6, y, box.right - 6, y + rowH - 2}
		id := "lang:" + code
		name := uiLanguageName(code)
		labelBox := rect{row.left + 30, row.top, row.right - padX, row.bottom}
		switch {
		case code == active:
			panel(hdc, row, accentWash, accentWash, 8)
			drawTick(hdc, rect{row.left + 8, row.top + 9, row.left + 24, row.top + 23}, accent,
				max32(1, devicePixels(2, gdiZoom)))
			drawText(hdc, name, labelBox, w.fonts.bodyBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		case index == focus:
			// Keyboard highlight: a ring in the accent, so the pointer and the
			// arrow keys share one list.
			panel(hdc, row, accentWash, accent, 8)
			drawText(hdc, name, labelBox, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		default:
			if w.hover == id {
				panel(hdc, row, paper3, paper3, 8)
			}
			drawText(hdc, name, labelBox, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		}
		w.hit(id, row)
		y += rowH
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
