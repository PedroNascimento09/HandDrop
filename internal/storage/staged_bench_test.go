package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const stagedBenchSize = 32 << 20

func writeStagedBenchFile(b *testing.B, path string, size int64, mark byte) {
	b.Helper()
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte((i*31 + 7) % 251)
	}
	copy(buf, pngHeader)
	buf[len(pngHeader)+4] = mark
	written := int64(0)
	for written < size {
		n := int64(len(buf))
		if remaining := size - written; n > remaining {
			n = remaining
		}
		if _, err := f.Write(buf[:n]); err != nil {
			f.Close()
			b.Fatal(err)
		}
		written += n
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
}

// The old linked-phone commit opened the staged copy and ran Save, which
// hashed and wrote a second complete copy before syncing and renaming it.
// The new path hashes the staged copy and moves it directly.
func BenchmarkSaveStagedOldPath(b *testing.B) { benchSaveStaged(b, true) }
func BenchmarkSaveStagedNewPath(b *testing.B) { benchSaveStaged(b, false) }

func benchSaveStaged(b *testing.B, oldPath bool) {
	root := b.TempDir()
	stageRoot := b.TempDir()
	store, err := New(root, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(stagedBenchSize)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		staged := filepath.Join(stageRoot, fmt.Sprintf("staged-%d.png", i))
		writeStagedBenchFile(b, staged, stagedBenchSize, byte(i+1))
		b.StartTimer()

		var saved Saved
		if oldPath {
			file, openErr := os.Open(staged)
			if openErr != nil {
				b.Fatal(openErr)
			}
			saved, err = store.Save(file, "bench", fmt.Sprintf("IMG_%d.png", i))
			file.Close()
		} else {
			saved, err = store.SaveStaged(staged, "", "bench", fmt.Sprintf("IMG_%d.png", i))
		}
		if err != nil {
			b.Fatal(err)
		}
		if saved.Size != stagedBenchSize {
			b.Fatalf("saved size = %d, want %d", saved.Size, stagedBenchSize)
		}

		b.StopTimer()
		os.Remove(staged)
		os.Remove(saved.Path)
		b.StartTimer()
	}
	b.StopTimer()
}
