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
	ink         = rgb(0x13, 0x22, 0x1a)
	inkSoft     = rgb(0x34, 0x45, 0x3b)
	muted       = rgb(0x5c, 0x68, 0x5d)
	paper       = rgb(0xf2, 0xed, 0xe1)
	paper2      = rgb(0xfe, 0xfc, 0xf7)
	paper3      = rgb(0xe8, 0xe1, 0xd2)
	rule        = rgb(0xdc, 0xd5, 0xc6)
	ruleStrong  = rgb(0xb6, 0xad, 0x9a)
	accent      = rgb(0x0e, 0x4d, 0x36)
	accentPress = rgb(0x08, 0x39, 0x27)
	accentWash  = rgb(0xe1, 0xeb, 0xe3)
	accentSoft  = rgb(0xb1, 0xc7, 0xb8)
	brass       = rgb(0xb4, 0x86, 0x55)
	forest      = rgb(0x0d, 0x2b, 0x20)
	forestInk   = rgb(0xfc, 0xfa, 0xf3)
	forestMuted = rgb(0xb9, 0xc9, 0xbd)
	ok          = rgb(0x2f, 0x7a, 0x53)
	bad         = rgb(0x96, 0x3c, 0x35)
	white       = rgb(0xff, 0xff, 0xff)
	// shadow is drawn under every raised card. It is a real shadow in both
	// rooms; blending toward ink in the dark palette used to turn it into a
	// pale halo around every panel.
	shadow = rgb(0xd9, 0xd3, 0xc6)

	// backdropTop and backdropBottom give the page a soft paper fall without
	// a flat wall of one colour behind the cards.
	backdropTop    = rgb(0xf5, 0xf1, 0xe7)
	backdropBottom = rgb(0xed, 0xe6, 0xd9)
)

const (
	cardRadius   = 16
	buttonRadius = 9
	chipRadius   = 999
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
	brand     syscall.Handle
	display   syscall.Handle
	italic    syscall.Handle
	lead      syscall.Handle
	mid       syscall.Handle
	body      syscall.Handle
	bodyBold  syscall.Handle
	small     syscall.Handle
	smallBold syscall.Handle
	mono      syscall.Handle
	monoBold  syscall.Handle
	tab       syscall.Handle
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
	// Two voices: Georgia for the printed headings and the wordmark, Segoe UI
	// for everything a person reads or clicks. Georgia is the closest face
	// Windows ships to the web page's Newsreader; Segoe is what makes the
	// window feel like an app instead of a scanned leaflet.
	//
	// Every weight below has a real face on the machine: GDI only switches to
	// the bold cut at 700, so asking Segoe for 600 is the semibold cut, which
	// stays crisp at ten pixels where a smeared bold would not.
	w.fonts.brand = makeFont(size(21), fwBold, false, "Georgia")
	w.fonts.display = makeFont(size(34), fwNormal, false, "Georgia")
	w.fonts.italic = makeFont(size(34), fwNormal, true, "Georgia")
	w.fonts.lead = makeFont(size(27), fwNormal, false, "Georgia")
	w.fonts.mid = makeFont(size(20), fwNormal, false, "Georgia")
	w.fonts.body = makeFont(size(14), fwNormal, false, "Segoe UI")
	w.fonts.bodyBold = makeFont(size(13), fwSemibold, false, "Segoe UI")
	w.fonts.small = makeFont(size(12), fwNormal, false, "Segoe UI")
	w.fonts.smallBold = makeFont(size(12), fwSemibold, false, "Segoe UI")
	w.fonts.mono = makeFont(size(10), fwSemibold, false, "Segoe UI")
	w.fonts.monoBold = makeFont(size(10), fwBold, false, "Segoe UI")
	w.fonts.tab = makeFont(size(11), fwSemibold, false, "Segoe UI")
	w.fontScale = zoom

	// The page sets its small labels apart with letter-spacing; without it the
	// tracked lines read as a grey smear at this size.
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
		w.fonts.body, w.fonts.bodyBold, w.fonts.small, w.fonts.smallBold,
		w.fonts.mono, w.fonts.monoBold, w.fonts.tab,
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

	w.mu.Lock()
	w.lastClient = rect{0, 0, width, height}
	state := w.state
	send := w.send
	request := w.receive
	receipt := w.receiveReceipt
	sendQR := w.qr
	receiveQR := w.recvQR
	view := w.pane
	pin := w.pin
	notice := w.notice
	noticeBad := w.noticeBad
	busy := w.busy
	updatePrompt := w.updatePrompt
	updateState := w.updateState
	hotspotPrompt := w.hotspotPrompt
	hotspotQR := w.hotspotQR
	confirmation := w.confirm
	w.hits = w.hits[:0]
	w.mu.Unlock()

	applyPalette(state.Theme == "dark")
	w.updateFrameDecor(state.Theme)
	backdrop(dc, width, height)

	designW := int32(math.Round(float64(width) / zoom))
	designH := int32(math.Round(float64(height) / zoom))

	margin := int32(32)
	w.masthead(dc, designW, state)
	w.tabs(dc, designW, margin, view)

	box := rect{margin, 126, designW - margin, designH - 58}
	if box.right > box.left && box.bottom > box.top {
		switch view {
		case paneReceive:
			w.receivePane(dc, box, state, request, receipt, receiveQR, busy)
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
	if confirmation != nil {
		w.confirmationDialog(dc, designW, designH, confirmation)
	}
	if hotspotPrompt {
		w.hotspotDialog(dc, designW, designH, state, hotspotQR, busy)
	}
	if updatePrompt && state.Update != nil {
		w.updateDialog(dc, designW, designH, *state.Update, updateState)
	}
}

// backdrop lays a gentle vertical gradient over the client. It is drawn in
// bands, which is free next to a repaint and stops the page from reading as a
// flat beige wall behind the cards.
func backdrop(hdc uintptr, width, height int32) {
	const bands = 48
	for i := int32(0); i < bands; i++ {
		share := float64(i) / float64(bands-1)
		fillPixels(hdc, rect{0, height * i / bands, width, height * (i + 1) / bands},
			blendColors(backdropTop, backdropBottom, share))
	}
}

// footer is the small print. On a narrow window the right-hand promise is the
// first thing to go, so the notice keeps its room instead of being clipped.
func (w *Window) footer(hdc uintptr, width, height, margin int32, message string, failed bool) {
	line := rect{margin, height - 44, width - margin, height - 18}
	fill(hdc, rect{margin, height - 54, width - margin, height - 53}, rule)
	ink := accent
	if failed {
		ink = bad
	}
	if message != "" {
		circle(hdc, line.left+2, line.top+11, 3, ink)
		line.left += 12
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

// updateDialog is the only modal in the window: a quiet release slip that sits
// above the panes. The background is deliberately not dimmed with a fake
// translucent wash; GDI has no alpha here, and a solid veil would look heavier
// than the card itself. The shadow and the blocked pane clicks carry the
// modal state instead.
func (w *Window) updateDialog(hdc uintptr, width, height int32, info updateInfo, progress downloadState) {
	stage := progress.Stage
	ready := progress.Ready || stage == "ready"
	failed := stage == "failed"
	showBar := stage == "checking" || stage == "starting" || stage == "downloading" ||
		stage == "verifying" || ready

	dialogH := int32(246)
	if showBar {
		dialogH = 302
	}
	const dialogW = int32(424)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	card := rect{left, top, left + dialogW, top + dialogH}
	raisedPanel(hdc, card, paper2, ruleStrong, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	heading := "UPDATE READY"
	switch {
	case ready:
		heading = "READY TO RESTART"
	case failed:
		heading = "UPDATE FAILED"
	case stage == "restarting":
		heading = "RESTARTING HANDDROP"
	case showBar:
		heading = "DOWNLOADING UPDATE"
	}
	drawText(hdc, heading, rect{card.left + 26, card.top + 20, card.right - 92, card.top + 36},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "HandDrop "+info.Version, rect{card.left + 26, card.top + 42, card.right - 90, card.top + 78},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "CURRENT  v"+info.Current, rect{card.left + 26, card.top + 82, card.right - 90, card.top + 98},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	brandMark(hdc, rect{card.right - 78, card.top + 22, card.right - 32, card.top + 60})

	body := "A newer build is ready to install. Your photos, settings and shortcuts stay exactly where they are."
	switch {
	case failed:
		body = progress.Error
		if body == "" {
			body = "The update could not be downloaded. Check the connection and try again."
		}
	case ready:
		body = "The installer is downloaded and verified. Restart HandDrop to finish the update."
	case stage == "restarting":
		body = "HandDrop is restarting into the new build. This window will close in a moment."
	case showBar:
		body = "Keep HandDrop open. Downloading continues if you hide this card; you choose when to restart."
	}
	drawText(hdc, body, rect{card.left + 26, card.top + 108, card.right - 26, card.top + 158},
		w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

	if showBar {
		fill(hdc, rect{card.left + 26, card.top + 168, card.right - 26, card.top + 169}, rule)
		bar := rect{card.left + 26, card.top + 174, card.right - 26, card.top + 182}
		panel(hdc, bar, paper, rule, 4)
		fraction := 0.0
		if progress.Total > 0 {
			fraction = float64(progress.Downloaded) / float64(progress.Total)
		}
		if ready || stage == "verifying" {
			fraction = 1
		}
		if fraction > 1 {
			fraction = 1
		}
		if fraction > 0 {
			w := int32(float64(bar.right-bar.left) * fraction)
			if w < 2 {
				w = 2
			}
			fill(hdc, rect{bar.left + 1, bar.top + 1, bar.left + 1 + w, bar.bottom - 1}, accent)
		}
		label := humanSize(progress.Downloaded) + " downloaded"
		switch {
		case ready:
			label = "Downloaded and verified · " + humanSize(progress.Total)
		case stage == "verifying":
			label = "Verifying the installer · " + humanSize(progress.Total)
		case stage == "checking" || stage == "starting":
			label = "Checking the release…"
		case progress.Total > 0:
			label = humanSize(progress.Downloaded) + " of " + humanSize(progress.Total)
		}
		drawText(hdc, label, rect{card.left + 26, card.top + 186, card.right - 26, card.top + 202},
			w.fonts.mono, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	}

	button := rect{card.left + 26, card.bottom - 62, card.left + 176, card.bottom - 22}
	switch {
	case ready:
		w.button(hdc, "update:restart", button, "Restart now", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Later")
	case failed:
		w.button(hdc, "update:now", button, "Try again", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Not now")
	case stage == "restarting":
		panel(hdc, button, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "RESTARTING…", rect{button.left, button.top, button.right, button.bottom},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case showBar:
		panel(hdc, button, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "DOWNLOADING…", rect{button.left, button.top, button.right, button.bottom},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Hide")
	default:
		w.button(hdc, "update:now", button, "Update now", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Not now")
	}
}

// confirmationDialog is the one destructive-action slip. It is deliberately
// explicit: the title names the thing, the body names what survives, and both
// Keep and the corner × return without changing anything. The dangerous action
// is a red button, not the same green primary used for saving.
func (w *Window) confirmationDialog(hdc uintptr, width, height int32, c *confirmation) {
	w.mark("confirmation", 1)
	const dialogW, dialogH = int32(456), int32(264)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 16 {
		left = 16
	}
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	raisedPanel(hdc, card, paper2, ruleStrong, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, bad)

	drawText(hdc, "PLEASE CONFIRM", rect{card.left + 28, card.top + 20, card.right - 92, card.top + 38},
		w.fonts.monoBold, bad, dtSingleLine|dtVCenter|dtNoPrefix)
	closeBox := rect{card.right - 48, card.top + 14, card.right - 16, card.top + 46}
	if w.hover == "confirm:no" {
		panel(hdc, closeBox, paper3, paper3, 8)
	}
	drawText(hdc, "×", closeBox, w.fonts.mid, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit("confirm:no", closeBox)

	drawText(hdc, c.Title, rect{card.left + 28, card.top + 48, card.right - 28, card.top + 88},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, c.Body, rect{card.left + 28, card.top + 98, card.right - 28, card.top + 172},
		w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)
	fill(hdc, rect{card.left + 28, card.top + 184, card.right - 28, card.top + 185}, rule)

	cancel := c.Cancel
	if cancel == "" {
		cancel = "Keep"
	}
	safe := rect{card.left + 28, card.bottom - 58, card.left + 168, card.bottom - 20}
	w.button(hdc, "confirm:no", safe, cancel, false)
	danger := rect{card.right - 196, card.bottom - 58, card.right - 28, card.bottom - 20}
	w.dangerButton(hdc, "confirm:yes", danger, c.Confirm)
}

// hotspotDialog is the direct-network join card. It owns the one second QR a
// phone needs when there is no shared router: join the private network first,
// then scan the ordinary HandDrop code. Keeping it modal avoids putting two
// legends and two codes on the send card at the same time.
func (w *Window) hotspotDialog(hdc uintptr, width, height int32, state snapshot, qr *frame, busy string) {
	const dialogW, dialogH = int32(536), int32(458)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 16 {
		left = 16
	}
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	raisedPanel(hdc, card, forest, forest, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, brass)

	drawText(hdc, "DIRECT LINK", rect{card.left + 28, card.top + 20, card.right - 96, card.top + 38},
		w.fonts.monoBold, brass, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Share without a router.", rect{card.left + 28, card.top + 44, card.right - 98, card.top + 80},
		w.fonts.display, forestInk, dtSingleLine|dtVCenter|dtNoPrefix)

	shut := rect{card.right - 44, card.top + 14, card.right - 12, card.top + 46}
	if w.hover == "hotspot:close" {
		panel(hdc, shut, blendColors(forest, paper2, 0.12), blendColors(forest, paper2, 0.12), 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, forestInk,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("hotspot:close", shut)

	status := state.Hotspot
	if status.State == "on" && status.SSID != "" && status.Password != "" {
		// Left: the network itself. The Wi-Fi QR joins it through the
		// phone's camera; the typed password is the fallback for a camera
		// that cannot read a WIFI: payload.
		panel(hdc, rect{card.left + 28, card.top + 100, card.right - 28, card.top + 404}, paper, rule, 12)
		drawText(hdc, "1 · JOIN THIS WI-FI", rect{card.left + 48, card.top + 116, card.right - 48, card.top + 134},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

		qrBox := rect{card.left + 48, card.top + 144, card.left + 48 + 132, card.top + 144 + 132}
		panel(hdc, qrBox, white, rule, 8)
		if qr != nil {
			drawFrame(hdc, qr, qrBox.left+4, qrBox.top+4, 124)
		} else {
			drawText(hdc, "PREPARING…", qrBox, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		}

		drawText(hdc, shortenMiddle(status.SSID, 30), rect{card.left + 198, card.top + 146, card.right - 48, card.top + 174},
			w.fonts.mid, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "PASSWORD", rect{card.left + 198, card.top + 184, card.right - 48, card.top + 200},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, status.Password, rect{card.left + 198, card.top + 202, card.right - 48, card.top + 228},
			w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Or type the name and password in the phone's Wi-Fi settings.",
			rect{card.left + 198, card.top + 234, card.right - 48, card.top + 272}, w.fonts.small, inkSoft,
			dtWordBreak|dtNoPrefix)

		drawText(hdc, "2 · SCAN THE HANDDROP CODE", rect{card.left + 48, card.top + 294, card.right - 48, card.top + 312},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "The code in Send or Receive now points at this private network. No shared router and no phone app are needed.",
			rect{card.left + 48, card.top + 318, card.right - 48, card.top + 358}, w.fonts.body, inkSoft,
			dtWordBreak|dtNoPrefix)
		if status.Clients > 0 {
			drawText(hdc, fmt.Sprintf("%d %s on this network", status.Clients, plural(status.Clients, "phone", "phones")),
				rect{card.left + 48, card.top + 366, card.right - 48, card.top + 386}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	} else {
		drawText(hdc, "HandDrop can create a private WPA2 Wi-Fi network on this PC. Your phone joins it, then scans the same HandDrop code.",
			rect{card.left + 28, card.top + 104, card.right - 28, card.top + 164}, w.fonts.body, forestInk,
			dtWordBreak|dtNoPrefix)
		drawText(hdc, "It is for the moment when the phone is not on your router's Wi-Fi: guest network, a different room, or a router the phone cannot join. HandDrop stops the network when you turn it off or quit.",
			rect{card.left + 28, card.top + 172, card.right - 28, card.top + 250}, w.fonts.body, forestMuted,
			dtWordBreak|dtNoPrefix)

		note := status.Note
		if note == "" && status.State == "starting" {
			note = "Windows is bringing the private network up…"
		}
		if note == "" && status.State == "stopping" {
			note = "Windows is taking the private network down…"
		}
		if note != "" {
			panel(hdc, rect{card.left + 28, card.top + 264, card.right - 28, card.top + 300},
				blendColors(forest, paper2, 0.10), blendColors(forest, paper2, 0.18), 8)
			drawText(hdc, shortenMiddle(note, 82), rect{card.left + 40, card.top + 268, card.right - 40, card.top + 296},
				w.fonts.small, forestMuted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	}

	// Same footer grammar as the update slip: one filled action, one escape.
	y := card.bottom - 52
	if status.State == "on" {
		if !status.Owned && !status.Stale {
			panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, blendColors(forest, paper2, 0.10),
				blendColors(forest, paper2, 0.18), buttonRadius)
			drawText(hdc, "TURN IT OFF FIRST", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, forestMuted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else if busy != "" {
			panel(hdc, rect{card.left + 28, y, card.left + 196, y + 38}, blendColors(forest, brass, 0.18), brass, buttonRadius)
			drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 196, y + 38}, w.fonts.monoBold, brass,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else {
			w.button(hdc, "hotspot:stop", rect{card.left + 28, y, card.left + 196, y + 38}, "Stop direct link", false)
		}
		w.brassButton(hdc, "hotspot:close", rect{card.left + 208, y, card.left + 332, y + 38}, "Done")
		return
	}
	switch {
	case !status.Available:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, blendColors(forest, paper2, 0.10),
			blendColors(forest, paper2, 0.18), buttonRadius)
		drawText(hdc, "UNAVAILABLE", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, forestMuted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case busy == "" && status.State != "starting" && status.State != "stopping":
		w.brassButton(hdc, "hotspot:start", rect{card.left + 28, y, card.left + 206, y + 38}, "Create direct link")
	default:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, blendColors(forest, brass, 0.18), brass, buttonRadius)
		drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, brass,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	w.textButtonTone(hdc, "hotspot:close", rect{card.left + 222, y, card.left + 326, y + 38}, "Not now", forestMuted, brass)
}

// masthead is the brand line: the mark, the name, the edition and the status.
func (w *Window) masthead(hdc uintptr, width int32, state snapshot) {
	const left = int32(32)

	mark := rect{left - 2, 11, left + 32, 45}
	brandMark(hdc, deviceRect(mark))

	drawText(hdc, "HandDrop", rect{left + 42, 8, left + 314, 48}, w.fonts.brand, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// The right end of this strip is the window caption: a quiet version, the
	// theme switch and the three window buttons. The old tagline and status
	// pill made the masthead read like three competing headers; the mark and
	// the wordmark are enough identity for the app itself.
	w.brandChrome(hdc, width, state)

	fill(hdc, rect{left, 56, width - 32, 57}, ruleStrong)
}

// tabs are a segmented row of pills: the open pane is a dark chip, so the
// window says where you are before it says anything else.
func (w *Window) tabs(hdc uintptr, width, margin int32, view pane) {
	x := margin
	for _, item := range []pane{paneSend, paneReceive, paneSettings} {
		label := strings.ToUpper(item.name())
		wide := textWidth(hdc, label, w.fonts.tab) + 36
		box := rect{x, 66, x + wide, 102}
		id := "tab:" + strings.ToLower(item.name())
		switch {
		case item == view:
			panel(hdc, box, accent, accent, chipRadius)
			drawText(hdc, label, rect{box.left + 18, box.top, box.right - 18, box.bottom}, w.fonts.tab, paper2,
				dtSingleLine|dtVCenter|dtNoPrefix)
		case w.hover == id:
			panel(hdc, box, accentWash, accentWash, chipRadius)
			drawText(hdc, label, rect{box.left + 18, box.top, box.right - 18, box.bottom}, w.fonts.tab, accent,
				dtSingleLine|dtVCenter|dtNoPrefix)
		default:
			drawText(hdc, label, rect{box.left + 18, box.top, box.right - 18, box.bottom}, w.fonts.tab, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
		w.hit(id, box)
		x += wide + 8
	}
	fill(hdc, rect{margin, 112, width - 32, 113}, rule)
}

func (w *Window) sendPane(hdc uintptr, box rect, state snapshot, drop *drop, code *frame, busy string) {
	total := box.right - box.left

	if drop == nil {
		// Two columns while there is room for both; the sheet takes the full
		// width on a narrow window instead of squeezing the aside.
		showAside := asideFits(total)
		w.mark("aside", boolValue(showAside))
		cardWidth := total
		if showAside {
			cardWidth = total - 400
			if cardWidth > 660 {
				cardWidth = 660
			}
		}
		origin := box.left
		if showAside {
			origin += (total - (cardWidth + 40 + 340)) / 2
		}
		card := rect{origin, box.top + 4, origin + cardWidth, box.top + 314}
		w.dropCard(hdc, card)

		line := rect{origin, card.bottom + 18, card.right, card.bottom + 42}
		prefix := "SELECT IN EXPLORER, THEN PRESS"
		prefixWide := textWidth(hdc, prefix, w.fonts.monoBold)
		keyWidth := textWidth(hdc, state.Hotkey, w.fonts.monoBold) + 24
		keyX := line.left + prefixWide + 10
		if keyX+keyWidth > card.right {
			keyX = card.right - keyWidth
			prefixWide = keyX - 10 - line.left
		}
		drawText(hdc, prefix, rect{line.left, line.top, line.left + prefixWide, line.bottom}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		panel(hdc, rect{keyX, line.top + 3, keyX + keyWidth, line.bottom - 1}, paper2, ruleStrong, 6)
		drawText(hdc, state.Hotkey, rect{keyX, line.top, keyX + keyWidth, line.bottom}, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

		if showAside {
			w.offlineAside(hdc, rect{card.right + 40, box.top + 4, card.right + 380, card.bottom}, state)
		}
		w.arrivals(hdc, rect{box.left, card.bottom + 58, box.right, box.bottom}, state)
		return
	}

	// A live drop is one card and nothing else: the code, the live link state
	// and a way out. The window chrome stays; the pane does not compete with
	// the thing the phone has to look at.
	const pad = int32(28)
	cardWidth := qrSide + pad*2
	cardHeight := qrSide + pad*2 + 96
	left := box.left + (total-cardWidth)/2
	top := box.top + (box.bottom-box.top-cardHeight)/2
	if left < box.left {
		left = box.left
	}
	if top < box.top {
		top = box.top
	}
	card := rect{left, top, left + cardWidth, top + cardHeight}
	raisedPanel(hdc, card, white, rule, 18)

	drawText(hdc, "SCAN WITH YOUR PHONE",
		rect{card.left + pad, card.top + 18, card.right - pad - 24, card.top + 36},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

	code4 := rect{card.left + pad, card.top + pad + 28, card.left + pad + qrSide, card.top + pad + 28 + qrSide}
	if code != nil {
		drawFrame(hdc, code, code4.left, code4.top, qrSide)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{code4.left, code4.centerY() - 12, code4.right, code4.centerY() + 12},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}

	// The status is the same language in both directions: waiting, connected,
	// receiving, ready. The code's deadline stays visible only while it is
	// still the thing the person needs to act on; after a scan the useful note
	// is to keep the phone page open, not a two-hour countdown.
	view := dropConnectionView(drop)
	if !drop.scanned && state.Hotspot.State == "on" && state.Hotspot.SSID != "" {
		view.label = "READY · DIRECT LINK"
		view.detail = "Join " + state.Hotspot.SSID + ", then scan."
	}
	w.connectionStrip(hdc, rect{card.left + pad, code4.bottom + 12, card.right - pad, code4.bottom + 60}, view)
	hint := dropConnectionHint(drop)
	drawText(hdc, hint, rect{card.left + pad, card.bottom - 30, card.right - pad, card.bottom - 10},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

	// The × in the corner discards the batch and spends the link at once.
	shut := rect{card.right - 42, card.top + 10, card.right - 10, card.top + 42}
	if w.hover == "send:reset" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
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
	raisedPanel(hdc, box, paper2, rule, cardRadius)
	fill(hdc, rect{box.left + 24, box.top + 22, box.left + 58, box.top + 24}, brass)

	center := box.centerX()
	badge := rect{center - 34, box.top + 34, center + 34, box.top + 102}
	panel(hdc, badge, forest, forest, 34)
	drawGlyph(hdc, rect{center - 17, box.top + 51, center + 17, box.top + 85}, brass)

	title := rect{box.left + 24, box.top + 110, box.right - 24, box.top + 158}
	drawMixed(hdc, title, w.fonts.display, []piece{
		{"Drop ", w.fonts.display, ink},
		{"photos", w.fonts.italic, ink},
		{" here.", w.fonts.display, ink},
	})

	drawText(hdc, "NO INTERNET NEEDED · ORIGINAL QUALITY",
		rect{box.left + 20, box.top + 162, box.right - 20, box.top + 180},
		w.fonts.monoBold, brass, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	drawText(hdc, "CLICK ANYWHERE TO CHOOSE FILES", rect{box.left + 20, box.top + 184, box.right - 20, box.top + 202},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)

	drawText(hdc, "JPG · PNG · HEIC · GIF      UP TO 2 GB",
		rect{box.left + 20, box.bottom - 58, box.right - 20, box.bottom - 42},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	// The whole sheet is the button: that is how the page behaves too. The
	// direct link is recorded after it so the nested action wins the hit test.
	w.hit("send:choose", rect{box.left, box.top, box.right, box.bottom - 36})
	directLabel := strings.ToUpper("No shared Wi-Fi? Direct link")
	directWide := textWidth(hdc, directLabel, w.fonts.monoBold)
	w.textButton(hdc, "hotspot:open", rect{box.centerX() - directWide/2, box.bottom - 30,
		box.centerX() - directWide/2 + directWide, box.bottom - 10}, "No shared Wi-Fi? Direct link")
	if w.hover == "send:choose" {
		stroke(hdc, box, accent, 2, 1, cardRadius)
	}
}

// offlineAside is the dark editorial panel beside the drop card. It gives the
// no-internet promise the weight it deserves: a private network is the product,
// not a preference buried in Settings.
func (w *Window) offlineAside(hdc uintptr, box rect, state snapshot) {
	w.mark("offline-aside", 1)
	raisedPanel(hdc, box, forest, forest, 20)
	fill(hdc, rect{box.left + 24, box.top + 22, box.left + 62, box.top + 24}, brass)
	drawText(hdc, "PRIVATE BY DESIGN", rect{box.left + 24, box.top + 32, box.right - 24, box.top + 48},
		w.fonts.monoBold, brass, dtSingleLine|dtVCenter|dtNoPrefix)

	drawText(hdc, "Works\noffline.", rect{box.left + 24, box.top + 54, box.right - 24, box.top + 124},
		w.fonts.lead, forestInk, dtWordBreak|dtNoPrefix)
	drawText(hdc, "Same Wi-Fi, or a private link\nwhen there is no router.",
		rect{box.left + 24, box.top + 132, box.right - 24, box.top + 168}, w.fonts.small, forestMuted,
		dtWordBreak|dtNoPrefix)

	fill(hdc, rect{box.left + 24, box.top + 180, box.right - 24, box.top + 181}, blendColors(forest, brass, 0.38))

	w.offlineStatusRow(hdc, box.left+24, box.top+192, box.right-24, "SAME WI-FI", "READY", ok)
	direct := "OFF"
	directColor := forestMuted
	if state.Hotspot.State == "on" {
		direct = "ON"
		directColor = brass
	}
	w.offlineStatusRow(hdc, box.left+24, box.top+218, box.right-24, "DIRECT LINK", direct, directColor)

	label := "Set up direct link"
	if state.Hotspot.State == "on" {
		label = "Manage direct link"
	}
	w.button(hdc, "hotspot:open", rect{box.left + 24, box.top + 242, box.right - 24, box.top + 282}, label, false)
	drawText(hdc, "NO CLOUD · NO ACCOUNT", rect{box.left + 24, box.bottom - 20, box.right - 24, box.bottom - 4},
		w.fonts.monoBold, forestMuted, dtSingleLine|dtVCenter|dtNoPrefix)
}

func (w *Window) offlineStatusRow(hdc uintptr, left, top, right int32, label, value string, color uintptr) {
	circle(hdc, left+3, top+7, 2, color)
	drawText(hdc, label, rect{left + 12, top, right - 80, top + 14}, w.fonts.monoBold, forestMuted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, value, rect{right - 78, top, right, top + 14}, w.fonts.monoBold, color,
		dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
}

// offlinePill is the compact version of the same promise on the Receive pane:
// a visible door to the direct network, not a footnote under the hotkey.
func (w *Window) offlinePill(hdc uintptr, box rect, state snapshot) {
	background := forest
	if w.hover == "hotspot:open" {
		background = blendColors(forest, brass, 0.16)
	}
	panel(hdc, box, background, background, 12)
	circle(hdc, box.left+16, box.centerY(), 3, brass)
	drawText(hdc, "OFFLINE READY", rect{box.left + 28, box.top, box.left + 156, box.bottom}, w.fonts.monoBold,
		forestInk, dtSingleLine|dtVCenter|dtNoPrefix)
	label := "DIRECT LINK  ›"
	if state.Hotspot.State == "on" {
		label = "DIRECT LINK ON"
	}
	drawText(hdc, label, rect{box.right - 160, box.top, box.right - 16, box.bottom}, w.fonts.monoBold,
		brass, dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
	w.hit("hotspot:open", box)
}

// statusColumn shows the live side of an open drop.
func (w *Window) receivePane(hdc uintptr, box rect, state snapshot, request *request, receipt *receiveReceipt, code *frame, busy string) {
	if request == nil && receipt != nil {
		w.receiveReceiptPane(hdc, box, state, receipt)
		return
	}
	if request == nil {
		total := box.right - box.left
		showArt := receiveArtFits(total)
		w.mark("receive-art", boolValue(showArt))
		textRight := box.right
		artWidth := int32(0)
		if showArt {
			artWidth = total - 500
			if artWidth > 340 {
				artWidth = 340
			}
			if artWidth < 280 {
				artWidth = 280
			}
			textRight = box.right - artWidth - 48
		}

		fill(hdc, rect{box.left, box.top + 6, box.left + 22, box.top + 8}, accent)
		drawText(hdc, "RECEIVE", rect{box.left + 30, box.top, box.left + 300, box.top + 18}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Receive", rect{box.left, box.top + 22, box.left + 320, box.top + 68}, w.fonts.display, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Photos land in a folder on this PC. No app on the phone,\nno account, nothing in the cloud.",
			rect{box.left, box.top + 78, textRight, box.top + 128}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

		w.button(hdc, "receive:start", rect{box.left, box.top + 148, box.left + 220, box.top + 196}, "Generate a code", true)
		drawText(hdc, "OR PRESS "+strings.ToUpper(state.ReceiveHotkey)+" ANYWHERE",
			rect{box.left, box.top + 206, box.left + 380, box.top + 224},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		w.offlinePill(hdc, rect{box.left, box.top + 234, box.left + 320, box.top + 274}, state)

		if showArt {
			art := rect{box.right - artWidth, box.top + 4, box.right, box.top + 320}
			raisedPanel(hdc, art, paper2, rule, cardRadius)
			ghost := ghostCode(art.centerX(), art.top+32, 118)
			drawGhostQR(hdc, ghost)
			drawText(hdc, "Your QR appears here", rect{art.left + 18, art.top + 168, art.right - 18, art.top + 194},
				w.fonts.mid, ink, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			drawText(hdc, "Generate one code, scan it with\nyour phone camera.",
				rect{art.left + 24, art.top + 200, art.right - 24, art.top + 240}, w.fonts.small, muted,
				dtWordBreak|dtNoPrefix|dtCenter)
			pill := rect{art.centerX() - 66, art.bottom - 44, art.centerX() + 66, art.bottom - 18}
			panel(hdc, pill, accentWash, accentWash, chipRadius)
			drawText(hdc, "5-MINUTE CODE", rect{pill.left, pill.top, pill.right, pill.bottom}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		}

		w.arrivals(hdc, rect{box.left, box.top + 340, box.right, box.bottom}, state)
		return
	}

	card := rect{box.left, box.top + 6, box.left + 332, box.top + 426}
	raisedPanel(hdc, card, white, rule, 18)
	drawText(hdc, "SCAN WITH YOUR PHONE", rect{card.left + 36, card.top + 20, card.right - 36, card.top + 38},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	qr := rect{card.left + 36, card.top + 50, card.left + 36 + qrSide, card.top + 50 + qrSide}
	if code != nil {
		drawFrame(hdc, code, qr.left, qr.top, qrSide)
	} else {
		drawText(hdc, "DRAWING THE CODE…", rect{qr.left, qr.centerY() - 15, qr.right, qr.centerY() + 15},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	view := receiveConnectionView(request)
	if !request.scanned && state.Hotspot.State == "on" && state.Hotspot.SSID != "" {
		view.label = "READY · DIRECT LINK"
		view.detail = "Join " + state.Hotspot.SSID + ", then scan."
	}
	w.connectionStrip(hdc, rect{card.left + 36, qr.bottom + 10, card.right - 36, qr.bottom + 58}, view)
	drawText(hdc, receiveConnectionHint(request), rect{card.left + 36, qr.bottom + 64, card.right - 36, qr.bottom + 82},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "receive:cancel", rect{card.left + 60, qr.bottom + 86, card.right - 60, qr.bottom + 110},
		"Cancel this code")

	column := rect{card.right + 44, box.top + 10, box.right, box.bottom}
	fill(hdc, rect{column.left, column.top + 6, column.left + 22, column.top + 8}, accent)
	if len(request.files) > 0 {
		header := "READY TO SAVE"
		var total int64
		for _, file := range request.files {
			total += file.Size
		}
		if total > 0 {
			header += " · " + humanSize(total)
		}
		drawText(hdc, header, rect{column.left + 30, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, fmt.Sprintf("%d %s from your phone", len(request.files), plural(len(request.files), "photo", "photos")),
			rect{column.left, column.top + 26, column.right, column.top + 68}, w.fonts.lead, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

		// A contact sheet makes the save decision concrete. The tiles are
		// already-capped loopback previews, never the originals, and they are
		// reserved even while loading so the list and buttons do not jump.
		thumbSide := int32(84)
		thumbGap := int32(10)
		thumbTop := column.top + 78
		// Only real files reserve a tile. The old fixed three-tile sheet left
		// two empty "PHOTO" boxes beside a single incoming photo.
		tiles := len(request.files)
		if tiles > 3 {
			tiles = 3
		}
		for i := 0; i < tiles; i++ {
			tile := rect{column.left + int32(i)*(thumbSide+thumbGap), thumbTop,
				column.left + int32(i)*(thumbSide+thumbGap) + thumbSide, thumbTop + thumbSide}
			panel(hdc, tile, paper, rule, 10)
			if i < len(request.thumbs) && request.thumbs[i] != nil {
				drawFrame(hdc, request.thumbs[i], tile.left+2, tile.top+2, thumbSide-4)
			} else {
				drawText(hdc, "PHOTO", rect{tile.left, tile.top, tile.right, tile.bottom}, w.fonts.monoBold, muted,
					dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			}
		}

		y := thumbTop + thumbSide + 14
		for i, file := range request.files {
			if i == 5 {
				drawText(hdc, fmt.Sprintf("and %d more", len(request.files)-5), rect{column.left, y, column.right, y + 22},
					w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
				break
			}
			drawText(hdc, filename(file.Name), rect{column.left, y, column.right, y + 22}, w.fonts.small, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			y += 24
		}

		// Save is a real destination choice, not a silent drop. Saying where
		// the picker will start, and whether this batch becomes one archive,
		// removes the only two surprises left on this screen.
		start := request.folder
		if start == "" {
			start = state.ReceiveFolder
		}
		if start == "" {
			start = state.Folder
		}
		if start != "" {
			drawText(hdc, "SAVE TO", rect{column.left, y + 2, column.left + 64, y + 20}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
			drawText(hdc, shortenMiddle(start, 44), rect{column.left + 72, y + 2, column.right - 92, y + 20}, w.fonts.monoBold, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		} else {
			drawText(hdc, "CHOOSE A FOLDER", rect{column.left, y + 2, column.right - 92, y + 20}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
		w.textButton(hdc, "receive:folder", rect{column.right - 86, y, column.right, y + 22}, "Change")

		w.button(hdc, "receive:save", rect{column.left, y + 26, column.left + 132, y + 70}, "Save here", true)
		w.button(hdc, "receive:discard", rect{column.left + 146, y + 26, column.left + 274, y + 70}, "Discard", false)
		drawText(hdc, "One ZIP file", rect{column.left, y + 80, column.left + 104, y + 102}, w.fonts.body, inkSoft,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.switchButton(hdc, "receive:zip", rect{column.left + 112, y + 78, column.left + 158, y + 104}, request.zip)
		drawText(hdc, "Nothing has been saved to this PC yet.", rect{column.left, y + 110, column.right, y + 130},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		return
	}

	drawText(hdc, "WAITING FOR YOUR PHONE", rect{column.left + 30, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "The code is\nready.", rect{column.left, column.top + 30, column.right, column.top + 98}, w.fonts.lead, ink,
		dtNoPrefix|dtWordBreak)
	drawText(hdc, "Scan it with the phone camera, then choose the photos there.",
		rect{column.left, column.top + 110, column.right - 30, column.top + 148}, w.fonts.body, muted, dtWordBreak|dtNoPrefix)

	w.arrivals(hdc, rect{column.left, column.top + 180, column.right, box.bottom}, state)
}

// receiveReceiptPane is the short, self-dismissing confirmation after Save.
// It replaces the Receive menu for three seconds, so the person sees where the
// files went without having to read the footer; X returns immediately.
func (w *Window) receiveReceiptPane(hdc uintptr, box rect, state snapshot, receipt *receiveReceipt) {
	w.mark("receive-receipt", 1)
	width := box.right - box.left
	if width > 560 {
		width = 560
	}
	if width < 300 {
		width = box.right - box.left
	}
	height := int32(258)
	if height > box.bottom-box.top {
		height = box.bottom - box.top
	}
	card := rect{box.left + (box.right-box.left-width)/2, box.top + (box.bottom-box.top-height)/2,
		0, 0}
	card.right = card.left + width
	card.bottom = card.top + height
	raisedPanel(hdc, card, paper2, ruleStrong, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	closeBox := rect{card.right - 48, card.top + 14, card.right - 16, card.top + 46}
	if w.hover == "receive:receipt-close" {
		panel(hdc, closeBox, accentWash, accentSoft, 8)
	}
	drawText(hdc, "×", closeBox, w.fonts.mid, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit("receive:receipt-close", closeBox)

	drawText(hdc, "SAVED", rect{card.left + 30, card.top + 26, card.right - 60, card.top + 44},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Saved to your PC", rect{card.left + 30, card.top + 50, card.right - 30, card.top + 94},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)

	detail := fmt.Sprintf("%d %s saved", receipt.Saved, plural(receipt.Saved, "photo", "photos"))
	if receipt.Zip {
		detail = fmt.Sprintf("%d %s saved as one ZIP", receipt.Count, plural(receipt.Count, "photo", "photos"))
	} else if receipt.Saved == 0 && receipt.Duplicates > 0 {
		detail = fmt.Sprintf("%d %s already here", receipt.Duplicates, plural(receipt.Duplicates, "photo was", "photos were"))
	} else if receipt.Duplicates > 0 {
		detail += fmt.Sprintf(" · %d already there", receipt.Duplicates)
	}
	drawText(hdc, detail, rect{card.left + 30, card.top + 100, card.right - 30, card.top + 124},
		w.fonts.body, inkSoft, dtSingleLine|dtVCenter|dtNoPrefix)

	drawText(hdc, "SAVE TO", rect{card.left + 30, card.top + 140, card.right - 30, card.top + 158},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, shortenMiddle(receipt.Folder, 62), rect{card.left + 30, card.top + 162, card.right - 30, card.top + 184},
		w.fonts.mono, inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, "This message closes in 3 seconds — or press ×.", rect{card.left + 30, card.top + 202, card.right - 30, card.top + 222},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	// The receipt never changes the arrival list; it just gives the save a
	// visible end. The footer keeps its normal idle message.
	_ = state
}

// arrivals is the "Received photos" card. Every row reserves its thumbnail,
// name and two actions before the image arrives, so new previews never shove
// the list around. The card scrolls by whole rows, which keeps the crop and
// the action hitboxes aligned at every display scale.
func (w *Window) arrivals(hdc uintptr, box rect, state snapshot) {
	w.mu.Lock()
	w.arrivalsBox = box
	w.arrivalsTotal = len(state.Received)
	w.arrivalsVisible = 0
	w.mu.Unlock()
	if box.bottom-box.top < 56 {
		w.mu.Lock()
		previous := w.shimmerTicking
		w.shimmerTicking = false
		w.mu.Unlock()
		w.syncShimmerTimer(previous, false)
		return
	}
	raisedPanel(hdc, box, paper2, rule, 14)

	count := ""
	if len(state.Received) > 0 {
		count = fmt.Sprintf("  ·  %d", len(state.Received))
	}
	drawText(hdc, "Received photos"+count, rect{box.left + 18, box.top + 7, box.right - 210, box.top + 31}, w.fonts.mid, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	titleWidth := textWidth(hdc, "Received photos"+count, w.fonts.mid)

	right := box.right - 18
	actions := []struct {
		id, label string
	}{
		{"received:open", "Open folder"},
	}
	// Clear is only a live control when there is something to clear. An empty
	// list previously still drew it, and clicking it did nothing.
	if len(state.Received) > 0 {
		actions = append(actions, struct{ id, label string }{"received:clear", "Clear"})
	}
	for _, action := range actions {
		label := strings.ToUpper(action.label)
		wide := textWidth(hdc, label, w.fonts.monoBold)
		rectBox := rect{right - wide, box.top + 9, right, box.top + 31}
		color := muted
		if w.hover == action.id {
			color = accent
		}
		drawText(hdc, label, rectBox, w.fonts.monoBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
		fill(hdc, rect{rectBox.left, rectBox.bottom - 4, rectBox.right, rectBox.bottom - 3}, color)
		w.hit(action.id, rectBox)
		right = rectBox.left - 22
	}
	if len(state.Received) > 0 {
		hint := "↑↓ · ENTER OPEN · R REVEAL"
		hintX := box.left + 18 + titleWidth + 18
		hintWide := textWidth(hdc, hint, w.fonts.mono)
		if hintX+hintWide < right-14 {
			drawText(hdc, hint, rect{hintX, box.top + 9, hintX + hintWide, box.top + 31}, w.fonts.mono, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	contentTop := box.top + 35
	contentBottom := box.bottom - 6
	if contentBottom-contentTop < 28 {
		w.mu.Lock()
		previous := w.shimmerTicking
		w.shimmerTicking = false
		w.mu.Unlock()
		w.syncShimmerTimer(previous, false)
		return
	}
	const rowHeight = 30
	const tileSide = 28
	visible := int((contentBottom - contentTop) / rowHeight)
	if visible < 1 {
		visible = 1
	}
	if visible > len(state.Received) {
		visible = len(state.Received)
	}

	w.mu.Lock()
	w.arrivalsVisible = visible
	w.reconcileReceivedSelectionLocked()
	selected := w.receivedIndexLocked()
	offset := clampReceivedScroll(w.receivedScroll, len(state.Received), visible)
	w.receivedScroll = offset
	if offset != w.receivedPruneAt || visible != w.receivedPruneFor {
		w.pruneReceivedPreviewWindowLocked(offset, visible)
		w.receivedPruneAt = offset
		w.receivedPruneFor = visible
	}
	if w.receivedPreview == nil {
		w.receivedPreview = make(map[string]receivedPreviewState)
	}
	shots := make([]*frame, visible)
	loading := make([]bool, visible)
	failed := make([]bool, visible)
	needsThumbs := false
	loadingCount, failedCount := 0, 0
	for i := 0; i < visible; i++ {
		item := state.Received[offset+i]
		shots[i] = w.receivedThumbs[item.ID]
		previewState := w.receivedPreview[item.ID]
		if shots[i] == nil && previewState == 0 && w.receivedInflight[item.ID] {
			// The request is still running after a quick scroll away/back;
			// show the stable placeholder again instead of spawning an empty
			// ensure job on every paint.
			previewState = receivedPreviewLoading
			w.receivedPreview[item.ID] = previewState
		}
		loading[i] = shots[i] == nil && previewState == receivedPreviewLoading
		failed[i] = shots[i] == nil && previewState == receivedPreviewFailed
		if loading[i] {
			loadingCount++
		}
		if failed[i] {
			failedCount++
		}
		if shots[i] == nil && previewState == 0 && (item.Thumb != "" || item.Preview != "") {
			needsThumbs = true
		}
	}
	previousShimmer := w.shimmerTicking
	w.receivedShimmer = advanceReceivedShimmer(w.receivedShimmer, loadingCount)
	w.shimmerTicking = loadingCount > 0
	phase := w.receivedShimmer
	candidates := len(receivedThumbOrder(len(state.Received), selected, offset, visible, receivedMargin, w.receivedDir))
	w.mu.Unlock()
	w.mark("received-selected-row", int32(selected))
	w.mark("received-rows-visited", int32(visible))
	w.mark("received-row-height", rowHeight)
	w.mark("received-order-candidates", int32(candidates))
	w.mark("received-loading-rows", int32(loadingCount))
	w.mark("received-failed-rows", int32(failedCount))
	w.mark("received-shimmer-rows", int32(loadingCount))
	w.mark("received-shimmer-phase", int32(phase))
	w.syncShimmerTimer(previousShimmer, loadingCount > 0)
	if needsThumbs {
		// A resize can reveal rows that the last poll did not need. The paint
		// schedules the fetch; it never waits for the network itself.
		go w.ensureReceivedThumbs()
	}

	if len(state.Received) == 0 {
		message := "Nothing here yet — photos you save from your phone appear here."
		if state.Err != "" {
			message = state.Err
		}
		drawText(hdc, message, rect{box.left + 18, contentTop, box.right - 18, contentTop + 22}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		return
	}

	if visible > 0 {
		for i := 0; i < visible; i++ {
			item := state.Received[offset+i]
			rowTop := contentTop + int32(i)*rowHeight
			rowRect := rect{box.left + 10, rowTop - 1, box.right - 14, rowTop + rowHeight - 1}
			rowID := "received:select:" + item.ID
			isSelected := offset+i == selected
			if isSelected {
				panel(hdc, rowRect, accentWash, accentSoft, 8)
			} else if w.hover == rowID {
				panel(hdc, rowRect, paper3, rule, 8)
			}
			tile := rect{box.left + 16, rowTop + 1, box.left + 16 + tileSide, rowTop + 1 + tileSide}
			panel(hdc, tile, paper, rule, 6)
			if shots[i] != nil {
				drawFrame(hdc, shots[i], tile.left+2, tile.top+2, tileSide-4)
			} else if loading[i] {
				drawReceivedShimmer(hdc, tile, phase)
			} else if failed[i] {
				drawReceivedFailure(hdc, tile)
			} else {
				drawText(hdc, "IMG", rect{tile.left + 1, tile.top, tile.right - 1, tile.bottom}, w.fonts.mono, muted,
					dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			}

			actionRight := box.right - 20
			for _, action := range []struct {
				id, label string
			}{
				{"received:reveal:" + item.ID, "Reveal"},
				{"received:open:" + item.ID, "Open"},
			} {
				label := strings.ToUpper(action.label)
				wide := textWidth(hdc, label, w.fonts.monoBold)
				rectBox := rect{actionRight - wide, rowTop + 5, actionRight, rowTop + 25}
				color := muted
				if w.hover == action.id {
					color = accent
				}
				drawText(hdc, label, rectBox, w.fonts.monoBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
				fill(hdc, rect{rectBox.left, rectBox.bottom - 4, rectBox.right, rectBox.bottom - 3}, color)
				w.hit(action.id, rectBox)
				actionRight = rectBox.left - 14
			}
			rowHit := rect{rowRect.left, rowRect.top, actionRight, rowRect.bottom}
			w.hit(rowID, rowHit)

			meta := humanSize(item.Size)
			if when, err := time.Parse(time.RFC3339, item.At); err == nil {
				meta += "  ·  " + ago(when)
			}
			metaRight := actionRight - 12
			metaWide := textWidth(hdc, meta, w.fonts.mono)
			metaLeft := metaRight - metaWide
			if metaLeft < tile.right+40 {
				metaLeft = tile.right + 40
			}
			drawText(hdc, meta, rect{metaLeft, rowTop, metaRight, rowTop + rowHeight}, w.fonts.mono, muted,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			nameRight := metaLeft - 12
			drawText(hdc, filename(item.Name), rect{tile.right + 10, rowTop, nameRight, rowTop + rowHeight}, w.fonts.smallBold, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	}

	// A slim scrollbar is the visible proof that more rows exist. Wheel input
	// and the scrollbar use the same row offset, so they cannot disagree.
	if len(state.Received) > visible && visible > 0 {
		track := rect{box.right - 9, contentTop + 4, box.right - 7, contentBottom - 4}
		fill(hdc, track, rule)
		height := track.bottom - track.top
		thumbHeight := height * int32(visible) / int32(len(state.Received))
		if thumbHeight < 18 {
			thumbHeight = 18
		}
		maxOffset := len(state.Received) - visible
		pos := int32(0)
		if maxOffset > 0 {
			pos = (height - thumbHeight) * int32(offset) / int32(maxOffset)
		}
		fill(hdc, rect{track.left - 1, track.top + pos, track.right + 1, track.top + pos + thumbHeight}, accentSoft)
	}
}

// settingsPane is the page's Settings drawer, laid out in two columns. The
// columns share whatever width the window has instead of assuming 1000px.
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pin string) {
	fill(hdc, rect{box.left, box.top + 6, box.left + 22, box.top + 8}, accent)
	drawText(hdc, "PREFERENCES", rect{box.left + 30, box.top, box.left + 300, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Settings", rect{box.left, box.top + 22, box.left + 340, box.top + 68}, w.fonts.display, ink,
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
	w.mark("settings-column", columnWidth)

	// Two sheets, not a ladder of hairlines: each card owns a whole column and
	// the sections inside it share the same rhythm.
	sheetTop := box.top + 74
	sheetLeft := rect{origin, sheetTop, origin + columnWidth, box.bottom}
	sheetRight := rect{origin + columnWidth + settingsGap, sheetTop,
		origin + columnWidth + settingsGap + columnWidth, box.bottom}
	raisedPanel(hdc, sheetLeft, paper2, rule, cardRadius)
	raisedPanel(hdc, sheetRight, paper2, rule, cardRadius)
	left := sheetLeft.left + 20
	right := sheetLeft.right - 20
	column := sheetRight.left + 20
	colRight := sheetRight.right - 20
	y := sheetTop + 16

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
	y += 60

	fill(hdc, rect{left, y - 10, right, y - 9}, rule)
	zipSwitch := rect{right - 76, y + 1, right, y + 33}
	drawText(hdc, "One ZIP file", rect{left, y, zipSwitch.left - 12, y + 28}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:zip", zipSwitch, state.ReceiveZip)
	drawText(hdc, "Bundle a batch into one archive.", rect{left, y + 34, right, y + 56}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 80

	// The direct link is a transport, not a preference: one row is enough to
	// show whether the private Wi-Fi exists and to open its join card. The
	// details (SSID, password, Wi-Fi QR) live in the modal so the settings
	// sheet does not turn into an instructions page.
	fill(hdc, rect{left, y - 10, right, y - 9}, rule)
	directState := "Off"
	directAction := "Set up"
	switch state.Hotspot.State {
	case "on":
		directState = "On · " + state.Hotspot.SSID
		directAction = "Open"
	case "starting", "stopping":
		directState = "Working…"
	case "unavailable":
		directState = "Not available"
	}
	if !state.Hotspot.Available && state.Hotspot.State != "on" {
		directState = "Not available"
	}
	directActionWide := textWidth(hdc, strings.ToUpper(directAction), w.fonts.monoBold)
	drawText(hdc, "Direct link", rect{left, y, left + 110, y + 26}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.textButton(hdc, "hotspot:open", rect{right - directActionWide, y, right, y + 24}, directAction)
	drawText(hdc, shortenMiddle(directState, 40), rect{left + 116, y, right - directActionWide - 16, y + 26},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, "Works offline. No router needed.", rect{left, y + 30, right, y + 52},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 68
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
	y += 32

	if w.pinEditing {
		// Six boxes say "six digits" without a sentence; the next empty box
		// holds the caret, so the field reads as ready for the keyboard.
		const boxWidth, boxHeight, gap = int32(25), int32(34), int32(5)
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
			save := rect{boxesRight + 14, y, boxesRight + 110, y + boxHeight}
			w.button(hdc, "settings:pin", save, "Save PIN", len(pin) == 6)
			w.button(hdc, "settings:pin-cancel", rect{save.right + 8, y, save.right + 90, y + boxHeight}, "Cancel", false)
		} else {
			save := rect{left, y + boxHeight + 10, left + 100, y + boxHeight*2 + 10}
			w.button(hdc, "settings:pin", save, "Save PIN", len(pin) == 6)
			w.button(hdc, "settings:pin-cancel", rect{save.right + 10, save.top, save.right + 94, save.bottom}, "Cancel", false)
			y += boxHeight + 10
		}
		y += boxHeight + 8
		if state.PinSet {
			drawText(hdc, "Saving a new PIN unlinks remembered phones.", rect{left, y, right, y + 18},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	y2 := w.section(hdc, column, sheetTop+16, colRight, "SHORTCUTS", "03")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Send shortcut", state.Hotkey, "send")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Receive shortcut", state.ReceiveHotkey, "receive")

	y2 = w.section(hdc, column, y2+18, colRight, "PHONES", "04")
	if len(state.Pairs) == 0 {
		drawText(hdc, "No phones remembered yet.", rect{column, y2, colRight, y2 + 22}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "pair:new", rect{column, y2 + 24, colRight, y2 + 46}, "Pair a phone")
		y2 += 52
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
	drawText(hdc, "No internet required. No account, no cloud.", rect{column, y2 + 24, colRight, y2 + 46},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "settings:log", rect{column, y2 + 54, column + 130, y2 + 86}, "Open log")
	w.textButton(hdc, "settings:update", rect{column + 150, y2 + 54, column + 338, y2 + 86}, "Check for updates")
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
	keysBox := rect{right - 74 - keysWide, y + 2, right - 74, y + 26}
	panel(hdc, keysBox, paper2, ruleStrong, 6)
	drawText(hdc, keys, rect{keysBox.left, keysBox.top, keysBox.right, keysBox.bottom}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "shortcut:"+which, rect{right - 64, y, right, y + 24}, "Change")
	return y + 30
}

// section is a settings section head: small tracked title, a numbered chip and
// a hairline under both. It sits inside the card, so the card owns the outer
// edge and the section only owns its row.
func (w *Window) section(hdc uintptr, left, y, right int32, title, number string) int32 {
	drawText(hdc, title, rect{left, y, left + 260, y + 20}, w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	if number != "" {
		chip := rect{right - 28, y + 2, right, y + 18}
		panel(hdc, chip, accentWash, accentWash, 8)
		drawText(hdc, number, chip, w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	fill(hdc, rect{left, y + 24, right, y + 25}, rule)
	return y + 38
}

// button is the page's filled or ghost button: 9px corners, 44px tall.
func (w *Window) button(hdc uintptr, id string, box rect, label string, primary bool) {
	background, text, border := accent, white, accent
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
	drawText(hdc, label, rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, text,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit(id, box)
}

// dangerButton is the filled red action used only after a confirmation. It has
// the same geometry as every other 44px button so the two choices line up.
func (w *Window) dangerButton(hdc uintptr, id string, box rect, label string) {
	background := bad
	if w.hover == id {
		background = blendColors(bad, ink, 0.18)
	}
	panel(hdc, box, background, background, buttonRadius)
	drawText(hdc, label, rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, white,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit(id, box)
}

// textButton is the underlined tracked action the page uses for secondary paths.
func (w *Window) textButton(hdc uintptr, id string, box rect, label string) {
	w.textButtonTone(hdc, id, box, label, muted, accent)
}

func (w *Window) textButtonTone(hdc uintptr, id string, box rect, label string, base, hover uintptr) {
	color := base
	if w.hover == id {
		color = hover
	}
	text := strings.ToUpper(label)
	drawText(hdc, text, rect{box.left, box.top, box.right, box.bottom - 3}, w.fonts.monoBold, color,
		dtSingleLine|dtVCenter|dtNoPrefix)
	wide := textWidth(hdc, text, w.fonts.monoBold)
	fill(hdc, rect{box.left, box.bottom - 6, box.left + wide, box.bottom - 5}, color)
	w.hit(id, box)
}

// brassButton is the one warm action used on the direct-link card. It keeps
// the dark modal from repeating the same forest button on top of itself.
func (w *Window) brassButton(hdc uintptr, id string, box rect, label string) {
	background := brass
	if w.hover == id {
		background = blendColors(brass, paper2, 0.22)
	}
	panel(hdc, box, background, background, buttonRadius)
	drawText(hdc, label, rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, forest,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit(id, box)
}

// switchButton is a real on/off track: the knob is a blended disc, so it
// stays round at every display scale.
func (w *Window) switchButton(hdc uintptr, id string, box rect, on bool) {
	track := rect{box.centerX() - 23, box.centerY() - 13, box.centerX() + 23, box.centerY() + 13}
	if on {
		panel(hdc, track, accent, accent, chipRadius)
		circle(hdc, track.right-13, track.centerY(), 8, paper2)
	} else {
		panel(hdc, track, paper3, ruleStrong, chipRadius)
		circle(hdc, track.left+13, track.centerY(), 8, paper2)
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

// raisedPanel is the card shape: a soft offset shadow under a rounded sheet.
// One layer is enough to lift the cards off the paper without turning the
// window into a drop-shadow exercise.
func raisedPanel(hdc uintptr, box rect, background, border uintptr, radius int32) {
	shade := rect{box.left + 2, box.top + 5, box.right + 2, box.bottom + 5}
	panel(hdc, shade, shadow, shadow, radius)
	panel(hdc, box, background, border, radius)
}

// centerX is the horizontal middle of a rectangle.
func (r rect) centerX() int32 { return (r.left + r.right) / 2 }

// ghostCode is the square the decorative QR motif is drawn into.
func ghostCode(cx, top, side int32) rect {
	return rect{cx - side/2, top, cx + side/2, top + side}
}

// drawGhostQR is the placeholder code on the Receive pane: a quiet, patterned
// square that says "a QR will appear here" before any code exists. It is
// deterministic, so the frame proofs stay pixel-stable.
func drawGhostQR(hdc uintptr, box rect) {
	const modules = 15
	cell := (box.right - box.left) / modules
	if cell < 2 {
		return
	}
	finder := func(x, y int32) bool {
		for _, origin := range [][2]int32{{0, 0}, {modules - 5, 0}, {0, modules - 5}} {
			dx, dy := x-origin[0], y-origin[1]
			if dx >= 0 && dx < 5 && dy >= 0 && dy < 5 {
				return dx == 0 || dx == 4 || dy == 0 || dy == 4 || (dx == 2 && dy == 2)
			}
		}
		return false
	}
	for y := int32(0); y < modules; y++ {
		for x := int32(0); x < modules; x++ {
			on := finder(x, y)
			color := accentSoft
			if !on {
				if (x*7+y*11+3)%7 > 2 {
					continue
				}
				color = accentWash
			}
			left := box.left + x*cell + 1
			top := box.top + y*cell + 1
			fill(hdc, rect{left, top, left + cell - 2, top + cell - 2}, color)
		}
	}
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
