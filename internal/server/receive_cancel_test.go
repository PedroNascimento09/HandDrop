package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestReceiveCancelDropsThePendingBatch(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var reply struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &reply); err != nil {
		t.Fatalf("create reply is not JSON: %v", err)
	}
	if reply.ID == "" {
		t.Fatal("the receive request has no id")
	}

	// A phone had already staged a batch under this id.
	stage := h.server.stagingDir(reply.ID)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatalf("staging dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stage, "IMG_1.png"), pngBytes, 0o600); err != nil {
		t.Fatalf("staged file: %v", err)
	}

	rec := h.local(http.MethodDelete, "/api/receive/"+reply.ID, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body.String())
	}

	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatalf("the cancelled staging folder is still on disk: %v", err)
	}
	if gone := h.local(http.MethodGet, "/api/receive/"+reply.ID, nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("the cancelled batch answered %d on state, want 410", gone.Code)
	}
}

func TestReceiveCancelOfAnUnknownBatchIsQuiet(t *testing.T) {
	h := newHarness(t)

	// Closing a card twice must not fail the second close.
	rec := h.local(http.MethodDelete, "/api/receive/missing", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel of an unknown request: %d %s", rec.Code, rec.Body.String())
	}

	var reply map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	if reply["ok"] != true {
		t.Fatalf("reply = %v, want ok true", reply)
	}
}

func TestReceiveCancelIsNotReachableFromTheNetwork(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &reply); err != nil || reply.ID == "" {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}

	// localOnly must keep the cancel off every non-loopback caller.
	rec := h.request(http.MethodDelete, "/api/receive/"+reply.ID, nil, nil)
	if rec.Code < 400 {
		t.Fatalf("a network caller cancelled a batch: %d %s", rec.Code, rec.Body.String())
	}
	if state := h.local(http.MethodGet, "/api/receive/"+reply.ID, nil, nil); state.Code != http.StatusOK {
		t.Fatalf("a refused cancel still removed the batch: %d", state.Code)
	}
}
