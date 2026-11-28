package imageconv

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func orientedPath(t *testing.T) string {
	t.Helper()
	candidates := []string{
		filepath.Join("..", "..", "testdata", "oriented.heic"),
		filepath.Join("testdata", "oriented.heic"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	t.Skip("oriented.heic not present")
	return ""
}

func pattern(width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			out.Set(x, y, color.RGBA{
				R: uint8(10 + x*40),
				G: uint8(20 + y*40),
				B: uint8(30 + x + y),
				A: 255,
			})
		}
	}
	return out
}

func TestRotateMapping(t *testing.T) {
	source := pattern(3, 2)

	quarter := rotate(source, 1)
	if quarter.Bounds().Dx() != 2 || quarter.Bounds().Dy() != 3 {
		t.Fatalf("quarter turn produced %v", quarter.Bounds())
	}
	if !samePixel(quarter, 1, 0, source, 0, 0) {
		t.Fatal("top left pixel did not move to the top right")
	}
	if !samePixel(quarter, 0, 0, source, 0, 1) {
		t.Fatal("bottom left pixel did not move to the top left")
	}

	half := rotate(source, 2)
	if half.Bounds().Dx() != 3 || half.Bounds().Dy() != 2 {
		t.Fatalf("half turn produced %v", half.Bounds())
	}
	if !samePixel(half, 2, 1, source, 0, 0) {
		t.Fatal("half turn did not move the top left pixel to the bottom right")
	}

	threeQuarters := rotate(source, 3)
	if !samePixel(threeQuarters, 0, 2, source, 0, 0) {
		t.Fatal("three quarter turn did not move the top left pixel to the bottom left")
	}
}

func TestMirrorMapping(t *testing.T) {
	source := pattern(4, 3)

	horizontal := mirror(source, 1)
	if !samePixel(horizontal, 3, 0, source, 0, 0) {
		t.Fatal("horizontal mirror did not swap the left and right edges")
	}

	vertical := mirror(source, 2)
	if !samePixel(vertical, 0, 2, source, 0, 0) {
		t.Fatal("vertical mirror did not swap the top and bottom edges")
	}
}

func TestParseHEIFOrientation(t *testing.T) {
	plain, err := parseHEIF(readFile(t, samplePath(t)))
	if err != nil {
		t.Fatalf("plain heic: %v", err)
	}
	if len(plain.steps) != 0 {
		t.Fatalf("plain heic should have no orientation steps: %+v", plain.steps)
	}
	if plain.width != 1280 || plain.height != 854 {
		t.Fatalf("unexpected coded size: %dx%d", plain.width, plain.height)
	}

	rotated, err := parseHEIF(readFile(t, orientedPath(t)))
	if err != nil {
		t.Fatalf("oriented heic: %v", err)
	}
	if len(rotated.steps) != 1 || rotated.steps[0].turns != 3 {
		t.Fatalf("expected a single three quarter clockwise step: %+v", rotated.steps)
	}

	width, height := rotated.target()
	if width != 854 || height != 1280 {
		t.Fatalf("unexpected display size: %dx%d", width, height)
	}
}

func TestConversionKeepsOrientationWhenTheToolAppliesIt(t *testing.T) {
	converter := New()
	if !converter.Available() {
		t.Skip("no converter on this machine")
	}

	target := filepath.Join(t.TempDir(), "out.jpg")
	if err := converter.ConvertHEIC(orientedPath(t), target); err != nil {
		t.Fatalf("convert: %v", err)
	}

	size, err := jpegSize(target)
	if err != nil {
		t.Fatalf("size: %v", err)
	}
	if size.X != 854 || size.Y != 1280 {
		t.Fatalf("expected the rotated size 854x1280, got %dx%d", size.X, size.Y)
	}

	if got := jpegEXIFOrientation(target); got != 1 {
		t.Fatalf("served jpeg must need no further rotation, orientation is %d", got)
	}
}

func TestConversionAppliesOrientationWhenTheToolIgnoresIt(t *testing.T) {
	real := New()
	if !real.Available() {
		t.Skip("no converter on this machine")
	}

	plain := filepath.Join(t.TempDir(), "plain.jpg")
	if err := real.ConvertHEIC(samplePath(t), plain); err != nil {
		t.Fatalf("plain conversion: %v", err)
	}
	plainBytes := readFile(t, plain)

	reference := filepath.Join(t.TempDir(), "reference.jpg")
	if err := real.ConvertHEIC(orientedPath(t), reference); err != nil {
		t.Fatalf("reference conversion: %v", err)
	}

	converter := New()
	converter.run = func(src, dst string) error {
		return os.WriteFile(dst, plainBytes, 0o644)
	}

	target := filepath.Join(t.TempDir(), "repaired.jpg")
	if err := converter.ConvertHEIC(orientedPath(t), target); err != nil {
		t.Fatalf("convert: %v", err)
	}

	size, err := jpegSize(target)
	if err != nil {
		t.Fatalf("size: %v", err)
	}
	if size.X != 854 || size.Y != 1280 {
		t.Fatalf("orientation was lost: got %dx%d", size.X, size.Y)
	}

	assertSimilar(t, target, reference, 24)
}

func TestEXIFOrientationIsAppliedToTheServedFile(t *testing.T) {
	base := image.NewRGBA(image.Rect(0, 0, 60, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 60; x++ {
			base.Set(x, y, color.RGBA{R: uint8(20 + x*3), G: uint8(15 + y*5), B: 40, A: 255})
		}
	}

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, base, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	tagged := withEXIFOrientation(encoded.Bytes(), 6)

	if got := jpegEXIFOrientationBytes(tagged); got != 6 {
		t.Fatalf("fixture orientation is %d", got)
	}

	converter := New()
	converter.run = func(src, dst string) error {
		return os.WriteFile(dst, tagged, 0o644)
	}

	target := filepath.Join(t.TempDir(), "exif.jpg")
	if err := converter.ConvertHEIC(samplePath(t), target); err != nil {
		t.Fatalf("convert: %v", err)
	}

	size, err := jpegSize(target)
	if err != nil {
		t.Fatalf("size: %v", err)
	}
	if size.X != 30 || size.Y != 60 {
		t.Fatalf("exif rotation not applied: %dx%d", size.X, size.Y)
	}
	if got := jpegEXIFOrientation(target); got != 1 {
		t.Fatalf("orientation tag should be gone, got %d", got)
	}
}

func TestOriginalIsByteIdenticalAfterConversion(t *testing.T) {
	converter := New()
	if !converter.Available() {
		t.Skip("no converter on this machine")
	}

	source := orientedPath(t)
	before := readFile(t, source)

	target := filepath.Join(t.TempDir(), "out.jpg")
	if err := converter.ConvertHEIC(source, target); err != nil {
		t.Fatalf("convert: %v", err)
	}

	if !bytes.Equal(before, readFile(t, source)) {
		t.Fatal("the original heic changed during conversion")
	}
}

func samePixel(first *image.RGBA, firstX, firstY int, second *image.RGBA, secondX, secondY int) bool {
	left := first.RGBAAt(firstX, firstY)
	right := second.RGBAAt(secondX, secondY)
	return left == right
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

func withEXIFOrientation(source []byte, orientation uint16) []byte {
	tiff := []byte{
		'M', 'M', 0x00, 0x2a, 0x00, 0x00, 0x00, 0x08,
		0x00, 0x01,
		0x01, 0x12,
		0x00, 0x03,
		0x00, 0x00, 0x00, 0x01,
		0x00, byte(orientation), 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}

	payload := append([]byte{'E', 'x', 'i', 'f', 0x00, 0x00}, tiff...)
	length := len(payload) + 2
	segment := []byte{0xff, 0xe1, byte(length >> 8), byte(length & 0xff)}

	out := append([]byte{}, source[:2]...)
	out = append(out, segment...)
	out = append(out, payload...)
	out = append(out, source[2:]...)
	return out
}

func jpegEXIFOrientationBytes(raw []byte) int {
	path := filepath.Join(os.TempDir(), "fotoshare-exif-check.jpg")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return 1
	}
	defer os.Remove(path)
	return jpegEXIFOrientation(path)
}

func assertSimilar(t *testing.T, first, second string, tolerance int) {
	t.Helper()

	left := decode(t, first)
	right := decode(t, second)

	leftBounds := left.Bounds()
	rightBounds := right.Bounds()
	if leftBounds.Dx() != rightBounds.Dx() || leftBounds.Dy() != rightBounds.Dy() {
		t.Fatalf("sizes differ: %v and %v", leftBounds, rightBounds)
	}

	points := [][2]int{
		{0, 0},
		{leftBounds.Dx() / 2, leftBounds.Dy() / 2},
		{leftBounds.Dx() - 1, leftBounds.Dy() - 1},
		{leftBounds.Dx() / 4, (leftBounds.Dy() * 3) / 4},
	}

	for _, point := range points {
		leftColor := color.RGBAModel.Convert(left.At(point[0], point[1])).(color.RGBA)
		rightColor := color.RGBAModel.Convert(right.At(point[0], point[1])).(color.RGBA)

		if difference(leftColor.R, rightColor.R) > tolerance ||
			difference(leftColor.G, rightColor.G) > tolerance ||
			difference(leftColor.B, rightColor.B) > tolerance {
			t.Fatalf("pixels differ at %v: %v vs %v", point, leftColor, rightColor)
		}
	}
}

func decode(t *testing.T, path string) image.Image {
	t.Helper()
	handle, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer handle.Close()

	picture, err := jpeg.Decode(handle)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return picture
}

func difference(first, second uint8) int {
	if first > second {
		return int(first - second)
	}
	return int(second - first)
}
