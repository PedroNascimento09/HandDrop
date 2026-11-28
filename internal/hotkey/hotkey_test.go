package hotkey

import (
	"errors"
	"testing"
)

func TestNormalizeUsesCanonicalOrder(t *testing.T) {
	cases := map[string]string{
		"shift+ctrl+v":     "Ctrl+Shift+V",
		"Alt+Control+r":    "Ctrl+Alt+R",
		"win+shift+f2":     "Shift+Win+F2",
		"Ctrl + Alt + 9":   "Ctrl+Alt+9",
		"control+option+s": "Ctrl+Alt+S",
	}
	for input, want := range cases {
		got, err := Normalize(input)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseRejectsUnsafeShortcuts(t *testing.T) {
	for _, input := range []string{"", "V", "Ctrl+Shift", "Ctrl+Shift+Space", "Ctrl+Shift+V+B", "F13"} {
		if _, err := Parse(input); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) should return ErrInvalid, got %v", input, err)
		}
	}
}

func TestParseSupportsFunctionKeys(t *testing.T) {
	shortcut, err := Parse("Ctrl+F12")
	if err != nil {
		t.Fatalf("parse F12: %v", err)
	}
	if !shortcut.Ctrl || shortcut.Key != "F12" {
		t.Fatalf("unexpected shortcut: %+v", shortcut)
	}
}
