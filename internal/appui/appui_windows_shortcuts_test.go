//go:build windows

package appui

import "testing"

// TestShortcutSpecNamesTheKeys: the string the recorder posts is the one the
// server and the native hotkey both understand.
func TestShortcutSpecNamesTheKeys(t *testing.T) {
	cases := []struct {
		name                  string
		ctrl, alt, shift, win bool
		want                  string
	}{
		{"K", true, false, true, false, "Ctrl+Shift+K"},
		{"F9", true, true, false, false, "Ctrl+Alt+F9"},
		{"7", false, false, false, true, "Win+7"},
		{"K", false, false, false, false, ""},
	}
	for _, item := range cases {
		got := hotkeySpec(item.name, item.ctrl, item.alt, item.shift, item.win)
		if got != item.want {
			t.Fatalf("hotkeySpec(%q)=%q, wanted %q", item.name, got, item.want)
		}
	}
}

// TestKeyNamesCoverLettersDigitsAndFunctions: only the keys a shortcut can
// actually use get a name.
func TestKeyNamesCoverLettersDigitsAndFunctions(t *testing.T) {
	for vk, want := range map[uint32]string{
		0x41: "A",
		0x5A: "Z",
		0x30: "0",
		0x39: "9",
		0x70: "F1",
		0x87: "F24",
	} {
		if got := keyName(vk); got != want {
			t.Fatalf("keyName(%#x)=%q, wanted %q", vk, got, want)
		}
	}
	for _, vk := range []uint32{0x20, 0x09, 0x0D, 0x25, 0x1B} {
		if got := keyName(vk); got != "" {
			t.Fatalf("keyName(%#x)=%q, wanted no name", vk, got)
		}
	}
}

// TestShortcutRecordingTakesTheKeys: the row listens only while it is open,
// and Escape puts the old shortcut back.
func TestShortcutRecordingTakesTheKeys(t *testing.T) {
	w := proofWindow(paneSettings, false)
	if w.keyPressed('K') {
		t.Fatal("a key was taken while nothing was recording")
	}

	w.run("shortcut:send")
	if w.recording != "send" {
		t.Fatalf("the send row is not listening: %q", w.recording)
	}
	// A key on its own is refused: the row stays open and says why.
	w.hotkeyKeyWith('K', false, false, false, false)
	if w.recording != "send" {
		t.Fatalf("a key without a modifier stopped the recording: %q", w.recording)
	}
	if !w.noticeBad {
		t.Fatal("the refusal is not drawn as an error")
	}

	w.hotkeyKeyWith(vkEscape, false, false, false, false)
	if w.recording != "" {
		t.Fatalf("Escape left the row listening: %q", w.recording)
	}
}

// TestSecurityWithoutPinTurnsTheEditorRed: asking for security without a PIN
// opens the editor in its error state instead of a quiet hint.
func TestSecurityWithoutPinTurnsTheEditorRed(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.state.PinSet = false
	w.state.SecurityMode = false

	w.run("settings:security")
	if !w.pinEditing {
		t.Fatal("the editor did not open")
	}
	if !w.pinInvalid {
		t.Fatal("the editor is not in its error state")
	}
	if !w.noticeBad || w.notice == "" {
		t.Fatalf("no error notice: %q", w.notice)
	}
	if w.state.SecurityMode {
		t.Fatal("security mode was switched on without a PIN")
	}
}

// TestLeavingSettingsWithHalfAPinTurnsRed: a half-typed PIN keeps the window on
// Settings and turns the boxes red until it is finished or cancelled.
func TestLeavingSettingsWithHalfAPinTurnsRed(t *testing.T) {
	w := proofWindow(paneSettings, false)
	w.pinEditing = true
	w.pin = "123"

	w.run("tab:send")
	if w.pane != paneSettings {
		t.Fatal("the window left Settings with an unfinished PIN")
	}
	if !w.pinInvalid {
		t.Fatal("the editor did not turn red")
	}
	if w.notice == "" || !w.noticeBad {
		t.Fatalf("no error notice: %q", w.notice)
	}

	w.typed('4')
	w.typed('5')
	w.typed('6')
	if w.pinInvalid {
		t.Fatal("six digits did not clear the error state")
	}
	w.run("tab:send")
	if w.pane != paneSend {
		t.Fatalf("the window stayed on %v with a whole PIN", w.pane)
	}
}
