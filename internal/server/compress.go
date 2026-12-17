package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// minCompressBytes is where gzip stops costing more than it saves.
const minCompressBytes = 512

// withCompression gzips small text responses for clients that ask for it. It
// buffers only bodies whose Content-Type is compressible, so a 32 GiB photo or
// a ZIP is streamed straight through untouched, and the SSE endpoint keeps
// its own flushing behaviour.
func withCompression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || strings.HasSuffix(r.URL.Path, "/events") {
			next.ServeHTTP(w, r)
			return
		}
		writer := &gzipWriter{ResponseWriter: w, request: r}
		next.ServeHTTP(writer, r)
		writer.finish()
	})
}

func compressible(contentType string) bool {
	value := strings.ToLower(strings.TrimSpace(contentType))
	if strings.HasPrefix(value, "text/event-stream") {
		return false
	}
	return strings.HasPrefix(value, "text/") ||
		strings.HasPrefix(value, "application/json") ||
		strings.HasPrefix(value, "application/javascript") ||
		strings.HasPrefix(value, "application/manifest+json") ||
		strings.HasPrefix(value, "image/svg+xml")
}

type gzipWriter struct {
	http.ResponseWriter
	request *http.Request
	status  int
	buffer  bytes.Buffer
	// pass means the response is being written straight through: either its
	// type is not compressible, or the handler flushed a stream.
	pass  bool
	wrote bool
}

func (w *gzipWriter) WriteHeader(status int) {
	if w.wrote || w.pass {
		return
	}
	if !compressible(w.Header().Get("Content-Type")) {
		w.pass = true
		w.wrote = true
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
}

func (w *gzipWriter) Write(body []byte) (int, error) {
	if w.pass {
		// codeql[go/reflected-xss] body is already the handler's response, not user input echoed here.
		return w.ResponseWriter.Write(body)
	}
	if w.status == 0 && !compressible(w.Header().Get("Content-Type")) {
		w.pass = true
		// codeql[go/reflected-xss] body is already the handler's response, not user input echoed here.
		return w.ResponseWriter.Write(body)
	}
	return w.buffer.Write(body)
}

// Unwrap keeps http.ResponseController working through the wrapper.
func (w *gzipWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// ReadFrom keeps large files on the fast path. The wrapper used to hide the
// underlying ReaderFrom, so every download went through a small user-space
// copy loop even though photos and videos are never compressed here. Once
// the type is known not to be compressible, hand the body to the real writer
// (which can use the operating system's send-file path).
func (w *gzipWriter) ReadFrom(r io.Reader) (int64, error) {
	if w.pass {
		if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
			return rf.ReadFrom(r)
		}
		return io.Copy(w.ResponseWriter, r)
	}
	return io.Copy(writerOnly{w}, r)
}

// writerOnly hides ReadFrom from io.Copy, so a compressed response still
// goes through Write and the buffer.
type writerOnly struct{ io.Writer }

// Flush ends the buffering phase unchanged, then defers to the real writer.
// Without this an SSE handler would lose its stream behind a buffer.
func (w *gzipWriter) Flush() {
	if !w.pass {
		w.pass = true
		if !w.wrote {
			status := w.status
			if status == 0 {
				status = http.StatusOK
			}
			w.wrote = true
			w.ResponseWriter.WriteHeader(status)
		}
		if w.buffer.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buffer.Bytes())
			w.buffer.Reset()
		}
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *gzipWriter) finish() {
	if w.pass || w.wrote {
		return
	}
	w.wrote = true

	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	header := w.Header()
	body := w.buffer.Bytes()

	header.Add("Vary", "Accept-Encoding")
	if status == http.StatusNoContent || status == http.StatusNotModified {
		w.ResponseWriter.WriteHeader(status)
		return
	}

	if len(body) >= minCompressBytes && header.Get("Content-Encoding") == "" {
		var compressed bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
		_, _ = writer.Write(body)
		_ = writer.Close()
		header.Set("Content-Encoding", "gzip")
		header.Set("Content-Length", strconv.Itoa(compressed.Len()))
		w.ResponseWriter.WriteHeader(status)
		_, _ = w.ResponseWriter.Write(compressed.Bytes())
		return
	}

	header.Set("Content-Length", strconv.Itoa(len(body)))
	w.ResponseWriter.WriteHeader(status)
	if len(body) > 0 {
		_, _ = w.ResponseWriter.Write(body)
	}
}
