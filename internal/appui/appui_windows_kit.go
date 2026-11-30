//go:build windows

package appui

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The drawing kit: text, panels, strokes, glyphs and geometry helpers.

func drawMixed(hdc uintptr, box rect, _ syscall.Handle, parts []piece) {
	total := int32(0)
	for _, part := range parts {
		total += textWidth(hdc, part.text, part.font)
	}
	x := (box.left + box.right - total) / 2
	for _, part := range parts {
		flags := uintptr(dtSingleLine | dtVCenter | dtNoPrefix)
		if strings.ContainsRune(part.text, '\n') {
			flags = dtNoPrefix | dtWordBreak
		}
		drawText(hdc, part.text, rect{x, box.top, box.right, box.bottom}, part.font, part.color, flags)
		x += textWidth(hdc, part.text, part.font)
	}
}

// textWidth measures in design units, so layout can stay zoom-agnostic while
// the glyphs are already cut at the display's real size.

func textWidth(hdc uintptr, text string, font syscall.Handle) int32 {
	if text == "" || font == 0 {
		return 0
	}
	key := widthKey{font: font, text: text}
	if width, ok := widthCache[key]; ok {
		return width
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	defer procSelectObject.Call(hdc, previous)
	defer procSetCharExtra.Call(hdc, 0)
	procSetCharExtra.Call(hdc, uintptr(trackingFor(font)))

	var size struct{ width, height, a, b int32 }
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(value)), uintptr(len([]rune(text))),
		uintptr(unsafe.Pointer(&size)))
	width := int32(math.Round(float64(size.width) / gdiZoom))
	widthCache[key] = width
	return width
}

func drawText(hdc uintptr, text string, box rect, font syscall.Handle, color, flags uintptr) {
	if text == "" || font == 0 {
		return
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	// DrawText right-aligns with the face's own advance, which does not include
	// the letter-spacing it then draws with: a tracked label pushed against the
	// right edge had its last glyph clipped. Measure it here instead.
	if flags&dtRight != 0 {
		if extra := trackingFor(font); extra > 0 {
			wide := textWidth(hdc, text, font)
			box.left = box.right - wide
			box.right = box.right + extra
			flags &^= dtRight
		}
	}
	target := deviceRect(box)
	auditText(hdc, text, box, font, flags)
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	procSetBkMode.Call(hdc, 1) // transparent
	procSetTextColor.Call(hdc, color)
	if extra := trackingFor(font); extra > 0 {
		procSetCharExtra.Call(hdc, uintptr(extra))
		defer procSetCharExtra.Call(hdc, 0)
	}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&target)), flags)
	procSelectObject.Call(hdc, previous)
}

// auditText measures a string in the pixels the frame will draw it in, so the
// proofs can compare it with the rectangle it was given.

func auditText(hdc uintptr, text string, box rect, font syscall.Handle, flags uintptr) {
	if audit == nil || font == 0 {
		return
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	defer procSelectObject.Call(hdc, previous)
	defer procSetCharExtra.Call(hdc, 0)
	procSetCharExtra.Call(hdc, uintptr(trackingFor(font)))

	tm := textMetric{}
	procGetTextMetricsW.Call(hdc, uintptr(unsafe.Pointer(&tm)))

	// DT_CALCRECT lays the string out exactly as the draw will: same rectangle,
	// same wrapping flags.
	wrapped := deviceRect(box)
	if value, err := syscall.UTF16PtrFromString(text); err == nil {
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0),
			uintptr(unsafe.Pointer(&wrapped)), flags|dtCalcRect)
	}

	wide := int32(0)
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		value, err := syscall.UTF16PtrFromString(line)
		if err != nil {
			continue
		}
		var size struct{ width, height, a, b int32 }
		procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(value)), uintptr(len([]rune(line))),
			uintptr(unsafe.Pointer(&size)))
		if size.width > wide {
			wide = size.width
		}
	}
	height := tm.height
	if wrapped.bottom > wrapped.top {
		height = wrapped.bottom - wrapped.top
	}
	audit.texts = append(audit.texts, textDraw{
		box:      box,
		pixels:   deviceRect(box),
		width:    wide,
		height:   height,
		ellipsis: flags&dtEndEllipse != 0,
		wraps:    flags&dtWordBreak != 0,
		text:     text,
	})
}

// deviceRect maps a design rectangle onto the pixel grid.

func deviceRect(box rect) rect {
	return rect{
		left:   devicePixels(box.left, gdiZoom),
		top:    devicePixels(box.top, gdiZoom),
		right:  devicePixels(box.right, gdiZoom),
		bottom: devicePixels(box.bottom, gdiZoom),
	}
}

// drawGlyph is the brand mark: four corner brackets around a dot, the same
// shape the page draws in SVG.

func drawGlyph(hdc uintptr, box rect, color uintptr) {
	pen := penFor(color, hairline())
	previous, _, _ := procSelectObject.Call(hdc, pen)
	procSetBkMode.Call(hdc, 1)
	brush, _, _ := procGetStockObject.Call(nullBrush)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)

	pixels := deviceRect(box)
	wide := pixels.right - pixels.left
	tall := pixels.bottom - pixels.top
	unit := wide / 4
	if tall/4 < unit {
		unit = tall / 4
	}

	// Four L-shaped corners.
	for _, corner := range []struct{ x, y, dx, dy int32 }{
		{pixels.left, pixels.top, 1, 1},
		{pixels.right, pixels.top, -1, 1},
		{pixels.left, pixels.bottom, 1, -1},
		{pixels.right, pixels.bottom, -1, -1},
	} {
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y), 0)
		procLineTo.Call(hdc, uintptr(corner.x+corner.dx*unit), uintptr(corner.y))
		procMoveToEx.Call(hdc, uintptr(corner.x), uintptr(corner.y), 0)
		procLineTo.Call(hdc, uintptr(corner.x), uintptr(corner.y+corner.dy*unit))
	}

	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, previous)

	radius := int32(math.Round(float64(wide) * 0.12))
	if radius < 2 {
		radius = 2
	}
	circle(hdc, box.left+(box.right-box.left)/2, box.top+(box.bottom-box.top)/2, radius, color)
}

// circle fills a small disc, used for the status dot and the mark's centre.
// It is blended into what is already on the surface, so a four-pixel dot comes
// out round instead of stepped.

func circle(hdc uintptr, x, y, radius int32, color uintptr) {
	discAA(hdc, devicePixels(x, gdiZoom), devicePixels(y, gdiZoom),
		max32(1, devicePixels(radius, gdiZoom)), color)
}

// trackingFor is the letter-spacing a face is drawn with.

func trackingFor(font syscall.Handle) int32 {
	return fontTracking[font]
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// hairline is one design pixel in device pixels, never zero.

func hairline() int32 {
	width := devicePixels(1, gdiZoom)
	if width < 1 {
		width = 1
	}
	return width
}

func solid(color uintptr) uintptr {
	if handle, ok := brushCache[color]; ok {
		return handle
	}
	handle, _, _ := procCreateSolidBrush.Call(color)
	brushCache[color] = handle
	return handle
}

func penFor(color uintptr, width int32) uintptr {
	key := penKey{color: color, width: width}
	if handle, ok := penCache[key]; ok {
		return handle
	}
	handle, _, _ := procCreatePen.Call(0, uintptr(width), color)
	penCache[key] = handle
	return handle
}

// raisedPanel is the card shape: a soft offset shadow under a rounded sheet.
// One layer is enough to lift the cards off the paper without turning the
// window into a drop-shadow exercise.

func raisedPanel(hdc uintptr, box rect, background, border uintptr, radius int32) {
	shade := rect{box.left + 2, box.top + 5, box.right + 2, box.bottom + 5}
	panel(hdc, shade, shadow, shadow, radius)
	panel(hdc, box, background, border, radius)
}

// centerX is the horizontal middle of a rectangle.

func panel(hdc uintptr, box rect, background, border uintptr, radius int32) {
	pixels := deviceRect(box)
	wall := sampledColor(hdc, pixels.left-2, pixels.top-2, paper)
	roundRectAA(hdc, pixels, max32(1, devicePixels(radius, gdiZoom)), background, border, wall)
}

// stroke outlines a rectangle inside an existing panel.

func stroke(hdc uintptr, box rect, color uintptr, width, inset, radius int32) {
	pixels := deviceRect(box)
	edge := devicePixels(inset, gdiZoom)
	pixels = rect{pixels.left + edge, pixels.top + edge, pixels.right - edge, pixels.bottom - edge}
	wall := sampledColor(hdc, (pixels.left+pixels.right)/2, (pixels.top+pixels.bottom)/2, paper)
	ringAA(hdc, pixels, max32(1, devicePixels(radius, gdiZoom)), color, wall)
}

// hotkeyLine prints the send shortcut as separate keycaps, the way a keyboard
// labels it, instead of one run-on token.

func dashedBorder(hdc uintptr, box rect, color uintptr, width, radius int32, dash, gap float64) {
	pixels := deviceRect(box)
	r := float64(max32(0, devicePixels(radius, gdiZoom)))
	x0, y0 := float64(pixels.left), float64(pixels.top)
	x1, y1 := float64(pixels.right), float64(pixels.bottom)
	var path [][2]float64
	line := func(ax, ay, bx, by float64) {
		steps := int(math.Hypot(bx-ax, by-ay))
		if steps < 1 {
			steps = 1
		}
		for i := 0; i <= steps; i++ {
			k := float64(i) / float64(steps)
			path = append(path, [2]float64{ax + (bx-ax)*k, ay + (by-ay)*k})
		}
	}
	arc := func(cx, cy, from float64) {
		steps := int(r)
		if steps < 2 {
			steps = 2
		}
		for i := 0; i <= steps; i++ {
			a := from + math.Pi/2*float64(i)/float64(steps)
			path = append(path, [2]float64{cx + r*math.Cos(a), cy + r*math.Sin(a)})
		}
	}
	if r > 0 && x1-x0 > 2*r && y1-y0 > 2*r {
		line(x0+r, y0, x1-r, y0)
		arc(x1-r, y0+r, -math.Pi/2)
		line(x1, y0+r, x1, y1-r)
		arc(x1-r, y1-r, 0)
		line(x1-r, y1, x0+r, y1)
		arc(x0+r, y1-r, math.Pi/2)
		line(x0, y1-r, x0, y0+r)
		arc(x0+r, y0+r, math.Pi)
	} else {
		line(x0, y0, x1, y0)
		line(x1, y0, x1, y1)
		line(x1, y1, x0, y1)
		line(x0, y1, x0, y0)
	}
	if len(path) == 0 {
		return
	}
	if dash < 1 {
		dash = 1
	}
	if gap < 1 {
		gap = 1
	}
	period := dash + gap
	pen := penFor(color, width)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	drawing := false
	var startX, startY float64
	for i, at := range path {
		on := math.Mod(float64(i), period) < dash
		if on && !drawing {
			startX, startY, drawing = at[0], at[1], true
		}
		if drawing && (!on || i == len(path)-1) {
			procMoveToEx.Call(hdc, uintptr(math.Round(startX)), uintptr(math.Round(startY)), 0)
			procLineTo.Call(hdc, uintptr(math.Round(at[0])), uintptr(math.Round(at[1])))
			drawing = false
		}
	}
	procSelectObject.Call(hdc, previous)
}

// drawFrame puts the QR bitmap down at design coordinates. The source is
// decoded larger than it is shown and halftoned down, which keeps the modules
// square instead of letting them shimmer.

func drawFrame(hdc uintptr, picture *frame, x, y int32, side int32) {
	if picture == nil || picture.size <= 0 || len(picture.pix) != picture.size*picture.size*4 {
		return
	}
	info := bitmapInfo{
		size:     40,
		width:    int32(picture.size),
		height:   -int32(picture.size),
		planes:   1,
		bitCount: 32,
	}
	procSetStretchBltMode.Call(hdc, halftone)
	procSetBrushOrgEx.Call(hdc, 0, 0, 0)
	left := devicePixels(x, gdiZoom)
	top := devicePixels(y, gdiZoom)
	width := devicePixels(side, gdiZoom)
	procStretchDIBits.Call(hdc,
		uintptr(left), uintptr(top), uintptr(width), uintptr(width),
		0, 0, uintptr(picture.size), uintptr(picture.size),
		uintptr(unsafe.Pointer(&picture.pix[0])),
		uintptr(unsafe.Pointer(&info)),
		0, srccopy)
}

// fill paints a design rectangle.

func fill(hdc uintptr, box rect, color uintptr) {
	pixels := deviceRect(box)
	fillPixels(hdc, pixels, color)
}

// fillPixels paints a rectangle that is already in device pixels.

func fillPixels(hdc uintptr, box rect, color uintptr) {
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&box)), solid(color))
}

func filename(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 && i+1 < len(path) {
		return path[i+1:]
	}
	return path
}

func countdown(deadline time.Time) string {
	left := int(deadline.Sub(clock()).Seconds())
	if left < 0 {
		left = 0
	}
	return fmt.Sprintf("expires in %d:%02d", left/60, left%60)
}
