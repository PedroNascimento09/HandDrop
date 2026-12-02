//go:build windows

package native

import (
	"strings"
	"testing"
	"time"
)

func TestTrayMenuPlacesEveryRowInsideTheCard(t *testing.T) {
	SetTransfersPaused(false)
	defer SetTransfersPaused(false)

	layout := newTrayMenuLayout(0)
	seen := make(map[uintptr]bool, len(layout.rows))
	for index, row := range layout.rows {
		if row.box.top < 0 || row.box.bottom > layout.height {
			t.Fatalf("%q leaves the card: %+v (height %d)", row.label, row.box, layout.height)
		}
		for _, earlier := range layout.rows[:index] {
			if row.box.top < earlier.box.bottom && earlier.box.top < row.box.bottom {
				t.Fatalf("%q overlaps %q", row.label, earlier.label)
			}
		}
		seen[row.id] = true
	}
	if !seen[menuPauseID] {
		t.Fatal("the pause row is missing")
	}
}

func TestTrayMenuPillMatchesThePauseSwitch(t *testing.T) {
	if got := trayMenuStatus(true); got != "PAUSED" {
		t.Fatalf("paused pill says %q", got)
	}
	if got := trayMenuStatus(false); got != "READY" {
		t.Fatalf("running pill says %q", got)
	}
}

func TestTrayMenuTitleShowsTheDrainAndClearsIt(t *testing.T) {
	if got := trayMenuTitle(true, true, 50, 1); got != "Finishing · 50%" {
		t.Fatalf("single drain title = %q", got)
	}
	if got := trayMenuTitle(true, true, 28, 2); got != "Finishing 2 · 28%" {
		t.Fatalf("two drain title = %q", got)
	}
	if got := trayMenuTitle(true, false, 0, 0); got != "Quick actions" {
		t.Fatalf("drained title = %q", got)
	}
	if got := trayMenuTitle(false, false, 0, 0); got != "Quick actions" {
		t.Fatalf("running title = %q", got)
	}
}

func TestTrayTipCarriesTheAggregateAndClearsIt(t *testing.T) {
	defer SetPauseStatus(false, false, 0, 0)

	SetPauseStatus(true, true, 28, 2)
	tip := trayTip()
	for _, want := range []string{"paused", "2 hand-offs", "28%"} {
		if !strings.Contains(tip, want) {
			t.Fatalf("draining tooltip = %q, missing %q", tip, want)
		}
	}

	SetPauseStatus(true, true, 63, 1)
	tip = trayTip()
	for _, want := range []string{"hand-off", "63%"} {
		if !strings.Contains(tip, want) {
			t.Fatalf("single remaining tooltip = %q, missing %q", tip, want)
		}
	}

	SetPauseStatus(true, false, 0, 0)
	tip = trayTip()
	if !strings.Contains(tip, "paused") || strings.Contains(tip, "%") || strings.Contains(tip, "Finishing") {
		t.Fatalf("drained tooltip = %q", tip)
	}

	SetPauseStatus(false, false, 0, 0)
	if tip := trayTip(); !strings.Contains(tip, "click to receive") {
		t.Fatalf("running tooltip = %q", tip)
	}
}

// renderTrayMenuTexts paints the real card into a memory DC and records every
// string the GDI path drew. No popup window is opened.
func renderTrayMenuTexts(t *testing.T, layout trayMenuLayout) map[string]bool {
	t.Helper()

	previousLayout := trayMenuCurrent
	previousColors := trayMenuColors
	trayMenuCurrent = layout
	trayMenuColors = trayLightPalette()
	trayMenuHover, trayMenuSelected = -1, -1
	defer func() {
		trayMenuCurrent = previousLayout
		trayMenuColors = previousColors
		trayMenuTextSink = nil
	}()

	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		t.Fatal("no screen DC for the menu render")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(trayMenuCurrent.width), uintptr(trayMenuCurrent.height))
	if mem == 0 || bitmap == 0 {
		t.Fatal("could not create the menu render target")
	}
	previous, _, _ := procSelectObject.Call(mem, bitmap)
	defer func() {
		procSelectObject.Call(mem, previous)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(mem)
	}()

	texts := make(map[string]bool)
	trayMenuTextSink = func(text string) { texts[text] = true }
	drawTrayMenu(mem)
	return texts
}

func TestRenderedTrayMenuFollowsTwoDrains(t *testing.T) {
	defer SetPauseStatus(false, false, 0, 0)
	// One card, built once, painted repeatedly: this is the open menu.
	layout := newTrayMenuLayout(0)

	steps := []struct {
		paused, draining bool
		percent, drains  int
		title            string
	}{
		{true, true, 28, 2, "Finishing 2 · 28%"},
		{true, true, 43, 2, "Finishing 2 · 43%"},
		{true, true, 50, 1, "Finishing · 50%"},
		{true, true, 63, 1, "Finishing · 63%"},
	}
	previous := -1
	for _, step := range steps {
		SetPauseStatus(step.paused, step.draining, step.percent, step.drains)
		frame := renderTrayMenuTexts(t, layout)
		for _, want := range []string{"PAUSED", step.title, "Resume transfers"} {
			if !frame[want] {
				t.Fatalf("%d%%: the open menu never drew %q: %v", step.percent, want, frame)
			}
		}
		for text := range frame {
			if strings.Contains(text, "Finishing") && text != step.title {
				t.Fatalf("%d%%: the menu kept another progress line: %q", step.percent, text)
			}
		}
		if step.percent < previous {
			t.Fatalf("the rendered percentage fell from %d to %d", previous, step.percent)
		}
		previous = step.percent
	}

	SetPauseStatus(true, false, 0, 0)
	drained := renderTrayMenuTexts(t, layout)
	for _, want := range []string{"PAUSED", "Quick actions", "Resume transfers"} {
		if !drained[want] {
			t.Fatalf("the drained frame never drew %q: %v", want, drained)
		}
	}
	for text := range drained {
		if strings.Contains(text, "Finishing") || strings.Contains(text, "%") {
			t.Fatalf("the drained menu kept progress %q", text)
		}
	}

	SetPauseStatus(false, false, 0, 0)
	running := renderTrayMenuTexts(t, layout)
	if !running["READY"] || running["PAUSED"] || !running["Pause transfers"] {
		t.Fatalf("the running menu did not return: %v", running)
	}
}

func TestPauseStatusRefreshesOnlyWhenTheMenuChanges(t *testing.T) {
	SetPauseStatus(false, false, 0, 0)
	refreshes := 0
	previous := notifyTrayMenu
	notifyTrayMenu = func() { refreshes++ }
	defer func() {
		notifyTrayMenu = previous
		SetPauseStatus(false, false, 0, 0)
	}()

	SetPauseStatus(true, true, 28, 2)
	SetPauseStatus(true, true, 28, 2)
	if refreshes != 1 {
		t.Fatalf("an unchanged menu asked for %d repaints, want 1", refreshes)
	}
	SetPauseStatus(true, true, 43, 2)
	SetPauseStatus(true, true, 50, 1)
	SetPauseStatus(true, true, 63, 1)
	SetPauseStatus(true, false, 0, 0)
	SetPauseStatus(false, false, 0, 0)
	if refreshes != 6 {
		t.Fatalf("the menu asked for %d repaints, want 6", refreshes)
	}
}

func TestPauseStatusClearsStaleProgress(t *testing.T) {
	SetPauseStatus(true, true, 28, 2)
	if on, draining, percent, drains := PauseStatus(); !on || !draining || percent != 28 || drains != 2 {
		t.Fatalf("draining status = %v/%v/%d/%d", on, draining, percent, drains)
	}
	SetPauseStatus(true, false, 0, 0)
	if on, draining, percent, drains := PauseStatus(); !on || draining || percent != 0 || drains != 0 {
		t.Fatalf("drained status = %v/%v/%d/%d", on, draining, percent, drains)
	}
	SetPauseStatus(false, false, 0, 0)
	if on, draining, percent, drains := PauseStatus(); on || draining || percent != 0 || drains != 0 {
		t.Fatalf("running status = %v/%v/%d/%d", on, draining, percent, drains)
	}
}

func TestTrayPauseRowCallsTheOneToggle(t *testing.T) {
	called := make(chan struct{})
	SetPauseToggler(func() { close(called) })
	defer SetPauseToggler(nil)

	trayCommand(menuPauseID)
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("the pause row never called the window toggle")
	}
}

func TestTrayMenuSaysResumeWhilePaused(t *testing.T) {
	SetTransfersPaused(true)
	defer SetTransfersPaused(false)

	for _, row := range newTrayMenuLayout(0).rows {
		if row.id == menuPauseID {
			if row.label != "Resume transfers" {
				t.Fatalf("paused row says %q", row.label)
			}
			return
		}
	}
	t.Fatal("the pause row is missing")
}
