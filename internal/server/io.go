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

// copyBufferSize is the streaming copy buffer for file bytes: large enough
// that a Wi-Fi transfer is bounded by the network, not by syscalls, small
// enough that several concurrent uploads stay cheap in memory.
const copyBufferSize = 256 << 10

func copyStream(dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, copyBufferSize)
	return io.CopyBuffer(dst, src, buf)
}

func (s *Server) saveShared(source io.Reader, original string) (session.File, error) {
	return s.saveInto(s.tempDir, source, original)
}

// saveInto writes one uploaded file into dir, never trusting the client's
// name and never letting two parts overwrite each other.
func (s *Server) saveInto(dir string, source io.Reader, original string) (session.File, error) {
	return s.saveIntoRel(dir, "", source, original)
}

// saveIntoRel is saveInto with an optional folder-relative path. The path is
// validated first and the file lands under that subfolder of dir, so a folder
// sent from another PC keeps its shape.
func (s *Server) saveIntoRel(dir, rel string, source io.Reader, original string) (session.File, error) {
	s.mu.Lock()
	s.counter++
	index := s.counter
	s.mu.Unlock()

	name := storage.SafeBase(original)
	targetDir := dir
	cleanRel := ""
	if strings.TrimSpace(rel) != "" {
		if clean, err := storage.SafeRel(rel); err == nil {
			cleanRel = clean
			targetDir = filepath.Join(dir, filepath.Dir(clean))
			if filepath.Dir(clean) == "." {
				targetDir = dir
			}
			// codeql[go/path-injection]
			if err := os.MkdirAll(targetDir, 0o700); err != nil {
				return session.File{}, err
			}
			name = storage.SafeBase(filepath.Base(clean))
		}
	}
	// codeql[go/path-injection]
	tmp, err := os.CreateTemp(targetDir, ".part-*")
	if err != nil {
		return session.File{}, err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	size, err := copyStream(tmp, source)
	if err != nil {
		cleanup()
		return session.File{}, err
	}
	if size == 0 {
		cleanup()
		return session.File{}, storage.ErrEmpty
	}
	// Staged files are temporary until the PC saves the batch; syncing every
	// part here only delays the QR and the finish of a phone send. The final
	// Save still flushes the copy that reaches the destination.
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return session.File{}, err
	}

	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	final := filepath.Join(targetDir, name)
	// codeql[go/path-injection]
	if _, err := os.Stat(final); err == nil {
		final = filepath.Join(targetDir, base+"-"+strconv.Itoa(index)+ext)
	}
	for attempt := 0; attempt < 100; attempt++ {
		// codeql[go/path-injection]
		if _, err := os.Stat(final); os.IsNotExist(err) {
			break
		}
		final = filepath.Join(targetDir, base+"-"+strconv.Itoa(index+attempt+1)+ext)
	}
	// codeql[go/path-injection]
	if _, err := os.Stat(final); err == nil {
		os.Remove(tmpName)
		return session.File{}, errors.New("could not allocate a file name")
	}
	// codeql[go/path-injection]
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
		Rel:  cleanRel,
		At:   time.Now(),
	}, nil
}

func serveInline(w http.ResponseWriter, r *http.Request, filePath, name, contentType string) {
	serveFile(w, r, filePath, name, contentType, inlineSafe(contentType))
}

// serveView opens a file in the phone's own viewer instead of downloading it.
// The allowlist is narrower than "anything the server stores": a document the
// browser can render without gaining a page on this origin, and nothing else.
func serveView(w http.ResponseWriter, r *http.Request, filePath, name, contentType string) {
	serveFile(w, r, filePath, name, contentType, viewSafe(contentType))
}

func serveFile(w http.ResponseWriter, r *http.Request, filePath, name, contentType string, inline bool) {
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
	// A browser must never second-guess the type this server chose: an
	// uploaded .txt containing markup stays a download, not a page.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	disposition := "inline"
	if !inline {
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

// Only media the browser can display safely stays inline. PDFs, archives,
// documents and unknown bytes are downloads; this prevents an uploaded file
// from becoming an active same-origin page.
//
// The image family is listed one by one on purpose: `image/svg+xml` is an
// image to a MIME parser and a script host to a browser, so it must travel as
// an attachment like any other document.
func inlineSafe(contentType string) bool {
	base := baseType(contentType)
	switch base {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/avif",
		"image/heic", "image/heif", "image/bmp", "image/tiff":
		return true
	}
	return strings.HasPrefix(base, "video/") || strings.HasPrefix(base, "audio/")
}

// viewSafe adds the documents a phone viewer renders on its own. PDF and plain
// text are shown; HTML, SVG and everything executable stay downloads.
func viewSafe(contentType string) bool {
	base := baseType(contentType)
	switch base {
	case "application/pdf", "text/plain", "text/csv", "text/markdown":
		return true
	}
	return inlineSafe(base)
}

func baseType(contentType string) string {
	if index := strings.IndexByte(contentType, ';'); index >= 0 {
		return strings.TrimSpace(contentType[:index])
	}
	return contentType
}
