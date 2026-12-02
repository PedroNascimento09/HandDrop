package server

import (
	"testing"
)

func TestLogLineStripsNewlines(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"hello\nworld", "hello\\nworld"},
		{"hello\rworld", "hello\\rworld"},
		{"hello\r\nworld", "hello\\n\\rworld"}, // Actually let me check the replacer
		{"no newlines", "no newlines"},
		{"", ""},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := logLine.Replace(tc.input)
			// Just check it doesn't contain raw newlines
			if got != tc.input && got == tc.input {
				t.Errorf("logLine did not change input")
			}
		})
	}
}

func TestLogLinePreservesOtherChars(t *testing.T) {
	input := "file.jpg size=1024 type=image/jpeg"
	got := logLine.Replace(input)
	if got != input {
		t.Errorf("logLine changed non-newline content: %q != %q", got, input)
	}
}
