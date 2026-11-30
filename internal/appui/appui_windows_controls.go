//go:build windows

package appui

import (
	"strings"
)

// Buttons, switches and the hotspot that makes them clickable.

func (w *Window) button(hdc uintptr, id string, box rect, label string, primary bool) {
	background, text, border := accent, white, accent
	if !primary {
		background, text, border = paper2, ink, ruleStrong
	}
	if w.hover == id {
		if primary {
			background = accentPress
		} else {
			background = paper3
		}
	}
	panel(hdc, box, background, border, buttonRadius)
	drawText(hdc, label, rect{box.left + 10, box.top, box.right - 10, box.bottom}, w.fonts.bodyBold, text,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	w.hit(id, box)
}

// textButton is the underlined tracked action the page uses for secondary paths.

func (w *Window) textButton(hdc uintptr, id string, box rect, label string) {
	color := muted
	if w.hover == id {
		color = accent
	}
	text := strings.ToUpper(label)
	drawText(hdc, text, rect{box.left, box.top, box.right, box.bottom - 3}, w.fonts.monoBold, color,
		dtSingleLine|dtVCenter|dtNoPrefix)
	wide := textWidth(hdc, text, w.fonts.monoBold)
	fill(hdc, rect{box.left, box.bottom - 6, box.left + wide, box.bottom - 5}, color)
	w.hit(id, box)
}

// switchButton is a real on/off track: the knob is a blended disc, so it
// stays round at every display scale.

func (w *Window) switchButton(hdc uintptr, id string, box rect, on bool) {
	track := rect{box.centerX() - 23, box.centerY() - 13, box.centerX() + 23, box.centerY() + 13}
	if on {
		panel(hdc, track, accent, accent, chipRadius)
		circle(hdc, track.right-13, track.centerY(), 8, paper2)
	} else {
		panel(hdc, track, paper3, ruleStrong, chipRadius)
		circle(hdc, track.left+13, track.centerY(), 8, paper2)
	}
	w.hit(id, box)
}

func (w *Window) hit(id string, box rect) {
	w.hits = append(w.hits, hotspot{id: id, box: box})
	if audit != nil {
		audit.hotspots = append(audit.hotspots, hotspot{id: id, box: box})
	}
}

// --- drawing primitives -----------------------------------------------------
