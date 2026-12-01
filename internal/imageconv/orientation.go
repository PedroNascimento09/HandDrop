package imageconv

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
)

type step struct {
	mirror int
	turns  int
}

type layout struct {
	steps  []step
	width  int
	height int
}

func (l layout) target() (int, int) {
	width, height := l.width, l.height
	for _, item := range l.steps {
		if item.turns%2 == 1 {
			width, height = height, width
		}
	}
	return width, height
}

type boxSpan struct {
	start   int
	end     int
	payload int
	typ     string
}

func readBoxes(data []byte, start, end int) []boxSpan {
	var out []boxSpan

	for i := start; i+8 <= end; {
		size := int(binary.BigEndian.Uint32(data[i : i+4]))
		typ := string(data[i+4 : i+8])
		header := 8

		if size == 1 {
			if i+16 > end {
				break
			}
			size = int(binary.BigEndian.Uint64(data[i+8 : i+16]))
			header = 16
		}
		if size == 0 {
			size = end - i
		}
		if size < header || i+size > end {
			break
		}

		out = append(out, boxSpan{start: i, end: i + size, payload: i + header, typ: typ})
		i += size
	}

	return out
}

func findBox(data []byte, start, end int, typ string) (boxSpan, bool) {
	for _, item := range readBoxes(data, start, end) {
		if item.typ == typ {
			return item, true
		}
	}
	return boxSpan{}, false
}

func readHEIFOrientation(path string) (layout, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return layout{}, err
	}
	if len(raw) < 32 {
		return layout{}, errors.New("file is too small to be a heif image")
	}
	return parseHEIF(raw)
}

func parseHEIF(raw []byte) (layout, error) {
	meta, ok := findBox(raw, 0, len(raw), "meta")
	if !ok {
		return layout{}, errors.New("no meta box")
	}

	children := meta.payload + 4

	iprp, ok := findBox(raw, children, meta.end, "iprp")
	if !ok {
		return layout{}, errors.New("no iprp box")
	}

	ipco, ok := findBox(raw, iprp.payload, iprp.end, "ipco")
	if !ok {
		return layout{}, errors.New("no ipco box")
	}

	properties := readBoxes(raw, ipco.payload, ipco.end)
	if len(properties) == 0 {
		return layout{}, errors.New("no properties")
	}

	associated := make([]int, 0, len(properties))
	if ipma, found := findBox(raw, iprp.payload, iprp.end, "ipma"); found {
		associated = associations(raw, ipma, primaryItem(raw, children, meta.end))
	}
	if len(associated) == 0 {
		for index := range properties {
			associated = append(associated, index+1)
		}
	}

	result := layout{}

	for _, index := range associated {
		if index < 1 || index > len(properties) {
			continue
		}
		property := properties[index-1]

		switch property.typ {
		case "ispe":
			if result.width == 0 && property.end-property.payload >= 12 {
				result.width = int(binary.BigEndian.Uint32(raw[property.payload+4 : property.payload+8]))
				result.height = int(binary.BigEndian.Uint32(raw[property.payload+8 : property.payload+12]))
			}
		case "irot":
			if property.end-property.payload >= 1 {
				angle := int(raw[property.payload] & 3)
				result.steps = append(result.steps, step{turns: (4 - angle) % 4})
			}
		case "imir":
			if property.end-property.payload >= 1 {
				axis := int(raw[property.payload] & 1)
				result.steps = append(result.steps, step{mirror: axis + 1})
			}
		}
	}

	if result.width == 0 || result.height == 0 {
		return layout{}, errors.New("no image size property")
	}

	return result, nil
}

func primaryItem(raw []byte, start, end int) int {
	pitm, ok := findBox(raw, start, end, "pitm")
	if !ok {
		return 0
	}

	if raw[pitm.payload] == 1 {
		return int(binary.BigEndian.Uint32(raw[pitm.payload+4 : pitm.payload+8]))
	}
	return int(binary.BigEndian.Uint16(raw[pitm.payload+4 : pitm.payload+6]))
}

func associations(raw []byte, ipma boxSpan, primary int) []int {
	payload := raw[ipma.payload:ipma.end]
	if len(payload) < 8 {
		return nil
	}

	version := payload[0]
	flags := binary.BigEndian.Uint32(payload[0:4]) & 0xffffff
	count := int(binary.BigEndian.Uint32(payload[4:8]))
	position := 8

	idSize := 2
	if version >= 1 {
		idSize = 4
	}
	entrySize := 1
	if flags&1 != 0 {
		entrySize = 2
	}

	for entry := 0; entry < count; entry++ {
		if position+idSize >= len(payload) {
			return nil
		}

		var itemID int
		if idSize == 2 {
			itemID = int(binary.BigEndian.Uint16(payload[position : position+2]))
		} else {
			itemID = int(binary.BigEndian.Uint32(payload[position : position+4]))
		}
		position += idSize

		associations := int(payload[position])
		position++

		start := position
		end := position + associations*entrySize
		if end > len(payload) {
			return nil
		}

		if itemID == primary {
			out := make([]int, 0, associations)
			for index := 0; index < associations; index++ {
				if entrySize == 2 {
					value := int(binary.BigEndian.Uint16(payload[start+index*2 : start+index*2+2]))
					out = append(out, value&0x7fff)
				} else {
					out = append(out, int(payload[start+index])&0x7f)
				}
			}
			return out
		}

		position = end
	}

	return nil
}

func jpegEXIFOrientation(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 1
	}
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}

	position := 2
	for position+4 <= len(raw) {
		if raw[position] != 0xff {
			position++
			continue
		}

		marker := raw[position+1]
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			position += 2
			continue
		}
		if marker == 0xda || marker == 0xd9 {
			break
		}

		length := int(binary.BigEndian.Uint16(raw[position+2 : position+4]))
		start := position + 4
		end := position + 2 + length
		if length < 2 || end > len(raw) {
			break
		}

		if marker == 0xe1 && end-start > 6 && string(raw[start:start+4]) == "Exif" {
			return tiffOrientation(raw[start+6 : end])
		}

		position = end
	}

	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}

	var order binary.ByteOrder
	switch string(data[0:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}

	if order.Uint16(data[2:4]) != 0x2a {
		return 1
	}

	ifd := int(order.Uint32(data[4:8]))
	if ifd < 8 || ifd+2 > len(data) {
		return 1
	}

	count := int(order.Uint16(data[ifd : ifd+2]))
	position := ifd + 2

	for entry := 0; entry < count; entry++ {
		if position+12 > len(data) {
			return 1
		}

		tag := order.Uint16(data[position : position+2])
		if tag == 0x0112 {
			value := int(order.Uint16(data[position+8 : position+10]))
			if value < 1 || value > 8 {
				return 1
			}
			return value
		}

		position += 12
	}

	return 1
}

func exifSteps(orientation int) []step {
	switch orientation {
	case 2:
		return []step{{mirror: 1}}
	case 3:
		return []step{{turns: 2}}
	case 4:
		return []step{{mirror: 2}}
	case 5:
		return []step{{mirror: 1}, {turns: 1}}
	case 6:
		return []step{{turns: 1}}
	case 7:
		return []step{{mirror: 1}, {turns: 3}}
	case 8:
		return []step{{turns: 3}}
	default:
		return nil
	}
}

func applyStep(source image.Image, item step) image.Image {
	result := toRGBA(source)

	if item.mirror != 0 {
		result = mirror(result, item.mirror)
	}
	if item.turns%4 != 0 {
		result = rotate(result, item.turns%4)
	}

	return result
}

func toRGBA(source image.Image) *image.RGBA {
	if existing, ok := source.(*image.RGBA); ok {
		return existing
	}

	bounds := source.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))

	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			red, green, blue, alpha := source.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			offset := out.PixOffset(x, y)
			out.Pix[offset] = uint8(red >> 8)
			out.Pix[offset+1] = uint8(green >> 8)
			out.Pix[offset+2] = uint8(blue >> 8)
			out.Pix[offset+3] = uint8(alpha >> 8)
		}
	}

	return out
}

func mirror(source *image.RGBA, mode int) *image.RGBA {
	width := source.Bounds().Dx()
	height := source.Bounds().Dy()
	out := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sourceX, sourceY := x, y
			if mode == 1 {
				sourceX = width - 1 - x
			} else {
				sourceY = height - 1 - y
			}

			from := source.PixOffset(sourceX, sourceY)
			to := out.PixOffset(x, y)
			copy(out.Pix[to:to+4], source.Pix[from:from+4])
		}
	}

	return out
}

func rotate(source *image.RGBA, turns int) *image.RGBA {
	width := source.Bounds().Dx()
	height := source.Bounds().Dy()

	outWidth, outHeight := width, height
	if turns%2 == 1 {
		outWidth, outHeight = height, width
	}

	out := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))

	for y := 0; y < outHeight; y++ {
		for x := 0; x < outWidth; x++ {
			var sourceX, sourceY int

			switch turns % 4 {
			case 1:
				sourceX, sourceY = y, height-1-x
			case 2:
				sourceX, sourceY = width-1-x, height-1-y
			default:
				sourceX, sourceY = width-1-y, x
			}

			from := source.PixOffset(sourceX, sourceY)
			to := out.PixOffset(x, y)
			copy(out.Pix[to:to+4], source.Pix[from:from+4])
		}
	}

	return out
}

func (c *Converter) normalize(source, target string) error {
	current, err := readHEIFOrientation(source)
	if err != nil {
		return nil
	}

	config, err := jpegSize(target)
	if err != nil {
		return err
	}

	if len(current.steps) == 0 {
		orientation := jpegEXIFOrientation(target)
		if orientation == 1 {
			return nil
		}
		current.steps = exifSteps(orientation)
		current.width = config.X
		current.height = config.Y
	}

	expectedWidth, expectedHeight := current.target()
	if config.X == expectedWidth && config.Y == expectedHeight {
		return nil
	}

	if config.X != current.width || config.Y != current.height {
		return fmt.Errorf("unexpected size %dx%d from the converter", config.X, config.Y)
	}

	handle, err := os.Open(target)
	if err != nil {
		return err
	}
	picture, err := jpeg.Decode(handle)
	handle.Close()
	if err != nil {
		return err
	}

	var result image.Image = picture
	for _, item := range current.steps {
		result = applyStep(result, item)
	}

	temporary := target + ".oriented"
	out, err := os.OpenFile(temporary, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}

	if err := jpeg.Encode(out, result, &jpeg.Options{Quality: 92}); err != nil {
		if cerr := out.Close(); cerr != nil {
			os.Remove(temporary)
			return errors.Join(err, cerr)
		}
		os.Remove(temporary)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(temporary)
		return err
	}

	if err := os.Rename(temporary, target); err != nil {
		os.Remove(temporary)
		return err
	}

	return validate(target)
}

func jpegSize(path string) (image.Point, error) {
	handle, err := os.Open(path)
	if err != nil {
		return image.Point{}, err
	}
	defer handle.Close()

	config, err := jpeg.DecodeConfig(handle)
	if err != nil {
		return image.Point{}, err
	}

	return image.Pt(config.Width, config.Height), nil
}
