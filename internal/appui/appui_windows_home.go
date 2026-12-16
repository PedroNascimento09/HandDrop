//go:build windows

package appui

// The Home pane: one friendly question and five destination cards. Every card
// is one situation (same Wi-Fi or not, phone or PC, send or receive), so the
// steps a person needs are already chosen before the next page opens.

const (
	homeMaxWidth  int32 = 1080
	homeHeroH     int32 = 84
	homeBlockGap  int32 = 8
	homeLabelH    int32 = 18
	homeLabelGap  int32 = 4
	homeCardH     int32 = 114
	homeCardsGap  int32 = 10
	homeWideH     int32 = 84
	homeGroupsGap int32 = 10
)

func (w *Window) homePane(hdc uintptr, box rect, send *drop, request *request, focus int, hotkey string) {
	total := box.right - box.left
	width := total
	if width > homeMaxWidth {
		width = homeMaxWidth
	}
	left := box.left + (total-width)/2
	right := left + width

	blockH := homeHeroH + homeBlockGap +
		homeLabelH + homeLabelGap + homeCardH + homeCardsGap + homeCardH +
		homeGroupsGap +
		homeLabelH + homeLabelGap + homeWideH
	top := box.top
	if room := box.bottom - box.top; room > blockH {
		top += (room - blockH) / 2
	}
	w.mark("home-block", blockH)

	fill(hdc, rect{left, top + 6, left + 22, top + 8}, accent)
	drawText(hdc, "START HERE", rect{left + 30, top, right, top + 16}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "What do you want to do?", rect{left, top + 12, right, top + 64}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Pick a card. HandDrop does the rest.", rect{left, top + 64, right, top + 84}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.homeShortcut(hdc, rect{left, top, right, top + homeHeroH}, right, hotkey)

	// An open code turns its card into a continue shortcut instead of promising
	// a fresh start: the card already reopens the live drop or request.
	phoneDesc := "Same Wi-Fi. Choose files, then show the code."
	receiveDesc := "Same Wi-Fi. Show a code, then pick files on the phone."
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
		"Send to your phone", phoneDesc, focus == 1)
	w.homeCard(hdc, rect{left + cardW + homeCardsGap, y, right, y + homeCardH}, "home:pc", "pc",
		"To another PC", "Same Wi-Fi. Pick the PC, then the files.", focus == 2)
	y += homeCardH + homeCardsGap
	w.homeCard(hdc, rect{left, y, left + cardW, y + homeCardH}, "home:link", "link",
		"PC on another Wi-Fi", "No shared Wi-Fi. Create or join a Beam link.", focus == 3)
	w.homeCard(hdc, rect{left + cardW + homeCardsGap, y, right, y + homeCardH}, "home:direct", "wifi",
		"Phone on another Wi-Fi", "No router? Make a private Wi-Fi for the phone.", focus == 4)
	y += homeCardH + homeGroupsGap
	w.homeGroup(hdc, left, right, y, "RECEIVE ON THIS PC")
	y += homeLabelH + homeLabelGap
	w.homeCard(hdc, rect{left, y, right, y + homeWideH}, "home:receive", "receive",
		"Receive from your phone", receiveDesc, focus == 5)
}

// homeCardID maps a keyboard focus slot back to the card's action.
func homeCardID(focus int) string {
	switch focus {
	case 1:
		return "home:phone"
	case 2:
		return "home:pc"
	case 3:
		return "home:link"
	case 4:
		return "home:direct"
	case 5:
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
	if w.pane != paneHome || w.tutorialOpen || w.updatePrompt || w.hotspotPrompt || w.pinEditing || w.nameEditing || w.recording != "" {
		w.mu.Unlock()
		return false
	}
	focus := w.homeFocus
	const cards = 5
	switch vk {
	case vkTab:
		if focus == 0 {
			if shift {
				focus = cards
			} else {
				focus = 1
			}
		} else if shift {
			focus = (focus+cards-2)%cards + 1
		} else {
			focus = focus%cards + 1
		}
	case vkRight, vkDown:
		if focus == 0 {
			focus = 1
		} else {
			focus = focus%cards + 1
		}
	case vkLeft, vkUp:
		if focus == 0 {
			focus = cards
		} else {
			focus = (focus+cards-2)%cards + 1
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

// homeShortcut puts the quickest way to start a hand-off beside the hero
// heading, with real keycaps instead of a toast over the cards. It stays out
// of the way when the window is too narrow for the heading and the hint.
func (w *Window) homeShortcut(hdc uintptr, hero rect, right int32, hotkey string) {
	if hotkey == "" {
		return
	}
	capsWide := w.hotkeyCapsWidth(hdc, hotkey)
	if capsWide <= 0 {
		return
	}
	const prefix = "Pick files with"
	const caption = "Scan the code with your phone."
	prefixWide := textWidth(hdc, prefix, w.fonts.small) + 2
	captionWide := textWidth(hdc, caption, w.fonts.small) + 2
	lineWide := prefixWide + 10 + capsWide
	blockWide := lineWide
	if captionWide > blockWide {
		blockWide = captionWide
	}
	headingWide := textWidth(hdc, "What do you want to do?", w.fonts.display)
	if blockWide > 420 || hero.left+headingWide+36 > right-blockWide {
		return
	}
	lineTop := hero.top + 33
	lineLeft := right - lineWide
	drawText(hdc, prefix, rect{lineLeft, lineTop, lineLeft + prefixWide, lineTop + 24}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.drawHotkeyCaps(hdc, hotkey, lineLeft+prefixWide+10, lineTop, 24)
	drawText(hdc, caption, rect{right - captionWide, lineTop + 28, right, lineTop + 46}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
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

	const tileSide int32 = 44
	tile := rect{box.left + 16, box.centerY() - tileSide/2, box.left + 16 + tileSide, box.centerY() + tileSide/2}
	panel(hdc, tile, accentWash, accentWash, 11)
	drawHomeIcon(hdc, tile, icon)

	arrowX, arrowY := box.right-28, box.centerY()
	if hovered {
		circle(hdc, arrowX, arrowY, 13, accent)
		drawArrow(hdc, arrowX, arrowY, paper2, accent)
	} else {
		circle(hdc, arrowX, arrowY, 13, accentWash)
		drawArrow(hdc, arrowX, arrowY, accent, accentWash)
	}

	textL := tile.right + 14
	textR := box.right - 50
	drawText(hdc, fitText(hdc, title, w.fonts.homeTitle, textR-textL), rect{textL, box.top + 12, textR, box.top + 41}, w.fonts.homeTitle, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, desc, rect{textL, box.top + 43, textR, box.bottom - 9}, w.fonts.homeBody, inkSoft,
		dtWordBreak|dtNoPrefix)
	w.hit(id, box)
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
