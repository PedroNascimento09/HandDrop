//go:build windows

package appui

import (
	"math"
)

// The theme control uses the same two glyphs as the browser pages: a sun when
// the dark room is open (pressing it returns to paper) and a moon when paper is
// open. They are rasterised here, not typed as emoji, so they stay sharp at
// every display scale and follow the button's ink.
func (w *Window) themeSwitch(hdc uintptr, state snapshot, right int32) int32 {
	const width = 32
	box := rect{right - width, 13, right, 43}
	if w.hover == "theme:toggle" {
		panel(hdc, rect{box.left + 1, box.top + 1, box.right - 1, box.bottom - 1},
			accentWash, accentWash, chipRadius)
	}
	cx, cy := box.centerX(), (box.top+box.bottom)/2
	if state.Theme == "dark" {
		sunAA(hdc, cx, cy, 5, ink)
	} else {
		moonAA(hdc, cx-1, cy, 7, ink)
	}
	w.hit("theme:toggle", box)
	return box.left
}

// sunAA draws an outline sun with eight short rays. Coverage is sampled, so the
// circle and the diagonal rays keep the drawn, rather than stepped, edge the
// rest of the window has.
func sunAA(hdc uintptr, cx, cy, radius int32, color uintptr) {
	dcx := devicePixels(cx, gdiZoom)
	dcy := devicePixels(cy, gdiZoom)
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

	margin := int32(math.Ceil(rayOuter + 2))
	side := margin*2 + 1
	left, top := dcx-margin, dcy-margin
	pix := make([]uint32, side*side)

	rays := [8][2]float64{}
	for i := range rays {
		angle := float64(i) * math.Pi / 4
		rays[i] = [2]float64{math.Cos(angle), math.Sin(angle)}
	}
	for y := int32(0); y < side; y++ {
		wall := sampledColor(hdc, dcx, top+y, paper)
		for x := int32(0); x < side; x++ {
			ring := discCoverage(x, y, float64(margin)+0.5, float64(margin)+0.5, outer) -
				discCoverage(x, y, float64(margin)+0.5, float64(margin)+0.5, inner)
			share := ring
			for _, ray := range rays {
				coverage := segmentCoverage(x, y,
					float64(margin)+0.5+ray[0]*rayInner,
					float64(margin)+0.5+ray[1]*rayInner,
					float64(margin)+0.5+ray[0]*rayOuter,
					float64(margin)+0.5+ray[1]*rayOuter, rayWidth)
				if coverage > share {
					share = coverage
				}
			}
			if share > 1 {
				share = 1
			}
			pix[y*side+x] = pixelFor(blendColors(wall, color, share))
		}
	}
	blitBits(hdc, left, top, side, side, pix)
}

// moonAA fills a crescent by subtracting an offset disc from the main one. The
// transparent cut is composited against the pill underneath, so the moon looks
// drawn on paper rather than pasted in a box.
func moonAA(hdc uintptr, cx, cy, radius int32, color uintptr) {
	dcx := devicePixels(cx, gdiZoom)
	dcy := devicePixels(cy, gdiZoom)
	outer := float64(devicePixels(radius, gdiZoom))
	if outer < 3 {
		outer = 3
	}
	cutRadius := outer * 0.84
	cutX := outer * 0.42
	cutY := -outer * 0.22

	margin := int32(math.Ceil(outer + 2))
	side := margin*2 + 1
	left, top := dcx-margin, dcy-margin
	pix := make([]uint32, side*side)
	for y := int32(0); y < side; y++ {
		wall := sampledColor(hdc, dcx, top+y, paper)
		for x := int32(0); x < side; x++ {
			share := discCoverage(x, y, float64(margin)+0.5, float64(margin)+0.5, outer)
			share -= discCoverage(x, y, float64(margin)+0.5+cutX, float64(margin)+0.5+cutY, cutRadius)
			if share < 0 {
				share = 0
			}
			pix[y*side+x] = pixelFor(blendColors(wall, color, share))
		}
	}
	blitBits(hdc, left, top, side, side, pix)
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
