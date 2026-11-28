//go:build windows

package appui

import (
	"unsafe"
)

// GDI fills, ellipses and round rectangles land on the nearest pixel: a circle
// comes out with a staircase and a rounded card with stepped corners. The page
// this window replaces had none of that, so the shapes with a curve are
// rasterised here instead, a pixel at a time, and blended into the frame.
//
// Buffers are BGRX, which is what a 32-bit BI_RGB DIB wants, while the rest of
// the painter speaks COLORREF (0x00BBGGRR); pixelFor converts between them.

const shapeSamples = 4

// pixelFor turns a COLORREF into the value a 32-bit DIB pixel holds.
func pixelFor(color uintptr) uint32 {
	red := uint32(color) & 0xFF
	green := (uint32(color) >> 8) & 0xFF
	blue := (uint32(color) >> 16) & 0xFF
	return red<<16 | green<<8 | blue
}

// colorFor is the other direction, used when a shape is blended per pixel.
func colorFor(pixel uint32) uintptr {
	red := uintptr(pixel>>16) & 0xFF
	green := (uintptr(pixel >> 8)) & 0xFF
	blue := uintptr(pixel) & 0xFF
	return red | green<<8 | blue<<16
}

func blendColors(from, to uintptr, share float64) uintptr {
	if share <= 0 {
		return from
	}
	if share >= 1 {
		return to
	}
	mix := func(shift uint) uintptr {
		a := float64((from >> shift) & 0xFF)
		b := float64((to >> shift) & 0xFF)
		return uintptr(a + (b-a)*share + 0.5)
	}
	return mix(0) | mix(8)<<8 | mix(16)<<16
}

// blitBits puts a device-pixel buffer down exactly where it belongs: no
// scaling, so the antialiasing that was rasterised into it survives.
func blitBits(hdc uintptr, left, top, width, height int32, pix []uint32) {
	if width <= 0 || height <= 0 || len(pix) < int(width)*int(height) {
		return
	}
	info := bitmapInfo{
		size:     40,
		width:    width,
		height:   -height,
		planes:   1,
		bitCount: 32,
	}
	procStretchDIBits.Call(hdc,
		uintptr(left), uintptr(top), uintptr(width), uintptr(height),
		0, 0, uintptr(width), uintptr(height),
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&info)),
		0, srccopy)
}

// sampledColor reads the colour already on the surface, which is what a shape
// with a curve has to be blended against.
func sampledColor(hdc uintptr, x, y int32, fallback uintptr) uintptr {
	if hdc == 0 {
		return fallback
	}
	value, _, _ := procGetPixel.Call(hdc, uintptr(x), uintptr(y))
	if int32(value) == -1 {
		return fallback
	}
	return uintptr(value) & 0xFFFFFF
}

func insideRounded(x, y, left, top, right, bottom, radius float64) bool {
	if x < left || x > right || y < top || y > bottom {
		return false
	}
	nearX, nearY := x, y
	if nearX < left+radius {
		nearX = left + radius
	} else if nearX > right-radius {
		nearX = right - radius
	}
	if nearY < top+radius {
		nearY = top + radius
	} else if nearY > bottom-radius {
		nearY = bottom - radius
	}
	dx, dy := x-nearX, y-nearY
	return dx*dx+dy*dy <= radius*radius
}

// roundedCoverage is the share of the device pixel at x,y inside a rounded
// rectangle, measured with a fixed grid of samples.
func roundedCoverage(x, y int32, left, top, right, bottom, radius float64) float64 {
	if radius <= 0 {
		if float64(x) >= left && float64(x+1) <= right && float64(y) >= top && float64(y+1) <= bottom {
			return 1
		}
		return 0
	}
	hits := 0
	for sy := 0; sy < shapeSamples; sy++ {
		for sx := 0; sx < shapeSamples; sx++ {
			px := float64(x) + (float64(sx)+0.5)/shapeSamples
			py := float64(y) + (float64(sy)+0.5)/shapeSamples
			if insideRounded(px, py, left, top, right, bottom, radius) {
				hits++
			}
		}
	}
	return float64(hits) / (shapeSamples * shapeSamples)
}

// discCoverage is the share of the device pixel inside a circle.
func discCoverage(x, y int32, cx, cy, radius float64) float64 {
	hits := 0
	for sy := 0; sy < shapeSamples; sy++ {
		for sx := 0; sx < shapeSamples; sx++ {
			px := float64(x) + (float64(sx)+0.5)/shapeSamples
			py := float64(y) + (float64(sy)+0.5)/shapeSamples
			dx, dy := px-cx, py-cy
			if dx*dx+dy*dy <= radius*radius {
				hits++
			}
		}
	}
	return float64(hits) / (shapeSamples * shapeSamples)
}

// roundRectAA fills a rounded rectangle and strokes its edge with a single
// antialiased pixel, blending the corners against what is already behind them.
func roundRectAA(hdc uintptr, box rect, radius int32, background, border, wall uintptr) {
	width := box.right - box.left
	height := box.bottom - box.top
	if width <= 0 || height <= 0 {
		return
	}
	limit := width
	if height < limit {
		limit = height
	}
	if radius < 0 {
		radius = 0
	}
	if radius > limit/2 {
		radius = limit / 2
	}
	edge := hairline()

	pix := make([]uint32, width*height)
	fillWith := func(area rect, color uintptr) {
		from, to := area, area
		value := pixelFor(color)
		for y := from.top; y < to.bottom; y++ {
			if y < 0 || y >= height {
				continue
			}
			for x := from.left; x < to.right; x++ {
				if x < 0 || x >= width {
					continue
				}
				pix[y*width+x] = value
			}
		}
	}

	// Straight edges and the middle are exact rectangles; only the four
	// corners need samples.
	fillWith(rect{radius, 0, width - radius, edge}, border)
	fillWith(rect{radius, height - edge, width - radius, height}, border)
	fillWith(rect{0, radius, edge, height - radius}, border)
	fillWith(rect{width - edge, radius, width, height - radius}, border)
	fillWith(rect{edge, radius, width - edge, height - radius}, background)
	fillWith(rect{radius, edge, width - radius, radius}, background)
	fillWith(rect{radius, height - radius, width - radius, height - edge}, background)

	// Coverage is measured in the panel's own coordinates: the corners are only
	// the region that needs sampling, not a shape of their own.
	inner_radius := float64(radius - edge)
	if inner_radius < 0 {
		inner_radius = 0
	}
	outer := func(x, y int32) float64 {
		return roundedCoverage(x, y, 0, 0, float64(width), float64(height), float64(radius))
	}
	inner := func(x, y int32) float64 {
		return roundedCoverage(x, y, float64(edge), float64(edge), float64(width-edge), float64(height-edge),
			inner_radius)
	}
	side := radius + edge
	for _, corner := range []rect{
		{0, 0, side, side},
		{width - side, 0, width, side},
		{0, height - side, side, height},
		{width - side, height - side, width, height},
	} {
		for y := corner.top; y < corner.bottom; y++ {
			for x := corner.left; x < corner.right; x++ {
				paint := blendColors(wall, border, outer(x, y))
				paint = blendColors(paint, background, inner(x, y))
				pix[y*width+x] = pixelFor(paint)
			}
		}
	}
	blitBits(hdc, box.left, box.top, width, height, pix)
}

// ringAA strokes a rounded outline inside box without touching what the box
// already holds: the straight sides are plain rectangles, the corners are
// blended against the fill the outline sits on.
func ringAA(hdc uintptr, box rect, radius int32, color, wall uintptr) {
	width := box.right - box.left
	height := box.bottom - box.top
	if width <= 0 || height <= 0 {
		return
	}
	limit := width
	if height < limit {
		limit = height
	}
	if radius > limit/2 {
		radius = limit / 2
	}
	if radius < 1 {
		radius = 1
	}
	edge := hairline()

	thickness := rect{box.left + radius, box.top, box.right - radius, box.top + edge}
	fillPixels(hdc, thickness, color)
	thickness = rect{box.left + radius, box.bottom - edge, box.right - radius, box.bottom}
	fillPixels(hdc, thickness, color)
	thickness = rect{box.left, box.top + radius, box.left + edge, box.bottom - radius}
	fillPixels(hdc, thickness, color)
	thickness = rect{box.right - edge, box.top + radius, box.right - edge + edge, box.bottom - radius}
	fillPixels(hdc, thickness, color)

	// Corners are sampled in the outline's own coordinates: the ring is what the
	// outer rounded rectangle covers minus what the inner one does.
	innerRadius := radius - edge
	if innerRadius < 0 {
		innerRadius = 0
	}
	side := radius + edge
	for _, corner := range []rect{
		{0, 0, side, side},
		{width - side, 0, width, side},
		{0, height - side, side, height},
		{width - side, height - side, width, height},
	} {
		pix := make([]uint32, side*side)
		for y := int32(0); y < side; y++ {
			for x := int32(0); x < side; x++ {
				outer := roundedCoverage(x, y, 0, 0, float64(width), float64(height), float64(radius))
				inner := roundedCoverage(x, y, float64(edge), float64(edge),
					float64(width-edge), float64(height-edge), float64(innerRadius))
				share := outer - inner
				if share < 0 {
					share = 0
				}
				pix[y*side+x] = pixelFor(blendColors(wall, color, share))
			}
		}
		blitBits(hdc, box.left+corner.left, box.top+corner.top, side, side, pix)
	}
}

// discAA fills an antialiased disc. The colour behind it is read from the
// surface, so the same call works on paper, on a card or inside a pill.
func discAA(hdc uintptr, cx, cy, radius int32, color uintptr) {
	if radius <= 0 {
		return
	}
	side := radius*2 + 3
	left := cx - radius - 1
	top := cy - radius - 1
	wall := sampledColor(hdc, cx+radius+2, cy, paper)

	pix := make([]uint32, side*side)
	for y := int32(0); y < side; y++ {
		for x := int32(0); x < side; x++ {
			share := discCoverage(x, y, float64(cx-left), float64(cy-top), float64(radius))
			pix[y*side+x] = pixelFor(blendColors(wall, color, share))
		}
	}
	blitBits(hdc, left, top, side, side, pix)
}

// brandMark draws the mark exactly as the icon does: a rounded evergreen
// square, four paper corner brackets and a paper dot, every edge sampled.
func brandMark(hdc uintptr, box rect) {
	width := box.right - box.left
	height := box.bottom - box.top
	if width <= 0 || height <= 0 {
		return
	}
	size := float64(width)
	radius := size * 15 / 64
	inset := size * 14 / 64
	arm := size * 11 / 64
	stroke := size * 4.6 / 64
	dot := size * 5.4 / 64
	cx := float64(box.left) + float64(width)/2
	cy := float64(box.top) + float64(height)/2

	inBracket := func(px, py float64) bool {
		lx, ly := px-float64(box.left), py-float64(box.top)
		near := func(value, low, high float64) bool { return value >= low && value <= high }
		// Four corners, mirrored: an arm along each edge plus the stroke that
		// turns the corner.
		if near(lx, inset, inset+stroke) && near(ly, inset, inset+arm) {
			return true
		}
		if near(ly, inset, inset+stroke) && near(lx, inset, inset+arm) {
			return true
		}
		if near(lx, size-inset-stroke, size-inset) && near(ly, inset, inset+arm) {
			return true
		}
		if near(ly, inset, inset+stroke) && near(lx, size-inset-arm, size-inset) {
			return true
		}
		if near(lx, inset, inset+stroke) && near(ly, size-inset-arm, size-inset) {
			return true
		}
		if near(ly, size-inset-stroke, size-inset) && near(lx, inset, inset+arm) {
			return true
		}
		if near(lx, size-inset-stroke, size-inset) && near(ly, size-inset-arm, size-inset) {
			return true
		}
		if near(ly, size-inset-stroke, size-inset) && near(lx, size-inset-arm, size-inset) {
			return true
		}
		return false
	}

	pix := make([]uint32, width*height)
	for y := int32(0); y < height; y++ {
		for x := int32(0); x < width; x++ {
			square, inkShare := 0, 0
			for sy := 0; sy < shapeSamples; sy++ {
				for sx := 0; sx < shapeSamples; sx++ {
					px := float64(box.left+x) + (float64(sx)+0.5)/shapeSamples
					py := float64(box.top+y) + (float64(sy)+0.5)/shapeSamples
					if insideRounded(px, py, float64(box.left), float64(box.top),
						float64(box.right), float64(box.bottom), radius) {
						square++
						dx, dy := px-cx, py-cy
						if inBracket(px, py) || dx*dx+dy*dy <= dot*dot {
							inkShare++
						}
					}
				}
			}
			total := float64(shapeSamples * shapeSamples)
			paint := blendColors(paper, accent, float64(square)/total)
			paint = blendColors(paint, paper2, float64(inkShare)/total)
			pix[y*width+x] = pixelFor(paint)
		}
	}
	blitBits(hdc, box.left, box.top, width, height, pix)
}
