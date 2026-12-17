package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveStagedMovesWithoutRewritingAndKeepsDuplicateDetection(t *testing.T) {
	store := newStore(t, nil)
	payload := append(pngHeader, bytes.Repeat([]byte{9}, 256)...)

	source := filepath.Join(t.TempDir(), "chunk-upload.bin")
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveStaged(source, "", "iPhone", "IMG_9001.png")
	if err != nil {
		t.Fatalf("save staged: %v", err)
	}
	if saved.Size != int64(len(payload)) || saved.ContentType != "image/png" {
		t.Fatalf("staged save metadata = %+v", saved)
	}
	if !strings.HasSuffix(saved.Name, ".png") || !strings.Contains(saved.Name, "iphone") {
		t.Fatalf("staged save name = %q", saved.Name)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source staged file should have moved, stat err = %v", err)
	}
	got, err := os.ReadFile(saved.Path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("saved bytes differ: %v", err)
	}

	again := filepath.Join(t.TempDir(), "chunk-upload-2.bin")
	if err := os.WriteFile(again, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveStaged(again, "", "iPhone", "IMG_9001.png")
	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate staged save = %v, want ErrDuplicate", err)
	}
	// The caller still owns the staged file when a save is refused.
	if _, statErr := os.Stat(again); statErr != nil {
		t.Fatalf("duplicate staged file was removed too early: %v", statErr)
	}
}

func TestSaveStagedKeepsFolderShape(t *testing.T) {
	store := newStore(t, nil)
	payload := append(pngHeader, bytes.Repeat([]byte{5}, 64)...)
	source := filepath.Join(t.TempDir(), "folder-upload.bin")
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveStaged(source, "Trip/Day 1/photo.png", "iPhone", "ignored.png")
	if err != nil {
		t.Fatalf("save staged rel: %v", err)
	}
	if saved.Rel != "Trip/Day 1/photo.png" {
		t.Fatalf("relative path = %q", saved.Rel)
	}
	if _, err := os.Stat(saved.Path); err != nil {
		t.Fatalf("saved rel file missing: %v", err)
	}
}
