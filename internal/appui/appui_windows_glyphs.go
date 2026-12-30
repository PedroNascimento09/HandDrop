//go:build windows

package appui

import (
	"math"
)

// The masthead's controls (theme, minimise, maximise/restore and close) share
// one grammar: an antialiased disc appears under the pointer, and the glyph on
// it answers in the accent, white on red for close. Every glyph is rasterised
// here, not drawn with a GDI pen, so it stays sharp at every display scale and
// has a real stroke instead of a hairline.

const chromeDiscRadius = 15 // design pixels

// chromeMark is the coverage of one glyph: for a device pixel of the
// composited buffer it returns how much of the pixel the glyph covers. center
// is the buffer's centre in continuous device coordinates.
type chromeMark func(x, y int32, center float64) float64

// drawChromeMark paints one masthead control in a single antialiased buffer:
// the paper, the hover disc and the glyph are composited per pixel. The glyph
// therefore never repaints its sampling box over the disc (the old sun did,
// leaving an octagon instead of a circle), and every glyph is centred on the
// disc's own centre, not half a pixel beside it.
func drawChromeMark(hdc uintptr, cx, cy int32, disc uintptr, hover bool, color uintptr, mark chromeMark) {
	drawMark(hdc, cx, cy, chromeDiscRadius, disc, hover, color, mark, paper)
}

// drawMark is the compositor behind every disc glyph: the window controls, the
// theme toggle and the Settings sidebar badges. It reads the wall behind the
// badge, paints the disc when fillDisc is set and blends the glyph over the
// result — so a badge can sit on paper, a card or a highlighted row without a
// square box of its own.
func drawMark(hdc uintptr, cx, cy, radius int32, disc uintptr, fillDisc bool, color uintptr, mark chromeMark, fallback uintptr) {
	dcx, dcy := devicePixels(cx, gdiZoom), devicePixels(cy, gdiZoom)
	r := max32(1, devicePixels(radius, gdiZoom))
	side := r*2 + 3
	left, top := dcx-r-1, dcy-r-1
	center := float64(r + 1)
	wall := sampledColor(hdc, left-2, dcy, fallback)

	pix := takeShapePix(int(side) * int(side))
	defer putShapePix(pix)
	for y := int32(0); y < side; y++ {
		for x := int32(0); x < side; x++ {
			base := wall
			if fillDisc {
				base = blendColors(wall, disc, discCoverage(x, y, center, center, float64(r)))
			}
			if share := mark(x, y, center); share > 0 {
				if share > 1 {
					share = 1
				}
				base = blendColors(base, color, share)
			}
			pix[y*side+x] = pixelFor(base)
		}
	}
	blitBits(hdc, left, top, side, side, pix)
}

// themeSwitch is the sun/moon toggle in the caption. Pressing it returns to
// paper when the dark room is open, and opens the dark room when it is not.
func (w *Window) themeSwitch(hdc uintptr, state snapshot, right int32) int32 {
	const width = 32
	box := rect{right - width, 13, right, 43}
	cx, cy := box.centerX(), (box.top+box.bottom)/2
	hover := w.hover == "theme:toggle"
	color := ink
	if hover {
		color = accent
	}
	if state.Theme == "dark" {
		drawChromeMark(hdc, cx, cy, accentWash, hover, color, sunMark(5))
	} else {
		drawChromeMark(hdc, cx, cy, accentWash, hover, color, moonMark(7, -1))
	}
	w.hit("theme:toggle", box)
	return box.left
}

// sunMark is an outline sun with eight short rays.
func sunMark(radius int32) chromeMark {
	outer := float64(devicePixels(radius, gdiZoom))
	if outer < 3 {
		outer = 3
	}
	thickness := 1.35 * gdiZoom
	if thickness < 1 {
		thickness = 1
	}
	inner := outer - thickness
	rayInner := outer + 2.2*gdiZoom
	rayOuter := outer + 5.2*gdiZoom
	rayWidth := 0.75 * gdiZoom
	if rayWidth < 0.6 {
		rayWidth = 0.6
	}
	var rays [8][2]float64
	for i := range rays {
		angle := float64(i) * math.Pi / 4
		rays[i] = [2]float64{math.Cos(angle), math.Sin(angle)}
	}
	return func(x, y int32, center float64) float64 {
		share := discCoverage(x, y, center, center, outer) - discCoverage(x, y, center, center, inner)
		for _, ray := range rays {
			coverage := segmentCoverage(x, y,
				center+ray[0]*rayInner, center+ray[1]*rayInner,
				center+ray[0]*rayOuter, center+ray[1]*rayOuter, rayWidth)
			if coverage > share {
				share = coverage
			}
		}
		if share > 1 {
			share = 1
		}
		return share
	}
}

// moonMark fills a crescent by subtracting an offset disc from the main one.
// offset nudges it sideways so the heavier left side sits in the middle of the
// disc; the cut stays transparent against the hover wash underneath.
func moonMark(radius int32, offset float64) chromeMark {
	outer := float64(devicePixels(radius, gdiZoom))
	if outer < 3 {
		outer = 3
	}
	cutRadius := outer * 0.84
	cutX := outer * 0.42
	cutY := -outer * 0.22
	dx := offset * gdiZoom
	return func(x, y int32, center float64) float64 {
		cx := center + dx
		share := discCoverage(x, y, cx, center, outer) - discCoverage(x, y, cx+cutX, center+cutY, cutRadius)
		if share < 0 {
			share = 0
		}
		return share
	}
}

// minMark is one horizontal stroke centred on the disc, with round ends.
func minMark() chromeMark {
	half := 5.0 * gdiZoom
	width := 0.8 * gdiZoom
	if width < 0.6 {
		width = 0.6
	}
	return func(x, y int32, center float64) float64 {
		return segmentCoverage(x, y, center-half, center, center+half, center, width)
	}
}

// maxMark is a small rounded square outline, heavier and rounder than the
// hairline square it replaces.
func maxMark() chromeMark {
	half := 5.0 * gdiZoom
	stroke := 1.6 * gdiZoom
	if stroke < 1.3 {
		stroke = 1.3
	}
	corner := 2.4 * gdiZoom
	innerCorner := corner - stroke
	if innerCorner < 0 {
		innerCorner = 0
	}
	return func(x, y int32, center float64) float64 {
		outer := roundedCoverage(x, y, center-half, center-half, center+half, center+half, corner)
		inner := roundedCoverage(x, y, center-half+stroke, center-half+stroke, center+half-stroke, center+half-stroke, innerCorner)
		share := outer - inner
		if share < 0 {
			return 0
		}
		return share
	}
}

// restoreMark is the maximised state: the front sheet and the top and right
// edges of the sheet behind it, the way Windows draws restore.
func restoreMark() chromeMark {
	half := 4.0 * gdiZoom
	shift := 1.5 * gdiZoom
	stroke := 1.6 * gdiZoom
	if stroke < 1.3 {
		stroke = 1.3
	}
	corner := 1.8 * gdiZoom
	innerCorner := corner - stroke
	if innerCorner < 0 {
		innerCorner = 0
	}
	width := stroke / 2
	return func(x, y int32, center float64) float64 {
		fx, fy := center-shift, center+shift
		outer := roundedCoverage(x, y, fx-half, fy-half, fx+half, fy+half, corner)
		inner := roundedCoverage(x, y, fx-half+stroke, fy-half+stroke, fx+half-stroke, fy+half-stroke, innerCorner)
		share := outer - inner
		bx, by := center+shift, center-shift
		top := segmentCoverage(x, y, bx-half+corner, by-half, bx+half-corner, by-half, width)
		right := segmentCoverage(x, y, bx+half, by-half+corner, bx+half, by+half-corner, width)
		if top > share {
			share = top
		}
		if right > share {
			share = right
		}
		if share < 0 {
			return 0
		}
		return share
	}
}

// closeMark is the cross, drawn as two round-ended diagonals on the same
// centre as the red disc so it sits in the middle of it, not beside it.
func closeMark() chromeMark {
	half := 4.2 * gdiZoom
	width := 0.8 * gdiZoom
	if width < 0.6 {
		width = 0.6
	}
	return func(x, y int32, center float64) float64 {
		a := segmentCoverage(x, y, center-half, center-half, center+half, center+half, width)
		b := segmentCoverage(x, y, center-half, center+half, center+half, center-half, width)
		if b > a {
			return b
		}
		return a
	}
}

// maxShare is the combined coverage of overlapping marks: the strongest one
// wins, never more than a full pixel.
func maxShare(values ...float64) float64 {
	best := 0.0
	for _, value := range values {
		if value > best {
			best = value
		}
	}
	if best > 1 {
		best = 1
	}
	return best
}

// roundRing is a rounded-rectangle outline of the given stroke, centred on
// cx, cy. The inner corner keeps the stroke even around the bend.
func roundRing(x, y int32, cx, cy, halfW, halfH, corner, stroke float64) float64 {
	outer := roundedCoverage(x, y, cx-halfW, cy-halfH, cx+halfW, cy+halfH, corner)
	innerCorner := corner - stroke
	if innerCorner < 0 {
		innerCorner = 0
	}
	inner := roundedCoverage(x, y, cx-halfW+stroke, cy-halfH+stroke, cx+halfW-stroke, cy+halfH-stroke, innerCorner)
	share := outer - inner
	if share < 0 {
		return 0
	}
	return share
}

// The Settings sidebar badges. They share the masthead glyphs' grid: a mark
// spans about ±5.5 design pixels around the centre of an 11-pixel disc, so the
// icon has the same weight at every display scale.

// dropMark is the brand arrow in the sidebar badge: a downward drop.
func dropMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		shaft := segmentCoverage(x, y, center, center-5.4*z, center, center+3.2*z, 1.15*z)
		left := segmentCoverage(x, y, center-4.2*z, center+0.4*z, center, center+4.6*z, 1.15*z)
		right := segmentCoverage(x, y, center, center+4.6*z, center+4.2*z, center+0.4*z, 1.15*z)
		return maxShare(shaft, left, right)
	}
}

// transferMark is two arrows side by side, one up and one down.
func transferMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		w := 0.72 * z
		upShaft := segmentCoverage(x, y, center-2.5*z, center+5.2*z, center-2.5*z, center-4.6*z, w)
		upA := segmentCoverage(x, y, center-5.4*z, center-1.7*z, center-2.5*z, center-4.6*z, w)
		upB := segmentCoverage(x, y, center-2.5*z, center-4.6*z, center+0.4*z, center-1.7*z, w)
		downShaft := segmentCoverage(x, y, center+2.5*z, center-5.2*z, center+2.5*z, center+4.6*z, w)
		downA := segmentCoverage(x, y, center-0.4*z, center+1.7*z, center+2.5*z, center+4.6*z, w)
		downB := segmentCoverage(x, y, center+2.5*z, center+4.6*z, center+5.4*z, center+1.7*z, w)
		return maxShare(upShaft, upA, upB, downShaft, downA, downB)
	}
}

// lockMark is a padlock: a full body under an open shackle.
func lockMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		body := roundedCoverage(x, y, center-4.8*z, center-0.8*z, center+4.8*z, center+5.2*z, 1.6*z)
		ring := discCoverage(x, y, center, center-0.8*z, 3.4*z) - discCoverage(x, y, center, center-0.8*z, 2.0*z)
		return maxShare(body, ring)
	}
}

// screenMark is a monitor: a rounded screen on a short stand.
func screenMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		ring := roundRing(x, y, center, center-0.7*z, 5.6*z, 4.0*z, 1.8*z, 1.35*z)
		stem := segmentCoverage(x, y, center, center+3.3*z, center, center+4.9*z, 0.68*z)
		base := segmentCoverage(x, y, center-2.9*z, center+5.1*z, center+2.9*z, center+5.1*z, 0.68*z)
		return maxShare(ring, stem, base)
	}
}

// slidersMark is three tracks with their knobs at different stops.
func slidersMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		w := 0.68 * z
		top := segmentCoverage(x, y, center-5.4*z, center-3.4*z, center+5.4*z, center-3.4*z, w)
		mid := segmentCoverage(x, y, center-5.4*z, center, center+5.4*z, center, w)
		low := segmentCoverage(x, y, center-5.4*z, center+3.4*z, center+5.4*z, center+3.4*z, w)
		k1 := discCoverage(x, y, center+2.2*z, center-3.4*z, 1.6*z)
		k2 := discCoverage(x, y, center-2.2*z, center, 1.6*z)
		k3 := discCoverage(x, y, center+0.6*z, center+3.4*z, 1.6*z)
		return maxShare(top, mid, low, k1, k2, k3)
	}
}

// phoneMark is an upright phone with its home dot.
func phoneMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		ring := roundRing(x, y, center, center, 3.5*z, 5.7*z, 2.2*z, 1.25*z)
		home := discCoverage(x, y, center, center+3.9*z, 0.78*z)
		return maxShare(ring, home)
	}
}

// keyboardMark is a small keyboard: a wide rounded frame with three keys and a
// space bar.
func keyboardMark() chromeMark {
	return func(x, y int32, center float64) float64 {
		z := gdiZoom
		ring := roundRing(x, y, center, center, 5.9*z, 3.9*z, 1.9*z, 1.25*z)
		space := segmentCoverage(x, y, center-2.4*z, center+1.6*z, center+2.4*z, center+1.6*z, 0.7*z)
		k1 := discCoverage(x, y, center-2.6*z, center-1.0*z, 0.66*z)
		k2 := discCoverage(x, y, center, center-1.0*z, 0.66*z)
		k3 := discCoverage(x, y, center+2.6*z, center-1.0*z, 0.66*z)
		return maxShare(ring, space, k1, k2, k3)
	}
}

// segmentCoverage is the share of a pixel within halfWidth of a line segment.
func segmentCoverage(x, y int32, x0, y0, x1, y1, halfWidth float64) float64 {
	dx, dy := x1-x0, y1-y0
	length := dx*dx + dy*dy
	if length == 0 || halfWidth <= 0 {
		return 0
	}
	hits := 0
	for sy := int32(0); sy < shapeSamples; sy++ {
		for sx := int32(0); sx < shapeSamples; sx++ {
			px := float64(x) + (float64(sx)+0.5)/shapeSamples
			py := float64(y) + (float64(sy)+0.5)/shapeSamples
			t := ((px-x0)*dx + (py-y0)*dy) / length
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			qx, qy := x0+t*dx, y0+t*dy
			ex, ey := px-qx, py-qy
			if ex*ex+ey*ey <= halfWidth*halfWidth {
				hits++
			}
		}
	}
	return float64(hits) / float64(shapeSamples*shapeSamples)
}
