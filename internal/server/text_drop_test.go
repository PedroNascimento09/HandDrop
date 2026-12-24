package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Send pane's text door turns one note into an ordinary drop: a .txt file
// on disk, the same QR, the same phone page and the same open-drop state.
func TestDropTextBecomesATextDropOnDisk(t *testing.T) {
	h := newHarness(t)
	body, _ := json.Marshal(map[string]any{"text": "https://example.com/x?a=1\r\nsecond line"})
	rec := h.local(http.MethodPost, "/api/drop/text", body, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("drop text: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		Name  string `json:"name"`
		Type  string `json:"type"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("drop text json: %v", err)
	}
	if !created.OK || created.ID == "" || created.Count != 1 {
		t.Fatalf("created = %+v", created)
	}
	if !strings.HasPrefix(created.Name, "note-") || !strings.HasSuffix(created.Name, ".txt") {
		t.Fatalf("note name = %q, want note-*.txt", created.Name)
	}
	if created.Type != "text/plain; charset=utf-8" {
		t.Fatalf("note type = %q", created.Type)
	}

	onDisk := filepath.Join(h.server.tempDir, "drops", created.ID, created.Name)
	raw, err := os.ReadFile(onDisk)
	if err != nil {
		t.Fatalf("note file: %v", err)
	}
	if string(raw) != "https://example.com/x?a=1\nsecond line" {
		t.Fatalf("note on disk = %q", string(raw))
	}

	// The phone page sees one text document, and /api/state adopts the drop
	// exactly like a batch chosen from the window or the tray.
	state := h.request(http.MethodGet, "/d/"+created.ID+"/state", nil, nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), created.Name) ||
		!strings.Contains(state.Body.String(), "text/plain") {
		t.Fatalf("phone state: %d %s", state.Code, state.Body.String())
	}
	window := h.local(http.MethodGet, "/api/state", nil, nil)
	if !strings.Contains(window.Body.String(), `"id":"`+created.ID+`"`) {
		t.Fatalf("window state did not adopt the note drop: %s", window.Body.String())
	}

	// Discarding the code cleans the note file up with the drop.
	if del := h.local(http.MethodDelete, "/api/drop/"+created.ID, nil, nil); del.Code != http.StatusOK {
		t.Fatalf("delete drop: %d", del.Code)
	}
	if _, err := os.Stat(onDisk); !os.IsNotExist(err) {
		t.Fatalf("note file survived the drop discard: %v", err)
	}
}

func TestDropTextRefusesEmptyAndHugeNotes(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name, text, wantErr string
	}{
		{"empty", " \n\t ", "Write a note or paste a link first."},
		{"huge", strings.Repeat("a", maxNoteRunes+1), "The note is too long."},
	}
	for _, tc := range cases {
		body, _ := json.Marshal(map[string]any{"text": tc.text})
		rec := h.local(http.MethodPost, "/api/drop/text", body, jsonHeader())
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantErr) {
			t.Fatalf("%s: %d %s, want 400 with %q", tc.name, rec.Code, rec.Body.String(), tc.wantErr)
		}
	}
}
