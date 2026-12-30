//go:build windows

package appui

import (
	"fmt"
	"strings"
	"time"
)

// The Settings page follows the shape of a desktop settings app: a category
// sidebar on the left, and one column of grouped cards on the right under the
// big title of the category in view. Every row keeps the same rhythm, a
// hairline separates neighbours inside a card, and the footer stays pinned
// under the viewport, so a long translation or a short window scrolls the page
// instead of stacking rows on top of each other. Clicking a category in the
// sidebar brings its card to the top of the viewport.

const (
	settingsRowH       int32 = 44 // label + one-line hint
	settingsPinRowH    int32 = 36 // single line: label, value, action
	settingsNoteH      int32 = 26 // one-line note between rows
	settingsNameRowH   int32 = 54 // value line + hint
	settingsLineH      int32 = 32 // label + value on one line
	settingsPhoneRowH  int32 = 54 // name row + folder line
	settingsShortcutH  int32 = 40
	settingsCardTop    int32 = 6  // breathing room above the first row
	settingsCardFoot   int32 = 6  // breathing room under the last row
	settingsCardGap    int32 = 12 // space between cards
	settingsCardPad    int32 = 18 // horizontal padding inside a card
	settingsScrollStep int32 = 72
	settingsHeaderH    int32 = 48 // big title above the viewport
)

// settingsSection is one entry of the category sidebar. The order is the
// order of the cards on the page and of the keyboard tab walk.
type settingsSection struct {
	key, title string
	icon       chromeMark
}

func settingsSections() []settingsSection {
	return []settingsSection{
		{"transfers", "Transfers", transferMark()},
		{"security", "Security", lockMark()},
		{"this-pc", "This PC", screenMark()},
		{"phones", "Phones", phoneMark()},
		{"app", "App", slidersMark()},
		{"shortcuts", "Shortcuts", keyboardMark()},
	}
}

// settingsVisible reports whether a row fits wholly inside the scroll
// viewport. Rows that only half fit are skipped, so no label is ever cut in
// half by the viewport edge.
func settingsVisible(view rect, top, bottom int32) bool {
	return top >= view.top && bottom <= view.bottom
}

// settingsRuleAt is the hairline between two rows of a card, inset to the
// card's text margin so the edge stays quiet.
func settingsRuleAt(hdc uintptr, left, right, y int32) {
	fill(hdc, rect{left, y, right, y + 1}, rule)
}

// settingsCardVisible keeps a card from showing an empty top when its first
// row does not fit the viewport yet: it paints once that row fits, or as soon
// as the card has scrolled past the top edge.
func settingsCardVisible(view rect, card rect, firstRowH int32) bool {
	top := card.top + settingsCardTop
	if top >= view.bottom {
		return false
	}
	return card.top < view.top || settingsVisible(view, top, top+firstRowH)
}

// settingsSwitchRow is one label, its switch on the right and a quiet hint
// under the label. The caller guarantees the row is inside the viewport.
func (w *Window) settingsSwitchRow(hdc uintptr, x, y, width int32, label, hint, id string, on bool) {
	right := x + width
	sw := rect{right - 46, y + 9, right, y + 37}
	drawText(hdc, label, rect{x, y + 5, sw.left - 12, y + 25}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.switchButton(hdc, id, sw, on)
	drawText(hdc, hint, rect{x, y + 24, sw.left - 12, y + 42}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// settingsActionRow is a single-line row with a label, a muted value and an
// underlined action on the right, used by Access PIN.
func (w *Window) settingsActionRow(hdc uintptr, x, y, width int32, label, value, action, id string, showAction bool) {
	right := x + width
	labelWide := textWidth(hdc, label, w.fonts.body) + 8
	drawText(hdc, label, rect{x, y + 8, x + labelWide, y + 28}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	valueLeft := x + labelWide + 10
	valueRight := right
	if showAction {
		actionWide := textWidth(hdc, action, w.fonts.smallBold) + 8
		btn := rect{right - actionWide, y + 6, right, y + 30}
		w.textButton(hdc, id, btn, action)
		valueRight = btn.left - 10
	}
	if valueLeft < valueRight {
		drawText(hdc, value, rect{valueLeft, y + 8, valueRight, y + 28}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
}

// settingsPane draws the Settings page. The viewport is clipped with a GDI
// region and every row checks the viewport before it draws, so the audit and
// the hit testing see exactly the rows the person can see. The sidebar and the
// big title stay outside the clip: they are the page's map, not its content.
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pause pauseState, nameEditing bool, nameInput string, nameInvalid bool) {
	total := box.right - box.left
	colWidth := settingsColumnWidth(total)
	avail := total - settingsSidebarW - settingsGutter - settingsScrollPad
	if avail < 0 {
		avail = 0
	}
	origin := box.left + settingsSidebarW + settingsGutter + (avail-colWidth)/2
	w.mark("settings-column", colWidth)

	footerY := box.bottom - 8
	view := rect{origin, box.top + settingsHeaderH, origin + colWidth, box.bottom - 34}

	// Measure every card before drawing so the scroll range, the sidebar jump
	// and the active category are exact.
	pinNote := !state.SecurityMode && state.PinSet
	transfersH := settingsCardTop + 4*settingsRowH + settingsCardFoot
	securityH := settingsCardTop + 2*settingsRowH + settingsPinRowH + settingsCardFoot
	if pinNote {
		securityH += settingsNoteH
	}
	thisPCH := settingsCardTop + settingsNameRowH + settingsRowH + 2*settingsLineH + settingsCardFoot
	appH := settingsCardTop + 5*settingsRowH + settingsCardFoot
	phoneRows := len(state.Pairs)
	collapsed := !w.phonesOpen && phoneRows > 3
	if collapsed {
		phoneRows = 3
	}
	phonesContent := int32(28)
	if phoneRows > 0 {
		phonesContent = int32(phoneRows) * settingsPhoneRowH
	}
	if len(state.Pairs) > 3 {
		phonesContent += 26
	}
	phonesH := settingsCardTop + phonesContent + settingsCardFoot
	shortcutsH := settingsCardTop + 2*settingsShortcutH + settingsCardFoot

	sections := settingsSections()
	heights := []int32{transfersH, securityH, thisPCH, phonesH, appH, shortcutsH}
	tops := make([]int32, len(sections))
	contentH := int32(0)
	for i, h := range heights {
		if i > 0 {
			contentH += settingsCardGap
		}
		tops[i] = contentH
		contentH += h
	}
	topOf := make(map[string]int32, len(sections))
	for i, section := range sections {
		topOf[section.key] = tops[i]
	}
	viewH := view.bottom - view.top
	// Room under the last card so the final category can still reach the top
	// of the viewport when the sidebar asks for it.
	if tail := viewH - shortcutsH; tail > 0 {
		contentH += tail
	}
	maxScroll := contentH - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := int32(w.settingsScroll)
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}
	w.settingsScroll = int(scroll)
	w.settingsMax = int(maxScroll)
	nav := make(map[string]int, len(sections))
	for i, section := range sections {
		offset := tops[i]
		if offset > maxScroll {
			offset = maxScroll
		}
		nav[section.key] = int(offset)
	}
	w.settingsNav = nav
	w.mark("settings-scroll", scroll)
	w.mark("settings-content", contentH)

	active := sections[0].key
	activeTitle := sections[0].title
	for i, section := range sections {
		if tops[i] <= scroll+24 {
			active, activeTitle = section.key, section.title
		}
	}

	// ---- Sidebar -----------------------------------------------------------
	side := rect{box.left, box.top, box.left + settingsSidebarW, view.bottom}
	panel(hdc, side, paper2, rule, 16)
	drawMark(hdc, side.left+31, side.top+28, chromeDiscRadius, accent, true, paper, dropMark(), paper2)
	drawText(hdc, "HandDrop", rect{side.left + 54, side.top + 13, side.right - 12, side.top + 31},
		w.fonts.bodyBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, "Settings", rect{side.left + 54, side.top + 30, side.right - 12, side.top + 46},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	fill(hdc, rect{side.left + 12, side.top + 58, side.right - 12, side.top + 59}, rule)
	itemY := side.top + 68
	for _, section := range sections {
		item := rect{side.left + 8, itemY, side.right - 8, itemY + 36}
		on := section.key == active
		switch {
		case on:
			panel(hdc, item, accentWash, accentWash, 9)
		case w.hover == "settings-nav:"+section.key:
			panel(hdc, item, paper3, paper3, 9)
		}
		disc, color := paper3, inkSoft
		if on {
			disc, color = accent, paper
		}
		drawMark(hdc, item.left+22, item.centerY(), 11, disc, true, color, section.icon, paper2)
		labelColor, font := ink, w.fonts.body
		if on {
			labelColor, font = accent, w.fonts.bodyBold
		}
		drawText(hdc, section.title, rect{item.left + 42, item.top, item.right - 6, item.bottom}, font, labelColor,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.hit("settings-nav:"+section.key, item)
		itemY += 38
	}

	// ---- Big title of the category in view ---------------------------------
	drawText(hdc, activeTitle, rect{origin, box.top + 2, origin + colWidth, box.top + settingsHeaderH - 4},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	contentTop := view.top - scroll
	saved := clipBox(hdc, view)
	left, right := origin, origin+colWidth
	padL, padR := left+settingsCardPad, right-settingsCardPad
	innerW := padR - padL

	// ---- Transfers ---------------------------------------------------------
	top := contentTop + topOf["transfers"]
	card := rect{left, top, right, top + transfersH}
	if settingsCardVisible(view, card, settingsRowH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY := top + settingsCardTop

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		folderAction := "Choose folder"
		actionWide := textWidth(hdc, folderAction, w.fonts.smallBold) + 8
		btn := rect{padR - actionWide, rowY + 5, padR, rowY + 29}
		drawText(hdc, "Saving to", rect{padL, rowY + 6, btn.left - 12, rowY + 26}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "settings:folder", btn, folderAction)
		drawText(hdc, shortenMiddle(state.ReceiveFolder, 56), rect{padL, rowY + 25, padR, rowY + 43},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "One ZIP file", "Bundle a batch into one archive.",
			"settings:zip", state.ReceiveZip)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Auto-save", "Save each phone batch straight to the folder.",
			"settings:autosave", state.AutoSave)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Pause transfers", pauseSettingHint(pause),
			"settings:pause", state.Paused)
	}

	// ---- Security ----------------------------------------------------------
	top = contentTop + topOf["security"]
	card = rect{left, top, right, top + securityH}
	if settingsCardVisible(view, card, settingsRowH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY = top + settingsCardTop

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		modeHint := "Off. A phone connects without asking."
		if state.SecurityMode {
			modeHint = "Ask for the PIN before a phone can connect."
		}
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Security mode", modeHint, "settings:security", state.SecurityMode)
	}
	rowY += settingsRowH

	if pinNote {
		settingsRuleAt(hdc, padL, padR, rowY)
		if settingsVisible(view, rowY, rowY+settingsNoteH) {
			drawText(hdc, "The PIN below is saved and will be asked for once this is on.",
				rect{padL, rowY + 4, padR, rowY + 24}, w.fonts.small, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
		rowY += settingsNoteH
	}

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsPinRowH) {
		value := "Not set"
		if state.PinSet {
			value = "Six digits, set"
		}
		action := "Set PIN"
		if state.PinSet {
			action = "Change PIN"
		}
		w.settingsActionRow(hdc, padL, rowY, innerW, "Access PIN", value, action, "settings:pin-edit", !w.pinEditing)
	}
	rowY += settingsPinRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		httpsHint := "Takes effect after restart."
		if state.HTTPS == state.HTTPSActive {
			if state.HTTPS {
				httpsHint = "Served over HTTPS with a local certificate."
			} else {
				httpsHint = "Plain HTTP on your local network."
			}
		}
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "HTTPS", httpsHint, "settings:https", state.HTTPS)
	}

	// ---- This PC -----------------------------------------------------------
	top = contentTop + topOf["this-pc"]
	card = rect{left, top, right, top + thisPCH}
	if settingsCardVisible(view, card, settingsNameRowH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY = top + settingsCardTop

	if settingsVisible(view, rowY, rowY+settingsNameRowH) {
		if nameEditing {
			saveWide := textWidth(hdc, "Save", w.fonts.bodyBold) + 28
			if saveWide < 66 {
				saveWide = 66
			}
			cancelWide := textWidth(hdc, "Cancel", w.fonts.bodyBold) + 28
			if cancelWide < 82 {
				cancelWide = 82
			}
			cancelBox := rect{padR - cancelWide, rowY + 8, padR, rowY + 36}
			saveBox := rect{cancelBox.left - 8 - saveWide, rowY + 8, cancelBox.left - 8, rowY + 36}
			field := rect{padL, rowY + 8, saveBox.left - 10, rowY + 36}
			border := ruleStrong
			if nameInvalid {
				border = bad
			}
			panel(hdc, field, paper, border, 8)
			textColor := ink
			if nameInvalid {
				textColor = bad
			}
			shown := fitText(hdc, nameInput+"|", w.fonts.body, field.right-field.left-20)
			drawText(hdc, shown, rect{field.left + 10, field.top, field.right - 10, field.bottom}, w.fonts.body, textColor,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.button(hdc, "settings:name-save", saveBox, "Save", len([]rune(strings.TrimSpace(nameInput))) > 0)
			w.button(hdc, "settings:name-cancel", cancelBox, "Cancel", false)
		} else {
			name := state.PC
			if name == "" {
				name = "HandDrop"
			}
			changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 16
			if changeWide < 72 {
				changeWide = 72
			}
			drawText(hdc, fitText(hdc, name, w.fonts.body, padR-changeWide-14-padL),
				rect{padL, rowY + 8, padR - changeWide - 14, rowY + 34}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "settings:name-edit", rect{padR - changeWide, rowY + 9, padR, rowY + 33}, "Change")
		}
		drawText(hdc, "Shown only on phones and other HandDrop PCs.", rect{padL, rowY + 34, padR, rowY + 52},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsNameRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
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
		actionWide := textWidth(hdc, directAction, w.fonts.smallBold) + 8
		btn := rect{padR - actionWide, rowY + 5, padR, rowY + 29}
		labelWide := textWidth(hdc, "Direct link", w.fonts.body) + 8
		drawText(hdc, "Direct link", rect{padL, rowY + 6, padL + labelWide, rowY + 26}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "hotspot:open", btn, directAction)
		stateLeft := padL + labelWide + 10
		if stateLeft < btn.left-10 {
			drawText(hdc, shortenMiddle(directState, 40), rect{stateLeft, rowY + 6, btn.left - 10, rowY + 26},
				w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
		drawText(hdc, "A private Wi-Fi for a phone without your router.", rect{padL, rowY + 25, padR, rowY + 43},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsLineH) {
		address := strings.TrimPrefix(strings.TrimSuffix(state.Address, "/"), "http://")
		if address == "" {
			address = "Listening on this network"
		}
		labelWide := textWidth(hdc, "Address", w.fonts.body) + 12
		drawText(hdc, "Address", rect{padL, rowY + 4, padL + labelWide, rowY + 28}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, shortenMiddle(address, 36), rect{padL + labelWide, rowY + 4, padR, rowY + 28}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsLineH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsLineH) {
		received := "Nothing yet"
		if len(state.Received) > 0 {
			var total int64
			for _, file := range state.Received {
				total += file.Size
			}
			received = fmt.Sprintf("%d %s · %s", len(state.Received),
				plural(len(state.Received), "file", "files"), humanSize(total))
		}
		labelWide := textWidth(hdc, "Received", w.fonts.body) + 12
		drawText(hdc, "Received", rect{padL, rowY + 4, padL + labelWide, rowY + 28}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, received, rect{padL + labelWide, rowY + 4, padR, rowY + 28}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	// ---- App ---------------------------------------------------------------
	top = contentTop + topOf["app"]
	card = rect{left, top, right, top + appH}
	if settingsCardVisible(view, card, settingsRowH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY = top + settingsCardTop
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Update checks", "Ask GitHub for new versions in the background.",
			"settings:updates", state.CheckUpdates)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Start with Windows", "Open HandDrop when you sign in.",
			"settings:startup", state.StartWithWindows)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Close to the tray", "Stay in the notification area when you close this window.",
			"settings:tray", state.CloseToTray)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, innerW, "Explorer right-click menu", "Add Send to phone via HandDrop to the file right-click menu.",
			"settings:menu", state.ContextMenu)
	}
	rowY += settingsRowH

	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		copyAction := "Copy"
		actionWide := textWidth(hdc, copyAction, w.fonts.smallBold) + 8
		if actionWide < 56 {
			actionWide = 56
		}
		btn := rect{padR - actionWide, rowY + 5, padR, rowY + 29}
		drawText(hdc, "Copy diagnostics", rect{padL, rowY + 6, btn.left - 12, rowY + 26}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "settings:diagnostics", btn, copyAction)
		drawText(hdc, "Version, settings and connection health. No files or paths.",
			rect{padL, rowY + 25, padR, rowY + 43}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	// ---- Phones ------------------------------------------------------------
	top = contentTop + topOf["phones"]
	card = rect{left, top, right, top + phonesH}
	if settingsCardVisible(view, card, settingsPhoneRowH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY = top + settingsCardTop

	if len(state.Pairs) == 0 {
		if settingsVisible(view, rowY, rowY+28) {
			drawText(hdc, "No phones remembered yet.", rect{padL, rowY + 2, padR, rowY + 26}, w.fonts.body, muted,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	} else {
		// Two phones that both call themselves "iPhone" tell you nothing
		// about which one to forget, so a repeated name earns a stable tag
		// cut from its own id.
		counts := map[string]int{}
		for _, device := range state.Pairs {
			counts[device.Label]++
		}
		forgetWide := textWidth(hdc, "Forget", w.fonts.smallBold) + 16
		if forgetWide < 72 {
			forgetWide = 72
		}
		for index, device := range state.Pairs[:phoneRows] {
			if index > 0 {
				settingsRuleAt(hdc, padL, padR, rowY)
			}
			if settingsVisible(view, rowY, rowY+settingsPhoneRowH) {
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
				drawText(hdc, shortenMiddle(label, 34), rect{padL, rowY + 6, padR - forgetWide - 8, rowY + 30},
					w.fonts.body, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
				w.textButton(hdc, "pair:"+device.ID, rect{padR - forgetWide, rowY + 6, padR, rowY + 28}, "Forget")

				// Second line: where this phone's files land. Change opens the
				// folder dialog without touching the default folder; Reset
				// appears only when a folder of its own is set.
				folder := state.PhoneFolders[device.ID]
				changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 12
				if changeWide < 64 {
					changeWide = 64
				}
				changeBox := rect{padR - changeWide, rowY + 30, padR, rowY + 52}
				w.textButton(hdc, "pair-folder:"+device.ID, changeBox, "Change")
				valueRight := changeBox.left - 8
				if folder != "" {
					resetWide := textWidth(hdc, "Reset", w.fonts.smallBold) + 12
					if resetWide < 56 {
						resetWide = 56
					}
					resetBox := rect{valueRight - resetWide, rowY + 30, valueRight, rowY + 52}
					w.textButton(hdc, "pair-default:"+device.ID, resetBox, "Reset")
					valueRight = resetBox.left - 8
				}
				shown := folder
				if shown == "" {
					shown = "Same as this PC"
				}
				labelWide := textWidth(hdc, "Saves to", w.fonts.small) + 8
				drawText(hdc, "Saves to", rect{padL, rowY + 30, padL + labelWide, rowY + 50}, w.fonts.small, muted,
					dtSingleLine|dtVCenter|dtNoPrefix)
				valueLeft := padL + labelWide
				if valueLeft < valueRight {
					drawText(hdc, shortenMiddle(shown, 44), rect{valueLeft, rowY + 30, valueRight, rowY + 50},
						w.fonts.small, inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
				}
			}
			rowY += settingsPhoneRowH
		}
		if len(state.Pairs) > 3 {
			settingsRuleAt(hdc, padL, padR, rowY)
			if settingsVisible(view, rowY, rowY+26) {
				if w.phonesOpen {
					drawText(hdc, "Show less", rect{padL, rowY + 2, padR, rowY + 26}, w.fonts.smallBold, muted,
						dtSingleLine|dtVCenter|dtNoPrefix)
					fill(hdc, rect{padL, rowY + 22, padL + textWidth(hdc, "Show less", w.fonts.smallBold), rowY + 23}, muted)
					w.hit("settings:phones-less", rect{padL, rowY + 2, padR, rowY + 26})
				} else {
					more := fmt.Sprintf("and %d more", len(state.Pairs)-phoneRows)
					drawText(hdc, more, rect{padL, rowY + 2, padR, rowY + 26}, w.fonts.smallBold, accent,
						dtSingleLine|dtVCenter|dtNoPrefix)
					fill(hdc, rect{padL, rowY + 22, padL + textWidth(hdc, more, w.fonts.smallBold), rowY + 23}, accent)
					w.hit("settings:phones-more", rect{padL, rowY + 2, padR, rowY + 26})
				}
			}
		}
	}

	// ---- Shortcuts ---------------------------------------------------------
	top = contentTop + topOf["shortcuts"]
	card = rect{left, top, right, top + shortcutsH}
	if settingsCardVisible(view, card, settingsShortcutH) {
		panel(hdc, card, paper2, rule, 14)
	}
	rowY = top + settingsCardTop
	if settingsVisible(view, rowY, rowY+settingsShortcutH) {
		w.shortcutRow(hdc, padL, rowY, padR, "Send shortcut", state.Hotkey, "send")
	}
	rowY += settingsShortcutH
	settingsRuleAt(hdc, padL, padR, rowY)
	if settingsVisible(view, rowY, rowY+settingsShortcutH) {
		w.shortcutRow(hdc, padL, rowY, padR, "Receive shortcut", state.ReceiveHotkey, "receive")
	}

	clipRelease(hdc, saved)

	// A slim rounded scrollbar in the margin is the visible proof that more
	// rows exist below the fold.
	if maxScroll > 0 {
		barX := right + 6
		if barX+4 > box.right {
			barX = box.right - 4
		}
		track := rect{barX, view.top, barX + 4, view.bottom}
		panel(hdc, track, rule, rule, 2)
		trackH := track.bottom - track.top
		thumbH := trackH * viewH / contentH
		if thumbH < 28 {
			thumbH = 28
		}
		pos := (trackH - thumbH) * scroll / maxScroll
		panel(hdc, rect{track.left, track.top + pos, track.right, track.top + pos + thumbH}, accentSoft, accentSoft, 2)
	}

	// ---- Pinned footer -----------------------------------------------------
	version := "HandDrop " + state.Version
	if state.LocalBuild {
		version += " · " + translateUI("Local build")
	}
	updLabel := "Check for updates"
	if state.LocalBuild {
		// A local build carries changes that no release has. The update door
		// is closed so an installer cannot replace those changes with 0.1.6.
		updLabel = "Local build — updates are off."
	}
	updWide := textWidth(hdc, updLabel, w.fonts.smallBold)
	logWide := textWidth(hdc, "Open log", w.fonts.smallBold)
	footerRight := origin + colWidth
	logLeft := footerRight - updWide - 26 - logWide
	versionRoom := logLeft - 16 - origin
	if versionRoom > 24 {
		drawText(hdc, fitText(hdc, version, w.fonts.small, versionRoom),
			rect{origin, footerY - 22, origin + versionRoom, footerY - 2},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	w.textButton(hdc, "settings:log", rect{logLeft, footerY - 24, footerRight - updWide - 26, footerY}, "Open log")
	if state.LocalBuild {
		drawText(hdc, updLabel, rect{footerRight - updWide, footerY - 22, footerRight, footerY - 2},
			w.fonts.smallBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	} else {
		w.textButton(hdc, "settings:update", rect{footerRight - updWide, footerY - 24, footerRight, footerY}, updLabel)
	}

	// The keyboard focus ring sits on top of the control it belongs to; it is
	// read back from the hotspots this same paint recorded.
	w.settingsFocusRing(hdc)
}

// shortcutRow is one editable shortcut: the keys, and the action that puts the
// row in record mode. The label gives way first, so a long translation never
// pushes the keys over the action.
func (w *Window) shortcutRow(hdc uintptr, left, y, right int32, label, keys, which string) int32 {
	top, bottom := y+7, y+33
	changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 14
	if changeWide < 64 {
		changeWide = 64
	}
	cancelWide := textWidth(hdc, "Cancel", w.fonts.smallBold) + 18
	if cancelWide < 56 {
		cancelWide = 56
	}
	if w.recording == which {
		drawText(hdc, label, rect{left, top, left + 120, bottom}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "PRESS KEYS…", rect{left + 124, top, right - cancelWide - 12, bottom}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "shortcut:cancel", rect{right - cancelWide, top, right, bottom}, "Cancel")
		return y + settingsShortcutH
	}
	keysWide := textWidth(hdc, keys, w.fonts.monoBold) + 20
	keysRight := right - changeWide - 10
	keysLeft := keysRight - keysWide
	if keysLeft < left+90 {
		keysLeft = left + 90
	}
	keysBox := rect{keysLeft, top, keysRight, bottom}
	labelRight := keysBox.left - 10
	if labelRight > left+8 {
		drawText(hdc, label, rect{left, top, labelRight, bottom}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	panel(hdc, keysBox, paper, ruleStrong, 7)
	drawText(hdc, keys, rect{keysBox.left, keysBox.top, keysBox.right, keysBox.bottom}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "shortcut:"+which, rect{right - changeWide, top, right, bottom}, "Change")
	return y + settingsShortcutH
}
