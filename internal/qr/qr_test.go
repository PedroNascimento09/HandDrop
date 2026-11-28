package qr

import (
	"strings"
	"testing"
)

func TestTextDrawsATerminalCode(t *testing.T) {
	text, err := Text("http://192.168.1.45:8778/?t=abc")
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) < 15 {
		t.Fatalf("terminal code is too small: %d lines", len(lines))
	}
	if len([]rune(lines[0])) < 20 {
		t.Fatalf("terminal code is too narrow: %q", lines[0])
	}

	other, err := Text("http://192.168.1.45:8778/r/xyz")
	if err != nil {
		t.Fatalf("render second: %v", err)
	}
	if text == other {
		t.Fatal("different links must draw different codes")
	}
}
