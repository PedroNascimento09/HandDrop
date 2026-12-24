package brand

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestHandAndIconDecode(t *testing.T) {
	hand := Hand()
	if hand == nil {
		t.Fatal("hand.png did not decode")
	}
	if bounds := hand.Bounds(); bounds.Dx() < 64 || bounds.Dy() < 64 {
		t.Fatalf("the hand decoded to %dx%d, which is too small to draw", bounds.Dx(), bounds.Dy())
	}

	icon := Icon()
	if icon == nil {
		t.Fatal("icon.png did not decode")
	}
	if bounds := icon.Bounds(); bounds.Dx() != bounds.Dy() {
		t.Fatalf("the icon canvas is %dx%d, want a square", bounds.Dx(), bounds.Dy())
	}
}

func TestIcon192DecodesAt192(t *testing.T) {
	decoded, err := png.Decode(bytes.NewReader(Icon192PNG))
	if err != nil {
		t.Fatalf("icon-192.png did not decode: %v", err)
	}
	if got := decoded.Bounds(); got.Dx() != 192 || got.Dy() != 192 {
		t.Fatalf("icon-192.png is %dx%d, want 192x192", got.Dx(), got.Dy())
	}
}

func TestResizeGuardsAndKeepsTheRequestedBox(t *testing.T) {
	if Resize(nil, 10, 10) != nil {
		t.Fatal("Resize accepted a nil source")
	}
	if Resize(Hand(), 0, 10) != nil || Resize(Hand(), 10, 0) != nil {
		t.Fatal("Resize accepted a zero dimension")
	}

	small := Resize(Hand(), 32, 26)
	if small == nil {
		t.Fatal("Resize returned nil for a valid request")
	}
	if got := small.Bounds(); got != image.Rect(0, 0, 32, 26) {
		t.Fatalf("resized hand is %v, want 32x26", got)
	}

	empty := Resize(image.NewNRGBA(image.Rect(0, 0, 4, 4)), 2, 2)
	if empty == nil || empty.NRGBAAt(0, 0).A != 0 {
		t.Fatal("a fully transparent source gained visible pixels")
	}
}
