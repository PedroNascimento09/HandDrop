//go:build windows

package appui

// The Home pane: one friendly question and three cards. Each card is one click
// into the flow it names, so a person who has never seen HandDrop chooses a
// destination instead of decoding a tab.

const (
	homeMaxWidth  int32 = 1080
	homeHeroH     int32 = 96
	homeBlockGap  int32 = 26
	homeLabelH    int32 = 20
	homeLabelGap  int32 = 10
	homeCardH     int32 = 128
	homeCardsGap  int32 = 18
	homeGroupsGap int32 = 24
)

func (w *Window) homePane(hdc uintptr, box rect, send *drop, request *request, focus int) {
	total := box.right - box.left
	width := total
	if width > homeMaxWidth {
		width = homeMaxWidth
	}
	left := box.left + (total-width)/2
	right := left + width

	blockH := homeHeroH + homeBlockGap +
		homeLabelH + homeLabelGap + homeCardH +
		homeGroupsGap +
		homeLabelH + homeLabelGap + homeCardH
	top := box.top
	if room := box.bottom - box.top; room > blockH {
		top += (room - blockH) / 2
	}
	w.mark("home-block", blockH)

	fill(hdc, rect{left, top + 6, left + 22, top + 8}, accent)
	drawText(hdc, "START HERE", rect{left + 30, top, right, top + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "What do you want to do?", rect{left, top + 22, right, top + 68}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Pick a card. HandDrop does the rest.", rect{left, top + 74, right, top + 96}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// An open code turns its card into a continue shortcut instead of promising
	// a fresh start: the card already reopens the live drop or request.
	phoneDesc := "Choose files, then scan the code with your phone."
	receiveDesc := "Show a code, scan it, and pick files on your phone."
	if send != nil && send.id != "" {
		phoneDesc = "Code ready. Continue where you left off."
	}
	if request != nil && request.id != "" {
		receiveDesc = "Code ready. Continue where you left off."
		if len(request.files) > 0 {
			receiveDesc = "Files are waiting. Continue where you left off."
		}
	}

	y := top + homeHeroH + homeBlockGap
	w.homeGroup(hdc, left, right, y, "SEND FROM THIS PC")
	y += homeLabelH + homeLabelGap
	cardW := (width - homeCardsGap) / 2
	w.homeCard(hdc, rect{left, y, left + cardW, y + homeCardH}, "home:phone", "phone",
		"To your phone", phoneDesc, focus == 1)
	w.homeCard(hdc, rect{left + cardW + homeCardsGap, y, right, y + homeCardH}, "home:pc", "pc",
		"To another PC", "Choose files, then click that PC.", focus == 2)
	y += homeCardH + homeGroupsGap
	w.homeGroup(hdc, left, right, y, "RECEIVE ON THIS PC")
	y += homeLabelH + homeLabelGap
	w.homeCard(hdc, rect{left, y, right, y + homeCardH}, "home:receive", "receive",
		"From your phone", receiveDesc, focus == 3)
}

// homeCardID maps a keyboard focus slot back to the card's action.
func homeCardID(focus int) string {
	switch focus {
	case 1:
		return "home:phone"
	case 2:
		return "home:pc"
	case 3:
		return "home:receive"
	}
	return ""
}

// homeKey is the keyboard face of the Home cards: Tab and the arrows move a
// visible focus across the cards, Enter or Space opens the focused one, and
// Escape drops the focus. It only owns keys while Home is the visible pane
// with no modal over it.
func (w *Window) homeKey(vk uint32) bool {
	if vk == vkTab {
		_, _, shift, _ := modifierKeys()
		return w.homeKeyWith(vk, shift)
	}
	return w.homeKeyWith(vk, false)
}

func (w *Window) homeKeyWith(vk uint32, shift bool) bool {
	w.mu.Lock()
	if w.pane != paneHome || w.tutorialOpen || w.updatePrompt || w.hotspotPrompt || w.pinEditing || w.recording != "" {
		w.mu.Unlock()
		return false
	}
	focus := w.homeFocus
	switch vk {
	case vkTab:
		if focus == 0 {
			if shift {
				focus = 3
			} else {
				focus = 1
			}
		} else if shift {
			focus = (focus+1)%3 + 1
		} else {
			focus = focus%3 + 1
		}
	case vkRight, vkDown:
		if focus == 0 {
			focus = 1
		} else {
			focus = focus%3 + 1
		}
	case vkLeft, vkUp:
		if focus == 0 {
			focus = 3
		} else {
			focus = (focus+1)%3 + 1
		}
	case vkReturn, vkSpace:
		id := homeCardID(focus)
		w.mu.Unlock()
		if id == "" {
			return false
		}
		w.run(id)
		return true
	case vkEscape:
		if focus == 0 {
			w.mu.Unlock()
			return false
		}
		focus = 0
	default:
		w.mu.Unlock()
		return false
	}
	w.homeFocus = focus
	w.mu.Unlock()
	w.repaint()
	return true
}

// homeGroup labels one side of the page: a tracked accent caption with a
// hairline that carries it across the column like a section rule in print.
func (w *Window) homeGroup(hdc uintptr, left, right, y int32, label string) {
	wide := textWidth(hdc, label, w.fonts.smallBold) + 1
	drawText(hdc, label, rect{left, y, left + wide, y + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	if lineLeft := left + wide + 14; right-lineLeft > 24 {
		fill(hdc, rect{lineLeft, y + 9, right, y + 10}, rule)
	}
}

// homeCard is one destination. The whole sheet is the button: an icon tile
// says what it is about, two lines of type say what will happen and the arrow
// promises the next screen.
func (w *Window) homeCard(hdc uintptr, box rect, id, icon, title, desc string, focused bool) {
	background, border := paper2, rule
	hovered := w.hover == id
	if hovered {
		background, border = paper3, accent
	}
	if focused {
		border = accent
	}
	raisedPanel(hdc, box, background, border, cardRadius)
	if focused {
		// The keyboard focus ring sits just outside the sheet, so it reads as
		// a ring around the card rather than a second border on it.
		stroke(hdc, rect{box.left - 3, box.top - 3, box.right + 3, box.bottom + 3}, accent, 2, 0, cardRadius+3)
	}

	const tileSide int32 = 56
	tile := rect{box.left + 20, box.centerY() - tileSide/2, box.left + 20 + tileSide, box.centerY() + tileSide/2}
	panel(hdc, tile, accentWash, accentWash, 14)
	drawHomeIcon(hdc, tile, icon)

	arrowX, arrowY := box.right-34, box.centerY()
	if hovered {
		circle(hdc, arrowX, arrowY, 15, accent)
		drawArrow(hdc, arrowX, arrowY, paper2)
	} else {
		circle(hdc, arrowX, arrowY, 15, accentWash)
		drawArrow(hdc, arrowX, arrowY, accent)
	}

	textL := tile.right + 16
	textR := box.right - 63
	drawText(hdc, title, rect{textL, box.top + 22, textR, box.top + 46}, w.fonts.mid, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, desc, rect{textL, box.top + 50, textR, box.top + 110}, w.fonts.body, inkSoft,
		dtWordBreak|dtNoPrefix)
	w.hit(id, box)
}

// drawHomeIcon draws the destination pictogram in the stroke and accent of the
// rest of the window. Every shape is vector, so the icons follow the display
// scale and the dark room without a single bitmap.
func drawHomeIcon(hdc uintptr, tile rect, icon string) {
	cx, cy := tile.centerX(), tile.centerY()
	thick := max32(1, devicePixels(2, gdiZoom))
	switch icon {
	case "phone":
		ringBox(hdc, rect{cx + 1, cy - 14, cx + 17, cy + 14}, 5, 2, accent, accentWash)
		inkLine(hdc, cx+6, cy+10, cx+12, cy+10, accent, thick)
		drawArrow(hdc, cx-8, cy, accent)
	case "pc":
		ringBox(hdc, rect{cx + 2, cy - 14, cx + 18, cy + 4}, 3, 2, accent, accentWash)
		inkLine(hdc, cx+10, cy+4, cx+10, cy+10, accent, thick)
		inkLine(hdc, cx+4, cy+10, cx+16, cy+10, accent, thick)
		drawArrow(hdc, cx-9, cy-5, accent)
	case "receive":
		ringBox(hdc, rect{cx - 17, cy - 14, cx - 1, cy + 14}, 5, 2, accent, accentWash)
		inkLine(hdc, cx-12, cy+10, cx-6, cy+10, accent, thick)
		drawArrow(hdc, cx+8, cy, accent)
	}
}

// inkLine strokes one straight line in design units.
func inkLine(hdc uintptr, x1, y1, x2, y2 int32, color uintptr, width int32) {
	pen := penFor(color, width)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	procMoveToEx.Call(hdc, uintptr(devicePixels(x1, gdiZoom)), uintptr(devicePixels(y1, gdiZoom)), 0)
	procLineTo.Call(hdc, uintptr(devicePixels(x2, gdiZoom)), uintptr(devicePixels(y2, gdiZoom)))
	procSelectObject.Call(hdc, previous)
}

// ringBox is an antialiased outlined rounded box: the accent sheet with the
// tile's own wash set back inside it, so the outline has a real thickness and
// the corners stay smooth at every scale.
func ringBox(hdc uintptr, box rect, radius, thickness int32, color, inner uintptr) {
	panel(hdc, box, color, color, radius)
	inside := rect{box.left + thickness, box.top + thickness, box.right - thickness, box.bottom - thickness}
	innerRadius := radius - thickness
	if innerRadius < 0 {
		innerRadius = 0
	}
	panel(hdc, inside, inner, inner, innerRadius)
}

// drawArrow is the small right arrow used by the cards and icons.
func drawArrow(hdc uintptr, cx, cy int32, color uintptr) {
	thick := max32(1, devicePixels(2, gdiZoom))
	inkLine(hdc, cx-7, cy, cx+7, cy, color, thick)
	inkLine(hdc, cx+1, cy-5, cx+7, cy, color, thick)
	inkLine(hdc, cx+1, cy+5, cx+7, cy, color, thick)
}

// openSendFromHome is the Send card: switch to the Send pane and open the file
// picker at once, unless a batch is already waiting there. Cancelling the
// dialog still leaves the person on the Send pane with the drop sheet.
func (w *Window) openSendFromHome() {
	w.run("tab:send")
	w.mu.Lock()
	needsPicker := w.send == nil
	w.mu.Unlock()
	if needsPicker {
		w.chooseFiles()
	}
}

// openReceiveFromHome is the Receive card: switch to the Receive pane and make
// the code at once, unless one is already open.
func (w *Window) openReceiveFromHome() {
	w.run("tab:receive")
	w.mu.Lock()
	needsCode := w.receive == nil
	w.mu.Unlock()
	if needsCode {
		w.startReceive()
	}
}
