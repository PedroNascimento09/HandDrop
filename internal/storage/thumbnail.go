package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	// 2048 px keeps a phone's pinch-zoom and the PC's preview sharp, while
	// staying bounded for a 3x display. The original is still the download.
	thumbnailEdge    = 2048
	thumbnailQuality = 92
	thumbnailPixels  = 40 * 1000 * 1000
	// tileEdge is what the 32-40 px received rows can actually show. Decoding
	// a 2048 px preview for every row is wasted work and wasted memory: the
	// small cache is derived once, then reused for as long as the temporary
	// preview directory lives.
	tileEdge    = 320
	tileQuality = 84
	// previewRevision is part of the cache key: a cached 1024 px preview from
	// an older build must not be served after the quality bump.
	previewRevision = "thumb-2048-q92"
	// direct marks tiles scaled straight from the original. Older builds cut
	// the tile from the 2048 px preview, so their cache entries stay separate.
	tileRevision = "tile-320-q84-direct-" + previewRevision
)

// thumbnailJPEG decodes a raster image and returns a small JPEG suitable for
// a desktop or phone card. It deliberately refuses enormous images: decoding
// a 200 MP photo just to draw a 2048 px thumbnail can cost hundreds of MB.
func thumbnailJPEG(path string) ([]byte, error) {
	return scaledJPEG(path, thumbnailEdge, thumbnailQuality)
}

// tileJPEG decodes an image and returns the small, already-oriented JPEG used
// by the received rows.
func tileJPEG(path string) ([]byte, error) {
	return scaledJPEG(path, tileEdge, tileQuality)
}

func scaledJPEG(path string, edge, quality int) ([]byte, error) {
	frame, err := scaledImage(path, edge)
	if err != nil {
		return nil, err
	}
	return encodeJPEG(frame, quality)
}

// previewAndTileJPEG returns both cache images from a single decode: the
// bounded preview and the small tile derived from that same frame. Building
// the tile separately meant decoding the 2048 px preview file again, which
// cost a second JPEG decode and a second read for every photo.
func previewAndTileJPEG(path string) (preview, tile []byte, err error) {
	frame, err := scaledImage(path, thumbnailEdge)
	if err != nil {
		return nil, nil, err
	}
	preview, err = encodeJPEG(frame, thumbnailQuality)
	if err != nil {
		return nil, nil, err
	}
	tile, err = encodeJPEG(shrinkRGBA(frame, tileEdge), tileQuality)
	if err != nil {
		return nil, nil, err
	}
	return preview, tile, nil
}

// shrinkRGBA fits an already-oriented frame into edge pixels.
func shrinkRGBA(source *image.RGBA, edge int) *image.RGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return source
	}
	scale := float64(edge) / float64(width)
	if vertical := float64(edge) / float64(height); vertical < scale {
		scale = vertical
	}
	if scale >= 1 {
		return source
	}
	outWidth := max(1, int(float64(width)*scale))
	outHeight := max(1, int(float64(height)*scale))
	target := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	boxDownscale(source, target, width, height, outWidth, outHeight)
	return target
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// scaledImage decodes the source once and returns the oriented frame, bounded
// so its longest edge is edge pixels.
func scaledImage(path string, edge int) (*image.RGBA, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > thumbnailPixels {
		return nil, errors.New("image too large for a thumbnail")
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	source, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, errors.New("empty image")
	}
	orientation := imageOrientation(path)
	displayWidth, displayHeight := width, height
	if orientation >= 5 && orientation <= 8 {
		displayWidth, displayHeight = height, width
	}
	scale := float64(edge) / float64(displayWidth)
	if vertical := float64(edge) / float64(displayHeight); vertical < scale {
		scale = vertical
	}
	if scale >= 1 {
		scale = 1
	}
	outWidth := max(1, int(float64(width)*scale))
	outHeight := max(1, int(float64(height)*scale))

	// Average the source pixels that fall inside each output pixel. Nearest
	// neighbour turned a one-pixel highlight into a flat block when a 48 MP
	// photo was reduced for the card; an area average keeps the detail that
	// makes a zoomed preview look like the photo rather than an upscale.
	target := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	boxDownscale(source, target, width, height, outWidth, outHeight)
	return orientImage(target, orientation), nil
}

// boxDownscale fills target with the area average of source. Each concrete
// image type is read through its own slice: the old loop called
// image.Image.At for every source pixel, which cost an interface call and one
// heap allocation per pixel, so a 12 MP photo spent a second and twelve
// million allocations in the scaler alone. Averages for YCbCr are taken in
// YCbCr space, which is where JPEG stores them anyway.
func boxDownscale(source image.Image, target *image.RGBA, width, height, outWidth, outHeight int) {
	workers := runtime.GOMAXPROCS(0)
	if workers > 4 {
		workers = 4
	}
	if outHeight < 64 || workers < 2 {
		boxDownscaleRows(source, target, width, height, outWidth, outHeight, 0, outHeight)
		return
	}

	// Each worker owns a band of rows and writes only its own pixels, so the
	// bands need no locking. A 12 MP preview spends most of its time in this
	// loop once the decoder is done, and it is embarrassingly parallel.
	var wg sync.WaitGroup
	band := (outHeight + workers - 1) / workers
	for start := 0; start < outHeight; start += band {
		end := start + band
		if end > outHeight {
			end = outHeight
		}
		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()
			boxDownscaleRows(source, target, width, height, outWidth, outHeight, start, end)
		}(start, end)
	}
	wg.Wait()
}

// boxDownscaleRows fills outHeight rows [from, to) of target.
func boxDownscaleRows(source image.Image, target *image.RGBA, width, height, outWidth, outHeight, from, to int) {
	bounds := source.Bounds()
	for y := from; y < to; y++ {
		y0 := bounds.Min.Y + y*height/outHeight
		y1 := bounds.Min.Y + (y+1)*height/outHeight
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < outWidth; x++ {
			x0 := bounds.Min.X + x*width/outWidth
			x1 := bounds.Min.X + (x+1)*width/outWidth
			if x1 <= x0 {
				x1 = x0 + 1
			}
			out := target.PixOffset(x, y)
			switch src := source.(type) {
			case *image.YCbCr:
				// Luma is read straight from the row slice; chroma is stored
				// subsampled (4:2:0 by default), so one sample for the whole box
				// is both cheaper and closer to what the decoder kept.
				var sumY, count uint64
				for sy := y0; sy < y1; sy++ {
					index := src.YOffset(x0, sy)
					for sx := x0; sx < x1; sx++ {
						sumY += uint64(src.Y[index])
						index++
						count++
					}
				}
				if count == 0 {
					continue
				}
				chroma := src.COffset(x0, y0)
				red, green, blue := color.YCbCrToRGB(uint8(sumY/count), src.Cb[chroma], src.Cr[chroma])
				target.Pix[out] = red
				target.Pix[out+1] = green
				target.Pix[out+2] = blue
				target.Pix[out+3] = 0xff
			case *image.RGBA:
				var sumR, sumG, sumB, sumA, count uint64
				for sy := y0; sy < y1; sy++ {
					row := src.PixOffset(x0, sy)
					for sx := x0; sx < x1; sx++ {
						sumR += uint64(src.Pix[row])
						sumG += uint64(src.Pix[row+1])
						sumB += uint64(src.Pix[row+2])
						sumA += uint64(src.Pix[row+3])
						row += 4
						count++
					}
				}
				if count == 0 {
					continue
				}
				target.Pix[out] = uint8(sumR / count)
				target.Pix[out+1] = uint8(sumG / count)
				target.Pix[out+2] = uint8(sumB / count)
				target.Pix[out+3] = uint8(sumA / count)
			case *image.NRGBA:
				var sumR, sumG, sumB, sumA, count uint64
				for sy := y0; sy < y1; sy++ {
					row := src.PixOffset(x0, sy)
					for sx := x0; sx < x1; sx++ {
						sumR += uint64(src.Pix[row])
						sumG += uint64(src.Pix[row+1])
						sumB += uint64(src.Pix[row+2])
						sumA += uint64(src.Pix[row+3])
						row += 4
						count++
					}
				}
				if count == 0 {
					continue
				}
				target.Pix[out] = uint8(sumR / count)
				target.Pix[out+1] = uint8(sumG / count)
				target.Pix[out+2] = uint8(sumB / count)
				target.Pix[out+3] = uint8(sumA / count)
			case *image.Gray:
				var sum, count uint64
				for sy := y0; sy < y1; sy++ {
					row := src.PixOffset(x0, sy)
					for sx := x0; sx < x1; sx++ {
						sum += uint64(src.Pix[row])
						row++
						count++
					}
				}
				if count == 0 {
					continue
				}
				value := uint8(sum / count)
				target.Pix[out] = value
				target.Pix[out+1] = value
				target.Pix[out+2] = value
				target.Pix[out+3] = 0xff
			default:
				var red, green, blue, alpha, count uint64
				for sy := y0; sy < y1; sy++ {
					for sx := x0; sx < x1; sx++ {
						r, g, b, a := source.At(sx, sy).RGBA()
						red += uint64(r)
						green += uint64(g)
						blue += uint64(b)
						alpha += uint64(a)
						count++
					}
				}
				if count == 0 {
					continue
				}
				target.Pix[out] = uint8(red / count >> 8)
				target.Pix[out+1] = uint8(green / count >> 8)
				target.Pix[out+2] = uint8(blue / count >> 8)
				target.Pix[out+3] = uint8(alpha / count >> 8)
			}
		}
	}
}

func orientImage(source *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return source
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	targetWidth, targetHeight := width, height
	if orientation >= 5 {
		targetWidth, targetHeight = height, width
	}
	target := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	for y := 0; y < targetHeight; y++ {
		for x := 0; x < targetWidth; x++ {
			var sx, sy int
			switch orientation {
			case 2: // mirror horizontal
				sx, sy = width-1-x, y
			case 3: // rotate 180
				sx, sy = width-1-x, height-1-y
			case 4: // mirror vertical
				sx, sy = x, height-1-y
			case 5: // transpose
				sx, sy = y, x
			case 6: // rotate 90 clockwise
				sx, sy = y, height-1-x
			case 7: // transverse
				sx, sy = width-1-y, height-1-x
			case 8: // rotate 270 clockwise
				sx, sy = width-1-y, x
			}
			target.Set(x, y, source.At(bounds.Min.X+sx, bounds.Min.Y+sy))
		}
	}
	return target
}

// imageOrientation reads the EXIF orientation from a JPEG APP1 segment. It
// reads a bounded prefix instead of the whole photo; PNG, GIF and malformed
// JPEGs fall back to orientation 1 (no transform).
func imageOrientation(path string) int {
	file, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer file.Close()
	head := make([]byte, 256*1024)
	n, _ := file.Read(head)
	head = head[:n]
	if len(head) < 4 || head[0] != 0xff || head[1] != 0xd8 {
		return 1
	}
	for offset := 2; offset+2 <= len(head); {
		if head[offset] != 0xff {
			return 1
		}
		marker := head[offset+1]
		offset += 2
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		if offset+2 > len(head) {
			return 1
		}
		length := int(binary.BigEndian.Uint16(head[offset : offset+2]))
		if length < 2 || offset+length > len(head) {
			return 1
		}
		if marker == 0xe1 && length >= 8 && string(head[offset+2:offset+8]) == "Exif\x00\x00" {
			return parseTIFFOrientation(head[offset+8 : offset+length])
		}
		offset += length
	}
	return 1
}

func parseTIFFOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	// Both byte orders are assigned below; the default case returns before
	// the value is read, so there is nothing to initialise here.
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(data[4:8]))
	if ifd < 0 || ifd+2 > len(data) {
		return 1
	}
	count := int(order.Uint16(data[ifd : ifd+2]))
	for index := 0; index < count; index++ {
		entry := ifd + 2 + index*12
		if entry+12 > len(data) {
			break
		}
		if order.Uint16(data[entry:entry+2]) != 0x0112 {
			continue
		}
		if order.Uint16(data[entry+2:entry+4]) != 3 || order.Uint32(data[entry+4:entry+8]) < 1 {
			return 1
		}
		value := int(order.Uint16(data[entry+8 : entry+10]))
		if value >= 1 && value <= 8 {
			return value
		}
		return 1
	}
	return 1
}

func isRaster(path string) bool {
	return fileExt(path) == ".jpg" || fileExt(path) == ".jpeg" ||
		fileExt(path) == ".png" || fileExt(path) == ".gif" ||
		fileExt(path) == ".webp"
}

func fileExt(path string) string {
	return strings.ToLower(filepath.Ext(path))
}
