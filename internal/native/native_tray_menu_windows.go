//go:build windows

package native

import (
	"fmt"
	"log"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/config"
)

// The tray menu is a real popup window rather than TrackPopupMenu. A system
// menu cannot carry the hand mark, the paper palette, live shortcut labels or
// the quiet hover language used by the window; Windows draws it as a white
// list. This card is created on the tray thread and behaves like a menu:
// click outside, Escape and arrow keys all work.
const (
	menuClass          = "HandDropTrayMenu"
	menuW              = 304
	menuH              = 346
	menuPad            = 14
	menuRadius         = 18
	menuAnimID         = 1
	menuAnimSteps      = 10
	menuAnimLift       = 8
	menuOpenID         = 1
	menuSendID         = 2
	menuReceiveID      = 3
	menuFolderID       = 4
	menuQuitID         = 5
	menuPauseID        = 6
	menuRowLeft        = 8
	menuRowRight       = 8
	menuIconLeft       = 18
	menuLabelLeft      = 48
	menuRightLabel     = 18
	menuHeaderDividerY = 64
	menuOpenY          = 72
	menuOpenHeight     = 46
	menuFirstDividerY  = 124
	menuRowsY          = 132
	menuRowHeight      = 38
	menuSecondDividerY = 290
	menuQuitY          = 298
	menuQuitHeight     = 38
	menuStatusY        = 12
	menuStatusHeight   = 28
	// PAUSED is two characters wider than READY and the pill clips its text;
	// the extra room keeps the word whole at 100% and 150% scaling.
	menuStatusWidth  = 84
	menuChipX        = 14
	menuChipY        = 10
	menuChipSize     = 42
	menuTitleLeft    = 66
	menuKickerY      = 10
	menuKickerHeight = 14
	menuTitleY       = 24
	menuTitleHeight  = 25

	menuWmMouseMove      = 0x0200
	menuWmLButtonDown    = 0x0201
	menuWmLButtonUp      = 0x0202
	menuWmRButtonUp      = 0x0205
	menuWmActivate       = 0x0006
	menuWmCaptureChanged = 0x0215
	menuWmMouseActivate  = 0x0021
	menuWmKeyDown        = 0x0100
	menuWmTimer          = 0x0113
	menuWmDestroy        = 0x0002
	menuWmPaint          = 0x000F
	menuWmEraseBkgnd     = 0x0014
	menuWmNCHitTest      = 0x0084
	menuWaInactive       = 0
	menuVkUp             = 0x26
	menuVkDown           = 0x28
	menuVkHome           = 0x24
	menuVkEnd            = 0x23
	menuVkReturn         = 0x0D
	menuVkEscape         = 0x1B
	menuSwShowNormal     = 1
	menuCsDropShadow     = 0x00020000
	menuIdcArrow         = 32512
	menuSwpNoSize        = 0x0001
	menuSwpNoMove        = 0x0002
	menuSwpFrameChanged  = 0x0020
	menuGwlExStyle       = ^uintptr(19) // GWL_EXSTYLE (-20) for GetWindowLongPtrW
)

var (
	procLoadCursorW       = user32.NewProc("LoadCursorW")
	procGetDpiForSystem   = user32.NewProc("GetDpiForSystem")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
)

type trayMenuRow struct {
	id       uintptr
	label    string
	shortcut string
	icon     string
	box      rect
	bold     bool
	quiet    bool
}

type trayMenuLayout struct {
	width, height, pad, radius int32
	chip                       rect
	status, statusText         rect
	statusDot                  rect
	kicker, title              rect
	rows                       []trayMenuRow
	dividers                   []rect
	fonts                      trayMenuFonts
}

type trayMenuFonts struct {
	kicker, title, status, item, itemBold, shortcut, quit syscall.Handle
	scale                                                 float64
}

type trayMenuPalette struct {
	paper, hover, ink, soft, muted, rule, accent, accentWash, chip, chipRule uintptr
}

var (
	trayMenuWindow       syscall.Handle
	trayMenuCurrent      trayMenuLayout
	trayMenuColors       trayMenuPalette
	trayMenuFontsCurrent trayMenuFonts
	trayMenuHover        = -1
	trayMenuSelected     = -1
	trayMenuPressed      = -1
	trayMenuClosing      bool
	trayMenuAnimX        int32
	trayMenuAnimY        int32
	trayMenuAnimFrame    int
	trayMenuClassSet     bool
	trayMenuWindowMu     sync.Mutex
)

// trayMenuTextSink lets the render test read the strings the real GDI paint
// path drew. Production leaves it nil.
var trayMenuTextSink func(string)

func recordTrayMenuText(text string) {
	if trayMenuTextSink != nil {
		trayMenuTextSink(text)
	}
}

func trayMenuHandle() syscall.Handle {
	trayMenuWindowMu.Lock()
	defer trayMenuWindowMu.Unlock()
	return trayMenuWindow
}

func setTrayMenuWindow(handle syscall.Handle) {
	trayMenuWindowMu.Lock()
	trayMenuWindow = handle
	trayMenuWindowMu.Unlock()
}

// refreshTrayMenu repaints the open card once the published pause state has
// actually changed. It is called from the window's goroutine, so an open menu
// follows a drain without polling and without a timer.
func refreshTrayMenu() {
	if handle := trayMenuHandle(); handle != 0 {
		procInvalidateRect.Call(uintptr(handle), 0, 0)
	}
}

// notifyTrayMenu is a seam so the pause tests can observe when a refresh is
// requested without creating a real popup window.
var notifyTrayMenu = refreshTrayMenu

func trayLightPalette() trayMenuPalette {
	return trayMenuPalette{
		paper:      rgb(0xfc, 0xfa, 0xf3),
		hover:      rgb(0xed, 0xf2, 0xea),
		ink:        rgb(0x13, 0x22, 0x1a),
		soft:       rgb(0x34, 0x45, 0x3b),
		muted:      rgb(0x5c, 0x68, 0x5d),
		rule:       rgb(0xdd, 0xd7, 0xc8),
		accent:     rgb(0x1f, 0x5e, 0x43),
		accentWash: rgb(0xe3, 0xed, 0xe4),
		chip:       rgb(0x1f, 0x5e, 0x43),
		chipRule:   rgb(0x2f, 0x76, 0x57),
	}
}

func trayDarkPalette() trayMenuPalette {
	return trayMenuPalette{
		paper:      rgb(0x17, 0x17, 0x13),
		hover:      rgb(0x2a, 0x29, 0x22),
		ink:        rgb(0xf1, 0xed, 0xe3),
		soft:       rgb(0xd3, 0xcd, 0xbf),
		muted:      rgb(0xa3, 0x9d, 0x8f),
		rule:       rgb(0x35, 0x34, 0x2b),
		accent:     rgb(0xd4, 0xb5, 0x8c),
		accentWash: rgb(0x2b, 0x27, 0x1e),
		chip:       rgb(0x2a, 0x27, 0x1e),
		chipRule:   rgb(0x6a, 0x58, 0x3e),
	}
}

func currentTrayMenuPalette() trayMenuPalette {
	theme := "light"
	if cfg, err := config.Load(); err == nil {
		theme = cfg.Theme
	}
	if theme == "dark" {
		return trayDarkPalette()
	}
	return trayLightPalette()
}

// trayMenuStatus is the one word the menu's corner pill shows. It reads the
// same atomic the pause row does, so the two cannot disagree.
func trayMenuStatus(paused bool) string {
	if paused {
		return "PAUSED"
	}
	return "READY"
}

// trayMenuTitle is the header's second line. While a paused hand-off drains it
// carries the real percentage; once it is done the normal title returns, so no
// stale progress survives the drain.
func trayMenuTitle(paused, draining bool, percent, drains int) string {
	if paused && draining {
		if drains > 1 {
			return fmt.Sprintf("Finishing %d · %d%%", drains, percent)
		}
		return fmt.Sprintf("Finishing · %d%%", percent)
	}
	return "Quick actions"
}

func trayMenuScaleFor(handle syscall.Handle) float64 {
	dpi := int32(96)
	if procGetDpiForWindow.Find() == nil {
		if value, _, _ := procGetDpiForWindow.Call(uintptr(handle)); value > 0 {
			dpi = int32(value)
		}
	}
	// A message-only tray window can report 96 DPI even on a scaled
	// monitor. The system DPI is the honest fallback for the popup.
	if dpi <= 96 && procGetDpiForSystem.Find() == nil {
		if value, _, _ := procGetDpiForSystem.Call(); value > 96 {
			dpi = int32(value)
		}
	}
	if dpi < 96 {
		dpi = 96
	}
	return float64(dpi) / 96
}

func scaledMenu(scale float64, value int32) int32 {
	return int32(math.Round(float64(value) * scale))
}

func menuFontsFor(scale float64) trayMenuFonts {
	if trayMenuFontsCurrent.kicker != 0 && math.Abs(trayMenuFontsCurrent.scale-scale) < 0.01 {
		return trayMenuFontsCurrent
	}
	for _, font := range []syscall.Handle{
		trayMenuFontsCurrent.kicker, trayMenuFontsCurrent.title, trayMenuFontsCurrent.status,
		trayMenuFontsCurrent.item, trayMenuFontsCurrent.itemBold, trayMenuFontsCurrent.shortcut,
		trayMenuFontsCurrent.quit,
	} {
		if font != 0 {
			procDeleteObject.Call(uintptr(font))
		}
	}
	size := func(value int32) int32 {
		pixels := scaledMenu(scale, value)
		if pixels < 8 {
			pixels = 8
		}
		return pixels
	}
	trayMenuFontsCurrent = trayMenuFonts{
		kicker:   createFont(size(9), fwSemiBold, "Segoe UI"),
		title:    createFont(size(18), fwNormal, "Georgia"),
		status:   createFont(size(9), fwSemiBold, "Segoe UI"),
		item:     createFont(size(13), fwNormal, "Segoe UI"),
		itemBold: createFont(size(13), fwSemiBold, "Segoe UI"),
		shortcut: createFont(size(9), fwNormal, "Segoe UI"),
		quit:     createFont(size(12), fwNormal, "Segoe UI"),
		scale:    scale,
	}
	return trayMenuFontsCurrent
}

func newTrayMenuLayout(handle syscall.Handle) trayMenuLayout {
	scale := trayMenuScaleFor(handle)
	p := func(value int32) int32 { return scaledMenu(scale, value) }
	width := p(menuW)
	height := p(menuH)
	right := width - p(menuRightLabel)

	statusPill := rect{width - p(14+menuStatusWidth), p(menuStatusY), width - p(14), p(menuStatusY + menuStatusHeight)}
	layout := trayMenuLayout{
		width:      width,
		height:     height,
		pad:        p(menuPad),
		radius:     p(menuRadius),
		chip:       rect{p(menuChipX), p(menuChipY), p(menuChipX + menuChipSize), p(menuChipY + menuChipSize)},
		status:     statusPill,
		statusText: rect{statusPill.left + p(21), statusPill.top, statusPill.right - p(8), statusPill.bottom},
		statusDot:  rect{statusPill.left + p(10), (statusPill.top + statusPill.bottom - p(4)) / 2, statusPill.left + p(14), (statusPill.top + statusPill.bottom + p(4)) / 2},
		kicker:     rect{p(menuTitleLeft), p(menuKickerY), right, p(menuKickerY + menuKickerHeight)},
		title:      rect{p(menuTitleLeft), p(menuTitleY), right, p(menuTitleY + menuTitleHeight)},
		fonts:      menuFontsFor(scale),
	}

	layout.dividers = append(layout.dividers,
		rect{p(menuPad), p(menuHeaderDividerY), width - p(menuPad), p(menuHeaderDividerY) + 1},
		rect{p(menuPad), p(menuFirstDividerY), width - p(menuPad), p(menuFirstDividerY) + 1},
		rect{p(menuPad), p(menuSecondDividerY), width - p(menuPad), p(menuSecondDividerY) + 1},
	)

	stateMu.Lock()
	current := opts
	stateMu.Unlock()

	rowBox := func(y, h int32) rect {
		return rect{p(menuRowLeft), p(y), width - p(menuRowRight), p(y) + p(h)}
	}
	pauseLabel, pauseIcon := trayPauseRow(transfersPaused.Load())
	layout.rows = []trayMenuRow{
		{id: menuOpenID, label: "Open HandDrop", icon: "window", box: rowBox(menuOpenY, menuOpenHeight), bold: true},
		{id: menuSendID, label: "Send clipboard", shortcut: current.Hotkey, icon: "send", box: rowBox(menuRowsY, menuRowHeight)},
		{id: menuReceiveID, label: "Receive code", shortcut: current.ReceiveHotkey, icon: "receive", box: rowBox(menuRowsY+menuRowHeight, menuRowHeight)},
		{id: menuFolderID, label: "Open received folder", icon: "folder", box: rowBox(menuRowsY+2*menuRowHeight, menuRowHeight)},
		{id: menuPauseID, label: pauseLabel, icon: pauseIcon, box: rowBox(menuRowsY+3*menuRowHeight, menuRowHeight)},
		{id: menuQuitID, label: "Quit HandDrop", icon: "quit", box: rowBox(menuQuitY, menuQuitHeight), quiet: true},
	}
	return layout
}

func trayPauseRow(paused bool) (string, string) {
	if paused {
		return "Resume transfers", "play"
	}
	return "Pause transfers", "pause"
}

func registerTrayMenuClass() {
	if trayMenuClassSet {
		return
	}
	trayMenuClassSet = true

	className, _ := syscall.UTF16PtrFromString(menuClass)
	brush, _, _ := procGetStockObject.Call(0)
	instance, _, _ := procGetModuleHandle.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, menuIdcArrow)
	class := wndClassEx{
		size:       uint32(unsafe.Sizeof(wndClassEx{})),
		style:      menuCsDropShadow,
		wndProc:    syscall.NewCallback(trayMenuProc),
		instance:   syscall.Handle(instance),
		background: syscall.Handle(brush),
		cursor:     syscall.Handle(cursor),
		className:  className,
	}
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		log.Printf("tray menu class registration failed")
	}
}

func showTrayMenu(trigger syscall.Handle) {
	if trayMenuHandle() != 0 {
		closeTrayMenu()
	}

	registerTrayMenuClass()
	layout := newTrayMenuLayout(trigger)
	palette := currentTrayMenuPalette()
	trayMenuCurrent = layout
	trayMenuColors = palette
	trayMenuHover = -1
	trayMenuSelected = -1
	trayMenuPressed = -1
	trayMenuClosing = false

	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	area := monitorWorkArea(cursor)

	x := cursor.x - layout.width - scaledMenu(layout.fonts.scale, 12)
	y := cursor.y - layout.height - scaledMenu(layout.fonts.scale, 12)
	if x < area.left+scaledMenu(layout.fonts.scale, 8) {
		x = cursor.x + scaledMenu(layout.fonts.scale, 8)
	}
	if x+layout.width > area.right-scaledMenu(layout.fonts.scale, 8) {
		x = area.right - layout.width - scaledMenu(layout.fonts.scale, 8)
	}
	if y < area.top+scaledMenu(layout.fonts.scale, 8) {
		y = cursor.y + scaledMenu(layout.fonts.scale, 8)
	}
	if y+layout.height > area.bottom-scaledMenu(layout.fonts.scale, 8) {
		y = area.bottom - layout.height - scaledMenu(layout.fonts.scale, 8)
	}
	x, y = clampMenu(x, y, layout.width, layout.height, area, layout.fonts.scale)

	className, _ := syscall.UTF16PtrFromString(menuClass)
	title, _ := syscall.UTF16PtrFromString("HandDrop")
	instance, _, _ := procGetModuleHandle.Call(0)
	handle, _, _ := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		uintptr(x), uintptr(y),
		uintptr(layout.width), uintptr(layout.height),
		0, 0, instance, 0,
	)
	if handle == 0 {
		return
	}
	setTrayMenuWindow(syscall.Handle(handle))

	region, _, _ := procCreateRoundRectRgn.Call(
		0, 0, uintptr(layout.width+1), uintptr(layout.height+1),
		uintptr(layout.radius*2), uintptr(layout.radius*2),
	)
	if region != 0 {
		procSetWindowRgn.Call(handle, region, 1)
	}

	procSetForegroundWindow.Call(uintptr(trigger))
	procSetLayeredWindowAttributes.Call(handle, 0, 0, 2)
	lift := scaledMenu(layout.fonts.scale, menuAnimLift)
	trayMenuAnimX = x
	trayMenuAnimY = y
	trayMenuAnimFrame = 0
	procSetWindowPos.Call(
		handle, 0,
		uintptr(x), uintptr(y+lift),
		uintptr(layout.width), uintptr(layout.height),
		swpNoZOrder|swpNoActivate,
	)
	procShowWindow.Call(handle, menuSwShowNormal)
	procSetForegroundWindow.Call(handle)
	procSetFocus.Call(handle)
	procSetCapture.Call(handle)
	procInvalidateRect.Call(handle, 0, 0)
	procSetTimer.Call(handle, menuAnimID, 16, 0)
}

func clampMenu(x, y, width, height int32, area rect, scale float64) (int32, int32) {
	margin := scaledMenu(scale, 8)
	if x+width > area.right-margin {
		x = area.right - width - margin
	}
	if y+height > area.bottom-margin {
		y = area.bottom - height - margin
	}
	if x < area.left+margin {
		x = area.left + margin
	}
	if y < area.top+margin {
		y = area.top + margin
	}
	return x, y
}

func closeTrayMenu() {
	handle := trayMenuHandle()
	if handle == 0 {
		return
	}
	trayMenuClosing = true
	procReleaseCapture.Call()
	procDestroyWindow.Call(uintptr(handle))
}

func trayMenuPoint(lParam uintptr) point {
	return point{
		x: int32(int16(lParam & 0xffff)),
		y: int32(int16((lParam >> 16) & 0xffff)),
	}
}

func trayMenuHit(at point) int {
	for index, row := range trayMenuCurrent.rows {
		if at.x >= row.box.left && at.x < row.box.right && at.y >= row.box.top && at.y < row.box.bottom {
			return index
		}
	}
	return -1
}

func trayMenuMove(delta int) {
	if len(trayMenuCurrent.rows) == 0 {
		return
	}
	if trayMenuSelected < 0 {
		if delta < 0 {
			trayMenuSelected = len(trayMenuCurrent.rows) - 1
		} else {
			trayMenuSelected = 0
		}
	} else {
		trayMenuSelected = (trayMenuSelected + delta + len(trayMenuCurrent.rows)) % len(trayMenuCurrent.rows)
	}
	trayMenuHover = trayMenuSelected
	refreshTrayMenu()
}

func trayMenuActivateSelected() {
	if trayMenuSelected < 0 || trayMenuSelected >= len(trayMenuCurrent.rows) {
		return
	}
	id := trayMenuCurrent.rows[trayMenuSelected].id
	closeTrayMenu()
	trayCommand(id)
}

func trayMenuProc(handle syscall.Handle, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case menuWmPaint:
		paintTrayMenu(handle)
		return 0
	case menuWmEraseBkgnd:
		return 1
	case menuWmNCHitTest:
		return htClient
	case menuWmMouseMove:
		index := trayMenuHit(trayMenuPoint(lParam))
		if index != trayMenuHover {
			trayMenuHover = index
			procInvalidateRect.Call(uintptr(handle), 0, 0)
		}
		return 0
	case menuWmLButtonDown:
		at := trayMenuPoint(lParam)
		index := trayMenuHit(at)
		if index < 0 || at.x < 0 || at.x >= trayMenuCurrent.width || at.y < 0 || at.y >= trayMenuCurrent.height {
			closeTrayMenu()
			return 0
		}
		trayMenuPressed = index
		trayMenuHover = index
		procSetCapture.Call(uintptr(handle))
		procInvalidateRect.Call(uintptr(handle), 0, 0)
		return 0
	case menuWmLButtonUp:
		at := trayMenuPoint(lParam)
		index := trayMenuHit(at)
		if index >= 0 && index == trayMenuPressed {
			id := trayMenuCurrent.rows[index].id
			closeTrayMenu()
			trayCommand(id)
			return 0
		}
		trayMenuPressed = -1
		return 0
	case menuWmRButtonUp:
		closeTrayMenu()
		return 0
	case menuWmKeyDown:
		switch wParam {
		case menuVkEscape:
			closeTrayMenu()
		case menuVkUp:
			trayMenuMove(-1)
		case menuVkDown:
			trayMenuMove(1)
		case menuVkHome:
			trayMenuSelected = 0
			trayMenuHover = 0
			procInvalidateRect.Call(uintptr(handle), 0, 0)
		case menuVkEnd:
			trayMenuSelected = len(trayMenuCurrent.rows) - 1
			trayMenuHover = trayMenuSelected
			procInvalidateRect.Call(uintptr(handle), 0, 0)
		case menuVkReturn:
			trayMenuActivateSelected()
		}
		return 0
	case menuWmActivate:
		if uint32(wParam&0xffff) == menuWaInactive && !trayMenuClosing {
			closeTrayMenu()
		}
		return 0
	case menuWmCaptureChanged:
		if !trayMenuClosing && syscall.Handle(lParam) != handle {
			closeTrayMenu()
		}
		return 0
	case menuWmMouseActivate:
		return 1
	case menuWmTimer:
		if wParam == menuAnimID {
			stepTrayMenuAnimation(handle)
			return 0
		}
	case menuWmDestroy:
		procKillTimer.Call(uintptr(handle), menuAnimID)
		if trayMenuHandle() == handle {
			setTrayMenuWindow(0)
		}
		trayMenuClosing = false
		trayMenuHover = -1
		trayMenuSelected = -1
		trayMenuPressed = -1
		return 0
	}

	result, _, _ := procDefWindowProcW.Call(uintptr(handle), uintptr(message), wParam, lParam)
	return result
}

func stepTrayMenuAnimation(handle syscall.Handle) {
	trayMenuAnimFrame++
	progress := float64(trayMenuAnimFrame) / menuAnimSteps
	if progress > 1 {
		progress = 1
	}
	eased := 1 - math.Pow(1-progress, 3)
	alpha := uintptr(math.Round(255 * eased))
	lift := scaledMenu(trayMenuCurrent.fonts.scale, menuAnimLift)
	y := trayMenuAnimY + int32(math.Round(float64(lift)*(1-eased)))
	procSetLayeredWindowAttributes.Call(uintptr(handle), 0, alpha, 2)
	procSetWindowPos.Call(
		uintptr(handle), 0,
		uintptr(trayMenuAnimX), uintptr(y),
		0, 0,
		swpNoZOrder|swpNoActivate|menuSwpNoSize,
	)
	procInvalidateRect.Call(uintptr(handle), 0, 0)
	if progress >= 1 {
		procKillTimer.Call(uintptr(handle), menuAnimID)
		procSetLayeredWindowAttributes.Call(uintptr(handle), 0, 255, 2)
		procSetWindowPos.Call(
			uintptr(handle), 0,
			uintptr(trayMenuAnimX), uintptr(trayMenuAnimY),
			0, 0,
			swpNoZOrder|swpNoActivate|menuSwpNoSize,
		)
		// The card is opaque now. Dropping the layered style lets the
		// class's CS_DROPSHADOW become a real shadow instead of a flat edge.
		style, _, _ := procGetWindowLongPtrW.Call(uintptr(handle), menuGwlExStyle)
		if style&wsExLayered != 0 {
			procSetWindowLongPtrW.Call(uintptr(handle), menuGwlExStyle, style&^wsExLayered)
			procSetWindowPos.Call(
				uintptr(handle), 0, 0, 0, 0, 0,
				swpNoZOrder|swpNoActivate|menuSwpNoMove|menuSwpNoSize|menuSwpFrameChanged,
			)
		}
	}
}

func paintTrayMenu(handle syscall.Handle) {
	var paint paintStruct
	hdc, _, _ := procBeginPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))
	defer procEndPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))

	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(trayMenuCurrent.width), uintptr(trayMenuCurrent.height))
	previous, _, _ := procSelectObject.Call(mem, bitmap)
	defer func() {
		procSelectObject.Call(mem, previous)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(mem)
	}()

	drawTrayMenu(mem)
	procBitBlt.Call(hdc, 0, 0, uintptr(trayMenuCurrent.width), uintptr(trayMenuCurrent.height), mem, 0, 0, srccopy)
}

// drawTrayMenu paints the card into any DC. The test passes a memory DC so it
// can inspect the real GDI text path without opening a popup.
func drawTrayMenu(hdc uintptr) {
	mem := hdc
	full := rect{0, 0, trayMenuCurrent.width, trayMenuCurrent.height}
	fillSolid(mem, full, trayMenuColors.paper)
	accentBar := rect{0, 0, trayMenuCurrent.width, scaledMenu(trayMenuCurrent.fonts.scale, 3)}
	fillSolid(mem, accentBar, trayMenuColors.accent)

	drawMenuHeader(mem)
	for _, divider := range trayMenuCurrent.dividers {
		fillSolid(mem, divider, trayMenuColors.rule)
	}
	for index, row := range trayMenuCurrent.rows {
		active := index == trayMenuHover || index == trayMenuSelected
		if active {
			fillRound(mem, row.box, trayMenuCurrent.radius/2, trayMenuColors.hover)
			rail := rect{row.box.left + scaledMenu(trayMenuCurrent.fonts.scale, 2), row.box.top + scaledMenu(trayMenuCurrent.fonts.scale, 9), row.box.left + scaledMenu(trayMenuCurrent.fonts.scale, 4), row.box.bottom - scaledMenu(trayMenuCurrent.fonts.scale, 9)}
			fillSolid(mem, rail, trayMenuColors.accent)
		}
		color := trayMenuColors.soft
		if active {
			color = trayMenuColors.accent
		}
		if row.quiet {
			color = trayMenuColors.muted
		}
		// The pause row is read at paint time, not at layout time: a card that
		// is already open must flip to Resume even if the state changed under it.
		label, icon := row.label, row.icon
		if row.id == menuPauseID {
			label, icon = trayPauseRow(transfersPaused.Load())
		}
		iconBox := rect{
			row.box.left + scaledMenu(trayMenuCurrent.fonts.scale, menuIconLeft-menuRowLeft),
			row.box.top + (row.box.bottom-row.box.top-scaledMenu(trayMenuCurrent.fonts.scale, 18))/2,
			row.box.left + scaledMenu(trayMenuCurrent.fonts.scale, menuIconLeft-menuRowLeft) + scaledMenu(trayMenuCurrent.fonts.scale, 18),
			row.box.top + (row.box.bottom-row.box.top-scaledMenu(trayMenuCurrent.fonts.scale, 18))/2 + scaledMenu(trayMenuCurrent.fonts.scale, 18),
		}
		drawTrayMenuIcon(mem, icon, iconBox, color, trayMenuCurrent.fonts.scale)

		font := trayMenuCurrent.fonts.item
		if row.bold {
			font = trayMenuCurrent.fonts.itemBold
		}
		if row.quiet {
			font = trayMenuCurrent.fonts.quit
		}
		textColor := trayMenuColors.ink
		if row.quiet {
			textColor = trayMenuColors.muted
		}
		labelRight := row.box.right - scaledMenu(trayMenuCurrent.fonts.scale, 18)
		if row.shortcut != "" {
			labelRight = row.box.right - scaledMenu(trayMenuCurrent.fonts.scale, 102)
		}
		labelBox := rect{
			row.box.left + scaledMenu(trayMenuCurrent.fonts.scale, menuLabelLeft-menuRowLeft),
			row.box.top,
			labelRight,
			row.box.bottom,
		}
		recordTrayMenuText(label)
		drawTextLine(mem, label, labelBox, font, textColor, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		if row.shortcut != "" {
			drawTrayMenuKeycap(
				mem,
				row.shortcut,
				row.box.right-scaledMenu(trayMenuCurrent.fonts.scale, 16),
				(row.box.top+row.box.bottom)/2,
				trayMenuCurrent.fonts.shortcut,
			)
		}
	}

}

func drawMenuHeader(hdc uintptr) {
	chip := trayMenuCurrent.chip
	fillRound(hdc, chip, scaledMenu(trayMenuCurrent.fonts.scale, 10), trayMenuColors.chip)
	drawOutlineRound(hdc, chip, scaledMenu(trayMenuCurrent.fonts.scale, 10), trayMenuColors.chipRule)

	icon := appIcon
	if icon == 0 {
		if fallback, _, _ := procLoadIconW.Call(0, idiApplication); fallback != 0 {
			icon = syscall.Handle(fallback)
		}
	}
	if icon != 0 {
		size := chip.bottom - chip.top - scaledMenu(trayMenuCurrent.fonts.scale, 8)
		procDrawIconEx.Call(
			hdc,
			uintptr(chip.left+(chip.right-chip.left-size)/2),
			uintptr(chip.top+(chip.bottom-chip.top-size)/2),
			uintptr(icon), uintptr(size), uintptr(size),
			0, 0, 3,
		)
	}

	paused, draining, percent, drains := PauseStatus()
	title := trayMenuTitle(paused, draining, percent, drains)
	statusText := trayMenuStatus(paused)
	recordTrayMenuText("HANDDROP")
	recordTrayMenuText(title)
	recordTrayMenuText(statusText)
	drawTextLine(hdc, "HANDDROP", trayMenuCurrent.kicker, trayMenuCurrent.fonts.kicker,
		trayMenuColors.accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawTextLine(hdc, title, trayMenuCurrent.title, trayMenuCurrent.fonts.title,
		trayMenuColors.ink, dtSingleLine|dtVCenter|dtNoPrefix)

	status := trayMenuCurrent.status
	fillRound(hdc, status, scaledMenu(trayMenuCurrent.fonts.scale, 8), trayMenuColors.accentWash)
	drawOutlineRound(hdc, status, scaledMenu(trayMenuCurrent.fonts.scale, 8), trayMenuColors.rule)
	fillRound(hdc, trayMenuCurrent.statusDot, scaledMenu(trayMenuCurrent.fonts.scale, 2), trayMenuColors.accent)
	drawTextLine(hdc, statusText, trayMenuCurrent.statusText, trayMenuCurrent.fonts.status,
		trayMenuColors.soft, dtSingleLine|dtVCenter|dtNoPrefix)
}

// drawTrayMenuKeycap turns a shortcut into a small physical-looking key,
// rather than floating grey text at the edge of the row. It is the one
// affordance that makes the card feel like a desktop surface, not a list.
func drawTrayMenuKeycap(hdc uintptr, text string, right, centerY int32, font syscall.Handle) {
	scale := trayMenuCurrent.fonts.scale
	width := scaledMenu(scale, 76)
	height := scaledMenu(scale, 20)
	box := rect{right - width, centerY - height/2, right, centerY + height/2}
	fillRound(hdc, box, scaledMenu(scale, 5), trayMenuColors.accentWash)
	drawOutlineRound(hdc, box, scaledMenu(scale, 5), trayMenuColors.rule)
	drawTextLine(hdc, text, box, font, trayMenuColors.soft, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
}

func fillSolid(hdc uintptr, box rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	if brush == 0 {
		return
	}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), brush)
	procDeleteObject.Call(brush)
}

func fillRound(hdc uintptr, box rect, radius int32, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	if brush == 0 {
		return
	}
	nullPen, _, _ := procGetStockObject.Call(9)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, nullPen)
	procRoundRect.Call(hdc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom), uintptr(radius*2), uintptr(radius*2))
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(brush)
}

func drawOutlineRound(hdc uintptr, box rect, radius int32, color uintptr) {
	pen, _, _ := procCreatePen.Call(psSolid, 1, color)
	if pen == 0 {
		return
	}
	nullBrush, _, _ := procGetStockObject.Call(5)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, nullBrush)
	procRoundRect.Call(hdc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom), uintptr(radius*2), uintptr(radius*2))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(pen)
}

func drawTrayMenuIcon(hdc uintptr, kind string, box rect, color uintptr, scale float64) {
	width := scaledMenu(scale, 2)
	if width < 1 {
		width = 1
	}
	pen, _, _ := procCreatePen.Call(psSolid, uintptr(width), color)
	if pen == 0 {
		return
	}
	nullBrush, _, _ := procGetStockObject.Call(5)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, nullBrush)
	defer func() {
		procSelectObject.Call(hdc, oldBrush)
		procSelectObject.Call(hdc, oldPen)
		procDeleteObject.Call(pen)
	}()

	left, top, right, bottom := box.left, box.top, box.right, box.bottom
	midX, midY := (left+right)/2, (top+bottom)/2
	line := func(x1, y1, x2, y2 int32) {
		procMoveToEx.Call(hdc, uintptr(x1), uintptr(y1), 0)
		procLineTo.Call(hdc, uintptr(x2), uintptr(y2))
	}
	switch kind {
	case "window":
		procRoundRect.Call(hdc, uintptr(left+1), uintptr(top+2), uintptr(right-1), uintptr(bottom-1), 3, 3)
		line(left+2, top+7, right-2, top+7)
	case "send":
		line(midX, bottom-1, midX, top+2)
		line(midX, top+2, midX-5, top+7)
		line(midX, top+2, midX+5, top+7)
	case "receive":
		boxSize := (right - left) / 3
		procRoundRect.Call(hdc, uintptr(left), uintptr(top), uintptr(left+boxSize), uintptr(top+boxSize), 2, 2)
		procRoundRect.Call(hdc, uintptr(right-boxSize), uintptr(top), uintptr(right), uintptr(top+boxSize), 2, 2)
		procRoundRect.Call(hdc, uintptr(left), uintptr(bottom-boxSize), uintptr(left+boxSize), uintptr(bottom), 2, 2)
		line(right-boxSize, bottom-1, right, bottom-1)
	case "folder":
		line(left+1, top+5, left+6, top+5)
		line(left+1, top+5, left+1, bottom-1)
		line(left+1, bottom-1, right-1, bottom-1)
		line(right-1, bottom-1, right-1, top+7)
		line(right-1, top+7, left+6, top+7)
	case "pause":
		line(midX-3, top+2, midX-3, bottom-2)
		line(midX+3, top+2, midX+3, bottom-2)
	case "play":
		line(left+3, top+2, left+3, bottom-2)
		line(left+3, top+2, right-3, midY)
		line(right-3, midY, left+3, bottom-2)
	case "quit":
		procEllipse.Call(hdc, uintptr(left+2), uintptr(top+2), uintptr(right-2), uintptr(bottom-2))
		line(midX, top+2, midX, midY)
	}
}
