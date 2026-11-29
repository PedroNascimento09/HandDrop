package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func multipartBody(t *testing.T, name string, data []byte) ([]byte, string) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func responseCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("response did not set the %s cookie", name)
	return nil
}

func phoneSend(t *testing.T, h *harness) *http.Cookie {
	t.Helper()

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d", created.Code)
	}
	var code struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &code); err != nil {
		t.Fatalf("decode receive: %v", err)
	}

	body, contentType := multipartBody(t, "first.png", pngBytes)
	rec := h.request(http.MethodPost, "/r/"+code.ID+"/send", body, map[string]string{
		"Content-Type": contentType,
		"X-Device":     "iPhone",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("send: %d %s", rec.Code, rec.Body.String())
	}

	var sent struct {
		Connected bool `json:"connected"`
		Count     int  `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sent); err != nil {
		t.Fatalf("decode send: %v", err)
	}
	if !sent.Connected || sent.Count != 1 {
		t.Fatalf("send reply = %+v", sent)
	}

	cookie := responseCookie(t, rec, phoneCookie)
	if !cookie.HttpOnly {
		t.Fatal("the phone cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("the phone cookie must be SameSite=Lax")
	}
	if cookie.MaxAge <= 0 {
		t.Fatal("the phone cookie must outlive the browser session")
	}
	return cookie
}

func TestPhoneLinksAfterReceiveAndSendsWithoutQR(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)

	info := h.requestWithCookie(http.MethodGet, "/api/phone", nil, nil, cookie)
	if info.Code != http.StatusOK {
		t.Fatalf("phone info: %d", info.Code)
	}
	var status struct {
		Paired bool   `json:"paired"`
		Label  string `json:"label"`
	}
	if err := json.Unmarshal(info.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode info: %v", err)
	}
	if !status.Paired || status.Label != "iPhone" {
		t.Fatalf("phone info = %+v", status)
	}
	if strings.Contains(info.Body.String(), "\"path\"") {
		t.Fatal("the public phone info leaked a path")
	}

	// A second, different photo through the stable page: no receive code.
	body, contentType := multipartBody(t, "second.png", append(append([]byte{}, pngBytes...), 1))
	upload := h.requestWithCookie(http.MethodPost, "/api/phone/upload", body, map[string]string{
		"Content-Type": contentType,
	}, cookie)
	if upload.Code != http.StatusOK {
		t.Fatalf("phone upload: %d %s", upload.Code, upload.Body.String())
	}
	var uploaded struct {
		Count   int `json:"count"`
		Already int `json:"already"`
	}
	if err := json.Unmarshal(upload.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if uploaded.Count != 1 || uploaded.Already != 0 {
		t.Fatalf("upload reply = %+v", uploaded)
	}

	// Only the PC sees the local path, and only once.
	inbox := h.local(http.MethodGet, "/api/phone/inbox", nil, nil)
	if inbox.Code != http.StatusOK {
		t.Fatalf("inbox: %d", inbox.Code)
	}
	var arrival struct {
		Count int `json:"count"`
		Files []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(inbox.Body.Bytes(), &arrival); err != nil {
		t.Fatalf("decode inbox: %v", err)
	}
	if arrival.Count != 1 || len(arrival.Files) != 1 || arrival.Files[0].Path == "" {
		t.Fatalf("inbox = %+v", arrival)
	}
	again := h.local(http.MethodGet, "/api/phone/inbox", nil, nil)
	var empty struct {
		Count int `json:"count"`
	}
	json.Unmarshal(again.Body.Bytes(), &empty)
	if empty.Count != 0 {
		t.Fatalf("the inbox did not drain: %+v", empty)
	}

	// The phone's page only sees the result, never the local path.
	received := h.local(http.MethodGet, "/api/state", nil, nil)
	if received.Code != http.StatusOK {
		t.Fatalf("state: %d", received.Code)
	}

	// A session reset must not unlink the owner's phone: it can still send.
	reset := h.local(http.MethodPost, "/api/share/reset", nil, nil)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset: %d", reset.Code)
	}
	afterReset := h.requestWithCookie(http.MethodGet, "/api/phone", nil, nil, cookie)
	if afterReset.Code != http.StatusOK || !strings.Contains(afterReset.Body.String(), "\"paired\":true") {
		t.Fatalf("pairing did not survive a session reset: %s", afterReset.Body.String())
	}
}

func TestPhoneCanBeRevokedAndForgetItself(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)

	list := h.local(http.MethodGet, "/api/pairs", nil, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("pairs: %d", list.Code)
	}
	var pairs struct {
		Count int `json:"count"`
		Pairs []struct {
			ID string `json:"id"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &pairs); err != nil {
		t.Fatalf("decode pairs: %v", err)
	}
	if pairs.Count != 1 || len(pairs.Pairs) != 1 {
		t.Fatalf("pairs = %+v", pairs)
	}
	if strings.Contains(list.Body.String(), "\"path\"") || strings.Contains(list.Body.String(), "\"hash\"") {
		t.Fatal("the pair list leaked a secret")
	}

	removed := h.local(http.MethodDelete, "/api/pairs/"+pairs.Pairs[0].ID, nil, nil)
	if removed.Code != http.StatusOK {
		t.Fatalf("revoke: %d", removed.Code)
	}

	body, contentType := multipartBody(t, "after-revoke.png", append(append([]byte{}, pngBytes...), 2))
	upload := h.requestWithCookie(http.MethodPost, "/api/phone/upload", body, map[string]string{
		"Content-Type": contentType,
	}, cookie)
	if upload.Code != http.StatusUnauthorized {
		t.Fatalf("revoked upload = %d", upload.Code)
	}

	// A fresh link can forget itself from the phone.
	second := phoneSend(t, h)
	forget := h.requestWithCookie(http.MethodPost, "/api/phone/forget", nil, nil, second)
	if forget.Code != http.StatusOK {
		t.Fatalf("forget: %d", forget.Code)
	}
	if got := responseCookie(t, forget, phoneCookie); got.MaxAge >= 0 {
		t.Fatalf("forget did not expire the cookie: %+v", got)
	}
}

// TestChangingPINUnlinksRememberedPhones: the UI promises that a new PIN
// unlinks remembered phones. The server has to make that true, not just clear
// the browser trust cookie.
func TestChangingPINUnlinksRememberedPhones(t *testing.T) {
	h := newHarness(t)
	cookie := phoneSend(t, h)

	before := h.local(http.MethodGet, "/api/pairs", nil, nil)
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"count":1`) {
		t.Fatalf("pair was not remembered: %d %s", before.Code, before.Body.String())
	}

	pin, _ := json.Marshal(map[string]string{"pin": "864209"})
	if saved := h.local(http.MethodPost, "/api/settings", pin, jsonHeader()); saved.Code != http.StatusOK {
		t.Fatalf("change PIN: %d %s", saved.Code, saved.Body.String())
	}

	after := h.local(http.MethodGet, "/api/pairs", nil, nil)
	if after.Code != http.StatusOK || !strings.Contains(after.Body.String(), `"count":0`) {
		t.Fatalf("a PIN change kept remembered phones: %d %s", after.Code, after.Body.String())
	}

	info := h.requestWithCookie(http.MethodGet, "/api/phone", nil, nil, cookie)
	if info.Code != http.StatusOK || !strings.Contains(info.Body.String(), `"paired":false`) {
		t.Fatalf("the old phone still looked paired after the PIN change: %s", info.Body.String())
	}
	body, contentType := multipartBody(t, "after-pin.png", append(append([]byte{}, pngBytes...), 3))
	upload := h.requestWithCookie(http.MethodPost, "/api/phone/upload", body, map[string]string{
		"Content-Type": contentType,
	}, cookie)
	if upload.Code != http.StatusUnauthorized {
		t.Fatalf("the old phone cookie still uploaded after the PIN change: %d", upload.Code)
	}
}

func TestPhoneRoutesRejectUnknownAndNonLocalCallers(t *testing.T) {
	h := newHarness(t)

	if rec := h.request(http.MethodPost, "/api/phone/upload", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload without a cookie = %d", rec.Code)
	}
	stranger := &http.Cookie{Name: phoneCookie, Value: "not-a-real-token"}
	if rec := h.requestWithCookie(http.MethodGet, "/api/phone", nil, nil, stranger); !strings.Contains(rec.Body.String(), "\"paired\":false") {
		t.Fatalf("a stranger looked paired: %s", rec.Body.String())
	}
	if rec := h.requestWithCookie(http.MethodPost, "/api/phone/upload", nil, nil, stranger); rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload with a fake cookie = %d", rec.Code)
	}

	if rec := h.request(http.MethodGet, "/api/phone/inbox", nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("the inbox accepted a LAN caller: %d", rec.Code)
	}
	if rec := h.request(http.MethodGet, "/api/pairs", nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("the pair list accepted a LAN caller: %d", rec.Code)
	}

	page := h.request(http.MethodGet, "/phone", nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("phone page = %d %q", page.Code, page.Header().Get("Content-Type"))
	}
	script := h.request(http.MethodGet, "/phone.js", nil, nil)
	if script.Code != http.StatusOK || !strings.Contains(script.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("phone script = %d %q", script.Code, script.Header().Get("Content-Type"))
	}
	manifest := h.request(http.MethodGet, "/phone.webmanifest", nil, nil)
	if manifest.Code != http.StatusOK || !strings.Contains(manifest.Header().Get("Content-Type"), "manifest") {
		t.Fatalf("phone manifest = %d %q", manifest.Code, manifest.Header().Get("Content-Type"))
	}
}
