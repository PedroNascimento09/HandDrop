// Package brand carries the one hand drawing every HandDrop surface uses.
// The artwork is transparent outside the hand: the taskbar, tray, shortcut and
// masthead show the hand itself, never a tile around it.
package brand

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"sync"
)

//go:embed hand.png
var HandPNG []byte

//go:embed icon.png
var IconPNG []byte

//go:embed icon-192.png
var Icon192PNG []byte

var (
	handOnce sync.Once
	hand     *image.NRGBA
	iconOnce sync.Once
	icon     *image.NRGBA
)

// Hand is the tightly cropped drawing used beside the wordmark and in the
// browser header. It keeps the hand's natural 6:5 proportions.
func Hand() *image.NRGBA {
	handOnce.Do(func() { hand = decode(HandPNG) })
	return hand
}

// Icon is the square 512px canvas used for favicons, manifests, the taskbar,
// the tray and the executable; the hand is centred with transparent padding.
func Icon() *image.NRGBA {
	iconOnce.Do(func() { icon = decode(IconPNG) })
	return icon
}

func decode(data []byte) *image.NRGBA {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if nrgba, ok := source.(*image.NRGBA); ok && nrgba.Bounds().Min == (image.Point{}) {
		return nrgba
	}
	bounds := source.Bounds()
	next := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(next, next.Bounds(), source, bounds.Min, draw.Src)
	return next
}

// Resize fits the drawing into width × height with an area filter. Alpha is
// averaged premultiplied, so downscaling the outline never leaves a pale halo
// around the hand when it sits on the dark window or the taskbar.
func Resize(source *image.NRGBA, width, height int) *image.NRGBA {
	if source == nil || width <= 0 || height <= 0 {
		return nil
	}
	sourceWidth := source.Bounds().Dx()
	sourceHeight := source.Bounds().Dy()
	if sourceWidth <= 0 || sourceHeight <= 0 {
		return nil
	}
	target := image.NewNRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		sy0 := y * sourceHeight / height
		sy1 := (y + 1) * sourceHeight / height
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		if sy1 > sourceHeight {
			sy1 = sourceHeight
		}
		for x := 0; x < width; x++ {
			sx0 := x * sourceWidth / width
			sx1 := (x + 1) * sourceWidth / width
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sx1 > sourceWidth {
				sx1 = sourceWidth
			}

			var alpha, red, green, blue uint64
			var count uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					i := source.PixOffset(sx, sy)
					a := uint64(source.Pix[i+3])
					alpha += a
					red += uint64(source.Pix[i]) * a
					green += uint64(source.Pix[i+1]) * a
					blue += uint64(source.Pix[i+2]) * a
					count++
				}
			}
			if count == 0 || alpha == 0 {
				continue
			}
			i := target.PixOffset(x, y)
			target.Pix[i+3] = byte((alpha + count/2) / count)
			target.Pix[i] = byte((red + alpha/2) / alpha)
			target.Pix[i+1] = byte((green + alpha/2) / alpha)
			target.Pix[i+2] = byte((blue + alpha/2) / alpha)
		}
	}
	return target
}
