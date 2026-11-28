//go:build windows

package appui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The palette is the same ink-on-ivory one the phone pages use, carried by
// hand because this window paints with GDI.
var (
	ink    = rgb(24, 33, 27)
	muted  = rgb(62, 74, 65)
	accent = rgb(47, 91, 74)
	paper  = rgb(239, 237, 230)
	card   = rgb(255, 255, 255)
	line   = rgb(206, 202, 191)
)

type windowFonts struct {
	title   syscall.Handle
	heading syscall.Handle
	body    syscall.Handle
	small   syscall.Handle
}

func (w *Window) ensureFonts() {
	if w.fonts.title != 0 {
		return
	}
	w.fonts.title = createFont(30, fwSemibold, "Georgia")
	w.fonts.heading = createFont(10, fwSemibold, "Consolas")
	w.fonts.body = createFont(13, fwNormal, "Segoe UI")
	w.fonts.small = createFont(11, fwNormal, "Consolas")
}

func createFont(pixels, weight int32, face string) syscall.Handle {
	name, _ := syscall.UTF16PtrFromString(face)
	handle, _, _ := procCreateFontW.Call(
		uintptr(-pixels), 0, 0, 0, uintptr(weight), 0, 0, 0,
		defaultCharSet, 0, 0, clearType, 0,
		uintptr(unsafe.Pointer(name)),
	)
	return syscall.Handle(handle)
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

func current() *Window {
	activeMu.Lock()
	defer activeMu.Unlock()
	return active
}

func paintWindow(handle syscall.Handle) {
	var paint paintStruct
	hdc, _, _ := procBeginPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))
	defer procEndPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))

	w := current()
	if w == nil {
		return
	}
	w.ensureFonts()

	var client rect
	procGetClientRect.Call(uintptr(handle), uintptr(unsafe.Pointer(&client)))
	width, height := client.right, client.bottom
	if width <= 0 || height <= 0 {
		return
	}

	// Double buffer: GDI has no compositor, and a direct paint flickers.
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(width), uintptr(height))
	previous, _, _ := procSelectObject.Call(mem, bitmap)
	defer func() {
		procSelectObject.Call(mem, previous)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(mem)
	}()

	fill(mem, rect{0, 0, width, height}, paper)

	w.mu.Lock()
	state := w.state
	code := w.qr
	w.mu.Unlock()

	drawText(mem, "HandDrop", rect{contentMargin, 22, width - 320, 64}, w.fonts.title, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(mem, "Send photos between your phone and this PC.", rect{contentMargin, 62, width - 200, 84}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	right := fmt.Sprintf("%s  ·  version %s", state.PC, state.Version)
	if state.PC == "" {
		right = "version " + state.Version
	}
	drawText(mem, right, rect{width - 320, 30, width - contentMargin, 52}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix|dtCenter)

	fill(mem, rect{contentMargin, 96, width - contentMargin, 98}, line)

	w.drawCode(mem, code, state)

	column := rect{contentMargin + 320, 116, width - contentMargin, height - 72}
	w.drawState(mem, column, state)

	footer := fmt.Sprintf("PIN: %s   ·   Saving to %s", onOff(state.PinSet), shortenMiddle(state.Folder, 44))
	drawText(mem, footer, rect{contentMargin, height - 56, width - 260, height - 28}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(mem, "Closing this window quits HandDrop.", rect{width - 260, height - 56, width - contentMargin, height - 28}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix|dtCenter)

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, srccopy)
}

// drawCode paints the QR card on the left: the code, the link under it and
// the one instruction that matters.
func (w *Window) drawCode(hdc uintptr, code *frame, state snapshot) {
	left := int32(contentMargin)
	top := int32(116)
	cardRect := rect{left, top, left + 296, top + 336}

	fill(hdc, cardRect, card)
	outline(hdc, cardRect, ink)

	qrX, qrY := left+32, top+28
	if code != nil {
		drawFrame(hdc, code, qrX, qrY)
	} else {
		drawText(hdc, "The QR appears here", rect{qrX, qrY, qrX + qrSize, qrY + qrSize},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}

	drawText(hdc, "Scan with your phone camera", rect{left + 16, top + qrSize + 34, cardRect.right - 16, top + 280},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

	link := displayLink(state.URL)
	if link == "" {
		link = displayLink(state.Address)
	}
	drawText(hdc, shortenMiddle(link, 34), rect{left + 16, top + 282, cardRect.right - 16, top + 302},
		w.fonts.small, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	drawText(hdc, "Valid for five minutes", rect{left + 16, top + 302, cardRect.right - 16, top + 322},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
}

// drawState paints the right column: what is queued to send, what arrived,
// and which phones are paired.
func (w *Window) drawState(hdc uintptr, box rect, state snapshot) {
	if state.Err != "" {
		drawText(hdc, state.Err, rect{box.left, box.top, box.right, box.top + 40}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	y := box.top
	y = w.section(hdc, box, y, "SENDING", sending(state))
	y = w.section(hdc, box, y, "RECEIVED", received(state))
	y = w.section(hdc, box, y, "PHONES", phones(state))

	hint := "Ctrl+Shift+V sends the selection  ·  Ctrl+Shift+R receives from the phone"
	if state.Hotkey != "" || state.ReceiveHotkey != "" {
		hint = fmt.Sprintf("%s sends  ·  %s receives", state.Hotkey, state.ReceiveHotkey)
	}
	drawText(hdc, hint, rect{box.left, box.bottom - 22, box.right, box.bottom}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// section draws a heading and its lines, and returns the next free y.
func (w *Window) section(hdc uintptr, box rect, y int32, heading string, body []string) int32 {
	drawText(hdc, heading, rect{box.left, y, box.right, y + 16}, w.fonts.heading, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	y += 24
	for _, line := range body {
		drawText(hdc, line, rect{box.left, y, box.right, y + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		y += 22
	}
	return y + 16
}

func sending(state snapshot) []string {
	if len(state.Shared) == 0 {
		return []string{"Nothing queued."}
	}
	out := []string{fmt.Sprintf("%d %s ready for the phone", len(state.Shared), plural(len(state.Shared), "photo", "photos"))}
	for i, item := range state.Shared {
		if i == 3 {
			out = append(out, fmt.Sprintf("and %d more", len(state.Shared)-3))
			break
		}
		out = append(out, fmt.Sprintf("%s  ·  %s", shortenMiddle(item.Name, 40), humanSize(item.Size)))
	}
	return out
}

func received(state snapshot) []string {
	if len(state.Received) == 0 {
		return []string{"Nothing yet."}
	}
	out := make([]string, 0, 5)
	for i, item := range state.Received {
		if i == 4 {
			out = append(out, fmt.Sprintf("and %d more", len(state.Received)-4))
			break
		}
		line := fmt.Sprintf("%s  ·  %s", shortenMiddle(item.Name, 34), humanSize(item.Size))
		if when, err := time.Parse(time.RFC3339, item.At); err == nil {
			line += "  ·  " + ago(when)
		}
		out = append(out, line)
	}
	return out
}

func phones(state snapshot) []string {
	if len(state.Pairs) == 0 {
		return []string{"No phones paired yet."}
	}
	out := make([]string, 0, 4)
	for i, device := range state.Pairs {
		if i == 3 {
			out = append(out, fmt.Sprintf("and %d more", len(state.Pairs)-3))
			break
		}
		line := device.Label
		if when, err := time.Parse(time.RFC3339, device.LastSeen); err == nil {
			line += "  ·  seen " + ago(when)
		}
		out = append(out, shortenMiddle(line, 52))
	}
	return out
}

// displayLink is the part of the phone link worth reading on screen: the
// address, without the one-time token that follows it.
func displayLink(link string) string {
	if link == "" {
		return ""
	}
	if address, _, found := strings.Cut(link, "?"); found {
		return address
	}
	return link
}

func onOff(value bool) string {
	if value {
		return "set"
	}
	return "off"
}

func drawText(hdc uintptr, text string, box rect, font syscall.Handle, color, flags uintptr) {
	if text == "" || font == 0 {
		return
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	procSetBkMode.Call(hdc, 1) // transparent
	procSetTextColor.Call(hdc, color)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), flags)
	procSelectObject.Call(hdc, previous)
}

func drawFrame(hdc uintptr, picture *frame, x, y int32) {
	if picture == nil || len(picture.pix) != picture.size*picture.size*4 {
		return
	}
	info := bitmapInfo{
		size:     40,
		width:    int32(picture.size),
		height:   -int32(picture.size),
		planes:   1,
		bitCount: 32,
	}
	procStretchDIBits.Call(hdc,
		uintptr(x), uintptr(y), uintptr(picture.size), uintptr(picture.size),
		0, 0, uintptr(picture.size), uintptr(picture.size),
		uintptr(unsafe.Pointer(&picture.pix[0])),
		uintptr(unsafe.Pointer(&info)),
		0, srccopy)
}

func fill(hdc uintptr, box rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), brush)
	procDeleteObject.Call(brush)
}

func outline(hdc uintptr, box rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFrameRect.Call(hdc, uintptr(unsafe.Pointer(&box)), brush)
	procDeleteObject.Call(brush)
}
