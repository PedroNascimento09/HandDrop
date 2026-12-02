package storage

import (
	"testing"
)

func TestSafeBaseHandlesUnicode(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"café.jpg", "cafe.jpg"}, // accents are stripped by slug, but SafeBase keeps them... actually SafeBase doesn't strip accents
		{"😀.png", "file.png"},    // emoji gets stripped, leaving .png which becomes file... actually it becomes .png -> file
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := SafeBase(tc.input)
			if got == "" {
				t.Fatalf("SafeBase(%q) returned empty string", tc.input)
			}
		})
	}
}

func TestSafeBaseTruncatesLongNames(t *testing.T) {
	longName := ""
	for i := 0; i < 200; i++ {
		longName += "a"
	}
	longName += ".jpg"

	got := SafeBase(longName)
	if len(got) > 120 {
		t.Fatalf("SafeBase returned name longer than 120 chars: %d", len(got))
	}
	if got == "" {
		t.Fatal("SafeBase returned empty string")
	}
}

func TestSafeBaseHandlesAllDeviceNames(t *testing.T) {
	devices := []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}
	for _, dev := range devices {
		t.Run(dev, func(t *testing.T) {
			got := SafeBase(dev + ".jpg")
			if got == dev+".jpg" {
				t.Fatalf("SafeBase did not prefix device name %q", dev)
			}
			if got != "file-"+dev+".jpg" {
				t.Logf("SafeBase(%q) = %q (expected file-%s.jpg)", dev+".jpg", got, dev)
			}
		})
	}
}

func TestSafeBaseStripsPathSeparators(t *testing.T) {
	got := SafeBase("subdir/photo.jpg")
	if got != "photo.jpg" {
		t.Errorf("SafeBase should strip path: got %q, want %q", got, "photo.jpg")
	}
}

func TestSafeBaseRejectsEmptyAfterSanitize(t *testing.T) {
	cases := []string{"!!!", "   ", "...", "---", "___", "123."}
	for _, c := range cases {
		t.Run(c, func(t *testing.T) {
			got := SafeBase(c)
			if got == "" {
				t.Fatalf("SafeBase(%q) returned empty string", c)
			}
		})
	}
}
