package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// serveCompressed runs one handler through the compression middleware and
// returns the recorded answer.
func serveCompressed(target, accept string, handler http.HandlerFunc) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if accept != "" {
		req.Header.Set("Accept-Encoding", accept)
	}
	rec := httptest.NewRecorder()
	withCompression(handler).ServeHTTP(rec, req)
	return rec
}

func TestCompressionLeavesClientsWithoutGzipAlone(t *testing.T) {
	body := strings.Repeat("a", 2048)

	rec := serveCompressed("/api/state", "", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	})

	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want none", got)
	}
	if got := rec.Header().Get("Vary"); got != "" {
		t.Fatalf("Vary = %q, want none without gzip", got)
	}
	if rec.Body.String() != body {
		t.Fatal("the body was not passed through unchanged")
	}
}

func TestCompressionStreamsPhotosUntouched(t *testing.T) {
	body := strings.Repeat("b", 2048)

	rec := serveCompressed("/f/abc123", "gzip", func(w http.ResponseWriter, r *http.Request) {
		// A 32 GiB photo cannot be buffered, so a photo is never compressed.
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, body)
	})

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("a photo was compressed: Content-Encoding = %q", got)
	}
	if rec.Body.String() != body {
		t.Fatal("the photo body changed")
	}
}

func TestCompressionSkipsTheEventStream(t *testing.T) {
	rec := serveCompressed("/r/abc/events", "gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "retry: 1500\n\n")
		w.(http.Flusher).Flush()
	})

	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("the event stream was compressed: %q", got)
	}
	if !rec.Flushed {
		t.Fatal("the event stream was not flushed")
	}
	if !strings.Contains(rec.Body.String(), "retry: 1500") {
		t.Fatalf("the stream body is %q", rec.Body.String())
	}
}

func TestCompressionLeavesSmallBodiesUncompressed(t *testing.T) {
	body := `{"ok":true}`

	rec := serveCompressed("/api/state", "gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	})

	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("a %d-byte body was compressed: %q", len(body), got)
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(body)) {
		t.Fatalf("Content-Length = %q, want %d", got, len(body))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", rec.Header().Get("Vary"))
	}
	if rec.Body.String() != body {
		t.Fatalf("body = %q, want %q", rec.Body.String(), body)
	}
}

func TestCompressionGzipsLargeText(t *testing.T) {
	body := strings.Repeat("the phone saved eighteen photos. ", 64)

	rec := serveCompressed("/api/files", "gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, body)
	})

	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
		t.Fatalf("Content-Length = %q, want the %d compressed bytes", got, rec.Body.Len())
	}
	reader, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("the body is not gzip: %v", err)
	}
	defer reader.Close()
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read the compressed body: %v", err)
	}
	if string(plain) != body {
		t.Fatal("the compressed body does not round-trip")
	}
}

func TestCompressionNeverCompressesTwice(t *testing.T) {
	body := strings.Repeat("c", 1024)

	rec := serveCompressed("/api/state", "gzip, br", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		// An outer proxy already encoded this answer.
		w.Header().Set("Content-Encoding", "br")
		_, _ = io.WriteString(w, body)
	})

	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding = %q, want br", got)
	}
	if rec.Body.String() != body {
		t.Fatal("an already encoded body was compressed again")
	}
}

func TestCompressionKeepsNoContentBodyless(t *testing.T) {
	rec := serveCompressed("/api/pause", "gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusNoContent)
	})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("a 204 carried a body: %q", rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", rec.Header().Get("Vary"))
	}
}

func TestCompressionEndsTheBufferOnFlush(t *testing.T) {
	rec := serveCompressed("/api/state", "gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "hello")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, " again")
	})

	if !rec.Flushed {
		t.Fatal("the flush never reached the real writer")
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("a flushed stream was compressed: %q", got)
	}
	if rec.Body.String() != "hello again" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "hello again")
	}
}

func TestCompressionPassesThroughBodiesWithoutAType(t *testing.T) {
	body := strings.Repeat("d", 2048)

	rec := serveCompressed("/api/raw", "gzip", func(w http.ResponseWriter, r *http.Request) {
		// No Content-Type: the handler let net/http sniff it, so the wrapper
		// cannot know the body is text and must not buffer it.
		_, _ = io.WriteString(w, body)
	})

	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("a body of unknown type was compressed: %q", got)
	}
	if rec.Body.String() != body {
		t.Fatal("the body of unknown type changed")
	}
}

func TestGzipWriterUnwrapsForResponseController(t *testing.T) {
	rec := httptest.NewRecorder()
	writer := &gzipWriter{ResponseWriter: rec}
	if writer.Unwrap() != http.ResponseWriter(rec) {
		t.Fatal("Unwrap does not return the real writer")
	}
}

func TestCompressibleAcceptsOnlyTextualTypes(t *testing.T) {
	cases := []struct {
		contentType string
		expect      bool
	}{
		{"text/html; charset=utf-8", true},
		{"application/json", true},
		{"  APPLICATION/JSON  ", true},
		{"application/javascript", true},
		{"application/manifest+json", true},
		{"image/svg+xml", true},
		{"text/event-stream; charset=utf-8", false},
		{"image/jpeg", false},
		{"image/png", false},
		{"application/octet-stream", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := compressible(tc.contentType); got != tc.expect {
			t.Errorf("compressible(%q) = %v, want %v", tc.contentType, got, tc.expect)
		}
	}
}
