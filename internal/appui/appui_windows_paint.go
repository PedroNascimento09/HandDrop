//go:build windows

package appui

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The palette, type scale and shapes are the ones the browser page used: warm
// paper, green-black ink, one deep evergreen accent, printed rather than
// webby. GDI has no CSS, so the tokens are written out here, in design units;
// gdiZoom turns them into the display's pixels once per frame.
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

	// qrSide is the printed code's edge in design units.
	qrSide = 260

	halftone = 4
)

// gdiZoom is the design-unit to device-pixel factor of the frame being drawn.
// Painting happens on the window's own thread, so a package variable is one
// source of truth for every primitive below.
var gdiZoom = 1.0

// audit, when set, records what a frame drew. The window never sets it: the
// off-screen scale proofs do, so they can measure clipping, overlap, reflow and
// hit alignment on the exact frames they render.
var audit *frameAudit

type textDraw struct {
	box      rect // design units, the rectangle the draw was given
	pixels   rect // the same rectangle in device pixels
	width    int32
	height   int32
	ellipsis bool
	wraps    bool
	text     string
}

type frameAudit struct {
	zoom     float64
	client   rect
	texts    []textDraw
	hotspots []hotspot
	flags    map[string]int32
}

// mark records a layout decision the scale proofs assert on.
func (w *Window) mark(name string, value int32) {
	if audit != nil {
		audit.flags[name] = value
	}
}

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

// surface is the off-screen bitmap every frame is composed into. Reusing it is
// what keeps a repaint from allocating a couple of megabytes each second.
type surface struct {
	dc     uintptr
	bitmap syscall.Handle
	old    syscall.Handle
	width  int32
	height int32
}

// solid paints, pens and measured strings are reused for the life of the
// process: GDI object creation shows up immediately in a window that redraws.
type penKey struct {
	color uintptr
	width int32
}

type widthKey struct {
	font syscall.Handle
	text string
}

var (
	brushCache = map[uintptr]uintptr{}
	penCache   = map[penKey]uintptr{}
	widthCache = map[widthKey]int32{}
	// fontTracking is the letter-spacing, in device pixels, each face is drawn
	// with. Measuring and drawing share it, so a tracked label still fits the
	// rectangle the layout gave it.
	fontTracking = map[syscall.Handle]int32{}
)

func (w *Window) ensureFonts(zoom float64) {
	if w.fonts.brand != 0 && math.Abs(w.fontScale-zoom) < 0.01 {
		return
	}
	w.dropFonts()
	size := func(design int32) int32 {
		value := devicePixels(design, zoom)
		if value < 8 {
			value = 8
		}
		return value
	}
	// Newsreader is a web font; Georgia is the closest thing Windows already
	// has, so the whole window speaks it: headings, labels, chips, switches
	// and the small tracked lines. One voice everywhere is what keeps the
	// window from reading as two different apps.
	//
	// Every weight below has a real face on the machine: GDI only switches to
	// the bold cut at 700, so asking Georgia for 600 would make Windows smear
	// the regular one, which is what turned small text fuzzy.
	w.fonts.brand = makeFont(size(21), fwBold, false, "Georgia")
	w.fonts.display = makeFont(size(30), fwNormal, false, "Georgia")
	w.fonts.italic = makeFont(size(30), fwNormal, true, "Georgia")
	w.fonts.lead = makeFont(size(26), fwNormal, false, "Georgia")
	w.fonts.mid = makeFont(size(19), fwNormal, false, "Georgia")
	w.fonts.body = makeFont(size(14), fwNormal, false, "Georgia")
	w.fonts.bodyBold = makeFont(size(14), fwBold, false, "Georgia")
	w.fonts.mono = makeFont(size(11), fwNormal, false, "Georgia")
	w.fonts.monoBold = makeFont(size(11), fwBold, false, "Georgia")
	w.fonts.tab = makeFont(size(11), fwBold, false, "Georgia")
	w.fontScale = zoom

	// The page sets its mono labels apart with letter-spacing; without it the
	// small caps read as a grey smear at this size.
	tracking := devicePixels(1, zoom)
	if tracking < 1 {
		tracking = 1
	}
	for _, font := range []syscall.Handle{w.fonts.mono, w.fonts.monoBold, w.fonts.tab} {
		fontTracking[font] = tracking
	}
}

func (w *Window) dropFonts() {
	for _, font := range []syscall.Handle{
		w.fonts.brand, w.fonts.display, w.fonts.italic, w.fonts.lead, w.fonts.mid,
		w.fonts.body, w.fonts.bodyBold, w.fonts.mono, w.fonts.monoBold, w.fonts.tab,
	} {
		if font != 0 {
			procDeleteObject.Call(uintptr(font))
		}
	}
	w.fonts = windowFonts{}
	w.fontScale = 0
	widthCache = map[widthKey]int32{}
	fontTracking = map[syscall.Handle]int32{}
}

// ensureSurface returns the memory DC for this size, building it only when the
// size actually changed.
func (w *Window) ensureSurface(reference uintptr, width, height int32) uintptr {
	w.mu.Lock()
	current := w.surface
	w.mu.Unlock()
	if current != nil && current.width == width && current.height == height {
		return current.dc
	}

	dc, _, _ := procCreateCompatibleDC.Call(reference)
	if dc == 0 {
		return 0
	}
	bitmap, _, _ := procCreateCompatibleBitmap.Call(reference, uintptr(width), uintptr(height))
	if bitmap == 0 {
		procDeleteDC.Call(dc)
		return 0
	}
	old, _, _ := procSelectObject.Call(dc, bitmap)

	next := &surface{dc: dc, bitmap: syscall.Handle(bitmap), old: syscall.Handle(old), width: width, height: height}
	w.mu.Lock()
	previous := w.surface
	w.surface = next
	w.mu.Unlock()
	releaseSurface(previous)
	return dc
}

func (w *Window) dropSurface() {
	w.mu.Lock()
	previous := w.surface
	w.surface = nil
	w.mu.Unlock()
	releaseSurface(previous)
}

func releaseSurface(s *surface) {
	if s == nil {
		return
	}
	procSelectObject.Call(s.dc, uintptr(s.old))
	procDeleteObject.Call(uintptr(s.bitmap))
	procDeleteDC.Call(s.dc)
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

// zoomFor is the factor this window draws its design at right now.
func (w *Window) zoomFor(clientW, clientH int32) float64 {
	w.mu.Lock()
	dpi := w.dpi
	forced := w.forced
	w.mu.Unlock()
	if forced > 0 {
		// The forced scale replaces the monitor's, then the same fit applies:
		// a window the screen cannot show at that scale shrinks uniformly.
		return fitZoom(int(math.Round(forced*96)), int(clientW), int(clientH))
	}
	return fitZoom(int(dpi), int(clientW), int(clientH))
}

// clientZoom is the zoom the current frame recorded its hotspots with, so the
// pointer can be mapped back into design units.
func (w *Window) clientZoom() float64 {
	w.mu.Lock()
	forced := w.forced
	client := w.lastClient
	w.mu.Unlock()
	if forced > 0 {
		return forced
	}
	if w.hwnd != 0 {
		var live rect
		procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&live)))
		if live.right > 0 && live.bottom > 0 {
			client = live
		}
	}
	if client.right > 0 && client.bottom > 0 {
		return w.zoomFor(client.right, client.bottom)
	}
	return 1
}

// paintWindow draws the masthead, the tabs, the active pane and the footer into
// an off-screen bitmap, then copies it in one go.
func paintWindow(handle syscall.Handle) {
	var paint paintStruct
	hdc, _, _ := procBeginPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))
	defer procEndPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))

	var client rect
	procGetClientRect.Call(uintptr(handle), uintptr(unsafe.Pointer(&client)))
	width, height := client.right, client.bottom
	if width <= 0 || height <= 0 {
		return
	}

	w := current()
	if w == nil {
		fillPixels(hdc, rect{0, 0, width, height}, paper)
		return
	}

	zoom := w.zoomFor(width, height)
	mem := w.ensureSurface(hdc, width, height)
	if mem == 0 {
		return
	}
	w.compose(mem, width, height, zoom)
	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, srccopy)
}

// compose draws one whole frame into dc, which has to be a buffer of exactly
// width×height device pixels. The window paints through here and the off-screen
// scale proofs render through the same call, so a measured frame and a real
// frame cannot drift apart.
func (w *Window) compose(dc uintptr, width, height int32, zoom float64) {
	gdiZoom = zoom
	w.ensureFonts(zoom)
	if audit != nil {
		audit.zoom = zoom
		audit.client = rect{0, 0, width, height}
		audit.flags["zoom"] = int32(math.Round(zoom * 100))
	}
	fillPixels(dc, rect{0, 0, width, height}, paper)

	w.mu.Lock()
	w.lastClient = rect{0, 0, width, height}
	state := w.state
	send := w.send
	request := w.receive
	sendQR := w.qr
	receiveQR := w.recvQR
	view := w.pane
	pin := w.pin
	notice := w.notice
	noticeBad := w.noticeBad
	busy := w.busy
	w.hits = w.hits[:0]
	w.mu.Unlock()

	designW := int32(math.Round(float64(width) / zoom))
	designH := int32(math.Round(float64(height) / zoom))

	margin := int32(32)
	w.masthead(dc, designW, state)
	w.tabs(dc, designW, margin, view)

	box := rect{margin, 142, designW - margin, designH - 58}
	if box.right > box.left && box.bottom > box.top {
		switch view {
		case paneReceive:
			w.receivePane(dc, box, state, request, receiveQR, busy)
		case paneSettings:
			w.settingsPane(dc, box, state, pin)
		default:
			w.sendPane(dc, box, state, send, sendQR, busy)
		}
	}

	message := notice
	if busy != "" {
		message = busy
	}
	w.footer(dc, designW, designH, margin, message, noticeBad && busy == "")
}

// footer is the small print. On a narrow window the right-hand promise is the
// first thing to go, so the notice keeps its room instead of being clipped.
func (w *Window) footer(hdc uintptr, width, height, margin int32, message string, failed bool) {
	line := rect{margin, height - 44, width - margin, height - 20}
	ink := accent
	if failed {
		ink = bad
	}
	w.mark("footer-right", boolValue(footerRightFits(width)))
	if footerRightFits(width) {
		const promise = "NO APP ON THE PHONE · NOTHING LEAVES YOUR WI-FI"
		wide := textWidth(hdc, promise, w.fonts.monoBold)
		if line.left+wide+40 < line.right-wide {
			drawText(hdc, strings.ToUpper(message), rect{line.left, line.top, line.right - wide - 40, line.bottom},
				w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			drawText(hdc, promise, rect{line.right - wide, line.top, line.right, line.bottom},
				w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix|dtRight)
			return
		}
	}
	drawText(hdc, strings.ToUpper(message), line, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// masthead is the brand line: the mark, the name, the edition and the status.
func (w *Window) masthead(hdc uintptr, width int32, state snapshot) {
	const left = int32(32)

	mark := rect{left, 18, left + 34, 52}
	brandMark(hdc, deviceRect(mark))

	drawText(hdc, "HandDrop", rect{left + 48, 16, left + 260, 40}, w.fonts.brand, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "PHONE AND PC · NO APP ON THE PHONE", rect{left + 48, 40, left + 440, 56}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// The edition sits alone at the right edge; the brand line carries no
	// status badge.
	if label := "v" + state.Version; label != "" {
		right := width - 32
		wide := textWidth(hdc, label, w.fonts.monoBold)
		box := rect{right - wide, 24, right, 48}
		if box.left > left+460 {
			drawText(hdc, label, box, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
		}
	}

	fill(hdc, rect{left, 62, width - 32, 64}, ink)
}

// tabs are tracked labels over a rule, the active one underlined in accent.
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
	total := box.right - box.left
	asideGap := int32(40)

	if drop == nil {
		// Two columns while there is room for both; the sheet takes the full
		// width on a narrow window instead of squeezing the aside.
		cardRight := box.right
		showAside := asideFits(total)
		w.mark("aside", boolValue(showAside))
		if showAside {
			cardRight = box.right - 340 - asideGap
		}
		card := rect{box.left, box.top + 6, cardRight, box.top + 300}
		w.dropCard(hdc, card)

		line := rect{box.left, box.top + 318, cardRight, box.top + 342}
		prefix := "IN EXPLORER: SELECT PHOTOS, THEN PRESS"
		prefixWide := textWidth(hdc, prefix, w.fonts.monoBold)
		keyWidth := textWidth(hdc, state.Hotkey, w.fonts.monoBold) + 20
		keyX := line.left + prefixWide + 8
		if keyX+keyWidth > cardRight {
			keyX = cardRight - keyWidth
			prefixWide = keyX - 8 - line.left
		}
		drawText(hdc, prefix, rect{line.left, line.top, line.left + prefixWide, line.bottom}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		panel(hdc, rect{keyX, line.top + 2, keyX + keyWidth, line.bottom - 2}, paper2, ruleStrong, 2)
		drawText(hdc, state.Hotkey, rect{keyX, line.top, keyX + keyWidth, line.bottom}, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

		if showAside {
			w.howItWorks(hdc, rect{cardRight + asideGap, box.top + 6, box.right, box.top + 336}, state)
		}
		w.arrivals(hdc, rect{box.left, box.top + 372, box.right, box.bottom}, state)
		return
	}

	// A live drop is one card and nothing else: the code, its countdown and a
	// way out. The window chrome stays; the pane does not compete with the
	// thing the phone has to look at.
	const pad = int32(24)
	cardWidth := qrSide + pad*2
	cardHeight := qrSide + pad*2 + 34
	left := box.left + (total-cardWidth)/2
	top := box.top + (box.bottom-box.top-cardHeight)/2
	if left < box.left {
		left = box.left
	}
	if top < box.top {
		top = box.top
	}
	card := rect{left, top, left + cardWidth, top + cardHeight}
	panel(hdc, card, white, ruleStrong, 1)

	code4 := rect{card.left + pad, card.top + pad, card.left + pad + qrSide, card.top + pad + qrSide}
	if code != nil {
		drawFrame(hdc, code, code4.left, code4.top, qrSide)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{code4.left, code4.centerY() - 12, code4.right, code4.centerY() + 12},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	drawText(hdc, strings.ToUpper(countdown(drop.expires)),
		rect{card.left + pad, card.bottom - 40, card.right - pad, card.bottom - 12},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

	// The × in the corner discards the batch and spends the link at once.
	shut := rect{card.right - 40, card.top + 8, card.right - 8, card.top + 40}
	if w.hover == "send:reset" {
		panel(hdc, shut, paper3, paper3, 2)
	}
	crossMark(hdc, rect{shut.left + 10, shut.top + 10, shut.right - 10, shut.bottom - 10}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("send:reset", shut)
}

// crossMark paints an × between the corners of a design rectangle.
func crossMark(hdc uintptr, box rect, color uintptr, width int32) {
	pen := penFor(color, width)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	pixels := deviceRect(box)
	procMoveToEx.Call(hdc, uintptr(pixels.left), uintptr(pixels.top), 0)
	procLineTo.Call(hdc, uintptr(pixels.right), uintptr(pixels.bottom))
	procMoveToEx.Call(hdc, uintptr(pixels.right), uintptr(pixels.top), 0)
	procLineTo.Call(hdc, uintptr(pixels.left), uintptr(pixels.bottom))
	procSelectObject.Call(hdc, previous)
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
		stroke(hdc, box, ruleStrong, 1, 1, 1)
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
func (w *Window) receivePane(hdc uintptr, box rect, state snapshot, request *request, code *frame, busy string) {
	if request == nil {
		total := box.right - box.left
		showArt := receiveArtFits(total)
		w.mark("receive-art", boolValue(showArt))
		textRight := box.right
		if showArt {
			textRight = box.left + 430
		}

		drawText(hdc, "Receive", rect{box.left, box.top, box.left + 300, box.top + 40}, w.fonts.display, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "YOUR PHONE, ONE SCAN AWAY", rect{box.left, box.top + 42, box.left + 420, box.top + 60},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

		drawText(hdc, "Photos land straight in a folder on this PC.\nNo app on the phone, no account, nothing in the cloud.",
			rect{box.left, box.top + 72, textRight, box.top + 116}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

		w.button(hdc, "receive:start", rect{box.left, box.top + 132, box.left + 210, box.top + 176}, "Generate a code", true)
		drawText(hdc, "OR PRESS "+strings.ToUpper(state.ReceiveHotkey)+" ANYWHERE",
			rect{box.left, box.top + 186, box.left + 360, box.top + 206},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)

		if showArt {
			artWidth := int32(300)
			if total > 470 {
				artWidth = total - 470
			}
			if artWidth > 420 {
				artWidth = 420
			}
			art := rect{box.right - artWidth, box.top, box.right, box.top + 250}
			panel(hdc, art, paper2, rule, 1)
			center := (art.left + art.right) / 2
			drawGlyph(hdc, rect{center - 26, art.top + 62, center + 26, art.top + 114}, ink)
			drawText(hdc, "Your QR code appears here", rect{art.left + 12, art.top + 148, art.right - 12, art.top + 172},
				w.fonts.mid, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
		}

		w.arrivals(hdc, rect{box.left, box.top + 288, box.right, box.bottom}, state)
		return
	}

	qr := rect{box.left, box.top + 6, box.left + qrSide + 40, box.top + 6 + qrSide + 40}
	panel(hdc, qr, white, ink, 1)
	if code != nil {
		drawFrame(hdc, code, qr.left+20, qr.top+20, qrSide)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{qr.left + 20, qr.centerY() - 15, qr.right - 20, qr.centerY() + 15},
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
	if box.bottom-box.top < 60 {
		return
	}
	fill(hdc, rect{box.left, box.top, box.right, box.top + 2}, ink)
	drawText(hdc, "Received photos", rect{box.left, box.top + 12, box.left + 220, box.top + 40}, w.fonts.mid, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	right := box.right
	for _, action := range []struct {
		id, label string
	}{
		{"received:clear", "Clear history"},
		{"received:open", "Open received folder"},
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

// settingsPane is the page's Settings drawer, laid out in two columns. The
// columns share whatever width the window has instead of assuming 1000px.
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pin string) {
	drawText(hdc, "PREFERENCES", rect{box.left, box.top, box.left + 300, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Settings", rect{box.left, box.top + 22, box.left + 300, box.top + 58}, w.fonts.lead, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	total := box.right - box.left
	columnWidth := settingsColumnWidth(total)
	pair := columnWidth*2 + settingsGap
	if pair > total {
		pair = total
	}
	origin := box.left
	if pair < total {
		// A very wide window gets the two columns as one centred pair instead
		// of two islands with a hole between them.
		origin = box.left + (total-pair)/2
	}
	left := origin
	right := left + columnWidth
	column := origin + columnWidth + settingsGap
	colRight := column + columnWidth
	w.mark("settings-column", columnWidth)
	y := box.top + 82

	y = w.section(hdc, left, y, right, "TRANSFERS", "01")

	// One row grammar for the whole pane: label and action on the first line,
	// the setting's own value or switch beside them, and a hint underneath.
	folderAction := "CHOOSE FOLDER"
	folderWide := textWidth(hdc, folderAction, w.fonts.monoBold)
	drawText(hdc, "Saving to", rect{left, y, right - folderWide - 18, y + 24}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.textButton(hdc, "settings:folder", rect{right - folderWide, y, right, y + 24}, "Choose folder")
	drawText(hdc, shortenMiddle(state.ReceiveFolder, 52), rect{left, y + 26, right, y + 48}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 62

	fill(hdc, rect{left, y - 10, right, y - 9}, rule)
	zipSwitch := rect{right - 76, y + 1, right, y + 33}
	drawText(hdc, "One ZIP file", rect{left, y, zipSwitch.left - 12, y + 28}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:zip", zipSwitch, state.ReceiveZip)
	drawText(hdc, "Bundle a batch into one archive.", rect{left, y + 34, right, y + 56}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 84
	y = w.section(hdc, left, y, right, "SECURITY", "02")

	// A settings row puts its control at the column's right edge, so label,
	// state and action read on one line instead of a ladder of boxes.
	modeSwitch := rect{right - 76, y + 1, right, y + 33}
	drawText(hdc, "Security mode", rect{left, y, modeSwitch.left - 12, y + 28}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:security", modeSwitch, state.SecurityMode)
	modeHint := "Off. A phone connects with no PIN."
	if state.SecurityMode {
		modeHint = "Ask for the PIN before a phone can connect."
	}
	drawText(hdc, modeHint, rect{left, y + 34, right, y + 56}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 70

	// The PIN is one row: what it is, whether one exists, and the action that
	// opens the six-box editor. No field sits here uninvited.
	fill(hdc, rect{left, y - 12, right, y - 11}, rule)
	pinLabel := "Access PIN"
	drawText(hdc, pinLabel, rect{left, y, left + 130, y + 24}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	valueLeft := left + textWidth(hdc, pinLabel, w.fonts.body) + 20
	value := "Not set"
	if state.PinSet {
		value = "Set · six digits"
	}
	valueRight := right
	if !w.pinEditing {
		action := "Set PIN"
		if state.PinSet {
			action = "Change PIN"
		}
		wide := textWidth(hdc, strings.ToUpper(action), w.fonts.monoBold)
		valueRight = right - wide - 18
		w.textButton(hdc, "settings:pin-edit", rect{valueRight + 18, y, right, y + 24}, action)
	}
	drawText(hdc, value, rect{valueLeft, y, valueRight, y + 24}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 34

	if w.pinEditing {
		// Six boxes say "six digits" without a sentence; the next empty box
		// holds the caret, so the field reads as ready for the keyboard.
		const boxWidth, boxHeight, gap = int32(28), int32(36), int32(6)
		newPinInk := muted
		if w.pinInvalid {
			newPinInk = bad
		}
		drawText(hdc, "NEW PIN", rect{left, y, left + 130, y + 16}, w.fonts.monoBold, newPinInk,
			dtSingleLine|dtVCenter|dtNoPrefix)
		y += 20
		for i := int32(0); i < 6; i++ {
			cell := rect{left + i*(boxWidth+gap), y, left + i*(boxWidth+gap) + boxWidth, y + boxHeight}
			border, mark := ruleStrong, accent
			if w.pinInvalid {
				border, mark = bad, bad
			}
			if i == int32(len(pin)) {
				border = mark
			}
			panel(hdc, cell, paper2, border, 2)
			switch {
			case i < int32(len(pin)):
				discAA(hdc, devicePixels(cell.left+14, gdiZoom), devicePixels(cell.top+18, gdiZoom),
					max32(1, devicePixels(4, gdiZoom)), mark)
			case i == int32(len(pin)):
				fill(hdc, rect{cell.left + 13, cell.top + 9, cell.left + 15, cell.bottom - 9}, mark)
			}
		}
		boxesRight := left + 6*(boxWidth+gap) - gap
		if right-boxesRight >= 212 {
			save := rect{boxesRight + 16, y, boxesRight + 116, y + boxHeight}
			w.button(hdc, "settings:pin", save, "Save PIN", len(pin) == 6)
			w.button(hdc, "settings:pin-cancel", rect{save.right + 10, y, save.right + 94, y + boxHeight}, "Cancel", false)
		} else {
			save := rect{left, y + boxHeight + 10, left + 100, y + boxHeight*2 + 10}
			w.button(hdc, "settings:pin", save, "Save PIN", len(pin) == 6)
			w.button(hdc, "settings:pin-cancel", rect{save.right + 10, save.top, save.right + 94, save.bottom}, "Cancel", false)
			y += boxHeight + 10
		}
		y += boxHeight + 8
	}

	y2 := w.section(hdc, column, box.top+82, colRight, "SHORTCUTS", "03")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Send shortcut", state.Hotkey, "send")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Receive shortcut", state.ReceiveHotkey, "receive")

	y2 = w.section(hdc, column, y2+18, colRight, "PHONES", "04")
	if len(state.Pairs) == 0 {
		drawText(hdc, "No phones remembered yet.", rect{column, y2, colRight, y2 + 22}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
		y2 += 24
	} else {
		for i, device := range state.Pairs {
			if i == 4 {
				drawText(hdc, fmt.Sprintf("and %d more", len(state.Pairs)-4), rect{column, y2, colRight, y2 + 22},
					w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
				break
			}
			label := device.Label
			if when, err := time.Parse(time.RFC3339, device.LastSeen); err == nil {
				label += " · " + ago(when)
			}
			drawText(hdc, shortenMiddle(label, 26), rect{column, y2, colRight - 80, y2 + 22}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "pair:"+device.ID, rect{colRight - 72, y2, colRight, y2 + 22}, "Forget")
			y2 += 28
		}
	}

	y2 = w.section(hdc, column, y2+26, colRight, "ABOUT", "05")
	drawText(hdc, "HandDrop "+state.Version, rect{column, y2, colRight, y2 + 22}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "No app on the phone. Nothing leaves your Wi-Fi.", rect{column, y2 + 24, colRight, y2 + 46},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "settings:log", rect{column, y2 + 54, column + 130, y2 + 86}, "Open log")
	// The notice itself is the footer's job; drawing it here would put it on
	// top of the PIN field as soon as the window is short.
}

// shortcutRow is one editable shortcut: the keys, and the action that puts the
// row in record mode.
func (w *Window) shortcutRow(hdc uintptr, left, y, right int32, label, keys, which string) int32 {
	drawText(hdc, label, rect{left, y, left + 170, y + 24}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	if w.recording == which {
		drawText(hdc, "PRESS KEYS…", rect{left + 170, y, right - 64, y + 24}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "shortcut:cancel", rect{right - 56, y, right, y + 24}, "Cancel")
		return y + 30
	}
	keysWide := textWidth(hdc, keys, w.fonts.monoBold) + 20
	keysBox := rect{right - 78 - keysWide, y + 2, right - 78, y + 26}
	panel(hdc, keysBox, paper2, ruleStrong, 2)
	drawText(hdc, keys, rect{keysBox.left, keysBox.top, keysBox.right, keysBox.bottom}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "shortcut:"+which, rect{right - 68, y, right, y + 24}, "Change")
	return y + 30
}

// section is a drawer section head: small tracked title, number, hard rule.
func (w *Window) section(hdc uintptr, left, y, right int32, title, number string) int32 {
	fill(hdc, rect{left, y, right, y + 1}, rule)
	drawText(hdc, title, rect{left, y + 8, left + 240, y + 28}, w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, number, rect{right - 30, y + 8, right, y + 28}, w.fonts.monoBold, ruleStrong,
		dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
	return y + 40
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

// textButton is the underlined tracked action the page uses for secondary paths.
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
	if audit != nil {
		audit.hotspots = append(audit.hotspots, hotspot{id: id, box: box})
	}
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

// textWidth measures in design units, so layout can stay zoom-agnostic while
// the glyphs are already cut at the display's real size.
func textWidth(hdc uintptr, text string, font syscall.Handle) int32 {
	if text == "" || font == 0 {
		return 0
	}
	key := widthKey{font: font, text: text}
	if width, ok := widthCache[key]; ok {
		return width
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	defer procSelectObject.Call(hdc, previous)
	defer procSetCharExtra.Call(hdc, 0)
	procSetCharExtra.Call(hdc, uintptr(trackingFor(font)))

	var size struct{ width, height, a, b int32 }
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(value)), uintptr(len([]rune(text))),
		uintptr(unsafe.Pointer(&size)))
	width := int32(math.Round(float64(size.width) / gdiZoom))
	widthCache[key] = width
	return width
}

func drawText(hdc uintptr, text string, box rect, font syscall.Handle, color, flags uintptr) {
	if text == "" || font == 0 {
		return
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	// DrawText right-aligns with the face's own advance, which does not include
	// the letter-spacing it then draws with: a tracked label pushed against the
	// right edge had its last glyph clipped. Measure it here instead.
	if flags&dtRight != 0 {
		if extra := trackingFor(font); extra > 0 {
			wide := textWidth(hdc, text, font)
			box.left = box.right - wide
			box.right = box.right + extra
			flags &^= dtRight
		}
	}
	target := deviceRect(box)
	auditText(hdc, text, box, font, flags)
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	procSetBkMode.Call(hdc, 1) // transparent
	procSetTextColor.Call(hdc, color)
	if extra := trackingFor(font); extra > 0 {
		procSetCharExtra.Call(hdc, uintptr(extra))
		defer procSetCharExtra.Call(hdc, 0)
	}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&target)), flags)
	procSelectObject.Call(hdc, previous)
}

// auditText measures a string in the pixels the frame will draw it in, so the
// proofs can compare it with the rectangle it was given.
func auditText(hdc uintptr, text string, box rect, font syscall.Handle, flags uintptr) {
	if audit == nil || font == 0 {
		return
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	defer procSelectObject.Call(hdc, previous)
	defer procSetCharExtra.Call(hdc, 0)
	procSetCharExtra.Call(hdc, uintptr(trackingFor(font)))

	tm := textMetric{}
	procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))

	// DT_CALCRECT lays the string out exactly as the draw will: same rectangle,
	// same wrapping flags.
	wrapped := deviceRect(box)
	if value, err := syscall.UTF16PtrFromString(text); err == nil {
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0),
			uintptr(unsafe.Pointer(&wrapped)), flags|dtCalcRect)
	}

	wide := int32(0)
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		value, err := syscall.UTF16PtrFromString(line)
		if err != nil {
			continue
		}
		var size struct{ width, height, a, b int32 }
		procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(value)), uintptr(len([]rune(line))),
			uintptr(unsafe.Pointer(&size)))
		if size.width > wide {
			wide = size.width
		}
	}
	height := tm.height
	if wrapped.bottom > wrapped.top {
		height = wrapped.bottom - wrapped.top
	}
	audit.texts = append(audit.texts, textDraw{
		box:      box,
		pixels:   deviceRect(box),
		width:    wide,
		height:   height,
		ellipsis: flags&dtEndEllipse != 0,
		wraps:    flags&dtWordBreak != 0,
		text:     text,
	})
}

// deviceRect maps a design rectangle onto the pixel grid.
func deviceRect(box rect) rect {
	return rect{
		left:   devicePixels(box.left, gdiZoom),
		top:    devicePixels(box.top, gdiZoom),
		right:  devicePixels(box.right, gdiZoom),
		bottom: devicePixels(box.bottom, gdiZoom),
	}
}

// drawGlyph is the brand mark: four corner brackets around a dot, the same
// shape the page draws in SVG.
func drawGlyph(hdc uintptr, box rect, color uintptr) {
	pen := penFor(color, hairline())
	previous, _, _ := procSelectObject.Call(hdc, pen)
	procSetBkMode.Call(hdc, 1)
	brush, _, _ := procGetStockObject.Call(nullBrush)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)

	pixels := deviceRect(box)
	wide := pixels.right - pixels.left
	tall := pixels.bottom - pixels.top
	unit := wide / 4
	if tall/4 < unit {
		unit = tall / 4
	}

	// Four L-shaped corners.
	for _, corner := range []struct{ x, y, dx, dy int32 }{
		{pixels.left, pixels.top, 1, 1},
		{pixels.right, pixels.top, -1, 1},
		{pixels.left, pixels.bottom, 1, -1},
		{pixels.right, pixels.bottom, -1, -1},
	} {
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y), 0)
		procLineTo.Call(hdc, uintptr(corner.x+corner.dx*unit), uintptr(corner.y))
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y), 0)
		procLineTo.Call(hdc, uintptr(corner.x), uintptr(corner.y+corner.dy*unit))
	}

	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, previous)

	radius := int32(math.Round(float64(wide) * 0.12))
	if radius < 2 {
		radius = 2
	}
	circle(hdc, box.left+(box.right-box.left)/2, box.top+(box.bottom-box.top)/2, radius, color)
}

// circle fills a small disc, used for the status dot and the mark's centre.
// It is blended into what is already on the surface, so a four-pixel dot comes
// out round instead of stepped.
func circle(hdc uintptr, x, y, radius int32, color uintptr) {
	discAA(hdc, devicePixels(x, gdiZoom), devicePixels(y, gdiZoom),
		max32(1, devicePixels(radius, gdiZoom)), color)
}

// trackingFor is the letter-spacing a face is drawn with.
func trackingFor(font syscall.Handle) int32 {
	return fontTracking[font]
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// hairline is one design pixel in device pixels, never zero.
func hairline() int32 {
	width := devicePixels(1, gdiZoom)
	if width < 1 {
		width = 1
	}
	return width
}

func solid(color uintptr) uintptr {
	if handle, ok := brushCache[color]; ok {
		return handle
	}
	handle, _, _ := procCreateSolidBrush.Call(color)
	brushCache[color] = handle
	return handle
}

func penFor(color uintptr, width int32) uintptr {
	key := penKey{color: color, width: width}
	if handle, ok := penCache[key]; ok {
		return handle
	}
	handle, _, _ := procCreatePen.Call(0, uintptr(width), color)
	penCache[key] = handle
	return handle
}

// panel fills a rounded rectangle and strokes it. This is the page's card and
// button shape.
func panel(hdc uintptr, box rect, background, border uintptr, radius int32) {
	pixels := deviceRect(box)
	wall := sampledColor(hdc, pixels.left-2, pixels.top-2, paper)
	roundRectAA(hdc, pixels, max32(1, devicePixels(radius, gdiZoom)), background, border, wall)
}

// stroke outlines a rectangle inside an existing panel.
func stroke(hdc uintptr, box rect, color uintptr, width, inset, radius int32) {
	pixels := deviceRect(box)
	edge := devicePixels(inset, gdiZoom)
	pixels = rect{pixels.left + edge, pixels.top + edge, pixels.right - edge, pixels.bottom - edge}
	wall := sampledColor(hdc, (pixels.left+pixels.right)/2, (pixels.top+pixels.bottom)/2, paper)
	ringAA(hdc, pixels, max32(1, devicePixels(radius, gdiZoom)), color, wall)
}

// drawFrame puts the QR bitmap down at design coordinates. The source is
// decoded larger than it is shown and halftoned down, which keeps the modules
// square instead of letting them shimmer.
func drawFrame(hdc uintptr, picture *frame, x, y int32, side int32) {
	if picture == nil || picture.size <= 0 || len(picture.pix) != picture.size*picture.size*4 {
		return
	}
	info := bitmapInfo{
		size:     40,
		width:    int32(picture.size),
		height:   -int32(picture.size),
		planes:   1,
		bitCount: 32,
	}
	procSetStretchBltMode.Call(hdc, halftone)
	procSetBrushOrgEx.Call(hdc, 0, 0, 0)
	left := devicePixels(x, gdiZoom)
	top := devicePixels(y, gdiZoom)
	width := devicePixels(side, gdiZoom)
	procStretchDIBits.Call(hdc,
		uintptr(left), uintptr(top), uintptr(width), uintptr(width),
		0, 0, uintptr(picture.size), uintptr(picture.size),
		uintptr(unsafe.Pointer(&picture.pix[0])),
		uintptr(unsafe.Pointer(&info)),
		0, srccopy)
}

// fill paints a design rectangle.
func fill(hdc uintptr, box rect, color uintptr) {
	pixels := deviceRect(box)
	fillPixels(hdc, pixels, color)
}

// fillPixels paints a rectangle that is already in device pixels.
func fillPixels(hdc uintptr, box rect, color uintptr) {
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), solid(color))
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
	left := int(deadline.Sub(clock()).Seconds())
	if left < 0 {
		left = 0
	}
	return fmt.Sprintf("expires in %d:%02d", left/60, left%60)
}
