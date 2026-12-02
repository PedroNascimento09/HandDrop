//go:build windows

package appui

import (
	"fmt"
	"strings"
)

// connectionView is the bit of a transport state a person needs to see. The
// window keeps it separate from paint code so the same phase rule can be
// checked without a display.
type connectionView struct {
	label  string
	detail string
	live   bool
	paused bool
}

func dropConnectionView(batch *drop) connectionView {
	if batch == nil {
		return connectionView{label: "READY TO CONNECT", detail: "Scan the code with your phone."}
	}
	phase := batch.connection.Phase
	switch {
	case phase == "" && batch.done:
		phase = "done"
	case phase == "" && batch.claims > 0:
		phase = "handoff"
	case phase == "" && batch.scanned:
		phase = "connected"
	case phase == "":
		phase = "waiting"
	}
	transport := batch.connection.Transport
	if transport == "" && phase != "waiting" {
		transport = "local"
	}
	view := connectionViewFor(phase, transport)
	if phase == "done" {
		// This direction is PC to phone. "Saved on this PC" belongs to the
		// receive path and would be actively wrong here.
		view.label = "READY ON PHONE"
		view.detail = "The phone page is ready."
	} else if phase == "handoff" && batch.total > 0 && batch.sent > 0 {
		percent := int(batch.sent * 100 / batch.total)
		if percent > 100 {
			percent = 100
		}
		view.detail = fmt.Sprintf("%d%% transferred to your phone.", percent)
	}
	return view
}

func receiveConnectionView(request *request) connectionView {
	if request == nil {
		return connectionView{label: "READY TO CONNECT", detail: "Scan the code with your phone."}
	}
	phase := request.connection.Phase
	switch {
	case phase == "":
		switch request.state {
		case "done":
			phase = "done"
		case "pending":
			phase = "ready"
		case "sending":
			phase = "transferring"
		case "open", "":
			if len(request.files) > 0 {
				phase = "ready"
			} else if request.scanned {
				phase = "connected"
			} else {
				phase = "waiting"
			}
		}
	}
	transport := request.connection.Transport
	if transport == "" && phase != "waiting" {
		transport = "local"
	}
	return connectionViewFor(phase, transport)
}

func connectionViewFor(phase, transport string) connectionView {
	switch phase {
	case "connected":
		return connectionView{
			label:  "CONNECTED · " + transportLabel(transport),
			detail: transportDetail(transport),
			live:   true,
		}
	case "handoff":
		return connectionView{
			label:  "HANDING OFF",
			detail: "Your phone is saving the photos.",
			live:   true,
		}
	case "transferring":
		return connectionView{
			label:  "RECEIVING PHOTOS",
			detail: "Keep the phone page open.",
			live:   true,
		}
	case "ready":
		return connectionView{
			label:  "PHOTOS RECEIVED",
			detail: "Ready to save on this PC.",
			live:   true,
		}
	case "done":
		return connectionView{
			label:  "SAVED ON THIS PC",
			detail: "The hand-off is complete.",
			live:   true,
		}
	default:
		return connectionView{
			label:  "READY TO CONNECT",
			detail: "Scan the code with your phone.",
		}
	}
}

func transportLabel(transport string) string {
	switch strings.ToLower(transport) {
	case "hotspot":
		return "HANDDROP HOTSPOT"
	default:
		return "LOCAL NETWORK"
	}
}

func transportDetail(transport string) string {
	switch strings.ToLower(transport) {
	case "hotspot":
		return "Direct over the HandDrop network."
	default:
		return "Direct over your local network."
	}
}

// dropConnectionHint is the quiet line under the status: a deadline while the
// code waits, and an instruction once the phone has it open.
func dropConnectionHint(batch *drop) string {
	if batch == nil {
		return ""
	}
	if batch.done {
		return "HAND-OFF COMPLETE"
	}
	if batch.scanned {
		// With several photos, the useful number is how many already reached
		// the gallery; it answers "is it working?" without a second screen.
		if batch.claims > 0 && batch.count > 1 {
			return fmt.Sprintf("%d OF %d SAVED", batch.claims, batch.count)
		}
		return "KEEP THE PHONE PAGE OPEN UNTIL SAVED"
	}
	return strings.ToUpper(countdown(batch.expires))
}

func receiveConnectionHint(request *request) string {
	if request == nil {
		return ""
	}
	switch request.state {
	case "done":
		return "HAND-OFF COMPLETE"
	case "pending":
		return "SAVE OR IGNORE ON THIS PC"
	case "sending":
		return "KEEP THE PHONE PAGE OPEN"
	}
	if request.scanned {
		return "CHOOSE PHOTOS ON YOUR PHONE"
	}
	return strings.ToUpper(countdown(request.expires))
}

// connectionStrip paints the one status a person needs, with the same shape in
// both directions. Green marks a live path; the neutral room is used only
// while the code is still waiting to be scanned.
func (w *Window) connectionStrip(hdc uintptr, box rect, view connectionView) {
	background, border, labelColor, dot := paper3, rule, muted, muted
	if view.paused {
		// Paused is a deliberate state, not a dead one: the brass treatment
		// and the two bars keep it from reading as "still connecting".
		background, border, labelColor, dot = accentWash, accentSoft, accent, accent
	} else if view.live {
		background, border, labelColor, dot = accentWash, accentSoft, accent, accent
	}
	panel(hdc, box, background, border, 10)
	if view.paused {
		bar := max32(2, devicePixels(2, gdiZoom))
		fill(hdc, rect{box.left + 13, box.centerY() - 5, box.left + 13 + bar, box.centerY() + 5}, dot)
		fill(hdc, rect{box.left + 18, box.centerY() - 5, box.left + 18 + bar, box.centerY() + 5}, dot)
	} else {
		circle(hdc, box.left+16, box.centerY(), 4, dot)
	}
	textLeft := box.left + 28
	drawText(hdc, view.label,
		rect{textLeft, box.top + 5, box.right - 12, box.top + 22},
		w.fonts.monoBold, labelColor, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawText(hdc, view.detail,
		rect{textLeft, box.top + 22, box.right - 12, box.top + 41},
		w.fonts.small, inkSoft, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	w.mark("connection-live", boolValue(view.live))
	w.mark("connection-paused", boolValue(view.paused))
}
