package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistorySurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	store := New(path)
	first := Entry{At: time.Now().Add(-time.Hour), Name: "a.txt", Path: `/dest/a.txt`, Size: 4, Source: "Pixel"}
	second := Entry{At: time.Now(), Name: "b.txt", Path: `/dest/Fotos/b.txt`, Rel: "Fotos/b.txt", Size: 9, Folder: `/dest`}
	if err := store.Add([]Entry{first, second}); err != nil {
		t.Fatalf("add: %v", err)
	}

	// a new process reads the same file, not the old in-memory slice
	reopened := New(path)
	entries, err := reopened.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Name != "b.txt" || entries[0].Rel != "Fotos/b.txt" {
		t.Fatalf("newest first failed: %+v", entries[0])
	}
	if entries[1].Source != "Pixel" {
		t.Fatalf("source lost: %+v", entries[1])
	}
}

func TestHistoryWithNoFileIsEmpty(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "missing", "history.jsonl"))
	entries, err := store.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %d, want 0", len(entries))
	}
}

func TestHistoryIgnoresATruncatedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := os.WriteFile(path, []byte(`{"name":"ok.txt","path":"/dest/ok.txt","size":2}`+"\n"+`{"name":"cut`), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := New(path).List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "ok.txt" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestHistoryRemoveForgetsOneEntryAndKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.jsonl")
	store := New(path)
	a := Entry{At: time.Now().Add(-2 * time.Hour), Name: "a.txt", Path: filepath.Join(dir, "a.txt"), Size: 3}
	b := Entry{At: time.Now().Add(-time.Hour), Name: "b.txt", Path: filepath.Join(dir, "b.txt"), Size: 4}
	c := Entry{At: time.Now(), Name: "c.txt", Path: filepath.Join(dir, "c.txt"), Size: 5}
	if err := store.Add([]Entry{a, b, c}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := os.WriteFile(a.Path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}

	removed, err := store.Remove(b.Path)
	if err != nil || removed != 1 {
		t.Fatalf("remove = %d, %v; want 1, nil", removed, err)
	}
	if again, err := store.Remove(b.Path); err != nil || again != 0 {
		t.Fatalf("second remove = %d, %v; want 0, nil", again, err)
	}
	entries, err := New(path).List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 2 || entries[0].Path != c.Path || entries[1].Path != a.Path {
		t.Fatalf("after remove = %+v, want c then a", entries)
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatalf("removing from history touched the received file: %v", err)
	}

	if err := store.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	entries, err = New(path).List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("after clear = %+v, %v; want empty", entries, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("history file still exists after clear: %v", err)
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatalf("clearing history touched the received file: %v", err)
	}
}

func TestHistoryInMemoryRemoveAndClear(t *testing.T) {
	store := New("")
	if err := store.Add([]Entry{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}}); err != nil {
		t.Fatal(err)
	}
	if removed, err := store.Remove("/a"); err != nil || removed != 1 {
		t.Fatalf("remove = %d, %v", removed, err)
	}
	entries, err := store.List()
	if err != nil || len(entries) != 1 || entries[0].Path != "/b" {
		t.Fatalf("after remove = %+v, %v", entries, err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	entries, err = store.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("after clear = %+v, %v", entries, err)
	}
}

func TestHistoryWithoutADiskKeepsTheList(t *testing.T) {
	store := New("")
	if err := store.Add([]Entry{{Name: "x.txt", Path: "/dest/x.txt", Size: 1}}); err != nil {
		t.Fatalf("add: %v", err)
	}
	entries, err := store.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("list = %+v, %v", entries, err)
	}
}
