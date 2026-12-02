package server

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/inbox"
)

// stagedRequest creates a finished receive request holding one file on disk,
// which is the state the preview route exists for.
func stagedRequest(t *testing.T, h *harness, path string) string {
	t.Helper()

	request, ok := h.server.inbox.Add()
	if !ok {
		t.Fatal("inbox refused a new request")
	}
	if _, ok := h.server.inbox.BeginExpected(request.ID, 1); !ok {
		t.Fatal("begin failed")
	}
	files := []inbox.File{{
		Name: filepath.Base(path), Size: int64(len(pngBytes)), Type: "image/png", Path: path,
	}}
	if _, ok := h.server.inbox.Finish(request.ID, files, 1); !ok {
		t.Fatal("finish failed")
	}
	return request.ID
}

func TestReceivePreviewServesTheStagedOriginal(t *testing.T) {
	h := newHarness(t)
	dir := harnessDir(t)
	path := filepath.Join(dir, "IMG_1.png")
	if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
		t.Fatalf("write the staged file: %v", err)
	}
	id := stagedRequest(t, h, path)

	rec := h.local(http.MethodGet, "/api/receive/"+id+"/preview?i=0", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/png") {
		t.Fatalf("Content-Type = %q, want image/png", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), pngBytes) {
		t.Fatal("the preview route changed the original bytes")
	}
}

func TestReceivePreviewRejectsBadIndexes(t *testing.T) {
	h := newHarness(t)
	dir := harnessDir(t)
	path := filepath.Join(dir, "IMG_1.png")
	if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
		t.Fatalf("write the staged file: %v", err)
	}
	id := stagedRequest(t, h, path)

	// An index the batch does not have, and one that is not a number, must
	// both answer 404 instead of panicking on a slice bound.
	for _, target := range []string{
		"/api/receive/" + id + "/preview?i=9",
		"/api/receive/" + id + "/preview?i=-1",
		"/api/receive/" + id + "/preview?i=abc",
		"/api/receive/" + id + "/preview",
	} {
		rec := h.local(http.MethodGet, target, nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s answered %d, want 404", target, rec.Code)
		}
	}

	// A thumbnail needs a decodable image; this batch holds bytes that are
	// not a real PNG, so the honest answer is "no preview", not a fake one.
	rec := h.local(http.MethodGet, "/api/receive/"+id+"/preview?i=0&thumb=1", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("thumb of an undecodable file: %d %s", rec.Code, rec.Body.String())
	}
}

func TestReceivePreviewNeedsAFinishedBatch(t *testing.T) {
	h := newHarness(t)
	request, ok := h.server.inbox.Add()
	if !ok {
		t.Fatal("inbox refused a new request")
	}

	// A code the phone has not used yet has nothing to preview, and the
	// route must not leak the fact that the id exists.
	rec := h.local(http.MethodGet, "/api/receive/"+request.ID+"/preview?i=0", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("preview before an upload: %d %s", rec.Code, rec.Body.String())
	}
}

func TestReceivePreviewOfAFileWithoutABackingPathIsNotFound(t *testing.T) {
	h := newHarness(t)
	request, ok := h.server.inbox.Add()
	if !ok {
		t.Fatal("inbox refused a new request")
	}
	if _, ok := h.server.inbox.BeginExpected(request.ID, 1); !ok {
		t.Fatal("begin failed")
	}
	// A row may exist without bytes once the phone's staging is gone.
	if _, ok := h.server.inbox.Finish(request.ID, []inbox.File{{Name: "gone.png"}}, 1); !ok {
		t.Fatal("finish failed")
	}

	rec := h.local(http.MethodGet, "/api/receive/"+request.ID+"/preview?i=0", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("preview without a path: %d %s", rec.Code, rec.Body.String())
	}
}
