package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// inlineSafe decides whether a file is painted by the browser or downloaded.
// It is the last line of defence for a server that now accepts every file type.
func TestInlineSafeAllowsMediaOnly(t *testing.T) {
	allowed := []string{
		"image/jpeg", "image/png", "image/gif", "image/webp", "image/avif",
		"image/heic", "image/heif", "image/bmp", "image/tiff",
		"video/mp4", "video/quicktime", "video/webm", "video/x-matroska",
		"audio/mpeg", "audio/mp4", "audio/ogg", "audio/wav",
		"video/mp4; codecs=avc1",
	}
	for _, contentType := range allowed {
		if !inlineSafe(contentType) {
			t.Fatalf("inlineSafe(%q) = false, want true", contentType)
		}
	}

	blocked := []string{
		"image/svg+xml", "image/svg+xml; charset=utf-8",
		"text/html", "text/plain", "text/csv", "application/json",
		"application/pdf", "application/zip", "application/octet-stream",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	}
	for _, contentType := range blocked {
		if inlineSafe(contentType) {
			t.Fatalf("inlineSafe(%q) = true, want false", contentType)
		}
	}
}

// "Open on this phone" reads a document in the browser instead of downloading
// it, but the allowlist must not turn the drop page into a host for a page.
func TestDropViewOpensDocumentsButNeverActivePages(t *testing.T) {
	h := newHarness(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	pdf := []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")
	part, err := writer.CreateFormFile("file", "report.pdf")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	part.Write(pdf)
	page, err := writer.CreateFormFile("file", "page.html")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	page.Write([]byte("<html><script>alert(1)</script></html>"))
	writer.Close()

	created := h.local(http.MethodPost, "/api/drop", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", created.Code, created.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	json.Unmarshal(created.Body.Bytes(), &body)
	if body.ID == "" {
		t.Fatal("drop id missing")
	}

	view := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=0&view=1", nil, nil)
	if view.Code != http.StatusOK {
		t.Fatalf("view pdf: %d", view.Code)
	}
	if got := view.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "inline") {
		t.Fatalf("pdf view disposition = %q, want inline", got)
	}
	if got := view.Header().Get("Content-Type"); got != "application/pdf" {
		t.Fatalf("pdf view type = %q", got)
	}
	if got := view.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("pdf view nosniff = %q", got)
	}

	// The same file without view=1 is still a download.
	download := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=0", nil, nil)
	if got := download.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
		t.Fatalf("plain pdf disposition = %q, want attachment", got)
	}

	active := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=1&view=1", nil, nil)
	if got := active.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
		t.Fatalf("html view disposition = %q, want attachment", got)
	}
	if got := active.Header().Get("Content-Type"); strings.Contains(got, "html") {
		t.Fatalf("html view type = %q", got)
	}
}
