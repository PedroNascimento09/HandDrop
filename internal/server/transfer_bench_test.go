package server

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

func writeBenchPayload(b *testing.B, path string, size int64) {
	b.Helper()
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte((i*17 + 3) % 251)
	}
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

// oldEnsureDropZip keeps the pre-optimization archive builder: 32 KiB
// io.Copy blocks and a file.Sync() before the download can start.
func oldEnsureDropZip(drop drops.Drop, target string) error {
	tmp := target + ".part"
	_ = os.Remove(tmp)
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			file.Close()
			os.Remove(tmp)
		}
	}()
	writer := zip.NewWriter(file)
	used := make(map[string]bool, len(drop.Files))
	for index, entry := range drop.Files {
		name := storage.SafeBase(entry.Name)
		if used[name] {
			name = fmt.Sprintf("%d-%s", index, name)
		}
		used[name] = true
		part, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		source, err := os.Open(entry.Path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(part, source)
		source.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	ok = true
	return nil
}

func BenchmarkDropZipOld(b *testing.B) { benchDropZip(b, true) }
func BenchmarkDropZipNew(b *testing.B) { benchDropZip(b, false) }

func benchDropZip(b *testing.B, oldPath bool) {
	const fileSize = 16 << 20
	const fileCount = 4
	dir := b.TempDir()
	files := make([]drops.File, fileCount)
	for i := range files {
		name := fmt.Sprintf("clip-%d.jpg", i)
		path := filepath.Join(dir, name)
		writeBenchPayload(b, path, fileSize)
		files[i] = drops.File{ID: name, Name: name, Path: path, Size: fileSize, Type: "image/jpeg"}
	}
	drop := drops.Drop{ID: "zip-bench", Files: files, ExpiresAt: time.Now().Add(time.Hour)}
	storeRoot := b.TempDir()
	store, err := storage.New(storeRoot, nil)
	if err != nil {
		b.Fatal(err)
	}
	srv := &Server{store: store}

	b.SetBytes(fileSize * fileCount)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		target := filepath.Join(dir, fmt.Sprintf("archive-%d.zip", i))
		b.StartTimer()
		if oldPath {
			err = oldEnsureDropZip(drop, target)
		} else {
			err = srv.ensureDropZip(drop, target)
		}
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		os.Remove(target)
		b.StartTimer()
	}
	b.StopTimer()
}

type benchResponseWriter struct {
	header http.Header
	writes int
	bytes  int64
}

func (w *benchResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}
func (w *benchResponseWriter) WriteHeader(int) {}
func (w *benchResponseWriter) Write(p []byte) (int, error) {
	w.writes++
	w.bytes += int64(len(p))
	return len(p), nil
}

// oldProgressWriter is the pre-optimization dropWriteCounter: it only had
// Write, so ServeContent fell back to its 32 KiB copy buffer.
type oldProgressWriter struct {
	http.ResponseWriter
	store    *drops.Store
	id       string
	index    int
	written  int64
	reported int64
}

func (w *oldProgressWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 {
		w.written += int64(n)
		if w.written-w.reported >= dropProgressStep {
			w.reported = w.written
			w.store.RecordSent(w.id, w.index, w.written)
		}
	}
	return n, err
}

func BenchmarkDropProgressOld(b *testing.B) { benchDropProgress(b, true) }
func BenchmarkDropProgressNew(b *testing.B) { benchDropProgress(b, false) }

func benchDropProgress(b *testing.B, oldPath bool) {
	const size = 64 << 20
	dir := b.TempDir()
	path := filepath.Join(dir, "movie.mp4")
	writeBenchPayload(b, path, size)

	store := drops.New(time.Hour)
	store.Add("progress-bench", []drops.File{{
		ID: "movie.mp4", Name: "movie.mp4", Path: path, Size: size, Type: "video/mp4",
	}})

	b.SetBytes(size)
	b.ResetTimer()
	totalWrites := 0
	for i := 0; i < b.N; i++ {
		handle, err := os.Open(path)
		if err != nil {
			b.Fatal(err)
		}
		sink := &benchResponseWriter{}
		sink.Header().Set("Content-Type", "video/mp4")
		var writer http.ResponseWriter
		if oldPath {
			writer = &oldProgressWriter{ResponseWriter: sink, store: store, id: "progress-bench", index: 0}
		} else {
			writer = &dropWriteCounter{ResponseWriter: sink, store: store, id: "progress-bench", index: 0}
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		http.ServeContent(writer, req, "movie.mp4", time.Time{}, handle)
		handle.Close()
		if sink.bytes != size {
			b.Fatalf("served %d bytes, want %d", sink.bytes, size)
		}
		totalWrites += sink.writes
	}
	b.StopTimer()
	b.ReportMetric(float64(totalWrites)/float64(b.N), "writes/op")
}
