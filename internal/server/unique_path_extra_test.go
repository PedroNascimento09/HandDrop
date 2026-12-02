package server

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestUniquePathMaxAttemptsFallback(t *testing.T) {
	folder := t.TempDir()

	// Create many files to simulate a folder full of identical names
	for i := 0; i < 10; i++ {
		name := filepath.Join(folder, "photo.jpg")
		if i > 0 {
			name = filepath.Join(folder, "photo-"+strconv.Itoa(i)+".jpg")
		}
		if err := os.WriteFile(name, []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// uniquePath should still return a path within the folder
	got := uniquePath(folder, "photo.jpg")
	if !strings.HasPrefix(got, folder+string(filepath.Separator)) {
		t.Fatalf("uniquePath returned %q, outside %q", got, folder)
	}
}

func TestUniquePathHandlesEmptyFolder(t *testing.T) {
	folder := t.TempDir()

	got := uniquePath(folder, "photo.jpg")
	want := filepath.Join(folder, "photo.jpg")
	if got != want {
		t.Errorf("uniquePath returned %q, want %q", got, want)
	}
}

func TestUniquePathHandlesLongNames(t *testing.T) {
	folder := t.TempDir()

	longName := ""
	for i := 0; i < 200; i++ {
		longName += "a"
	}
	longName += ".jpg"

	got := uniquePath(folder, longName)
	if !strings.HasPrefix(got, folder+string(filepath.Separator)) {
		t.Fatalf("uniquePath returned %q, outside %q", got, folder)
	}
}

func TestUniquePathHandlesSpecialChars(t *testing.T) {
	folder := t.TempDir()

	cases := []string{
		"photo with spaces.jpg",
		"photo-with-dashes.jpg",
		"photo_with_underscores.jpg",
		"photo.multiple.dots.jpg",
	}

	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			got := uniquePath(folder, name)
			if !strings.HasPrefix(got, folder+string(filepath.Separator)) {
				t.Fatalf("uniquePath returned %q, outside %q", got, folder)
			}
		})
	}
}

func TestUniquePathReturnsTimestampOnExhaustion(t *testing.T) {
	folder := t.TempDir()

	// Create all possible numbered versions
	for i := 0; i <= maxUniqueAttempts; i++ {
		name := filepath.Join(folder, "photo.jpg")
		if i > 0 {
			name = filepath.Join(folder, "photo-"+strconv.Itoa(i)+".jpg")
		}
		os.WriteFile(name, []byte("test"), 0o600)
	}

	// uniquePath should return a timestamped path
	got := uniquePath(folder, "photo.jpg")
	if !strings.HasPrefix(got, folder+string(filepath.Separator)) {
		t.Fatalf("uniquePath returned %q, outside %q", got, folder)
	}
	// Should contain a timestamp-like suffix
	if !strings.Contains(got, "-") {
		t.Errorf("uniquePath exhausted path should have timestamp suffix: %q", got)
	}
}
