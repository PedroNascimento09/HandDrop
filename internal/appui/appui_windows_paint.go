//go:build windows

package appui

import (
	"math"
	"syscall"
	"unsafe"
)

// Frame setup, fonts, surfaces and the paint entry point.

// The palette, type scale and shapes are the ones the browser page used: cool
// paper, blue-black ink, one ink-blue accent, printed rather than webby. The
// blue comes from the hand mark itself, so the logo and the interface finally
// belong to the same drawing. GDI has no CSS, so the tokens are written out
// here, in design units; gdiZoom turns them into the display's pixels once per
// frame. The values below are the light room. applyPalette swaps the whole set
// on every frame, so both themes live in appui_windows_theme.go; these are only
// the starting point before the first paint.
var (
	ink         = rgb(0x14, 0x18, 0x21)
	inkSoft     = rgb(0x3f, 0x47, 0x56)
	muted       = rgb(0x5e, 0x68, 0x78)
	paper       = rgb(0xf2, 0xf4, 0xf6)
	paper2      = rgb(0xff, 0xff, 0xff)
	paper3      = rgb(0xe9, 0xee, 0xf3)
	rule        = rgb(0xdc, 0xe2, 0xe9)
	ruleStrong  = rgb(0xc2, 0xcc, 0xd8)
	accent      = rgb(0x21, 0x48, 0xa8)
	accentPress = rgb(0x16, 0x32, 0x78)
	accentWash  = rgb(0xe4, 0xeb, 0xf8)
	accentSoft  = rgb(0xb3, 0xc5, 0xe8)
	bad         = rgb(0xb3, 0x26, 0x1e)
	white       = rgb(0xff, 0xff, 0xff)
	// shadow is drawn under every raised card. It is a real shadow in both
	// rooms; blending toward ink in the dark palette used to turn it into a
	// pale halo around every panel.
	shadow = rgb(0xd2, 0xda, 0xe5)

	// backdropTop and backdropBottom give the page a soft paper fall without
	// a flat wall of one colour behind the cards.
	backdropTop    = rgb(0xf7, 0xf9, 0xfb)
	backdropBottom = rgb(0xe9, 0xed, 0xf2)
)

const (
	// Two corners and a pill, used everywhere. A third value would only be a
	// third opinion.
	cardRadius   = 14
	buttonRadius = 10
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
	bits   unsafe.Pointer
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
	// Bahnschrift is the one face Windows ships that has a voice of its own:
	// condensed, geometric, closer to signage than to a magazine. It carries
	// the headings and the wordmark; Segoe UI still carries the body, because
	// Bahnschrift at reading sizes is all edges.
	w.fonts.brand = makeFont(size(21), fwSemibold, false, "Bahnschrift")
	w.fonts.brandItalic = makeFont(size(21), fwSemibold, false, "Bahnschrift")
	w.fonts.display = makeFont(size(36), fwSemibold, false, "Bahnschrift")
	w.fonts.italic = makeFont(size(36), fwSemibold, false, "Bahnschrift")
	w.fonts.lead = makeFont(size(28), fwSemibold, false, "Bahnschrift")
	w.fonts.mid = makeFont(size(20), fwSemibold, false, "Bahnschrift")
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
	w.releaseFonts()
	w.fontScale = 0
}

// releaseFonts deletes the GDI handles but leaves fontScale as the scale the
// last frame used. Off-screen proofs inspect that scale after rendering; the
// next ensureFonts sees no handles and cuts a fresh set.
func (w *Window) releaseFonts() {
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
	widthCache = map[widthKey]int32{}
	fontTracking = map[syscall.Handle]int32{}
}

// surfacePixels hands out the frame buffer the surface DC draws into, so the
// compose pass can blend over pixels that GDI calls have already laid down.
func (w *Window) surfacePixels() []byte {
	w.mu.Lock()
	surface := w.surface
	w.mu.Unlock()
	if surface == nil || surface.bits == nil || surface.width <= 0 || surface.height <= 0 {
		return nil
	}
	return unsafe.Slice((*byte)(surface.bits), int(surface.width)*int(surface.height)*4)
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
	// A DIB section rather than a device bitmap: same pixels on screen, but
	// the frame buffer is addressable, which is what lets the tutorial veil
	// blend the page it dims instead of painting a solid wall over it.
	var bits unsafe.Pointer
	info := bitmapInfo{size: 40, width: width, height: -height, planes: 1, bitCount: 32}
	bitmap, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		procDeleteDC.Call(dc)
		return 0
	}
	old, _, _ := procSelectObject.Call(dc, bitmap)

	next := &surface{dc: dc, bitmap: syscall.Handle(bitmap), old: syscall.Handle(old), width: width, height: height, bits: bits}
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
	pixels := w.surfacePixels()
	if pixels == nil {
		return
	}
	w.compose(mem, pixels, width, height, zoom)
	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, srccopy)
}

// compose draws one whole frame into dc, which has to be a buffer of exactly
// width×height device pixels. The window paints through here and the off-screen
// scale proofs render through the same call, so a measured frame and a real
// frame cannot drift apart.

func (w *Window) compose(dc uintptr, pixels []byte, width, height int32, zoom float64) {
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
	// One aggregate for the whole frame. The ledger lives under the same
	// lock, so the tab, panes, Settings and tray cannot disagree.
	pause := w.pauseStateLocked()
	// Copy the live hand-offs while the lock is held: the poll updates them
	// from another goroutine, and a frame must draw one coherent instant.
	send := cloneDrop(w.send)
	request := cloneRequest(w.receive)
	sendQR := w.qr
	receiveQR := w.recvQR
	view := w.pane
	pin := w.pin
	pinEditing := w.pinEditing
	pinInvalid := w.pinInvalid
	notice := w.notice
	noticeBad := w.noticeBad
	toast := w.toast
	busy := w.busy
	updatePrompt := w.updatePrompt
	updateState := w.updateState
	hotspotPrompt := w.hotspotPrompt
	hotspotQR := w.hotspotQR
	beamOffer := firstPendingOffer(state.Beam)
	beamBusy := w.beamBusy
	beamPicker := w.beamPicker
	beamLink := w.beamLink
	beamPickPage := w.beamPickPage
	homeFocus := w.homeFocus
	tutorialOpen := w.tutorialOpen
	tutorialKind := w.tutorialKind
	tutorialDoneSend := w.tutorialDoneSend
	tutorialDoneReceive := w.tutorialDoneReceive
	var beamPicked map[string]bool
	if len(w.beamPick) > 0 {
		beamPicked = make(map[string]bool, len(w.beamPick))
		for id, on := range w.beamPick {
			beamPicked[id] = on
		}
	}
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

	// The tutorial row is offered once per open code; answering it, either
	// way, keeps it hidden until a new code replaces the old one. A modal
	// over the pane also hides it: nothing behind a card is clickable.
	modalOpen := updatePrompt || hotspotPrompt || beamPicker || beamLink || beamOffer != nil ||
		(view == paneSettings && pinEditing)
	showSendTutorial := send != nil && send.id != "" && send.id != tutorialDoneSend && !modalOpen
	showReceiveTutorial := request != nil && request.id != "" && len(request.files) == 0 &&
		request.id != tutorialDoneReceive && !modalOpen
	// Once the row is answered the ? in the tab strip takes over for the
	// rest of that code, in both directions.
	showTutorialHelp := !modalOpen && !tutorialOpen &&
		((view == paneSend && send != nil && send.id != "" && send.id == tutorialDoneSend) ||
			(view == paneReceive && request != nil && request.id != "" && len(request.files) == 0 && request.id == tutorialDoneReceive))

	margin := int32(32)
	w.masthead(dc, designW, state)
	w.tabs(dc, designW, margin, view, pause, showTutorialHelp)

	box := rect{margin, 126, designW - margin, designH - 58}
	w.region("footer", rect{0, designH - 58, designW, designH})
	// The pane arrives from a few pixels to the right while the tab change
	// settles; at rest the offset is zero and nothing moves.
	if shift := w.easedSlide(); shift > 0 {
		box.left += shift
		box.right += shift
	}
	w.pulseSuccess(len(state.Received))
	message := notice
	if busy != "" {
		message = busy
	}
	if box.right > box.left && box.bottom > box.top {
		switch view {
		case paneHome:
			w.homePane(dc, box, send, request, homeFocus)
		case paneReceive:
			w.receivePane(dc, box, state, pause, request, receiveQR, busy, showReceiveTutorial)
		case paneSettings:
			w.settingsPane(dc, box, state, pause)
		default:
			w.sendPane(dc, box, state, pause, send, sendQR, busy, showSendTutorial)
		}
		// A transfer just landed: the content area takes the signature
		// colour for a beat and settles back to paper.
		if beat := w.pulseValue(); beat > 0 {
			stroke(dc, rect{box.left - 2, box.top - 2, box.right + 2, box.bottom + 2}, accent, 2, 0, cardRadius)
		}
	}

	// What a Settings action did is said under the link that ran it, not at
	// the opposite end of the footer line: the pane's own footer is only 24
	// units tall and the PIN row reaches it on a short window, so the message
	// takes the right end of the window's footer instead.
	w.footer(dc, designW, designH, margin, message, noticeBad && busy == "", view == paneSettings)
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
	if beamOffer != nil && !updatePrompt && !hotspotPrompt && !(view == paneSettings && pinEditing) {
		w.beamOfferDialog(dc, designW, designH, *beamOffer, beamBusy, state.ReceiveFolder)
	}
	if beamPicker && beamOffer == nil && !updatePrompt && !hotspotPrompt && !(view == paneSettings && pinEditing) {
		w.beamPickerDialog(dc, designW, designH, state.Beam.Peers, beamPicked, beamPickPage)
	}
	if beamLink && beamOffer == nil && !beamPicker && !updatePrompt && !hotspotPrompt && !(view == paneSettings && pinEditing) {
		w.beamLinkDialog(dc, designW, designH, state, busy)
	}
	if tutorialOpen && !updatePrompt && !hotspotPrompt && beamOffer == nil && !beamPicker && !beamLink {
		// A real translucent veil settles the page behind the guide, so the
		// tabs and the code do not compete with it on a small window. The wash
		// blends into the frame buffer; a solid fill would bury the page.
		veilColor, veilAlpha := ink, byte(58)
		if state.Theme == "dark" {
			veilColor, veilAlpha = shadow, byte(120)
		}
		veil(pixels, width, height, veilColor, veilAlpha)
		summary := dropSummary{}
		if tutorialKind == "send" && send != nil {
			summary = send.summary
		}
		w.tutorialDialog(dc, designW, designH, tutorialKind, summary)
	}
	if toast != "" {
		w.toastCard(dc, toast, designW, designH)
	}
}

// toastCard is the three-second confirmation that the phone finished. It sits
// over the page, above the footer, with a cross in its corner: the message
// says what happened and the cross answers "I know" without making the user
// wait for the clock.
func (w *Window) toastCard(dc uintptr, message string, designW, designH int32) {
	const pad = int32(18)
	closeW := int32(34)
	maxW := designW - 2*32
	label := message
	width := textWidth(dc, label, w.fonts.body) + pad*2 + closeW
	if width > maxW {
		width = maxW
	}
	height := int32(54)
	bottom := designH - 58 - 16
	box := rect{designW - 32 - width, bottom - height, designW - 32, bottom}
	panel(dc, box, ink, ink, cardRadius)
	drawText(dc, label, rect{box.left + pad, box.top, box.right - closeW, box.bottom}, w.fonts.body, paper,
		dtSingleLine|dtVCenter|dtNoPrefix)
	close := rect{box.right - closeW - 4, box.top + 4, box.right - 4, box.bottom - 4}
	drawText(dc, "×", close, w.fonts.bodyBold, paper, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit("toast:close", close)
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
	grain(hdc, width, height)
}

// grain scatters a deterministic dither over the page so the paper has tooth
// instead of a smooth wall of colour. It is a sparse lattice of two-pixel
// flecks, not a per-pixel noise pass: the pattern is fixed, so a frame is
// reproducible and the proofs stay pixel-stable.
func grain(hdc uintptr, width, height int32) {
	const step = 9
	light := blendColors(paper, white, 0.16)
	dark := blendColors(paper, ink, 0.07)
	for y := int32(0); y < height; y += step {
		start := (y / step % 2) * (step / 2)
		for x := start; x < width; x += step {
			cell := int32(x/step*7+y/step*13) % 6
			if cell > 1 {
				continue
			}
			color := light
			if cell == 1 {
				color = dark
			}
			fillPixels(hdc, rect{x, y, x + 2, y + 2}, color)
		}
	}
}

// footer is the small print. On a narrow window the right-hand promise is the
// first thing to go, so the notice keeps its room instead of being clipped.

func (w *Window) footer(hdc uintptr, width, height, margin int32, message string, failed bool, messageRight bool) {
	line := rect{margin, height - 44, width - margin, height - 18}
	fill(hdc, rect{margin, height - 54, width - margin, height - 53}, rule)
	// Marked before any branch can return: the audit compares this flag at
	// every scale, and a notice at the right end must not hide it.
	w.mark("footer-right", boolValue(footerRightFits(width)))
	ink := accent
	if failed {
		ink = bad
	}
	// The Settings page's messages sit at the right end of the line, directly
	// under the link that produced them. The promise is what gives way: a
	// sentence about this window matters more than the slogan beside it.
	if message != "" && messageRight {
		wide := textWidth(hdc, message, w.fonts.monoBold)
		box := rect{line.right - wide, line.top, line.right, line.bottom}
		if box.left < line.left+14 {
			box.left = line.left + 14
		}
		circle(hdc, box.left-9, line.top+11, 3, ink)
		drawText(hdc, message, box, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix|dtRight)
		w.mark("footer-message-right", boolValue(true))
		return
	}
	w.mark("footer-message-right", boolValue(false))
	if message != "" {
		circle(hdc, line.left+2, line.top+11, 3, ink)
		line.left += 12
	}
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

type piece struct {
	text  string
	font  syscall.Handle
	color uintptr
}

// drawMixed centres a line made of differently styled pieces, which is how
// "Drop files here." keeps its italic word without HTML.
