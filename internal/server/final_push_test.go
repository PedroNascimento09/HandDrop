package server

import (
	"testing"
)

func TestLogLineHandlesTabs(t *testing.T) {
	input := "line1\tline2"
	got := logLine.Replace(input)
	if got != input {
		t.Errorf("logLine changed tab content: %q != %q", got, input)
	}
}

func TestLogLineHandlesUnicode(t *testing.T) {
	input := "hello 世界 café"
	got := logLine.Replace(input)
	if got != input {
		t.Errorf("logLine changed unicode content: %q != %q", got, input)
	}
}

func TestLogLineHandlesVeryLongInput(t *testing.T) {
	input := ""
	for i := 0; i < 1000; i++ {
		input += "a"
	}
	got := logLine.Replace(input)
	if got != input {
		t.Errorf("logLine changed long input")
	}
}
