//go:build windows

package appui

import (
	"fmt"
	"math"
)

// The QR code can be shown at three sizes inside its card, with a visible
// minus/plus control, and in a clean full-window view for scanning across a
// desk or a room. The level is stored as an offset from the default (260 px):
// a zero-value Window therefore starts at the normal size, which keeps every
// off-screen proof frame honest without extra setup.
var qrLevels = [...]int32{220, 260, 300}

const qrDefaultLevel = 1

func clampQRLevel(level int) int {
	if level < 0 {
		return 0
	}
	if level >= len(qrLevels) {
		return len(qrLevels) - 1
	}
	return level
}

// qrFitLevel picks the largest preset that fits inside maxSide.
func qrFitLevel(maxSide int32) int {
	level := 0
	for index, side := range qrLevels {
		if side <= maxSide {
			level = index
		}
	}
	return level
}

// qrPreferredLevel is the level the person picked with the +/- buttons.
func (w *Window) qrPreferredLevel() int {
	w.mu.Lock()
	offset := w.qrZoom
	w.mu.Unlock()
	return clampQRLevel(qrDefaultLevel + offset)
}

// qrSideFor returns the size that can actually be drawn in maxSide together
// with the effective level and the largest level that fits. A preference saved
// on a tall window never spills out of a short one.
func (w *Window) qrSideFor(maxSide int32) (side int32, level, maxLevel int) {
	if maxSide < qrLevels[0] {
		maxSide = qrLevels[0]
	}
	maxLevel = qrFitLevel(maxSide)
	level = w.qrPreferredLevel()
	if level > maxLevel {
		level = maxLevel
	}
	side = qrLevels[level]
	if side > maxSide {
		side = maxSide
	}
	return side, level, maxLevel
}

// qrMaxSideForPane mirrors the layout math in the panes so the +/- buttons can
// clamp against the real window without guessing from the last frame.
func (w *Window) qrMaxSideForPane() int32 {
	w.mu.Lock()
	view := w.pane
	pixelW, pixelH := w.clientW, w.clientH
	zoom := w.lastZoom
	w.mu.Unlock()
	return qrMaxSide(view, pixelW, pixelH, zoom)
}

func qrMaxSide(view pane, pixelW, pixelH int32, zoom float64) int32 {
	if pixelW <= 0 || pixelH <= 0 {
		pixelW, pixelH = 1000, 680
	}
	if zoom <= 0 {
		zoom = 1
	}
	designW := int32(math.Round(float64(pixelW) / zoom))
	designH := int32(math.Round(float64(pixelH) / zoom))
	boxW := designW - 2*32
	boxH := designH - 184
	if view == paneReceive {
		return qrReceiveMaxSide(boxW, boxH)
	}
	return qrSendMaxSide(boxW, boxH)
}

func qrSendMaxSide(boxW, boxH int32) int32 {
	maxSide := boxH - 196
	if limit := boxW - 56; limit < maxSide {
		maxSide = limit
	}
	return maxSide
}

func qrReceiveMaxSide(boxW, boxH int32) int32 {
	maxSide := boxH - 192
	// Keep enough room beside the card for the waiting column and the
	// received-files shelf; on the minimum window the card still fits.
	if limit := boxW - 400; limit >= qrLevels[0] && limit < maxSide {
		maxSide = limit
	}
	if limit := boxW - 56; limit < maxSide {
		maxSide = limit
	}
	return maxSide
}

// adjustQRZoom steps the inline code by one preset. Later clicks stop at the
// largest preset the current window can show.
func (w *Window) adjustQRZoom(delta int) {
	w.mu.Lock()
	if w.qrFull || (w.pane != paneSend && w.pane != paneReceive) {
		w.mu.Unlock()
		return
	}
	preferred := clampQRLevel(qrDefaultLevel + w.qrZoom)
	maxLevel := qrFitLevel(qrMaxSide(w.pane, w.clientW, w.clientH, w.lastZoom))
	if preferred > maxLevel {
		preferred = maxLevel
	}
	next := preferred + delta
	if next < 0 {
		next = 0
	}
	if next > maxLevel {
		next = maxLevel
	}
	changed := next != preferred
	if changed {
		w.qrZoom = next - qrDefaultLevel
	}
	w.mu.Unlock()
	if changed {
		w.repaint()
	}
}

// qrControls draws the quiet - 260 px + [expand] row under a code.
func (w *Window) qrControls(hdc uintptr, centerX, top int32, side int32, level, maxLevel int, present bool) {
	const button int32 = 26
	const gap int32 = 6
	label := fmt.Sprintf("%d px", side)
	labelWide := textWidth(hdc, label, w.fonts.small) + 10
	if labelWide < 58 {
		labelWide = 58
	}
	const fullGap int32 = 12
	total := button + gap + labelWide + gap + button + fullGap + button
	x := centerX - total/2

	w.qrStepButton(hdc, "qr:minus", rect{x, top, x + button, top + button}, "−", present && level > 0)
	x += button + gap
	drawText(hdc, label, rect{x, top, x + labelWide, top + button}, w.fonts.small, muted,
		dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	x += labelWide + gap
	w.qrStepButton(hdc, "qr:plus", rect{x, top, x + button, top + button}, "+", present && level < maxLevel)
	x += button + fullGap
	w.qrFullButton(hdc, rect{x, top, x + button, top + button}, present)
}

func (w *Window) qrStepButton(hdc uintptr, id string, box rect, symbol string, enabled bool) {
	background, border, color := paper2, rule, ink
	if !enabled {
		color = ruleStrong
	} else if w.hover == id {
		background, border, color = paper3, ruleStrong, accent
	}
	panel(hdc, box, background, border, 8)
	drawText(hdc, symbol, box, w.fonts.bodyBold, color, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	if enabled {
		w.hit(id, box)
	}
}

func (w *Window) qrFullButton(hdc uintptr, box rect, enabled bool) {
	background, border, color := paper2, rule, ink
	if !enabled {
		color = ruleStrong
	} else if w.hover == "qr:full" {
		background, border, color = paper3, ruleStrong, accent
	}
	panel(hdc, box, background, border, 8)
	if enabled {
		l, r := box.left+8, box.right-8
		t, b := box.top+8, box.bottom-8
		const c int32 = 4
		thick := max32(1, devicePixels(2, gdiZoom))
		for _, line := range [][4]int32{
			{l, t, l + c, t}, {l, t, l, t + c},
			{r - c, t, r, t}, {r, t, r, t + c},
			{l, b, l + c, b}, {l, b - c, l, b},
			{r - c, b, r, b}, {r, b - c, r, b},
		} {
			inkLine(hdc, line[0], line[1], line[2], line[3], color, thick)
		}
		w.hit("qr:full", box)
	}
}

// qrFullDialog is the clean full-window view: one large code, a quiet title,
// a close cross and the Escape reminder. It is drawn above everything else
// while the QR overlay is open.
func (w *Window) qrFullDialog(hdc uintptr, width, height int32, code *frame) {
	margin := int32(72)
	side := width - 2*margin - 96
	if limit := height - 2*margin - 108; limit < side {
		side = limit
	}
	if side > 560 {
		side = 560
	}
	if side < 180 {
		side = width - 96
		if limit := height - 130; limit < side {
			side = limit
		}
	}
	if side < 120 {
		return
	}
	cardW, cardH := side+96, side+108
	left := (width - cardW) / 2
	top := (height - cardH) / 2
	card := rect{left, top, left + cardW, top + cardH}
	raisedPanel(hdc, card, paper2, ruleStrong, 18)

	drawText(hdc, "Scan with your phone", rect{card.left + 28, card.top + 16, card.right - 70, card.top + 38},
		w.fonts.smallBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	shut := rect{card.right - 44, card.top + 12, card.right - 12, card.top + 44}
	if w.hover == "qr:close" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("qr:close", shut)

	qr := rect{card.left + (cardW-side)/2, card.top + 50, card.left + (cardW-side)/2 + side, card.top + 50 + side}
	drawFrame(hdc, code, qr.left, qr.top, side)
	w.mark("qr-full-side", side)

	const hint = "Press Esc to close"
	drawText(hdc, hint, rect{card.left, card.top + 50 + side + 14, card.right, card.top + 50 + side + 38},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
}
