// Package hotkey parses the small shortcut language used by the tray and the
// Settings recorder. It is deliberately platform-neutral: the native layer
// maps the canonical key to a Windows virtual-key code.
package hotkey

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrInvalid marks a shortcut that cannot be registered safely. The message
// is suitable for the Settings drawer.
var ErrInvalid = errors.New("invalid shortcut")

// Shortcut is one modifier combination plus one non-modifier key.
type Shortcut struct {
	Ctrl  bool
	Alt   bool
	Shift bool
	Win   bool
	Key   string
}

// Parse accepts the strings produced by the recorder, plus the aliases people
// naturally type. A shortcut must have at least one modifier and exactly one
// letter, digit or F1-F12 key; a bare key would swallow normal typing globally.
func Parse(value string) (Shortcut, error) {
	shortcut := Shortcut{}
	keySeen := false

	for _, raw := range strings.Split(value, "+") {
		part := strings.TrimSpace(raw)
		if part == "" {
			return Shortcut{}, fmt.Errorf("%w: empty key", ErrInvalid)
		}

		switch strings.ToLower(part) {
		case "ctrl", "control":
			shortcut.Ctrl = true
		case "alt", "option":
			shortcut.Alt = true
		case "shift":
			shortcut.Shift = true
		case "win", "windows", "super", "meta", "cmd", "command":
			shortcut.Win = true
		default:
			if keySeen {
				return Shortcut{}, fmt.Errorf("%w: more than one key", ErrInvalid)
			}
			key, err := normalizeKey(part)
			if err != nil {
				return Shortcut{}, err
			}
			shortcut.Key = key
			keySeen = true
		}
	}

	if !keySeen {
		return Shortcut{}, fmt.Errorf("%w: choose a letter, number or F-key", ErrInvalid)
	}
	if !shortcut.Ctrl && !shortcut.Alt && !shortcut.Shift && !shortcut.Win {
		return Shortcut{}, fmt.Errorf("%w: add Ctrl, Alt, Shift or Win", ErrInvalid)
	}
	return shortcut, nil
}

func normalizeKey(value string) (string, error) {
	if len(value) == 1 {
		c := value[0]
		if c >= 'a' && c <= 'z' {
			return strings.ToUpper(value), nil
		}
		if c >= 'A' && c <= 'Z' {
			return value, nil
		}
		if c >= '0' && c <= '9' {
			return value, nil
		}
	}

	upper := strings.ToUpper(value)
	if len(upper) >= 2 && upper[0] == 'F' {
		number, err := strconv.Atoi(upper[1:])
		if err == nil && number >= 1 && number <= 12 {
			return upper, nil
		}
	}
	return "", fmt.Errorf("%w: use a letter, number or F1-F12", ErrInvalid)
}

// String returns the one canonical spelling stored in config and shown in the
// window. Keeping a single order prevents Ctrl+Alt+S and Alt+Ctrl+S from
// looking like two different shortcuts.
func (s Shortcut) String() string {
	parts := make([]string, 0, 5)
	if s.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if s.Alt {
		parts = append(parts, "Alt")
	}
	if s.Shift {
		parts = append(parts, "Shift")
	}
	if s.Win {
		parts = append(parts, "Win")
	}
	parts = append(parts, s.Key)
	return strings.Join(parts, "+")
}

// Normalize validates a shortcut and returns its canonical spelling.
func Normalize(value string) (string, error) {
	shortcut, err := Parse(value)
	if err != nil {
		return "", err
	}
	return shortcut.String(), nil
}
