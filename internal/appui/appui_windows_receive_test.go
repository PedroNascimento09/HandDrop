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

func TestReceiveReadyCardReservesOnlyRealTiles(t *testing.T) {
	w := proofWindow(paneReceive, true)
	w.receive = &request{
		id:     "receive-test",
		folder: `C:\Photos`,
		files: []receiveFile{
			{Name: "IMG_4821.JPG", Size: 3412000, Type: "image/jpeg"},
		},
	}
	frame := proofFrame(t, w, 1000, 680, 1)

	emptyTiles := 0
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
		if draw.text == "PHOTO" {
			emptyTiles++
		}
	}
	if emptyTiles != 1 {
		t.Fatalf("a one-photo batch drew %d placeholder tiles, want 1", emptyTiles)
	}
	for _, want := range []string{"SAVE TO", `C:\Photos`, "Save here"} {
		if !seen[want] {
			t.Fatalf("the ready card never drew %q", want)
		}
	}
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	for _, want := range []string{"receive:save", "receive:folder"} {
		if !ids[want] {
			t.Fatalf("the ready card is missing %q", want)
		}
	}
}

func TestReceiveSavedReceiptShowsFolderAndClose(t *testing.T) {
	w := proofWindow(paneReceive, true)
	w.receive = nil
	w.receiveReceipt = &receiveReceipt{Folder: `C:\Photos`, Saved: 1, Seq: 1}
	frame := proofFrame(t, w, 1000, 680, 1)

	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	for _, want := range []string{"SAVED", "Saved to your PC", "1 photo saved", `C:\Photos`} {
		if !seen[want] {
			t.Fatalf("the saved receipt never drew %q", want)
		}
	}
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if !ids["receive:receipt-close"] {
		t.Fatal("the saved receipt has no close control")
	}
}

// TestReceiptCloseReturnsToTheReceiveMenu: X is the immediate version of the
// three-second dismiss; it must not leave a half-open receipt behind.
func TestReceiptCloseReturnsToTheReceiveMenu(t *testing.T) {
	w := proofWindow(paneReceive, true)
	w.receive = nil
	w.receiveReceipt = &receiveReceipt{Folder: `C:\Photos`, Saved: 1, Seq: 2}
	w.receiveReceiptSeq = 2
	w.run("receive:receipt-close")
	if w.receiveReceipt != nil {
		t.Fatal("X left the receipt open")
	}
	frame := proofFrame(t, w, 1000, 680, 1)
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	if !seen["Generate a code"] {
		t.Fatal("closing the receipt did not return to the Receive menu")
	}
}

// TestAnOldReceiptTimerCannotCloseTheNewReceipt: after a second save, the
// first three-second timer may still fire; it must not erase the new receipt.
func TestAnOldReceiptTimerCannotCloseTheNewReceipt(t *testing.T) {
	w := proofWindow(paneReceive, true)
	w.receive = nil
	w.receiveReceipt = &receiveReceipt{Folder: `C:\Photos`, Saved: 2, Seq: 2}
	w.receiveReceiptSeq = 2
	w.dismissReceiveReceipt(1)
	if w.receiveReceipt == nil {
		t.Fatal("a stale timer closed the current receipt")
	}
	w.dismissReceiveReceipt(2)
	if w.receiveReceipt != nil {
		t.Fatal("the matching timer did not close the receipt")
	}
}
