//go:build windows

package appui

import (
	"fmt"
	"strings"
	"time"
)

// The Settings page is two columns of quiet cards inside one scrollable
// viewport. Each card owns one subject, every row keeps the same rhythm and
// the footer stays pinned under the viewport, so a long translation or a
// short window scrolls the page instead of stacking rows on top of each other.

const (
	settingsRowH       int32 = 42 // label + one-line hint
	settingsPinRowH    int32 = 30 // single line: label, value, action
	settingsNoteH      int32 = 22 // one-line note between rows
	settingsNameRowH   int32 = 50 // value line + hint
	settingsLineH      int32 = 26 // label + value on one line
	settingsPhoneRowH  int32 = 50 // name row + folder line
	settingsShortcutH  int32 = 30
	settingsCardHead   int32 = 34 // top padding + title + gap
	settingsCardFoot   int32 = 10
	settingsCardGap    int32 = 12
	settingsCardPad    int32 = 16
	settingsScrollStep int32 = 44
)

// settingsVisible reports whether a row fits wholly inside the scroll
// viewport. Rows that only half fit are skipped, so no label is ever cut in
// half by the footer band.
func settingsVisible(view rect, top, bottom int32) bool {
	return top >= view.top && bottom <= view.bottom
}

// settingsSwitchRow is one label, its switch on the right and a quiet hint
// under the label. The caller guarantees the row is inside the viewport.
func (w *Window) settingsSwitchRow(hdc uintptr, x, y, width int32, label, hint, id string, on bool) {
	right := x + width
	sw := rect{right - 54, y - 2, right, y + 26}
	drawText(hdc, label, rect{x, y, sw.left - 12, y + 20}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.switchButton(hdc, id, sw, on)
	drawText(hdc, hint, rect{x, y + 19, right, y + 37}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}

// settingsCard paints one card and its title. The title is skipped when it
// sits outside the viewport, like every other row.
func (w *Window) settingsCard(hdc uintptr, box rect, title string, view rect) {
	panel(hdc, box, paper2, rule, cardRadius)
	if settingsVisible(view, box.top+12, box.top+30) {
		drawText(hdc, title, rect{box.left + settingsCardPad, box.top + 12, box.right - settingsCardPad, box.top + 30},
			w.fonts.smallBold, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	}
}

// settingsActionRow is a single-line row with a label, a muted value and an
// underlined action on the right, used by Access PIN and Direct link.
func (w *Window) settingsActionRow(hdc uintptr, x, y, width int32, label, value, action, id string, showAction bool) {
	right := x + width
	labelWide := textWidth(hdc, label, w.fonts.body) + 8
	drawText(hdc, label, rect{x, y, x + labelWide, y + 20}, w.fonts.body, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	valueLeft := x + labelWide + 10
	valueRight := right
	if showAction {
		actionWide := textWidth(hdc, action, w.fonts.smallBold) + 8
		btn := rect{right - actionWide, y - 2, right, y + 22}
		w.textButton(hdc, id, btn, action)
		valueRight = btn.left - 10
	}
	if valueLeft < valueRight {
		drawText(hdc, value, rect{valueLeft, y, valueRight, y + 20}, w.fonts.body, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
}

// settingsPane draws the Settings page. The viewport is clipped with a GDI
// region and every row checks the viewport before it draws, so the audit and
// the hit testing see exactly the rows the person can see.
func (w *Window) settingsPane(hdc uintptr, box rect, state snapshot, pause pauseState, nameEditing bool, nameInput string, nameInvalid bool) {
	total := box.right - box.left
	colWidth := settingsColumnWidth(total)
	pair := colWidth*2 + settingsGap
	if pair > total {
		pair = total
	}
	origin := box.left + (total-pair)/2
	w.mark("settings-column", colWidth)

	// Page heading, aligned with the first column.
	fill(hdc, rect{origin, box.top + 6, origin + 22, box.top + 8}, accent)
	drawText(hdc, "This PC", rect{origin + 30, box.top, origin + 300, box.top + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Settings", rect{origin, box.top + 22, origin + 340, box.top + 68}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// The pane footer stays pinned under the viewport.
	footerY := box.bottom - 8
	view := rect{origin, box.top + 64, origin + pair, footerY - 26}

	leftX, rightX := origin, origin+colWidth+settingsGap
	padL, padR := leftX+settingsCardPad, leftX+colWidth-settingsCardPad
	padL2, padR2 := rightX+settingsCardPad, rightX+colWidth-settingsCardPad

	// Measure both columns before drawing so the scroll range is exact.
	pinNote := !state.SecurityMode && state.PinSet
	transfersH := settingsCardHead + 4*settingsRowH + settingsCardFoot
	securityH := settingsCardHead + 2*settingsRowH + settingsPinRowH + settingsCardFoot
	if pinNote {
		securityH += settingsNoteH
	}
	leftH := transfersH + settingsCardGap + securityH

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
	phonesH := settingsCardHead + phonesContent + settingsCardFoot
	thisPCH := settingsCardHead + settingsNameRowH + settingsRowH + 2*settingsLineH + settingsCardFoot
	appH := settingsCardHead + 5*settingsRowH + settingsCardFoot
	shortcutsH := settingsCardHead + 2*settingsShortcutH + settingsCardFoot
	rightH := thisPCH + settingsCardGap + phonesH + settingsCardGap + appH + settingsCardGap + shortcutsH

	contentH := leftH
	if rightH > contentH {
		contentH = rightH
	}
	viewH := view.bottom - view.top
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
	w.mark("settings-scroll", scroll)
	w.mark("settings-content", contentH)

	contentTop := view.top - scroll
	saved := clipBox(hdc, view)

	// ---- Left column: Transfers -------------------------------------------
	top := contentTop
	card := rect{leftX, top, leftX + colWidth, top + transfersH}
	w.settingsCard(hdc, card, "Transfers", view)
	rowY := top + settingsCardHead

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		folderAction := "Choose folder"
		actionWide := textWidth(hdc, folderAction, w.fonts.smallBold) + 8
		btn := rect{padR - actionWide, rowY - 2, padR, rowY + 22}
		drawText(hdc, "Saving to", rect{padL, rowY, btn.left - 12, rowY + 20}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "settings:folder", btn, folderAction)
		drawText(hdc, shortenMiddle(state.ReceiveFolder, 56), rect{padL, rowY + 19, padR, rowY + 37},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsRowH

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, padR-padL, "One ZIP file", "Bundle a batch into one archive.",
			"settings:zip", state.ReceiveZip)
	}
	rowY += settingsRowH

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, padR-padL, "Auto-save", "Save each phone batch straight to the folder.",
			"settings:autosave", state.AutoSave)
	}
	rowY += settingsRowH

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL, rowY, padR-padL, "Pause transfers", pauseSettingHint(pause),
			"settings:pause", state.Paused)
	}

	// ---- Left column: Security --------------------------------------------
	secTop := top + transfersH + settingsCardGap
	secCard := rect{leftX, secTop, leftX + colWidth, secTop + securityH}
	w.settingsCard(hdc, secCard, "Security", view)
	rowY = secTop + settingsCardHead

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		modeHint := "Off. A phone connects without asking."
		if state.SecurityMode {
			modeHint = "Ask for the PIN before a phone can connect."
		}
		w.settingsSwitchRow(hdc, padL, rowY, padR-padL, "Security mode", modeHint, "settings:security", state.SecurityMode)
	}
	rowY += settingsRowH

	if pinNote {
		if settingsVisible(view, rowY, rowY+settingsNoteH) {
			drawText(hdc, "The PIN below is saved and will be asked for once this is on.",
				rect{padL, rowY, padR, rowY + 18}, w.fonts.small, inkSoft,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
		rowY += settingsNoteH
	}

	if settingsVisible(view, rowY, rowY+settingsPinRowH) {
		value := "Not set"
		if state.PinSet {
			value = "Six digits, set"
		}
		action := "Set PIN"
		if state.PinSet {
			action = "Change PIN"
		}
		w.settingsActionRow(hdc, padL, rowY, padR-padL, "Access PIN", value, action, "settings:pin-edit", !w.pinEditing)
	}
	rowY += settingsPinRowH

	if settingsVisible(view, rowY, rowY+settingsRowH) {
		httpsHint := "Takes effect after restart."
		if state.HTTPS == state.HTTPSActive {
			if state.HTTPS {
				httpsHint = "Served over HTTPS with a local certificate."
			} else {
				httpsHint = "Plain HTTP on your local network."
			}
		}
		w.settingsSwitchRow(hdc, padL, rowY, padR-padL, "HTTPS", httpsHint, "settings:https", state.HTTPS)
	}

	// ---- Right column: This PC --------------------------------------------
	top = contentTop
	card = rect{rightX, top, rightX + colWidth, top + thisPCH}
	w.settingsCard(hdc, card, "This PC", view)
	rowY = top + settingsCardHead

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
			cancelBox := rect{padR2 - cancelWide, rowY, padR2, rowY + 28}
			saveBox := rect{cancelBox.left - 8 - saveWide, rowY, cancelBox.left - 8, rowY + 28}
			field := rect{padL2, rowY, saveBox.left - 10, rowY + 28}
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
				dtSingleLine|dtVCenter|dtNoPrefix)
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
			drawText(hdc, fitText(hdc, name, w.fonts.body, padR2-changeWide-14-padL2),
				rect{padL2, rowY, padR2 - changeWide - 14, rowY + 26}, w.fonts.body, ink,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			w.textButton(hdc, "settings:name-edit", rect{padR2 - changeWide, rowY + 1, padR2, rowY + 25}, "Change")
		}
		drawText(hdc, "Shown only on phones and other HandDrop PCs.", rect{padL2, rowY + 28, padR2, rowY + 46},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsNameRowH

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
		btn := rect{padR2 - actionWide, rowY - 2, padR2, rowY + 22}
		labelWide := textWidth(hdc, "Direct link", w.fonts.body) + 8
		drawText(hdc, "Direct link", rect{padL2, rowY, padL2 + labelWide, rowY + 20}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.textButton(hdc, "hotspot:open", btn, directAction)
		stateLeft := padL2 + labelWide + 10
		if stateLeft < btn.left-10 {
			drawText(hdc, shortenMiddle(directState, 40), rect{stateLeft, rowY, btn.left - 10, rowY + 20},
				w.fonts.body, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
		drawText(hdc, "A private Wi-Fi for a phone without your router.", rect{padL2, rowY + 19, padR2, rowY + 37},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsRowH

	if settingsVisible(view, rowY, rowY+settingsLineH) {
		address := strings.TrimPrefix(strings.TrimSuffix(state.Address, "/"), "http://")
		if address == "" {
			address = "Listening on this network"
		}
		labelWide := textWidth(hdc, "Address", w.fonts.body) + 12
		drawText(hdc, "Address", rect{padL2, rowY, padL2 + labelWide, rowY + 24}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, shortenMiddle(address, 36), rect{padL2 + labelWide, rowY, padR2, rowY + 24}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	rowY += settingsLineH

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
		drawText(hdc, "Received", rect{padL2, rowY, padL2 + labelWide, rowY + 24}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, received, rect{padL2 + labelWide, rowY, padR2, rowY + 24}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	// ---- Right column: App and Phones -------------------------------------
	// App sits above Phones so the three new switches are visible in the
	// default window; the phone list and Shortcuts follow below the fold.
	appTop := top + thisPCH + settingsCardGap
	phonesTop := appTop + appH + settingsCardGap
	phonesCard := rect{rightX, phonesTop, rightX + colWidth, phonesTop + phonesH}
	w.settingsCard(hdc, phonesCard, "Phones", view)
	rowY = phonesTop + settingsCardHead

	if len(state.Pairs) == 0 {
		if settingsVisible(view, rowY, rowY+26) {
			drawText(hdc, "No phones remembered yet.", rect{padL2, rowY, padR2, rowY + 24}, w.fonts.body, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
		rowY += 26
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
		for _, device := range state.Pairs[:phoneRows] {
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
				drawText(hdc, shortenMiddle(label, 34), rect{padL2, rowY, padR2 - forgetWide - 8, rowY + 24},
					w.fonts.body, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
				w.textButton(hdc, "pair:"+device.ID, rect{padR2 - forgetWide, rowY, padR2, rowY + 22}, "Forget")

				// Second line: where this phone's files land. Change opens the
				// folder dialog without touching the default folder; Reset
				// appears only when a folder of its own is set.
				folder := state.PhoneFolders[device.ID]
				changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 12
				if changeWide < 64 {
					changeWide = 64
				}
				changeBox := rect{padR2 - changeWide, rowY + 24, padR2, rowY + 46}
				w.textButton(hdc, "pair-folder:"+device.ID, changeBox, "Change")
				valueRight := changeBox.left - 8
				if folder != "" {
					resetWide := textWidth(hdc, "Reset", w.fonts.smallBold) + 12
					if resetWide < 56 {
						resetWide = 56
					}
					resetBox := rect{valueRight - resetWide, rowY + 24, valueRight, rowY + 46}
					w.textButton(hdc, "pair-default:"+device.ID, resetBox, "Reset")
					valueRight = resetBox.left - 8
				}
				shown := folder
				if shown == "" {
					shown = "Same as this PC"
				}
				labelWide := textWidth(hdc, "Saves to", w.fonts.small) + 8
				drawText(hdc, "Saves to", rect{padL2, rowY + 24, padL2 + labelWide, rowY + 44}, w.fonts.small, muted,
					dtSingleLine|dtVCenter|dtNoPrefix)
				valueLeft := padL2 + labelWide
				if valueLeft < valueRight {
					drawText(hdc, shortenMiddle(shown, 44), rect{valueLeft, rowY + 24, valueRight, rowY + 44},
						w.fonts.small, inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
				}
			}
			rowY += settingsPhoneRowH
		}
		if len(state.Pairs) > 3 {
			if settingsVisible(view, rowY, rowY+26) {
				if w.phonesOpen {
					drawText(hdc, "Show less", rect{padL2, rowY, padR2, rowY + 24}, w.fonts.smallBold, muted,
						dtSingleLine|dtVCenter|dtNoPrefix)
					fill(hdc, rect{padL2, rowY + 22, padL2 + textWidth(hdc, "Show less", w.fonts.smallBold), rowY + 23}, muted)
					w.hit("settings:phones-less", rect{padL2, rowY, padR2, rowY + 24})
				} else {
					more := fmt.Sprintf("and %d more", len(state.Pairs)-phoneRows)
					drawText(hdc, more, rect{padL2, rowY, padR2, rowY + 24}, w.fonts.smallBold, accent,
						dtSingleLine|dtVCenter|dtNoPrefix)
					fill(hdc, rect{padL2, rowY + 22, padL2 + textWidth(hdc, more, w.fonts.smallBold), rowY + 23}, accent)
					w.hit("settings:phones-more", rect{padL2, rowY, padR2, rowY + 24})
				}
			}
			rowY += 26
		}
	}

	// ---- Right column: App -------------------------------------------------
	appCard := rect{rightX, appTop, rightX + colWidth, appTop + appH}
	w.settingsCard(hdc, appCard, "App", view)
	rowY = appTop + settingsCardHead
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL2, rowY, padR2-padL2, "Update checks", "Ask GitHub for new versions in the background.",
			"settings:updates", state.CheckUpdates)
	}
	rowY += settingsRowH
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL2, rowY, padR2-padL2, "Start with Windows", "Open HandDrop when you sign in.",
			"settings:startup", state.StartWithWindows)
	}
	rowY += settingsRowH
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL2, rowY, padR2-padL2, "Close to the tray", "Stay in the notification area when you close this window.",
			"settings:tray", state.CloseToTray)
	}
	rowY += settingsRowH
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		w.settingsSwitchRow(hdc, padL2, rowY, padR2-padL2, "Explorer right-click menu", "Add Send to phone via HandDrop to the file right-click menu.",
			"settings:menu", state.ContextMenu)
	}
	rowY += settingsRowH
	if settingsVisible(view, rowY, rowY+settingsRowH) {
		copyAction := "Copy"
		actionWide := textWidth(hdc, copyAction, w.fonts.smallBold) + 8
		if actionWide < 56 {
			actionWide = 56
		}
		btn := rect{padR2 - actionWide, rowY - 2, padR2, rowY + 22}
		drawText(hdc, "Copy diagnostics", rect{padL2, rowY, btn.left - 12, rowY + 20}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "settings:diagnostics", btn, copyAction)
		drawText(hdc, "Version, settings and connection health. No files or paths.",
			rect{padL2, rowY + 19, padR2, rowY + 37}, w.fonts.small, muted,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	// ---- Right column: Shortcuts ------------------------------------------
	shortTop := phonesTop + phonesH + settingsCardGap
	shortCard := rect{rightX, shortTop, rightX + colWidth, shortTop + shortcutsH}
	w.settingsCard(hdc, shortCard, "Shortcuts", view)
	rowY = shortTop + settingsCardHead
	if settingsVisible(view, rowY, rowY+settingsShortcutH) {
		w.shortcutRow(hdc, padL2, rowY, padR2, "Send shortcut", state.Hotkey, "send")
	}
	rowY += settingsShortcutH
	if settingsVisible(view, rowY, rowY+settingsShortcutH) {
		w.shortcutRow(hdc, padL2, rowY, padR2, "Receive shortcut", state.ReceiveHotkey, "receive")
	}

	clipRelease(hdc, saved)

	// A slim scrollbar in the right margin is the visible proof that more
	// rows exist below the fold.
	if maxScroll > 0 {
		track := rect{box.right + 8, view.top, box.right + 11, view.bottom}
		fill(hdc, track, rule)
		trackH := track.bottom - track.top
		thumbH := trackH * viewH / contentH
		if thumbH < 24 {
			thumbH = 24
		}
		pos := (trackH - thumbH) * scroll / maxScroll
		fill(hdc, rect{track.left - 1, track.top + pos, track.right + 1, track.top + pos + thumbH}, accentSoft)
	}

	// ---- Pinned footer -----------------------------------------------------
	version := "HandDrop " + state.Version
	if state.LocalBuild {
		version += " · " + translateUI("Local build")
	}
	versionWide := textWidth(hdc, version, w.fonts.small)
	drawText(hdc, version, rect{origin, footerY - 22, origin + versionWide + 2, footerY - 2},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	updLabel := "Check for updates"
	if state.LocalBuild {
		// A local build carries changes that no release has. The update door
		// is closed so an installer cannot replace those changes with 0.1.6.
		updLabel = "Local build — updates are off."
	}
	updWide := textWidth(hdc, updLabel, w.fonts.smallBold)
	logWide := textWidth(hdc, "Open log", w.fonts.smallBold)
	footerRight := origin + pair
	logLeft := footerRight - updWide - 26 - logWide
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
	changeWide := textWidth(hdc, "Change", w.fonts.smallBold) + 14
	if changeWide < 64 {
		changeWide = 64
	}
	cancelWide := textWidth(hdc, "Cancel", w.fonts.smallBold) + 18
	if cancelWide < 56 {
		cancelWide = 56
	}
	if w.recording == which {
		drawText(hdc, label, rect{left, y, left + 120, y + 24}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "PRESS KEYS…", rect{left + 124, y, right - cancelWide - 12, y + 24}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		w.textButton(hdc, "shortcut:cancel", rect{right - cancelWide, y, right, y + 24}, "Cancel")
		return y + settingsShortcutH
	}
	keysWide := textWidth(hdc, keys, w.fonts.monoBold) + 20
	keysRight := right - changeWide - 10
	keysLeft := keysRight - keysWide
	if keysLeft < left+90 {
		keysLeft = left + 90
	}
	keysBox := rect{keysLeft, y + 2, keysRight, y + 26}
	labelRight := keysBox.left - 10
	if labelRight > left+8 {
		drawText(hdc, label, rect{left, y, labelRight, y + 24}, w.fonts.body, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	panel(hdc, keysBox, paper2, ruleStrong, 6)
	drawText(hdc, keys, rect{keysBox.left, keysBox.top, keysBox.right, keysBox.bottom}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.textButton(hdc, "shortcut:"+which, rect{right - changeWide, y, right, y + 24}, "Change")
	return y + settingsShortcutH
}
