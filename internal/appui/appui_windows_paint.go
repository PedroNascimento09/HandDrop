//go:build windows

package appui

import (
	"math"
	"syscall"
	"unsafe"
)

// Frame setup, fonts, surfaces and the paint entry point.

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

type piece struct {
	text  string
	font  syscall.Handle
	color uintptr
}

// drawMixed centres a line made of differently styled pieces, which is how
// "Drop photos here." keeps its italic word without HTML.
