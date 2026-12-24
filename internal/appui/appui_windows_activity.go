//go:build windows

package appui

import (
	"fmt"
	"time"
)

// activityLine is the one-line status in the tab row while a transfer is in
// flight: what is moving, how fast, how much is left, and how to cancel it.
// When nothing is moving the line is empty and the tab row shows its normal
// direction hint, so an idle window keeps the layout it always had.
type activityLine struct {
	// label is an English catalogue key; the painter translates it.
	label string
	// value and short are language-neutral (percent, bytes/s and the ~ETA),
	// built from already translated words, so no new catalogue entry is
	// needed for every number combination.
	value string
	short string
	// cancel names what the Cancel link stops ("drop" or "receive"), and id
	// is the code to remove. A Beam job has no cancel link.
	cancel string
	id     string
}

// activityLocked builds the status line from the transfer the window is
// mirroring. It runs with w.mu held, on the copy of the state the frame uses.
func (w *Window) activityLocked(send *drop, request *request, state snapshot, now time.Time) activityLine {
	switch {
	case send != nil && !send.done && send.claims > 0 && send.total > 0:
		value, short := w.transferProgressLocked("send", send.sent, send.total, now)
		return activityLine{label: "Sending…", value: value, short: short, cancel: "drop", id: send.id}
	case request != nil && (request.state == "sending" || (request.uploaded > 0 && request.state == "")):
		uploaded := len(request.files)
		if request.uploaded > uploaded {
			uploaded = request.uploaded
		}
		value := ""
		if request.count > 0 {
			value = fmt.Sprintf("%d/%d", uploaded, request.count)
		} else if uploaded > 0 {
			value = fmt.Sprintf("%d", uploaded)
		}
		return activityLine{label: "RECEIVING FILES", value: value, short: value, cancel: "receive", id: request.id}
	}
	var beamSent, beamTotal int64
	beamSending, beamWaiting := false, false
	for _, job := range state.Beam.Outbound {
		switch job.State {
		case "sending":
			beamSending = true
			beamSent += job.Sent
			beamTotal += job.Total
		case "offering", "waiting":
			beamWaiting = true
		}
	}
	if beamSending && beamTotal > 0 {
		value, short := w.transferProgressLocked("beam", beamSent, beamTotal, now)
		return activityLine{label: "Sending…", value: value, short: short}
	}
	if beamWaiting {
		return activityLine{label: "Waiting for Accept on the other PC…"}
	}
	// Nothing is moving: forget the sampler so the next transfer starts at
	// zero instead of inheriting an old speed.
	w.activityKind = ""
	w.activityRate = 0
	return activityLine{}
}

// transferProgressLocked samples the bytes once every half second or more,
// smooths the rate and writes "45% · 2.1 MB/s · ~12 s". A transfer that stops
// moving drops its rate to zero after three seconds instead of showing an old
// number as if it were still true.
func (w *Window) transferProgressLocked(kind string, sent, total int64, now time.Time) (value, short string) {
	if w.activityKind != kind {
		w.activityKind = kind
		w.activityAt = now
		w.activitySent = sent
		w.activityRate = 0
	}
	if elapsed := now.Sub(w.activityAt); elapsed >= 500*time.Millisecond {
		seconds := elapsed.Seconds()
		if sent > w.activitySent && seconds > 0 {
			instant := float64(sent-w.activitySent) / seconds
			if w.activityRate <= 0 {
				w.activityRate = instant
			} else {
				w.activityRate = 0.55*w.activityRate + 0.45*instant
			}
		} else if elapsed > 3*time.Second {
			w.activityRate = 0
		}
		w.activityAt = now
		w.activitySent = sent
	}
	if sent < 0 {
		sent = 0
	}
	percent := int32(0)
	if total > 0 {
		percent = int32(sent * 100 / total)
		if percent > 100 {
			percent = 100
		}
	}
	short = fmt.Sprintf("%d%%", percent)
	if w.activityRate >= 1024 && percent < 100 {
		value = fmt.Sprintf("%s · %s/s", short, humanSize(int64(w.activityRate)))
		if remaining := total - sent; remaining > 0 {
			value += " · ~" + etaText(float64(remaining)/w.activityRate)
		}
	} else {
		value = short
	}
	return value, short
}

// etaText is language-neutral on purpose: s, min and h read the same in the
// fifteen languages the window speaks.
func etaText(seconds float64) string {
	if seconds < 60 {
		rounded := int32(seconds + 0.5)
		if rounded < 1 {
			rounded = 1
		}
		return fmt.Sprintf("%d s", rounded)
	}
	minutes := int32(seconds/60 + 0.5)
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	hours := minutes / 60
	rest := minutes % 60
	if rest == 0 {
		return fmt.Sprintf("%d h", hours)
	}
	return fmt.Sprintf("%d h %d min", hours, rest)
}

// activityStatus paints the status line at the right end of the tab row. It
// returns false when there is not enough room between the tabs and the right
// margin, so the painter falls back to the normal direction hint.
func (w *Window) activityStatus(hdc uintptr, activity activityLine, left, right int32) bool {
	cancel := activity.cancel != "" && activity.id != ""
	cancelWide := int32(0)
	if cancel {
		cancelWide = textWidth(hdc, "Cancel", w.fonts.smallBold) + 8
	}
	textRight := right - cancelWide
	if cancel {
		textRight -= 14
	}
	available := textRight - (left + 40)
	if available < 80 {
		return false
	}
	if cancel {
		w.textButton(hdc, "activity:cancel", rect{textRight + 14, 66, right, 96}, "Cancel")
	}
	label := translateUI(activity.label)
	draw := label
	if activity.value != "" {
		full := label + " " + activity.value
		short := label
		if activity.short != "" && activity.short != activity.value {
			short = label + " " + activity.short
		}
		switch {
		case textWidth(hdc, full, w.fonts.small) <= available:
			draw = full
		case textWidth(hdc, short, w.fonts.small) <= available:
			draw = short
		}
	}
	wide := textWidth(hdc, draw, w.fonts.small)
	if wide > available {
		wide = available
	}
	box := rect{textRight - wide, 66, textRight, 102}
	drawText(hdc, draw, box, w.fonts.small, accent, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	return true
}

// cancelActivity stops the transfer named on the tab-row status line. A send
// drops the open code; a receive upload removes the code and its staged files,
// exactly like the Cancel button on those panes.
func (w *Window) cancelActivity() {
	w.mu.Lock()
	activeDrop := w.send
	activeRequest := w.receive
	sending := activeDrop != nil && !activeDrop.done && activeDrop.claims > 0 && activeDrop.total > 0
	receiving := !sending && activeRequest != nil && (activeRequest.state == "sending" || (activeRequest.uploaded > 0 && activeRequest.state == ""))
	if sending {
		w.send = nil
		w.qr = nil
		w.qrFor = ""
	}
	if receiving {
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.tutorialOpen = false
	}
	w.activityKind = ""
	w.activityRate = 0
	w.activityAt = time.Time{}
	w.activitySent = 0
	w.mu.Unlock()
	if sending {
		w.delete("/api/drop/" + activeDrop.id)
	}
	if receiving {
		w.delete("/api/receive/" + activeRequest.id)
	}
	w.fetch()
	w.repaint()
}
