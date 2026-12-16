//go:build windows

package appui

import (
	"fmt"
	"strings"
)

// Update, PIN and direct-link dialogs.

func (w *Window) updateDialog(hdc uintptr, width, height int32, info updateInfo, progress downloadState) {
	stage := progress.Stage
	ready := progress.Ready || stage == "ready"
	failed := stage == "failed"
	showBar := stage == "checking" || stage == "starting" || stage == "downloading" ||
		stage == "verifying" || ready

	dialogH := int32(246)
	if showBar {
		dialogH = 302
	}
	const dialogW = int32(424)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	card := rect{left, top, left + dialogW, top + dialogH}
	raisedPanel(hdc, card, paper2, accentSoft, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	heading := "UPDATE READY"
	switch {
	case ready:
		heading = "READY TO RESTART"
	case failed:
		heading = "UPDATE FAILED"
	case stage == "restarting":
		heading = "RESTARTING HANDDROP"
	case showBar:
		heading = "DOWNLOADING UPDATE"
	}
	drawText(hdc, heading, rect{card.left + 26, card.top + 20, card.right - 92, card.top + 36},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "HandDrop "+info.Version, rect{card.left + 26, card.top + 42, card.right - 90, card.top + 78},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "CURRENT  v"+info.Current, rect{card.left + 26, card.top + 82, card.right - 90, card.top + 98},
		w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	brandMark(hdc, rect{card.right - 78, card.top + 22, card.right - 32, card.top + 60})

	body := "A newer build is ready to install. Your files, settings and shortcuts stay exactly where they are."
	switch {
	case failed:
		body = progress.Error
		if body == "" {
			body = "The update could not be downloaded. Check the connection and try again."
		}
	case ready:
		body = "The installer is downloaded and verified. Restart HandDrop to finish the update."
	case stage == "restarting":
		body = "HandDrop is restarting into the new build. This window will close in a moment."
	case showBar:
		body = "Keep HandDrop open. The installer is verified before it runs; you choose when to restart."
	}
	drawText(hdc, body, rect{card.left + 26, card.top + 108, card.right - 26, card.top + 158},
		w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)

	if showBar {
		fill(hdc, rect{card.left + 26, card.top + 168, card.right - 26, card.top + 169}, rule)
		bar := rect{card.left + 26, card.top + 174, card.right - 26, card.top + 182}
		panel(hdc, bar, paper, rule, 4)
		fraction := 0.0
		if progress.Total > 0 {
			fraction = float64(progress.Downloaded) / float64(progress.Total)
		}
		if ready || stage == "verifying" {
			fraction = 1
		}
		if fraction > 1 {
			fraction = 1
		}
		if fraction > 0 {
			w := int32(float64(bar.right-bar.left) * fraction)
			if w < 2 {
				w = 2
			}
			fill(hdc, rect{bar.left + 1, bar.top + 1, bar.left + 1 + w, bar.bottom - 1}, accent)
		}
		label := humanSize(progress.Downloaded) + " downloaded"
		switch {
		case ready:
			label = "Downloaded and verified · " + humanSize(progress.Total)
		case stage == "verifying":
			label = "Verifying the installer · " + humanSize(progress.Total)
		case stage == "checking" || stage == "starting":
			label = "Checking the release…"
		case progress.Total > 0:
			label = humanSize(progress.Downloaded) + " of " + humanSize(progress.Total)
		}
		drawText(hdc, label, rect{card.left + 26, card.top + 186, card.right - 26, card.top + 202},
			w.fonts.mono, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	}

	button := rect{card.left + 26, card.bottom - 62, card.left + 176, card.bottom - 22}
	switch {
	case ready:
		w.button(hdc, "update:restart", button, "Restart now", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Later")
	case failed:
		w.button(hdc, "update:now", button, "Try again", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Not now")
	case stage == "restarting":
		panel(hdc, button, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "RESTARTING…", rect{button.left, button.top, button.right, button.bottom},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case showBar:
		panel(hdc, button, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "DOWNLOADING…", rect{button.left, button.top, button.right, button.bottom},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	default:
		w.button(hdc, "update:now", button, "Update now", true)
		w.textButton(hdc, "update:later", rect{button.right + 24, button.top, button.right + 126, button.bottom}, "Not now")
	}
}

// hotspotDialog is the direct-network join card. It owns the one second QR a
// phone needs when there is no shared router: join the private network first,
// then scan the ordinary HandDrop code. Keeping it modal avoids putting two
// legends and two codes on the send card at the same time.
// pinDialog is the six-box PIN editor. It is a card of its own instead of a
// block grown inside the Security row: at the minimum window height that row
// has no room left under it, and the boxes used to spill over the card and the
// footer. Centred on the window it fits every size the layout allows.

func (w *Window) pinDialog(hdc uintptr, width, height int32, pin string, invalid bool) {
	const dialogW, dialogH = int32(420), int32(226)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 0 || top < 0 {
		return
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	w.region("pin-dialog", card)
	raisedPanel(hdc, card, paper2, ruleStrong, 18)

	mark, border := accent, ruleStrong
	hint, hintInk := "Six digits. Your phone asks for it before it can connect.", muted
	if invalid {
		mark, border = bad, bad
		hint, hintInk = "That PIN is already in use. Choose another one.", bad
	}
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, mark)
	drawText(hdc, "NEW PIN", rect{card.left + 28, card.top + 22, card.right - 28, card.top + 38},
		w.fonts.monoBold, mark, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, hint, rect{card.left + 28, card.top + 42, card.right - 28, card.top + 68},
		w.fonts.body, hintInk, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	// Six boxes say "six digits" without a sentence; the next empty box holds
	// the caret, so the field reads as ready for the keyboard.
	const boxWidth, boxHeight, gap = int32(46), int32(48), int32(10)
	boxesLeft := card.left + (dialogW-(6*boxWidth+5*gap))/2
	boxesTop := card.top + 84
	for i := int32(0); i < 6; i++ {
		cell := rect{boxesLeft + i*(boxWidth+gap), boxesTop, boxesLeft + i*(boxWidth+gap) + boxWidth, boxesTop + boxHeight}
		edge := border
		if i == int32(len(pin)) {
			edge = mark
		}
		panel(hdc, cell, paper2, edge, 2)
		switch {
		case i < int32(len(pin)):
			discAA(hdc, devicePixels(cell.left+23, gdiZoom), devicePixels(cell.top+24, gdiZoom),
				max32(1, devicePixels(5, gdiZoom)), mark)
		case i == int32(len(pin)):
			fill(hdc, rect{cell.left + 22, cell.top + 12, cell.left + 24, cell.bottom - 12}, mark)
		}
	}
	// The proof reads its geometry from these marks instead of copying the
	// numbers above, so a redesign moves the check with it.
	w.mark("pin-boxes-left", boxesLeft)
	w.mark("pin-boxes-top", boxesTop)
	w.mark("pin-box-width", boxWidth)
	w.mark("pin-box-height", boxHeight)
	w.mark("pin-box-gap", gap)
	w.region("pin-boxes", rect{boxesLeft, boxesTop, boxesLeft + 6*(boxWidth+gap) - gap, boxesTop + boxHeight})

	saveRight := card.right - 28
	saveTop := boxesTop + boxHeight + 24
	// Button widths follow their labels: translations like "PIN speichern" or
	// "Сохранить PIN-код" are wider than the English pair.
	saveWide := textWidth(hdc, "Save PIN", w.fonts.bodyBold) + 28
	if saveWide < 108 {
		saveWide = 108
	}
	cancelWide := textWidth(hdc, "Cancel", w.fonts.bodyBold) + 28
	if cancelWide < 96 {
		cancelWide = 96
	}
	w.button(hdc, "settings:pin", rect{saveRight - saveWide, saveTop, saveRight, saveTop + 34}, "Save PIN", len(pin) == 6)
	w.button(hdc, "settings:pin-cancel", rect{saveRight - saveWide - 8 - cancelWide, saveTop, saveRight - saveWide - 8, saveTop + 34}, "Cancel", false)
}

func (w *Window) hotspotDialog(hdc uintptr, width, height int32, state snapshot, qr, page *frame, busy string) {
	// The dialog only grows once there are two codes to show; the offer keeps
	// its original, shorter shape.
	status := state.Hotspot
	const dialogW = int32(536)
	dialogH := int32(438)
	if status.State == "on" && status.SSID != "" && status.Password != "" {
		dialogH = 500
	}
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 16 {
		left = 16
	}
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	raisedPanel(hdc, card, paper2, ruleStrong, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	drawText(hdc, "DIRECT LINK", rect{card.left + 28, card.top + 20, card.right - 96, card.top + 38},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Share without a router.", rect{card.left + 28, card.top + 44, card.right - 98, card.top + 80},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)

	shut := rect{card.right - 44, card.top + 14, card.right - 12, card.top + 46}
	if w.hover == "hotspot:close" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("hotspot:close", shut)

	if status.State == "on" && status.SSID != "" && status.Password != "" {
		// Two steps, one card: join the network, then open HandDrop. The second
		// code used to live in another tab, which made a two-step job look like
		// a detour.
		panel(hdc, rect{card.left + 28, card.top + 96, card.right - 28, card.bottom - 64}, paper, rule, 12)
		right := card.left + 180

		drawText(hdc, "1 · JOIN THIS WI-FI", rect{card.left + 48, card.top + 108, card.right - 48, card.top + 126},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		join := rect{card.left + 48, card.top + 132, card.left + 164, card.top + 248}
		panel(hdc, join, white, rule, 8)
		if qr != nil {
			drawFrame(hdc, qr, join.left+4, join.top+4, 108)
		} else {
			drawText(hdc, "PREPARING…", join, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		}
		drawText(hdc, shortenMiddle(status.SSID, 28), rect{right, card.top + 134, card.right - 48, card.top + 162},
			w.fonts.mid, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "PASSWORD", rect{right, card.top + 168, card.right - 48, card.top + 184},
			w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, status.Password, rect{right, card.top + 186, card.right - 48, card.top + 212},
			w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "Point the phone camera at this code and tap Join. Or type the name and password in Wi-Fi settings.",
			rect{right, card.top + 218, card.right - 48, card.top + 250}, w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)

		fill(hdc, rect{card.left + 48, card.top + 262, card.right - 48, card.top + 263}, rule)

		drawText(hdc, "2 · OPEN HANDDROP", rect{card.left + 48, card.top + 272, card.right - 48, card.top + 290},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
		open := rect{card.left + 48, card.top + 296, card.left + 164, card.top + 412}
		panel(hdc, open, white, rule, 8)
		switch {
		case page != nil:
			drawFrame(hdc, page, open.left+4, open.top+4, 108)
		case qr == nil:
			drawText(hdc, "PREPARING…", open, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		default:
			drawText(hdc, "START A CODE\nIN SEND OR\nRECEIVE", rect{open.left + 8, open.top, open.right - 8, open.bottom},
				w.fonts.monoBold, muted, dtWordBreak|dtVCenter|dtCenter|dtNoPrefix)
		}
		address := strings.TrimPrefix(strings.TrimSuffix(state.URL, "/"), "http://")
		if address == "" {
			address = state.Address
		}
		drawText(hdc, shortenMiddle(address, 26), rect{right, card.top + 298, card.right - 48, card.top + 326},
			w.fonts.monoBold, ink, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		drawText(hdc, "Now scan this one: the page opens and the files go straight to this PC. If the phone warns the network has no internet, keep it joined.",
			rect{right, card.top + 332, card.right - 48, card.top + 386}, w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)
		if status.Clients > 0 {
			drawText(hdc, fmt.Sprintf("%d %s on this network", status.Clients, plural(status.Clients, "phone", "phones")),
				rect{right, card.top + 392, card.right - 48, card.top + 412}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtNoPrefix)
		} else {
			// The same slot teaches while the network is still empty; a second
			// code that does not open is almost always the firewall, not the QR.
			drawText(hdc, "Stuck? Allow HandDrop through Windows Firewall.",
				rect{right, card.top + 392, card.right - 48, card.top + 412}, w.fonts.small, muted,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	} else {
		drawText(hdc, "HandDrop can create a private WPA2 Wi-Fi network on this PC. Your phone joins it, then scans the same HandDrop code.",
			rect{card.left + 28, card.top + 104, card.right - 28, card.top + 164}, w.fonts.body, inkSoft,
			dtWordBreak|dtNoPrefix)
		drawText(hdc, "It is for the moment when the phone is not on your router's Wi-Fi: guest network, a different room, or a router the phone cannot join. HandDrop stops the network when you turn it off or quit.",
			rect{card.left + 28, card.top + 172, card.right - 28, card.top + 250}, w.fonts.body, muted,
			dtWordBreak|dtNoPrefix)

		note := status.Note
		if note == "" && status.State == "starting" {
			note = "Windows is bringing the private network up…"
		}
		if note == "" && status.State == "stopping" {
			note = "Windows is taking the private network down…"
		}
		if note != "" {
			panel(hdc, rect{card.left + 28, card.top + 264, card.right - 28, card.top + 300}, paper3, rule, 8)
			drawText(hdc, shortenMiddle(note, 82), rect{card.left + 40, card.top + 268, card.right - 40, card.top + 296},
				w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
		}
	}

	// Same footer grammar as the update slip: one filled action, one escape.
	y := card.bottom - 52
	if status.State == "on" {
		if !status.Owned && !status.Stale {
			panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, paper3, rule, buttonRadius)
			drawText(hdc, "TURN IT OFF FIRST", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, muted,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else if busy != "" {
			panel(hdc, rect{card.left + 28, y, card.left + 196, y + 38}, accentWash, accentSoft, buttonRadius)
			drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 196, y + 38}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		} else {
			w.button(hdc, "hotspot:stop", rect{card.left + 28, y, card.left + 196, y + 38}, "Stop direct link", false)
		}
		w.button(hdc, "hotspot:close", rect{card.left + 208, y, card.left + 332, y + 38}, "Done", true)
		return
	}
	switch {
	case !status.Available:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, paper3, rule, buttonRadius)
		drawText(hdc, "UNAVAILABLE", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case busy == "" && status.State != "starting" && status.State != "stopping":
		w.button(hdc, "hotspot:start", rect{card.left + 28, y, card.left + 206, y + 38}, "Create direct link", true)
	default:
		panel(hdc, rect{card.left + 28, y, card.left + 206, y + 38}, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "WORKING…", rect{card.left + 28, y, card.left + 206, y + 38}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	w.textButton(hdc, "hotspot:close", rect{card.left + 222, y, card.left + 326, y + 38}, "Not now")
}

// masthead is the brand line: the mark, the name, the edition and the status.
