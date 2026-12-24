package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func walkFiles(root string) []string {
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files
}

// A linked phone can have its own folder in Settings -> Phones. Its uploads
// land there with the same duplicate check as the default folder, Reset puts
// it back on the default, a file is refused as a folder, and forgetting the
// phone drops the choice.
func TestLinkedPhoneSavesIntoItsOwnFolder(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)

	list := h.local(http.MethodGet, "/api/pairs", nil, nil)
	var pairs struct {
		Pairs []struct {
			ID string `json:"id"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &pairs); err != nil || len(pairs.Pairs) != 1 {
		t.Fatalf("pairs = %s (%v)", list.Body.String(), err)
	}
	id := pairs.Pairs[0].ID
	jsonHeader := map[string]string{"Content-Type": "application/json"}
	setFolder := func(folder string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"phone_id": id, "phone_folder": folder})
		return h.local(http.MethodPost, "/api/settings", body, jsonHeader)
	}

	own := filepath.Join(t.TempDir(), "Ana-phone")
	if rec := setFolder(own); rec.Code != http.StatusOK {
		t.Fatalf("set folder: %d %s", rec.Code, rec.Body.String())
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var snapshot struct {
		PhoneFolders map[string]string `json:"phone_folders"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if snapshot.PhoneFolders[id] != own {
		t.Fatalf("state phone_folders = %v, want %q", snapshot.PhoneFolders, own)
	}
	defaultBefore := len(walkFiles(h.server.store.Root()))

	payload := append(append([]byte{}, pngBytes...), 7)
	upload, contentType := multipartBody(t, "own-folder.png", payload)
	up := h.requestWithCookie(http.MethodPost, "/api/phone/upload", upload, map[string]string{"Content-Type": contentType}, cookie)
	if up.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", up.Code, up.Body.String())
	}
	ownFiles := walkFiles(own)
	if len(ownFiles) != 1 || !strings.EqualFold(filepath.Ext(ownFiles[0]), ".png") {
		t.Fatalf("the upload did not land in the phone's folder %s: %v", own, ownFiles)
	}
	if got := len(walkFiles(h.server.store.Root())); got != defaultBefore {
		t.Fatalf("the upload also touched the default folder: %d files, want %d", got, defaultBefore)
	}

	// The same bytes again are still a duplicate, even in the phone's folder.
	dup, dupType := multipartBody(t, "own-folder.png", payload)
	again := h.requestWithCookie(http.MethodPost, "/api/phone/upload", dup, map[string]string{"Content-Type": dupType}, cookie)
	var reply struct {
		Count   int `json:"count"`
		Already int `json:"already"`
	}
	_ = json.Unmarshal(again.Body.Bytes(), &reply)
	if again.Code != http.StatusOK || reply.Already != 1 || reply.Count != 0 {
		t.Fatalf("duplicate upload = %d %s", again.Code, again.Body.String())
	}
	if got := len(walkFiles(own)); got != 1 {
		t.Fatalf("the duplicate wrote a second file: %d files in %s", got, own)
	}

	// Reset puts the phone back on the default folder.
	if rec := setFolder(""); rec.Code != http.StatusOK {
		t.Fatalf("reset folder: %d %s", rec.Code, rec.Body.String())
	}
	back, backType := multipartBody(t, "back-to-default.png", append(append([]byte{}, pngBytes...), 9))
	if rec := h.requestWithCookie(http.MethodPost, "/api/phone/upload", back, map[string]string{"Content-Type": backType}, cookie); rec.Code != http.StatusOK {
		t.Fatalf("upload after reset: %d %s", rec.Code, rec.Body.String())
	}
	if got := len(walkFiles(h.server.store.Root())); got != defaultBefore+1 {
		t.Fatalf("the upload after Reset did not land in the default folder: %d files, want %d", got, defaultBefore+1)
	}

	// A plain file is not a folder.
	notDir := filepath.Join(t.TempDir(), "plain.txt")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec := setFolder(notDir); rec.Code != http.StatusBadRequest {
		t.Fatalf("a file as folder = %d, want 400", rec.Code)
	}

	// A large file sent in chunks lands in the phone's folder too.
	if rec := setFolder(own); rec.Code != http.StatusOK {
		t.Fatalf("set folder again: %d", rec.Code)
	}
	chunk := append(append([]byte{}, pngBytes...), bytes.Repeat([]byte("c"), 4096)...)
	chunked := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", chunk, chunkHeaders("u-own", 0, len(chunk), "chunked.png"), cookie)
	if chunked.Code != http.StatusOK || !strings.Contains(chunked.Body.String(), `"done":true`) {
		t.Fatalf("chunked upload: %d %s", chunked.Code, chunked.Body.String())
	}
	if got := len(walkFiles(own)); got != 2 {
		t.Fatalf("the chunked upload did not land in %s: %d files, want 2", own, got)
	}
	if got := len(walkFiles(h.server.store.Root())); got != defaultBefore+1 {
		t.Fatalf("the chunked upload touched the default folder: %d files, want %d", got, defaultBefore+1)
	}

	// Forgetting the phone drops its folder choice too.
	if rec := h.local(http.MethodDelete, "/api/pairs/"+id, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("forget: %d %s", rec.Code, rec.Body.String())
	}
	state = h.local(http.MethodGet, "/api/state", nil, nil)
	snapshot.PhoneFolders = nil
	_ = json.Unmarshal(state.Body.Bytes(), &snapshot)
	if _, ok := snapshot.PhoneFolders[id]; ok {
		t.Fatalf("a forgotten phone kept its folder: %v", snapshot.PhoneFolders)
	}
}
