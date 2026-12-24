//go:build windows

package appui

import (
	"image"
	"sync"
	"syscall"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/brand"
)

// brandArts caches the hand at each size it has been drawn at. Resizing with
// the area filter is the most expensive part of painting the masthead, and
// the size only changes when the window zoom does.
var brandArts sync.Map // map[[2]int]*image.NRGBA

func brandArt(width, height int) *image.NRGBA {
	key := [2]int{width, height}
	if cached, ok := brandArts.Load(key); ok {
		return cached.(*image.NRGBA)
	}
	art := brand.Resize(brand.Hand(), width, height)
	if art != nil {
		brandArts.Store(key, art)
	}
	return art
}

// brandMark paints the hand itself, with its transparency composited onto the
// paper gradient already on the surface. A row sample is enough because the
// masthead backdrop varies only vertically; the hand never brings a tile.
func brandMark(hdc uintptr, box rect) {
	if hdc == 0 {
		return
	}
	source := brand.Hand()
	boxWidth := int(box.right - box.left)
	boxHeight := int(box.bottom - box.top)
	if source == nil || boxWidth <= 0 || boxHeight <= 0 {
		return
	}

	width, height := boxWidth, boxHeight
	sourceWidth := source.Bounds().Dx()
	sourceHeight := source.Bounds().Dy()
	if sourceWidth*height > width*sourceHeight {
		height = width * sourceHeight / sourceWidth
	} else {
		width = height * sourceWidth / sourceHeight
	}
	if width < 1 || height < 1 {
		return
	}
	art := brandArt(width, height)
	if art == nil {
		return
	}

	left := box.left + int32((boxWidth-width)/2)
	top := box.top + int32((boxHeight-height)/2)
	pix := takeShapePix(boxWidth * boxHeight)
	defer putShapePix(pix)
	for y := 0; y < boxHeight; y++ {
		wall := sampledColor(hdc, box.left+1, box.top+int32(y), paper)
		for x := 0; x < boxWidth; x++ {
			paint := wall
			px := x - int(left-box.left)
			py := y - int(top-box.top)
			if px >= 0 && px < width && py >= 0 && py < height {
				i := art.PixOffset(px, py)
				alpha := art.Pix[i+3]
				if alpha != 0 {
					color := rgb(art.Pix[i], art.Pix[i+1], art.Pix[i+2])
					paint = blendColors(wall, color, float64(alpha)/255)
				}
			}
			pix[y*boxWidth+x] = pixelFor(paint)
		}
	}
	blitBits(hdc, box.left, box.top, int32(boxWidth), int32(boxHeight), pix)
}

// makeMarkIcon turns the square hand icon into a Windows icon with a real
// alpha channel and an AND mask for hosts that still ignore alpha.
func makeMarkIcon(size int) syscall.Handle {
	if size <= 0 {
		return 0
	}
	art := brand.Resize(brand.Icon(), size, size)
	if art == nil {
		return 0
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screen)

	info := bitmapInfo{size: 40, width: int32(size), height: -int32(size), planes: 1, bitCount: 32}
	var bits unsafe.Pointer
	bitmap, _, _ := procCreateDIBSection.Call(screen, uintptr(unsafe.Pointer(&info)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(bitmap)

	pixels := unsafe.Slice((*byte)(bits), size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			i := art.PixOffset(x, y)
			p := (y*size + x) * 4
			pixels[p] = art.Pix[i+2]
			pixels[p+1] = art.Pix[i+1]
			pixels[p+2] = art.Pix[i]
			pixels[p+3] = art.Pix[i+3]
		}
	}

	stride := ((size + 15) / 16) * 2
	maskBits := make([]byte, stride*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if pixels[(y*size+x)*4+3] < 128 {
				maskBits[y*stride+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	mask, _, _ := procCreateBitmap.Call(uintptr(size), uintptr(size), 1, 1, 0)
	if mask == 0 {
		return 0
	}
	defer procDeleteObject.Call(mask)
	if len(maskBits) > 0 {
		procSetBitmapBits.Call(mask, uintptr(len(maskBits)), uintptr(unsafe.Pointer(&maskBits[0])))
	}

	iconInfoValue := iconInfo{fIcon: 1, hbmMask: syscall.Handle(mask), hbmColor: syscall.Handle(bitmap)}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&iconInfoValue)))
	return syscall.Handle(icon)
}
