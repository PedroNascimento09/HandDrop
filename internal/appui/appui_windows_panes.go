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
	drop := textWidth(hdc, "Drop", w.fonts.brand)
	start := left + 30
	// One upright word, the second half in the signature colour. No italic:
	// the accent does the work the slant used to do.
	drawMixed(hdc, rect{start, 8, start + hand + drop, 48}, w.fonts.brand, []piece{
		{"Hand", w.fonts.brand, ink},
		{"Drop", w.fonts.brand, accent},
	})

	// The right end of this strip is the window caption: a quiet version, the
	// theme switch and the three window buttons.
	w.brandChrome(hdc, width, state)

	// One hairline closes the caption strip. The short accent stub that used
	// to sit under the mark read as a stray underline on the wordmark.
	fill(hdc, rect{left, 56, width - 32, 57}, ruleStrong)
}

// tabs are two rounded chips: Home and Settings. Every other page is a
// destination chosen on Home, with its own back door through the Home tab.

func (w *Window) tabs(hdc uintptr, width, margin int32, view pane, pause pauseState, help bool) {
	x := margin
	end := x
	tabFor := view
	if tabFor != paneHome && tabFor != paneSettings {
		tabFor = -1
	}
	for _, item := range []pane{paneHome, paneSettings} {
		label := item.name()
		wide := textWidth(hdc, label, w.fonts.tab) + 26
		box := rect{x, 66, x + wide, 96}
		id := "tab:" + strings.ToLower(item.name())
		color := muted
		switch {
		case item == tabFor:
			// The open pane wears a filled rectangle with the label knocked
			// out of it: one shape says "you are here" without an underline
			// that has to be read as a rule.
			panel(hdc, box, accent, accent, buttonRadius)
			color = white
		case w.hover == id:
			panel(hdc, box, accentWash, accentWash, buttonRadius)
			color = accent
		}
		drawText(hdc, label, box, w.fonts.tab, color, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		w.hit(id, box)
		x += wide + 10
		end = box.right
	}

	// Once the tutorial row on the card is answered, a quiet ? here keeps the
	// guide reachable for the rest of that code without bringing the row back.
	metaRight := width - margin
	if help {
		metaRight -= 38
		box := rect{width - margin - 28, 67, width - margin, 95}
		fillColor, borderColor := paper2, ruleStrong
		if w.hover == "tutorial:help" {
			fillColor, borderColor = accentWash, accent
		}
		panel(hdc, box, fillColor, borderColor, 14)
		drawText(hdc, "?", box, w.fonts.bodyBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		w.hit("tutorial:help", box)
	}

	// The far end of the index says which way the photos travel in this pane.
	meta := map[pane]string{
		paneSend:     "This PC → your phone",
		paneReceive:  "Your phone → this PC",
		panePC:       "This PC → another PC",
		paneDirect:   "A private Wi-Fi for your phone",
		paneSettings: "Only on this network",
	}[view]
	metaColor := muted
	if pause.paused {
		// The switch lives two tabs away; the state it causes is worth a
		// line on every pane, where someone wondering why nothing arrives looks.
		meta = pauseTabLine(pause)
		metaColor = accent
	}
	if meta != "" {
		metaWide := textWidth(hdc, meta, w.fonts.small)
		if end+40+metaWide < metaRight {
			drawText(hdc, meta, rect{metaRight - metaWide, 66, metaRight, 102}, w.fonts.small, metaColor,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}
	fill(hdc, rect{margin, 112, width - 32, 113}, rule)
}

func (w *Window) sendPane(hdc uintptr, box rect, state snapshot, pause pauseState, drop *drop, code *frame, busy string, tutorial bool) {
	total := box.right - box.left

	if drop == nil {
		// The sheet is the page. The three-step column that used to sit beside
		// it explained a flow you understand the first time you use it, and it
		// cost a third of the window; the space goes to the one thing this
		// pane is for.
		w.mark("aside", 0)
		cardWidth := total
		if cardWidth > 1120 {
			cardWidth = 1120
		}
		cardLeft := box.left + (total-cardWidth)/2
		// The sheet is the hero, but the received list below it has to keep a
		// usable height: on a short window the sheet gives way, not the list.
		// With nothing received the shelf needs a strip, not a card, so the
		// space it would have wasted goes to the drop target instead.
		room := box.bottom - box.top
		shelfReserve := int32(170)
		if len(state.Received) == 0 {
			shelfReserve = 144
		}
		cardHeight := room - 30 - 96 - shelfReserve
		if cardHeight > 380 {
			cardHeight = 380
		}
		if cardHeight < 200 {
			cardHeight = 200
		}
		// With nothing received the shelf is one short card, and a tall window
		// would leave a big empty band at the bottom. The whole column is
		// centred in what is left instead, so spare room is split top and
		// bottom and the page still reads from the masthead down.
		// Only a full-screen window is tall enough for this to be spare room
		// rather than the layout's own breathing space, so the ordinary window
		// keeps the page exactly where it was.
		const tallPane int32 = 760
		shelf := room - (30 + cardHeight + 96)
		shift := int32(0)
		if len(state.Received) == 0 && shelf > 216 && room > tallPane {
			shift = (shelf - 216) / 2
		}
		top := box.top + shift
		w.pickHeader(hdc, rect{cardLeft, top, cardLeft + cardWidth, top + 20})
		card := rect{cardLeft, top + 30, cardLeft + cardWidth, top + 30 + cardHeight}
		w.dropCard(hdc, card)

		// This page is only for the phone. Other PCs and other Wi-Fi networks
		// have their own cards on Home; the shortcut keeps its quiet line.
		w.hotkeyLine(hdc, rect{card.left, card.bottom + 18, card.right, card.bottom + 42}, state.Hotkey)
		w.arrivals(hdc, rect{box.left, card.bottom + 62, box.right, box.bottom - shift}, state)
		return
	}

	// A live drop is one card and nothing else: the code, the live link state,
	// the optional tutorial row and a way out. The window chrome stays; the
	// pane does not compete with the thing the phone has to look at. The card
	// gives the header enough width for the batch summary beside the title and
	// keeps a clear column for the close cross.
	const pad = int32(28)
	const cardWidth int32 = 344
	const cardHeight int32 = 464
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
		rect{card.left + pad, card.top + 14, card.right - pad - 42, card.top + 32},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	// What the batch carries, right on the header line: one photo, five
	// photos and a video, a ZIP, or a whole folder. It stops before the
	// close cross instead of running under it.
	if composition := describeSummary(drop.summary); composition != "" {
		headerWide := textWidth(hdc, "SCAN WITH YOUR PHONE", w.fonts.monoBold)
		headerRight := card.right - pad - 18
		room := headerRight - (card.left + pad + headerWide) - 8
		fitted := fitText(hdc, composition, w.fonts.small, room)
		if fitted != "" {
			wide := textWidth(hdc, fitted, w.fonts.small)
			drawText(hdc, fitted, rect{headerRight - wide, card.top + 14, headerRight, card.top + 32},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	qrLeft := card.left + (cardWidth-qrSide)/2
	code4 := rect{qrLeft, card.top + 42, qrLeft + qrSide, card.top + 42 + qrSide}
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
	// Applied after the direct-link rewrite so a paused app can never show a
	// ready label or a moving percentage.
	view, hint := connectionStatus(view, dropConnectionHint(drop), pause)
	// The code is what people want bigger; clicking it is the shortest path to
	// a maximised window, and the same click brings the window back.
	w.hit("win:max", code4)
	w.connectionStrip(hdc, rect{card.left + pad, card.top + 312, card.right - pad, card.top + 356}, view)
	if tutorial {
		w.tutorialPrompt(hdc, rect{card.left + pad, card.top + 390, card.right - pad, card.top + 414})
	}
	drawText(hdc, hint, rect{card.left + pad, card.top + 422, card.right - pad, card.top + 440},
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

// pickHeader labels the whole pane above the sheet: what this page is for on
// the left, what the sheet accepts on the right. The spec used to be two chips
// inside the drop zone; out here it is a caption, and the square stays empty.

func (w *Window) pickHeader(hdc uintptr, box rect) {
	fill(hdc, rect{box.left, box.top + 7, box.left + 22, box.top + 9}, accent)
	drawText(hdc, "Files for your phone", rect{box.left + 30, box.top, box.left + 290, box.top + 20},
		w.fonts.smallBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

	meta := "Any file · up to 2 GB"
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
	// A solid rim, not a dashed one: the drawing scales with DPI and the
	// dashes turned into a dotted fringe on any display that was not 100%.
	// The hover state thickens the rim and warms the paper, which is the
	// invitation the dashes were trying to be.
	rimThick := max32(1, devicePixels(1, gdiZoom))
	if w.hover == "send:choose" {
		rimThick = max32(2, devicePixels(2, gdiZoom))
	}
	stroke(hdc, box, rim, rimThick, 0, cardRadius)

	center := box.centerX()
	// One block, measured once and centred: the ring, the sentence and the
	// hint keep their rhythm whether the sheet is 200 or 320 tall.
	const blockHeight int32 = 168
	top := box.top + (box.bottom-box.top-blockHeight)/2
	if top < box.top+14 {
		top = box.top + 14
	}
	// A hairline ring, not a filled badge: the sheet stays paper and the eye
	// goes to the words first.
	badge := rect{center - 34, top, center + 34, top + 68}
	stroke(hdc, badge, ruleStrong, max32(1, devicePixels(1, gdiZoom)), 0, 34)
	drawGlyph(hdc, rect{center - 17, top + 17, center + 17, top + 51}, accent)

	title := rect{box.left + 24, top + 82, box.right - 24, top + 132}
	// One statement, no italic tempero. The full stop is the only accent in
	// the sentence, which is where the eye lands anyway.
	drawMixed(hdc, title, w.fonts.display, []piece{
		{"Drop files here", w.fonts.display, ink},
		{".", w.fonts.display, accent},
	})

	drawText(hdc, "Click anywhere in this box, or drop files or a folder in.",
		rect{box.left + 24, top + 142, box.right - 24, top + 166}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)

	// The whole sheet is the picker, as on the page; the filled button on the
	// band is the same action spelled out, so both carry one hotspot.
	w.hit("send:choose", box)
}

// statusColumn shows the live side of an open drop.

func (w *Window) receivePane(hdc uintptr, box rect, state snapshot, pause pauseState, request *request, code *frame, busy string, tutorial bool) {
	if request == nil {
		total := box.right - box.left
		w.mark("receive-art", 0)

		// One column, centred. The code is the screen, so nothing sits beside
		// it competing for the same attention: the block below holds the QR
		// when a phone asks for one, and the button until then.
		column := total
		if column > 720 {
			column = 720
		}
		left := box.left + (total-column)/2
		right := left + column
		center := left + column/2

		// The block below the heading has a fixed height; on a tall window it
		// sat under the masthead with the rest of the pane empty. Centring it
		// keeps the page's weight in the window instead of at its top edge.
		room := box.bottom - box.top
		// The block includes the short empty shelf, so centring it centres the
		// whole page: a height that stopped at the folder line left the shelf
		// floating with a band of paper under it.
		const emptyBlock int32 = 460
		// Any spare room is split top and bottom. The 1280×900 window has 176
		// of it; only a pane shorter than the block itself stays flush.
		shift := int32(0)
		if code == nil && room > emptyBlock+8 {
			shift = (room - emptyBlock) / 2
		}
		top := box.top + shift
		bottom := box.bottom - shift

		fill(hdc, rect{left, top + 6, left + 22, top + 8}, accent)
		drawText(hdc, "Phone to this PC", rect{left + 30, top, right, top + 18}, w.fonts.small, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Receive", rect{left, top + 22, right, top + 68}, w.fonts.display, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Files land in a folder on this PC. No app on the phone,\nno account, nothing in the cloud.",
			rect{left, top + 86, right, top + 136}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

		// The code block only exists when it can. On a short window the screen
		// keeps the button and the shelf instead of squeezing both until the
		// folder line falls off the bottom.
		heroTop := top + 144
		heroSide := bottom - heroTop - 46 - 180
		if heroSide > 240 {
			heroSide = 240
		}
		if heroSide < 160 {
			heroSide = 0
		}

		folderTop := top + 250
		arrivalsTop := top + 316
		// The card is a code, or nothing. When there is no code yet the pane
		// is one button and one hint, which is the whole of what the person
		// can do here; an illustration of a code would promise a scan that
		// does not exist.
		if code != nil && heroSide > 0 {
			blockWidth := heroSide + 48
			if blockWidth < 300 {
				blockWidth = 300
			}
			block := rect{center - blockWidth/2, heroTop, center + blockWidth/2, heroTop + heroSide + 60}
			raisedPanel(hdc, block, paper2, rule, cardRadius)
			slot := rect{center - heroSide/2, block.top + 18, center + heroSide/2, block.top + 18 + heroSide}
			drawFrame(hdc, code, slot.left, slot.top, heroSide)
			folderTop = block.bottom + 22
			arrivalsTop = block.bottom + 80
		} else {
			btn := rect{left, top + 158, left + 220, top + 206}
			w.button(hdc, "receive:start", btn, "Generate a code", true)
			if capsWide := w.hotkeyCapsWidth(hdc, state.ReceiveHotkey); capsWide > 0 {
				const prefix = "Or press"
				prefixWide := textWidth(hdc, prefix, w.fonts.small) + 2
				hintLeft := btn.right + 18
				if hintLeft+prefixWide+10+capsWide <= right {
					cy := btn.centerY()
					drawText(hdc, prefix, rect{hintLeft, cy - 12, hintLeft + prefixWide, cy + 12},
						w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
					w.drawHotkeyCaps(hdc, state.ReceiveHotkey, hintLeft+prefixWide+10, cy-12, 24)
				}
			}
		}

		// Where the photos land, said once, small, with the one action that
		// changes it: a chip, not a card.
		trail := folderTrail(state.ReceiveFolder, homeFolder())
		if trail == "" {
			trail = "The default folder"
		}
		folderLine := rect{left, folderTop, right, folderTop + 20}
		trailWide := textWidth(hdc, trail, w.fonts.small)
		const changeLabel = "Change folder"
		changeWide := textWidth(hdc, changeLabel, w.fonts.smallBold)
		group := trailWide + 14 + changeWide
		// Flush with the button and the hint: one left edge for the whole
		// action block, instead of a chip floating in the middle of it.
		chipLeft := left
		drawText(hdc, trail, rect{chipLeft, folderLine.top, chipLeft + trailWide, folderLine.bottom}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, changeLabel, rect{chipLeft + trailWide + 14, folderLine.top, chipLeft + group, folderLine.bottom},
			w.fonts.smallBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		fill(hdc, rect{chipLeft + trailWide + 14, folderLine.bottom - 4, chipLeft + group, folderLine.bottom - 3}, accent)
		w.hit("settings:folder", rect{chipLeft + trailWide + 14, folderLine.top, chipLeft + group, folderLine.bottom})

		w.arrivals(hdc, rect{box.left, arrivalsTop, box.right, bottom}, state)

		return
	}

	if len(request.files) > 0 {
		w.saveCard(hdc, box, state, pause, request, busy)
		return
	}

	// The code card and the note beside it are one group. A wide window used
	// to pin it to the left edge and leave the right half of the pane empty;
	// the pair is centred now, and drops a little on a tall window.
	total := box.right - box.left
	const cardW, cardH, gap = 332, 456, 44
	columnW := int32(460)
	if spare := total - cardW - gap; spare < columnW {
		columnW = spare
	}
	groupLeft := box.left + (total-(cardW+gap+columnW))/2
	if groupLeft < box.left {
		groupLeft = box.left
	}
	// The pair is one block: the card and the note beside it keep the same
	// distance from the top and the bottom of the pane, whatever the window
	// height. Capping the drop left 220px of empty pane under the card in the
	// ordinary window and 350 in a maximised one.
	drop := (box.bottom - box.top - cardH) / 2
	if drop < 0 {
		drop = 0
	}
	groupTop := box.top + 6 + drop
	card := rect{groupLeft, groupTop, groupLeft + cardW, groupTop + cardH}
	raisedPanel(hdc, card, white, rule, 18)
	drawText(hdc, "SCAN WITH YOUR PHONE", rect{card.left + 36, card.top + 14, card.right - 36, card.top + 32},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	qr := rect{card.left + 36, card.top + 42, card.left + 36 + qrSide, card.top + 42 + qrSide}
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
	view, hint := connectionStatus(view, receiveConnectionHint(request), pause)
	w.connectionStrip(hdc, rect{card.left + 36, card.top + 310, card.right - 36, card.top + 354}, view)
	drawText(hdc, hint, rect{card.left + 36, card.top + 358, card.right - 36, card.top + 376},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
	if tutorial {
		w.tutorialPrompt(hdc, rect{card.left + 36, card.top + 382, card.right - 36, card.top + 406})
	}
	w.textButton(hdc, "receive:cancel", rect{card.left + 60, card.top + 414, card.right - 60, card.top + 438},
		"Cancel this code")

	column := rect{card.right + gap, groupTop + 4, card.right + gap + columnW, box.bottom - drop}
	fill(hdc, rect{column.left, column.top + 6, column.left + 22, column.top + 8}, accent)
	drawText(hdc, "WAITING FOR YOUR PHONE", rect{column.left + 30, column.top, column.right, column.top + 18}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "The code is\nready.", rect{column.left, column.top + 30, column.right, column.top + 98}, w.fonts.lead, ink,
		dtNoPrefix|dtWordBreak)
	drawText(hdc, "Scan it with the phone camera, then choose the files there.",
		rect{column.left, column.top + 110, column.right - 30, column.top + 148}, w.fonts.body, muted, dtWordBreak|dtNoPrefix)

	w.arrivals(hdc, rect{column.left, column.top + 180, column.right, column.bottom}, state)
}

// saveCard is the foreground card that books a phone batch. While photos wait
// it is the only thing drawn on the pane, so there is one decision to make and
// nothing competes with it. Both steps keep the card, the header and the
// buttons in the same place; only the band under the thumbnails changes, from
// the names that arrived to the folder they will go to.

func (w *Window) saveCard(hdc uintptr, box rect, state snapshot, pause pauseState, request *request, busy string) {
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
	subtitle := fmt.Sprintf("%d %s from your phone", len(request.files), plural(len(request.files), "file", "files"))
	switch {
	case pause.draining:
		// The upload is still running under the pause: say both things at
		// once, with the count that is actually on disk.
		header = fmt.Sprintf("PAUSED · FINISHING · %d%%", pause.percent)
		subtitle = fmt.Sprintf("%d of %d files landed", len(request.files), request.count)
	case pause.paused:
		header = "PAUSED · READY TO SAVE"
	}
	if total > 0 {
		header += " · " + humanSize(total)
	}
	fill(hdc, rect{card.left + 24, card.top + 21, card.left + 46, card.top + 23}, accent)
	drawText(hdc, header, rect{card.left + 56, card.top + 12, card.right - 24, card.top + 32},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, subtitle,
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
		note = "Confirm copies these files into the folder above."
	}

	drawText(hdc, note, rect{card.left + 24, card.top + 420, card.right - 24, card.top + 440}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// arrivals is the "Received files" card. Every row reserves its thumbnail,
// name and two actions before the image arrives, so new previews never shove
// the list around. The card scrolls by whole rows, which keeps the crop and
// the action hitboxes aligned at every display scale.

func (w *Window) arrivals(hdc uintptr, box rect, state snapshot) {
	w.mu.Lock()
	w.arrivalsTotal = len(state.Received)
	w.arrivalsVisible = 0
	w.mu.Unlock()
	// An empty shelf is a strip: title, one line and the actions. Letting it
	// keep the height of a populated list turns that line into a large empty
	// card, which is the one shape this window should never show.
	if len(state.Received) == 0 && box.bottom-box.top > 144 {
		box.bottom = box.top + 144
	}
	w.mu.Lock()
	w.arrivalsBox = box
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
		var total int64
		for _, file := range state.Received {
			total += file.Size
		}
		// Count and weight answer the two questions the shelf gets: how many,
		// and how much disk they took.
		count = fmt.Sprintf("  ·  %d  ·  %s", len(state.Received), humanSize(total))
	}
	title := "Received files" + count
	titleWidth := textWidth(hdc, title, w.fonts.mid)

	// The actions are measured before the title gets its box. A fixed reserve
	// for them cut the title to "Received pho…" in the narrow column beside a
	// live code; when the band cannot hold both, the title is what the shelf
	// has to say and the actions stand down for this shelf.
	type shelfAction struct{ id, label string }
	actions := []shelfAction{{"received:open", "Open folder"}, {"received:history", "History"}}
	if len(state.Received) > 0 {
		// An empty shelf has nothing to clear; a control that cannot do
		// anything is worse than a missing one.
		actions = append([]shelfAction{{"received:clear", "Clear"}}, actions...)
	}
	actionsWidth := int32(0)
	for i, action := range actions {
		if i > 0 {
			actionsWidth += 22
		}
		actionsWidth += textWidth(hdc, action.label, w.fonts.smallBold)
	}
	titleRight := box.right - 18
	if titleRight-actionsWidth-22 < box.left+18+titleWidth {
		actions = nil
	} else {
		titleRight -= actionsWidth + 22
	}
	drawText(hdc, title, rect{box.left + 18, box.top + 7, titleRight, box.top + 31}, w.fonts.mid, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	right := box.right - 18
	for _, action := range actions {
		label := action.label
		wide := textWidth(hdc, label, w.fonts.smallBold)
		rectBox := rect{right - wide, box.top + 9, right, box.top + 31}
		color := muted
		if w.hover == action.id {
			color = accent
		}
		drawText(hdc, label, rectBox, w.fonts.smallBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
		fill(hdc, rect{rectBox.left, rectBox.bottom - 4, rectBox.right, rectBox.bottom - 3}, color)
		w.hit(action.id, rectBox)
		right = rectBox.left - 22
	}
	if len(state.Received) > 0 {
		hint := "↑↓ open · R reveal"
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
				{line + "yet", w.fonts.mid, ink},
				{".", w.fonts.mid, accent},
			})
			if withNote {
				drawText(hdc, "Scan a code from Receive and the files land here.",
					rect{empty.left, top + 44, empty.right, top + 64}, w.fonts.small, muted,
					dtSingleLine|dtVCenter|dtCenter|dtEndEllipse|dtNoPrefix)
			}
			return
		}
		drawText(hdc, "Nothing here yet — files you save from your phone appear here.",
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
				tileLabel := "FILE"
				switch classifyName(item.Name, item.Type) {
				case "photo":
					tileLabel = "IMG"
				case "video":
					tileLabel = "VID"
				case "audio":
					tileLabel = "AUD"
				case "archive":
					tileLabel = "ZIP"
				default:
					if dot := strings.LastIndex(item.Name, "."); dot >= 0 && len(item.Name)-dot-1 >= 1 && len(item.Name)-dot-1 <= 4 {
						tileLabel = strings.ToUpper(item.Name[dot+1:])
					}
				}
				drawText(hdc, tileLabel, rect{tile.left + 1, tile.top, tile.right - 1, tile.bottom}, w.fonts.mono, muted,
					dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			}

			actionRight := box.right - 20
			actions := make([]struct{ id, label string }, 0, 3)
			if classifyName(item.Name, item.Type) == "video" {
				actions = append(actions, struct{ id, label string }{"received:preview:" + item.ID, "Preview"})
			}
			actions = append(actions,
				struct{ id, label string }{"received:reveal:" + item.ID, "Reveal"},
				struct{ id, label string }{"received:open:" + item.ID, "Open"},
			)
			for _, action := range actions {
				label := action.label
				wide := textWidth(hdc, label, w.fonts.smallBold)
				rectBox := rect{actionRight - wide, rowTop + 5, actionRight, rowTop + 25}
				color := muted
				if w.hover == action.id {
					color = accent
				}
				drawText(hdc, label, rectBox, w.fonts.smallBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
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

func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pause pauseState, nameEditing bool, nameInput string, nameInvalid bool) {
	total := box.right - box.left
	colWidth := settingsColumnWidth(total)
	pair := colWidth*2 + settingsGap
	if pair > total {
		pair = total
	}
	origin := box.left + (total-pair)/2
	w.mark("settings-column", colWidth)

	// The settings are a page, not a stub hanging from the tab bar: when the
	// window is taller than the two columns need, the block is centred in the
	// room above the footer instead of leaving a band of empty paper under it.
	room := box.bottom - box.top
	const settingsBlock int32 = 440
	shift := int32(0)
	// Only real spare room earns the shift: on a short window the block is
	// taller than the estimate above, and pushing it down put the PIN row
	// under the version and the two links at the bottom.
	if room > settingsBlock+96 {
		shift = (room - settingsBlock) / 2
	}
	top := box.top + shift

	fill(hdc, rect{origin, top + 6, origin + 22, top + 8}, accent)
	drawText(hdc, "This PC", rect{origin + 30, top, origin + 300, top + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Settings", rect{origin, top + 22, origin + 340, top + 68}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// Two columns of hairline-separated blocks: what you configure on the
	// left, what is connected on the right. A narrow window collapses the
	// pair into one column that fills the pane.
	left, right := origin, origin+colWidth
	second := origin + colWidth + settingsGap
	secondRight := second + colWidth
	twoColumns := pair > colWidth

	// The rows are spaced so the whole left column, PIN included, clears the
	// version line even at the 820×660 minimum window.
	y := top + 68
	y = w.settingsSection(hdc, left, y, right, "Transfers")

	folderAction := "Choose folder"
	folderWide := textWidth(hdc, folderAction, w.fonts.smallBold)
	drawText(hdc, "Saving to", rect{left, y, right - folderWide - 18, y + 24}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.textButton(hdc, "settings:folder", rect{right - folderWide, y, right, y + 24}, folderAction)
	drawText(hdc, shortenMiddle(state.ReceiveFolder, 52), rect{left, y + 24, right, y + 46}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 52

	// A pause switch sits between what leaves and what arrives: it is the one
	// setting that changes the other person's experience, not just yours.
	pauseSwitch := rect{right - 76, y + 3, right, y + 31}
	drawText(hdc, "Pause transfers", rect{left, y, pauseSwitch.left - 12, y + 30}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:pause", pauseSwitch, state.Paused)
	pauseHint := pauseSettingHint(pause)
	drawText(hdc, pauseHint, rect{left, y + 32, right, y + 52}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 56

	zipSwitch := rect{right - 76, y + 3, right, y + 31}
	drawText(hdc, "One ZIP file", rect{left, y, zipSwitch.left - 12, y + 30}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:zip", zipSwitch, state.ReceiveZip)
	drawText(hdc, "Bundle a batch into one archive.", rect{left, y + 32, right, y + 52}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 56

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
	directWide := textWidth(hdc, directAction, w.fonts.smallBold)
	directLabelWide := textWidth(hdc, "Direct link", w.fonts.body)
	drawText(hdc, "Direct link", rect{left, y, left + directLabelWide + 4, y + 30}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, shortenMiddle(directState, 40), rect{left + directLabelWide + 16, y, right - directWide - 16, y + 30},
		w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.textButton(hdc, "hotspot:open", rect{right - directWide, y + 2, right, y + 28}, directAction)
	drawText(hdc, "A private Wi-Fi for a phone without your router.", rect{left, y + 32, right, y + 52},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 62

	y = w.settingsSection(hdc, left, y, right, "Security")
	modeSwitch := rect{right - 76, y + 3, right, y + 31}
	drawText(hdc, "Security mode", rect{left, y, modeSwitch.left - 12, y + 30}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, "settings:security", modeSwitch, state.SecurityMode)
	modeHint := "Off. A phone connects without asking."
	if state.SecurityMode {
		modeHint = "Ask for the PIN before a phone can connect."
	}
	drawText(hdc, modeHint, rect{left, y + 32, right, y + 52}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	y += 56
	if !state.SecurityMode && state.PinSet {
		// A saved PIN that is not being asked for is the most confusing state
		// in this pane, so it is said out loud instead of hiding in grey.
		drawText(hdc, "The PIN below is saved and will be asked for once this is on.",
			rect{left, y, right, y + 18}, w.fonts.small, inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		y += 26
	}

	pinLabel := "Access PIN"
	pinLabelWide := textWidth(hdc, pinLabel, w.fonts.body)
	drawText(hdc, pinLabel, rect{left, y, left + pinLabelWide + 4, y + 26}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	valueLeft := left + pinLabelWide + 20
	value := "Not set"
	if state.PinSet {
		value = "Six digits, set"
	}
	valueRight := right
	if !w.pinEditing {
		action := "Set PIN"
		if state.PinSet {
			action = "Change PIN"
		}
		wide := textWidth(hdc, action, w.fonts.smallBold)
		valueRight = right - wide - 18
		w.textButton(hdc, "settings:pin-edit", rect{valueRight + 18, y + 1, right, y + 25}, action)
	}
	drawText(hdc, value, rect{valueLeft, y, valueRight, y + 26}, w.fonts.body, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	// The right column answers the other question: who, and which keys.
	footerY := box.bottom - 8
	if twoColumns {
		y2 := top + 68
		// The PC name is the identity phones and other HandDrop PCs show in
		// their "send to" places. It never goes on mDNS or /health.
		y2 = w.settingsSection(hdc, second, y2, secondRight, "PC name")
		if nameEditing {
			saveWide := textWidth(hdc, "Save", w.fonts.bodyBold) + 28
			if saveWide < 66 {
				saveWide = 66
			}
			cancelWide := textWidth(hdc, "Cancel", w.fonts.bodyBold) + 28
			if cancelWide < 82 {
				cancelWide = 82
			}
			cancelBox := rect{secondRight - cancelWide, y2, secondRight, y2 + 28}
			saveBox := rect{cancelBox.left - 8 - saveWide, y2, cancelBox.left - 8, y2 + 28}
			field := rect{second, y2, saveBox.left - 10, y2 + 28}
			border := ruleStrong
			if nameInvalid {
				border = bad
			}
			panel(hdc, field, paper, border, 8)
			value := nameInput + "|"
			textColor := ink
			if nameInvalid {
				textColor = bad
			}
			shown := fitText(hdc, value, w.fonts.body, field.right-field.left-20)
			drawText(hdc, shown, rect{field.left + 10, field.top, field.right - 10, field.bottom}, w.fonts.body, textColor,
				dtSingleLine|dtVCenter|dtNoPrefix)
			w.button(hdc, "settings:name-save", saveBox, "Save", len([]rune(strings.TrimSpace(nameInput))) > 0)
			w.button(hdc, "settings:name-cancel", cancelBox, "Cancel", false)
			y2 += 34
		} else {
			name := state.PC
			if name == "" {
				name = "HandDrop"
			}
			changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 16
			if changeWide < 72 {
				changeWide = 72
			}
			drawText(hdc, fitText(hdc, name, w.fonts.body, secondRight-changeWide-14-second), rect{second, y2, secondRight - changeWide - 14, y2 + 26}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "settings:name-edit", rect{secondRight - changeWide, y2 + 1, secondRight, y2 + 25}, "Change")
			y2 += 30
		}
		drawText(hdc, "Shown only on phones and other HandDrop PCs.", rect{second, y2, secondRight, y2 + 20}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		y2 += 28
		y2 = w.settingsSection(hdc, second, y2, secondRight, "Phones")
		if len(state.Pairs) == 0 {
			drawText(hdc, "No phones remembered yet.", rect{second, y2, secondRight, y2 + 24}, w.fonts.body, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
			y2 += 30
		} else {
			// Two phones that both call themselves "iPhone" tell you nothing
			// about which one to forget, so a repeated name earns a stable tag
			// cut from its own id.
			counts := map[string]int{}
			for _, device := range state.Pairs {
				counts[device.Label]++
			}
			rows := len(state.Pairs)
			if !w.phonesOpen {
				room := footerY - 34 - y2 - 92
				maxRows := int(room / 34)
				if maxRows < 2 {
					maxRows = 2
				}
				if rows > maxRows {
					rows = maxRows
				}
			}
			// Forget sizes itself from its label, so "Dimenticare" fits as
			// comfortably as "Forget".
			forgetWide := textWidth(hdc, "Forget", w.fonts.smallBold) + 16
			if forgetWide < 72 {
				forgetWide = 72
			}
			for _, device := range state.Pairs[:rows] {
				label := device.Label
				if label == "" {
					label = "Phone"
				}
				if counts[device.Label] > 1 && len(device.ID) >= 4 {
					label += " · " + strings.ToUpper(device.ID[len(device.ID)-4:])
				}
				if when, err := time.Parse(time.RFC3339, device.LastSeen); err == nil {
					label += " · " + ago(when)
				}
				drawText(hdc, shortenMiddle(label, 34), rect{second, y2, secondRight - forgetWide - 8, y2 + 26}, w.fonts.body, ink,
					dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
				w.textButton(hdc, "pair:"+device.ID, rect{secondRight - forgetWide, y2 + 1, secondRight, y2 + 25}, "Forget")
				y2 += 34
			}
			if rows < len(state.Pairs) {
				more := fmt.Sprintf("and %d more", len(state.Pairs)-rows)
				drawText(hdc, more, rect{second, y2, secondRight, y2 + 24}, w.fonts.smallBold, accent,
					dtSingleLine|dtVCenter|dtNoPrefix)
				fill(hdc, rect{second, y2 + 22, second + textWidth(hdc, more, w.fonts.smallBold), y2 + 23}, accent)
				w.hit("settings:phones-more", rect{second, y2, secondRight, y2 + 24})
				y2 += 26
			} else if w.phonesOpen {
				drawText(hdc, "Show less", rect{second, y2, secondRight, y2 + 24}, w.fonts.smallBold, muted,
					dtSingleLine|dtVCenter|dtNoPrefix)
				fill(hdc, rect{second, y2 + 22, second + textWidth(hdc, "Show less", w.fonts.smallBold), y2 + 23}, muted)
				w.hit("settings:phones-less", rect{second, y2, secondRight, y2 + 24})
				y2 += 26
			}
		}
		// The shortcut editor steps aside while the whole list is on screen:
		// the list is what the click asked for.
		if w.phonesOpen {
			return
		}
		y2 += 18
		y2 = w.settingsSection(hdc, second, y2, secondRight, "Shortcuts")
		y2 = w.shortcutRow(hdc, second, y2, secondRight, "Send shortcut", state.Hotkey, "send")
		y2 = w.shortcutRow(hdc, second, y2, secondRight, "Receive shortcut", state.ReceiveHotkey, "receive")

		// The column closed well above the left one, which left a visible hole
		// under the shortcuts. This block is what people ask the window next:
		// the address to type on the phone and what has already arrived.
		y2 += 10
		y2 = w.settingsSection(hdc, second, y2, secondRight, "Session")
		address := strings.TrimPrefix(strings.TrimSuffix(state.Address, "/"), "http://")
		if address == "" {
			address = "Listening on this network"
		}
		drawText(hdc, "Address", rect{second, y2, second + 110, y2 + 24}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, shortenMiddle(address, 36), rect{second + 110, y2, secondRight, y2 + 24}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		y2 += 30
		received := "Nothing yet"
		if len(state.Received) > 0 {
			var total int64
			for _, file := range state.Received {
				total += file.Size
			}
			received = fmt.Sprintf("%d %s · %s", len(state.Received),
				plural(len(state.Received), "file", "files"), humanSize(total))
		}
		drawText(hdc, "Received", rect{second, y2, second + 110, y2 + 24}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, received, rect{second + 110, y2, secondRight, y2 + 24}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	// One footer line across the pair: a version belongs at the bottom, not
	// in a block of its own.
	version := "HandDrop " + state.Version
	versionWide := textWidth(hdc, version, w.fonts.small)
	drawText(hdc, version, rect{origin, footerY - 22, origin + versionWide + 2, footerY - 2},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	// The language sits beside the version: it is a preference, not a section,
	// and the button shows the language's own name so it needs no translation.
	language := uiLanguageName(state.Language)
	languageWide := textWidth(hdc, language, w.fonts.smallBold)
	w.textButton(hdc, "settings:language",
		rect{origin + versionWide + 18, footerY - 24, origin + versionWide + 26 + languageWide, footerY}, language)
	updWide := textWidth(hdc, "Check for updates", w.fonts.smallBold)
	logWide := textWidth(hdc, "Open log", w.fonts.smallBold)
	footerRight := origin + pair
	logLeft := footerRight - updWide - 26 - logWide
	w.textButton(hdc, "settings:log", rect{logLeft, footerY - 24, footerRight - updWide - 26, footerY}, "Open log")
	w.textButton(hdc, "settings:update", rect{footerRight - updWide, footerY - 24, footerRight, footerY}, "Check for updates")
}

// settingsSection opens one block of the settings column with a hairline
// instead of a card. It is tighter than section() because this pane stacks
// six of them above the footer.

func (w *Window) settingsSection(hdc uintptr, left, y, right int32, title string) int32 {
	drawText(hdc, title, rect{left, y, left + 260, y + 20}, w.fonts.smallBold, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	fill(hdc, rect{left, y + 22, right, y + 23}, rule)
	return y + 30
}

// shortcutRow is one editable shortcut: the keys, and the action that puts the
// row in record mode.

func (w *Window) shortcutRow(hdc uintptr, left, y, right int32, label, keys, which string) int32 {
	drawText(hdc, label, rect{left, y, left + 170, y + 24}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	// The action buttons size themselves from their label so a longer
	// translation never spills out of a fixed-width slot.
	changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 14
	if changeWide < 64 {
		changeWide = 64
	}
	cancelWide := textWidth(hdc, "Cancel", w.fonts.smallBold) + 18
	if cancelWide < 56 {
		cancelWide = 56
	}
	if w.recording == which {
		drawText(hdc, "PRESS KEYS…", rect{left + 170, y, right - cancelWide - 12, y + 24}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "shortcut:cancel", rect{right - cancelWide, y, right, y + 24}, "Cancel")
		return y + 30
	}
	keysWide := textWidth(hdc, keys, w.fonts.monoBold) + 20
	keysBox := rect{right - changeWide - 10 - keysWide, y + 2, right - changeWide - 10, y + 26}
	panel(hdc, keysBox, paper2, ruleStrong, 6)
	drawText(hdc, keys, rect{keysBox.left, keysBox.top, keysBox.right, keysBox.bottom}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "shortcut:"+which, rect{right - changeWide, y, right, y + 24}, "Change")
	return y + 30
}

// section is a settings section head: small tracked title, a numbered chip and
// a hairline under both. It sits inside the card, so the card owns the outer
// edge and the section only owns its row.

// button is the page's filled or ghost button: 9px corners, 44px tall.

func (r rect) centerX() int32 { return (r.left + r.right) / 2 }

// ghostCode is the square the decorative QR motif is drawn into.

// drawGhostQR is the placeholder code on the Receive pane: a quiet, patterned
// square that says "a QR will appear here" before any code exists. It is
// deterministic, so the frame proofs stay pixel-stable.

// panel fills a rounded rectangle and strokes it. This is the page's card and
// button shape.

func hotkeyKeys(hotkey string) []string {
	if hotkey == "" {
		return nil
	}
	parts := strings.Split(hotkey, "-")
	if len(parts) == 1 {
		parts = strings.Split(hotkey, "+")
	}
	return parts
}

// hotkeyCapsWidth measures a shortcut row so callers can place the keycaps
// beside a button or a heading without guessing.
func (w *Window) hotkeyCapsWidth(hdc uintptr, hotkey string) int32 {
	parts := hotkeyKeys(hotkey)
	if len(parts) == 0 {
		return 0
	}
	const pad int32 = 11
	const plusGap int32 = 6
	plusWide := textWidth(hdc, "+", w.fonts.small)
	total := int32(0)
	for i, part := range parts {
		if i > 0 {
			total += plusGap*2 + plusWide
		}
		total += textWidth(hdc, part, w.fonts.smallBold) + pad*2
	}
	return total
}

// drawHotkeyCaps paints the keycap chips for one shortcut and returns its
// drawn width.
func (w *Window) drawHotkeyCaps(hdc uintptr, hotkey string, left, top, height int32) int32 {
	parts := hotkeyKeys(hotkey)
	if len(parts) == 0 || height <= 0 {
		return 0
	}
	const pad int32 = 11
	const plusGap int32 = 6
	plusWide := textWidth(hdc, "+", w.fonts.small)
	x := left
	for i, part := range parts {
		if i > 0 {
			drawText(hdc, "+", rect{x + plusGap, top, x + plusGap + plusWide, top + height}, w.fonts.small, muted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			x += plusGap*2 + plusWide
		}
		wide := textWidth(hdc, part, w.fonts.smallBold) + pad*2
		cap := rect{x, top, x + wide, top + height}
		panel(hdc, cap, paper2, ruleStrong, 6)
		drawText(hdc, part, cap, w.fonts.smallBold, ink, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		x += wide
	}
	return x - left
}

func (w *Window) hotkeyLine(hdc uintptr, line rect, hotkey string) {
	if hotkey == "" {
		return
	}
	capsWide := w.hotkeyCapsWidth(hdc, hotkey)
	if capsWide <= 0 {
		return
	}
	const prefix = "Select in Explorer, then press"
	prefixWide := textWidth(hdc, prefix, w.fonts.small) + 2
	// The keys sit right after the sentence that introduces them. Pinned to the
	// far edge of the column they read as an unrelated badge in the corner.
	capsLeft := line.left + prefixWide + 12
	if capsLeft+capsWide > line.right {
		capsLeft = line.right - capsWide
	}
	if capsLeft < line.left {
		capsLeft = line.left
	}
	if capsLeft-line.left >= 24 {
		drawText(hdc, prefix, rect{line.left, line.top, capsLeft - 12, line.bottom}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	w.drawHotkeyCaps(hdc, hotkey, capsLeft, line.top+2, line.bottom-line.top-4)
}

// dashedBorder traces a rounded rectangle in even dashes. GDI's dash pens
// smear on the corners, so the outline is walked as short chords: it stays
// crisp at any zoom and costs one extra pass over the edge.
