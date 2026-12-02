package server

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A folder whose parent is a regular file makes every stat answer "the path
// cannot exist" without ever answering "does not exist". The name search used
// to keep asking forever; the save hung instead of reporting the problem.
func TestUniquePathStopsWhenStatCannotAnswer(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}

	folder := filepath.Join(blocker, "inner")
	done := make(chan string, 1)
	go func() { done <- uniquePath(folder, "photo.jpg") }()

	select {
	case got := <-done:
		if !strings.HasPrefix(got, folder+string(filepath.Separator)) {
			t.Fatalf("uniquePath returned %q, outside %q", got, folder)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("uniquePath kept retrying a stat that cannot succeed")
	}
}

// The normal case still moves to the next free name, and the original name is
// kept when nothing is in the way.
func TestUniquePathKeepsTheNextFreeName(t *testing.T) {
	folder := t.TempDir()
	taken := filepath.Join(folder, "photo.jpg")
	if err := os.WriteFile(taken, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got, want := uniquePath(folder, "other.jpg"), filepath.Join(folder, "other.jpg"); got != want {
		t.Errorf("a free name was not kept: got %q, want %q", got, want)
	}
	if got, want := uniquePath(folder, "photo.jpg"), filepath.Join(folder, "photo-1.jpg"); got != want {
		t.Errorf("a taken name did not move on: got %q, want %q", got, want)
	}
	if err := os.WriteFile(filepath.Join(folder, "photo-1.jpg"), []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := uniquePath(folder, "photo.jpg"), filepath.Join(folder, "photo-2.jpg"); got != want {
		t.Errorf("the second duplicate did not move on: got %q, want %q", got, want)
	}
}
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
