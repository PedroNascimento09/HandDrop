package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/applog"
)

// stubOpen replaces the launcher with one that records the target, so no
// Explorer window opens on the machine running the tests.
func stubOpen(t *testing.T, failure error) *[]string {
	t.Helper()

	var opened []string
	original := openTarget
	openTarget = func(target string) error {
		opened = append(opened, target)
		return failure
	}
	t.Cleanup(func() { openTarget = original })
	return &opened
}

func TestOpenFolderOpensTheReceiveFolder(t *testing.T) {
	h := newHarness(t)
	opened := stubOpen(t, nil)
	receive := h.server.receiveFolder()
	if err := os.MkdirAll(receive, 0o700); err != nil {
		t.Fatalf("create receive folder: %v", err)
	}

	rec := h.local(http.MethodPost, "/api/received/open", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("open folder: %d %s", rec.Code, rec.Body.String())
	}
	if len(*opened) != 1 {
		t.Fatalf("the launcher ran %d times, want 1", len(*opened))
	}
	if got, want := (*opened)[0], receive; got != want {
		t.Fatalf("opened %q, want the receive folder %q", got, want)
	}
}

func TestOpenFolderFallsBackToTheNearestExistingFolderAndReportsFailure(t *testing.T) {
	h := newHarness(t)
	opened := stubOpen(t, errors.New("no shell"))

	// A remembered folder that no longer exists must not be handed to the
	// shell, and the missing default folder must not be created just to open
	// it; the nearest folder that exists is the honest fallback.
	h.server.cfgMu.Lock()
	h.server.cfg.ReceiveFolder = filepath.Join(os.TempDir(), "handdrop-missing-folder")
	h.server.cfgMu.Unlock()

	rec := h.local(http.MethodPost, "/api/received/open", nil, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a failed launch answered %d, want 500", rec.Code)
	}
	if len(*opened) != 1 {
		t.Fatalf("the launcher ran %d times, want 1", len(*opened))
	}
	want := filepath.Dir(h.server.store.Root())
	if got := (*opened)[0]; got != want {
		t.Fatalf("opened %q, want the nearest existing folder %q", got, want)
	}
	if _, err := os.Stat(h.server.store.Root()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opening the folder created the default folder: %v", err)
	}
}

func TestOpenLogAnswersForTheLogPathOrRefusesWhenThereIsNone(t *testing.T) {
	h := newHarness(t)
	opened := stubOpen(t, nil)

	rec := h.local(http.MethodPost, "/api/logs/open", nil, nil)
	if applog.Path() == "" {
		// Logging was never initialised in this test process, so the route
		// must say so instead of opening an empty path.
		if rec.Code != http.StatusNotFound {
			t.Fatalf("with no log path the route answered %d, want 404", rec.Code)
		}
		if len(*opened) != 0 {
			t.Fatalf("the launcher ran with no log path: %v", *opened)
		}
		return
	}

	if rec.Code != http.StatusOK {
		t.Fatalf("open log: %d %s", rec.Code, rec.Body.String())
	}
	if len(*opened) != 1 {
		t.Fatalf("the launcher ran %d times, want 1", len(*opened))
	}
	if target := (*opened)[0]; target == "" {
		t.Fatal("the launcher got an empty target")
	}
}
