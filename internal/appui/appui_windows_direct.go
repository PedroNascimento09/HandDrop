//go:build windows

package appui

import (
	"fmt"
	"strings"
)

// directPane is the phone-on-another-Wi-Fi page: it turns this PC into a
// private WPA2 Wi-Fi the phone can join, shows the network code and the
// HandDrop code, and lets the person choose send or receive without leaving
// the page. The existing Active Link dialog in Settings reuses the same state.
func (w *Window) directPane(hdc uintptr, box rect, state snapshot, busy string, wifiQR, receiveQR, sendQR *frame) {
	total := box.right - box.left
	width := total
	if width > 880 {
		width = 880
	}
	left := box.left + (total-width)/2
	right := left + width

	status := state.Hotspot
	// Only a network HandDrop can show and stop gets the two-step card. A
	// Windows hotspot owned by someone else stays on the setup card with a
	// plain "turn it off first" notice instead of empty credentials.
	on := status.State == "on" && (status.Owned || status.Stale)

	const headerH int32 = 112
	blockH := int32(288)
	if on {
		blockH = 360
	}
	room := box.bottom - box.top
	shift := int32(0)
	if room > headerH+blockH+16 {
		shift = (room - headerH - blockH) / 2
	}
	top := box.top + shift
	cardW := right - left
	if cardW > 880 {
		cardW = 880
	}

	fill(hdc, rect{left, top + 6, left + 22, top + 8}, accent)
	drawText(hdc, "DIRECT LINK", rect{left + 30, top, right, top + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Share without a router.", rect{left, top + 22, right, top + 68}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "No router? Make a private Wi-Fi for the phone.", rect{left, top + 74, right, top + 98},
		w.fonts.body, inkSoft, dtSingleLine|dtVCenter|dtNoPrefix)

	card := rect{left, top + headerH, left + cardW, top + headerH + blockH}
	if on {
		w.directOnCard(hdc, card, state, busy, wifiQR, receiveQR, sendQR)
		return
	}
	w.directOffCard(hdc, card, state, busy)
}

// directOnCard shows the private Wi-Fi credentials, the two steps and the
// send/receive/stop actions once the network is up.
func (w *Window) directOnCard(hdc uintptr, card rect, state snapshot, busy string, wifiQR, receiveQR, sendQR *frame) {
	status := state.Hotspot
	raisedPanel(hdc, card, white, rule, 18)
	const pad int32 = 24
	innerL := card.left + pad
	innerR := card.right - pad
	split := card.left + 360
	if card.right-card.left < 720 {
		split = card.left + (card.right-card.left)/2 - 4
	}

	// Step 1: join the private Wi-Fi with the phone camera or by typing it.
	col1R := split - 18
	drawText(hdc, "1 · JOIN THIS WI-FI", rect{innerL, card.top + 16, col1R, card.top + 32}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	const qrSide int32 = 156
	join := rect{innerL, card.top + 40, innerL + qrSide, card.top + 40 + qrSide}
	panel(hdc, join, white, rule, 8)
	if wifiQR != nil {
		drawFrame(hdc, wifiQR, join.left+4, join.top+4, qrSide-8)
	} else {
		drawText(hdc, "PREPARING…", join, w.fonts.monoBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	textL := join.right + 14
	drawText(hdc, shortenMiddle(status.SSID, 18), rect{textL, card.top + 42, col1R, card.top + 68}, w.fonts.bodyBold, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, "PASSWORD", rect{textL, card.top + 74, col1R, card.top + 90}, w.fonts.monoBold, muted,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, shortenMiddle(status.Password, 18), rect{textL, card.top + 92, col1R, card.top + 118}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, "Point the phone camera at this code and tap Join. Or type the name and password in Wi-Fi settings.",
		rect{innerL, card.top + 204, col1R, card.top + 264}, w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)
	if status.Clients > 0 {
		drawText(hdc, fmt.Sprintf("%d %s on this network", status.Clients, plural(status.Clients, "phone", "phones")),
			rect{innerL, card.top + 266, col1R, card.top + 282}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
	}

	fill(hdc, rect{split - 1, card.top + 24, split, card.bottom - 68}, rule)

	// Step 2: open HandDrop on the phone. The code shown is whichever page is
	// already waiting; with none, the buttons below start one.
	col2L := split + 16
	drawText(hdc, "2 · OPEN HANDDROP", rect{col2L, card.top + 16, innerR, card.top + 32}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	open := rect{col2L, card.top + 40, col2L + qrSide, card.top + 40 + qrSide}
	panel(hdc, open, white, rule, 8)
	page := receiveQR
	pageLabel := "Files from your phone"
	if page == nil {
		page = sendQR
		pageLabel = "Files for your phone"
	}
	if page != nil {
		drawFrame(hdc, page, open.left+4, open.top+4, qrSide-8)
	} else {
		drawText(hdc, "START A CODE BELOW", rect{open.left + 8, open.top, open.right - 8, open.bottom},
			w.fonts.monoBold, muted, dtWordBreak|dtVCenter|dtCenter|dtNoPrefix)
	}
	pageL := open.right + 14
	if page != nil {
		drawText(hdc, pageLabel, rect{pageL, card.top + 42, innerR, card.top + 68}, w.fonts.bodyBold, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	} else {
		drawText(hdc, "Send or receive", rect{pageL, card.top + 42, innerR, card.top + 68}, w.fonts.bodyBold, ink,
			dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}
	address := strings.TrimPrefix(strings.TrimSuffix(state.URL, "/"), "http://")
	if address == "" {
		address = state.Address
	}
	drawText(hdc, shortenMiddle(address, 26), rect{pageL, card.top + 72, innerR, card.top + 96}, w.fonts.monoBold, ink,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	if status.Clients == 0 {
		drawText(hdc, "Stuck? Allow HandDrop through Windows Firewall.", rect{col2L, card.top + 204, innerR, card.top + 264},
			w.fonts.small, muted, dtWordBreak|dtNoPrefix)
	} else {
		drawText(hdc, "Keep the phone on this Wi-Fi while it sends.", rect{col2L, card.top + 204, innerR, card.top + 264},
			w.fonts.small, muted, dtWordBreak|dtNoPrefix)
	}

	// Footer: one action per direction and the way to stop the network.
	fill(hdc, rect{innerL, card.bottom - 60, innerR, card.bottom - 59}, rule)
	y := card.bottom - 48
	if !status.Owned && !status.Stale {
		panel(hdc, rect{innerL, y, innerL + 206, y + 34}, paper3, rule, buttonRadius)
		drawText(hdc, "TURN IT OFF FIRST", rect{innerL, y, innerL + 206, y + 34}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		return
	}
	sendLabel := "Send files"
	sendWide := textWidth(hdc, sendLabel, w.fonts.bodyBold) + 28
	if sendWide < 108 {
		sendWide = 108
	}
	receiveLabel := "Receive files"
	receiveWide := textWidth(hdc, receiveLabel, w.fonts.bodyBold) + 28
	if receiveWide < 118 {
		receiveWide = 118
	}
	stopLabel := "Stop direct link"
	stopWide := textWidth(hdc, stopLabel, w.fonts.bodyBold) + 28
	if stopWide < 140 {
		stopWide = 140
	}
	// On a narrow card the three buttons share the row; the labels are
	// measured, so a longer translation widens its button instead of clipping.
	if innerL+sendWide+8+receiveWide+12+stopWide > innerR {
		room := innerR - innerL - 20
		scale := float64(room) / float64(sendWide+receiveWide+stopWide)
		sendWide = int32(float64(sendWide) * scale)
		receiveWide = int32(float64(receiveWide) * scale)
		stopWide = int32(float64(stopWide) * scale)
	}
	w.button(hdc, "direct:send", rect{innerL, y, innerL + sendWide, y + 34}, sendLabel, false)
	receiveLeft := innerL + sendWide + 8
	w.button(hdc, "direct:receive", rect{receiveLeft, y, receiveLeft + receiveWide, y + 34}, receiveLabel, false)
	if busy != "" {
		panel(hdc, rect{innerR - 176, y, innerR, y + 34}, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "WORKING…", rect{innerR - 176, y, innerR, y + 34}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	} else {
		w.button(hdc, "hotspot:stop", rect{innerR - stopWide, y, innerR, y + 34}, stopLabel, false)
	}
}

// directOffCard explains the private Wi-Fi and creates it. The note from the
// hotspot service sits in its own strip, so a firewall or driver error keeps
// the same place it has in the Settings dialog.
func (w *Window) directOffCard(hdc uintptr, card rect, state snapshot, busy string) {
	status := state.Hotspot
	raisedPanel(hdc, card, white, rule, 18)
	const pad int32 = 24
	innerL := card.left + pad
	innerR := card.right - pad

	drawText(hdc, "HandDrop can create a private WPA2 Wi-Fi network on this PC. Your phone joins it, then scans the same HandDrop code.",
		rect{innerL, card.top + 16, innerR, card.top + 72}, w.fonts.body, ink, dtWordBreak|dtNoPrefix)
	drawText(hdc, "It is for the moment when the phone is not on your router's Wi-Fi: guest network, a different room, or a router the phone cannot join. HandDrop stops the network when you turn it off or quit.",
		rect{innerL, card.top + 78, innerR, card.top + 152}, w.fonts.body, muted, dtWordBreak|dtNoPrefix)

	note := status.Note
	if note == "" && status.State == "starting" {
		note = "Windows is bringing the private network up…"
	}
	if note == "" && status.State == "stopping" {
		note = "Windows is taking the private network down…"
	}
	if note != "" {
		panel(hdc, rect{innerL, card.top + 158, innerR, card.top + 190}, paper3, rule, 8)
		drawText(hdc, shortenMiddle(note, 82), rect{innerL + 12, card.top + 162, innerR - 12, card.top + 186},
			w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	}

	y := card.bottom - 54
	switch {
	case status.State == "on":
		panel(hdc, rect{innerL, y, innerL + 206, y + 38}, paper3, rule, buttonRadius)
		drawText(hdc, "TURN IT OFF FIRST", rect{innerL, y, innerL + 206, y + 38}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case !status.Available:
		panel(hdc, rect{innerL, y, innerL + 206, y + 38}, paper3, rule, buttonRadius)
		drawText(hdc, "UNAVAILABLE", rect{innerL, y, innerL + 206, y + 38}, w.fonts.monoBold, muted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case busy == "" && status.State != "starting" && status.State != "stopping":
		w.button(hdc, "hotspot:start", rect{innerL, y, innerL + 206, y + 38}, "Create direct link", true)
	default:
		panel(hdc, rect{innerL, y, innerL + 206, y + 38}, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "WORKING…", rect{innerL, y, innerL + 206, y + 38}, w.fonts.monoBold, accent,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
	drawText(hdc, "Stuck? Allow HandDrop through Windows Firewall.", rect{innerL + 226, y, innerR, y + 38},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
}
