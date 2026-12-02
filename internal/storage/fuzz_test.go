package storage

import (
	"path/filepath"
	"strings"
	"testing"
)

// SafeBase is the only thing between a client-supplied part name and this
// PC's file system, and sniff decides whether the bytes behind it are served
// inline. Both take arbitrary input from a phone, so both are fuzzed: the
// properties below are the promise the rest of the package relies on.
func FuzzSafeBase(f *testing.F) {
	for _, seed := range []string{
		"photo.jpg", "../../etc/passwd", `C:\Windows\System32\drivers\etc\hosts`,
		"..", "", ".", "a.aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"  spaced name .PNG  ", "nul\x00byte.jpg", "ünïcode-çéñ.jpg", strings.Repeat("a", 200) + ".jpeg",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, name string) {
		got := SafeBase(name)
		if got == "" {
			t.Fatalf("SafeBase(%q) = empty", name)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("SafeBase(%q) = %q keeps a separator", name, got)
		}
		if strings.ContainsRune(got, 0) {
			t.Fatalf("SafeBase(%q) = %q keeps a NUL byte", name, got)
		}
		if got == "." || got == ".." {
			t.Fatalf("SafeBase(%q) = %q is a directory reference", name, got)
		}
		if len(got) > 120 {
			t.Fatalf("SafeBase(%q) = %q is longer than 120 bytes", name, got)
		}
		if base := filepath.Base(got); base != got {
			t.Fatalf("SafeBase(%q) = %q is not a bare file name", name, got)
		}
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, ".") || strings.HasSuffix(got, " ") {
			t.Fatalf("SafeBase(%q) = %q has a name Windows trims or flags", name, got)
		}
	})
}

// sniff must always answer with a known extension: an unknown byte string
// falling through as an active document type is exactly the bug inline-safety
// depends on not happening.
func FuzzSniff(f *testing.F) {
	f.Add([]byte{0xff, 0xd8, 0xff, 0xe0}, "a.jpg")
	f.Add([]byte("\x89PNG\r\n\x1a\n"), "a.png")
	f.Add([]byte("GIF89a"), "a.gif")
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBP"), "a.webp")
	f.Add([]byte("\x00\x00\x00\x18ftypheic"), "a.heic")
	f.Add([]byte("%PDF-1.7"), "a.pdf")
	f.Add([]byte("<html><script>alert(1)</script>"), "evil.html")
	f.Add([]byte(nil), "no-extension")

	// The property is the shape of the answer, not a fixed list: any file type
	// has to survive the trip, but only as a plain extension, and never as one
	// a browser would execute.
	f.Fuzz(func(t *testing.T, head []byte, name string) {
		ext := sniff(head, name)
		if ext == "" {
			t.Fatalf("sniff(%q, %q) returned no extension", head, name)
		}
		if !saneExtension(ext) {
			t.Fatalf("sniff(%q, %q) = %q, which is not a safe extension", head, name, ext)
		}
		if activeDocument[ext] {
			t.Fatalf("sniff(%q, %q) = %q, an active document type", head, name, ext)
		}
	})
}
