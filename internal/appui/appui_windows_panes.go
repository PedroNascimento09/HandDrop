//go:build windows

package appui

import (
	"fmt"
	"strings"
	"time"
)

// The three panes and the blocks they are made of.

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
