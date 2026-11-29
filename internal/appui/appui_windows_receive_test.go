//go:build windows

package appui

import (
	"encoding/json"
	"testing"
)

// The server has always described staged photos as objects. Decoding them as
// []string used to fail the whole response, so the Save button never appeared.
func TestReceiveStateDecodesStagedFileObjects(t *testing.T) {
	raw := `{
		"state": "pending",
		"scanned": true,
		"files": [
			{"name": "IMG_4821.HEIC", "size": 3412000, "type": "image/heic", "path": "C:\\stage\\IMG_4821.HEIC", "preview": "/api/receive/abc/preview?i=0"},
			{"name": "IMG_4822.JPG", "size": 2894000, "type": "image/jpeg", "path": "C:\\stage\\IMG_4822.JPG", "preview": "/api/receive/abc/preview?i=1"}
		]
	}`

	var state receiveState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		t.Fatalf("decode receive state: %v", err)
	}
	if state.State != "pending" || !state.Scanned {
		t.Fatalf("state = %q scanned = %v", state.State, state.Scanned)
	}
	if len(state.Files) != 2 {
		t.Fatalf("files = %d, want 2", len(state.Files))
	}
	if state.Files[0].Name != "IMG_4821.HEIC" || state.Files[1].Name != "IMG_4822.JPG" {
		t.Fatalf("unexpected names: %#v", state.Files)
	}
	if state.Files[1].Path != `C:\stage\IMG_4822.JPG` {
		t.Fatalf("path = %q", state.Files[1].Path)
	}
}
