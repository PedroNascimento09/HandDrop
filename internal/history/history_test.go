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
