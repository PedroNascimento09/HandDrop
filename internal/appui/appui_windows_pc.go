//go:build windows

package appui

import "fmt"

// pcPane is the same-Wi-Fi page for sending to another PC. It lists the
// HandDrop PCs found on the network as whole-row buttons, offers the multi-PC
// chooser, shows the state of PC transfers and keeps the Beam link one click
// away for the case where the two PCs are not on the same Wi-Fi.
func (w *Window) pcPane(hdc uintptr, box rect, state snapshot, busy string, send *drop, beamZip bool) {
	total := box.right - box.left
	width := total
	if width > 1040 {
		width = 1040
	}
	left := box.left + (total-width)/2
	right := left + width

	const headerH int32 = 112
	const maxCardH int32 = 420
	room := box.bottom - box.top
	cardH := int32(maxCardH)
	if room-headerH < cardH {
		cardH = room - headerH
	}
	if cardH < 220 {
		cardH = 220
	}
	shift := int32(0)
	if room > headerH+cardH+16 {
		shift = (room - headerH - cardH) / 2
	}
	top := box.top + shift

	fill(hdc, rect{left, top + 6, left + 22, top + 8}, accent)
	drawText(hdc, "PC TO PC · SAME WI-FI", rect{left + 30, top, right, top + 18}, w.fonts.smallBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Send to another PC", rect{left, top + 22, right, top + 68}, w.fonts.display, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Choose the PC, then the files.", rect{left, top + 74, right, top + 98}, w.fonts.body, inkSoft,
		dtSingleLine|dtVCenter|dtNoPrefix)

	const gap int32 = 28
	colW := (width - gap) / 2
	cardTop := top + headerH
	leftCard := rect{left, cardTop, left + colW, cardTop + cardH}
	rightCard := rect{left + colW + gap, cardTop, right, cardTop + cardH}
	w.pcNearbyCard(hdc, leftCard, state)
	w.pcTransfersCard(hdc, rightCard, state, beamZip)
}

// pcNearbyCard lists the HandDrop PCs on this Wi-Fi.
func (w *Window) pcNearbyCard(hdc uintptr, card rect, state snapshot) {
	raisedPanel(hdc, card, white, rule, 18)
	const pad int32 = 20
	innerL := card.left + pad
	innerR := card.right - pad
	eyebrow := rect{innerL, card.top + 18, innerR, card.top + 34}
	drawText(hdc, "NEARBY PCs", eyebrow, w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)

	peers := state.Beam.Peers
	if len(peers) > 1 {
		label := "Choose…"
		wide := textWidth(hdc, label, w.fonts.smallBold)
		w.textButton(hdc, "beam:choose", rect{innerR - wide, eyebrow.top - 2, innerR, eyebrow.bottom + 2}, label)
	}

	listTop := card.top + 48
	footerTop := card.bottom - 48
	if len(peers) == 0 {
		drawText(hdc, "No HandDrop PC nearby yet.", rect{innerL, listTop + 4, innerR, listTop + 56}, w.fonts.mid, ink,
			dtWordBreak|dtNoPrefix)
		// The list is never a one-time snapshot: the server keeps asking the
		// network every second, so say that the search is still running.
		searching := fitText(hdc, "Looking for PCs on this Wi-Fi…", w.fonts.smallBold, innerR-innerL)
		drawText(hdc, searching, rect{innerL, listTop + 58, innerR, listTop + 80}, w.fonts.smallBold, accent,
			dtSingleLine|dtVCenter|dtNoPrefix)
		empty := "Another PC? Open HandDrop there on the same Wi-Fi."
		if state.DiscoveryNote != "" {
			// Say why the list is empty instead of promising a discovery that
			// this network blocks.
			empty = state.DiscoveryNote
		}
		drawText(hdc, empty, rect{innerL, listTop + 84, innerR, listTop + 158},
			w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)
	} else {
		const rowH int32 = 42
		const rowGap int32 = 8
		maxRows := int((footerTop - 10 - listTop) / (rowH + rowGap))
		if maxRows < 1 {
			maxRows = 1
		}
		shown := peers
		if len(shown) > maxRows {
			shown = shown[:maxRows]
		}
		y := listTop
		for _, peer := range shown {
			row := rect{innerL, y, innerR, y + rowH}
			id := "beam:peer:" + peer.ID
			background, border, color := paper2, rule, ink
			if w.hover == id {
				background, border, color = accentWash, accent, accent
			}
			panel(hdc, row, background, border, 10)
			// A paired PC keeps a small Forget button on its row so the list
			// can be cleaned up without opening another screen.
			nameLimit := row.right - row.left - 84
			rowHit := row
			removable := peer.Paired || peer.Manual
			if removable {
				forgetWide := textWidth(hdc, "Forget", w.fonts.smallBold) + 8
				nameLimit -= forgetWide
				rowHit.right = row.right - forgetWide - 14
			}
			name := fitText(hdc, peerRowText(peer, peers), w.fonts.bodyBold, nameLimit)
			drawText(hdc, name, rect{row.left + 14, row.top, rowHit.right, row.bottom}, w.fonts.bodyBold, color,
				dtSingleLine|dtVCenter|dtNoPrefix)
			w.hit(id, rowHit)
			if removable {
				forgetWide := textWidth(hdc, "Forget", w.fonts.smallBold) + 8
				w.textButton(hdc, "beam:forget:"+peer.ID, rect{row.right - forgetWide - 8, row.top + 8, row.right - 8, row.bottom - 8}, "Forget")
			} else {
				arrowX, arrowY := row.right-20, row.centerY()
				drawArrow(hdc, arrowX, arrowY, color, background)
			}
			y += rowH + rowGap
		}
		if len(peers) > len(shown) || len(peers) > 2 {
			drawText(hdc, "More PCs on this Wi-Fi", rect{innerL, y + 2, innerR, y + 22}, w.fonts.small, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
		}
	}

	fill(hdc, rect{innerL, footerTop, innerR, footerTop + 1}, rule)
	label := "Different Wi-Fi? Beam link"
	wide := textWidth(hdc, label, w.fonts.smallBold)
	w.textButton(hdc, "beam:link:open", rect{innerL, footerTop + 10, innerL + wide, footerTop + 38}, label)
	// The address entry is the fallback when mDNS cannot find the other PC.
	// It shares the footer and clips cleanly in a long translation.
	if room := innerR - (innerL + wide + 14); room > 48 {
		addLabel := fitText(hdc, "Add PC by address", w.fonts.smallBold, room)
		if addLabel != "" {
			addWide := textWidth(hdc, addLabel, w.fonts.smallBold)
			w.textButton(hdc, "beam:add", rect{innerR - addWide, footerTop + 10, innerR, footerTop + 38}, addLabel)
		}
	}
}

// pcTransfersCard shows what is going to other PCs right now, or the one
// sentence that explains the flow before a PC is picked.
func (w *Window) pcTransfersCard(hdc uintptr, card rect, state snapshot, beamZip bool) {
	raisedPanel(hdc, card, white, rule, 18)
	const pad int32 = 20
	innerL := card.left + pad
	innerR := card.right - pad
	drawText(hdc, "SEND TO ANOTHER PC", rect{innerL, card.top + 18, innerR, card.top + 34}, w.fonts.monoBold, accent,
		dtSingleLine|dtVCenter|dtNoPrefix)

	// The delivery format sits at the foot of the card: loose originals with
	// folders kept by default, or one ZIP file when the tick is on. It is a
	// choice for this PC's sends and stays visible with or without jobs.
	footerTop := card.bottom - 40
	fill(hdc, rect{innerL, footerTop, innerR, footerTop + 1}, rule)
	check := rect{innerL, footerTop + 12, innerL + 16, footerTop + 28}
	zipLabel := fitText(hdc, "Send as ZIP", w.fonts.smallBold, innerR-(check.right+8))
	zipWide := textWidth(hdc, zipLabel, w.fonts.smallBold)
	zipHit := rect{innerL, footerTop + 5, check.right + 8 + zipWide, footerTop + 35}
	if w.hover == "beam:zip" {
		fill(hdc, zipHit, accentWash)
	}
	if beamZip {
		panel(hdc, check, accent, accent, 4)
		drawTick(hdc, rect{check.left + 4, check.top + 4, check.right - 4, check.bottom - 4}, paper,
			max32(1, devicePixels(2, gdiZoom)))
	} else {
		stroke(hdc, check, ruleStrong, max32(1, devicePixels(1, gdiZoom)), 0, 4)
	}
	drawText(hdc, zipLabel, rect{check.right + 8, footerTop + 8, innerR, footerTop + 32}, w.fonts.smallBold, ink,
		dtSingleLine|dtVCenter|dtNoPrefix)
	w.hit("beam:zip", zipHit)

	jobs := state.Beam.Outbound
	if len(jobs) == 0 {
		y := card.top + 48
		drawText(hdc, "Pick a PC, then the files.", rect{innerL, y, innerR, y + 48}, w.fonts.mid, ink,
			dtWordBreak|dtNoPrefix)
		body := "HandDrop opens the file chooser and sends straight over Wi-Fi. The other PC accepts once. Or drop files and folders on a PC."
		drawText(hdc, body, rect{innerL, y + 54, innerR, footerTop - 10}, w.fonts.body, inkSoft, dtWordBreak|dtNoPrefix)
		return
	}

	const rowH int32 = 52
	maxRows := int((footerTop - 8 - (card.top + 44)) / rowH)
	if maxRows < 1 {
		maxRows = 1
	}
	ordered := make([]outboundBeam, 0, len(jobs))
	for index := len(jobs) - 1; index >= 0 && len(ordered) < maxRows; index-- {
		ordered = append(ordered, jobs[index])
	}
	y := card.top + 46
	for index, job := range ordered {
		if index > 0 {
			fill(hdc, rect{innerL, y, innerR, y + 1}, rule)
		}
		name := fitText(hdc, job.PeerName, w.fonts.bodyBold, innerR-innerL-140)
		drawText(hdc, name, rect{innerL, y + 6, innerR - 130, y + 28}, w.fonts.bodyBold, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		status, color := beamJobStatus(job)
		status = fitText(hdc, status, w.fonts.small, innerR-innerL-70)
		drawText(hdc, status, rect{innerL, y + 29, innerR - 60, y + 45}, w.fonts.small, color,
			dtSingleLine|dtVCenter|dtNoPrefix)
		if job.State == "sending" && job.Total > 0 {
			percent := job.Sent * 100 / job.Total
			if percent > 100 {
				percent = 100
			}
			drawText(hdc, fmt.Sprintf("%d%%", percent), rect{innerR - 56, y + 29, innerR, y + 45}, w.fonts.monoBold, accent,
				dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
			track := rect{innerR - 96, y + 14, innerR, y + 18}
			panel(hdc, track, paper3, paper3, 2)
			fill(hdc, rect{track.left, track.top, track.left + int32(int64(track.right-track.left)*percent/100), track.bottom}, accent)
		}
		y += rowH
	}
}

// beamJobStatus is the short line under one PC in the transfers card.
func beamJobStatus(job outboundBeam) (string, uintptr) {
	switch job.State {
	case "done":
		return "Sent.", accent
	case "refused":
		return "Refused.", bad
	case "failed":
		// Say why it failed when the server knows: a firewall, a missing
		// Accept or an out-of-date PC need different actions from the person.
		if job.Error != "" {
			return job.Error, bad
		}
		return "Could not send.", bad
	case "sending":
		return "Sending…", accent
	case "offering", "waiting":
		return "Waiting for Accept on the other PC…", muted
	}
	return "Waiting…", muted
}
