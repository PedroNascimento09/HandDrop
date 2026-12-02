package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/drops"
)

func TestDropZipRoundTripAndRange(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	first := []byte("first-photo-bytes")
	second := []byte("second-photo-bytes")
	if err := os.WriteFile(filepath.Join(dir, "one.jpg"), first, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.jpg"), second, 0o644); err != nil {
		t.Fatal(err)
	}

	id := "zip-test"
	h.server.drops.Add(id, []drops.File{
		{ID: "one.jpg", Name: "one.jpg", Path: filepath.Join(dir, "one.jpg"), Size: int64(len(first)), Type: "image/jpeg"},
		{ID: "two.jpg", Name: "two.jpg", Path: filepath.Join(dir, "two.jpg"), Size: int64(len(second)), Type: "image/jpeg"},
	})

	rec := h.local(http.MethodGet, "/d/"+id+"/zip", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content type = %q", got)
	}

	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if len(reader.File) != 2 {
		t.Fatalf("zip has %d files", len(reader.File))
	}
	want := map[string]string{"one.jpg": string(first), "two.jpg": string(second)}
	for _, entry := range reader.File {
		body, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want[entry.Name] {
			t.Fatalf("%s = %q, want %q", entry.Name, data, want[entry.Name])
		}
	}

	rangeRec := h.local(http.MethodGet, "/d/"+id+"/zip", nil, map[string]string{"Range": "bytes=0-9"})
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d", rangeRec.Code)
	}
	if got := rangeRec.Header().Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-9/") {
		t.Fatalf("content-range = %q", got)
	}
	if rangeRec.Body.Len() != 10 {
		t.Fatalf("range body = %d bytes", rangeRec.Body.Len())
	}
}

func TestDropIsOneScreenshotWithItsOwnLink(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, "print do ecrã.png", pngBytes)
	rec := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", rec.Code, rec.Body.String())
	}

	var created map[string]any
	json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatal("drop has no id")
	}
	if created["count"] != float64(1) {
		t.Fatalf("unexpected count: %v", created["count"])
	}
	link, _ := created["url"].(string)
	if !strings.HasSuffix(link, "/d/"+id) {
		t.Fatalf("drop url must carry its own token, got %q", link)
	}

	page := h.request(http.MethodGet, "/d/"+id, nil, nil)
	// The save label is computed per device at runtime; the page must carry
	// the control and the hand-off title, not a hard-coded native-share label.
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="save"`) ||
		!strings.Contains(page.Body.String(), "HandDrop — Save photos") {
		t.Fatalf("drop page missing: %d", page.Code)
	}

	state := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	if !strings.Contains(state.Body.String(), "print-do-ecr.png") || !strings.Contains(state.Body.String(), "\"count\":1") {
		t.Fatalf("state does not name the photo: %s", state.Body.String())
	}

	photo := h.request(http.MethodGet, "/d/"+id+"/photo", nil, nil)
	if photo.Code != http.StatusOK || !bytes.Equal(photo.Body.Bytes(), pngBytes) {
		t.Fatalf("photo download: %d (%d bytes)", photo.Code, photo.Body.Len())
	}

	claim := h.request(http.MethodPost, "/d/"+id+"/claim", nil, nil)
	if claim.Code != http.StatusOK {
		t.Fatalf("claim: %d", claim.Code)
	}

	// A second screenshot must not be reachable through the first link.
	other, _ := multipartPhoto(t, "outra.png", pngBytes)
	second := h.local(http.MethodPost, "/api/drop", other, map[string]string{"Content-Type": contentType})
	var secondBody map[string]any
	json.Unmarshal(second.Body.Bytes(), &secondBody)
	if secondBody["id"] == id {
		t.Fatal("two screenshots shared a link")
	}

	discard := h.request(http.MethodPost, "/d/"+id+"/discard", nil, nil)
	if discard.Code != http.StatusOK {
		t.Fatalf("discard: %d", discard.Code)
	}
	if gone := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("discarded link still answers: %d", gone.Code)
	}
	if gone := h.request(http.MethodGet, "/d/"+id+"/photo", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("discarded photo still answers: %d", gone.Code)
	}
}

// The phone discards the photo on screen, not the whole transfer: the rest of
// the batch must stay listed and downloadable, and discarding the last photo
// ends the batch instead of returning a 500 from an empty file list.

func TestDropCreationIsLoopbackOnly(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, "print.png", pngBytes)
	rec := h.request(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote clients must not create drops: %d", rec.Code)
	}
}

func TestDropCarriesWholeSelectionAndServesEachPhoto(t *testing.T) {
	h := newHarness(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for _, name := range []string{"primeira.png", "segunda.png"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write(pngBytes)
	}
	writer.Close()

	created := h.local(http.MethodPost, "/api/drop", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create multi drop: %d %s", created.Code, created.Body.String())
	}

	var body struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		QR    string `json:"qr"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatalf("drop response: %v", err)
	}
	if body.ID == "" || body.Count != 2 {
		t.Fatalf("expected one link for two photos, got %+v", body)
	}
	if body.QR != "/d/"+body.ID+"/qr.png" {
		t.Fatalf("drop qr path: %q", body.QR)
	}

	state := h.request(http.MethodGet, "/d/"+body.ID+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	var detail struct {
		Files []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"files"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &detail); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if len(detail.Files) != 2 || detail.Files[0].Name != "primeira.png" || detail.Files[1].Name != "segunda.png" {
		t.Fatalf("the phone needs both photos: %+v", detail.Files)
	}

	for index := range detail.Files {
		rec := h.request(http.MethodGet, fmt.Sprintf("/d/%s/photo?i=%d", body.ID, index), nil, nil)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("photo %d: %d (%d bytes)", index, rec.Code, rec.Body.Len())
		}
	}

	bad := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=9", nil, nil)
	if bad.Code != http.StatusNotFound {
		t.Fatalf("unknown photo must be 404, got %d", bad.Code)
	}

	qr := h.request(http.MethodGet, body.QR, nil, nil)
	if qr.Code != http.StatusOK || qr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("drop qr: %d %q", qr.Code, qr.Header().Get("Content-Type"))
	}
}

func TestDropAssetsAreServed(t *testing.T) {
	h := newHarness(t)

	for path, wantType := range map[string]string{
		"/drop.css": "text/css; charset=utf-8",
		"/drop.js":  "text/javascript; charset=utf-8",
	} {
		rec := h.request(http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if rec.Header().Get("Content-Type") != wantType {
			t.Fatalf("%s content type: %q", path, rec.Header().Get("Content-Type"))
		}
	}
}

// The PC card must not guess the handshake from a timer. Its status follows
// the same code the phone used, from waiting to connected to the save handoff.

func TestDropConnectionPhaseFollowsTheHandshake(t *testing.T) {
	h := newHarness(t)
	form, contentType := multipartPhoto(t, "phase.png", pngBytes)
	created := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if created.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", created.Code, created.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil || body.ID == "" {
		t.Fatalf("drop id: %v %s", err, created.Body.String())
	}

	phase := func() (string, string) {
		rec := h.local(http.MethodGet, "/api/drop/"+body.ID+"/status", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("drop status: %d %s", rec.Code, rec.Body.String())
		}
		var status struct {
			Connection struct {
				Phase     string `json:"phase"`
				Transport string `json:"transport"`
			} `json:"connection"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("drop status json: %v", err)
		}
		return status.Connection.Phase, status.Connection.Transport
	}

	if got, transport := phase(); got != "waiting" || transport != "" {
		t.Fatalf("fresh drop = %q / %q, want waiting without a transport", got, transport)
	}
	if scanned := h.request(http.MethodPost, "/d/"+body.ID+"/scan", nil, nil); scanned.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", scanned.Code, scanned.Body.String())
	}
	if got, transport := phase(); got != "connected" || transport != "local" {
		t.Fatalf("scanned drop = %q / %q, want connected over local", got, transport)
	}
	if claimed := h.request(http.MethodPost, "/d/"+body.ID+"/claim", nil, nil); claimed.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", claimed.Code, claimed.Body.String())
	}
	if got, transport := phase(); got != "handoff" || transport != "local" {
		t.Fatalf("claimed drop = %q / %q, want handoff over local", got, transport)
	}
	if delivered := h.request(http.MethodPost, "/d/"+body.ID+"/done", nil, nil); delivered.Code != http.StatusOK {
		t.Fatalf("done: %d %s", delivered.Code, delivered.Body.String())
	}
	if got, transport := phase(); got != "done" || transport != "local" {
		t.Fatalf("delivered drop = %q / %q, want done over local", got, transport)
	}
}

func TestDropHEICSavesOriginalAndPreviewsJPEG(t *testing.T) {
	h := newHarnessWith(t, fakeConverter{}, 30*24*time.Hour)
	form, contentType := multipartPhoto(t, "IMG_7777.heic", heicBytes)
	created := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if created.Code != http.StatusOK {
		t.Fatalf("create heic drop: %d %s", created.Code, created.Body.String())
	}
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("drop id missing")
	}

	state := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("drop state: %d", state.Code)
	}
	if !strings.Contains(state.Body.String(), "IMG_7777.heic") || !strings.Contains(state.Body.String(), "preview") || !strings.Contains(state.Body.String(), "jpeg") {
		t.Fatalf("state did not expose the original, its jpeg and its preview: %s", state.Body.String())
	}

	original := h.request(http.MethodGet, "/d/"+id+"/photo?i=0", nil, nil)
	if original.Code != http.StatusOK || !bytes.Equal(original.Body.Bytes(), heicBytes) {
		t.Fatal("the drop download is not the untouched original")
	}
	preview := h.request(http.MethodGet, "/d/"+id+"/photo?i=0&preview=1", nil, nil)
	if preview.Code != http.StatusOK || preview.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("preview: %d %s", preview.Code, preview.Header().Get("Content-Type"))
	}
	if !bytes.Equal(preview.Body.Bytes(), jpegBytes) {
		t.Fatal("preview is not the generated jpeg")
	}
	full := h.request(http.MethodGet, "/d/"+id+"/photo?i=0&jpeg=1", nil, nil)
	if full.Code != http.StatusOK || full.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("full jpeg: %d %s", full.Code, full.Header().Get("Content-Type"))
	}
	if !bytes.Equal(full.Body.Bytes(), jpegBytes) {
		t.Fatal("full jpeg is not the converted original")
	}
}
