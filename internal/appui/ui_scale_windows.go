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

	// Settings keeps a category sidebar on the left and one column of grouped
	// cards in the rest of the pane. The column is capped so a very wide window
	// does not stretch a row across the whole screen; the scrollbar reserve and
	// the gutter keep the bar and the cards apart at the narrowest window.
	settingsSidebarW  int32 = 196
	settingsGutter    int32 = 28
	settingsScrollPad int32 = 16
	settingsCardMax   int32 = 640
)

func asideFits(total int32) bool { return total >= asideMinTotal }

func receiveArtFits(total int32) bool { return total >= receiveArtMinTotal }

func footerRightFits(width int32) bool { return width >= footerRightMinWidth }

// settingsColumnWidth is the width of the Settings card column for a pane of
// this width: everything beside the category sidebar, the gutter and the
// scrollbar reserve, capped so a row never becomes a journey. The widest the
// column gets, the more the pane centres it in the space that is left.
func settingsColumnWidth(total int32) int32 {
	width := total - settingsSidebarW - settingsGutter - settingsScrollPad
	if width > settingsCardMax {
		width = settingsCardMax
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
