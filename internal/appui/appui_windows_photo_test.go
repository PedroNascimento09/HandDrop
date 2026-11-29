//go:build windows

package appui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A wide photo must be cropped from the middle, not squeezed into a square.
func TestToSquareBGRACenterCrops(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 300; x++ {
			switch {
			case x < 100:
				source.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			case x < 200:
				source.SetRGBA(x, y, color.RGBA{G: 255, A: 255})
			default:
				source.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}

	frame := toSquareBGRA(source, 30)
	if frame == nil || frame.size != 30 || len(frame.pix) != 30*30*4 {
		t.Fatalf("unexpected frame %#v", frame)
	}
	i := (15*30 + 15) * 4
	b, g, r := frame.pix[i], frame.pix[i+1], frame.pix[i+2]
	if g < 240 || r > 15 || b > 15 {
		t.Fatalf("center pixel = r%d g%d b%d, want the green middle strip", r, g, b)
	}
}

// The contact sheet decodes the loopback preview format (JPEG) rather than
// assuming every image is a PNG QR.
func TestPhotoFrameDecodesJPEGPreview(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(encoded.Bytes())
	}))
	defer server.Close()

	window := &Window{base: server.URL}
	thumb := window.photoFrame(server.Client(), "/api/receive/abc/preview?i=0", 24)
	if thumb == nil || thumb.size != 24 || len(thumb.pix) != 24*24*4 {
		t.Fatalf("unexpected thumbnail %#v", thumb)
	}
}

func TestPhotoFrameFallsBackFromMissingTileToLargePreview(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			source.SetRGBA(x, y, color.RGBA{R: 20, G: 180, B: 90, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	requested := make([]string, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.String())
		if r.URL.Path != "/large" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(encoded.Bytes())
	}))
	defer server.Close()

	window := &Window{base: server.URL}
	thumb := window.photoFrameFallback(server.Client(), "/small", "/large", 24)
	if thumb == nil || thumb.size != 24 {
		t.Fatalf("fallback thumbnail = %#v", thumb)
	}
	if len(requested) != 2 || requested[0] != "/small" || requested[1] != "/large" {
		t.Fatalf("request order = %v, want the tile then the large preview", requested)
	}
}

func TestClampReceivedScroll(t *testing.T) {
	for _, step := range []struct {
		offset, total, visible, want int
	}{
		{0, 8, 3, 0},
		{5, 8, 3, 5},
		{99, 8, 3, 5},
		{-4, 8, 3, 0},
		{2, 3, 3, 0},
		{2, 0, 3, 0},
	} {
		if got := clampReceivedScroll(step.offset, step.total, step.visible); got != step.want {
			t.Fatalf("clamp(%d,%d,%d) = %d, want %d", step.offset, step.total, step.visible, got, step.want)
		}
	}
}
