package server

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

func TestDropDeleteRemovesTheBatchAndItsFiles(t *testing.T) {
	h := newHarness(t)
	id := newTestDrop(t, h, "a.png", pngBytes)

	drop, ok := h.server.drops.Latest()
	if !ok {
		t.Fatal("the batch was not recorded")
	}
	if len(drop.Files) == 0 || drop.Files[0].Path == "" {
		t.Fatal("the batch has no stored file to check")
	}
	path := drop.Files[0].Path
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the stored file is missing before the delete: %v", err)
	}

	rec := h.local("DELETE", "/api/drop/"+id, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}

	if _, ok := h.server.drops.Latest(); ok {
		t.Fatal("the deleted batch is still the latest one")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the deleted batch left its file on disk: %v", err)
	}
}

func TestDropDeleteOfAnUnknownBatchIsQuiet(t *testing.T) {
	h := newHarness(t)

	// The window sends the delete even when the batch already expired, so a
	// missing id is not an error.
	rec := h.local("DELETE", "/api/drop/missing", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete of an unknown batch: %d %s", rec.Code, rec.Body.String())
	}

	var reply map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	if reply["ok"] != true {
		t.Fatalf("reply = %v, want ok true", reply)
	}
}

func TestDropDeleteIsNotReachableFromTheNetwork(t *testing.T) {
	h := newHarness(t)
	id := newTestDrop(t, h, "a.png", pngBytes)

	// localOnly must keep the delete off every non-loopback caller.
	rec := h.request("DELETE", "/api/drop/"+id, nil, nil)
	if rec.Code < 400 {
		t.Fatalf("a network caller deleted a batch: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := h.server.drops.Latest(); !ok {
		t.Fatal("a refused delete still removed the batch")
	}
}
