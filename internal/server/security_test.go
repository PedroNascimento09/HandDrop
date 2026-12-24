package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/trust"
)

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

func TestSecurityHeaders(t *testing.T) {
	h := newHarness(t)
	rec := h.request(http.MethodGet, "/health", nil, nil)

	for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if rec.Header().Get(header) == "" {
			t.Fatalf("missing header %s", header)
		}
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
	// Fill the map directly: fail() now shares a global ceiling, so 600
	// immediate wrong PINs would stop at that ceiling before the map is
	// large enough to exercise the stale-entry prune below.
	now := time.Now()
	budget.mu.Lock()
	for index := 0; index < 600; index++ {
		budget.attempts[fmt.Sprintf("phone-%d", index)] = &pinAttempt{last: now}
	}
	budget.mu.Unlock()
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
