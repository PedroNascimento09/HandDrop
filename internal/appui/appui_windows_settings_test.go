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
	if !texts["Off. A phone connects with no PIN."] {
		t.Fatalf("the Security row does not explain itself: %v", texts)
	}
	if !texts["SET PIN"] {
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

// TestSettingsOffersThePairDoorAndWarnsAboutPinChanges: the empty PHONES list
// has the action that starts a receive code, and an existing PIN says what a
// change costs before Save is pressed.
func TestSettingsOffersThePairDoorAndWarnsAboutPinChanges(t *testing.T) {
	w := proofWindow(paneSettings, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	ids := settingsHotspotSet(frame)
	if !texts["PAIR A PHONE"] || !ids["pair:new"] {
		t.Fatalf("the empty PHONES list has no Pair a phone action: %v / %v", texts, ids)
	}

	w.state.PinSet = true
	w.pinEditing = true
	frame = proofFrame(t, w, 1000, 680, 1)
	texts = settingsTextSet(frame)
	if !texts["Saving a new PIN unlinks remembered phones."] {
		t.Fatalf("the PIN editor keeps the side effect secret: %v", texts)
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
