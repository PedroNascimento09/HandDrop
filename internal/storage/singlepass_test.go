package storage

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// TestPreviewForLeavesTheTileReady pins the single-pass cache: building a
// preview must also leave the 320 px tile, so a received row never pays for a
// second decode of the preview file.
func TestPreviewForLeavesTheTileReady(t *testing.T) {
	store := newStore(t, nil)
	previewDir := filepath.Join(t.TempDir(), "previews")
	store.SetPreviewDir(previewDir)
	t.Cleanup(func() { removePreviewDir(t, previewDir) })
	path := filepath.Join(t.TempDir(), "photo.png")
	writeSolidPNG(t, path, color.RGBA{G: 200, A: 255})

	if _, _, ok := store.PreviewFor(path); !ok {
		t.Fatal("preview was not built")
	}
	tilePath, ok := cachePath(previewDir, tileRevision, path, "-tile.jpg")
	if !ok {
		t.Fatal("tile cache path was not resolved")
	}
	if info, err := os.Stat(tilePath); err != nil || info.Size() == 0 {
		t.Fatalf("preview did not leave a tile behind: %v", err)
	}

	tile, _, ok := store.TileFor(path)
	if !ok || tile != tilePath {
		t.Fatalf("TileFor = %q, %v; want the tile the preview built (%q)", tile, ok, tilePath)
	}
	if stats := store.PreviewStats(); stats.TilesBuilt != 0 {
		t.Fatalf("TileFor built %d tiles after PreviewFor, want 0 (%+v)", stats.TilesBuilt, stats)
	}
}
