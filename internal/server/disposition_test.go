package server

import (
	"mime"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The name a phone sees when it saves a photo comes from this header. A raw
// UTF-8 value is not a valid header value, so a name like "foto-çã.jpg" used
// to arrive as "foto-Ã§Ã£.jpg" or as nothing at all.
func TestServeInlineSendsANameTheBrowserCanDecode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, []byte{0xff, 0xd8, 0xff, 0xe0}, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{
		"photo.jpg",
		"foto com espaço.jpg",
		"foto-çã-õ.jpg",
		"foto (1).jpg",
	} {
		rec := httptest.NewRecorder()
		serveInline(rec, httptest.NewRequest("GET", "/received/abc", nil), path, name, "image/jpeg")

		raw := rec.Header().Get("Content-Disposition")
		if raw == "" {
			t.Fatalf("%q: no Content-Disposition header", name)
		}
		if strings.ContainsAny(raw, "\r\n") {
			t.Fatalf("%q: header carries a line break: %q", name, raw)
		}

		disposition, params, err := mime.ParseMediaType(raw)
		if err != nil {
			t.Fatalf("%q: %q is not a valid Content-Disposition: %v", name, raw, err)
		}
		if disposition != "inline" {
			t.Errorf("%q: disposition is %q, want inline for an image", name, disposition)
		}
		if params["filename"] != name {
			t.Errorf("%q: header decodes to %q", name, params["filename"])
		}
	}
}

// A document the browser must not render keeps its attachment disposition,
// with the same decodable name.
func TestServeInlineKeepsTheAttachmentDisposition(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	serveInline(rec, httptest.NewRequest("GET", "/received/abc", nil), path, "notas-çã.pdf", "application/pdf")

	disposition, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatal(err)
	}
	if disposition != "attachment" {
		t.Errorf("disposition is %q, want attachment for a PDF", disposition)
	}
	if params["filename"] != "notas-çã.pdf" {
		t.Errorf("header decodes to %q", params["filename"])
	}
}
