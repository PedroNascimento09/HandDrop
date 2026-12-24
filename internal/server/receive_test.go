package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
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
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

func TestReceiveCodeLeavesTheDefaultFolderUncreated(t *testing.T) {
	h := newHarness(t)
	root := h.store.Root()
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the store created the default folder at startup: %v", err)
	}

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("receive code: %d %s", created.Code, created.Body.String())
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("creating a receive code created the default folder: %v", err)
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
	// The small image is scaled straight from the upload and the large preview
	// is only built when asked for; neither request decodes the photo twice
	// for the same cache entry.
	if stats := h.store.PreviewStats(); stats.TilesBuilt != 1 || stats.CacheHits < 1 {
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
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Send files") {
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

func TestReceiveUploadReportsEachStagedFile(t *testing.T) {
	h := newHarness(t)
	body, contentType := multipartSmallFiles(t, 2)
	req := httptest.NewRequest(http.MethodPost, "/api/receive/test/send", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Device", "Test phone")
	rec := httptest.NewRecorder()

	var progress []int
	saved, already, _, _, _, err := h.server.saveUploadsTo(rec, req, "Test phone", harnessDir(t), func(uploaded int) {
		progress = append(progress, uploaded)
	})
	if err != nil || len(saved) != 2 || already != 0 {
		t.Fatalf("upload saved %d (already %d), err %v, response %s", len(saved), already, err, rec.Body.String())
	}
	if len(progress) != 2 || progress[0] != 1 || progress[1] != 2 {
		t.Fatalf("staged progress = %v, want [1 2]", progress)
	}
}

func TestReceiveStateCarriesLiveProgress(t *testing.T) {
	h := newHarness(t)
	request, _ := h.server.inbox.Add()
	if _, ok := h.server.inbox.BeginExpected(request.ID, 3); !ok {
		t.Fatal("begin failed")
	}
	if !h.server.inbox.Progress(request.ID, 1) {
		t.Fatal("progress failed")
	}
	live, ok := h.server.inbox.Get(request.ID)
	if !ok {
		t.Fatal("live request disappeared")
	}
	payload := h.server.receiveStatePayload(live)
	if payload["count"] != 3 || payload["uploaded"] != 1 {
		t.Fatalf("live payload = %#v, want count 3 and uploaded 1", payload)
	}
}

// TestPhoneStateCarriesTheDesktopAggregate serves the real phone handler at
// three distinct progress points, compares it with the loopback endpoint, and
// proves an unchanged publish is a 304 without changing the body.
func TestPhoneStateCarriesTheDesktopAggregate(t *testing.T) {
	h := newHarness(t)

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	if created.Code != http.StatusOK {
		t.Fatalf("create receive: %d %s", created.Code, created.Body.String())
	}
	var code struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &code); err != nil || code.ID == "" {
		t.Fatalf("create receive body: %s", created.Body.String())
	}
	if scanned := h.request(http.MethodPost, "/r/"+code.ID+"/scan", nil, nil); scanned.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", scanned.Code, scanned.Body.String())
	}
	if _, ok := h.server.inbox.BeginExpected(code.ID, 5); !ok {
		t.Fatal("begin failed")
	}
	if !h.server.inbox.Progress(code.ID, 1) {
		t.Fatal("progress failed")
	}
	h.server.cfgMu.Lock()
	h.server.cfg.Paused = true
	h.server.cfgMu.Unlock()

	postPause := func(seq, percent, drains int, line string) {
		body, err := json.Marshal(map[string]any{
			"paused": true, "draining": true, "percent": percent,
			"drains": drains, "episode": 2, "line": line, "seq": seq,
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := h.local(http.MethodPost, "/api/pause-report", body, map[string]string{"Content-Type": "application/json"})
		if rec.Code != http.StatusOK {
			t.Fatalf("pause report: %d %s", rec.Code, rec.Body.String())
		}
	}

	type phoneState struct {
		State    string         `json:"state"`
		Count    int            `json:"count"`
		Pause    map[string]any `json:"pause"`
		Uploaded int            `json:"uploaded"`
	}
	getPhone := func(ifNone string) *httptest.ResponseRecorder {
		var headers map[string]string
		if ifNone != "" {
			headers = map[string]string{"If-None-Match": ifNone}
		}
		return h.request(http.MethodGet, "/r/"+code.ID+"/state", nil, headers)
	}

	page := h.request(http.MethodGet, "/r/"+code.ID, nil, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="pauseLine"`) {
		t.Fatalf("the served phone page has no pause line: %d", page.Code)
	}

	steps := []struct {
		seq, percent, drains int
		line                 string
	}{
		{1, 28, 2, "Paused · finishing 2 hand-offs · 28%"},
		{2, 43, 2, "Paused · finishing 2 hand-offs · 43%"},
		{3, 50, 1, "Paused · finishing 1 hand-off · 50%"},
		{4, 63, 1, "Paused · finishing 1 hand-off · 63%"},
	}
	previous := -1
	for _, step := range steps {
		postPause(step.seq, step.percent, step.drains, step.line)
		rec := getPhone("")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d%%: phone state = %d %s", step.percent, rec.Code, rec.Body.String())
		}
		var phone phoneState
		if err := json.Unmarshal(rec.Body.Bytes(), &phone); err != nil {
			t.Fatalf("%d%%: phone body: %v", step.percent, err)
		}
		if phone.State != "sending" || phone.Count != 5 || phone.Uploaded != 1 {
			t.Fatalf("%d%%: phone state = %#v", step.percent, phone)
		}
		if phone.Pause["line"] != step.line || phone.Pause["percent"] != float64(step.percent) || phone.Pause["drains"] != float64(step.drains) {
			t.Fatalf("%d%%: phone pause = %#v", step.percent, phone.Pause)
		}
		if step.percent < previous {
			t.Fatalf("phone percentage fell from %d to %d", previous, step.percent)
		}
		previous = step.percent

		desktop := h.local(http.MethodGet, "/api/receive/"+code.ID, nil, nil)
		if desktop.Code != http.StatusOK {
			t.Fatalf("%d%%: desktop state = %d", step.percent, desktop.Code)
		}
		var desktopBody struct {
			Pause map[string]any `json:"pause"`
		}
		if err := json.Unmarshal(desktop.Body.Bytes(), &desktopBody); err != nil {
			t.Fatalf("%d%%: desktop body: %v", step.percent, err)
		}
		if fmt.Sprint(desktopBody.Pause) != fmt.Sprint(phone.Pause) {
			t.Fatalf("%d%%: phone and desktop disagree: %#v vs %#v", step.percent, phone.Pause, desktopBody.Pause)
		}
	}

	// The same publish again is the same phone body, and the ETag turns it
	// into a 304 instead of a visual change.
	first := getPhone("")
	if first.Code != http.StatusOK {
		t.Fatalf("stable phone state = %d", first.Code)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("phone state has no ETag")
	}
	postPause(4, 63, 1, "Paused · finishing 1 hand-off · 63%")
	unchanged := getPhone(etag)
	if unchanged.Code != http.StatusNotModified || unchanged.Body.Len() != 0 {
		t.Fatalf("unchanged phone state = %d, body %q", unchanged.Code, unchanged.Body.String())
	}

	// Both drains stop: the published line is pure PAUSED, with no percentage
	// and no Finishing. Resuming clears it.
	pure, err := json.Marshal(map[string]any{
		"paused": true, "draining": false, "percent": 0, "drains": 0,
		"episode": 0, "line": "Paused · new transfers refused", "seq": 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := h.local(http.MethodPost, "/api/pause-report", pure, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusOK {
		t.Fatalf("pure pause report: %d %s", rec.Code, rec.Body.String())
	}
	raw := getPhone("")
	if raw.Code != http.StatusOK {
		t.Fatalf("pure phone state = %d", raw.Code)
	}
	var pureBody phoneState
	if err := json.Unmarshal(raw.Body.Bytes(), &pureBody); err != nil {
		t.Fatal(err)
	}
	if line, _ := pureBody.Pause["line"].(string); line != "Paused · new transfers refused" ||
		strings.Contains(line, "%") || strings.Contains(line, "Finishing") ||
		pureBody.Pause["draining"] != false {
		t.Fatalf("pure phone pause = %#v", pureBody.Pause)
	}

	h.server.cfgMu.Lock()
	h.server.cfg.Paused = false
	h.server.cfgMu.Unlock()
	resume, err := json.Marshal(map[string]any{"paused": false, "seq": 6})
	if err != nil {
		t.Fatal(err)
	}
	if rec := h.local(http.MethodPost, "/api/pause-report", resume, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusOK {
		t.Fatalf("resume report: %d %s", rec.Code, rec.Body.String())
	}
	resumed := getPhone("")
	if resumed.Code != http.StatusOK {
		t.Fatalf("resumed phone state = %d", resumed.Code)
	}
	var resumedBody phoneState
	if err := json.Unmarshal(resumed.Body.Bytes(), &resumedBody); err != nil {
		t.Fatal(err)
	}
	if resumedBody.Pause["paused"] != false || resumedBody.Pause["line"] != "" {
		t.Fatalf("resumed phone pause = %#v", resumedBody.Pause)
	}
}

// The phone-to-PC path was never photo-specific underneath; this pins the
// promise now that the picker offers every file: a document arrives with its
// own name, its own extension and its bytes untouched.
func TestReceiveCarriesADocumentUnchanged(t *testing.T) {
	h := newHarness(t)
	folder := filepath.Join(harnessDir(t), "documentos")
	pdf := []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")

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
	part, err := writer.CreateFormFile("file", "Quarterly report.pdf")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	part.Write(pdf)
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
	if sent["count"] != float64(1) {
		t.Fatalf("document count = %v", sent["count"])
	}

	saved := h.local(http.MethodPost, "/api/receive/"+id+"/save", nil, nil)
	if saved.Code != http.StatusOK {
		t.Fatalf("receive save: %d %s", saved.Code, saved.Body.String())
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatalf("chosen folder: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one document in the chosen folder, got %v", entries)
	}
	name := entries[0].Name()
	if filepath.Ext(name) != ".pdf" {
		t.Fatalf("document saved as %q, want a .pdf", name)
	}
	if !strings.Contains(name, "Quarterly") {
		t.Fatalf("document name lost its words: %q", name)
	}
	got, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		t.Fatalf("read document: %v", err)
	}
	if !bytes.Equal(got, pdf) {
		t.Fatal("the document was rewritten on the way to disk")
	}
}
