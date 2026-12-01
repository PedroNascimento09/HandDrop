// Streaming writes, atomic naming and inline serving.

package server

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

func (s *Server) saveShared(source io.Reader, original string) (session.File, error) {
	return s.saveInto(s.tempDir, source, original)
}

// saveInto writes one uploaded file into dir, never trusting the client's
// name and never letting two parts overwrite each other.
func (s *Server) saveInto(dir string, source io.Reader, original string) (session.File, error) {
	s.mu.Lock()
	s.counter++
	index := s.counter
	s.mu.Unlock()

	name := storage.SafeBase(original)
	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return session.File{}, err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	size, err := io.Copy(tmp, source)
	if err != nil {
		cleanup()
		return session.File{}, err
	}
	if size == 0 {
		cleanup()
		return session.File{}, storage.ErrEmpty
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return session.File{}, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return session.File{}, err
	}

	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	final := filepath.Join(dir, name)
	if _, err := os.Stat(final); err == nil {
		final = filepath.Join(dir, base+"-"+strconv.Itoa(index)+ext)
	}
	for attempt := 0; attempt < 100; attempt++ {
		if _, err := os.Stat(final); os.IsNotExist(err) {
			break
		}
		final = filepath.Join(dir, base+"-"+strconv.Itoa(index+attempt+1)+ext)
	}
	if _, err := os.Stat(final); err == nil {
		os.Remove(tmpName)
		return session.File{}, errors.New("could not allocate a file name")
	}
	if err := os.Rename(tmpName, final); err != nil {
		os.Remove(tmpName)
		return session.File{}, err
	}

	return session.File{
		ID:   filepath.Base(final),
		Name: filepath.Base(final),
		Path: final,
		Size: size,
		Type: storage.ContentTypeFor(final),
		At:   time.Now(),
	}, nil
}

func serveInline(w http.ResponseWriter, r *http.Request, filePath, name, contentType string) {
	handle, err := os.Open(filePath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	defer handle.Close()

	info, err := handle.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "read failed"})
		return
	}

	w.Header().Set("Content-Type", contentType)
	disposition := "inline"
	if !inlineSafe(contentType) {
		disposition = "attachment"
	}
	// A raw non-ASCII name in a header value is not decodable: browsers either
	// drop it or mangle it. mime.FormatMediaType writes the RFC 6266
	// filename*=utf-8'' form for those, and a plain quoted name for ASCII.
	header := mime.FormatMediaType(disposition, map[string]string{"filename": name})
	if header == "" {
		header = disposition
	}
	w.Header().Set("Content-Disposition", header)
	w.Header().Set("X-Download-Options", "noopen")
	// A drop lives for five minutes and its files are immutable. Let the
	// phone reuse the preview bytes for the share sheet instead of fetching
	// the whole batch twice.
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, name, info.ModTime(), handle)
}

// Only media the browser can display safely stays inline. PDFs, archives and
// unknown bytes are downloads; this prevents an uploaded document from
// becoming an active same-origin page.
func inlineSafe(contentType string) bool {
	return strings.HasPrefix(contentType, "image/") ||
		strings.HasPrefix(contentType, "video/") ||
		strings.HasPrefix(contentType, "audio/")
}
