//go:build windows

package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

// Beam link in the window: a PC on another Wi-Fi joins this PC's private link
// with one copied code, then sends over the direct network with no relay.

func (w *Window) openBeamLink() {
	w.mu.Lock()
	w.beamPicker = false
	w.beamPick = nil
	w.beamPickPage = 0
	w.beamLink = true
	w.mu.Unlock()
	w.setNotice("")
	w.repaint()
}

func (w *Window) closeBeamLink() {
	w.mu.Lock()
	w.beamLink = false
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) copyBeamInvite() {
	w.mu.Lock()
	invite := w.state.Hotspot.Invite
	busy := w.busy != ""
	w.mu.Unlock()
	if busy {
		return
	}
	if invite == "" {
		w.setError("Create the link first.")
		w.repaint()
		return
	}
	if err := native.SetClipboardText(invite); err != nil {
		w.setError("Could not copy the invite. Try again.")
	} else {
		w.setNotice("Invite copied. Paste it on the other PC.")
	}
	w.repaint()
}

// joinBeamLink opens the response body to the sender in the other PC's window
// and keeps the card open when anything fails, so the message and the Paste
// invite button stay in the same place.
func (w *Window) joinBeamLink() {
	w.mu.Lock()
	busy := w.busy != ""
	w.mu.Unlock()
	if busy {
		return
	}
	code, err := native.ClipboardText()
	code = strings.TrimSpace(code)
	if err != nil {
		w.setError("The clipboard is busy. Copy the invite again, then try Paste invite.")
		w.repaint()
		return
	}
	if !strings.HasPrefix(code, "HDB1|") {
		w.setError("No Beam invite is on the clipboard. On the other PC press Copy invite, then press Paste invite here.")
		w.repaint()
		return
	}
	w.setBusy("Joining the link…")
	go func() {
		_, err := w.postTimeout("/api/beam/link/join", map[string]string{"invite": code}, 60*time.Second)
		w.mu.Lock()
		w.busy = ""
		if err != nil {
			w.mu.Unlock()
			w.setError(err.Error())
			w.fetch()
			w.repaint()
			return
		}
		hostName := ""
		if w.state.Beam.Link != nil {
			hostName = w.state.Beam.Link.HostName
		}
		w.beamLink = false
		w.mu.Unlock()
		if hostName != "" {
			w.setNotice("Joined the link. " + hostName + " is now in Send.")
		} else {
			w.setNotice("Joined the link. The other PC is now in Send.")
		}
		w.fetch()
		w.repaint()
	}()
}

func (w *Window) leaveBeamLink() {
	w.mu.Lock()
	busy := w.busy != ""
	w.mu.Unlock()
	if busy {
		return
	}
	w.setBusy("Leaving the link…")
	go func() {
		_, err := w.postTimeout("/api/beam/link/leave", nil, 25*time.Second)
		w.mu.Lock()
		w.busy = ""
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		} else {
			w.setNotice("Left the Wi-Fi link. This PC is back on its own network.")
		}
		w.fetch()
		w.repaint()
	}()
}

// beamLinkDialog is the one card for "the other PC is on another Wi-Fi". It
// tells the host side (create, copy) and the joining side (paste) apart by
// state, so each PC only sees the action it has to press.
func (w *Window) beamLinkDialog(hdc uintptr, width, height int32, state snapshot, busy string) {
	const cardW = int32(480)
	joined := state.Beam.Link != nil
	ready := state.Hotspot.State == "on" && state.Hotspot.Invite != ""
	unavailable := !state.Hotspot.Available && state.Hotspot.State != "on"
	locked := busy != ""

	cardH := int32(396)
	switch {
	case joined:
		cardH = 324
	case ready:
		cardH = 452
	}
	left := (width - cardW) / 2
	if left < 16 {
		left = 16
	}
	top := (height - cardH) / 2
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + cardW, top + cardH}
	w.region("beam-link", card)
	raisedPanel(hdc, card, paper2, accentSoft, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)
	innerW := cardW - 52
	x := card.left + 26
	right := card.right - 26

	eyebrow := "BEAM LINK · DIFFERENT WI-FI"
	heading := "Send to a PC on another network"
	if joined {
		eyebrow = "BEAM LINK · CONNECTED"
		heading = "Linked to " + state.Beam.Link.HostName
	} else if ready {
		eyebrow = "BEAM LINK · READY"
		heading = "Send to a PC anywhere"
	}
	drawText(hdc, eyebrow, rect{x, card.top + 18, right, card.top + 34},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, fitText(hdc, heading, w.fonts.mid, innerW),
		rect{x, card.top + 38, right, card.top + 76}, w.fonts.mid, ink, dtSingleLine|dtVCenter|dtNoPrefix)

	switch {
	case joined:
		sub := fitText(hdc, "Private Wi-Fi link · "+state.Beam.Link.SSID, w.fonts.small, innerW)
		drawText(hdc, sub, rect{x, card.top + 78, right, card.top + 98}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		body := "This PC is on the link. Drop files, then pick the other PC in Send."
		drawText(hdc, fitText(hdc, body, w.fonts.body, innerW),
			rect{x, card.top + 116, right, card.top + 144}, w.fonts.body, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		note := "The other PC appears in Send as soon as it joins. Files stay on the link."
		drawText(hdc, note, rect{x, card.top + 150, right, card.top + 192},
			w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)
		w.linkDialogButtons(hdc, card, locked, []linkButton{
			{id: "beam:link:leave", label: "Leave link", primary: false, wide: 116},
			{id: "beam:link:close", label: "Done", primary: true, wide: 100},
		})

	case ready:
		// Credentials in one quiet panel: the invite is the main path, this
		// is the fallback for joining from Windows' own Wi-Fi menu.
		box := rect{x, card.top + 108, right, card.top + 166}
		panel(hdc, box, paper, rule, 10)
		drawText(hdc, "Wi-Fi", rect{box.left + 14, box.top + 6, box.left + 70, box.top + 28},
			w.fonts.smallBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, fitText(hdc, state.Hotspot.SSID, w.fonts.monoBold, box.right-box.left-90),
			rect{box.left + 76, box.top + 6, box.right - 14, box.top + 28}, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, "Pass", rect{box.left + 14, box.top + 30, box.left + 70, box.top + 52},
			w.fonts.smallBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		drawText(hdc, fitText(hdc, state.Hotspot.Password, w.fonts.monoBold, box.right-box.left-90),
			rect{box.left + 76, box.top + 30, box.right - 14, box.top + 52}, w.fonts.monoBold, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)

		step1 := fitText(hdc, "1  On the other PC: HandDrop → Beam link → Paste invite.", w.fonts.small, innerW)
		drawText(hdc, step1, rect{x, card.top + 180, right, card.top + 200}, w.fonts.small, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		step2 := fitText(hdc, "2  Drop files here, then pick that PC in Send.", w.fonts.small, innerW)
		drawText(hdc, step2, rect{x, card.top + 204, right, card.top + 224}, w.fonts.small, ink, dtSingleLine|dtVCenter|dtNoPrefix)

		linked := 0
		for _, peer := range state.Beam.Peers {
			if peer.Link {
				linked++
			}
		}
		status := "Waiting for the other PC to join…"
		color := accent
		if linked == 1 {
			status = "1 PC joined the link. Pick it in Send."
		} else if linked > 1 {
			status = fmt.Sprintf("%d PCs joined the link. Pick them in Send.", linked)
		}
		drawText(hdc, fitText(hdc, status, w.fonts.bodyBold, innerW),
			rect{x, card.top + 236, right, card.top + 260}, w.fonts.bodyBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
		note := "Copy invite includes the Wi-Fi name, password and this PC's address. The code works only while this link is on."
		drawText(hdc, note, rect{x, card.top + 268, right, card.top + 318},
			w.fonts.small, muted, dtWordBreak|dtNoPrefix)
		stopWide := textWidth(hdc, "Stop link", w.fonts.smallBold)
		if locked || joined {
			drawText(hdc, "Stop link", rect{x, card.bottom - 52, x + stopWide, card.bottom - 26},
				w.fonts.smallBold, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		} else {
			w.textButton(hdc, "hotspot:stop", rect{x, card.bottom - 55, x + stopWide, card.bottom - 26}, "Stop link")
		}
		w.linkDialogButtons(hdc, card, locked, []linkButton{
			{id: "beam:link:close", label: "Close", primary: false, wide: 92},
			{id: "beam:link:copy", label: "Copy invite", primary: true, wide: 140},
		})

	default:
		sub := "A private Wi-Fi just for your PCs. No internet, no cloud."
		if unavailable {
			sub = "The other PC can host the link; this PC can still join it."
		}
		drawText(hdc, fitText(hdc, sub, w.fonts.small, innerW),
			rect{x, card.top + 78, right, card.top + 98}, w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
		body := "Start here on one PC, or paste the invite you copied on the other PC. Files go straight between the PCs."
		drawText(hdc, body, rect{x, card.top + 114, right, card.top + 166},
			w.fonts.body, ink, dtWordBreak|dtNoPrefix)
		step1 := fitText(hdc, "1  This PC: Create link, then Copy invite.", w.fonts.small, innerW)
		drawText(hdc, step1, rect{x, card.top + 180, right, card.top + 200}, w.fonts.small, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		step2 := fitText(hdc, "2  Other PC: HandDrop → Beam link → Paste invite.", w.fonts.small, innerW)
		drawText(hdc, step2, rect{x, card.top + 204, right, card.top + 224}, w.fonts.small, ink, dtSingleLine|dtVCenter|dtNoPrefix)
		if note := state.Hotspot.Note; note != "" {
			drawText(hdc, fitText(hdc, note, w.fonts.small, innerW),
				rect{x, card.top + 234, right, card.top + 254}, w.fonts.small, inkSoft, dtSingleLine|dtVCenter|dtNoPrefix)
		}
		createLabel := "Create link"
		if state.Hotspot.State == "starting" || state.Hotspot.State == "stopping" || locked {
			createLabel = "Working…"
		}
		if unavailable {
			createLabel = "Not available"
		}
		createEnabled := !unavailable && !locked && state.Hotspot.State != "starting" && state.Hotspot.State != "stopping"
		w.linkDialogCancel(hdc, card, "Close")
		create := rect{right - 132, card.bottom - 60, right, card.bottom - 20}
		paste := rect{create.left - 12 - 128, create.top, create.left - 12, create.bottom}
		w.linkDialogButton(hdc, "beam:link:join", paste, "Paste invite", false, locked)
		w.linkDialogButton(hdc, "beam:link:create", create, createLabel, true, !createEnabled)
	}
}

type linkButton struct {
	id      string
	label   string
	primary bool
	wide    int32
}

// linkDialogButtons lays the right-aligned pair every state ends with, using
// the same quiet Cancel text on the left so the primary action never moves.
func (w *Window) linkDialogButtons(hdc uintptr, card rect, locked bool, buttons []linkButton) {
	right := card.right - 26
	buttonY := card.bottom - 60
	buttonBottom := card.bottom - 20
	x := right
	for index := len(buttons) - 1; index >= 0; index-- {
		item := buttons[index]
		wide := item.wide
		if wide == 0 {
			wide = textWidth(hdc, item.label, w.fonts.bodyBold) + 36
		}
		box := rect{x - wide, buttonY, x, buttonBottom}
		w.linkDialogButton(hdc, item.id, box, item.label, item.primary, locked)
		x = box.left - 10
	}
}

func (w *Window) linkDialogCancel(hdc uintptr, card rect, label string) {
	buttonY := card.bottom - 60
	buttonBottom := card.bottom - 20
	wide := textWidth(hdc, label, w.fonts.bodyBold) + 36
	box := rect{card.left + 26, buttonY, card.left + 26 + wide, buttonBottom}
	if w.hover == "beam:link:close" {
		w.button(hdc, "beam:link:close", box, label, false)
		return
	}
	panel(hdc, box, paper2, ruleStrong, buttonRadius)
	drawText(hdc, label, rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, ink,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit("beam:link:close", box)
}

func (w *Window) linkDialogButton(hdc uintptr, id string, box rect, label string, primary, disabled bool) {
	if disabled {
		background, text, border := paper3, muted, rule
		if primary {
			background, text, border = accentWash, accentSoft, accentSoft
		}
		panel(hdc, box, background, border, buttonRadius)
		drawText(hdc, fitText(hdc, label, w.fonts.bodyBold, box.right-box.left-20),
			rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, text,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		return
	}
	w.button(hdc, id, box, label, primary)
}
