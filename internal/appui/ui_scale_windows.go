//go:build windows

package appui

import "strconv"

// Layout decisions the window makes from the space it has, in design units.
// The scale proofs pin these numbers, so a change that moves a breakpoint has
// to say so out loud. They live behind the windows tag because only the window
// painting uses them; the pure scale maths in ui_scale.go is shared.

// Reflow thresholds. They are compared with the pane box: the client minus the
// page margins, in design units.
const (
	asideMinTotal       = 840
	receiveArtMinTotal  = 700
	footerRightMinWidth = 940

	// Settings shows two equal columns, capped so a very wide window does not
	// stretch a column across the whole screen.
	settingsGap    = 56
	settingsColMax = 520
)

func asideFits(total int32) bool { return total >= asideMinTotal }

func receiveArtFits(total int32) bool { return total >= receiveArtMinTotal }

func footerRightFits(width int32) bool { return width >= footerRightMinWidth }

// settingsColumnWidth is one column of the Settings drawer for a box of this
// width. The pair it returns never adds up to more than the box.
// settingsColumnWidth is one of the two settings columns. Wide windows get
// two balanced columns instead of one narrow strip with dead air either side;
// a narrow window keeps a single column that fills it.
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

// boolValue is how a layout decision is recorded in a frame audit.
func boolValue(on bool) int32 {
	if on {
		return 1
	}
	return 0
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
