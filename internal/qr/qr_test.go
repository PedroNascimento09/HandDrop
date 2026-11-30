package qr

import (
	"bytes"
	"image/png"
	"testing"
)

func TestPNGEncodesADistinctImagePerLink(t *testing.T) {
	first, err := PNG("http://192.168.1.45:8778/d/aaa", 232)
	if err != nil {
		t.Fatalf("first code: %v", err)
	}
	second, err := PNG("http://192.168.1.45:8778/d/bbb", 232)
	if err != nil {
		t.Fatalf("second code: %v", err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("two different links produced the same QR image")
	}

	image, err := png.Decode(bytes.NewReader(first))
	if err != nil {
		t.Fatalf("the code is not a PNG: %v", err)
	}
	if width := image.Bounds().Dx(); width < 232 {
		t.Fatalf("QR is %d pixels wide, want at least the requested 232", width)
	}
	if height := image.Bounds().Dy(); height != image.Bounds().Dx() {
		t.Fatalf("QR is %dx%d, want a square", image.Bounds().Dx(), height)
	}
}

func TestPNGClampsSizesBelowTheScannableMinimum(t *testing.T) {
	data, err := PNG("http://192.168.1.45:8778/d/aaa", 1)
	if err != nil {
		t.Fatalf("tiny size: %v", err)
	}
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the code is not a PNG: %v", err)
	}
	if width := image.Bounds().Dx(); width < 64 {
		t.Fatalf("QR is %d pixels wide, want the 64 pixel floor", width)
	}
}
