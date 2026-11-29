//go:build windows

package appui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSaveRunsOffThePaintThreadAndShowsARealReceipt: a large copy must not
// freeze the window, and the receipt must use the server's saved counts and
// folder, not a generic "done" message.
func TestSaveRunsOffThePaintThreadAndShowsARealReceipt(t *testing.T) {
	folderSeen := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/receive/req-save/save":
			var body struct {
				Folder string `json:"folder"`
				Zip    bool   `json:"zip"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			folderSeen <- body.Folder
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "saved": 2, "count": 2, "duplicates": 0, "folder": `C:\Photos`})
		case "/api/state":
			_, _ = io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	win := proofWindow(paneReceive, false)
	win.base = server.URL
	win.fast = server.Client()
	win.receive = &request{
		id:     "req-save",
		folder: `C:\Photos`,
		files: []receiveFile{
			{Name: "one.jpg", Size: 10, Type: "image/jpeg"},
			{Name: "two.jpg", Size: 20, Type: "image/jpeg"},
		},
	}

	win.finishReceive()
	win.mu.Lock()
	busy := win.busy
	win.mu.Unlock()
	if busy == "" {
		t.Fatal("Save returned without reserving the request")
	}

	select {
	case folder := <-folderSeen:
		if folder != `C:\Photos` {
			t.Fatalf("Save sent folder %q", folder)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Save never reached the server")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		win.mu.Lock()
		receipt := win.receiveReceipt
		busy = win.busy
		active := win.receive
		win.mu.Unlock()
		if receipt != nil {
			if busy != "" {
				t.Fatalf("receipt appeared while still busy: %q", busy)
			}
			if active != nil {
				t.Fatal("the ready card survived a successful save")
			}
			if receipt.Saved != 2 || receipt.Count != 2 || receipt.Folder != `C:\Photos` {
				t.Fatalf("receipt = %+v", receipt)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no receipt after Save completed (busy=%q receive=%v)", busy, active != nil)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestStartReceiveRunsOffThePaintThread: the Generate action must paint its
// busy message immediately and fill the card when the server answers, without
// holding the UI thread during the request.
func TestStartReceiveRunsOffThePaintThread(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/receive":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "new-code", "folder": `C:\Photos`, "zip": false})
		case "/api/state":
			_, _ = io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	win := proofWindow(paneReceive, false)
	win.base = server.URL
	win.fast = server.Client()
	win.startReceive()
	win.mu.Lock()
	busy := win.busy
	win.mu.Unlock()
	if busy == "" {
		t.Fatal("Generate returned without a busy state")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		win.mu.Lock()
		request := win.receive
		busy = win.busy
		win.mu.Unlock()
		if request != nil {
			if busy != "" {
				t.Fatalf("request arrived while still busy: %q", busy)
			}
			if request.id != "new-code" || request.folder != `C:\Photos` {
				t.Fatalf("request = %+v", request)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no code after Generate (busy=%q)", busy)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestChangeFolderUpdatesTheReadyCardInPlace: Change is the destination choice
// on the card; it must not push a second picker into Save.
func TestChangeFolderUpdatesTheReadyCardInPlace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/folder" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"folder": `D:\New`})
	}))
	defer server.Close()

	win := proofWindow(paneReceive, false)
	win.base = server.URL
	win.receive = &request{id: "req-folder", folder: `C:\Old`, files: []receiveFile{{Name: "one.jpg"}}}
	win.chooseReceiveFolder()

	win.mu.Lock()
	folder := win.receive.folder
	busy := win.busy
	win.mu.Unlock()
	if folder != `D:\New` {
		t.Fatalf("ready card folder = %q", folder)
	}
	if busy != "" {
		t.Fatalf("Change left the window busy: %q", busy)
	}
}

// TestDeliverUploadsOffThePaintThread: a drag-and-drop batch reserves the busy
// state immediately, streams in the background, and opens the drop only after
// the server has it.
func TestDeliverUploadsOffThePaintThread(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.jpg")
	if err := os.WriteFile(path, []byte("not-a-real-jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/drop":
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "drop-new", "count": 1})
		case "/api/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"drop": map[string]any{
				"id": "drop-new", "count": 1, "expiresAt": time.Now().Add(time.Hour),
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	win := proofWindow(paneSend, false)
	win.base = server.URL
	win.deliver([]string{path})
	win.mu.Lock()
	busy := win.busy
	win.mu.Unlock()
	if busy == "" {
		t.Fatal("deliver did not reserve the upload")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		win.mu.Lock()
		drop := win.send
		busy = win.busy
		win.mu.Unlock()
		if drop != nil {
			if busy != "" {
				t.Fatalf("drop appeared while still uploading: %q", busy)
			}
			if drop.id != "drop-new" || drop.count != 1 {
				t.Fatalf("drop = %+v", drop)
			}
			return
		}
		if time.Now().After(deadline) {
			win.mu.Lock()
			notice := win.notice
			win.mu.Unlock()
			t.Fatalf("no drop after upload (busy=%q notice=%q)", busy, notice)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
