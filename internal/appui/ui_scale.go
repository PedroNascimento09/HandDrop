package appui

import (
	"math"
	"strconv"
)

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

// Reflow thresholds. They are compared with the pane box: the client minus the
// page margins, in design units. The scale proofs pin these numbers, so a
// layout change that moves a breakpoint has to say so out loud.
const (
	asideMinTotal       = 840
	receiveArtMinTotal  = 700
	footerRightMinWidth = 940

	// Settings shows two equal columns, capped so a very wide window does not
	// stretch a column across the whole screen.
	settingsGap    = 56
	settingsColMax = 640
)

func asideFits(total int32) bool { return total >= asideMinTotal }

// boolValue is how a layout decision is recorded in a frame audit.
func boolValue(on bool) int32 {
	if on {
		return 1
	}
	return 0
}

func receiveArtFits(total int32) bool { return total >= receiveArtMinTotal }

func footerRightFits(width int32) bool { return width >= footerRightMinWidth }

// settingsColumnWidth is one column of the Settings drawer for a box of this
// width. The pair it returns never adds up to more than the box.
func settingsColumnWidth(total int32) int32 {
	width := (total - settingsGap) / 2
	if width > settingsColMax {
		width = settingsColMax
	}
	if width < 0 {
		width = 0
	}
	return width
}

// scaleOverrideFromEnv reads the display scale an operator (or the scale
// proofs) wants this process to draw at. Zero means "ask the monitor".
func scaleOverrideFromEnv(value string) float64 {
	if value == "" {
		return 0
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed < 0.5 || parsed > 3 {
		return 0
	}
	return parsed
}
