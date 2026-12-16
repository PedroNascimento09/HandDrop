//go:build windows

package appui

// The tutorial: an optional hand on the QR card and the short illustrated
// guide behind it. The guide reads the batch, so a drop of two videos and a
// photo shows the steps for videos and photos, not the ones for documents.
// The pictures are drawn in the window's own stroke: nothing extra ships and
// they stay sharp in both rooms and at every display scale.

type tutorialStep struct {
	icon  string
	title string
	body  string
}

type tutorialContent struct {
	eyebrow string
	title   string
	note    string
	steps   []tutorialStep
}

// tutorialFor builds the guide for one direction. kind is "send" (PC to phone,
// where the batch is known) or "receive" (phone to PC, where the phone chooses
// the files after the scan).
func tutorialFor(kind string, summary dropSummary) tutorialContent {
	if kind == "receive" {
		return tutorialContent{
			eyebrow: "HOW IT WORKS",
			title:   "Sending files from your phone",
			steps: []tutorialStep{
				{"scan", "Scan the code with your phone camera.",
					"Open the Camera app and point it at the code on this PC. Tap the link that appears."},
				{"folder", "Pick the files to send.",
					"Photos, videos or any file. You can choose several at once."},
				{"send", "Tap Send and keep the page open.",
					"The files travel straight to this PC over your Wi-Fi."},
				{"check", "Tap Save on this PC.",
					"Check the files on the screen, then tap Save. They land in your folder."},
			},
		}
	}

	content := tutorialContent{
		eyebrow: "HOW IT WORKS",
		title:   "Saving files on your phone",
		note:    describeSummary(summary),
	}
	content.steps = append(content.steps, tutorialStep{
		"scan", "Scan the code with your phone camera.",
		"Open the Camera app and point it at the code on this PC. Tap the link that appears.",
	})
	saved := false
	if summary.Photos > 0 {
		content.steps = append(content.steps, tutorialStep{
			"photo", "Save each photo to your gallery.",
			"Tap Save for each photo. The arrow shows the next one.",
		})
		saved = true
	}
	if summary.Videos > 0 {
		content.steps = append(content.steps, tutorialStep{
			"play", "Check the videos you want to keep.",
			"Tap play to watch a video, then Save to keep it on your phone.",
		})
		saved = true
	}
	if summary.Audio+summary.Documents+summary.Archives+summary.Other+summary.Folders > 0 {
		content.steps = append(content.steps, tutorialStep{
			"file", "Save each file where it belongs.",
			"Tap Save to put it in Files on iPhone or Downloads on Android.",
		})
		saved = true
	}
	if !saved {
		content.steps = append(content.steps, tutorialStep{
			"file", "Tap Save for each file.",
			"Each file is kept on your phone. The next one appears after it.",
		})
	}
	content.steps = append(content.steps, tutorialStep{
		"check", "Tap Finish when you are done.",
		"The code closes on the PC. Your files stay on your phone.",
	})
	return content
}

// tutorialPrompt is the quiet two-choice row under the code: the guide is
// always offered, never pushed. Once either choice is made the row is gone for
// that code.
func (w *Window) tutorialPrompt(hdc uintptr, row rect) {
	const showLabel, hideLabel = "Show tutorial", "Not now"
	showWide := textWidth(hdc, showLabel, w.fonts.smallBold)
	hideWide := textWidth(hdc, hideLabel, w.fonts.smallBold)
	gap := int32(26)
	width := row.right - row.left
	if showWide+gap+hideWide > width {
		gap = 12
	}
	total := showWide + gap + hideWide
	left := row.left
	if total < width {
		left += (width - total) / 2
	}

	showColor := accent
	if w.hover == "tutorial:show" {
		showColor = accentPress
	}
	drawText(hdc, showLabel, rect{left, row.top, left + showWide, row.bottom - 3}, w.fonts.smallBold, showColor,
		dtSingleLine|dtVCenter|dtNoPrefix)
	fill(hdc, rect{left, row.bottom - 5, left + showWide, row.bottom - 4}, showColor)
	w.hit("tutorial:show", rect{left - 8, row.top, left + showWide + 8, row.bottom})

	hideLeft := left + showWide + gap
	hideColor := muted
	if w.hover == "tutorial:not-now" {
		hideColor = inkSoft
	}
	drawText(hdc, hideLabel, rect{hideLeft, row.top, hideLeft + hideWide, row.bottom - 3}, w.fonts.smallBold, hideColor,
		dtSingleLine|dtVCenter|dtNoPrefix)
	fill(hdc, rect{hideLeft, row.bottom - 5, hideLeft + hideWide, row.bottom - 4}, ruleStrong)
	w.hit("tutorial:not-now", rect{hideLeft - 8, row.top, hideLeft + hideWide + 8, row.bottom})
}

// tutorialDialog is the modal guide. It follows the same slip grammar as the
// update card: accent rule on top, a cross in the corner and one filled way
// out at the bottom.
func (w *Window) tutorialDialog(hdc uintptr, width, height int32, kind string, summary dropSummary) {
	content := tutorialFor(kind, summary)
	const dialogW int32 = 580
	const stepH int32 = 80
	headerH := int32(78)
	if content.note != "" {
		headerH += 34
	}
	stepTop := headerH + 8
	footerRule := stepTop + int32(len(content.steps))*stepH + 4
	dialogH := footerRule + 14 + 38 + 18

	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 16 {
		left = 16
	}
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	w.region("tutorial-dialog", card)
	raisedPanel(hdc, card, paper2, rule, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	innerL := card.left + 28
	innerR := card.right - 28
	innerW := innerR - innerL
	drawText(hdc, content.eyebrow, rect{innerL, card.top + 18, innerR - 40, card.top + 34},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	title := fitText(hdc, content.title, w.fonts.lead, innerW)
	drawText(hdc, title, rect{innerL, card.top + 36, innerR, card.top + 70}, w.fonts.lead, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)

	if content.note != "" {
		note := fitText(hdc, content.note, w.fonts.smallBold, innerW-28)
		if note != "" {
			noteW := textWidth(hdc, note, w.fonts.smallBold) + 24
			pill := rect{innerL, card.top + 78, innerL + noteW, card.top + 102}
			panel(hdc, pill, accentWash, accentSoft, chipRadius)
			drawText(hdc, note, rect{pill.left + 12, pill.top, pill.right - 12, pill.bottom},
				w.fonts.smallBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	shut := rect{card.right - 44, card.top + 14, card.right - 12, card.top + 46}
	if w.hover == "tutorial:close" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("tutorial:close", shut)

	const tileSide int32 = 48
	for i, step := range content.steps {
		rowTop := card.top + stepTop + int32(i)*stepH
		tile := rect{innerL, rowTop + 8, innerL + tileSide, rowTop + 8 + tileSide}
		if i+1 < len(content.steps) {
			// A hairline links the tiles so the guide reads as one path, not a
			// list of unrelated tips.
			cx := tile.centerX()
			fill(hdc, rect{cx, tile.bottom, cx + 1, rowTop + stepH + 8}, rule)
		}
		panel(hdc, tile, accentWash, accentWash, 12)
		drawTutorialIcon(hdc, tile, step.icon)
		textL := tile.right + 16
		drawText(hdc, step.title, rect{textL, rowTop + 4, innerR, rowTop + 24}, w.fonts.bodyBold, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, step.body, rect{textL, rowTop + 28, innerR, rowTop + 78}, w.fonts.small, muted,
			dtWordBreak|dtNoPrefix)
	}

	ruleY := card.top + footerRule
	fill(hdc, rect{innerL, ruleY, innerR, ruleY + 1}, rule)
	const doneW, doneH int32 = 150, 38
	done := rect{card.centerX() - doneW/2, ruleY + 14, card.centerX() + doneW/2, ruleY + 14 + doneH}
	w.button(hdc, "tutorial:close", done, "Done", true)
}

// drawTutorialIcon draws one step's small illustration inside its 48px tile.
func drawTutorialIcon(hdc uintptr, tile rect, icon string) {
	cx, cy := tile.centerX(), tile.centerY()
	thick := max32(1, devicePixels(2, gdiZoom))
	switch icon {
	case "scan":
		drawGlyph(hdc, rect{cx - 12, cy - 12, cx + 12, cy + 12}, accent)
	case "photo":
		ringBox(hdc, rect{cx - 12, cy - 10, cx + 12, cy + 10}, 4, 2, accent, accentWash)
		circle(hdc, cx-5, cy-4, 2, accent)
		inkLine(hdc, cx-8, cy+5, cx-2, cy-1, accent, thick)
		inkLine(hdc, cx-2, cy-1, cx+2, cy+3, accent, thick)
		inkLine(hdc, cx+2, cy+3, cx+8, cy-3, accent, thick)
	case "play":
		ringBox(hdc, rect{cx - 12, cy - 10, cx + 12, cy + 10}, 5, 2, accent, accentWash)
		inkLine(hdc, cx-3, cy-5, cx-3, cy+5, accent, thick)
		inkLine(hdc, cx-3, cy-5, cx+5, cy, accent, thick)
		inkLine(hdc, cx-3, cy+5, cx+5, cy, accent, thick)
	case "folder":
		inkLine(hdc, cx-11, cy-8, cx-4, cy-8, accent, thick)
		inkLine(hdc, cx-11, cy-8, cx-11, cy-5, accent, thick)
		inkLine(hdc, cx-4, cy-8, cx-1, cy-5, accent, thick)
		ringBox(hdc, rect{cx - 11, cy - 5, cx + 11, cy + 9}, 3, 2, accent, accentWash)
	case "send":
		inkLine(hdc, cx, cy+8, cx, cy-8, accent, thick)
		inkLine(hdc, cx-6, cy-2, cx, cy-8, accent, thick)
		inkLine(hdc, cx+6, cy-2, cx, cy-8, accent, thick)
		inkLine(hdc, cx-8, cy+11, cx+8, cy+11, accent, thick)
	case "check":
		circle(hdc, cx, cy, 12, accent)
		inkLine(hdc, cx-5, cy, cx-1, cy+5, paper2, thick)
		inkLine(hdc, cx-1, cy+5, cx+6, cy-4, paper2, thick)
	default: // file
		ringBox(hdc, rect{cx - 8, cy - 12, cx + 8, cy + 12}, 3, 2, accent, accentWash)
		inkLine(hdc, cx-4, cy-4, cx+4, cy-4, accent, thick)
		inkLine(hdc, cx-4, cy, cx+4, cy, accent, thick)
		inkLine(hdc, cx-4, cy+4, cx+1, cy+4, accent, thick)
	}
}

// showTutorial marks the prompt as answered for the open code and opens the
// guide. The batch summary is read when the guide paints, so it is always the
// batch that is on the card.
func (w *Window) showTutorial() {
	w.mu.Lock()
	switch w.pane {
	case paneSend:
		if w.send != nil {
			w.tutorialDoneSend = w.send.id
			w.tutorialKind = "send"
			w.tutorialID = w.send.id
			w.tutorialOpen = true
		}
	case paneReceive:
		if w.receive != nil && len(w.receive.files) == 0 {
			w.tutorialDoneReceive = w.receive.id
			w.tutorialKind = "receive"
			w.tutorialID = w.receive.id
			w.tutorialOpen = true
		}
	}
	w.mu.Unlock()
	w.repaint()
}

// dismissTutorialPrompt is "Not now": the row disappears for this code and no
// dialog opens.
func (w *Window) dismissTutorialPrompt() {
	w.mu.Lock()
	switch w.pane {
	case paneSend:
		if w.send != nil {
			w.tutorialDoneSend = w.send.id
		}
	case paneReceive:
		if w.receive != nil {
			w.tutorialDoneReceive = w.receive.id
		}
	}
	w.mu.Unlock()
	w.repaint()
}
