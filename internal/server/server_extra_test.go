package server

import (
	"testing"
)

func TestLogLinePreservesNormalText(t *testing.T) {
	input := "hello world 123"
	got := logLine.Replace(input)
	if got != input {
		t.Errorf("logLine changed normal text: %q != %q", got, input)
	}
}

func TestLogLineHandlesEmptyString(t *testing.T) {
	got := logLine.Replace("")
	if got != "" {
		t.Errorf("logLine changed empty string: %q", got)
	}
}

func TestLogLineHandlesOnlyNewlines(t *testing.T) {
	input := "\n\n\n"
	got := logLine.Replace(input)
	if got == input {
		t.Error("logLine did not escape newlines")
	}
}

func TestLogLineHandlesMixedContent(t *testing.T) {
	input := "line1\nline2\r\nline3"
	got := logLine.Replace(input)
	if got == input {
		t.Error("logLine did not escape newlines in mixed content")
	}
}
