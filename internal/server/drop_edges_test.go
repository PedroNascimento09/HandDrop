package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/drops"
)

// postDrop posts one file through the tray's own route and returns the answer
// unchanged, so a caller can assert a refusal as well as a success.
func postDrop(t *testing.T, h *harness, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return h.local("POST", "/api/drop", body.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
}

// newTestDrop posts one file and returns the id the window would have drawn a
// QR for.
func newTestDrop(t *testing.T, h *harness, name string, data []byte) string {
	t.Helper()

	rec := postDrop(t, h, name, data)
	if rec.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ID == "" {
		t.Fatal("the drop reply carried no id")
	}
	return reply.ID
}

// Discarding every photo used to leave a live batch whose first file did not
// exist, and /photo indexed it anyway. The page can still make that request
// (a reload does), so it must answer, not panic.
func TestEmptyDropPhotoRoutesAnswerGone(t *testing.T) {
	h := newHarness(t)
	id := newTestDrop(t, h, "a.png", pngBytes)

	rec := h.local("POST", "/d/"+id+"/discard", []byte(`{"index":0}`), map[string]string{
		"Content-Type": "application/json",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("discard: %d %s", rec.Code, rec.Body.String())
	}

	for _, target := range []string{"/d/" + id + "/photo", "/d/" + id + "/photo?i=0", "/d/" + id + "/zip"} {
		rec := h.request("GET", target, nil, nil)
		if rec.Code != http.StatusGone {
			t.Errorf("%s on an empty batch answered %d; want 410", target, rec.Code)
		}
	}

	// The state route still describes the empty batch, because the page uses
	// it to show "Nothing left to save" instead of an error.
	rec = h.request("GET", "/d/"+id+"/state", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("state on an empty batch: %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Count int `json:"count"`
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Count != 0 || len(state.Files) != 0 {
		t.Fatalf("empty batch reported count=%d files=%d", state.Count, len(state.Files))
	}
}

// The page loads its ZIP writer from a second script, so a missing route or a
// wrong content type would leave the phone without an archive at all.
func TestDropPageServesTheZipWriter(t *testing.T) {
	h := newHarness(t)
	id := newTestDrop(t, h, "a.png", pngBytes)

	page := h.request("GET", "/d/"+id, nil, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("drop page: %d", page.Code)
	}
	for _, asset := range []string{"/dropzip.js", "/drop.js"} {
		if !strings.Contains(page.Body.String(), asset) {
			t.Errorf("the drop page does not load %s", asset)
		}
	}

	script := h.request("GET", "/dropzip.js", nil, nil)
	if script.Code != http.StatusOK {
		t.Fatalf("dropzip.js: %d %s", script.Code, script.Body.String())
	}
	if contentType := script.Header().Get("Content-Type"); !strings.Contains(contentType, "javascript") {
		t.Errorf("dropzip.js is served as %q", contentType)
	}
	if !strings.Contains(script.Body.String(), "HandDropZip") {
		t.Error("dropzip.js does not publish the HandDropZip global the page reads")
	}
}

// The archive of a batch is the one Android will open. A HEIC entry is
// unreadable there, so the ZIP must carry the same full-resolution JPEG the
// single-photo path serves.
func TestDropZipCarriesJPEGForHEIC(t *testing.T) {
	h := newHarnessWith(t, fakeConverter{}, 30*24*time.Hour)

	dir := filepath.Join(h.server.tempDir, "drops", "heicbatch")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(dir, "IMG_0001.heic")
	if err := os.WriteFile(original, heicBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	h.server.drops.Add("heicbatch", []drops.File{{
		ID: "IMG_0001.heic", Name: "IMG_0001.heic", Path: original,
		Type: "image/heic", Size: int64(len(heicBytes)),
	}})

	rec := h.request("GET", "/d/heicbatch/zip", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("zip: %d %s", rec.Code, rec.Body.String())
	}

	archive, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("the answer is not a zip: %v", err)
	}
	if len(archive.File) != 1 {
		t.Fatalf("archive has %d entries; want 1", len(archive.File))
	}
	if name := archive.File[0].Name; name != "IMG_0001.jpg" {
		t.Fatalf("archive entry %q; want IMG_0001.jpg", name)
	}

	entry, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	body, err := io.ReadAll(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, jpegBytes) {
		t.Fatal("the archive entry is not the converted JPEG")
	}
}
