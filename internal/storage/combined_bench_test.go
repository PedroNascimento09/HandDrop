package storage

import (
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkPreviewAndTile12MP is the single-pass path a save now takes: one
// decode produces both the 2048 px preview and the 320 px tile.
func BenchmarkPreviewAndTile12MP(b *testing.B) {
	path := filepath.Join(b.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, syntheticJPEG(b, 4000, 3000), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		preview, tile, err := previewAndTileJPEG(path)
		if err != nil {
			b.Fatal(err)
		}
		if len(preview) == 0 || len(tile) == 0 {
			b.Fatal("empty cache image")
		}
	}
}

// BenchmarkPreviewThenTile12MP is the old shape, kept as the comparison: build
// the preview, write it, read it back and decrypt it again for the tile.
func BenchmarkPreviewThenTile12MP(b *testing.B) {
	path := filepath.Join(b.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, syntheticJPEG(b, 4000, 3000), 0o600); err != nil {
		b.Fatal(err)
	}
	previewPath := filepath.Join(b.TempDir(), "preview.jpg")
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		preview, err := thumbnailJPEG(path)
		if err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(previewPath, preview, 0o600); err != nil {
			b.Fatal(err)
		}
		if _, err := tileJPEG(previewPath); err != nil {
			b.Fatal(err)
		}
	}
}
