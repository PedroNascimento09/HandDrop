package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/config"
)

// The promise in the README is that an original arrives byte for byte. These
// two tests hold the promise for every kind of file, in both directions, and
// for the archive: a GIF keeps its frames, a ZIP is not re-zipped, a video is
// not transcoded, and no thumbnail ever replaces what the person sent.
func digestOf(blob []byte) string {
	sum := sha256.Sum256(blob)
	return hex.EncodeToString(sum[:])
}

func digestCounts(blobs [][]byte) map[string]int {
	counts := make(map[string]int, len(blobs))
	for _, blob := range blobs {
		counts[digestOf(blob)]++
	}
	return counts
}

func originalSamples() (names []string, blobs [][]byte) {
	gif := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff" +
		"!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	mp4 := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}, bytes.Repeat([]byte{7}, 4096)...)
	archive := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("archive payload "), 512)...)
	pdf := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("1 0 obj << /Type /Catalog >> endobj\n"), 256)...)
	notes := bytes.Repeat([]byte("plain text notes, kept exactly as typed\n"), 200)

	return []string{"foto.png", "animada.gif", "clipe.mp4", "pacote.zip", "relatorio.pdf", "notas.txt"},
		[][]byte{pngBytes, gif, mp4, archive, pdf, notes}
}

// Phone → PC: every selected file is staged and saved with its bytes intact.
func TestPhoneToPCOriginalsAreByteForByte(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "originais")
	names, blobs := originalSamples()

	body, _ := json.Marshal(map[string]any{"folder": folder})
	created := h.local(http.MethodPost, "/api/receive", body, jsonHeader())
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d %s", created.Code, created.Body.String())
	}
	var request map[string]any
	json.Unmarshal(created.Body.Bytes(), &request)
	id, _ := request["id"].(string)
	if id == "" {
		t.Fatal("receive code missing")
	}

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for index, name := range names {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write(blobs[index])
	}
	writer.Close()

	sent := h.request(http.MethodPost, "/r/"+id+"/send", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
		"X-Device":     "iPhone",
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("send: %d %s", sent.Code, sent.Body.String())
	}
	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("save: %d %s", saved.Code, saved.Body.String())
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatalf("folder: %v", err)
	}
	if len(entries) != len(names) {
		t.Fatalf("saved %d files, sent %d", len(entries), len(names))
	}
	saved_ := make([][]byte, 0, len(entries))
	for _, entry := range entries {
		blob, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		saved_ = append(saved_, blob)
	}
	want, got := digestCounts(blobs), digestCounts(saved_)
	for digest, count := range want {
		if got[digest] != count {
			t.Fatalf("a file changed on the way to the PC: %s missing", digest[:12])
		}
	}
	// A document keeps its extension; a photo keeps a media extension.
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "notas") && filepath.Ext(entry.Name()) != ".txt" {
			t.Fatalf("notes saved as %q, want .txt", entry.Name())
		}
		if strings.HasPrefix(entry.Name(), "relatorio") && filepath.Ext(entry.Name()) != ".pdf" {
			t.Fatalf("report saved as %q, want .pdf", entry.Name())
		}
	}
}

// PC → phone: each download and the archive carry the same bytes.
func TestPCToPhoneOriginsAndArchiveAreByteForByte(t *testing.T) {
	h := newHarness(t)
	names, blobs := originalSamples()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for index, name := range names {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write(blobs[index])
	}
	writer.Close()

	created := h.local(http.MethodPost, "/api/drop", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", created.Code, created.Body.String())
	}
	var drop struct {
		ID    string `json:"id"`
		Count int    `json:"count"`
	}
	json.Unmarshal(created.Body.Bytes(), &drop)
	if drop.ID == "" || drop.Count != len(names) {
		t.Fatalf("drop = %+v", drop)
	}

	served := make([][]byte, 0, len(names))
	for index := range names {
		rec := h.local(http.MethodGet, "/d/"+drop.ID+"/photo?i="+itoa(index), nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("download %d: %d", index, rec.Code)
		}
		served = append(served, rec.Body.Bytes())
	}
	want, got := digestCounts(blobs), digestCounts(served)
	for digest, count := range want {
		if got[digest] != count {
			t.Fatalf("a file changed on the way to the phone: %s missing", digest[:12])
		}
	}

	archive := h.local(http.MethodGet, "/d/"+drop.ID+"/zip", nil, nil)
	if archive.Code != http.StatusOK {
		t.Fatalf("zip: %d %s", archive.Code, archive.Body.String())
	}
	reader, err := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	if len(reader.File) != len(names) {
		t.Fatalf("archive has %d entries, want %d", len(reader.File), len(names))
	}
	zipped := make([][]byte, 0, len(reader.File))
	for _, entry := range reader.File {
		handle, err := entry.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", entry.Name, err)
		}
		blob, err := io.ReadAll(handle)
		handle.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", entry.Name, err)
		}
		zipped = append(zipped, blob)
	}
	wantZip, gotZip := digestCounts(blobs), digestCounts(zipped)
	for digest, count := range wantZip {
		if gotZip[digest] != count {
			t.Fatalf("the archive rewrote a file: %s missing", digest[:12])
		}
	}
}

// The phone has to know the ceiling before it starts, not after a 413.
func TestPhonePagesPublishBatchLimits(t *testing.T) {
	h := newHarness(t)
	body, _ := json.Marshal(map[string]any{"folder": filepath.Join(harnessDir(t), "limites")})
	created := h.local(http.MethodPost, "/api/receive", body, jsonHeader())
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d %s", created.Code, created.Body.String())
	}
	var request map[string]any
	json.Unmarshal(created.Body.Bytes(), &request)
	id, _ := request["id"].(string)
	if id == "" {
		t.Fatal("receive code missing")
	}

	type limits struct {
		Files int   `json:"files"`
		Bytes int64 `json:"bytes"`
	}
	check := func(body []byte, where string) {
		var payload struct {
			Limits limits `json:"limits"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		if payload.Limits.Files != config.MaxBatchFiles || payload.Limits.Bytes != int64(config.MaxUploadBytes) {
			t.Fatalf("%s limits = %+v", where, payload.Limits)
		}
	}

	state := h.local(http.MethodGet, "/r/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	check(state.Body.Bytes(), "receive")

	info := h.local(http.MethodGet, "/api/phone", nil, nil)
	if info.Code != http.StatusOK {
		t.Fatalf("phone info: %d %s", info.Code, info.Body.String())
	}
	check(info.Body.Bytes(), "phone")
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	at := len(digits)
	for value > 0 {
		at--
		digits[at] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[at:])
}
