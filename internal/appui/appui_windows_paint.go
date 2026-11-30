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
// The values below are the light room. applyPalette swaps the whole set on
// every frame, so both themes live in appui_windows_theme.go; these are only
// the starting point before the first paint.
var (
	ink         = rgb(0x1b, 0x18, 0x11)
	inkSoft     = rgb(0x4b, 0x45, 0x38)
	muted       = rgb(0x6a, 0x63, 0x53)
	paper       = rgb(0xf3, 0xee, 0xe3)
	paper2      = rgb(0xff, 0xfe, 0xfa)
	paper3      = rgb(0xf8, 0xf3, 0xe8)
	rule        = rgb(0xe6, 0xdf, 0xcf)
	ruleStrong  = rgb(0xcf, 0xc5, 0xb0)
	accent      = rgb(0x2b, 0x5c, 0x45)
	accentPress = rgb(0x1b, 0x3d, 0x2e)
	accentWash  = rgb(0xea, 0xec, 0xe4)
	accentSoft  = rgb(0xb3, 0xc3, 0xb6)
	bad         = rgb(0xb3, 0x41, 0x2f)
	white       = rgb(0xff, 0xff, 0xff)
	// shadow is drawn under every raised card. It is a real shadow in both
	// rooms; blending toward ink in the dark palette used to turn it into a
	// pale halo around every panel.
	shadow = rgb(0xd9, 0xd0, 0xbe)

	// backdropTop and backdropBottom give the page a soft paper fall without
	// a flat wall of one colour behind the cards.
	backdropTop    = rgb(0xf5, 0xf0, 0xe5)
	backdropBottom = rgb(0xeb, 0xe4, 0xd6)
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
	brand       syscall.Handle
	brandItalic syscall.Handle
	display     syscall.Handle
	italic      syscall.Handle
	lead        syscall.Handle
	mid         syscall.Handle
	body        syscall.Handle
	bodyBold    syscall.Handle
	small       syscall.Handle
	smallBold   syscall.Handle
	mono        syscall.Handle
	monoBold    syscall.Handle
	tab         syscall.Handle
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
	w.fonts.brandItalic = makeFont(size(21), fwBold, true, "Georgia")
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
		w.fonts.brand, w.fonts.brandItalic, w.fonts.display, w.fonts.italic, w.fonts.lead, w.fonts.mid,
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
	sendQR := w.qr
	receiveQR := w.recvQR
	view := w.pane
	pin := w.pin
	pinEditing := w.pinEditing
	pinInvalid := w.pinInvalid
	notice := w.notice
	noticeBad := w.noticeBad
	busy := w.busy
	updatePrompt := w.updatePrompt
	updateState := w.updateState
	hotspotPrompt := w.hotspotPrompt
	hotspotQR := w.hotspotQR
	w.hits = w.hits[:0]
	w.regions = nil
	w.lastZoom = zoom
	w.clientW, w.clientH = width, height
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
	w.region("footer", rect{0, designH - 58, designW, designH})
	if box.right > box.left && box.bottom > box.top {
		switch view {
		case paneReceive:
			w.receivePane(dc, box, state, request, receiveQR, busy)
		case paneSettings:
			w.settingsPane(dc, box, state)
		default:
			w.sendPane(dc, box, state, send, sendQR, busy)
		}
	}

	message := notice
	if busy != "" {
		message = busy
	}
	w.footer(dc, designW, designH, margin, message, noticeBad && busy == "")
	if hotspotPrompt {
		// The Direct Link card shows the code the phone needs next: the Receive
		// code while the user sends photos from the phone, the Send code while
		// they pull files onto it, so the second scan happens in this card.
		pageQR := receiveQR
		if view == paneSend && sendQR != nil {
			pageQR = sendQR
		} else if receiveQR == nil {
			pageQR = sendQR
		}
		w.hotspotDialog(dc, designW, designH, state, hotspotQR, pageQR, busy)
	}
	if updatePrompt && state.Update != nil {
		w.updateDialog(dc, designW, designH, *state.Update, updateState)
	}
	if view == paneSettings && pinEditing {
		w.pinDialog(dc, designW, designH, pin, pinInvalid)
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
		const promise = "No app on the phone · Nothing leaves your Wi-Fi"
		wide := textWidth(hdc, promise, w.fonts.monoBold)
		if line.left+wide+40 < line.right-wide {
			drawText(hdc, message, rect{line.left, line.top, line.right - wide - 40, line.bottom},
				w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			drawText(hdc, promise, rect{line.right - wide, line.top, line.right, line.bottom},
				w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix|dtRight)
			return
		}
	}
	drawText(hdc, message, line, w.fonts.monoBold, ink,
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
		body = "Keep HandDrop open. The installer is verified before it runs; you choose when to restart."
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
	default:
		w.button(hdc, "update:now", button, "Update now", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Not now")
	}
}

// hotspotDialog is the direct-network join card. It owns the one second QR a
// phone needs when there is no shared router: join the private network first,
// then scan the ordinary HandDrop code. Keeping it modal avoids putting two
// legends and two codes on the send card at the same time.
// pinDialog is the six-box PIN editor. It is a card of its own instead of a
// block grown inside the Security row: at the minimum window height that row
// has no room left under it, and the boxes used to spill over the card and the
// footer. Centred on the window it fits every size the layout allows.
func (w *Window) pinDialog(hdc uintptr, width, height int32, pin string, invalid bool) {
	const dialogW, dialogH = int32(420), int32(226)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 0 || top < 0 {
		return
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	w.region("pin-dialog", card)
	raisedPanel(hdc, card, paper2, ruleStrong, 18)

	mark, border := accent, ruleStrong
	hint, hintInk := "Six digits. Your phone asks for it before it can connect.", muted
	if invalid {
		mark, border = bad, bad
		hint, hintInk = "That PIN is already in use. Choose another one.", bad
	}
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, mark)
	drawText(hdc, "NEW PIN", rect{card.left + 28, card.top + 22, card.right - 28, card.top + 38},
		w.fonts.monoBold, mark, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, hint, rect{card.left + 28, card.top + 42, card.right - 28, card.top + 68},
		w.fonts.body, hintInk, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	// Six boxes say "six digits" without a sentence; the next empty box holds
	// the caret, so the field reads as ready for the keyboard.
	const boxWidth, boxHeight, gap = int32(46), int32(48), int32(10)
	boxesLeft := card.left + (dialogW-(6*boxWidth+5*gap))/2
	boxesTop := card.top + 84
	for i := int32(0); i < 6; i++ {
		cell := rect{boxesLeft + i*(boxWidth+gap), boxesTop, boxesLeft + i*(boxWidth+gap) + boxWidth, boxesTop + boxHeight}
		edge := border
		if i == int32(len(pin)) {
			edge = mark
		}
		panel(hdc, cell, paper2, edge, 2)
		switch {
		case i < int32(len(pin)):
			discAA(hdc, devicePixels(cell.left+23, gdiZoom), devicePixels(cell.top+24, gdiZoom),
				max32(1, devicePixels(5, gdiZoom)), mark)
		case i == int32(len(pin)):
			fill(hdc, rect{cell.left + 22, cell.top + 12, cell.left + 24, cell.bottom - 12}, mark)
		}
	}
	// The proof reads its geometry from these marks instead of copying the
	// numbers above, so a redesign moves the check with it.
	w.mark("pin-boxes-left", boxesLeft)
	w.mark("pin-boxes-top", boxesTop)
	w.mark("pin-box-width", boxWidth)
	w.mark("pin-box-height", boxHeight)
	w.mark("pin-box-gap", gap)
	w.region("pin-boxes", rect{boxesLeft, boxesTop, boxesLeft + 6*(boxWidth+gap) - gap, boxesTop + boxHeight})

	saveRight := card.right - 28
	saveTop := boxesTop + boxHeight + 24
	w.button(hdc, "settings:pin", rect{saveRight - 108, saveTop, saveRight, saveTop + 34}, "Save PIN", len(pin) == 6)
	w.button(hdc, "settings:pin-cancel", rect{saveRight - 108 - 8 - 96, saveTop, saveRight - 108 - 8, saveTop + 34}, "Cancel", false)
}

func (w *Window) hotspotDialog(hdc uintptr, width, height int32, state snapshot, qr, page *frame, busy string) {
	// The dialog only grows once there are two codes to show; the offer keeps
	// its original, shorter shape.
	status := state.Hotspot
	const dialogW = int32(536)
	dialogH := int32(438)
	if status.State == "on" && status.SSID != "" && status.Password != "" {
		dialogH = 500
	}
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
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	drawText(hdc, "DIRECT LINK", rect{card.left + 28, card.top + 20, card.right - 96, card.top + 38},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Share without a router.", rect{card.left + 28, card.top + 44, card.right - 98, card.top + 80},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)

	shut := rect{card.right - 44, card.top + 14, card.right - 12, card.top + 46}
	if w.hover == "hotspot:close" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("hotspot:close", shut)

	if status.State == "on" && status.SSID != "" && status.Password != "" {
		// Two steps, one card: join the network, then open HandDrop. The second
		// code used to live in another tab, which made a two-step job look like
		// a detour.
		panel(hdc, rect{card.left + 28, card.top + 96, card.right - 28, card.bottom - 64}, paper, rule, 12)
		right := card.left + 180

		drawText(hdc, "1 · JOIN THIS WI-FI", rect{card.left + 48, card.top + 108, card.right - 48, card.top + 126},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		join := rect{card.left + 48, card.top + 132, card.left + 164, card.top + 248}
		panel(hdc, join, white, rule, 8)
		if qr != nil {
			drawFrame(hdc, qr, join.left+4, join.top+4, 108)
		} else {
			drawText(hdc, "PREPARING…", join, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		}
		drawText(hdc, shortenMiddle(status.SSID, 28), rect{right, card.top + 134, card.right - 48, card.top + 162},
			w.fonts.mid, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "PASSWORD", rect{right, card.top + 168, card.right - 48, card.top + 184},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, status.Password, rect{right, card.top + 186, card.right - 48, card.top + 212},
			w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "Point the phone camera at this code and tap Join. Or type the name and password in Wi-Fi settings.",
			rect{right, card.top + 218, card.right - 48, card.top + 250}, w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)

		fill(hdc, rect{card.left + 48, card.top + 262, card.right - 48, card.top + 263}, rule)

		drawText(hdc, "2 · OPEN HANDDROP", rect{card.left + 48, card.top + 272, card.right - 48, card.top + 290},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		open := rect{card.left + 48, card.top + 296, card.left + 164, card.top + 412}
		panel(hdc, open, white, rule, 8)
		switch {
		case page != nil:
			drawFrame(hdc, page, open.left+4, open.top+4, 108)
		case qr == nil:
			drawText(hdc, "PREPARING…", open, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		default:
			drawText(hdc, "START A CODE\nIN SEND OR\nRECEIVE", rect{open.left + 8, open.top, open.right - 8, open.bottom},
				w.fonts.monoBold, muted, dtWordBreak|dtVCenter|dtCenter|dtNoPrefix)
		}
		address := strings.TrimPrefix(strings.TrimSuffix(state.URL, "/"), "http://")
		if address == "" {
			address = state.Address
		}
		drawText(hdc, shortenMiddle(address, 26), rect{right, card.top + 298, card.right - 48, card.top + 326},
			w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "Now scan this one: the page opens and the photos go straight to this PC. If the phone warns the network has no internet, keep it joined.",
			rect{right, card.top + 332, card.right - 48, card.top + 386}, w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)
		if status.Clients > 0 {
			drawText(hdc, fmt.Sprintf("%d %s on this network", status.Clients, plural(status.Clients, "phone", "phones")),
				rect{right, card.top + 392, card.right - 48, card.top + 412}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	} else {
		drawText(hdc, "HandDrop can create a private WPA2 Wi-Fi network on this PC. Your phone joins it, then scans the same HandDrop code.",
			rect{card.left + 28, card.top + 104, card.right - 28, card.top + 164}, w.fonts.body, inkSoft,
			dtWordBreak|dtNoPrefix)
		drawText(hdc, "It is for the moment when the phone is not on your router's Wi-Fi: guest network, a different room, or a router the phone cannot join. HandDrop stops the network when you turn it off or quit.",
			rect{card.left + 28, card.top + 172, card.right - 28, card.top + 250}, w.fonts.body, muted,
			dtWordBreak|dtNoPrefix)

		note := status.Note
		if note == "" && status.State == "starting" {
			note = "Windows is bringing the private network up…"
		}
		if note == "" && status.State == "stopping" {
			note = "Windows is taking the private network down…"
		}
		if note != "" {
			panel(hdc, rect{card.left + 28, card.top + 264, card.right - 28, card.top + 300}, paper3, rule, 8)
			drawText(hdc, shortenMiddle(note, 82), rect{card.left + 40, card.top + 268, card.right - 40, card.top + 296},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	}

	// Same footer grammar as the update slip: one filled action, one escape.
	y := card.bottom - 52
	if status.State == "on" {
		if !status.Owned && !status.Stale {
			panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, paper3, rule, buttonRadius)
			drawText(hdc, "TURN IT OFF FIRST", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else if busy != "" {
			panel(hdc, rect{card.left + 28, y, card.left + 196, y + 38}, accentWash, accentSoft, buttonRadius)
			drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 196, y + 38}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else {
			w.button(hdc, "hotspot:stop", rect{card.left + 28, y, card.left + 196, y + 38}, "Stop direct link", false)
		}
		w.button(hdc, "hotspot:close", rect{card.left + 208, y, card.left + 332, y + 38}, "Done", true)
		return
	}
	switch {
	case !status.Available:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, paper3, rule, buttonRadius)
		drawText(hdc, "UNAVAILABLE", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case busy == "" && status.State != "starting" && status.State != "stopping":
		w.button(hdc, "hotspot:start", rect{card.left + 28, y, card.left + 206, y + 38}, "Create direct link", true)
	default:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	w.textButton(hdc, "hotspot:close", rect{card.left + 222, y, card.left + 326, y + 38}, "Not now")
}

// masthead is the brand line: the mark, the name, the edition and the status.
func (w *Window) masthead(hdc uintptr, width int32, state snapshot) {
	const left = int32(32)

	mark := rect{left, 12, left + 28, 44}
	brandMark(hdc, deviceRect(mark))

	// The wordmark sets one word upright and one in italic, and only the
	// italic word carries the accent: a printed folio, not a logo lockup. It
	// stands alone up here — the tagline that used to sit beside it read as
	// filler, and the tabs already say what each page does.
	// drawMixed centres what it is given, so the box is exactly the wordmark's
	// width: that is what keeps the word against the hand instead of floating
	// somewhere in the middle of an invisible column.
	hand := textWidth(hdc, "Hand", w.fonts.brand)
	drop := textWidth(hdc, "Drop", w.fonts.brandItalic)
	start := left + 30
	drawMixed(hdc, rect{start, 8, start + hand + drop, 48}, w.fonts.brand, []piece{
		{"Hand", w.fonts.brand, ink},
		{"Drop", w.fonts.brandItalic, accent},
	})

	// The right end of this strip is the window caption: a quiet version, the
	// theme switch and the three window buttons.
	w.brandChrome(hdc, width, state)

	fill(hdc, rect{left, 56, width - 32, 57}, ruleStrong)
	fill(hdc, rect{left, 55, left + 30, 57}, accent)
}

// tabs are three rounded chips: the open pane is a sheet of its own, the other
// two are quiet labels. The numbered index and the accent rule under the open
// one read as a table of contents; a chip says "you are here" in one shape.
func (w *Window) tabs(hdc uintptr, width, margin int32, view pane) {
	x := margin - 8
	end := x
	for _, item := range []pane{paneSend, paneReceive, paneSettings} {
		label := strings.ToUpper(item.name())
		wide := textWidth(hdc, label, w.fonts.tab) + 34
		box := rect{x, 65, x + wide, 99}
		id := "tab:" + strings.ToLower(item.name())
		color := muted
		switch {
		case item == view:
			panel(hdc, box, paper2, ruleStrong, chipRadius)
			color = ink
		case w.hover == id:
			panel(hdc, box, paper3, rule, chipRadius)
			color = inkSoft
		}
		drawText(hdc, label, box, w.fonts.tab, color, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		w.hit(id, box)
		x += wide + 6
		end = box.right
	}

	// The far end of the index says which way the photos travel in this pane.
	meta := map[pane]string{
		paneSend:     "THIS PC → PHONE",
		paneReceive:  "PHONE → THIS PC",
		paneSettings: "LOCAL ONLY · NO CLOUD",
	}[view]
	if meta != "" {
		metaWide := textWidth(hdc, meta, w.fonts.mono)
		if end+40+metaWide < width-margin {
			drawText(hdc, meta, rect{width - margin - metaWide, 66, width - margin, 102}, w.fonts.mono, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}
	fill(hdc, rect{margin, 112, width - 32, 113}, rule)
}

func (w *Window) sendPane(hdc uintptr, box rect, state snapshot, drop *drop, code *frame, busy string) {
	total := box.right - box.left

	if drop == nil {
		// Two columns while there is room for both. The sheet is the only
		// picker — a click anywhere in it opens the chooser and a dropped
		// selection lands on it — and the aside is the one place that explains
		// the hand-off, so the sheet itself stays two lines of type.
		showAside := asideFits(total)
		w.mark("aside", boolValue(showAside))
		cardWidth := total
		if showAside {
			cardWidth = total - 400
			if cardWidth > 660 {
				cardWidth = 660
			}
		}
		cardLeft := box.left
		if showAside {
			cardLeft += (total - (cardWidth + 40 + 340)) / 2
		}
		w.pickHeader(hdc, rect{cardLeft, box.top, cardLeft + cardWidth, box.top + 20})
		card := rect{cardLeft, box.top + 30, cardLeft + cardWidth, box.top + 250}
		w.dropCard(hdc, card)

		// The footnote carries what the sheet cannot: the alternate route and
		// the shortcut. It keeps the sheet's column, so the aside is never
		// interrupted by a line of small print running under it.
		w.textButton(hdc, "hotspot:open", rect{card.left, card.bottom + 18, card.left + 236, card.bottom + 46},
			"No shared Wi-Fi? Direct link")
		w.hotkeyLine(hdc, rect{card.left, card.bottom + 56, card.right, card.bottom + 80}, state.Hotkey)

		if showAside {
			w.howItWorks(hdc, rect{card.right + 44, box.top, card.right + 384, box.top + 296}, state)
		}
		w.arrivals(hdc, rect{box.left, box.top + 340, box.right, box.bottom}, state)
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

// howItWorks is the aside: kicker, a two-line serif line and three steps. It is
// the only place that explains the hand-off end to end, which is why it can
// stay a column of words without repeating the sheet beside it.
func (w *Window) howItWorks(hdc uintptr, box rect, state snapshot) {
	fill(hdc, rect{box.left, box.top + 6, box.left + 22, box.top + 8}, accent)
	drawText(hdc, "HOW IT WORKS", rect{box.left + 30, box.top, box.right, box.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "From this screen\nto your phone.", rect{box.left, box.top + 30, box.right, box.top + 92},
		w.fonts.mid, ink, dtWordBreak|dtNoPrefix)

	y := box.top + 100
	steps := [][2]string{
		{"01", "Choose the photos here, or press the send shortcut in Explorer."},
		{"02", "Scan the code with your phone camera."},
		{"03", "Save them on the phone. The originals stay untouched."},
	}
	for i, step := range steps {
		// A serif numeral and a hairline between the steps: a printed
		// sequence, not three badges.
		drawText(hdc, step[0], rect{box.left, y - 4, box.left + 40, y + 22}, w.fonts.mid, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, step[1], rect{box.left + 44, y, box.right, y + 40}, w.fonts.small, inkSoft,
			dtWordBreak|dtNoPrefix)
		if i < len(steps)-1 {
			fill(hdc, rect{box.left + 9, y + 24, box.left + 10, y + 40}, rule)
		}
		y += 46
	}

	fill(hdc, rect{box.left, box.bottom - 44, box.right, box.bottom - 43}, rule)
	drawText(hdc, "Photos travel over your Wi-Fi.\nNothing goes to the cloud.",
		rect{box.left, box.bottom - 36, box.right, box.bottom}, w.fonts.small, muted, dtNoPrefix|dtWordBreak)
}

// pickHeader labels the whole pane above the sheet: what this page is for on
// the left, what the sheet accepts on the right. The spec used to be two chips
// inside the drop zone; out here it is a caption, and the square stays empty.
func (w *Window) pickHeader(hdc uintptr, box rect) {
	fill(hdc, rect{box.left, box.top + 7, box.left + 22, box.top + 9}, accent)
	drawText(hdc, "PICK YOUR PHOTOS", rect{box.left + 30, box.top, box.left + 250, box.top + 20},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

	meta := "JPG · PNG · HEIC · GIF · UP TO 2 GB"
	// A tracked label measures one step narrower than it paints.
	wide := textWidth(hdc, meta, w.fonts.mono) + 2
	if box.right-wide > box.left+270 {
		drawText(hdc, meta, rect{box.right - wide, box.top, box.right, box.top + 20}, w.fonts.mono, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
	}
	w.mark("pick-meta", boolValue(box.right-wide > box.left+270))
}

// dropCard is the big white sheet that invites a drop, as on the page. It holds
// one idea and two lines of type: everything you can press is on the band
// below, so the invitation never turns into a toolbox.
func (w *Window) dropCard(hdc uintptr, box rect) {
	background := paper2
	rim := muted
	if w.hover == "send:choose" {
		// Hover is the whole answer: the sheet is the button, so it warms and
		// its dashes pick up the accent instead of growing a second border.
		background = paper3
		rim = accent
	}
	raisedPanel(hdc, box, background, background, cardRadius)
	// The dashed rim is the invitation: it reads as a place to put something,
	// not as another card. There are no crop marks over it; they crossed the
	// dashes and made the corners look broken.
	dashedBorder(hdc, box, rim, max32(1, devicePixels(1, gdiZoom)), cardRadius,
		float64(devicePixels(6, gdiZoom)), float64(devicePixels(5, gdiZoom)))

	center := box.centerX()
	// A hairline ring, not a filled badge: the sheet stays paper and the eye
	// goes to the words first.
	badge := rect{center - 28, box.top + 38, center + 28, box.top + 94}
	stroke(hdc, badge, ruleStrong, max32(1, devicePixels(1, gdiZoom)), 0, 28)
	drawGlyph(hdc, rect{center - 13, box.top + 52, center + 13, box.top + 80}, accent)

	title := rect{box.left + 24, box.top + 100, box.right - 24, box.top + 144}
	drawMixed(hdc, title, w.fonts.display, []piece{
		{"Drop ", w.fonts.display, ink},
		{"photos", w.fonts.italic, ink},
		{" here", w.fonts.display, ink},
		{".", w.fonts.display, accent},
	})

	drawText(hdc, "Click anywhere in this box, or drop a selection in.",
		rect{box.left + 24, box.top + 154, box.right - 24, box.top + 176}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

	// The whole sheet is the picker, as on the page; the filled button on the
	// band is the same action spelled out, so both carry one hotspot.
	w.hit("send:choose", box)
}

// statusColumn shows the live side of an open drop.
func (w *Window) receivePane(hdc uintptr, box rect, state snapshot, request *request, code *frame, busy string) {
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
			rect{box.left, box.top + 86, textRight, box.top + 136}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

		w.button(hdc, "receive:start", rect{box.left, box.top + 158, box.left + 220, box.top + 206}, "Generate a code", true)
		drawText(hdc, "OR PRESS "+strings.ToUpper(state.ReceiveHotkey)+" ANYWHERE",
			rect{box.left, box.top + 218, box.left + 380, box.top + 236},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "hotspot:open", rect{box.left, box.top + 248, box.left + 300, box.top + 270},
			"No shared Wi-Fi? Direct link")

		if showArt {
			// The right card keeps the motif that sat there before — a quiet code
			// waiting to exist — and answers the question under it: where the
			// photos land, and the one action that changes it.
			art := rect{box.right - artWidth, box.top + 4, box.right, box.top + 300}
			raisedPanel(hdc, art, paper2, rule, cardRadius)
			left := art.left + 24
			right := art.right - 24
			fill(hdc, rect{left, art.top + 26, left + 22, art.top + 28}, accent)
			drawText(hdc, "SAVING TO", rect{left + 30, art.top + 18, right, art.top + 38},
				w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

			ghost := ghostCode(art.centerX(), art.top+44, 112)
			drawGhostQR(hdc, ghost)
			drawText(hdc, "Your QR appears here", rect{left, ghost.bottom + 6, right, ghost.bottom + 24},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

			// The trail is the readable answer, the path under it the exact one.
			trail := folderTrail(state.ReceiveFolder, homeFolder())
			if trail == "" {
				trail = "The default folder"
			}
			drawText(hdc, trail, rect{left, art.top + 188, right, art.top + 210}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			drawText(hdc, state.ReceiveFolder, rect{left, art.top + 212, right, art.top + 246},
				w.fonts.small, muted, dtWordBreak|dtNoPrefix)

			fill(hdc, rect{left, art.top + 256, right, art.top + 257}, rule)
			w.textButton(hdc, "settings:folder", rect{left, art.top + 262, right, art.top + 290},
				"Change folder")
		}

		w.arrivals(hdc, rect{box.left, box.top + 316, box.right, box.bottom}, state)
		return
	}

	if len(request.files) > 0 {
		w.saveCard(hdc, box, state, request, busy)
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
	drawText(hdc, "WAITING FOR YOUR PHONE", rect{column.left + 30, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "The code is\nready.", rect{column.left, column.top + 30, column.right, column.top + 98}, w.fonts.lead, ink,
		dtNoPrefix|dtWordBreak)
	drawText(hdc, "Scan it with the phone camera, then choose the photos there.",
		rect{column.left, column.top + 110, column.right - 30, column.top + 148}, w.fonts.body, muted, dtWordBreak|dtNoPrefix)

	w.arrivals(hdc, rect{column.left, column.top + 180, column.right, box.bottom}, state)
}

// saveCard is the foreground card that books a phone batch. While photos wait
// it is the only thing drawn on the pane, so there is one decision to make and
// nothing competes with it. Both steps keep the card, the header and the
// buttons in the same place; only the band under the thumbnails changes, from
// the names that arrived to the folder they will go to.
func (w *Window) saveCard(hdc uintptr, box rect, state snapshot, request *request, busy string) {
	const cardWidth, cardHeight = 436, 460
	left := box.left + (box.right-box.left-cardWidth)/2
	if left+cardWidth > box.right-16 {
		left = box.right - 16 - cardWidth
	}
	if left < box.left+16 {
		left = box.left + 16
	}
	top := box.top + (box.bottom-box.top-cardHeight)/2
	if top < box.top+18 {
		top = box.top + 18
	}
	card := rect{left, top, left + cardWidth, top + cardHeight}
	raisedPanel(hdc, card, paper2, ruleStrong, 18)

	var total int64
	for _, file := range request.files {
		total += file.Size
	}
	header := "READY TO SAVE"
	if total > 0 {
		header += " · " + humanSize(total)
	}
	fill(hdc, rect{card.left + 24, card.top + 21, card.left + 46, card.top + 23}, accent)
	drawText(hdc, header, rect{card.left + 56, card.top + 12, card.right - 24, card.top + 32},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, fmt.Sprintf("%d %s from your phone", len(request.files), plural(len(request.files), "photo", "photos")),
		rect{card.left + 24, card.top + 36, card.right - 24, card.top + 70}, w.fonts.lead, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	// Contact sheet: three capped loopback previews, reserved before the bytes
	// arrive so the card never jumps while they load.
	const thumbSide, thumbGap = 108, 12
	thumbLeft := card.left + (cardWidth-(3*thumbSide+2*thumbGap))/2
	thumbTop := card.top + 86
	for i := 0; i < 3; i++ {
		tile := rect{thumbLeft + int32(i)*(thumbSide+thumbGap), thumbTop,
			thumbLeft + int32(i)*(thumbSide+thumbGap) + thumbSide, thumbTop + thumbSide}
		panel(hdc, tile, paper, rule, 12)
		if i < len(request.thumbs) && request.thumbs[i] != nil {
			drawFrame(hdc, request.thumbs[i], tile.left+2, tile.top+2, thumbSide-4)
		} else {
			drawText(hdc, "PHOTO", rect{tile.left, tile.top, tile.right, tile.bottom}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		}
	}

	fill(hdc, rect{card.left + 24, card.top + 204, card.right - 24, card.top + 205}, rule)

	bandTop := card.top + 214
	locked := busy != ""
	if request.reviewing {
		// Step two: where the photos land, in full, before anything is copied.
		start := reviewFolder(request, state)
		drawText(hdc, "SAVE TO", rect{card.left + 24, bandTop, card.right - 140, bandTop + 16},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		change := rect{card.right - 24 - 92, bandTop - 2, card.right - 24, bandTop + 42}
		switch {
		case request.choosing:
			drawText(hdc, "Choosing…", change, w.fonts.small, muted,
				dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
		case locked:
			panel(hdc, change, paper, rule, buttonRadius)
			drawText(hdc, "Change", change, w.fonts.body, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		default:
			w.button(hdc, "receive:change", change, "Change", false)
		}
		trail := folderTrail(start, homeFolder())
		if trail == "" {
			trail = "Choose a folder"
		}
		drawText(hdc, trail, rect{card.left + 24, bandTop + 18, change.left - 12, bandTop + 40}, w.fonts.body,
			ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		exact := folderTail(start, 34)
		if exact == "" {
			exact = "No folder chosen yet"
		}
		drawText(hdc, exact, rect{card.left + 24, bandTop + 42, change.left - 12, bandTop + 60}, w.fonts.small,
			muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	} else {
		// Two names say what arrived without turning the card into a list;
		// the rest is a count, and the tiles already show the pictures.
		shown := len(request.files)
		if shown > 2 {
			shown = 2
		}
		y := bandTop
		for i := 0; i < shown; i++ {
			drawText(hdc, filename(request.files[i].Name), rect{card.left + 24, y, card.right - 24, y + 20}, w.fonts.small,
				inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			y += 20
		}
		if len(request.files) > shown {
			drawText(hdc, fmt.Sprintf("and %d more", len(request.files)-shown), rect{card.left + 24, y, card.right - 24, y + 20},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	// Save and Confirm share one place, so the second step is a change of what
	// the card says, not a new card to read.
	saveTop := card.top + 282
	save := rect{card.left + 24, saveTop, card.right - 24, saveTop + tapHeight}
	ignore := rect{save.left, saveTop + 52, save.right, saveTop + 52 + tapHeight}
	action, label := "receive:save", "Save"
	if request.reviewing {
		action, label = "receive:confirm", "Confirm"
	}
	if locked {
		// The card keeps its shape while the save runs: the buttons stop being
		// hotspots but stay where they were, so nothing jumps under the hand.
		panel(hdc, save, paper3, rule, buttonRadius)
		drawText(hdc, label, rect{save.left + 10, save.top, save.right - 10, save.bottom}, w.fonts.bodyBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		panel(hdc, ignore, paper2, rule, buttonRadius)
		drawText(hdc, "Ignore", rect{ignore.left + 10, ignore.top, ignore.right - 10, ignore.bottom}, w.fonts.bodyBold,
			muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	} else {
		w.button(hdc, action, save, label, true)
		w.button(hdc, "receive:discard", ignore, "Ignore", false)
	}

	zipTop := card.top + 390
	drawText(hdc, "One ZIP file", rect{card.left + 24, zipTop, card.left + 150, zipTop + 24}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "receive:zip", rect{card.left + 158, zipTop, card.left + 204, zipTop + 24}, request.zip)

	note := "Nothing is copied until you confirm the folder."
	if request.reviewing {
		note = "Confirm copies these photos into the folder above."
	}

	drawText(hdc, note, rect{card.left + 24, card.top + 420, card.right - 24, card.top + 440}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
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
	for _, action := range []struct {
		id, label string
	}{
		{"received:clear", "Clear"},
		{"received:open", "Open folder"},
	} {
		if action.id == "received:clear" && len(state.Received) == 0 {
			// An empty shelf has nothing to clear; a control that cannot do
			// anything is worse than a missing one.
			continue
		}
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

	// The heading owns its own band: a rule under it keeps the first row and
	// the title from touching, which is what made a short card look broken.
	fill(hdc, rect{box.left + 18, box.top + 40, box.right - 18, box.top + 41}, rule)
	contentTop := box.top + 50
	contentBottom := box.bottom - 8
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
		if state.Err != "" {
			drawText(hdc, state.Err, rect{box.left + 18, contentTop, box.right - 18, contentTop + 22}, w.fonts.small,
				muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			return
		}
		// An empty shelf is still a designed place. The group is centred as a
		// whole in the room that is left, and the dashed slot only appears when
		// there is room for it and its own margin — never pressed against the
		// heading.
		empty := rect{box.left + 16, contentTop, box.right - 16, contentBottom}
		height := empty.bottom - empty.top
		if height >= 44 {
			line := "Nothing here "
			group := int32(40)
			withNote := height >= 84
			if withNote {
				group += 24
			}
			top := empty.top + (height-group)/2
			if top < empty.top {
				top = empty.top
			}
			drawMixed(hdc, rect{empty.left, top, empty.right, top + 40}, w.fonts.mid, []piece{
				{line, w.fonts.mid, ink},
				{"yet", w.fonts.italic, ink},
				{".", w.fonts.mid, ink},
			})
			if withNote {
				drawText(hdc, "Photos you save from your phone land here.",
					rect{empty.left, top + 44, empty.right, top + 64}, w.fonts.small, muted,
					dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
			}
			return
		}
		drawText(hdc, "Nothing here yet — photos you save from your phone appear here.",
			rect{box.left + 18, contentTop, box.right - 18, contentTop + 22}, w.fonts.small, muted,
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
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot) {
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
	left := sheetLeft.left + 24
	right := sheetLeft.right - 24
	column := sheetRight.left + 24
	colRight := sheetRight.right - 24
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
	y += 76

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
	drawText(hdc, "A private Wi-Fi for a phone without your router.", rect{left, y + 30, right, y + 52},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 64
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
	y += 66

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

	y2 := w.section(hdc, column, sheetTop+16, colRight, "SHORTCUTS", "03")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Send shortcut", state.Hotkey, "send")
	y2 = w.shortcutRow(hdc, column, y2, colRight, "Receive shortcut", state.ReceiveHotkey, "receive")

	// ABOUT is anchored to the bottom of its card, so its actions can never fall
	// off the sheet the way they did when the phone list grew. The list is
	// capped to whatever room is left between the two.
	aboutTop := box.bottom - 150
	phonesTop := y2 + 24
	room := aboutTop - phonesTop - 44
	maxPhones := int(room / 30)
	if maxPhones < 1 {
		maxPhones = 1
	}
	phones := w.section(hdc, column, phonesTop, colRight, "PHONES", "04")
	if len(state.Pairs) == 0 {
		drawText(hdc, "No phones remembered yet.", rect{column, phones, colRight, phones + 22}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
	} else {
		for i, device := range state.Pairs {
			row := phones + int32(i)*30
			if i == maxPhones-1 && len(state.Pairs) > maxPhones {
				drawText(hdc, fmt.Sprintf("and %d more", len(state.Pairs)-i), rect{column, row, colRight, row + 22},
					w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
				break
			}
			label := device.Label
			if when, err := time.Parse(time.RFC3339, device.LastSeen); err == nil {
				label += " · " + ago(when)
			}
			drawText(hdc, shortenMiddle(label, 26), rect{column, row, colRight - 80, row + 22}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "pair:"+device.ID, rect{colRight - 72, row, colRight, row + 22}, "Forget")
		}
	}

	about := w.section(hdc, column, aboutTop, colRight, "ABOUT", "05")
	drawText(hdc, "HandDrop "+state.Version, rect{column, about, colRight, about + 22}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "No app on the phone. Nothing in the cloud.", rect{column, about + 24, colRight, about + 46},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "settings:log", rect{column, about + 58, column + 130, about + 88}, "Open log")
	w.textButton(hdc, "settings:update", rect{column + 152, about + 58, column + 340, about + 88}, "Check for updates")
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
		drawText(hdc, number, rect{right - 34, y - 5, right, y + 19}, w.fonts.mid, accent,
			dtSingleLine|dtVCenter|dtRight|dtNoPrefix)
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

// hotkeyLine prints the send shortcut as separate keycaps, the way a keyboard
// labels it, instead of one run-on token.
func (w *Window) hotkeyLine(hdc uintptr, line rect, hotkey string) {
	parts := strings.Split(hotkey, "-")
	if len(parts) == 1 {
		parts = strings.Split(hotkey, "+")
	}
	if len(parts) == 0 || hotkey == "" {
		return
	}
	const pad int32 = 11
	const plusGap int32 = 6
	plusWide := textWidth(hdc, "+", w.fonts.small)
	widths := make([]int32, len(parts))
	capsWide := int32(0)
	for i, part := range parts {
		widths[i] = textWidth(hdc, part, w.fonts.smallBold) + pad*2
		capsWide += widths[i]
		if i > 0 {
			capsWide += plusGap*2 + plusWide
		}
	}
	// The keys sit right after the sentence that introduces them. Pinned to the
	// far edge of the column they read as an unrelated badge in the corner.
	const prefix = "SELECT IN EXPLORER, THEN PRESS"
	prefixWide := textWidth(hdc, prefix, w.fonts.monoBold) + 2
	capsLeft := line.left + prefixWide + 12
	if capsLeft+capsWide > line.right {
		capsLeft = line.right - capsWide
	}
	prefixBox := rect{line.left, line.top, capsLeft - 12, line.bottom}
	drawText(hdc, prefix, prefixBox, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	x := capsLeft
	for i, part := range parts {
		if i > 0 {
			drawText(hdc, "+", rect{x + plusGap, line.top, x + plusGap + plusWide, line.bottom}, w.fonts.small, muted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			x += plusGap*2 + plusWide
		}
		cap := rect{x, line.top + 2, x + widths[i], line.bottom - 2}
		panel(hdc, cap, paper2, ruleStrong, 6)
		drawText(hdc, part, cap, w.fonts.smallBold, ink, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		x += widths[i]
	}
}

// dashedBorder traces a rounded rectangle in even dashes. GDI's dash pens
// smear on the corners, so the outline is walked as short chords: it stays
// crisp at any zoom and costs one extra pass over the edge.
func dashedBorder(hdc uintptr, box rect, color uintptr, width, radius int32, dash, gap float64) {
	pixels := deviceRect(box)
	r := float64(max32(0, devicePixels(radius, gdiZoom)))
	x0, y0 := float64(pixels.left), float64(pixels.top)
	x1, y1 := float64(pixels.right), float64(pixels.bottom)
	var path [][2]float64
	line := func(ax, ay, bx, by float64) {
		steps := int(math.Hypot(bx-ax, by-ay))
		if steps < 1 {
			steps = 1
		}
		for i := 0; i <= steps; i++ {
			k := float64(i) / float64(steps)
			path = append(path, [2]float64{ax + (bx-ax)*k, ay + (by-ay)*k})
		}
	}
	arc := func(cx, cy, from float64) {
		steps := int(r)
		if steps < 2 {
			steps = 2
		}
		for i := 0; i <= steps; i++ {
			a := from + math.Pi/2*float64(i)/float64(steps)
			path = append(path, [2]float64{cx + r*math.Cos(a), cy + r*math.Sin(a)})
		}
	}
	if r > 0 && x1-x0 > 2*r && y1-y0 > 2*r {
		line(x0+r, y0, x1-r, y0)
		arc(x1-r, y0+r, -math.Pi/2)
		line(x1, y0+r, x1, y1-r)
		arc(x1-r, y1-r, 0)
		line(x1-r, y1, x0+r, y1)
		arc(x0+r, y1-r, math.Pi/2)
		line(x0, y1-r, x0, y0+r)
		arc(x0+r, y0+r, math.Pi)
	} else {
		line(x0, y0, x1, y0)
		line(x1, y0, x1, y1)
		line(x1, y1, x0, y1)
		line(x0, y1, x0, y0)
	}
	if len(path) == 0 {
		return
	}
	if dash < 1 {
		dash = 1
	}
	if gap < 1 {
		gap = 1
	}
	period := dash + gap
	pen := penFor(color, width)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	drawing := false
	var startX, startY float64
	for i, at := range path {
		on := math.Mod(float64(i), period) < dash
		if on && !drawing {
			startX, startY, drawing = at[0], at[1], true
		}
		if drawing && (!on || i == len(path)-1) {
			procMoveToEx.Call(hdc, uintptr(math.Round(startX)), uintptr(math.Round(startY)), 0)
			procLineTo.Call(hdc, uintptr(math.Round(at[0])), uintptr(math.Round(at[1])))
			drawing = false
		}
	}
	procSelectObject.Call(hdc, previous)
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
