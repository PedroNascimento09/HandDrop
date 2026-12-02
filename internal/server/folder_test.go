package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/storage"
)

func folderBatch(t *testing.T, h *harness, id string, items [][2]string) *httptest.ResponseRecorder {
	t.Helper()
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for _, item := range items {
		rel, body := item[0], item[1]
		if rel != "" {
			if err := writer.WriteField("path", rel); err != nil {
				t.Fatalf("path field: %v", err)
			}
		}
		part, err := writer.CreateFormFile("file", filepath.Base(rel))
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write([]byte(body))
	}
	writer.Close()
	return h.request(http.MethodPost, "/r/"+id+"/send", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
		"X-Device":     "Pixel",
	})
}

func TestFolderUploadRebuildsTheTreeAndRejectsEscapes(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "destino")
	body, _ := json.Marshal(map[string]any{"folder": folder})
	created := h.local(http.MethodPost, "/api/receive", body, jsonHeader())
	if created.Code != http.StatusOK {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var request map[string]any
	json.Unmarshal(created.Body.Bytes(), &request)
	id, _ := request["id"].(string)

	sent := folderBatch(t, h, id, [][2]string{
		{"Fotos 2024/viagem/primeira.txt", "primeira"},
		{"Fotos 2024/segunda.txt", "segunda"},
		{"../fora.txt", "não pode escapar"},
		{"/absoluto.txt", "não pode ser absoluto"},
		{`C:\windows\evil.txt`, "não pode ter drive"},
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("send: %d %s", sent.Code, sent.Body.String())
	}
	var sentBody struct {
		Failed int `json:"failed"`
	}
	json.Unmarshal(sent.Body.Bytes(), &sentBody)
	if sentBody.Failed != 3 {
		t.Fatalf("failed = %d, want 3", sentBody.Failed)
	}

	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
	}

	for rel, want := range map[string]string{
		"Fotos 2024/viagem/primeira.txt": "primeira",
		"Fotos 2024/segunda.txt":         "segunda",
	} {
		got, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", rel, got, want)
		}
	}
	// The rejected paths must not exist anywhere near the destination.
	for _, name := range []string{"fora.txt", "absoluto.txt", "evil.txt"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(folder), name)); !os.IsNotExist(err) {
			t.Fatalf("%s escaped the destination", name)
		}
		if _, err := os.Stat(filepath.Join(folder, name)); !os.IsNotExist(err) {
			t.Fatalf("%s landed in the destination", name)
		}
	}
}

func TestFolderUploadKeepsBothFilesWhenNamesCollide(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "colisoes")
	body, _ := json.Marshal(map[string]any{"folder": folder})
	created := h.local(http.MethodPost, "/api/receive", body, jsonHeader())
	var request map[string]any
	json.Unmarshal(created.Body.Bytes(), &request)
	id, _ := request["id"].(string)

	sent := folderBatch(t, h, id, [][2]string{
		{"Fotos/a.txt", "primeiro"},
		{"Fotos/a.txt", "segundo"},
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("send: %d %s", sent.Code, sent.Body.String())
	}
	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
	}

	first, err := os.ReadFile(filepath.Join(folder, "Fotos", "a.txt"))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := os.ReadFile(filepath.Join(folder, "Fotos", "a-1.txt"))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if string(first) == string(second) {
		t.Fatal("the collision overwrote the first file")
	}
}

func TestSafeRelRefusesEscapes(t *testing.T) {
	for _, bad := range []string{"", "../fora.txt", "a/../../fora.txt", "/abs.txt", `C:\x.txt`, "..", "a/..", "a//../../b"} {
		if got, err := storage.SafeRel(bad); err == nil {
			t.Fatalf("SafeRel(%q) = %q, want an error", bad, got)
		}
	}
	good := map[string]string{
		"a//b.txt":         "a/b.txt",
		"./a/b.txt":        "a/b.txt",
		`Pasta\2024\a.txt`: "Pasta/2024/a.txt",
		"Fotos 2024/a.txt": "Fotos 2024/a.txt",
	}
	for in, want := range good {
		got, err := storage.SafeRel(in)
		if err != nil || filepath.ToSlash(got) != want {
			t.Fatalf("SafeRel(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestFolderTargetRefusesSymlinkedDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	h := newHarness(t)
	if _, err := h.server.folderTarget(root, "link/evil.txt"); err == nil {
		t.Fatal("a symlinked directory was accepted")
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("the file was written outside the root")
	}
}

func TestHistoryListsAFolderUpload(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "historico")
	body, _ := json.Marshal(map[string]any{"folder": folder})
	created := h.local(http.MethodPost, "/api/receive", body, jsonHeader())
	var request map[string]any
	json.Unmarshal(created.Body.Bytes(), &request)
	id, _ := request["id"].(string)

	folderBatch(t, h, id, [][2]string{
		{"Pasta/sub/nota.txt", "uma nota"},
		{"Pasta/outra.txt", "outra"},
	})
	if saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil); saved.Code != http.StatusOK {
		t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
	}

	history := h.local(http.MethodGet, "/api/history", nil, nil)
	if history.Code != http.StatusOK {
		t.Fatalf("history: %d %s", history.Code, history.Body.String())
	}
	var payload struct {
		Count   int `json:"count"`
		Entries []struct {
			Name   string `json:"name"`
			Rel    string `json:"rel"`
			Path   string `json:"path"`
			Exists bool   `json:"exists"`
		} `json:"entries"`
	}
	json.Unmarshal(history.Body.Bytes(), &payload)
	if payload.Count != 2 {
		t.Fatalf("count = %d, want 2", payload.Count)
	}
	found := false
	for _, entry := range payload.Entries {
		if entry.Rel == "Pasta/sub/nota.txt" && entry.Exists {
			found = true
		}
	}
	if !found {
		t.Fatalf("folder entry missing from history: %+v", payload.Entries)
	}

	page := h.local(http.MethodGet, "/history", nil, nil)
	if page.Code != http.StatusOK || !bytes.Contains(page.Body.Bytes(), []byte("Received files")) {
		t.Fatalf("history page: %d", page.Code)
	}
	if foreign := h.request(http.MethodGet, "/api/history", nil, nil); foreign.Code == http.StatusOK {
		t.Fatal("history answered a non-loopback caller")
	}
}

func TestHistoryStartsEmptyWithoutTransfers(t *testing.T) {
	h := newHarness(t)
	history := h.local(http.MethodGet, "/api/history", nil, nil)
	if history.Code != http.StatusOK {
		t.Fatalf("history: %d", history.Code)
	}
	var payload struct {
		Count   int   `json:"count"`
		Entries []any `json:"entries"`
	}
	json.Unmarshal(history.Body.Bytes(), &payload)
	if payload.Count != 0 || len(payload.Entries) != 0 {
		t.Fatalf("fresh history = %+v", payload)
	}
}
