package appui

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func TestExpandPathsKeepsASingleFileAsOneBatch(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "photo.jpg", "one")

	got := expandPaths([]string{file})
	if len(got) != 1 || got[0] != file {
		t.Fatalf("a single file must stay a batch of one, got %v", got)
	}
}

func TestExpandPathsWalksAFolderRecursively(t *testing.T) {
	dir := t.TempDir()
	first := write(t, dir, "a.jpg", "a")
	nested := write(t, dir, filepath.Join("trip", "b.jpg"), "b")
	deeper := write(t, dir, filepath.Join("trip", "day2", "c.jpg"), "c")

	// A folder dropped together with a loose file: both belong to the batch.
	got := expandPaths([]string{dir, first})
	want := []string{first, nested, deeper}
	if len(got) != len(want) {
		t.Fatalf("want %d files from the folder plus one, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("file %d: want %s, got %s", i, want[i], got[i])
		}
	}
}

func TestExpandPathsSkipsEmptyFoldersAndMissingPaths(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	got := expandPaths([]string{empty, filepath.Join(dir, "gone.jpg"), ""})
	if len(got) != 0 {
		t.Fatalf("nothing real was dropped, got %v", got)
	}
}

func TestExpandPathsDeduplicates(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "same.jpg", "x")

	got := expandPaths([]string{file, dir, file})
	if len(got) != 1 || got[0] != file {
		t.Fatalf("the same file must be sent once, got %v", got)
	}
}
