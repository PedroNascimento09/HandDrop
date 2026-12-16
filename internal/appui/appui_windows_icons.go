//go:build windows

package appui

import (
	"math"
	"sync"
)

// Home card pictograms are rasterised from signed-distance shapes instead of
// GDI pen strokes, so every arc and diagonal keeps a smooth edge at any scale.
// The drawings live on a 24-unit grid, like the glyphs on the web pages, and
// are sampled a pixel at a time into a small BGRX buffer before a single blit.
//
// The buffer also carries the tile's wash behind the strokes so the icon is
// composited once, not blended against whatever happened to be on the surface.
// Results only depend on the icon, size and three palette colours, so they are
// cached across repaints.

const iconSamples = 6

type iconKey struct {
	name string
	side int32
	ink  uintptr
	fill uintptr
	wall uintptr
}

var iconCache = struct {
	sync.Mutex
	bits map[iconKey][]uint32
}{bits: map[iconKey][]uint32{}}

type iconPt struct {
	x, y float64
}

type iconPrimitive struct {
	color uintptr
	sdf   func(x, y float64) float64
}

// drawHomeIcon draws one destination pictogram centred in its rounded tile.
// The tile wash is passed as the backing colour so antialiased edges melt into
// the tile instead of showing a fringe.
func drawHomeIcon(hdc uintptr, tile rect, icon string) {
	const inset = 4
	left := devicePixels(tile.left, gdiZoom)
	top := devicePixels(tile.top, gdiZoom)
	width := devicePixels(tile.right, gdiZoom) - left
	height := devicePixels(tile.bottom, gdiZoom) - top
	side := width
	if height < side {
		side = height
	}
	pad := devicePixels(inset, gdiZoom)
	if pad < 2 {
		pad = 2
	}
	inner := side - 2*pad
	// Keep the bitmap inside the tile's rounded corners, even if a caller
	// hands over a very small box.
	for inner > 8 && float64(inner)/float64(side) > 0.8 {
		inner--
	}
	if inner < 8 {
		return
	}
	key := iconKey{name: "icon:" + icon, side: inner, ink: accent, fill: paper2, wall: accentWash}
	pix := cachedIcon(key, func() []uint32 {
		return renderIcon(iconPrimitives(icon, accent, paper2, accentWash), inner, accentWash)
	})
	ox := left + (width-inner)/2
	oy := top + (height-inner)/2
	blitBits(hdc, ox, oy, inner, inner, pix)
}

// drawArrow paints the small arrow inside a card's round button. The arrow is
// built from the same sampled strokes as the tile icons, including the circle
// colour behind it, so it stays crisp instead of stepping along its diagonals.
func drawArrow(hdc uintptr, cx, cy int32, color, backing uintptr) {
	side := devicePixels(18, gdiZoom)
	if side < 12 {
		side = 12
	}
	key := iconKey{name: "icon:arrow", side: side, ink: color, fill: paper2, wall: backing}
	pix := cachedIcon(key, func() []uint32 {
		return renderIcon(iconPrimitives("arrow", color, paper2, backing), side, backing)
	})
	dcx := devicePixels(cx, gdiZoom)
	dcy := devicePixels(cy, gdiZoom)
	blitBits(hdc, dcx-side/2, dcy-side/2, side, side, pix)
}

func cachedIcon(key iconKey, build func() []uint32) []uint32 {
	iconCache.Lock()
	if pix, ok := iconCache.bits[key]; ok {
		iconCache.Unlock()
		return pix
	}
	iconCache.Unlock()
	pix := build()
	iconCache.Lock()
	if existing, ok := iconCache.bits[key]; ok {
		iconCache.Unlock()
		return existing
	}
	if len(iconCache.bits) > 256 {
		iconCache.bits = map[iconKey][]uint32{}
	}
	iconCache.bits[key] = pix
	iconCache.Unlock()
	return pix
}

func renderIcon(prims []iconPrimitive, side int32, wall uintptr) []uint32 {
	pix := make([]uint32, int(side)*int(side))
	scale := 24 / float64(side)
	samples := float64(iconSamples * iconSamples)
	for py := int32(0); py < side; py++ {
		for px := int32(0); px < side; px++ {
			var red, green, blue int
			for sy := 0; sy < iconSamples; sy++ {
				for sx := 0; sx < iconSamples; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/iconSamples) * scale
					y := (float64(py) + (float64(sy)+0.5)/iconSamples) * scale
					color := wall
					for _, prim := range prims {
						if prim.sdf(x, y) <= 0 {
							color = prim.color
							break
						}
					}
					red += int(color) & 0xFF
					green += int(color>>8) & 0xFF
					blue += int(color>>16) & 0xFF
				}
			}
			r := uintptr(float64(red)/samples + 0.5)
			g := uintptr(float64(green)/samples + 0.5)
			b := uintptr(float64(blue)/samples + 0.5)
			pix[int(py)*int(side)+int(px)] = pixelFor(r | g<<8 | b<<16)
		}
	}
	return pix
}

// --- Primitive builders (24-unit grid) --------------------------------------

func iconStroke(color uintptr, halfWidth float64, pts ...iconPt) iconPrimitive {
	path := append([]iconPt(nil), pts...)
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		best := math.MaxFloat64
		for i := 0; i+1 < len(path); i++ {
			if d := iconSegmentDistance(x, y, path[i], path[i+1]); d < best {
				best = d
			}
		}
		return best - halfWidth
	}}
}

func iconFillCircle(color uintptr, cx, cy, radius float64) iconPrimitive {
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		return math.Hypot(x-cx, y-cy) - radius
	}}
}

func iconStrokeCircle(color uintptr, cx, cy, radius, halfWidth float64) iconPrimitive {
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		return math.Abs(math.Hypot(x-cx, y-cy)-radius) - halfWidth
	}}
}

func iconStrokeBox(color uintptr, x0, y0, x1, y1, radius, halfWidth float64) iconPrimitive {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2, (y1-y0)/2
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		return math.Abs(iconRoundBoxDistance(x, y, cx, cy, hx, hy, radius)) - halfWidth
	}}
}

func iconFillBox(color uintptr, x0, y0, x1, y1, radius float64) iconPrimitive {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2, (y1-y0)/2
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		return iconRoundBoxDistance(x, y, cx, cy, hx, hy, radius)
	}}
}

func iconStrokeCapsule(color uintptr, ax, ay, bx, by, radius, halfWidth float64) iconPrimitive {
	a, b := iconPt{ax, ay}, iconPt{bx, by}
	return iconPrimitive{color: color, sdf: func(x, y float64) float64 {
		return math.Abs(iconSegmentDistance(x, y, a, b)-radius) - halfWidth
	}}
}

func iconSegmentDistance(x, y float64, a, b iconPt) float64 {
	vx, vy := b.x-a.x, b.y-a.y
	wx, wy := x-a.x, y-a.y
	length := vx*vx + vy*vy
	t := 0.0
	if length > 0 {
		t = (wx*vx + wy*vy) / length
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	return math.Hypot(wx-vx*t, wy-vy*t)
}

func iconRoundBoxDistance(x, y, cx, cy, hx, hy, radius float64) float64 {
	qx := math.Abs(x-cx) - hx + radius
	qy := math.Abs(y-cy) - hy + radius
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - radius
}

func iconArc(cx, cy, radius, start, end float64, steps int) []iconPt {
	pts := make([]iconPt, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		angle := start + (end-start)*t
		pts = append(pts, iconPt{cx + radius*math.Cos(angle), cy + radius*math.Sin(angle)})
	}
	return pts
}

// iconPrimitives lists the layers of one pictogram, topmost first. Fill layers
// come last so outlines and arrows stay readable on top of them.
func iconPrimitives(name string, ink, fill, wall uintptr) []iconPrimitive {
	switch name {
	case "arrow":
		line := iconStroke(ink, 1.35, iconPt{3.2, 12}, iconPt{21.0, 12})
		head := iconStroke(ink, 1.35, iconPt{14.6, 6.2}, iconPt{21.0, 12}, iconPt{14.6, 17.8})
		return []iconPrimitive{head, line}

	case "phone":
		arrowLine := iconStroke(ink, 0.85, iconPt{9.6, 11.0}, iconPt{14.5, 11.0})
		arrowHead := iconStroke(ink, 0.85, iconPt{12.4, 8.9}, iconPt{14.5, 11.0}, iconPt{12.4, 13.1})
		home := iconFillCircle(ink, 12, 18.35, 0.8)
		outline := iconStrokeBox(ink, 7.1, 3.0, 16.9, 21.0, 3.2, 0.95)
		screen := iconFillBox(fill, 7.1, 3.0, 16.9, 21.0, 3.2)
		return []iconPrimitive{arrowLine, arrowHead, home, outline, screen}

	case "pc":
		arrowLine := iconStroke(ink, 0.85, iconPt{8.2, 9.9}, iconPt{15.5, 9.9})
		arrowHead := iconStroke(ink, 0.85, iconPt{13.3, 7.7}, iconPt{15.5, 9.9}, iconPt{13.3, 12.1})
		stand := iconStroke(ink, 0.95, iconPt{12, 15.8}, iconPt{12, 20.2})
		base := iconStroke(ink, 0.95, iconPt{7.6, 20.2}, iconPt{16.4, 20.2})
		outline := iconStrokeBox(ink, 3.2, 4.0, 20.8, 15.8, 2.4, 0.95)
		screen := iconFillBox(fill, 3.2, 4.0, 20.8, 15.8, 2.4)
		return []iconPrimitive{arrowLine, arrowHead, stand, base, outline, screen}

	case "link":
		const (
			diag = 0.7071067811865476
			half = 1.75
			rad  = 3.25
			hw   = 0.95
		)
		// Two stadium links on the same diagonal, overlapping end to end.
		lo := iconStrokeCapsule(ink,
			9.5-half*diag, 14.5+half*diag,
			9.5+half*diag, 14.5-half*diag, rad, hw)
		hi := iconStrokeCapsule(ink,
			14.5-half*diag, 9.5+half*diag,
			14.5+half*diag, 9.5-half*diag, rad, hw)
		return []iconPrimitive{hi, lo}

	case "wifi":
		dot := iconFillCircle(ink, 12, 17.7, 1.45)
		innerPts := iconArc(12, 17.7, 5.7, -math.Pi/2-0.82, -math.Pi/2+0.82, 16)
		outerPts := iconArc(12, 17.7, 10.6, -math.Pi/2-0.82, -math.Pi/2+0.82, 20)
		inner := iconStroke(ink, 1.0, innerPts...)
		outer := iconStroke(ink, 1.0, outerPts...)
		return []iconPrimitive{dot, inner, outer}

	case "receive":
		arrow := iconStroke(ink, 0.95, iconPt{12, 3.6}, iconPt{12, 14.8})
		chevron := iconStroke(ink, 0.95, iconPt{8.0, 10.8}, iconPt{12, 14.8}, iconPt{16.0, 10.8})
		trayPts := []iconPt{{4.2, 14.4}, {4.2, 17.4}}
		trayPts = append(trayPts, iconArc(6.4, 17.4, 2.2, math.Pi, math.Pi/2, 8)...)
		trayPts = append(trayPts, iconPt{17.6, 19.6})
		trayPts = append(trayPts, iconArc(17.6, 17.4, 2.2, math.Pi/2, 0, 8)...)
		trayPts = append(trayPts, iconPt{19.8, 17.4}, iconPt{19.8, 14.4})
		tray := iconStroke(ink, 0.95, trayPts...)
		return []iconPrimitive{arrow, chevron, tray}
	}
	return nil
}
