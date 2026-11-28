package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
)

const (
	thumbnailEdge   = 512
	thumbnailPixels = 40 * 1000 * 1000
)

// thumbnailJPEG decodes a raster image and returns a small JPEG suitable for
// a desktop or phone card. It deliberately refuses enormous images: decoding
// a 200 MP photo just to draw a 512 px thumbnail can cost hundreds of MB.
func thumbnailJPEG(path string) ([]byte, error) {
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
	scale := float64(thumbnailEdge) / float64(displayWidth)
	if vertical := float64(thumbnailEdge) / float64(displayHeight); vertical < scale {
		scale = vertical
	}
	if scale >= 1 {
		scale = 1
	}
	outWidth := max(1, int(float64(width)*scale))
	outHeight := max(1, int(float64(height)*scale))

	target := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := 0; y < outHeight; y++ {
		sy := bounds.Min.Y + y*height/outHeight
		for x := 0; x < outWidth; x++ {
			sx := bounds.Min.X + x*width/outWidth
			target.Set(x, y, source.At(sx, sy))
		}
	}
	target = orientImage(target, orientation)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, target, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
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
	var order binary.ByteOrder = binary.BigEndian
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
