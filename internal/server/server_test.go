package server

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/drops"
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

func TestDropZipRoundTripAndRange(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	first := []byte("first-photo-bytes")
	second := []byte("second-photo-bytes")
	if err := os.WriteFile(filepath.Join(dir, "one.jpg"), first, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.jpg"), second, 0o644); err != nil {
		t.Fatal(err)
	}

	id := "zip-test"
	h.server.drops.Add(id, []drops.File{
		{ID: "one.jpg", Name: "one.jpg", Path: filepath.Join(dir, "one.jpg"), Size: int64(len(first)), Type: "image/jpeg"},
		{ID: "two.jpg", Name: "two.jpg", Path: filepath.Join(dir, "two.jpg"), Size: int64(len(second)), Type: "image/jpeg"},
	})

	rec := h.local(http.MethodGet, "/d/"+id+"/zip", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content type = %q", got)
	}

	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if len(reader.File) != 2 {
		t.Fatalf("zip has %d files", len(reader.File))
	}
	want := map[string]string{"one.jpg": string(first), "two.jpg": string(second)}
	for _, entry := range reader.File {
		body, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want[entry.Name] {
			t.Fatalf("%s = %q, want %q", entry.Name, data, want[entry.Name])
		}
	}

	rangeRec := h.local(http.MethodGet, "/d/"+id+"/zip", nil, map[string]string{"Range": "bytes=0-9"})
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d", rangeRec.Code)
	}
	if got := rangeRec.Header().Get("Content-Range"); !strings.HasPrefix(got, "bytes 0-9/") {
		t.Fatalf("content-range = %q", got)
	}
	if rangeRec.Body.Len() != 10 {
		t.Fatalf("range body = %d bytes", rangeRec.Body.Len())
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

func TestPinExchangeAndRateLimit(t *testing.T) {
	h := newHarness(t)

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	rec := h.request(http.MethodPost, "/api/pin", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with correct pin, got %d", rec.Code)
	}

	var payload map[string]any
	json.Unmarshal(rec.Body.Bytes(), &payload)
	if payload["token"] != h.sess.Token() {
		t.Fatal("pin exchange did not return the session token")
	}

	h.deviceCookie(t, rec)

	fresh := newHarness(t)
	wrong, _ := json.Marshal(map[string]string{"pin": "000000"})
	// Five wrong tries is the budget, and the fifth answer is the cooldown
	// itself — the same shape the QR gates use, since both spend from one
	// per-phone allowance.
	for i := 0; i < 5; i++ {
		code := fresh.request(http.MethodPost, "/api/pin", wrong, jsonHeader()).Code
		want := http.StatusUnauthorized
		if i == 4 {
			want = http.StatusTooManyRequests
		}
		if code != want {
			t.Fatalf("attempt %d: expected %d, got %d", i+1, want, code)
		}
	}
}

func TestPinExchangeSetsAnHttpOnlySessionCookie(t *testing.T) {
	h := newHarness(t)
	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	rec := h.request(http.MethodPost, "/api/pin", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("pin exchange: %d", rec.Code)
	}

	var cookie *http.Cookie
	for _, candidate := range rec.Result().Cookies() {
		if candidate.Name == sessionCookie {
			cookie = candidate
		}
	}
	if cookie == nil || cookie.Value == "" {
		t.Fatal("pin exchange did not set a session cookie")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe session cookie: %+v", cookie)
	}

	files := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie)
	if files.Code != http.StatusOK {
		t.Fatalf("session cookie did not authorize /api/files: %d", files.Code)
	}
	unknown := h.requestWithCookie(http.MethodGet, "/api/session", nil, nil, &http.Cookie{Name: sessionCookie, Value: "not-a-token"})
	if unknown.Code != http.StatusOK {
		t.Fatalf("session status should still describe an unknown visitor: %d", unknown.Code)
	}
	var payload map[string]any
	json.Unmarshal(unknown.Body.Bytes(), &payload)
	if payload["token"] != nil {
		t.Fatal("an invalid session cookie received a token")
	}
}

func TestSecurityModeGatesSessionFilesAndUploads(t *testing.T) {
	h := newHarness(t)
	h.server.security.Store(true)

	status := h.request(http.MethodGet, "/api/session?t="+h.sess.Token(), nil, nil)
	if status.Code != http.StatusOK {
		t.Fatalf("session status: %d", status.Code)
	}
	var before map[string]any
	json.Unmarshal(status.Body.Bytes(), &before)
	if before["token"] != nil {
		t.Fatal("security mode leaked the token before the PIN")
	}

	if code := h.request(http.MethodGet, "/api/files?t="+h.sess.Token(), nil, nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("security mode allowed /api/files without a PIN: %d", code)
	}
	if code := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), pngBytes, nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("security mode allowed /api/upload without a PIN: %d", code)
	}

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	unlock := h.request(http.MethodPost, "/api/pin", body, jsonHeader())
	if unlock.Code != http.StatusOK {
		t.Fatalf("PIN failed: %d", unlock.Code)
	}
	cookie := h.deviceCookie(t, unlock)

	if code := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie).Code; code != http.StatusOK {
		t.Fatalf("trusted device was blocked from files: %d", code)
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

func TestTrustedDeviceEntersWithoutPin(t *testing.T) {
	h := newHarness(t)

	anonymous := h.request(http.MethodGet, "/api/files", nil, nil)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without cookie, got %d", anonymous.Code)
	}

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	rec := h.request(http.MethodPost, "/api/pin", body, jsonHeader())
	cookie := h.deviceCookie(t, rec)

	if cookie.MaxAge < 29*24*3600 || cookie.MaxAge > 31*24*3600 {
		t.Fatalf("cookie must live for 30 days, got %d seconds", cookie.MaxAge)
	}

	known := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie)
	if known.Code != http.StatusOK {
		t.Fatalf("expected 200 with the trust cookie, got %d", known.Code)
	}

	sessionInfo := h.requestWithCookie(http.MethodGet, "/api/session", nil, nil, cookie)
	var info map[string]any
	json.Unmarshal(sessionInfo.Body.Bytes(), &info)
	if info["token"] != h.sess.Token() {
		t.Fatal("trusted device did not receive the session token")
	}
	if info["trusted"] != true {
		t.Fatalf("session response should flag the device as trusted: %v", info["trusted"])
	}

	upload := h.requestWithCookie(http.MethodPost, "/api/upload", pngBytes, map[string]string{
		"X-Device":   "iPhone",
		"X-Filename": "IMG_2.png",
	}, cookie)
	if upload.Code != http.StatusOK {
		t.Fatalf("trusted device could not upload: %d", upload.Code)
	}
}

func TestRememberDaysControlsCookieLifetime(t *testing.T) {
	h := newHarnessWith(t, nil, 7*24*time.Hour)

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	cookie := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", body, jsonHeader()))

	if want := 7 * 24 * 3600; cookie.MaxAge != want {
		t.Fatalf("cookie lifetime %d seconds, want %d", cookie.MaxAge, want)
	}
}

func TestExpiredTrustCookieIsRejected(t *testing.T) {
	h := newHarnessWith(t, nil, 40*time.Millisecond)

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	cookie := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", body, jsonHeader()))

	time.Sleep(70 * time.Millisecond)

	rec := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired cookie should be rejected, got %d", rec.Code)
	}
}

func TestSettingsChooseAccessPIN(t *testing.T) {
	h := newHarness(t)
	pin := "314159"
	if h.sess.Pin() == pin {
		pin = "271828"
	}

	body, _ := json.Marshal(map[string]any{"security_mode": true, "pin": pin})
	rec := h.local(http.MethodPost, "/api/settings", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("choose PIN: %d %s", rec.Code, rec.Body.String())
	}
	if h.sess.Pin() != pin {
		t.Fatalf("session PIN = %q, want %q", h.sess.Pin(), pin)
	}

	verify, _ := json.Marshal(map[string]string{"pin": pin})
	if checked := h.local(http.MethodPost, "/api/security/pin", verify, jsonHeader()); checked.Code != http.StatusOK {
		t.Fatalf("the chosen PIN did not unlock: %d", checked.Code)
	}

	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if loaded.SecurityPIN != "" || loaded.SecurityPINHash == "" || loaded.SecurityPINSalt == "" || !loaded.SecurityMode {
		t.Fatalf("PIN/security mode did not persist as a hash: %+v", loaded)
	}
	if !config.VerifyPIN(pin, loaded.SecurityPINSalt, loaded.SecurityPINHash) {
		t.Fatal("the persisted PIN hash did not verify")
	}

	invalid, _ := json.Marshal(map[string]string{"pin": "12345"})
	if refused := h.local(http.MethodPost, "/api/settings", invalid, jsonHeader()); refused.Code != http.StatusBadRequest {
		t.Fatalf("short PIN must be refused, got %d", refused.Code)
	}
	if h.sess.Pin() != pin {
		t.Fatal("a refused PIN changed the session")
	}
}

func TestSettingsNormalizesAndConflictsHotkeys(t *testing.T) {
	h := newHarness(t)

	body, _ := json.Marshal(map[string]string{"hotkey": "alt+ctrl+s"})
	rec := h.local(http.MethodPost, "/api/settings", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("save hotkey: %d %s", rec.Code, rec.Body.String())
	}
	var reply map[string]any
	json.Unmarshal(rec.Body.Bytes(), &reply)
	if reply["hotkey"] != "Ctrl+Alt+S" {
		t.Fatalf("hotkey was not canonicalized: %v", reply["hotkey"])
	}

	conflict, _ := json.Marshal(map[string]string{"receive_hotkey": "Ctrl+Alt+S"})
	if refused := h.local(http.MethodPost, "/api/settings", conflict, jsonHeader()); refused.Code != http.StatusBadRequest {
		t.Fatalf("duplicate shortcut must be refused, got %d", refused.Code)
	}
	invalid, _ := json.Marshal(map[string]string{"hotkey": "S"})
	if refused := h.local(http.MethodPost, "/api/settings", invalid, jsonHeader()); refused.Code != http.StatusBadRequest {
		t.Fatalf("bare key must be refused, got %d", refused.Code)
	}
}

func TestSettingsRejectsHotkeysTheTrayCannotRegister(t *testing.T) {
	h := newHarness(t)
	var calls [][2]string
	h.server.SetHotkeyUpdater(func(send, receive string) error {
		calls = append(calls, [2]string{send, receive})
		return nil
	})

	body, _ := json.Marshal(map[string]string{"hotkey": "alt+ctrl+k"})
	if saved := h.local(http.MethodPost, "/api/settings", body, jsonHeader()); saved.Code != http.StatusOK {
		t.Fatalf("save hotkey: %d %s", saved.Code, saved.Body.String())
	}
	if len(calls) != 1 || calls[0][0] != "Ctrl+Alt+K" {
		t.Fatalf("tray received %v, want the canonical send shortcut", calls)
	}

	h.server.SetHotkeyUpdater(func(send, receive string) error {
		return errors.New("Send shortcut " + send + " is already in use by another app")
	})
	conflict, _ := json.Marshal(map[string]string{"hotkey": "Ctrl+Alt+M"})
	if refused := h.local(http.MethodPost, "/api/settings", conflict, jsonHeader()); refused.Code != http.StatusConflict {
		t.Fatalf("occupied shortcut must be refused, got %d", refused.Code)
	}

	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if loaded.Hotkey != "Ctrl+Alt+K" {
		t.Fatalf("occupied shortcut was persisted: %q", loaded.Hotkey)
	}
}

func TestResetKillsEveryTrustedDevice(t *testing.T) {
	h := newHarness(t)

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	first := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", body, jsonHeader()))
	second := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", body, jsonHeader()))

	if h.server.TrustedDevices() != 2 {
		t.Fatalf("expected two trusted devices, got %d", h.server.TrustedDevices())
	}

	reset := h.local(http.MethodPost, "/api/share/reset", nil, nil)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset failed: %d", reset.Code)
	}

	for name, cookie := range map[string]*http.Cookie{"first": first, "second": second} {
		rec := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s cookie survived the reset: %d", name, rec.Code)
		}
	}

	if h.server.TrustedDevices() != 0 {
		t.Fatalf("trust store not cleared: %d", h.server.TrustedDevices())
	}
}

func TestForgetDeviceRemovesOnlyThatDevice(t *testing.T) {
	h := newHarness(t)

	body, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	cookie := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", body, jsonHeader()))

	rec := h.requestWithCookie(http.MethodPost, "/api/forget", nil, nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("forget failed: %d", rec.Code)
	}

	cleared := h.deviceCookie(t, rec)
	if cleared.MaxAge >= 0 {
		t.Fatalf("forget must expire the cookie, got MaxAge %d", cleared.MaxAge)
	}

	after := h.requestWithCookie(http.MethodGet, "/api/files", nil, nil, cookie)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("forgotten device still works: %d", after.Code)
	}
	if h.server.TrustedDevices() != 0 {
		t.Fatalf("device was not revoked: %d", h.server.TrustedDevices())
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

func TestReceivedTileIsSmallAndSeparateFromTheOriginal(t *testing.T) {
	h := newHarness(t)
	source := image.NewRGBA(image.Rect(0, 0, 900, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 900; x++ {
			source.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	var body bytes.Buffer
	if err := png.Encode(&body, source); err != nil {
		t.Fatalf("encode: %v", err)
	}
	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), body.Bytes(), map[string]string{
		"X-Device":   "Test phone",
		"X-Filename": "foto.png",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	received := h.sess.Received()
	if len(received) != 1 {
		t.Fatalf("received = %+v", received)
	}
	item := received[0]
	endpoint := "/received/" + url.PathEscape(item.ID)

	listing := h.local(http.MethodGet, "/api/received", nil, nil)
	if !strings.Contains(listing.Body.String(), "\"thumb\"") || !strings.Contains(listing.Body.String(), "?thumb=1") {
		t.Fatalf("the listing must advertise the small preview: %s", listing.Body.String())
	}
	small := h.local(http.MethodGet, endpoint+"?thumb=1", nil, nil)
	if small.Code != http.StatusOK || small.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("small preview: %d %s", small.Code, small.Header().Get("Content-Type"))
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(small.Body.Bytes()))
	if err != nil {
		t.Fatalf("small preview is not a jpeg: %v", err)
	}
	if config.Width > 320 || config.Height > 320 {
		t.Fatalf("small preview = %dx%d, want at most 320 px", config.Width, config.Height)
	}
	if bytes.Equal(small.Body.Bytes(), body.Bytes()) {
		t.Fatal("a tile must never serve the original upload")
	}
	large := h.local(http.MethodGet, endpoint+"?preview=1", nil, nil)
	if large.Code != http.StatusOK || bytes.Equal(small.Body.Bytes(), large.Body.Bytes()) {
		t.Fatal("the dedicated small preview should differ from the large preview")
	}
	// Both images came from one decode of the upload: the small one is served
	// from the tile the preview built, never cut a second time from the file.
	if stats := h.store.PreviewStats(); stats.TilesBuilt != 0 || stats.CacheHits < 1 {
		t.Fatalf("the small preview was rebuilt instead of reused: %+v", stats)
	}
}

func TestReceivedUploadQueuesTileWarmingAfterRegistration(t *testing.T) {
	h := newHarness(t)
	old := warmPaths
	defer func() { warmPaths = old }()
	var queued []string
	warmPaths = func(_ *storage.Store, paths []string) {
		queued = append(queued, paths...)
	}

	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), pngBytes, map[string]string{
		"X-Device":   "Test phone",
		"X-Filename": "warm.png",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	received := h.sess.Received()
	if len(received) != 1 {
		t.Fatalf("received = %+v", received)
	}
	if len(queued) != 1 || queued[0] != received[0].Path {
		t.Fatalf("warm queue = %v, want %q", queued, received[0].Path)
	}
}

func TestReceivedWarmPromotesVisibleIDsInOrderAndHidesPaths(t *testing.T) {
	h := newHarness(t)
	old := prioritizePaths
	defer func() { prioritizePaths = old }()
	var got []string
	prioritizePaths = func(_ *storage.Store, paths []string) {
		got = append(got, paths...)
	}
	root := harnessDir(t)
	first := filepath.Join(root, "first.png")
	second := filepath.Join(root, "second.png")
	h.sess.AddReceived(
		session.File{ID: "first", Name: "first.png", Path: first, Type: "image/png"},
		session.File{ID: "second", Name: "second.png", Path: second, Type: "image/png"},
	)
	body, _ := json.Marshal(map[string]any{"ids": []string{"second", "missing", "first", "second"}})
	rec := h.local(http.MethodPost, "/api/received/warm", body, jsonHeader())
	if rec.Code != http.StatusOK {
		t.Fatalf("warm visible: %d %s", rec.Code, rec.Body.String())
	}
	if fmt.Sprint(got) != fmt.Sprint([]string{second, first}) {
		t.Fatalf("priority paths = %v, want the two known IDs once each", got)
	}
	if strings.Contains(rec.Body.String(), root) {
		t.Fatalf("the visible warm reply leaked a local path: %s", rec.Body.String())
	}
}

func TestReceivedActionsUseTheExactLocalPathAndStayOnLoopback(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "Fotos João", "com espaço")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(folder, "imagem com açúcar e espaços.jpg")
	if err := os.WriteFile(target, jpegBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	id := filepath.Base(target)
	h.sess.AddReceived(session.File{
		ID: id, Name: id, Path: target, Size: int64(len(jpegBytes)), Type: "image/jpeg", At: time.Now(),
	})

	oldOpen, oldReveal := openTarget, revealTarget
	defer func() { openTarget, revealTarget = oldOpen, oldReveal }()
	var opened, revealed string
	openTarget = func(path string) error { opened = path; return nil }
	revealTarget = func(path string) error { revealed = path; return nil }

	endpoint := "/api/received/" + url.PathEscape(id)
	if rec := h.local(http.MethodPost, endpoint+"/open", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("open action: %d %s", rec.Code, rec.Body.String())
	}
	if opened != target {
		t.Fatalf("open received %q, want %q", opened, target)
	}
	if rec := h.local(http.MethodPost, endpoint+"/reveal", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("reveal action: %d %s", rec.Code, rec.Body.String())
	}
	if revealed != target {
		t.Fatalf("reveal received %q, want %q", revealed, target)
	}

	if rec := h.request(http.MethodPost, endpoint+"/open", nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("a remote request must not launch a local file: %d", rec.Code)
	}
	if rec := h.local(http.MethodPost, "/api/received/missing/open", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown ids must be 404, got %d", rec.Code)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	opened = ""
	if rec := h.local(http.MethodPost, endpoint+"/open", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a vanished file must be 404, got %d", rec.Code)
	}
	if opened != "" {
		t.Fatal("a vanished file must not launch anything")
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

func TestDropIsOneScreenshotWithItsOwnLink(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, "print do ecrã.png", pngBytes)
	rec := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", rec.Code, rec.Body.String())
	}

	var created map[string]any
	json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatal("drop has no id")
	}
	if created["count"] != float64(1) {
		t.Fatalf("unexpected count: %v", created["count"])
	}
	link, _ := created["url"].(string)
	if !strings.HasSuffix(link, "/d/"+id) {
		t.Fatalf("drop url must carry its own token, got %q", link)
	}

	page := h.request(http.MethodGet, "/d/"+id, nil, nil)
	// The save label is computed per device at runtime; the page must carry
	// the control and the hand-off title, not a hard-coded native-share label.
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="save"`) ||
		!strings.Contains(page.Body.String(), "HandDrop — Save photos") {
		t.Fatalf("drop page missing: %d", page.Code)
	}

	state := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	if !strings.Contains(state.Body.String(), "print-do-ecr.png") || !strings.Contains(state.Body.String(), "\"count\":1") {
		t.Fatalf("state does not name the photo: %s", state.Body.String())
	}

	photo := h.request(http.MethodGet, "/d/"+id+"/photo", nil, nil)
	if photo.Code != http.StatusOK || !bytes.Equal(photo.Body.Bytes(), pngBytes) {
		t.Fatalf("photo download: %d (%d bytes)", photo.Code, photo.Body.Len())
	}

	claim := h.request(http.MethodPost, "/d/"+id+"/claim", nil, nil)
	if claim.Code != http.StatusOK {
		t.Fatalf("claim: %d", claim.Code)
	}

	// A second screenshot must not be reachable through the first link.
	other, _ := multipartPhoto(t, "outra.png", pngBytes)
	second := h.local(http.MethodPost, "/api/drop", other, map[string]string{"Content-Type": contentType})
	var secondBody map[string]any
	json.Unmarshal(second.Body.Bytes(), &secondBody)
	if secondBody["id"] == id {
		t.Fatal("two screenshots shared a link")
	}

	discard := h.request(http.MethodPost, "/d/"+id+"/discard", nil, nil)
	if discard.Code != http.StatusOK {
		t.Fatalf("discard: %d", discard.Code)
	}
	if gone := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("discarded link still answers: %d", gone.Code)
	}
	if gone := h.request(http.MethodGet, "/d/"+id+"/photo", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("discarded photo still answers: %d", gone.Code)
	}
}

// The phone discards the photo on screen, not the whole transfer: the rest of
// the batch must stay listed and downloadable, and discarding the last photo
// ends the batch instead of returning a 500 from an empty file list.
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

func TestDropCreationIsLoopbackOnly(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, "print.png", pngBytes)
	rec := h.request(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote clients must not create drops: %d", rec.Code)
	}
}

func TestDropCarriesWholeSelectionAndServesEachPhoto(t *testing.T) {
	h := newHarness(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	for _, name := range []string{"primeira.png", "segunda.png"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		part.Write(pngBytes)
	}
	writer.Close()

	created := h.local(http.MethodPost, "/api/drop", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create multi drop: %d %s", created.Code, created.Body.String())
	}

	var body struct {
		ID    string `json:"id"`
		URL   string `json:"url"`
		QR    string `json:"qr"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatalf("drop response: %v", err)
	}
	if body.ID == "" || body.Count != 2 {
		t.Fatalf("expected one link for two photos, got %+v", body)
	}
	if body.QR != "/d/"+body.ID+"/qr.png" {
		t.Fatalf("drop qr path: %q", body.QR)
	}

	state := h.request(http.MethodGet, "/d/"+body.ID+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	var detail struct {
		Files []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"files"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &detail); err != nil {
		t.Fatalf("state json: %v", err)
	}
	if len(detail.Files) != 2 || detail.Files[0].Name != "primeira.png" || detail.Files[1].Name != "segunda.png" {
		t.Fatalf("the phone needs both photos: %+v", detail.Files)
	}

	for index := range detail.Files {
		rec := h.request(http.MethodGet, fmt.Sprintf("/d/%s/photo?i=%d", body.ID, index), nil, nil)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("photo %d: %d (%d bytes)", index, rec.Code, rec.Body.Len())
		}
	}

	bad := h.request(http.MethodGet, "/d/"+body.ID+"/photo?i=9", nil, nil)
	if bad.Code != http.StatusNotFound {
		t.Fatalf("unknown photo must be 404, got %d", bad.Code)
	}

	qr := h.request(http.MethodGet, body.QR, nil, nil)
	if qr.Code != http.StatusOK || qr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("drop qr: %d %q", qr.Code, qr.Header().Get("Content-Type"))
	}
}

func TestDropAssetsAreServed(t *testing.T) {
	h := newHarness(t)

	for path, wantType := range map[string]string{
		"/drop.css": "text/css; charset=utf-8",
		"/drop.js":  "text/javascript; charset=utf-8",
	} {
		rec := h.request(http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if rec.Header().Get("Content-Type") != wantType {
			t.Fatalf("%s content type: %q", path, rec.Header().Get("Content-Type"))
		}
	}
}

// The PC card must not guess the handshake from a timer. Its status follows
// the same code the phone used, from waiting to connected to the save handoff.
func TestDropConnectionPhaseFollowsTheHandshake(t *testing.T) {
	h := newHarness(t)
	form, contentType := multipartPhoto(t, "phase.png", pngBytes)
	created := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if created.Code != http.StatusOK {
		t.Fatalf("create drop: %d %s", created.Code, created.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil || body.ID == "" {
		t.Fatalf("drop id: %v %s", err, created.Body.String())
	}

	phase := func() (string, string) {
		rec := h.local(http.MethodGet, "/api/drop/"+body.ID+"/status", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("drop status: %d %s", rec.Code, rec.Body.String())
		}
		var status struct {
			Connection struct {
				Phase     string `json:"phase"`
				Transport string `json:"transport"`
			} `json:"connection"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("drop status json: %v", err)
		}
		return status.Connection.Phase, status.Connection.Transport
	}

	if got, transport := phase(); got != "waiting" || transport != "" {
		t.Fatalf("fresh drop = %q / %q, want waiting without a transport", got, transport)
	}
	if scanned := h.request(http.MethodPost, "/d/"+body.ID+"/scan", nil, nil); scanned.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", scanned.Code, scanned.Body.String())
	}
	if got, transport := phase(); got != "connected" || transport != "local" {
		t.Fatalf("scanned drop = %q / %q, want connected over local", got, transport)
	}
	if claimed := h.request(http.MethodPost, "/d/"+body.ID+"/claim", nil, nil); claimed.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", claimed.Code, claimed.Body.String())
	}
	if got, transport := phase(); got != "handoff" || transport != "local" {
		t.Fatalf("claimed drop = %q / %q, want handoff over local", got, transport)
	}
	if delivered := h.request(http.MethodPost, "/d/"+body.ID+"/done", nil, nil); delivered.Code != http.StatusOK {
		t.Fatalf("done: %d %s", delivered.Code, delivered.Body.String())
	}
	if got, transport := phase(); got != "done" || transport != "local" {
		t.Fatalf("delivered drop = %q / %q, want done over local", got, transport)
	}
}

func TestReceiveQRRoundTrip(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d %s", created.Code, created.Body.String())
	}

	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)
	link, _ := body["url"].(string)
	if id == "" || !strings.HasSuffix(link, "/r/"+id) {
		t.Fatalf("receive code must carry its own token, got %q", link)
	}
	if body["expiresAt"] == nil {
		t.Fatal("receive code has no deadline")
	}
	fresh := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
	if !strings.Contains(fresh.Body.String(), "\"phase\":\"waiting\"") {
		t.Fatalf("fresh receive connection did not wait: %s", fresh.Body.String())
	}

	page := h.request(http.MethodGet, "/r/"+id, nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Send photos") {
		t.Fatalf("receive page missing: %d", page.Code)
	}

	state := h.request(http.MethodGet, "/r/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), "\"open\"") {
		t.Fatalf("fresh receive state: %d %s", state.Code, state.Body.String())
	}
	if !strings.Contains(state.Body.String(), "\"phase\":\"connected\"") ||
		!strings.Contains(state.Body.String(), "\"transport\":\"local\"") {
		t.Fatalf("opened receive connection did not become local: %s", state.Body.String())
	}

	qr := h.local(http.MethodGet, "/api/receive/"+id+"/qr.png", nil, nil)
	if qr.Code != http.StatusOK || qr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("receive qr: %d %q", qr.Code, qr.Header().Get("Content-Type"))
	}

	form, contentType := multipartPhoto(t, "IMG_9001.png", pngBytes)
	sent := h.request(http.MethodPost, "/r/"+id+"/send", form, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "iPhone",
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("receive send: %d %s", sent.Code, sent.Body.String())
	}
	if !strings.Contains(sent.Body.String(), "\"count\":1") {
		t.Fatalf("send did not report the photo: %s", sent.Body.String())
	}

	poll := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
	if poll.Code != http.StatusOK || !strings.Contains(poll.Body.String(), "\"pending\"") {
		t.Fatalf("receive did not become pending: %d %s", poll.Code, poll.Body.String())
	}
	if !strings.Contains(poll.Body.String(), "\"phase\":\"ready\"") {
		t.Fatalf("received files did not reach the ready phase: %s", poll.Body.String())
	}

	var finished map[string]any
	if err := json.Unmarshal(poll.Body.Bytes(), &finished); err != nil {
		t.Fatalf("receive state is not json: %v", err)
	}
	files, ok := finished["files"].([]any)
	if !ok || len(files) != 1 {
		t.Fatalf("the PC card needs the received paths: %s", poll.Body.String())
	}
	first, ok := files[0].(map[string]any)
	if !ok || first["path"] == nil || first["preview"] == nil {
		t.Fatalf("the PC pending view needs a path and preview: %v", first)
	}
	if thumb, _ := first["thumb"].(string); !strings.Contains(thumb, "thumb=1") {
		t.Fatalf("the PC pending view needs its small preview: %v", first)
	}
	if len(h.sess.Received()) != 0 {
		t.Fatal("staged photos must not appear in arrivals before Save")
	}

	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK || !strings.Contains(saved.Body.String(), "\"count\":1") {
		t.Fatalf("receive save: %d %s", saved.Code, saved.Body.String())
	}
	received := h.sess.Received()
	if len(received) != 1 {
		t.Fatalf("expected one received file after save, got %d", len(received))
	}
	if _, err := os.Stat(received[0].Path); err != nil {
		t.Fatalf("saved file is not on disk: %v", err)
	}

	shown := h.request(http.MethodGet, "/r/"+id+"/state", nil, nil)
	if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), "\"done\"") {
		t.Fatalf("page did not see the finished code: %d %s", shown.Code, shown.Body.String())
	}
	if strings.Contains(shown.Body.String(), "\"path\"") {
		t.Fatal("the phone page must never receive local file paths")
	}

	// One scan sends once; the same QR cannot be used by a second phone.
	again := h.request(http.MethodPost, "/r/"+id+"/send", form, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "Android",
	})
	if again.Code != http.StatusConflict {
		t.Fatalf("a spent receive code must answer 409, got %d", again.Code)
	}
	if len(h.sess.Received()) != 1 {
		t.Fatal("a second send must not duplicate the photo")
	}
}

func TestInterruptedReceiveUploadReopensTheCodeForRetry(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("receive code was not created")
	}

	// The first part is complete but the closing multipart boundary never
	// arrives: the equivalent of closing the browser or losing Wi-Fi.
	truncated, contentType := truncatedMultipartPhoto(t, "interrupted.png", pngBytes)
	sent := h.request(http.MethodPost, "/r/"+id+"/send", truncated, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "iPhone",
	})
	if sent.Code != http.StatusBadRequest {
		t.Fatalf("an interrupted upload must fail, got %d: %s", sent.Code, sent.Body.String())
	}
	var failure map[string]any
	json.Unmarshal(sent.Body.Bytes(), &failure)
	if failure["retryable"] != true || !strings.Contains(fmt.Sprint(failure["error"]), "interrupted") {
		t.Fatalf("interruption response is not actionable: %s", sent.Body.String())
	}
	if _, err := os.Stat(h.server.stagingDir(id)); !os.IsNotExist(err) {
		t.Fatalf("a refused partial upload left its staging folder behind: %v", err)
	}

	// The code must still be open, and the same phone can send the complete
	// batch without creating another QR code.
	state := h.local(http.MethodGet, "/api/receive/"+id, nil, nil)
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), "\"open\"") {
		t.Fatalf("interrupted retry lost the receive code: %d %s", state.Code, state.Body.String())
	}
	complete, completeType := multipartPhoto(t, "retried.png", pngBytes)
	retried := h.request(http.MethodPost, "/r/"+id+"/send", complete, map[string]string{
		"Content-Type": completeType,
		"X-Device":     "iPhone",
	})
	if retried.Code != http.StatusOK || !strings.Contains(retried.Body.String(), "\"count\":1") {
		t.Fatalf("the retry did not stage the photo: %d %s", retried.Code, retried.Body.String())
	}

	if discarded := h.local(http.MethodPost, "/api/receive/"+id+"/discard", nil, nil); discarded.Code != http.StatusOK {
		t.Fatalf("discard retried receive: %d", discarded.Code)
	}
}

func TestInterruptedLinkedPhoneUploadKeepsArrivedFilesAndRetriesSafely(t *testing.T) {
	h := newHarness(t)
	token, _, err := h.pairs.Issue("Test phone")
	if err != nil {
		t.Fatalf("pair phone: %v", err)
	}
	cookie := &http.Cookie{Name: phoneCookie, Value: token}

	truncated, contentType := truncatedBatchWithOneCompleteFile(t)
	sent := h.requestWithCookie(http.MethodPost, "/api/phone/upload", truncated, map[string]string{
		"Content-Type": contentType,
	}, cookie)
	if sent.Code != http.StatusBadRequest {
		t.Fatalf("interrupted phone upload must report the break, got %d: %s", sent.Code, sent.Body.String())
	}
	var failure map[string]any
	json.Unmarshal(sent.Body.Bytes(), &failure)
	if failure["retryable"] != true || failure["count"] != float64(1) {
		t.Fatalf("the phone was not told what arrived: %s", sent.Body.String())
	}
	if len(h.sess.Received()) != 1 {
		t.Fatalf("the complete file before the break was not kept: %d", len(h.sess.Received()))
	}
	if _, err := os.Stat(h.sess.Received()[0].Path); err != nil {
		t.Fatalf("the kept file is not on disk: %v", err)
	}

	// A retry of the same batch is safe: the duplicate is recognised and the
	// phone does not end up with two copies in the PC session.
	complete, completeType := multipartPhoto(t, "arrived.png", pngBytes)
	retried := h.requestWithCookie(http.MethodPost, "/api/phone/upload", complete, map[string]string{
		"Content-Type": completeType,
	}, cookie)
	if retried.Code != http.StatusOK {
		t.Fatalf("retry after an interrupted phone upload failed: %d %s", retried.Code, retried.Body.String())
	}
	if len(h.sess.Received()) != 1 {
		t.Fatalf("the retry duplicated the already-saved file: %d", len(h.sess.Received()))
	}
}

func TestReceiveAcceptsThousandSmallFilesInOneBatch(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("receive code was not created")
	}

	form, contentType := multipartSmallFiles(t, config.MaxBatchFiles)
	sent := h.request(http.MethodPost, "/r/"+id+"/send", form, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "Android",
	})
	if sent.Code != http.StatusOK {
		t.Fatalf("1,000-file batch was refused: %d %s", sent.Code, sent.Body.String())
	}
	if !strings.Contains(sent.Body.String(), fmt.Sprintf("\"count\":%d", config.MaxBatchFiles)) {
		t.Fatalf("1,000-file batch lost files: %s", sent.Body.String())
	}

	if discarded := h.local(http.MethodPost, "/api/receive/"+id+"/discard", nil, nil); discarded.Code != http.StatusOK {
		t.Fatalf("discard 1,000 files: %d", discarded.Code)
	}
}

func TestConcurrentLinkedPhoneUploadsStayIndependent(t *testing.T) {
	h := newHarness(t)
	token, _, err := h.pairs.Issue("Concurrent phone")
	if err != nil {
		t.Fatalf("pair phone: %v", err)
	}
	cookie := &http.Cookie{Name: phoneCookie, Value: token}

	const uploads = 16
	var wait sync.WaitGroup
	errors := make(chan string, uploads)
	for index := 0; index < uploads; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			payload := []byte(fmt.Sprintf("concurrent-%02d", index))
			form, contentType := multipartPhoto(t, fmt.Sprintf("parallel-%02d.txt", index), payload)
			rec := h.requestWithCookie(http.MethodPost, "/api/phone/upload", form, map[string]string{
				"Content-Type": contentType,
			}, cookie)
			if rec.Code != http.StatusOK {
				errors <- fmt.Sprintf("upload %d: %d %s", index, rec.Code, rec.Body.String())
			}
		}(index)
	}
	wait.Wait()
	close(errors)
	for failure := range errors {
		t.Error(failure)
	}
	if len(h.sess.Received()) != uploads {
		t.Fatalf("concurrent uploads lost files: got %d, want %d", len(h.sess.Received()), uploads)
	}
}

func TestUploadFailuresExplainDiskAndPermissionProblems(t *testing.T) {
	if status, message := uploadStatus(errUploadInterrupted), uploadMessage(errUploadInterrupted); status != http.StatusBadRequest || !strings.Contains(message, "interrupted") {
		t.Fatalf("interruption message: %d %q", status, message)
	}
	if status, message := uploadStatus(os.ErrPermission), uploadMessage(os.ErrPermission); status != http.StatusInternalServerError || !strings.Contains(message, "permissions") {
		t.Fatalf("permission message: %d %q", status, message)
	}
	disk := errors.New("write C:\\photos\\a.jpg: There is not enough space on the disk.")
	if status, message := uploadStatus(disk), uploadMessage(disk); status != http.StatusInsufficientStorage || !strings.Contains(message, "disk space") {
		t.Fatalf("disk-full message: %d %q", status, message)
	}
	if strings.Contains(uploadMessage(disk), "photos") {
		t.Fatal("a phone-facing error leaked a local path")
	}
}

func TestReceiveCreationIsLoopbackOnly(t *testing.T) {
	h := newHarness(t)

	if code := h.request(http.MethodPost, "/api/receive", nil, nil).Code; code != http.StatusForbidden {
		t.Fatalf("phones must not create receive codes: %d", code)
	}

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)

	if code := h.request(http.MethodGet, "/api/receive/"+id, nil, nil).Code; code != http.StatusForbidden {
		t.Fatalf("phones must not poll the PC card: %d", code)
	}
	if code := h.request(http.MethodGet, "/api/receive/"+id+"/qr.png", nil, nil).Code; code != http.StatusForbidden {
		t.Fatalf("phones must not read the PC qr endpoint: %d", code)
	}
}

func TestReceiveCodesAreDifferentAndExpire(t *testing.T) {
	h := newHarness(t)

	first := h.local(http.MethodPost, "/api/receive", nil, nil)
	second := h.local(http.MethodPost, "/api/receive", nil, nil)

	var a, b map[string]any
	json.Unmarshal(first.Body.Bytes(), &a)
	json.Unmarshal(second.Body.Bytes(), &b)
	if a["id"] == b["id"] {
		t.Fatal("two receive codes shared a token")
	}

	if gone := h.request(http.MethodGet, "/r/not-a-code/state", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("unknown codes must answer 410, got %d", gone.Code)
	}
	form, contentType := multipartPhoto(t, "IMG.png", pngBytes)
	if gone := h.request(http.MethodPost, "/r/not-a-code/send", form, map[string]string{"Content-Type": contentType}); gone.Code != http.StatusGone {
		t.Fatalf("unknown codes must not accept uploads, got %d", gone.Code)
	}
}

func TestReceiveAssetsAreServed(t *testing.T) {
	h := newHarness(t)

	for path, wantType := range map[string]string{
		"/receive.css": "text/css; charset=utf-8",
		"/receive.js":  "text/javascript; charset=utf-8",
		"/icon.svg":    "image/svg+xml",
		"/icon.png":    "image/png",
		"/hand.png":    "image/png",
	} {
		rec := h.request(http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if rec.Header().Get("Content-Type") != wantType {
			t.Fatalf("%s content type: %q", path, rec.Header().Get("Content-Type"))
		}
	}
}

func TestResetKillsDropsAndReceives(t *testing.T) {
	h := newHarness(t)

	form, contentType := multipartPhoto(t, "print.png", pngBytes)
	created := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)

	receive := h.local(http.MethodPost, "/api/receive", nil, nil)
	var receiveBody map[string]any
	json.Unmarshal(receive.Body.Bytes(), &receiveBody)
	receiveID, _ := receiveBody["id"].(string)

	if reset := h.local(http.MethodPost, "/api/share/reset", nil, nil); reset.Code != http.StatusOK {
		t.Fatalf("reset: %d", reset.Code)
	}
	if gone := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("drop survived the reset: %d", gone.Code)
	}
	if gone := h.local(http.MethodGet, "/api/receive/"+receiveID, nil, nil); gone.Code != http.StatusGone {
		t.Fatalf("receive code survived the reset: %d", gone.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newHarness(t)
	rec := h.request(http.MethodGet, "/health", nil, nil)

	for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if rec.Header().Get(header) == "" {
			t.Fatalf("missing header %s", header)
		}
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

func TestSecurityModeLocksBothDirectionsUntilPin(t *testing.T) {
	h := newHarness(t)
	h.server.security.Store(true)

	form, contentType := multipartPhoto(t, "print.png", pngBytes)
	drop := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	var created map[string]any
	json.Unmarshal(drop.Body.Bytes(), &created)
	dropID, _ := created["id"].(string)
	if dropID == "" {
		t.Fatal("drop was not created")
	}

	if locked := h.request(http.MethodGet, "/d/"+dropID+"/state", nil, nil); locked.Code != http.StatusUnauthorized {
		t.Fatalf("locked drop state: %d", locked.Code)
	}
	receive := h.local(http.MethodPost, "/api/receive", nil, nil)
	var receiveBody map[string]any
	json.Unmarshal(receive.Body.Bytes(), &receiveBody)
	receiveID, _ := receiveBody["id"].(string)

	// Opening the QR is allowed and visible to the PC, but it does not open
	// either gallery before the PIN.
	for _, target := range []string{"/d/" + dropID + "/scan", "/r/" + receiveID + "/scan"} {
		scanned := h.request(http.MethodPost, target, nil, nil)
		if scanned.Code != http.StatusOK {
			t.Fatalf("scan %s = %d: %s", target, scanned.Code, scanned.Body.String())
		}
	}
	if locked := h.request(http.MethodGet, "/r/"+receiveID+"/state", nil, nil); locked.Code != http.StatusUnauthorized {
		t.Fatalf("receive picker should wait for the PIN: %d", locked.Code)
	}
	status := h.local(http.MethodGet, "/api/drop/"+dropID+"/status", nil, nil)
	var dropStatus map[string]any
	json.Unmarshal(status.Body.Bytes(), &dropStatus)
	if dropStatus["scanned"] != true || dropStatus["security"] != true {
		t.Fatalf("the PC did not see the scan: %+v", dropStatus)
	}

	wrong, _ := json.Marshal(map[string]string{"pin": "000000"})
	if refused := h.request(http.MethodPost, "/d/"+dropID+"/unlock", wrong, jsonHeader()); refused.Code != http.StatusUnauthorized {
		t.Fatalf("wrong QR PIN must be refused: %d", refused.Code)
	}
	if refused := h.local(http.MethodPost, "/api/security/pin", wrong, jsonHeader()); refused.Code != http.StatusUnauthorized {
		t.Fatalf("wrong PC PIN must be refused: %d", refused.Code)
	}
	correct, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})
	if accepted := h.local(http.MethodPost, "/api/security/pin", correct, jsonHeader()); accepted.Code != http.StatusOK {
		t.Fatalf("correct PC PIN must unlock the Save dialog: %d", accepted.Code)
	}

	unlock := h.request(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader())
	if unlock.Code != http.StatusOK {
		t.Fatalf("pin was refused: %d %s", unlock.Code, unlock.Body.String())
	}
	cookie := h.deviceCookie(t, unlock)

	if state := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, cookie); state.Code != http.StatusOK {
		t.Fatalf("drop stayed locked after pin: %d", state.Code)
	}
	if photo := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/photo", nil, nil, cookie); photo.Code != http.StatusOK {
		t.Fatalf("the unlocked drop could not deliver its photo: %d", photo.Code)
	}

	// A trusted device cookie from the old global flow is not a key to this
	// transfer. Each phone must prove this exact code's PIN.
	global := h.deviceCookie(t, h.request(http.MethodPost, "/api/pin", correct, jsonHeader()))
	if state := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, global); state.Code != http.StatusUnauthorized {
		t.Fatalf("another trusted phone opened this drop: %d", state.Code)
	}
	if photo := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/photo", nil, nil, global); photo.Code != http.StatusUnauthorized {
		t.Fatalf("another trusted phone downloaded this drop: %d", photo.Code)
	}
	if state := h.requestWithCookie(http.MethodGet, "/r/"+receiveID+"/state", nil, nil, cookie); state.Code != http.StatusUnauthorized {
		t.Fatalf("the drop cookie unlocked the receive code: %d", state.Code)
	}

	// A second phone that knows the same PIN also joins the drop and keeps
	// its own trusted cookie. The first phone is not displaced.
	second := h.requestFrom(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader(), nil, "192.168.1.88:5555")
	if second.Code != http.StatusOK {
		t.Fatalf("a second phone was refused the same PIN: %d %s", second.Code, second.Body.String())
	}
	secondCookie := h.deviceCookie(t, second)
	if state := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, cookie); state.Code != http.StatusOK {
		t.Fatalf("the first phone lost access after a second joined: %d", state.Code)
	}
	if state := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, secondCookie); state.Code != http.StatusOK {
		t.Fatalf("the second phone could not open the drop: %d", state.Code)
	}
	status = h.local(http.MethodGet, "/api/drop/"+dropID+"/status", nil, nil)
	json.Unmarshal(status.Body.Bytes(), &dropStatus)
	if dropStatus["devices"] != float64(2) {
		t.Fatalf("the PC did not see both phones: %+v", dropStatus)
	}

	receiveUnlock := h.request(http.MethodPost, "/r/"+receiveID+"/unlock", correct, jsonHeader())
	if receiveUnlock.Code != http.StatusOK {
		t.Fatalf("receive pin was refused: %d %s", receiveUnlock.Code, receiveUnlock.Body.String())
	}
	receiveCookie := h.deviceCookie(t, receiveUnlock)
	if state := h.requestWithCookie(http.MethodGet, "/r/"+receiveID+"/state", nil, nil, receiveCookie); state.Code != http.StatusOK {
		t.Fatalf("receive picker stayed locked after pin: %d", state.Code)
	}
	sendBody, sendType := multipartPhoto(t, "secured.png", pngBytes)
	sent := h.requestWithCookie(http.MethodPost, "/r/"+receiveID+"/send", sendBody, map[string]string{
		"Content-Type": sendType,
		"X-Device":     "iPhone",
	}, receiveCookie)
	if sent.Code != http.StatusOK {
		t.Fatalf("the unlocked receive code refused photos: %d %s", sent.Code, sent.Body.String())
	}
}

func TestPINBlocksOnlyThePhoneThatFails(t *testing.T) {
	h := newHarness(t)
	h.server.security.Store(true)

	wrongPIN := "000000"
	if h.sess.Pin() == wrongPIN {
		wrongPIN = "111111"
	}
	wrong, _ := json.Marshal(map[string]string{"pin": wrongPIN})
	correct, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})

	form, contentType := multipartPhoto(t, "locked.png", pngBytes)
	drop := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	var created map[string]any
	json.Unmarshal(drop.Body.Bytes(), &created)
	dropID, _ := created["id"].(string)
	if scanned := h.request(http.MethodPost, "/d/"+dropID+"/scan", nil, nil); scanned.Code != http.StatusOK {
		t.Fatalf("scan drop: %d", scanned.Code)
	}

	for attempt := 1; attempt <= maxPINAttempts; attempt++ {
		refused := h.request(http.MethodPost, "/d/"+dropID+"/unlock", wrong, jsonHeader())
		want := http.StatusUnauthorized
		if attempt == maxPINAttempts {
			want = http.StatusTooManyRequests
		}
		if refused.Code != want {
			t.Fatalf("drop attempt %d = %d, want %d: %s", attempt, refused.Code, want, refused.Body.String())
		}
		if attempt < maxPINAttempts {
			var gate map[string]any
			json.Unmarshal(refused.Body.Bytes(), &gate)
			if int(gate["attempts_left"].(float64)) != maxPINAttempts-attempt {
				t.Fatalf("drop attempts left = %v", gate["attempts_left"])
			}
		}
	}

	if accepted := h.request(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader()); accepted.Code != http.StatusTooManyRequests {
		t.Fatalf("a blocked phone accepted the correct PIN: %d", accepted.Code)
	}
	state := h.local(http.MethodGet, "/api/drop/"+dropID+"/status", nil, nil)
	var status map[string]any
	json.Unmarshal(state.Body.Bytes(), &status)
	if status["unlocked"] != false || status["devices"] != float64(0) {
		t.Fatalf("one blocked phone locked the code: %+v", status)
	}
	if _, visible := status["locked"]; visible {
		t.Fatalf("the PC still exposes a global lock: %+v", status)
	}

	// Another phone from another address, with the same PIN, still joins.
	second := h.requestFrom(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader(), nil, "192.168.1.88:5555")
	if second.Code != http.StatusOK {
		t.Fatalf("a second phone was blocked by the first phone's failures: %d %s", second.Code, second.Body.String())
	}
	secondCookie := h.deviceCookie(t, second)
	if opened := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, secondCookie); opened.Code != http.StatusOK {
		t.Fatalf("the second phone could not open the drop: %d", opened.Code)
	}

	receive := h.local(http.MethodPost, "/api/receive", nil, nil)
	var receiveBody map[string]any
	json.Unmarshal(receive.Body.Bytes(), &receiveBody)
	receiveID, _ := receiveBody["id"].(string)
	if scanned := h.request(http.MethodPost, "/r/"+receiveID+"/scan", nil, nil); scanned.Code != http.StatusOK {
		t.Fatalf("scan receive: %d", scanned.Code)
	}
	blockedPhone := "192.168.1.90:5555"
	for attempt := 1; attempt <= maxPINAttempts; attempt++ {
		refused := h.requestFrom(http.MethodPost, "/r/"+receiveID+"/unlock", wrong, jsonHeader(), nil, blockedPhone)
		want := http.StatusUnauthorized
		if attempt == maxPINAttempts {
			want = http.StatusTooManyRequests
		}
		if refused.Code != want {
			t.Fatalf("receive attempt %d = %d, want %d: %s", attempt, refused.Code, want, refused.Body.String())
		}
	}
	pc := h.local(http.MethodGet, "/api/receive/"+receiveID, nil, nil)
	var pcState map[string]any
	json.Unmarshal(pc.Body.Bytes(), &pcState)
	if pcState["unlocked"] != false || pcState["devices"] != float64(0) {
		t.Fatalf("one blocked phone locked the receive code: %+v", pcState)
	}
	if _, visible := pcState["locked"]; visible {
		t.Fatalf("the PC still exposes a receive lock: %+v", pcState)
	}
	if accepted := h.requestFrom(http.MethodPost, "/r/"+receiveID+"/unlock", correct, jsonHeader(), nil, "192.168.1.91:5555"); accepted.Code != http.StatusOK {
		t.Fatalf("another phone could not unlock the receive code: %d %s", accepted.Code, accepted.Body.String())
	}
}

func TestPINBlocksOnlyThePhoneCookieAcrossOneIP(t *testing.T) {
	h := newHarness(t)
	h.server.security.Store(true)

	pin := h.sess.Pin()
	wrongPIN := "000000"
	if wrongPIN == pin {
		wrongPIN = "111111"
	}
	wrong, _ := json.Marshal(map[string]string{"pin": wrongPIN})
	correct, _ := json.Marshal(map[string]string{"pin": pin})

	form, contentType := multipartPhoto(t, "shared-ip.png", pngBytes)
	drop := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	var created map[string]any
	json.Unmarshal(drop.Body.Bytes(), &created)
	dropID, _ := created["id"].(string)
	if dropID == "" {
		t.Fatal("drop was not created")
	}

	// Both phones use the harness's default RemoteAddr, so A and B really do
	// share one IP. The signed cookies are what keep their budgets apart.
	scanA := h.request(http.MethodPost, "/d/"+dropID+"/scan", nil, nil)
	attemptA := h.pinAttemptCookie(t, scanA)

	for attempt := 1; attempt <= maxPINAttempts; attempt++ {
		refused := h.requestWithCookie(http.MethodPost, "/d/"+dropID+"/unlock", wrong, jsonHeader(), attemptA)
		want := http.StatusUnauthorized
		if attempt == maxPINAttempts {
			want = http.StatusTooManyRequests
		}
		if refused.Code != want {
			t.Fatalf("A attempt %d = %d, want %d: %s", attempt, refused.Code, want, refused.Body.String())
		}
	}

	if accepted := h.requestWithCookie(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader(), attemptA); accepted.Code != http.StatusTooManyRequests {
		t.Fatalf("A escaped its own block with the correct PIN: %d", accepted.Code)
	}
	// B is a new phone on the same IP and was not involved in A's failures.
	scanB := h.request(http.MethodPost, "/d/"+dropID+"/scan", nil, nil)
	attemptB := h.pinAttemptCookie(t, scanB)
	if attemptA.Value == attemptB.Value {
		t.Fatal("two phones on one IP received the same attempt cookie")
	}
	second := h.requestWithCookie(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader(), attemptB)
	if second.Code != http.StatusOK {
		t.Fatalf("B was blocked by A on the same IP: %d %s", second.Code, second.Body.String())
	}
	secondDevice := h.deviceCookie(t, second)
	if opened := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, secondDevice); opened.Code != http.StatusOK {
		t.Fatalf("B could not open the drop: %d", opened.Code)
	}
	if photo := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/photo", nil, nil, secondDevice); photo.Code != http.StatusOK {
		t.Fatalf("B could not download the drop photo: %d", photo.Code)
	}
	if blocked := h.requestWithCookie(http.MethodGet, "/d/"+dropID+"/state", nil, nil, attemptA); blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("A lost its own cooldown: %d", blocked.Code)
	}

	state := h.local(http.MethodGet, "/api/drop/"+dropID+"/status", nil, nil)
	var status map[string]any
	json.Unmarshal(state.Body.Bytes(), &status)
	if status["unlocked"] != true || status["devices"] != float64(1) {
		t.Fatalf("the PC did not see exactly B: %+v", status)
	}
	if _, visible := status["locked"]; visible {
		t.Fatalf("A's block leaked into the code: %+v", status)
	}
	if h.sess.Pin() != pin {
		t.Fatal("a failed phone changed the owner's PIN")
	}
}

func TestPINWithoutPhoneCookieFallsBackToIP(t *testing.T) {
	h := newHarness(t)
	h.server.security.Store(true)

	wrongPIN := "000000"
	if wrongPIN == h.sess.Pin() {
		wrongPIN = "111111"
	}
	wrong, _ := json.Marshal(map[string]string{"pin": wrongPIN})
	correct, _ := json.Marshal(map[string]string{"pin": h.sess.Pin()})

	form, contentType := multipartPhoto(t, "fallback.png", pngBytes)
	drop := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	var created map[string]any
	json.Unmarshal(drop.Body.Bytes(), &created)
	dropID, _ := created["id"].(string)

	for attempt := 1; attempt <= maxPINAttempts; attempt++ {
		refused := h.request(http.MethodPost, "/d/"+dropID+"/unlock", wrong, jsonHeader())
		want := http.StatusUnauthorized
		if attempt == maxPINAttempts {
			want = http.StatusTooManyRequests
		}
		if refused.Code != want {
			t.Fatalf("cookieless attempt %d = %d, want %d: %s", attempt, refused.Code, want, refused.Body.String())
		}
	}

	// A client that keeps no cookie still shares the fallback budget by IP.
	if accepted := h.request(http.MethodPost, "/d/"+dropID+"/unlock", correct, jsonHeader()); accepted.Code != http.StatusTooManyRequests {
		t.Fatalf("the IP fallback did not block a cookieless client: %d", accepted.Code)
	}
}

func TestSecurityModeNeedsAChosenPIN(t *testing.T) {
	h := newHarness(t)

	body, _ := json.Marshal(map[string]any{"security_mode": true})
	if refused := h.local(http.MethodPost, "/api/settings", body, jsonHeader()); refused.Code != http.StatusBadRequest {
		t.Fatalf("Security mode without a PIN = %d: %s", refused.Code, refused.Body.String())
	}
	state := h.local(http.MethodGet, "/api/state", nil, nil)
	var payload map[string]any
	json.Unmarshal(state.Body.Bytes(), &payload)
	if _, exposed := payload["pin"]; exposed {
		t.Fatal("the state endpoint exposed the Access PIN")
	}
	if payload["pin_set"] != false {
		t.Fatalf("pin_set should be false before choosing a PIN: %v", payload["pin_set"])
	}

	pin, _ := json.Marshal(map[string]any{"pin": "271828"})
	if saved := h.local(http.MethodPost, "/api/settings", pin, jsonHeader()); saved.Code != http.StatusOK {
		t.Fatalf("save PIN: %d %s", saved.Code, saved.Body.String())
	}
	if h.sess.Pin() != "271828" {
		t.Fatal("the chosen PIN did not reach the session")
	}
	enable, _ := json.Marshal(map[string]any{"security_mode": true})
	if enabled := h.local(http.MethodPost, "/api/settings", enable, jsonHeader()); enabled.Code != http.StatusOK {
		t.Fatalf("enable Security mode: %d %s", enabled.Code, enabled.Body.String())
	}
	if verify := h.local(http.MethodPost, "/api/security/pin", []byte(`{"pin":"271828"}`), jsonHeader()); verify.Code != http.StatusOK {
		t.Fatalf("the chosen PIN did not unlock: %d", verify.Code)
	}
}

func TestSecurityModeWithoutSavedPINStartsOff(t *testing.T) {
	cfg := config.Default()
	cfg.SecurityMode = true
	cfg.SecurityPIN = ""

	sess := session.New(cfg.DeviceName, time.Minute)
	store, err := storage.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pairs, err := pair.New(filepath.Join(t.TempDir(), "paired.json"), time.Hour)
	if err != nil {
		t.Fatalf("pairs: %v", err)
	}
	srv := New(cfg, sess, store, trust.New(time.Hour), pairs, "http://127.0.0.1:8778")
	t.Cleanup(func() { _ = srv.Close() })

	if srv.security.Load() {
		t.Fatal("Security mode started on with no chosen PIN")
	}
	if srv.pinSet() {
		t.Fatal("an unset PIN was reported as set")
	}
}

func TestReceiveUsesChosenFolderAndZip(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "escolhida")

	body, _ := json.Marshal(map[string]any{"folder": folder, "zip": true})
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
	second := append([]byte{}, pngBytes...)
	second[len(second)-1] = 8
	for index, name := range []string{"um.png", "dois.png"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("form: %v", err)
		}
		if index == 0 {
			part.Write(pngBytes)
		} else {
			part.Write(second)
		}
	}
	writer.Close()
	upload := h.request(http.MethodPost, "/r/"+id+"/send", form.Bytes(), map[string]string{
		"Content-Type": writer.FormDataContentType(),
		"X-Device":     "iPhone",
	})
	if upload.Code != http.StatusOK {
		t.Fatalf("send: %d %s", upload.Code, upload.Body.String())
	}
	var sent map[string]any
	json.Unmarshal(upload.Body.Bytes(), &sent)
	if sent["count"] != float64(2) {
		t.Fatalf("zip changed the photo count: %v", sent["count"])
	}

	if entries, err := os.ReadDir(folder); err == nil && len(entries) > 0 {
		t.Fatalf("staged files appeared in the chosen folder before Save: %v", entries)
	}
	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("receive save: %d %s", saved.Code, saved.Body.String())
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatalf("chosen folder: %v", err)
	}
	if len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".zip" {
		t.Fatalf("expected one archive in the chosen folder, got %v", entries)
	}

	archive, err := zip.OpenReader(filepath.Join(folder, entries[0].Name()))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer archive.Close()
	if len(archive.File) != 2 {
		t.Fatalf("archive has %d files, want 2", len(archive.File))
	}
	first, err := archive.File[0].Open()
	if err != nil {
		t.Fatalf("archive member: %v", err)
	}
	member, _ := io.ReadAll(first)
	first.Close()
	if !bytes.Equal(member, pngBytes) {
		t.Fatal("archive re-encoded the original")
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

func TestDropHEICSavesOriginalAndPreviewsJPEG(t *testing.T) {
	h := newHarnessWith(t, fakeConverter{}, 30*24*time.Hour)
	form, contentType := multipartPhoto(t, "IMG_7777.heic", heicBytes)
	created := h.local(http.MethodPost, "/api/drop", form, map[string]string{"Content-Type": contentType})
	if created.Code != http.StatusOK {
		t.Fatalf("create heic drop: %d %s", created.Code, created.Body.String())
	}
	var body map[string]any
	json.Unmarshal(created.Body.Bytes(), &body)
	id, _ := body["id"].(string)
	if id == "" {
		t.Fatal("drop id missing")
	}

	state := h.request(http.MethodGet, "/d/"+id+"/state", nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("drop state: %d", state.Code)
	}
	if !strings.Contains(state.Body.String(), "IMG_7777.heic") || !strings.Contains(state.Body.String(), "preview") || !strings.Contains(state.Body.String(), "jpeg") {
		t.Fatalf("state did not expose the original, its jpeg and its preview: %s", state.Body.String())
	}

	original := h.request(http.MethodGet, "/d/"+id+"/photo?i=0", nil, nil)
	if original.Code != http.StatusOK || !bytes.Equal(original.Body.Bytes(), heicBytes) {
		t.Fatal("the drop download is not the untouched original")
	}
	preview := h.request(http.MethodGet, "/d/"+id+"/photo?i=0&preview=1", nil, nil)
	if preview.Code != http.StatusOK || preview.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("preview: %d %s", preview.Code, preview.Header().Get("Content-Type"))
	}
	if !bytes.Equal(preview.Body.Bytes(), jpegBytes) {
		t.Fatal("preview is not the generated jpeg")
	}
	full := h.request(http.MethodGet, "/d/"+id+"/photo?i=0&jpeg=1", nil, nil)
	if full.Code != http.StatusOK || full.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("full jpeg: %d %s", full.Code, full.Header().Get("Content-Type"))
	}
	if !bytes.Equal(full.Body.Bytes(), jpegBytes) {
		t.Fatal("full jpeg is not the converted original")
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

func TestKeepAliveAndClearReceived(t *testing.T) {
	h := newHarness(t)
	if rec := h.local(http.MethodPost, "/api/keepalive", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("keepalive: %d", rec.Code)
	}
	h.sess.AddReceived(session.File{ID: "old.jpg", Name: "old.jpg"})
	if rec := h.local(http.MethodPost, "/api/received/clear", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("clear received: %d", rec.Code)
	}
	if len(h.sess.Received()) != 0 {
		t.Fatal("received list was not cleared")
	}
}

func TestSecurityPinIsRateLimited(t *testing.T) {
	h := newHarness(t)
	body := []byte(`{"pin":"000000"}`)
	for attempt := 0; attempt < 4; attempt++ {
		if rec := h.local(http.MethodPost, "/api/security/pin", body, jsonHeader()); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d", attempt+1, rec.Code)
		}
	}
	if rec := h.local(http.MethodPost, "/api/security/pin", body, jsonHeader()); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("fifth attempt: expected the cooldown, got %d", rec.Code)
	}
	if rec := h.local(http.MethodPost, "/api/security/pin", body, jsonHeader()); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("after the cooldown started: expected 429, got %d", rec.Code)
	}
}

// The PIN budget is the only limiter now, so this checks that its map stays
// bounded instead: a long-lived window must not grow one entry per phone that
// ever tried a PIN.
func TestPINBudgetDropsStaleEntries(t *testing.T) {
	budget := newPINAttempts()
	for index := 0; index < 600; index++ {
		budget.fail(fmt.Sprintf("phone-%d", index))
	}
	budget.mu.Lock()
	budget.attempts["old"] = &pinAttempt{last: time.Now().Add(-3 * pinBlockDuration)}
	budget.mu.Unlock()
	budget.status("one-more")
	budget.mu.Lock()
	_, stillThere := budget.attempts["old"]
	size := len(budget.attempts)
	budget.mu.Unlock()
	if stillThere {
		t.Fatal("a stale PIN budget entry was kept")
	}
	if size > 601 {
		t.Fatalf("PIN budget kept %d entries", size)
	}
}

func TestEmptyUploadIsRefused(t *testing.T) {
	h := newHarness(t)
	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), nil, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty upload = %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPlaceReceivedCanResumeAfterOneMove(t *testing.T) {
	h := newHarness(t)
	dest := harnessDir(t)
	source := harnessDir(t)
	one := filepath.Join(source, "one.jpg")
	missing := filepath.Join(source, "missing.jpg")
	if err := os.WriteFile(one, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := []session.File{
		{ID: "one.jpg", Name: "one.jpg", Path: one, Type: "image/jpeg"},
		{ID: "missing.jpg", Name: "missing.jpg", Path: missing, Type: "image/jpeg"},
	}
	var progress []session.File
	placed, _, _, err := h.server.placeReceived(files, dest, false, func(working []session.File) {
		progress = append([]session.File(nil), working...)
	})
	if err == nil || len(placed) != 1 || len(progress) != 2 {
		t.Fatalf("partial move = placed %d, progress %d, err %v", len(placed), len(progress), err)
	}
	if filepath.Dir(progress[0].Path) != dest {
		t.Fatalf("the successful file was not recorded in the destination: %s", progress[0].Path)
	}

	if err := os.WriteFile(missing, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	placed, _, _, err = h.server.placeReceived(progress, dest, false, nil)
	if err != nil || len(placed) != 2 {
		t.Fatalf("retry = placed %d, err %v", len(placed), err)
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

func TestReceiveSaveSkipsFilesAlreadyInTheDestination(t *testing.T) {
	h := newHarness(t)
	source := harnessDir(t)
	dest := harnessDir(t)

	if err := os.WriteFile(filepath.Join(dest, "holiday.jpg"), []byte("same bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(source, "IMG_0001.jpg")
	second := filepath.Join(source, "IMG_0002.jpg")
	if err := os.WriteFile(first, []byte("same bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("new bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	placed, cleanup, duplicates, err := h.server.placeReceived([]session.File{
		{ID: "IMG_0001.jpg", Name: "IMG_0001.jpg", Path: first, Type: "image/jpeg"},
		{ID: "IMG_0002.jpg", Name: "IMG_0002.jpg", Path: second, Type: "image/jpeg"},
	}, dest, false, nil)
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	if duplicates != 1 || len(placed) != 1 || placed[0].Name != "IMG_0002.jpg" {
		t.Fatalf("duplicates %d, placed %v", duplicates, placed)
	}
	if len(cleanup) != 1 || cleanup[0] != first {
		t.Fatalf("the staged duplicate should be offered for cleanup: %v", cleanup)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("destination should hold the existing photo and the new one, got %d entries", len(entries))
	}
}

func TestZipReceivedLeavesOriginalsUntilCleanup(t *testing.T) {
	h := newHarness(t)
	source := harnessDir(t)
	dest := harnessDir(t)
	one := filepath.Join(source, "one.jpg")
	if err := os.WriteFile(one, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	placed, cleanup, _, err := h.server.placeReceived([]session.File{{
		ID: "one.jpg", Name: "one.jpg", Path: one, Type: "image/jpeg",
	}}, dest, true, nil)
	if err != nil || len(placed) != 1 || len(cleanup) != 1 {
		t.Fatalf("zip = placed %d cleanup %d err %v", len(placed), len(cleanup), err)
	}
	if _, err := os.Stat(one); err != nil {
		t.Fatal("zip must not delete the original before commit")
	}
	if _, err := os.Stat(placed[0].Path); err != nil {
		t.Fatalf("archive was not created in the destination: %v", err)
	}
	for _, path := range cleanup {
		_ = os.Remove(path)
	}
	for _, file := range placed {
		_ = os.Remove(file.Path)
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
