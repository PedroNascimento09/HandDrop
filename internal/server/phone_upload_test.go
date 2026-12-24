package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func chunkHeaders(id string, offset, size int, name string) map[string]string {
	return map[string]string{
		"X-Upload-Id":     id,
		"X-Upload-Offset": strconv.Itoa(offset),
		"X-Upload-Size":   strconv.Itoa(size),
		"X-Upload-Name":   name,
	}
}

// A file sent in two chunks with a dropped connection in between must land
// whole in the destination: the second chunk continues from the server's
// offset instead of starting again.
func TestPhoneChunkResumesAndSavesWholeFile(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)

	data := append(append([]byte{}, pngBytes...), bytes.Repeat([]byte("z"), 4096)...)
	half := len(data) / 2

	first := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[:half], chunkHeaders("u-1", 0, len(data), "holiday.png"), cookie)
	if first.Code != http.StatusOK {
		t.Fatalf("first chunk: %d %s", first.Code, first.Body.String())
	}
	var reply struct {
		Offset int64 `json:"offset"`
		Done   bool  `json:"done"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decode first chunk: %v", err)
	}
	if reply.Done || reply.Offset != int64(half) {
		t.Fatalf("first chunk reply = %+v", reply)
	}

	// Replaying the same offset is a conflict that hands back the truth, so
	// the phone can resync without duplicating bytes.
	conflict := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[:10], chunkHeaders("u-1", 0, len(data), "holiday.png"), cookie)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("stale offset = %d %s", conflict.Code, conflict.Body.String())
	}

	second := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[half:], chunkHeaders("u-1", half, len(data), "holiday.png"), cookie)
	if second.Code != http.StatusOK {
		t.Fatalf("second chunk: %d %s", second.Code, second.Body.String())
	}
	var done struct {
		Done  bool  `json:"done"`
		Count int64 `json:"count"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &done); err != nil {
		t.Fatalf("decode second chunk: %v", err)
	}
	if !done.Done || done.Count != 1 {
		t.Fatalf("second chunk reply = %+v", done)
	}

	matches, err := filepath.Glob(filepath.Join(h.store.Root(), "*", "*.png"))
	if err != nil {
		t.Fatalf("glob saved file: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("saved files = %v", matches)
	}
	got, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("saved bytes differ: got %d, want %d", len(got), len(data))
	}
}

// An abandoned upload must be swept by the periodic state sweep, without
// waiting for another chunk from the same phone.
func TestSweepRemovesAbandonedChunkSession(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)
	data := []byte("0123456789")

	first := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[:5], chunkHeaders("u-old", 0, len(data), "old.txt"), cookie)
	if first.Code != http.StatusOK {
		t.Fatalf("first chunk: %d %s", first.Code, first.Body.String())
	}
	h.server.resumeMu.Lock()
	sess := h.server.resumeSess["u-old"]
	if sess == nil {
		h.server.resumeMu.Unlock()
		t.Fatal("chunk session was not staged")
	}
	sess.created = time.Now().Add(-2 * resumeStale)
	tmpPath := sess.tmpPath
	h.server.resumeMu.Unlock()

	h.server.sweep()

	h.server.resumeMu.Lock()
	_, still := h.server.resumeSess["u-old"]
	h.server.resumeMu.Unlock()
	if still {
		t.Fatal("stale chunk session survived the sweep")
	}
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("stale staged file still on disk: %v", err)
	}
}

func TestPhoneChunkRejectsOversizeWithoutLeavingBytes(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)
	data := []byte("0123456789")

	first := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[:8], chunkHeaders("u-over", 0, len(data), "ten.txt"), cookie)
	if first.Code != http.StatusOK {
		t.Fatalf("first chunk: %d %s", first.Code, first.Body.String())
	}
	oversize := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", append(append([]byte{}, data[8:]...), bytes.Repeat([]byte("x"), 64)...), chunkHeaders("u-over", 8, len(data), "ten.txt"), cookie)
	if oversize.Code != http.StatusBadRequest {
		t.Fatalf("oversize chunk = %d %s", oversize.Code, oversize.Body.String())
	}
	past := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[8:], chunkHeaders("u-over", len(data)+1, len(data), "ten.txt"), cookie)
	if past.Code != http.StatusBadRequest {
		t.Fatalf("offset past the file = %d %s", past.Code, past.Body.String())
	}

	last := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data[8:], chunkHeaders("u-over", 8, len(data), "ten.txt"), cookie)
	if last.Code != http.StatusOK {
		t.Fatalf("last chunk after a rejected oversize = %d %s", last.Code, last.Body.String())
	}
	matches, err := filepath.Glob(filepath.Join(h.store.Root(), "*", "ten.txt"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("saved files = %v (%v)", matches, err)
	}
	got, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("saved bytes = %q, want %q", got, data)
	}
}

func TestPhoneChunkNeedsLinkAndValidHeaders(t *testing.T) {
	h := newHarness(t)
	data := []byte("hello")

	if rec := h.request(http.MethodPost, "/api/phone/chunk", data, chunkHeaders("u-2", 0, len(data), "a.txt")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("chunk without a link = %d", rec.Code)
	}

	cookie := phoneSend(t, h)
	bad := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", data, chunkHeaders("u-3", 0, 0, "a.txt"), cookie)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("zero size = %d", bad.Code)
	}
	over := h.requestWithCookie(http.MethodPost, "/api/phone/chunk", append(data, 'x'), chunkHeaders("u-4", 0, len(data), "a.txt"), cookie)
	if over.Code != http.StatusBadRequest {
		t.Fatalf("chunk past the declared size = %d", over.Code)
	}
}

func TestPhoneShareRedirectsWithText(t *testing.T) {
	h := newHarness(t)

	rec := h.request(http.MethodGet, "/phone/share?title=Notes&text="+url.QueryEscape("see this link")+"&url=https%3A%2F%2Fexample.com%2Fa%3Fb%3D1", nil, nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("share = %d %s", rec.Code, rec.Body.String())
	}
	location := rec.Header().Get("Location")
	if location == "" {
		t.Fatal("share did not redirect")
	}
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if parsed.Path != "/phone" {
		t.Fatalf("share landed on %q", parsed.Path)
	}
	if got := parsed.Query().Get("handdrop_share_text"); got != "Notes\nsee this link\nhttps://example.com/a?b=1" {
		t.Fatalf("shared text = %q", got)
	}

	empty := h.request(http.MethodGet, "/phone/share", nil, nil)
	if empty.Code != http.StatusFound || empty.Header().Get("Location") != "/phone" {
		t.Fatalf("empty share = %d %q", empty.Code, empty.Header().Get("Location"))
	}
}
