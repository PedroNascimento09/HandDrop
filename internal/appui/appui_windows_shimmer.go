//go:build windows

package appui

const (
	shimmerTimerID    = 2
	shimmerIntervalMS = 70
	shimmerSteps      = 24
)

// drawReceivedShimmer paints a still placeholder with one soft highlight
// travelling across it. It is intentionally made of the same paper/rule
// palette as the list: the row must look empty-but-prepared, not like a web
// spinner pasted into the window.
func drawReceivedShimmer(hdc uintptr, box rect, phase uint8) {
	inner := rect{box.left + 2, box.top + 2, box.right - 2, box.bottom - 2}
	if inner.right-inner.left < 2 || inner.bottom-inner.top < 2 {
		return
	}
	fill(hdc, inner, paper3)
	width := inner.right - inner.left
	band := max32(5, width/3)
	travel := width + band*2
	left := inner.left + int32(int(phase)%int(travel)) - band
	for _, layer := range []struct {
		dx    int32
		share float64
	}{
		{0, 0.22},
		{band, 0.58},
		{band * 2, 0.22},
	} {
		start := left + layer.dx
		end := start + band
		if start < inner.left {
			start = inner.left
		}
		if end > inner.right {
			end = inner.right
		}
		if end <= start {
			continue
		}
		fill(hdc, rect{start, inner.top, end, inner.bottom},
			blendColors(paper3, accentSoft, layer.share))
	}
}

// drawReceivedFailure is the recoverable state: a stable, non-animated mark
// in the same footprint. No text means the 28 px tile has no font metrics to
// shift around or clip at any display scale.
func drawReceivedFailure(hdc uintptr, box rect) {
	inner := rect{box.left + 2, box.top + 2, box.right - 2, box.bottom - 2}
	if inner.right-inner.left < 2 || inner.bottom-inner.top < 2 {
		return
	}
	fill(hdc, inner, blendColors(paper3, bad, 0.10))
	center := inner.centerX()
	fill(hdc, rect{center - 1, inner.top + 5, center + 2, inner.bottom - 9}, bad)
	fill(hdc, rect{center - 1, inner.bottom - 6, center + 2, inner.bottom - 2}, bad)
}

// syncShimmerTimer starts or stops the only animation timer this list owns.
// It must be called on the window thread, after paint has decided whether a
// visible loading row exists.
func (w *Window) syncShimmerTimer(previous, active bool) {
	if w == nil || w.hwnd == 0 || previous == active {
		return
	}
	if active {
		procSetTimer.Call(uintptr(w.hwnd), shimmerTimerID, shimmerIntervalMS, 0)
		return
	}
	procKillTimer.Call(uintptr(w.hwnd), shimmerTimerID)
}

// stepShimmer only asks for a frame; the phase advances in arrivals, where
// the visible-loading count is known. A hidden or minimized window therefore
// never accumulates animation work.
func (w *Window) stepShimmer() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(uintptr(w.hwnd)); iconic != 0 {
		return
	}
	w.repaint()
}
