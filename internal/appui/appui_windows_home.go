//go:build windows

package appui

// The Home pane: one quiet question and five destinations. The cards are the
// page; there are no section captions or hero badges to read before them.

const (
	homeMaxWidth  int32 = 980
	homeHeroH     int32 = 64
	homeCardsGap  int32 = 12
	homeCardH     int32 = 114
	homeGroupsGap int32 = 22
	homeWideH     int32 = 96
)

func (w *Window) homePane(hdc uintptr, box rect, send *drop, request *request, focus int, hotkey string) {
	total := box.right - box.left
	width := total
	if width > homeMaxWidth {
		width = homeMaxWidth
	}
	left := box.left + (total-width)/2
	right := left + width

	blockH := homeHeroH + homeGroupsGap +
		homeCardH + homeCardsGap + homeCardH +
		homeGroupsGap + homeWideH
	top := box.top
	if room := box.bottom - box.top; room > blockH {
		top += (room - blockH) / 2
	}
	w.mark("home-block", blockH)

	drawText(hdc, "What do you want to do?", rect{left, top, right, top + 46}, w.fonts.display, ink,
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

	y := top + homeHeroH + homeGroupsGap
	cardW := (width - homeCardsGap) / 2
	w.homeCard(hdc, rect{left, y, left + cardW, y + homeCardH}, "home:phone", "phone",
		"Send to your phone", phoneDesc, focus == 1)
	w.homeCard(hdc, rect{left + cardW + homeCardsGap, y, right, y + homeCardH}, "home:pc", "pc",
		"To another PC", "Same Wi-Fi. Pick the PC, then the files.", focus == 2)
	y += homeCardH + homeCardsGap
	w.homeCard(hdc, rect{left, y, left + cardW, y + homeCardH}, "home:direct", "wifi",
		"Phone on another Wi-Fi", "No router? Make a private Wi-Fi for the phone.", focus == 3)
	w.homeCard(hdc, rect{left + cardW + homeCardsGap, y, right, y + homeCardH}, "home:link", "link",
		"PC on another Wi-Fi", "No shared Wi-Fi. Create or join a Beam link.", focus == 4)
	y += homeCardH + homeGroupsGap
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
		return "home:direct"
	case 4:
		return "home:link"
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

// homeShortcut keeps the quickest way to start a hand-off beside the heading,
// as quiet text with small keycaps. It tucks away when the window is too
// narrow for both.
func (w *Window) homeShortcut(hdc uintptr, hero rect, right int32, hotkey string) {
	if hotkey == "" {
		return
	}
	capsWide := w.hotkeyCapsWidth(hdc, hotkey)
	if capsWide <= 0 {
		return
	}
	const prefix = "Select in Explorer, then press"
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
	top := hero.centerY() - 20
	lineTop := top
	lineLeft := right - lineWide
	drawText(hdc, prefix, rect{lineLeft, lineTop, lineLeft + prefixWide, lineTop + 22}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.drawHotkeyCaps(hdc, hotkey, lineLeft+prefixWide+10, lineTop, 22)
	drawText(hdc, caption, rect{right - captionWide, lineTop + 26, right, lineTop + 42}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// homeCard is one destination. The whole card is the button: a quiet line icon,
// a title and one sentence, with a small arrow that wakes on hover. There is no
// raised shadow, no icon tile and no second border.
func (w *Window) homeCard(hdc uintptr, box rect, id, icon, title, desc string, focused bool) {
	background, border := paper2, rule
	hovered := w.hover == id
	if hovered {
		background, border = paper3, ruleStrong
	}
	if focused {
		border = accent
	}
	panel(hdc, box, background, border, cardRadius)
	if focused {
		stroke(hdc, rect{box.left - 3, box.top - 3, box.right + 3, box.bottom + 3}, accent, 2, 0, cardRadius+3)
	}

	const iconSide int32 = 28
	iconBox := rect{box.left + 24, box.centerY() - iconSide/2, box.left + 24 + iconSide, box.centerY() + iconSide/2}
	iconColor := inkSoft
	if hovered || focused {
		iconColor = accent
	}
	drawHomeIcon(hdc, iconBox, icon, iconColor, background)

	arrowColor := muted
	if hovered || focused {
		arrowColor = accent
	}
	drawArrow(hdc, box.right-30, box.centerY(), arrowColor, background)

	textL := iconBox.right + 18
	textR := box.right - 54
	drawText(hdc, fitText(hdc, title, w.fonts.homeTitle, textR-textL), rect{textL, box.top + 18, textR, box.top + 45}, w.fonts.homeTitle, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, desc, rect{textL, box.top + 46, textR, box.bottom - 8}, w.fonts.homeBody, muted,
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
