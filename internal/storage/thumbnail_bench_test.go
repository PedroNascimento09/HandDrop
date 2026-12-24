package storage

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// syntheticJPEG builds a photo-sized image with enough variation that a
// downscaler cannot short-circuit on flat colour. It is encoded to a real JPEG
// so the benchmark exercises the same decoder path a phone photo takes.
func syntheticJPEG(tb testing.TB, width, height int) []byte {
	tb.Helper()
	source := image.NewYCbCr(image.Rect(0, 0, width, height), image.YCbCrSubsampleRatio420)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			source.Y[source.YOffset(x, y)] = uint8((x*7 + y*3) % 256)
		}
	}
	for y := 0; y < height; y += 2 {
		for x := 0; x < width; x += 2 {
			offset := source.COffset(x, y)
			source.Cb[offset] = uint8((x*5 + y*11) % 256)
			source.Cr[offset] = uint8((x*13 + y*17) % 256)
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, source, &jpeg.Options{Quality: 88}); err != nil {
		tb.Fatalf("encode synthetic jpeg: %v", err)
	}
	return out.Bytes()
}

func BenchmarkThumbnailJPEG12MP(b *testing.B) {
	path := filepath.Join(b.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, syntheticJPEG(b, 4000, 3000), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := thumbnailJPEG(path); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkTileJPEG12MP is the warm path a saved photo now takes: the received
// row only needs the 320 px tile, scaled straight from the original.
func BenchmarkTileJPEG12MP(b *testing.B) {
	path := filepath.Join(b.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, syntheticJPEG(b, 4000, 3000), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := tileJPEG(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTileJPEG(b *testing.B) {
	path := filepath.Join(b.TempDir(), "preview.jpg")
	if err := os.WriteFile(path, syntheticJPEG(b, 2048, 1536), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := tileJPEG(path); err != nil {
			b.Fatal(err)
		}
	}
}

// TestScaledJPEGKeepsAverageColour guards the optimization: a flat source
// colour must survive the downscale unchanged.
func TestScaledJPEGKeepsAverageColour(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "flat.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, source); err != nil {
		file.Close()
		t.Fatal(err)
	}
	file.Close()

	data, err := scaledJPEG(path, 2, 92)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decoded.At(0, 0).RGBA()
	if absInt(int(r>>8)-200) > 3 || absInt(int(g>>8)-100) > 3 || absInt(int(b>>8)-50) > 3 {
		t.Fatalf("flat colour drifted to %d,%d,%d", r>>8, g>>8, b>>8)
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
