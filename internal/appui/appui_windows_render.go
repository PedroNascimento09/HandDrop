//go:build windows

package appui

import (
	"errors"
	"image"
	"image/png"
	"os"
	"unsafe"
)

// Off-screen frames: the compose call the window paints through, drawn into a
// DIB section instead of a window. That is how the scale proofs measure the
// pixels at 100, 125, 150 and 200 percent without owning a HiDPI monitor.

type renderedFrame struct {
	width  int32
	height int32
	zoom   float64
	pix    []byte // BGRA, top-down, width*height*4
	audit  frameAudit
}

func (f *renderedFrame) at(x, y int32) (uint8, uint8, uint8) {
	if x < 0 || y < 0 || x >= f.width || y >= f.height {
		return 0, 0, 0
	}
	i := (int(y)*int(f.width) + int(x)) * 4
	return f.pix[i+2], f.pix[i+1], f.pix[i]
}

func (f *renderedFrame) image() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(f.width), int(f.height)))
	for i := 0; i < len(f.pix); i += 4 {
		img.Pix[i+0] = f.pix[i+2]
		img.Pix[i+1] = f.pix[i+1]
		img.Pix[i+2] = f.pix[i]
		img.Pix[i+3] = 0xff
	}
	return img
}

func (f *renderedFrame) save(path string) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	return png.Encode(out, f.image())
}

// renderOffscreen composes one frame at width×height device pixels and hands
// back its pixels. A non-zero forced zoom overrides the window's scale (the cold
// start at a given display scale); zero draws at whatever the window's own dpi
// now says, which is how a hot scale change is measured.
func (w *Window) renderOffscreen(width, height int32, forced float64) (*renderedFrame, error) {
	if width <= 0 || height <= 0 || forced < 0 {
		return nil, errors.New("appui: empty frame")
	}
	zoom := forced
	if zoom > 0 {
		w.mu.Lock()
		w.forced = forced
		w.mu.Unlock()
	} else {
		zoom = w.zoomFor(width, height)
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, errors.New("appui: no screen DC")
	}
	defer procReleaseDC.Call(0, screen)

	dc, _, _ := procCreateCompatibleDC.Call(screen)
	if dc == 0 {
		return nil, errors.New("appui: no memory DC")
	}
	var bits unsafe.Pointer
	info := bitmapInfo{size: 40, width: width, height: -height, planes: 1, bitCount: 32}
	bitmap, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		procDeleteDC.Call(dc)
		return nil, errors.New("appui: no DIB section")
	}
	old, _, _ := procSelectObject.Call(dc, bitmap)
	defer func() {
		procSelectObject.Call(dc, old)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(dc)
	}()

	// An off-screen frame belongs to a proof window that is thrown away.
	// Release the fonts it cut so a repeated suite cannot exhaust the
	// process-wide GDI handle quota while the next window starts fresh.
	defer w.releaseFonts()

	frame := &renderedFrame{width: width, height: height, zoom: zoom}
	frame.audit.flags = map[string]int32{}

	previous := audit
	audit = &frame.audit
	defer func() { audit = previous }()

	w.mu.Lock()
	w.hits = w.hits[:0]
	w.mu.Unlock()

	size := int(width) * int(height) * 4
	pixels := unsafe.Slice((*byte)(bits), size)
	w.compose(dc, pixels, width, height, zoom)

	// Copy the hotspots with the pixels, so a later frame cannot change what
	// this one recorded.
	w.mu.Lock()
	frame.audit.hotspots = append([]hotspot(nil), w.hits...)
	w.mu.Unlock()

	frame.pix = make([]byte, size)
	copy(frame.pix, pixels)
	return frame, nil
}
