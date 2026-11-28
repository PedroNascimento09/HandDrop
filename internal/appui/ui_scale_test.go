package appui

import "testing"

func TestFitZoomKeepsTheDisplayScaleWhenThereIsRoom(t *testing.T) {
	for _, c := range []struct {
		dpi, w, h int
		want      float64
	}{
		{96, 1000, 680, 1},
		{96, 2400, 1300, 1},
		{144, 1500, 1020, 1.5},
		{192, 4000, 2000, 2},
	} {
		if got := fitZoom(c.dpi, c.w, c.h); got != c.want {
			t.Fatalf("fitZoom(%d, %d, %d) = %v, want %v", c.dpi, c.w, c.h, got, c.want)
		}
	}
}

func TestFitZoomKeepsTheDisplayScaleOnAWindowAboveTheMinimum(t *testing.T) {
	// A 1200×900 window at 125% is above the minimum layout, so its type stays
	// exactly as large as the rest of the desktop.
	if got := fitZoom(120, 1200, 900); got != 1.25 {
		t.Fatalf("fitZoom = %v, want the display scale 1.25", got)
	}
}

func TestFitZoomShrinksUniformlyBelowTheMinimumLayout(t *testing.T) {
	// A 1366×768 laptop at 150%: height is what runs out, and both axes must
	// shrink by the same amount or the circles turn into ovals.
	got := fitZoom(144, 1366, 728)
	want := 144.0 / 96 * (728.0 / (minDesignHeight * 1.5))
	if diff := got - want; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("fitZoom = %v, want %v", got, want)
	}
	if got >= 1.5 {
		t.Fatalf("a screen below the minimum must not keep the full scale: %v", got)
	}
}

func TestFitZoomNeverCollapsesOrGrowsWithoutTheScreen(t *testing.T) {
	if got := fitZoom(96, 10, 10); got != 0.5 {
		t.Fatalf("tiny client = %v, want the 0.5 floor", got)
	}
	if got := fitZoom(0, 1000, 680); got != 1 {
		t.Fatalf("unknown dpi = %v, want 1", got)
	}
	if got := fitZoom(96, 0, 0); got != 1 {
		t.Fatalf("unmeasured client = %v, want the display scale", got)
	}
}

func TestPixelConversionsRoundTrip(t *testing.T) {
	for _, zoom := range []float64{1, 1.25, 1.5, 1.75, 2} {
		for _, value := range []int32{0, 1, 7, 32, 300, 999} {
			device := devicePixels(value, zoom)
			if device < value && zoom >= 1 {
				t.Fatalf("devicePixels(%d, %v) = %d shrank the design", value, zoom, device)
			}
			if back := designPixels(device, zoom); back < value-1 || back > value+1 {
				t.Fatalf("designPixels(devicePixels(%d, %v), %v) = %d", value, zoom, zoom, back)
			}
		}
	}
}

func TestDesignPixelsToleratesAMissingZoom(t *testing.T) {
	if got := designPixels(42, 0); got != 42 {
		t.Fatalf("designPixels with no zoom = %d, want the value itself", got)
	}
}
