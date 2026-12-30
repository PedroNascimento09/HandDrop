//go:build windows

package appui

import "testing"

func settingsTextSet(frame *renderedFrame) map[string]bool {
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	return seen
}

func settingsHotspotSet(frame *renderedFrame) map[string]bool {
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	return ids
}

// TestSecurityOffHidesThePinEditor: with Security mode off there is no field
// waiting for digits, only the row whose action opens one. The hint says why.
func TestSecurityOffHidesThePinEditor(t *testing.T) {
	frame := proofFrame(t, proofWindow(paneSettings, false), 1000, 680, 1)
	texts := settingsTextSet(frame)
	ids := settingsHotspotSet(frame)

	if texts["NEW PIN"] {
		t.Fatal("the PIN editor is drawn while Security mode is off")
	}
	if !texts["Off. A phone connects without asking."] {
		t.Fatalf("the Security row does not explain itself: %v", texts)
	}
	if !texts["Set PIN"] {
		t.Fatalf("no action opens the PIN editor: %v", texts)
	}
	if !ids["settings:pin-edit"] {
		t.Fatalf("the editor action has no hotspot: %v", ids)
	}
	if ids["settings:pin"] {
		t.Fatal("a Save button exists while the editor is closed")
	}
}

// TestPinEditorDrawsSixBoxesAndItsActions: opening the editor shows the six
// boxes, Save and Cancel, and closes the row action that opened it.
func TestPinEditorDrawsSixBoxesAndItsActions(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.pinEditing = true
	w.pin = "1234"
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	ids := settingsHotspotSet(frame)

	if !texts["NEW PIN"] {
		t.Fatalf("the editor has no label: %v", texts)
	}
	for _, want := range []string{"settings:pin", "settings:pin-cancel"} {
		if !ids[want] {
			t.Fatalf("the editor never drew %q: %v", want, ids)
		}
	}
	if ids["settings:pin-edit"] {
		t.Fatal("the Set PIN action is still live behind the open editor")
	}
	if !texts["Cancel"] {
		t.Fatalf("the editor cannot be left: %v", texts)
	}
}

// TestTypedOnlyReachesAnOpenEditor: keys go to the PIN only while the editor is
// open, stay digits, and stop at six.
func TestTypedOnlyReachesAnOpenEditor(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.typed('4')
	if w.pin != "" {
		t.Fatalf("a closed editor collected %q", w.pin)
	}

	w.pinEditing = true
	w.typed('4')
	w.typed('x')
	w.typed('2')
	w.typed(0)
	if w.pin != "4" {
		t.Fatalf("typed left %q, wanted %q", w.pin, "4")
	}

	w.typed('1')
	w.typed('2')
	w.typed('3')
	w.typed('4')
	w.typed('5')
	if w.pin != "412345" {
		t.Fatalf("typed left %q, wanted six digits", w.pin)
	}
	w.typed('9')
	if w.pin != "412345" {
		t.Fatalf("a seventh digit was kept: %q", w.pin)
	}
}

// TestEscapeClosesTheEditor: leaving the editor throws the digits away.
func TestEscapeClosesTheEditor(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.pinEditing = true
	w.pin = "1234"
	w.cancelled()
	if w.pinEditing || w.pin != "" {
		t.Fatalf("escape left editing=%v pin=%q", w.pinEditing, w.pin)
	}
}

// The Settings page is taller than the minimum window, so it scrolls as one
// page instead of stacking rows: the wheel reveals the rest of the Shortcuts
// card, the footer stays pinned, and the scroll stops at the measured end.
func TestSettingsScrollsInsteadOfOverlapping(t *testing.T) {
	w := proofWindow(paneSettings, true)
	frame := proofFrame(t, w, 820, 660, 1)
	if w.settingsMax <= 0 {
		t.Fatal("the Settings page has no scroll range at the minimum window")
	}
	if settingsTextSet(frame)["Receive shortcut"] {
		t.Fatal("the second shortcut row already fits; the scroll proof no longer exercises scrolling")
	}
	if settingsHotspotSet(frame)["shortcut:receive"] {
		t.Fatal("a scrolled-out shortcut still has a click target")
	}

	for i := 0; i < 12; i++ {
		w.scrollSettings(-120)
	}
	frame = proofFrame(t, w, 820, 660, 1)
	if w.settingsScroll == 0 {
		t.Fatal("the wheel did not move the Settings page")
	}
	if !settingsTextSet(frame)["Receive shortcut"] {
		t.Fatal("scrolling down never revealed the second shortcut row")
	}
	if !settingsHotspotSet(frame)["shortcut:receive"] {
		t.Fatal("the revealed shortcut has no click target")
	}
	if ids := settingsHotspotSet(frame); !ids["settings:update"] || !ids["settings:log"] {
		t.Fatal("the pinned footer lost a link while the page was scrolled")
	}

	// The page stops at its measured end; a long spin cannot scroll into blank paper.
	for i := 0; i < 20; i++ {
		w.scrollSettings(-120)
	}
	if w.settingsScroll != w.settingsMax {
		t.Fatalf("scroll = %d, want the measured end %d", w.settingsScroll, w.settingsMax)
	}
	for i := 0; i < 20; i++ {
		w.scrollSettings(120)
	}
	if w.settingsScroll != 0 {
		t.Fatalf("scroll back = %d, want 0", w.settingsScroll)
	}
	w.scrollSettings(120)
	if w.settingsScroll != 0 {
		t.Fatalf("scroll above the top = %d, want 0", w.settingsScroll)
	}
}

// Clicking a category in the sidebar brings its card to the top of the
// viewport, so a phone or a shortcut is one click away instead of a spin of
// the wheel.
func TestSettingsSidebarJumpsToItsCategory(t *testing.T) {
	w := proofWindow(paneSettings, true)
	proofFrame(t, w, 1000, 680, 1)
	target, ok := w.settingsNav["phones"]
	if !ok || target <= 0 {
		t.Fatalf("no scroll offset for Phones: %v", w.settingsNav)
	}
	w.settingsFocus = "settings:zip"
	w.run("settings-nav:phones")
	frame := proofFrame(t, w, 1000, 680, 1)
	if w.settingsScroll != target {
		t.Fatalf("Phones jump left scroll at %d, want %d", w.settingsScroll, target)
	}
	if w.settingsFocus != "" {
		t.Fatalf("the jump left the keyboard focus on %q", w.settingsFocus)
	}
	if !settingsHotspotSet(frame)["pair:p1"] {
		t.Fatal("jumping to Phones never brought its card into view")
	}
}
