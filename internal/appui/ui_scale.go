package appui

import "math"

// The window is laid out in design units: the numbers the browser page used at
// a 96 DPI display. A frame maps them to device pixels once, so a window on a
// 150% display is drawn at 150% rather than being stretched by the compositor.
const (
	designWidth  = 1000
	designHeight = 680

	// Below this the columns stop fitting; the window refuses to shrink past it.
	// A column needs about 180 units of breathing room, and the footer plus the
	// arrivals rule need the last 20.
	minDesignWidth  = designWidth - 180
	minDesignHeight = designHeight - 20
)

// fitZoom is the design-unit to device-pixel factor for a client of clientW ×
// clientH on a display scaled by dpi/96.
//
// The display's scale is the default: a window that is at least as large as the
// minimum layout is drawn at the same physical size as everything else on the
// desktop, and the extra room goes to the layout instead of to bigger type.
// Only a window smaller than that minimum falls back to a uniform shrink, so
// nothing is ever clipped and nothing is ever stretched.
func fitZoom(dpi, clientW, clientH int) float64 {
	base := float64(dpi) / 96
	if base <= 0 {
		base = 1
	}
	if clientW <= 0 || clientH <= 0 {
		return base
	}
	fit := 1.0
	if room := float64(clientW) / (minDesignWidth * base); room < fit {
		fit = room
	}
	if room := float64(clientH) / (minDesignHeight * base); room < fit {
		fit = room
	}
	if fit < 0.5 {
		fit = 0.5
	}
	return base * fit
}

// designPixels turns a mouse coordinate in device pixels into the design units
// the hotspots are recorded in.
func designPixels(value int32, zoom float64) int32 {
	if zoom <= 0 {
		return value
	}
	return int32(math.Floor(float64(value) / zoom))
}

// devicePixels rounds a design coordinate or length to whole device pixels.
// Half pixels are what make small type look smudged, so everything lands on the
// pixel grid once.
func devicePixels(value int32, zoom float64) int32 {
	return int32(math.Round(float64(value) * zoom))
}
