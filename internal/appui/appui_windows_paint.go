//go:build windows

package appui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The palette, type scale and shapes are the ones the browser page used: warm
// paper, green-black ink, one deep evergreen accent, printed rather than
// webby. GDI has no CSS, so the tokens are written out here.
var (
	ink         = rgb(0x18, 0x21, 0x1b)
	inkSoft     = rgb(0x3e, 0x4a, 0x41)
	muted       = rgb(0x5d, 0x69, 0x5f)
	paper       = rgb(0xef, 0xed, 0xe6)
	paper2      = rgb(0xf8, 0xf6, 0xf0)
	paper3      = rgb(0xe5, 0xe1, 0xd7)
	rule        = rgb(0xd5, 0xd1, 0xc6)
	ruleStrong  = rgb(0xaa, 0xa7, 0x9a)
	accent      = rgb(0x2f, 0x5b, 0x4a)
	accentPress = rgb(0x24, 0x47, 0x39)
	ok          = rgb(0x2f, 0x6b, 0x4d)
	bad         = rgb(0x8d, 0x3e, 0x3e)
	white       = rgb(0xff, 0xff, 0xff)
)

const (
	cardRadius   = 9
	buttonRadius = 4
	tapHeight    = 44
)

type windowFonts struct {
	brand    syscall.Handle
	display  syscall.Handle
	italic   syscall.Handle
	lead     syscall.Handle
	mid      syscall.Handle
	body     syscall.Handle
	bodyBold syscall.Handle
	mono     syscall.Handle
	monoBold syscall.Handle
	tab      syscall.Handle
}

func (w *Window) ensureFonts() {
	if w.fonts.brand != 0 {
		return
	}
	// Newsreader is a web font; Georgia is the closest thing Windows already
	// has, and the mono face is the one the page asked for.
	w.fonts.brand = makeFont(21, fwSemibold, false, "Georgia")
	w.fonts.display = makeFont(30, fwNormal, false, "Georgia")
	w.fonts.italic = makeFont(30, fwNormal, true, "Georgia")
	w.fonts.lead = makeFont(26, fwNormal, false, "Georgia")
	w.fonts.mid = makeFont(19, fwNormal, false, "Georgia")
	w.fonts.body = makeFont(14, fwNormal, false, "Segoe UI")
	w.fonts.bodyBold = makeFont(14, fwSemibold, false, "Segoe UI")
	w.fonts.mono = makeFont(11, fwNormal, false, "Consolas")
	w.fonts.monoBold = makeFont(10, fwSemibold, false, "Consolas")
	w.fonts.tab = makeFont(11, fwSemibold, false, "Consolas")
}

func makeFont(pixels, weight int32, italic bool, face string) syscall.Handle {
	slant := uintptr(0)
	if italic {
		slant = 1
	}
	name, _ := syscall.UTF16PtrFromString(face)
	handle, _, _ := procCreateFontW.Call(
		uintptr(-pixels), 0, 0, 0, uintptr(weight), slant, 0, 0,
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

// paintWindow draws the masthead, the tabs, the active pane and the footer,
// then blits the lot in one go.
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

	// GDI has no compositor: every frame is drawn off-screen and copied, so
	// nothing flickers while the state refreshes each second.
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
	drop := w.send
	request := w.receive
	sendQR := w.qr
	receiveQR := w.recvQR
	view := w.pane
	pin := w.pin
	notice := w.notice
	busy := w.busy
	w.hits = w.hits[:0]
	w.mu.Unlock()

	margin := int32(32)
	w.masthead(mem, width, state)
	w.tabs(mem, width, margin, view)

	box := rect{margin, 142, width - margin, height - 58}
	switch view {
	case paneReceive:
		w.receivePane(mem, box, state, request, receiveQR, busy)
	case paneSettings:
		w.settingsPane(mem, box, state, pin, notice)
	default:
		w.sendPane(mem, box, state, drop, sendQR, busy)
	}

	message := notice
	if busy != "" {
		message = busy
	}
	drawText(mem, strings.ToUpper(message), rect{margin, height - 44, width - 320, height - 20},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(mem, "NO APP NEEDED · NOTHING LEAVES YOUR WI-FI", rect{width - 460, height - 44, width - margin, height - 20},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix|dtRight)

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, srccopy)
}

// masthead is the brand line: the mark, the name, the edition and the status.
func (w *Window) masthead(hdc uintptr, width int32, state snapshot) {
	const left = int32(32)

	mark := rect{left, 18, left + 34, 52}
	fill(hdc, mark, accent)
	drawGlyph(hdc, mark, paper)

	drawText(hdc, "HandDrop", rect{left + 48, 16, left + 260, 40}, w.fonts.brand, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "PHONE TO PC · NO APP NEEDED", rect{left + 48, 40, left + 360, 56}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// Status pill, exactly the one the page shows while the server answers.
	label := "LIVE"
	dot := ok
	if state.Err != "" {
		label, dot = "OFFLINE", bad
	}
	pillWidth := textWidth(hdc, label, w.fonts.monoBold) + 42
	pill := rect{width - 32 - pillWidth, 24, width - 32, 48}
	panel(hdc, pill, paper2, rule, 2)
	circle(hdc, pill.left+14, 36, 4, dot)
	drawText(hdc, label, rect{pill.left + 22, pill.top, pill.right - 8, pill.bottom}, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	drawText(hdc, "v"+state.Version, rect{pill.left - 90, 24, pill.left - 12, 48}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtRight|dtNoPrefix)

	fill(hdc, rect{left, 62, width - 32, 64}, ink)
}

// tabs are mono labels over a rule, the active one underlined in accent.
func (w *Window) tabs(hdc uintptr, width, margin int32, view pane) {
	x := margin
	for _, item := range []pane{paneSend, paneReceive, paneSettings} {
		label := strings.ToUpper(item.name())
		wide := textWidth(hdc, label, w.fonts.tab)
		box := rect{x, 74, x + wide + 20, 118}
		color := muted
		if item == view {
			color = ink
		}
		drawText(hdc, label, box, w.fonts.tab, color, dtSingleLine|dtVCenter|dtNoPrefix)
		if item == view {
			fill(hdc, rect{x, 116, x + wide + 20, 118}, accent)
		}
		w.hit("tab:"+strings.ToLower(item.name()), box)
		x += wide + 52
	}
	fill(hdc, rect{margin, 118, width - 32, 119}, rule)
}

func (w *Window) sendPane(hdc uintptr, box rect, state snapshot, drop *drop, code *frame, busy string) {
	if drop == nil {
		w.dropCard(hdc, rect{box.left, box.top + 6, box.left + 556, box.top + 300})

		line := rect{box.left, box.top + 318, box.left + 556, box.top + 342}
		prefix := "IN EXPLORER: SELECT PHOTOS, THEN PRESS"
		drawText(hdc, prefix, rect{line.left, line.top, line.left + 300, line.bottom}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
		keyWidth := textWidth(hdc, state.Hotkey, w.fonts.monoBold) + 20
		keyX := line.left + 308
		panel(hdc, rect{keyX, line.top + 2, keyX + keyWidth, line.bottom - 2}, paper2, ruleStrong, 2)
		drawText(hdc, state.Hotkey, rect{keyX, line.top, keyX + keyWidth, line.bottom}, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

		w.howItWorks(hdc, rect{box.left + 596, box.top + 6, box.right, box.top + 336}, state)
		w.arrivals(hdc, rect{box.left, box.top + 372, box.right, box.bottom}, state)
		return
	}

	// A drop is open: QR on paper, status beside it.
	qr := rect{box.left, box.top + 6, box.left + 300, box.top + 306}
	panel(hdc, qr, white, ink, 1)
	if code != nil {
		drawFrame(hdc, code, qr.left+20, qr.top+20)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{qr.left + 20, qr.top + 130, qr.right - 20, qr.top + 160},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}

	scan := rect{qr.left, qr.bottom + 12, qr.right, qr.bottom + 40}
	count := fmt.Sprintf("%d %s ready", drop.count, plural(drop.count, "photo", "photos"))
	drawText(hdc, count+" · scan with your phone", scan, w.fonts.mid, ink, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

	status := "Waiting for the phone to scan the code."
	switch {
	case drop.devices > 0:
		status = fmt.Sprintf("%d %s connected and saving", drop.devices, plural(drop.devices, "phone", "phones"))
	case drop.unlocked:
		status = "PIN accepted. Waiting for the phone to save."
	case drop.scanned:
		status = "QR code scanned. Enter the PIN on your phone."
	}
	drawText(hdc, status, rect{qr.left, scan.bottom + 2, qr.right, scan.bottom + 26}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, strings.ToUpper(countdown(drop.expires)), rect{qr.left, scan.bottom + 26, qr.right, scan.bottom + 48},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

	w.textButton(hdc, "send:choose", rect{qr.left, scan.bottom + 54, qr.left + 200, scan.bottom + 92}, "Choose other photos")

	w.statusColumn(hdc, rect{qr.right + 48, box.top + 10, box.right, box.bottom}, state, drop)
}

// dropCard is the big white sheet that invites a drop, as on the page.
func (w *Window) dropCard(hdc uintptr, box rect) {
	panel(hdc, box, paper2, ruleStrong, 1)

	center := (box.left + box.right) / 2
	drawGlyph(hdc, rect{center - 22, box.top + 62, center + 22, box.top + 106}, ink)

	title := rect{box.left + 20, box.top + 128, box.right - 20, box.top + 172}
	drawMixed(hdc, title, w.fonts.display, []piece{
		{"Drop ", w.fonts.display, ink},
		{"photos", w.fonts.italic, ink},
		{" here.", w.fonts.display, ink},
	})

	drawText(hdc, "OR CLICK TO CHOOSE FILES", rect{box.left + 20, box.top + 178, box.right - 20, box.top + 198},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

	// The whole sheet is the button: that is how the page behaves too.
	w.hit("send:choose", box)
	if w.hover == "send:choose" {
		stroke(hdc, box, ruleStrong, 1, 1)
	}
}

// howItWorks is the aside: kicker, a two-line serif line and three steps.
func (w *Window) howItWorks(hdc uintptr, box rect, state snapshot) {
	drawText(hdc, "HOW IT WORKS", rect{box.left, box.top, box.right, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawMixed(hdc, rect{box.left, box.top + 24, box.right, box.top + 84}, w.fonts.mid, []piece{
		{"From this screen\nto your phone.", w.fonts.mid, ink},
	})

	y := box.top + 100
	steps := [][2]string{
		{"01", "Choose the photos here, or press the send shortcut in Explorer."},
		{"02", "Scan the code with your phone camera."},
		{"03", "Save them on the phone. The originals stay untouched."},
	}
	for _, step := range steps {
		drawText(hdc, step[0], rect{box.left, y, box.left + 34, y + 20}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, step[1], rect{box.left + 34, y, box.right, y + 42}, w.fonts.body, inkSoft,
			dtWordBreak|dtNoPrefix)
		y += 54
	}

	drawText(hdc, "PHOTOS TRAVEL OVER YOUR WI-FI.\nNOTHING GOES TO THE CLOUD.",
		rect{box.left, box.bottom - 44, box.right, box.bottom}, w.fonts.monoBold, muted, dtNoPrefix|dtWordBreak)
}

// statusColumn shows the live side of an open drop.
func (w *Window) statusColumn(hdc uintptr, box rect, state snapshot, drop *drop) {
	drawText(hdc, "SENDING", rect{box.left, box.top, box.right, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)

	headline := "Waiting for\nthe phone."
	if drop.devices > 0 {
		headline = "Phone\nconnected."
	} else if drop.unlocked {
		headline = "PIN\naccepted."
	} else if drop.scanned {
		headline = "Code\nscanned."
	}
	drawText(hdc, headline, rect{box.left, box.top + 26, box.right, box.top + 92}, w.fonts.lead, ink,
		dtNoPrefix|dtWordBreak)

	detail := "Keep this window open. The code is valid for five minutes."
	switch {
	case drop.devices > 0:
		detail = "The photos are on their way. Finish saving them on the phone."
	case drop.unlocked:
		detail = "Choose where the photos should go on the phone."
	case drop.scanned:
		detail = "Enter the Access PIN on the phone if security mode is on."
	}
	drawText(hdc, detail, rect{box.left, box.top + 104, box.right - 40, box.top + 156}, w.fonts.body, muted,
		dtWordBreak|dtNoPrefix)

	y := box.top + 176
	w.row(hdc, box.left, y, box.right-40, "Destination", shortenMiddle(state.ReceiveFolder, 34))
	y += 34
	w.row(hdc, box.left, y, box.right-40, "This PC", state.Address)
	y += 34
	w.row(hdc, box.left, y, box.right-40, "Access PIN", pinState(state.PinSet))
}

func (w *Window) receivePane(hdc uintptr, box rect, state snapshot, request *request, code *frame, busy string) {
	if request == nil {
		drawText(hdc, "Receive", rect{box.left, box.top, box.left + 300, box.top + 40}, w.fonts.display, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "YOUR PHONE, ONE SCAN AWAY", rect{box.left, box.top + 42, box.left + 420, box.top + 60},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

		drawText(hdc, "Send photos straight to a folder on this PC.\nNo app, no account, nothing in the cloud.",
			rect{box.left, box.top + 72, box.left + 430, box.top + 116}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

		w.button(hdc, "receive:start", rect{box.left, box.top + 132, box.left + 210, box.top + 176}, "Generate a code", true)
		drawText(hdc, "OR PRESS "+strings.ToUpper(state.ReceiveHotkey)+" ANYWHERE", rect{box.left, box.top + 186, box.left + 360, box.top + 206},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)

		art := rect{box.left + 470, box.top, box.right, box.top + 250}
		panel(hdc, art, paper2, rule, 1)
		drawGlyph(hdc, rect{(art.left+art.right)/2 - 26, art.top + 62, (art.left+art.right)/2 + 26, art.top + 114}, ink)
		drawText(hdc, "Your QR code appears here", rect{art.left + 12, art.top + 148, art.right - 12, art.top + 172},
			w.fonts.mid, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

		w.arrivals(hdc, rect{box.left, box.top + 288, box.right, box.bottom}, state)
		return
	}

	qr := rect{box.left, box.top + 6, box.left + 300, box.top + 306}
	panel(hdc, qr, white, ink, 1)
	if code != nil {
		drawFrame(hdc, code, qr.left+20, qr.top+20)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{qr.left + 20, qr.top + 130, qr.right - 20, qr.top + 160},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	drawText(hdc, "Scan with your phone camera", rect{qr.left, qr.bottom + 14, qr.right, qr.bottom + 38},
		w.fonts.bodyBold, ink, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	drawText(hdc, strings.ToUpper(countdown(request.expires)), rect{qr.left, qr.bottom + 40, qr.right, qr.bottom + 62},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "receive:cancel", rect{qr.left, qr.bottom + 68, qr.left + 200, qr.bottom + 106}, "Cancel this code")

	column := rect{qr.right + 48, box.top + 10, box.right, box.bottom}
	if len(request.files) > 0 {
		drawText(hdc, "READY TO SAVE", rect{column.left, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, fmt.Sprintf("%d %s from your phone", len(request.files), plural(len(request.files), "photo", "photos")),
			rect{column.left, column.top + 26, column.right, column.top + 62}, w.fonts.lead, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

		y := column.top + 76
		for i, name := range request.files {
			if i == 5 {
				drawText(hdc, fmt.Sprintf("and %d more", len(request.files)-5), rect{column.left, y, column.right, y + 22},
					w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
				break
			}
			drawText(hdc, filename(name), rect{column.left, y, column.right, y + 22}, w.fonts.body, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			y += 24
		}

		w.button(hdc, "receive:save", rect{column.left, y + 18, column.left + 130, y + 62}, "Save", true)
		w.button(hdc, "receive:discard", rect{column.left + 146, y + 18, column.left + 276, y + 62}, "Discard", false)
		drawText(hdc, "Nothing has been saved to this PC yet.", rect{column.left, y + 72, column.right, y + 94},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		return
	}

	drawText(hdc, "WAITING FOR YOUR PHONE", rect{column.left, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "The code is\nready.", rect{column.left, column.top + 26, column.right, column.top + 92}, w.fonts.lead, ink,
		dtNoPrefix|dtWordBreak)
	drawText(hdc, "Scan it with the phone camera, then choose the photos there.",
		rect{column.left, column.top + 104, column.right - 40, column.top + 146}, w.fonts.body, muted, dtWordBreak|dtNoPrefix)

	w.arrivals(hdc, rect{column.left, column.top + 200, column.right, box.bottom}, state)
}

// arrivals is the "Received photos" section: a hard rule, a heading, the
// folder actions and the list, exactly like the page's footer section.
func (w *Window) arrivals(hdc uintptr, box rect, state snapshot) {
	fill(hdc, rect{box.left, box.top, box.right, box.top + 2}, ink)
	drawText(hdc, "Received photos", rect{box.left, box.top + 12, box.left + 220, box.top + 40}, w.fonts.mid, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	right := box.right
	for _, action := range []struct {
		id, label string
		wide      int32
	}{
		{"received:clear", "Clear history", 130},
		{"received:open", "Open received folder", 200},
	} {
		wide := textWidth(hdc, strings.ToUpper(action.label), w.fonts.monoBold)
		rectBox := rect{right - wide - 12, box.top + 10, right, box.top + 40}
		color := muted
		if w.hover == action.id {
			color = accent
		}
		drawText(hdc, strings.ToUpper(action.label), rectBox, w.fonts.monoBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
		fill(hdc, rect{rectBox.left, rectBox.bottom - 3, rectBox.right, rectBox.bottom - 2}, color)
		w.hit(action.id, rectBox)
		right = rectBox.left - 24
	}

	y := box.top + 48
	if len(state.Received) == 0 {
		drawText(hdc, "No received photos yet. Photos you save from your phone will appear here.",
			rect{box.left, y, box.right, y + 24}, w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		return
	}
	for i, item := range state.Received {
		if i == 4 {
			drawText(hdc, fmt.Sprintf("and %d more", len(state.Received)-4), rect{box.left, y, box.right, y + 22},
				w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
			break
		}
		entry := fmt.Sprintf("%s  ·  %s", filename(item.Name), humanSize(item.Size))
		if when, err := time.Parse(time.RFC3339, item.At); err == nil {
			entry += "  ·  " + ago(when)
		}
		drawText(hdc, entry, rect{box.left, y, box.right, y + 22}, w.fonts.body, inkSoft,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		y += 24
	}
}

// settingsPane is the page's Settings drawer, laid out in two columns.
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pin, notice string) {
	drawText(hdc, "PREFERENCES", rect{box.left, box.top, box.left + 300, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Settings", rect{box.left, box.top + 22, box.left + 300, box.top + 58}, w.fonts.lead, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	left := box.left
	right := box.left + 440
	y := box.top + 82

	y = w.section(hdc, left, y, right, "TRANSFERS", "01")
	drawText(hdc, "Saving to", rect{left, y, left + 120, y + 22}, w.fonts.body, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, shortenMiddle(state.ReceiveFolder, 44), rect{left + 120, y, right, y + 22}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "settings:folder", rect{left, y + 28, left + 150, y + 60}, "Choose folder")

	y += 72
	drawText(hdc, "One ZIP file", rect{left, y, left + 160, y + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Bundle a batch into one archive.",
		rect{left + 160, y, right, y + 22}, w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.switchButton(hdc, "settings:zip", rect{left, y + 28, left + 92, y + 60}, state.ReceiveZip)

	y += 84
	y = w.section(hdc, left, y, right, "SECURITY", "02")
	drawText(hdc, "Security mode", rect{left, y, left + 160, y + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Ask for the PIN before a phone can connect.",
		rect{left + 160, y, right, y + 22}, w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.switchButton(hdc, "settings:security", rect{left, y + 28, left + 92, y + 60}, state.SecurityMode)

	y += 72
	drawText(hdc, "Access PIN", rect{left, y, left + 160, y + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, pinState(state.PinSet)+" · six digits", rect{left + 160, y, right, y + 22}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)

	drawText(hdc, "NEW PIN · TYPE HERE", rect{left, y + 26, right, y + 44}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	input := rect{left, y + 46, left + 200, y + 82}
	panel(hdc, input, paper2, ruleStrong, 2)
	dots := ""
	for i := 0; i < 6; i++ {
		if i < len(pin) {
			dots += "• "
		} else {
			dots += "· "
		}
	}
	drawText(hdc, dots, rect{input.left + 10, input.top, input.right - 8, input.bottom}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.button(hdc, "settings:pin", rect{left + 214, y + 44, left + 330, y + 82}, "Save PIN", true)

	column := right + 70
	if column+260 > box.right {
		column = box.right - 260
	}
	y2 := w.section(hdc, column, box.top+82, box.right, "PHONES", "03")
	if len(state.Pairs) == 0 {
		drawText(hdc, "No phones remembered yet.", rect{column, y2, box.right, y2 + 22}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
		y2 += 24
	} else {
		for i, device := range state.Pairs {
			if i == 4 {
				drawText(hdc, fmt.Sprintf("and %d more", len(state.Pairs)-4), rect{column, y2, box.right, y2 + 22},
					w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
				break
			}
			label := device.Label
			if when, err := time.Parse(time.RFC3339, device.LastSeen); err == nil {
				label += " · " + ago(when)
			}
			drawText(hdc, shortenMiddle(label, 26), rect{column, y2, box.right - 80, y2 + 22}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "pair:"+device.ID, rect{box.right - 72, y2, box.right, y2 + 22}, "Forget")
			y2 += 28
		}
	}

	y2 = w.section(hdc, column, y2+26, box.right, "ABOUT", "04")
	drawText(hdc, "HandDrop "+state.Version, rect{column, y2, box.right, y2 + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "No app on the phone. Nothing leaves your Wi-Fi.", rect{column, y2 + 24, box.right, y2 + 46},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "settings:log", rect{column, y2 + 54, column + 130, y2 + 86}, "Open log")

	if notice != "" {
		drawText(hdc, strings.ToUpper(notice), rect{left, box.bottom - 24, box.right, box.bottom}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
}

// section is a drawer section head: small mono title, number, hard rule.
func (w *Window) section(hdc uintptr, left, y, right int32, title, number string) int32 {
	fill(hdc, rect{left, y, right, y + 1}, rule)
	drawText(hdc, title, rect{left, y + 8, left + 240, y + 28}, w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, number, rect{right - 30, y + 8, right, y + 28}, w.fonts.monoBold, ruleStrong,
		dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
	return y + 40
}

// row is one label/value pair in the status column.
func (w *Window) row(hdc uintptr, left, y, right int32, label, value string) {
	drawText(hdc, strings.ToUpper(label), rect{left, y, left + 110, y + 20}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, value, rect{left + 110, y, right, y + 20}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// button is the page's filled or ghost button: 4px corners, 44px tall.
func (w *Window) button(hdc uintptr, id string, box rect, label string, primary bool) {
	background, text, border := accent, paper2, accent
	if !primary {
		background, text, border = paper2, ink, ruleStrong
	}
	if w.hover == id {
		if primary {
			background = accentPress
		} else {
			background = paper3
		}
	}
	panel(hdc, box, background, border, buttonRadius)
	drawText(hdc, label, rect{box.left + 8, box.top, box.right - 8, box.bottom}, w.fonts.bodyBold, text,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit(id, box)
}

// textButton is the underlined mono action the page uses for secondary paths.
func (w *Window) textButton(hdc uintptr, id string, box rect, label string) {
	color := muted
	if w.hover == id {
		color = accent
	}
	text := strings.ToUpper(label)
	drawText(hdc, text, rect{box.left, box.top, box.right, box.bottom - 3}, w.fonts.monoBold, color,
		dtSingleLine|dtVCenter|dtNoPrefix)
	wide := textWidth(hdc, text, w.fonts.monoBold)
	fill(hdc, rect{box.left, box.bottom - 6, box.left + wide, box.bottom - 5}, color)
	w.hit(id, box)
}

// switchButton is a small on/off pill for the Settings rows.
func (w *Window) switchButton(hdc uintptr, id string, box rect, on bool) {
	if on {
		panel(hdc, box, accent, accent, buttonRadius)
		drawText(hdc, "ON", rect{box.left, box.top, box.right, box.bottom}, w.fonts.monoBold, paper2,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	} else {
		panel(hdc, box, paper2, ruleStrong, buttonRadius)
		drawText(hdc, "OFF", rect{box.left, box.top, box.right, box.bottom}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	w.hit(id, box)
}

func (w *Window) hit(id string, box rect) {
	w.hits = append(w.hits, hotspot{id: id, box: box})
}

// --- drawing primitives -----------------------------------------------------

type piece struct {
	text  string
	font  syscall.Handle
	color uintptr
}

// drawMixed centres a line made of differently styled pieces, which is how
// "Drop photos here." keeps its italic word without HTML.
func drawMixed(hdc uintptr, box rect, _ syscall.Handle, parts []piece) {
	total := int32(0)
	for _, part := range parts {
		total += textWidth(hdc, part.text, part.font)
	}
	x := (box.left + box.right - total) / 2
	for _, part := range parts {
		flags := uintptr(dtSingleLine | dtVCenter | dtNoPrefix)
		if strings.ContainsRune(part.text, '\n') {
			flags = dtNoPrefix | dtWordBreak
		}
		drawText(hdc, part.text, rect{x, box.top, box.right, box.bottom}, part.font, part.color, flags)
		x += textWidth(hdc, part.text, part.font)
	}
}

func textWidth(hdc uintptr, text string, font syscall.Handle) int32 {
	if text == "" || font == 0 {
		return 0
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	defer procSelectObject.Call(hdc, previous)

	var size struct{ width, height, a, b int32 }
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(value)), uintptr(len([]rune(text))), uintptr(unsafe.Pointer(&size)))
	return size.width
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

// drawGlyph is the brand mark: four corner brackets around a dot, the same
// shape the page draws in SVG.
func drawGlyph(hdc uintptr, box rect, color uintptr) {
	pen, _, _ := procCreatePen.Call(0, 2, color)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	procSetBkMode.Call(hdc, 1)
	brush, _, _ := procGetStockObject.Call(nullBrush)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)

	wide := box.right - box.left
	tall := box.bottom - box.top
	unit := wide / 4
	if tall/4 < unit {
		unit = tall / 4
	}

	// Four L-shaped corners.
	for _, corner := range []struct{ x, y, dx, dy int32 }{
		{box.left, box.top, 1, 1},
		{box.right, box.top, -1, 1},
		{box.left, box.bottom, 1, -1},
		{box.right, box.bottom, -1, -1},
	} {
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y+corner.dy*unit*0), 0)
		procLineTo.Call(hdc, uintptr(corner.x+corner.dx*unit), uintptr(corner.y))
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y), 0)
		procLineTo.Call(hdc, uintptr(corner.x), uintptr(corner.y+corner.dy*unit))
	}

	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, previous)
	procDeleteObject.Call(pen)

	center := rect{(box.left + box.right) / 2, (box.top + box.bottom) / 2, 0, 0}
	circle(hdc, center.left, center.top, wide/10+1, color)
}

// circle fills a small disc, used for the status dot and the mark's centre.
func circle(hdc uintptr, x, y, radius int32, color uintptr) {
	pen, _, _ := procCreatePen.Call(1, 1, color)
	brush, _, _ := procCreateSolidBrush.Call(color)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	procEllipse.Call(hdc, uintptr(x-radius), uintptr(y-radius), uintptr(x+radius), uintptr(y+radius))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

// panel fills a rounded rectangle and, when a border colour is given, strokes
// it. This is the page's card and button shape.
func panel(hdc uintptr, box rect, background, border uintptr, radius int32) {
	brush, _, _ := procCreateSolidBrush.Call(background)
	pen, _, _ := procCreatePen.Call(0, 1, border)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom),
		uintptr(radius*2), uintptr(radius*2))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)
}

// stroke outlines a rectangle inside an existing panel.
func stroke(hdc uintptr, box rect, color uintptr, width, inset int32) {
	pen, _, _ := procCreatePen.Call(0, uintptr(width), color)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	brush, _, _ := procGetStockObject.Call(nullBrush)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	procRoundRect.Call(hdc, uintptr(box.left+inset), uintptr(box.top+inset), uintptr(box.right-inset), uintptr(box.bottom-inset), 16, 16)
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, previous)
	procDeleteObject.Call(pen)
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

func pinState(set bool) string {
	if set {
		return "set"
	}
	return "not set"
}

func filename(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 && i+1 < len(path) {
		return path[i+1:]
	}
	return path
}

func countdown(deadline time.Time) string {
	left := int(time.Until(deadline).Seconds())
	if left < 0 {
		left = 0
	}
	return fmt.Sprintf("expires in %d:%02d", left/60, left%60)
}
