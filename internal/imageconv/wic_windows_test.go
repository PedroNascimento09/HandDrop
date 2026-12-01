//go:build windows

package imageconv

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// The WIC plumbing (factory, decoder, frame, pixel copy, channel order) has to
// be right whether or not this machine can decode HEIC: Windows always decodes
// JPEG. A colour round-trip catches a swapped red/blue channel, which a
// dimensions-only check would happily pass.
func TestNativeDecodesWindowsImageAndKeepsColours(t *testing.T) {
	if !nativeAvailable() {
		t.Skip("no native imaging path on this platform")
	}

	source := filepath.Join(t.TempDir(), "colours.jpg")
	picture := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				picture.Set(x, y, color.RGBA{R: 220, G: 30, B: 30, A: 255})
			} else {
				picture.Set(x, y, color.RGBA{R: 20, G: 40, B: 210, A: 255})
			}
		}
	}
	handle, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(handle, picture, &jpeg.Options{Quality: 96}); err != nil {
		handle.Close()
		t.Fatal(err)
	}
	handle.Close()

	target := filepath.Join(t.TempDir(), "out.jpg")
	if err := convertNative(source, target); err != nil {
		if err == ErrUnavailable {
			t.Skip("native decoder unavailable on this machine")
		}
		t.Fatalf("convertNative: %v", err)
	}

	output, err := os.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(output)
	output.Close()
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if got := decoded.Bounds(); got.Dx() != 64 || got.Dy() != 48 {
		t.Fatalf("output is %dx%d, want 64x48", got.Dx(), got.Dy())
	}

	left := color.RGBAModel.Convert(decoded.At(8, 24)).(color.RGBA)
	right := color.RGBAModel.Convert(decoded.At(56, 24)).(color.RGBA)
	if left.R < 180 || left.B > 90 {
		t.Fatalf("left half is %v, want red", left)
	}
	if right.B < 170 || right.R > 90 {
		t.Fatalf("right half is %v, want blue", right)
	}
}

// The iPhone path: a HEIC preview with no heif-convert, magick or ffmpeg
// installed. A machine with the HEIF Image Extension but without the HEVC
// Video Extension cannot decode HEVC stills, and that is supported: the
// conversion reports ErrUnavailable and the preview keeps its placeholder.
func TestNativeHEICPreviewWithoutExternalTools(t *testing.T) {
	source := filepath.Join("..", "..", "testdata", "sample.heic")
	if _, err := os.Stat(source); err != nil {
		t.Skip("no HEIC fixture")
	}

	target := filepath.Join(t.TempDir(), "preview.jpg")
	if err := convertNative(source, target); err != nil {
		if err == ErrUnavailable {
			t.Skip("this machine has no HEVC decoder for HEIF stills")
		}
		t.Fatalf("convertNative: %v", err)
	}

	handle, err := os.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(handle)
	handle.Close()
	if err != nil {
		t.Fatal(err)
	}
	if config.Width < 64 || config.Height < 64 {
		t.Fatalf("preview is %dx%d, which is not a usable photo", config.Width, config.Height)
	}
	t.Logf("native HEIC preview: %dx%d", config.Width, config.Height)
}
