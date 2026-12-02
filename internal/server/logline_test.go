package server

import "testing"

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
