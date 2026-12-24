package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/inbox"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/trust"
)

var pngBytes = append([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, bytes.Repeat([]byte{9}, 96)...)

var heicBytes = append(append([]byte{0x00, 0x00, 0x00, 0x1c}, []byte("ftypheicmif1heic")...), bytes.Repeat([]byte{6}, 200)...)

var jpegBytes = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{7}, 300)...)

type fakeConverter struct {
	err error
}

func (f fakeConverter) ConvertHEIC(src, dst string) error {
	if f.err != nil {
		return f.err
	}
	if _, err := os.Stat(src); err != nil {
		return err
	}
	return os.WriteFile(dst, jpegBytes, 0o644)
}

type harness struct {
	server  *Server
	sess    *session.Session
	store   *storage.Store
	trusted *trust.Store
	pairs   *pair.Store
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, nil, 30*24*time.Hour)
}

// harnessDir tolerates Windows indexing a folder for a moment after the
// test closes its files, instead of failing the test on TempDir cleanup.
func harnessDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "handdrop-server-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() {
		for attempt := 0; attempt < 20; attempt++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Logf("could not remove %s: %v", dir, err)
		}
	})
	return dir
}

func newHarnessWith(t *testing.T, converter storage.Converter, ttl time.Duration) *harness {
	t.Helper()

	root := harnessDir(t)
	// Settings chosen in a test must never rewrite the developer's real
	// HandDrop config. The explicit path works on Windows too, where
	// UserConfigDir uses the known-folder API rather than %AppData%.
	t.Setenv("HANDDROP_CONFIG", filepath.Join(root, "config.json"))
	store, err := storage.New(filepath.Join(root, "photos"), converter)
	if err != nil {
		t.Fatalf("store: %v", err)
	}

	cfg := config.Default()
	cfg.DeviceName = "Test PC"

	sess := session.New(cfg.DeviceName, 10*time.Minute)
	trusted := trust.New(ttl)
	pairs, err := pair.New(filepath.Join(root, "paired.json"), ttl)
	if err != nil {
		t.Fatalf("pairs: %v", err)
	}
	srv := New(cfg, sess, store, trusted, pairs, "http://192.168.1.45:8778")
	// The probe dials a real address; unit tests use a fake hotspot.
	srv.hotspotProbe = nil
	t.Cleanup(func() { srv.Close() })

	return &harness{server: srv, sess: sess, store: store, trusted: trusted, pairs: pairs}
}

func (h *harness) request(method, target string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	return h.requestWithCookie(method, target, body, headers, nil)
}

func (h *harness) requestWithCookie(method, target string, body []byte, headers map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
	return h.requestFrom(method, target, body, headers, cookie, "192.168.1.77:5555")
}

func (h *harness) requestFrom(method, target string, body []byte, headers map[string]string, cookie *http.Cookie, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	req.RemoteAddr = remoteAddr
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, req)
	return rec
}

func (h *harness) local(method, target string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:4444"
	req.Host = "127.0.0.1:8778"
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	rec := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, req)
	return rec
}

func (h *harness) deviceCookie(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == deviceCookie {
			if !cookie.HttpOnly {
				t.Fatal("device cookie must be HttpOnly")
			}
			if cookie.SameSite != http.SameSiteLaxMode {
				t.Fatal("device cookie must be SameSite=Lax")
			}
			return cookie
		}
	}
	t.Fatal("response did not set a device cookie")
	return nil
}

func (h *harness) pinAttemptCookie(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == attemptCookie {
			if !cookie.HttpOnly {
				t.Fatal("attempt cookie must be HttpOnly")
			}
			if cookie.SameSite != http.SameSiteLaxMode {
				t.Fatal("attempt cookie must be SameSite=Lax")
			}
			if !strings.Contains(cookie.Value, ".") {
				t.Fatalf("attempt cookie is not signed: %q", cookie.Value)
			}
			return cookie
		}
	}
	t.Fatal("response did not set a PIN attempt cookie")
	return nil
}

func jsonHeader() map[string]string {
	return map[string]string{"Content-Type": "application/json"}
}

func TestUploadRequiresAuthorization(t *testing.T) {
	h := newHarness(t)

	rec := h.request(http.MethodPost, "/api/upload", pngBytes, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestOversizedBodyIsRejectedBeforeMultipartParsing(t *testing.T) {
	h := newHarness(t)
	req := httptest.NewRequest(http.MethodPost, "/api/drop", nil)
	req.RemoteAddr = "127.0.0.1:4444"
	req.Host = "127.0.0.1:8778"
	req.ContentLength = maxUpload + 1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=broken")

	rec := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "invalid form") {
		t.Fatalf("body should be refused before parsing: %s", rec.Body.String())
	}
}

func TestUploadLimitBoundaryIsInclusive(t *testing.T) {
	// Do not allocate two gigabytes here: Content-Length is enough to test
	// the cheap gate that runs before the multipart parser and temp files.
	req := httptest.NewRequest(http.MethodPost, "/api/drop", nil)
	req.ContentLength = maxUpload
	rec := httptest.NewRecorder()
	if rejectBodyTooLarge(rec, req) {
		t.Fatal("an upload exactly at the limit was refused")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/drop", nil)
	req.ContentLength = maxUpload + 1
	rec = httptest.NewRecorder()
	if !rejectBodyTooLarge(rec, req) {
		t.Fatal("an upload one byte over the limit was accepted")
	}
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("limit response: %d", rec.Code)
	}
}

func TestUploadStoresFileAndRejectsDuplicate(t *testing.T) {
	h := newHarness(t)

	headers := map[string]string{
		"X-Device":   "iPhone",
		"X-Filename": "IMG_1.png",
	}

	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), pngBytes, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var first map[string]any
	json.Unmarshal(rec.Body.Bytes(), &first)
	saved, _ := first["saved"].(string)
	if saved == "" {
		t.Fatal("response has no saved name")
	}

	if _, err := os.Stat(filepath.Join(h.store.Root(), time.Now().Format("2006-01-02"), saved)); err != nil {
		t.Fatalf("file not on disk: %v", err)
	}

	again := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), pngBytes, headers)
	if again.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate, got %d", again.Code)
	}
}

func TestSessionQueryTokenSetsAReusableCookie(t *testing.T) {
	h := newHarness(t)
	rec := h.request(http.MethodGet, "/api/session?t="+h.sess.Token(), nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("session: %d", rec.Code)
	}
	var payload map[string]any
	json.Unmarshal(rec.Body.Bytes(), &payload)
	if payload["token"] != h.sess.Token() {
		t.Fatal("the QR token did not open the session")
	}

	var cookie *http.Cookie
	for _, candidate := range rec.Result().Cookies() {
		if candidate.Name == sessionCookie {
			cookie = candidate
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("the QR exchange did not set an HttpOnly session cookie")
	}
	if code := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie).Code; code != http.StatusOK {
		t.Fatalf("the exchanged cookie did not authorize files: %d", code)
	}
}

func TestHEICUploadKeepsOriginalAndServesPreview(t *testing.T) {
	h := newHarnessWith(t, fakeConverter{}, 30*24*time.Hour)

	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), heicBytes, map[string]string{
		"X-Device":   "iPhone",
		"X-Filename": "IMG_0042.heic",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var payload map[string]any
	json.Unmarshal(rec.Body.Bytes(), &payload)
	saved, _ := payload["saved"].(string)
	if !strings.HasSuffix(saved, ".heic") {
		t.Fatalf("the canonical file must stay HEIC: %s", saved)
	}
	if payload["type"] != "image/heic" {
		t.Fatalf("unexpected type: %v", payload["type"])
	}
	if payload["converted"] != false {
		t.Fatal("previews are lazy now; the upload must not wait for conversion")
	}

	list := h.local(http.MethodGet, "/api/received", nil, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("listing failed: %d", list.Code)
	}
	if !strings.Contains(list.Body.String(), ".heic") || !strings.Contains(list.Body.String(), "image/heic") || !strings.Contains(list.Body.String(), "preview") {
		t.Fatalf("received listing does not show the original and preview: %s", list.Body.String())
	}

	received := h.sess.Received()
	if len(received) != 1 || received[0].Type != "image/heic" {
		t.Fatalf("received entry lost its original: %+v", received)
	}

	download := h.local(http.MethodGet, "/received/"+received[0].ID, nil, nil)
	if download.Code != http.StatusOK {
		t.Fatalf("download failed: %d", download.Code)
	}
	if download.Header().Get("Content-Type") != "image/heic" {
		t.Fatalf("download content type: %s", download.Header().Get("Content-Type"))
	}
	if !bytes.Equal(download.Body.Bytes(), heicBytes) {
		t.Fatal("download did not return the untouched original")
	}

	preview := h.local(http.MethodGet, "/received/"+received[0].ID+"?preview=1", nil, nil)
	if preview.Code != http.StatusOK || preview.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("preview failed: %d %s", preview.Code, preview.Header().Get("Content-Type"))
	}
	if !bytes.Equal(preview.Body.Bytes(), jpegBytes) {
		t.Fatal("preview is not the converted jpeg")
	}

	thumb := h.local(http.MethodGet, "/received/"+received[0].ID+"?thumb=1", nil, nil)
	if thumb.Code != http.StatusOK || thumb.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("tile fallback failed: %d %s", thumb.Code, thumb.Header().Get("Content-Type"))
	}
	if !bytes.Equal(thumb.Body.Bytes(), jpegBytes) {
		t.Fatal("a broken small preview must fall back to the large preview")
	}
}

func TestHEICUploadKeepsOriginalWhenConversionFails(t *testing.T) {
	h := newHarnessWith(t, fakeConverter{err: errors.New("converter exploded")}, 30*24*time.Hour)

	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), heicBytes, map[string]string{
		"X-Device":   "iPhone",
		"X-Filename": "IMG_0043.heic",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload must still succeed, got %d", rec.Code)
	}

	var payload map[string]any
	json.Unmarshal(rec.Body.Bytes(), &payload)
	if payload["converted"] != false {
		t.Fatal("failed conversion reported as success")
	}
	if !strings.HasSuffix(payload["saved"].(string), ".heic") {
		t.Fatalf("unexpected saved name: %v", payload["saved"])
	}

	received := h.sess.Received()
	if len(received) != 1 || received[0].Type != "image/heic" {
		t.Fatalf("unexpected received entry: %+v", received)
	}

	download := h.local(http.MethodGet, "/received/"+received[0].ID, nil, nil)
	if download.Code != http.StatusOK {
		t.Fatalf("original must stay downloadable, got %d", download.Code)
	}
	if !bytes.Equal(download.Body.Bytes(), heicBytes) {
		t.Fatal("original bytes changed")
	}
}

func TestQRCodeIsLoopbackOnly(t *testing.T) {
	h := newHarness(t)

	remote := h.request(http.MethodGet, "/qr.png", nil, nil)
	if remote.Code != http.StatusForbidden {
		t.Fatalf("the qr image carries the session token and must stay on loopback, got %d", remote.Code)
	}
}

func TestQRCodeIsPng(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodGet, "/qr.png", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected content type: %s", rec.Header().Get("Content-Type"))
	}
	if rec.Body.Len() < 100 {
		t.Fatalf("png too small: %d bytes", rec.Body.Len())
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte{0x89, 0x50, 0x4e, 0x47}) {
		t.Fatal("body is not a png")
	}
}

func TestLocalOnlyRoutesRejectRemoteClients(t *testing.T) {
	h := newHarness(t)

	rec := h.request(http.MethodGet, "/api/state", nil, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a remote client, got %d", rec.Code)
	}

	local := h.local(http.MethodGet, "/api/state", nil, nil)
	if local.Code != http.StatusOK {
		t.Fatalf("expected 200 for loopback, got %d", local.Code)
	}
}

func TestShareUploadThenDownload(t *testing.T) {
	h := newHarness(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", "foto do pc.png")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	part.Write(pngBytes)
	writer.Close()

	rec := h.local(http.MethodPost, "/api/share/upload", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	files := h.sess.Shared()
	if len(files) != 1 {
		t.Fatalf("expected one shared file, got %d", len(files))
	}
	if strings.Contains(files[0].Name, "..") || strings.Contains(files[0].Name, "/") {
		t.Fatalf("unsafe shared name: %s", files[0].Name)
	}

	download := h.request(http.MethodGet, "/f/"+files[0].ID+"?t="+h.sess.Token(), nil, nil)
	if download.Code != http.StatusOK {
		t.Fatalf("expected 200 on download, got %d", download.Code)
	}
	disposition, params, err := mime.ParseMediaType(download.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("download header is not a valid Content-Disposition: %v", err)
	}
	if disposition != "inline" || params["filename"] != files[0].Name {
		t.Fatalf("file must be served inline under its own name, got %q", download.Header().Get("Content-Disposition"))
	}
	if download.Body.Len() != len(pngBytes) {
		t.Fatalf("download size mismatch: %d", download.Body.Len())
	}
}

func TestInterruptedShareUploadLeavesNoOrphanFiles(t *testing.T) {
	h := newHarness(t)

	form, contentType := truncatedBatchWithOneCompleteFile(t)
	rec := h.local(http.MethodPost, "/api/share/upload", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("interrupted share upload must fail: %d %s", rec.Code, rec.Body.String())
	}
	if len(h.sess.Shared()) != 0 {
		t.Fatalf("interrupted share upload entered the session: %d", len(h.sess.Shared()))
	}

	// The first complete file is written before the cut, but a failed batch
	// must remove it rather than leave an invisible file in the share folder.
	leftovers := 0
	filepath.WalkDir(h.server.tempDir, func(_ string, entry os.DirEntry, err error) error {
		if err == nil && entry != nil && !entry.IsDir() {
			leftovers++
		}
		return nil
	})
	if leftovers > 0 {
		t.Fatalf("interrupted share upload left %d partial files", leftovers)
	}
}

func TestResetClearsSharedAndToken(t *testing.T) {
	h := newHarness(t)
	oldToken := h.sess.Token()
	h.sess.AddShared(session.File{ID: "a.png", Name: "a.png"})

	rec := h.local(http.MethodPost, "/api/share/reset", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(h.sess.Shared()) != 0 {
		t.Fatal("shared files were not cleared")
	}

	stale := h.request(http.MethodGet, "/api/files?t="+oldToken, nil, nil)
	if stale.Code != http.StatusUnauthorized {
		t.Fatalf("old token should stop working, got %d", stale.Code)
	}
}

func multipartPhoto(t *testing.T, name string, body []byte) ([]byte, string) {
	t.Helper()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	part.Write(body)
	writer.Close()
	return form.Bytes(), writer.FormDataContentType()
}

// truncatedMultipartPhoto deliberately omits the closing boundary, which is
// what a browser or Wi-Fi link leaves behind when it dies mid-upload.
func truncatedMultipartPhoto(t *testing.T, name string, body []byte) ([]byte, string) {
	t.Helper()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	part.Write(body)
	return form.Bytes(), writer.FormDataContentType()
}

func truncatedBatchWithOneCompleteFile(t *testing.T) ([]byte, string) {
	t.Helper()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	first, err := writer.CreateFormFile("file", "before-the-break.png")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	first.Write(pngBytes)
	second, err := writer.CreateFormFile("file", "cut-off.png")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	second.Write(jpegBytes[:40])
	// No writer.Close: the second part and the closing boundary are missing.
	return form.Bytes(), writer.FormDataContentType()
}

func multipartSmallFiles(t *testing.T, count int) ([]byte, string) {
	t.Helper()

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for index := 0; index < count; index++ {
		part, err := writer.CreateFormFile("file", fmt.Sprintf("small-%04d.txt", index))
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		if _, err := fmt.Fprintf(part, "file-%04d", index); err != nil {
			t.Fatalf("part: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	return form.Bytes(), writer.FormDataContentType()
}

func TestPhoneDiscardsOnePhotoAndKeepsTheOthers(t *testing.T) {
	h := newHarness(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for _, name := range []string{"um.png", "dois.png"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write(pngBytes)
	}
	writer.Close()

	created := h.local(http.MethodPost, "/api/drop", form.Bytes(), map[string]string{"Content-Type": writer.FormDataContentType()})
	if created.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", created.Code, created.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	json.Unmarshal(created.Body.Bytes(), &body)
	if body.ID == "" {
		t.Fatal("drop has no id")
	}

	discard := func(index int) *httptest.ResponseRecorder {
		payload, _ := json.Marshal(map[string]int{"index": index})
		return h.request(http.MethodPost, "/d/"+body.ID+"/discard", payload,
			map[string]string{"Content-Type": "application/json"})
	}

	first := discard(0)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"count":1`) {
		t.Fatalf("discard one photo: %d %s", first.Code, first.Body.String())
	}

	state := h.request(http.MethodGet, "/d/"+body.ID+"/state", nil, nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), "dois.png") ||
		strings.Contains(state.Body.String(), "um.png") {
		t.Fatalf("the other photo must remain: %d %s", state.Code, state.Body.String())
	}
	if photo := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=0", nil, nil); photo.Code != http.StatusOK {
		t.Fatalf("remaining photo: %d", photo.Code)
	}

	last := discard(0)
	if last.Code != http.StatusOK || !strings.Contains(last.Body.String(), `"count":0`) {
		t.Fatalf("discard last photo: %d %s", last.Code, last.Body.String())
	}
	empty := h.request(http.MethodGet, "/d/"+body.ID+"/state", nil, nil)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"done":true`) {
		t.Fatalf("an empty batch answers done: %d %s", empty.Code, empty.Body.String())
	}
}

func TestExtremeClientNamesAreSanitisedBeforeTheyReachDisk(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, `..\..\folder/..\CON:<>|?.png`, pngBytes)
	rec := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusOK {
		t.Fatalf("extreme name was refused: %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	json.Unmarshal(rec.Body.Bytes(), &body)
	name, _ := body["name"].(string)
	if name == "" {
		t.Fatal("drop did not return a display name")
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.ContainsAny(name, `<>:|?*`) {
		t.Fatalf("client name escaped sanitisation: %q", name)
	}
}

func TestActiveUploadsAreForcedToDownload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	if err := os.WriteFile(path, []byte("<html><script>alert(1)</script></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	serveInline(recorder, httptest.NewRequest(http.MethodGet, "/f/x", nil), path, "page.html", "text/html")
	if got := recorder.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment;") {
		t.Fatalf("active document disposition = %q", got)
	}
	if got := recorder.Header().Get("X-Download-Options"); got != "noopen" {
		t.Fatalf("download option = %q", got)
	}

	image := httptest.NewRecorder()
	serveInline(image, httptest.NewRequest(http.MethodGet, "/f/x", nil), path, "photo.jpg", "image/jpeg")
	if got := image.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "inline;") {
		t.Fatalf("image disposition = %q", got)
	}
}

func TestThemeAssetsAreServed(t *testing.T) {
	h := newHarness(t)

	css := h.request(http.MethodGet, "/theme.css", nil, nil)
	if css.Code != http.StatusOK || css.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("theme css: %d %s", css.Code, css.Header().Get("Content-Type"))
	}
	if !strings.Contains(css.Body.String(), "var(--bg") {
		t.Fatal("theme css does not consume the token layer")
	}

	tokens := h.request(http.MethodGet, "/tokens.css", nil, nil)
	if tokens.Code != http.StatusOK || tokens.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("token css: %d %s", tokens.Code, tokens.Header().Get("Content-Type"))
	}
	if !strings.Contains(tokens.Body.String(), "[data-theme=\"dark\"]") {
		t.Fatal("token css has no dark palette")
	}

	js := h.request(http.MethodGet, "/theme.js", nil, nil)
	if js.Code != http.StatusOK || js.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("theme js: %d %s", js.Code, js.Header().Get("Content-Type"))
	}
	if !strings.Contains(js.Body.String(), "handdrop.theme") {
		t.Fatal("theme js does not persist the choice")
	}
	if !strings.Contains(js.Body.String(), `window.HANDDROP_THEME="light"`) {
		t.Fatal("theme js does not start in the desktop's light mode")
	}

	changed := h.local(http.MethodPost, "/api/settings", []byte(`{"theme":"dark"}`),
		map[string]string{"Content-Type": "application/json"})
	if changed.Code != http.StatusOK {
		t.Fatalf("set dark theme: %d %s", changed.Code, changed.Body.String())
	}
	js = h.request(http.MethodGet, "/theme.js", nil, nil)
	if !strings.Contains(js.Body.String(), `window.HANDDROP_THEME="dark"`) {
		t.Fatal("theme js did not follow the desktop's dark mode")
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	if !strings.Contains(state.Body.String(), `"theme":"dark"`) {
		t.Fatal("state does not report the desktop theme")
	}

	font := h.request(http.MethodGet, "/fonts/newsreader.woff2", nil, nil)
	if font.Code != http.StatusOK || font.Header().Get("Content-Type") != "font/woff2" {
		t.Fatalf("display font: %d %s", font.Code, font.Header().Get("Content-Type"))
	}
	if font.Body.Len() < 1000 {
		t.Fatalf("display font is suspiciously small: %d bytes", font.Body.Len())
	}

	ui := h.request(http.MethodGet, "/fonts/inter.woff2", nil, nil)
	if ui.Code != http.StatusOK || ui.Header().Get("Content-Type") != "font/woff2" || ui.Body.Len() < 1000 {
		t.Fatalf("ui font: %d %s %d bytes", ui.Code, ui.Header().Get("Content-Type"), ui.Body.Len())
	}
}

func TestManifestIsServedWithManifestMIME(t *testing.T) {
	h := newHarness(t)

	rec := h.request(http.MethodGet, "/manifest.webmanifest", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ctype := rec.Header().Get("Content-Type"); ctype != "application/manifest+json" {
		t.Fatalf("manifest must be application/manifest+json, got %q", ctype)
	}
	if !strings.Contains(rec.Body.String(), "\"short_name\"") {
		t.Fatal("manifest body does not look like a web manifest")
	}
	if !strings.Contains(rec.Body.String(), "/icon-192.png") {
		t.Fatal("manifest does not list the 192 px icon")
	}

	icon := h.request(http.MethodGet, "/icon-192.png", nil, nil)
	if icon.Code != http.StatusOK || icon.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("192 px icon: %d %s", icon.Code, icon.Header().Get("Content-Type"))
	}
	if icon.Body.Len() < 100 {
		t.Fatalf("192 px icon is suspiciously small: %d bytes", icon.Body.Len())
	}
}

func TestStaticFrontendsAreServed(t *testing.T) {
	h := newHarness(t)

	mobile := h.request(http.MethodGet, "/", nil, nil)
	if mobile.Code != http.StatusOK || !strings.Contains(mobile.Body.String(), "Send to the PC") {
		t.Fatalf("mobile page missing: %d", mobile.Code)
	}

	desktop := h.request(http.MethodGet, "/desktop/", nil, nil)
	if desktop.Code != http.StatusNotFound {
		t.Fatalf("the PC app has its own window; the browser page must be gone: %d", desktop.Code)
	}
}

func TestLocalOnlyRejectsForeignHostOriginAndProxyHeaders(t *testing.T) {
	h := newHarness(t)

	makeRequest := func(host, origin, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"security_mode":false}`))
		req.RemoteAddr = "127.0.0.1:4444"
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		return rec
	}

	if rec := makeRequest("evil.example", "http://127.0.0.1:8778", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Host must be refused, got %d", rec.Code)
	}
	if rec := makeRequest("127.0.0.1:8778", "http://evil.example", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Origin must be refused, got %d", rec.Code)
	}
	if rec := makeRequest("127.0.0.1:8778", "", "203.0.113.9"); rec.Code != http.StatusForbidden {
		t.Fatalf("proxy-forwarded request must not be local, got %d", rec.Code)
	}
	if rec := makeRequest("127.0.0.1:8778", "http://127.0.0.1:8778", ""); rec.Code != http.StatusOK {
		t.Fatalf("same-origin local request must work, got %d: %s", rec.Code, rec.Body.String())
	}

	getRequest := func(fetchSite string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		req.RemoteAddr = "127.0.0.1:4444"
		req.Host = "127.0.0.1:8778"
		req.Header.Set("Sec-Fetch-Site", fetchSite)
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		return rec
	}
	if rec := getRequest("cross-site"); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site GET must be refused, got %d", rec.Code)
	}
	if rec := getRequest("same-origin"); rec.Code != http.StatusOK {
		t.Fatalf("same-origin GET must work, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestStateSupportsConditionalRequests(t *testing.T) {
	h := newHarness(t)
	first := h.local(http.MethodGet, "/api/state", nil, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("state: %d", first.Code)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("state has no ETag")
	}
	second := h.local(http.MethodGet, "/api/state", nil, map[string]string{"If-None-Match": etag})
	if second.Code != http.StatusNotModified || second.Body.Len() != 0 {
		t.Fatalf("conditional state = %d, %d bytes", second.Code, second.Body.Len())
	}
}

func TestStateExplainsUnavailableDiscovery(t *testing.T) {
	h := newHarness(t)
	note := "mDNS unavailable — use the QR code or the direct LAN URL; UDP 5353 is busy"
	h.server.SetDiscoveryNote(note)
	rec := h.local(http.MethodGet, "/api/state", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("state: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "discovery_note") || !strings.Contains(rec.Body.String(), "QR code") {
		t.Fatalf("state does not explain discovery: %s", rec.Body.String())
	}
}

func TestEmptyUploadIsRefused(t *testing.T) {
	h := newHarness(t)
	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), nil, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty upload = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTextAssetsCompressAndRevalidate(t *testing.T) {
	h := newHarness(t)

	plain := httptest.NewRequest(http.MethodGet, "/theme.css", nil)
	recorder := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(recorder, plain)
	if recorder.Code != http.StatusOK {
		t.Fatalf("plain status = %d", recorder.Code)
	}
	if recorder.Header().Get("Content-Encoding") == "gzip" {
		t.Fatal("a client that did not ask for gzip must get the raw body")
	}
	etag := recorder.Header().Get("ETag")
	if etag == "" {
		t.Fatal("text assets need an ETag so a returning phone revalidates")
	}

	zipped := httptest.NewRequest(http.MethodGet, "/theme.css", nil)
	zipped.Header.Set("Accept-Encoding", "gzip")
	recorder = httptest.NewRecorder()
	h.server.Handler().ServeHTTP(recorder, zipped)
	if recorder.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip, headers: %v", recorder.Header())
	}
	reader, err := gzip.NewReader(recorder.Body)
	if err != nil {
		t.Fatalf("gzip body: %v", err)
	}
	body, err := io.ReadAll(reader)
	if err != nil || !strings.Contains(string(body), "--bg") {
		t.Fatalf("compressed theme.css did not decode: %v", err)
	}

	revalidated := httptest.NewRequest(http.MethodGet, "/theme.css", nil)
	revalidated.Header.Set("If-None-Match", etag)
	recorder = httptest.NewRecorder()
	h.server.Handler().ServeHTTP(recorder, revalidated)
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("revalidation status = %d, want 304", recorder.Code)
	}
}

func TestShareUploadsWithSameNameStaySeparate(t *testing.T) {
	h := newHarness(t)
	for index := 0; index < 2; index++ {
		form, contentType := multipartPhoto(t, "same.png", pngBytes)
		rec := h.local(http.MethodPost, "/api/share/upload", form, map[string]string{"Content-Type": contentType})
		if rec.Code != http.StatusOK {
			t.Fatalf("upload %d: %d %s", index+1, rec.Code, rec.Body.String())
		}
	}
	shared := h.sess.Shared()
	if len(shared) != 2 || shared[0].Path == shared[1].Path {
		t.Fatalf("same name was not made unique: %+v", shared)
	}
	for _, file := range shared {
		if _, err := os.Stat(file.Path); err != nil {
			t.Fatalf("missing uploaded file: %v", err)
		}
	}
}

func TestFolderPickerAcceptsAReliableManualPath(t *testing.T) {
	h := newHarness(t)
	dest := harnessDir(t)
	body, _ := json.Marshal(map[string]string{"path": dest})
	rec := h.local(http.MethodPost, "/api/folder", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("manual folder: %d %s", rec.Code, rec.Body.String())
	}
	h.server.cfgMu.RLock()
	saved := h.server.cfg.ReceiveFolder
	h.server.cfgMu.RUnlock()
	if saved != dest {
		t.Fatalf("folder = %q, want %q", saved, dest)
	}
}

func TestDiscardingAPartialSaveKeepsMovedDestinationFiles(t *testing.T) {
	destination := harnessDir(t)
	staging := harnessDir(t)
	saved := filepath.Join(destination, "already-saved.jpg")
	pending := filepath.Join(staging, "still-pending.jpg")
	if err := os.WriteFile(saved, []byte("saved"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pending, []byte("pending"), 0o644); err != nil {
		t.Fatal(err)
	}

	removeStaged(inbox.Request{Files: []inbox.File{
		{Name: "already-saved.jpg", Path: saved, Permanent: true},
		{Name: "still-pending.jpg", Path: pending},
	}})

	if _, err := os.Stat(saved); err != nil {
		t.Fatalf("a file already moved to the destination must survive discard: %v", err)
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a staged file should be removed, got %v", err)
	}
}
