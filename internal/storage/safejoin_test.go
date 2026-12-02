package storage

import (
	"path/filepath"
	"testing"
)

func TestSafeJoinStaysInsideBase(t *testing.T) {
	base := t.TempDir()

	cases := []struct {
		name   string
		input  string
		expect bool
	}{
		{"simple file", "photo.jpg", true},
		{"nested path", "subdir/photo.jpg", true},
		{"dot current", "./photo.jpg", true},
		{"empty name", "", true},
		{"traversal ../etc/passwd", "../etc/passwd", false},
		{"absolute path /etc/passwd", "/etc/passwd", false},
		{"double traversal a/../../etc/passwd", "a/../../etc/passwd", false},
		{"backslash ..\\etc\\passwd", "..\\etc\\passwd", false},
		{"only dots ..", "..", false},
		// a/.. resolves to base directory itself - allowed (not an escape)
		{"a/.. resolves to base", "a/..", true},
		// trailing dots a/.. also resolves to base - allowed
		{"a/.. trailing", "a/..", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SafeJoin(base, tc.input)
			if ok != tc.expect {
				t.Fatalf("SafeJoin(%q, %q): ok=%v, want %v (got=%q)", base, tc.input, ok, tc.expect, got)
			}
			if ok {
				rel, err := filepath.Rel(base, got)
				if err != nil {
					t.Fatalf("SafeJoin(%q, %q) returned %q which is not relative to base: %v", base, tc.input, got, err)
				}
				if rel == ".." || len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator) {
					t.Fatalf("SafeJoin(%q, %q) escaped base: %q", base, tc.input, got)
				}
			}
		})
	}
}

func TestSafeJoinReturnsCorrectPath(t *testing.T) {
	base := t.TempDir()

	got, ok := SafeJoin(base, "photo.jpg")
	if !ok {
		t.Fatal("SafeJoin rejected valid path")
	}
	want := filepath.Join(base, "photo.jpg")
	if got != want {
		t.Errorf("SafeJoin returned %q, want %q", got, want)
	}

	got, ok = SafeJoin(base, "subdir/photo.jpg")
	if !ok {
		t.Fatal("SafeJoin rejected valid nested path")
	}
	want = filepath.Join(base, "subdir", "photo.jpg")
	if got != want {
		t.Errorf("SafeJoin returned %q, want %q", got, want)
	}
}

func TestSafeJoinAcceptsEmptyBaseAsCurrentDir(t *testing.T) {
	// When base is empty, SafeJoin should treat it as current directory "."
	got, ok := SafeJoin("", "photo.jpg")
	if !ok {
		t.Fatal("SafeJoin should accept empty base as current directory")
	}

	// On this system, may be just "photo.jpg" - just check it's not empty and doesn't escape
	if got == "" {
		t.Fatal("SafeJoin returned empty path")
	}
	// Verify it doesn't escape - the relative path should not start with ..
	rel, _ := filepath.Rel(".", got)
	if len(rel) >= 2 && rel[:2] == ".." {
		t.Errorf("SafeJoin with empty base escaped to %s", rel)
	}
}

func TestSafeJoinCleansPath(t *testing.T) {
	base := t.TempDir()

	// Double slashes should be cleaned
	got, ok := SafeJoin(base, "a//b//c.jpg")
	if !ok {
		t.Fatal("SafeJoin rejected valid path with double slashes")
	}
	want := filepath.Join(base, "a", "b", "c.jpg")
	if got != want {
		t.Errorf("SafeJoin returned %q, want %q", got, want)
	}
}
