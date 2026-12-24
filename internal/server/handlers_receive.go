// One-use receive codes: phone to PC.

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/connection"
	"github.com/PedroNascimento09/handdrop/internal/inbox"
	"github.com/PedroNascimento09/handdrop/internal/qr"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

// handleReceiveCreate is the PC's receive door: a fresh, one-use code that
// opens the picker on a phone. It is loopback-only because only the PC asks.
func (s *Server) handleReceiveCreate(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	s.sweep()

	var body struct {
		Folder string `json:"folder"`
		Zip    *bool  `json:"zip"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid save options"})
			return
		}
	}

	folder := strings.TrimSpace(body.Folder)
	if folder == "" {
		folder = s.receiveFolder()
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid folder"})
		return
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
		return
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
		return
	}

	useZip := s.receiveZip.Load()
	if body.Zip != nil {
		useZip = *body.Zip
		s.receiveZip.Store(useZip)
		// The checkbox itself persists through POST /api/settings. Starting a
		// code only applies the choice to this hand-off, so a test or a native
		// caller cannot rewrite the user's config file as a side effect.
	}

	request, ok := s.inbox.AddWith(folder, useZip)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not allocate a code"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"id":        request.ID,
		"url":       s.receiveURL(request.ID),
		"expiresAt": request.ExpiresAt,
		"folder":    request.Folder,
		"zip":       request.Zip,
	})
}

func (s *Server) handleReceiveCancel(w http.ResponseWriter, r *http.Request) {
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	id := path.Base(r.PathValue("id"))
	if request, ok := s.inbox.Remove(id); ok {
		removeStaged(request)
		_ = os.RemoveAll(s.stagingDir(id))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleReceiveState is polled by the native card and the desktop panel.
func (s *Server) handleReceiveState(w http.ResponseWriter, r *http.Request) {
	s.sweep()

	request, ok := s.inbox.Get(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	writeJSONETag(w, r, http.StatusOK, s.receiveStatePayload(request))
}

// handleReceiveEvents streams the same loopback-only state as
// handleReceiveState. A browser tab that is not focused throttles its own
// timers; a server-pushed event keeps the PC's pending batch visible while
// the person is looking at the phone.
func (s *Server) handleReceiveEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "streaming unavailable"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 1500\n\n")
	flusher.Flush()

	id := path.Base(r.PathValue("id"))
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()
	var last []byte

	for {
		s.sweep()
		request, found := s.inbox.Get(id)
		if !found {
			fmt.Fprint(w, "event: gone\ndata: {}\n\n")
			flusher.Flush()
			return
		}

		encoded, err := json.Marshal(s.receiveStatePayload(request))
		if err != nil {
			return
		}
		if !bytes.Equal(encoded, last) {
			last = append(last[:0], encoded...)
			fmt.Fprintf(w, "data: %s\n\n", encoded)
			flusher.Flush()
		}
		if receiveState(request) == "done" {
			return
		}

		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) receiveStatePayload(request inbox.Request) map[string]any {
	payload := map[string]any{
		"ok":         true,
		"id":         request.ID,
		"state":      receiveState(request),
		"count":      request.Count,
		"uploaded":   request.Uploaded,
		"pause":      s.pausePayload(),
		"opened":     request.Opened,
		"expiresAt":  request.ExpiresAt,
		"security":   s.security.Load(),
		"limits":     map[string]any{"files": config.MaxBatchFiles, "bytes": config.MaxUploadBytes},
		"connection": connection.ReceiveWith(connection.Transport(request.Transport), request.Scanned, request.Sending, request.Used, request.Committed),
	}
	for key, value := range s.receiveGatePayload(request) {
		payload[key] = value
	}

	// Only the PC card polls this loopback route, so only it gets the local
	// paths it needs to copy the received photos. The phone's page state
	// below deliberately keeps them private.
	if len(request.Files) > 0 {
		files := make([]map[string]any, 0, len(request.Files))
		for index, file := range request.Files {
			files = append(files, map[string]any{
				"name":    file.Name,
				"size":    file.Size,
				"type":    file.Type,
				"path":    file.Path,
				"preview": "/api/receive/" + url.PathEscape(request.ID) + "/preview?i=" + strconv.Itoa(index),
				"thumb":   "/api/receive/" + url.PathEscape(request.ID) + "/preview?i=" + strconv.Itoa(index) + "&thumb=1",
			})
		}
		payload["files"] = files
	}
	return payload
}

func receiveState(request inbox.Request) string {
	switch {
	case request.Used && request.Committed:
		return "done"
	case request.Used:
		return "pending"
	case request.Sending:
		return "sending"
	default:
		return "open"
	}
}

func (s *Server) stagingDir(id string) string {
	return filepath.Join(s.tempDir, "receive", path.Base(id))
}

// removeStaged deletes only files that have not been committed. A committed
// request points at the user's destination and must never be swept away.
func removeStaged(request inbox.Request) {
	if request.Committed {
		return
	}
	dirs := make(map[string]struct{})
	for _, file := range request.Files {
		if file.Path != "" && !file.Permanent {
			_ = os.Remove(file.Path)
			dirs[filepath.Dir(file.Path)] = struct{}{}
		}
		if file.PreviewPath != "" && !file.Permanent {
			_ = os.Remove(file.PreviewPath)
		}
	}
	for dir := range dirs {
		_ = os.Remove(dir)
	}
}

func inboxFiles(files []session.File) []inbox.File {
	out := make([]inbox.File, 0, len(files))
	for _, file := range files {
		out = append(out, inbox.File{
			Name: file.Name, Size: file.Size, Type: file.Type, Path: file.Path,
			PreviewPath: file.PreviewPath, PreviewType: file.PreviewType, Rel: file.Rel,
		})
	}
	return out
}

// handleReceivePreview serves a staged thumbnail to the PC. The phone's page
// never gets this route; localOnly keeps its paths and pixels on loopback.
func (s *Server) handleReceivePreview(w http.ResponseWriter, r *http.Request) {
	request, ok := s.inbox.Get(path.Base(r.PathValue("id")))
	if !ok || !request.Used || len(request.Files) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	index, err := strconv.Atoi(r.URL.Query().Get("i"))
	if err != nil || index < 0 || index >= len(request.Files) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	file := request.Files[index]
	if r.URL.Query().Get("thumb") == "1" {
		if thumb, thumbType, ok := s.store.TileFor(file.Path); ok {
			serveInline(w, r, thumb, filepath.Base(thumb), thumbType)
			return
		}
		if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
			serveInline(w, r, preview, filepath.Base(preview), previewType)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no preview"})
		return
	}
	if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
		serveInline(w, r, preview, filepath.Base(preview), previewType)
		return
	}
	if file.Path == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	contentType := file.Type
	if contentType == "" {
		contentType = storage.ContentTypeFor(file.Path)
	}
	serveInline(w, r, file.Path, filepath.Base(file.Path), contentType)
}

// handleReceiveSave is the explicit confirmation step: it applies the chosen
// folder and ZIP option to the staged batch, then records the files in the
// PC's arrivals list. It is localOnly, so only the PC that opened the QR can
// finish the hand-off.
func (s *Server) handleReceiveSave(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	var body struct {
		Folder string `json:"folder"`
		Zip    *bool  `json:"zip"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid save options"})
			return
		}
	}

	committed, placed, duplicates, abs, zip, errCode := s.commitReceive(id, body.Folder, body.Zip)
	if errCode != "" {
		status, message := receiveSaveError(errCode)
		payload := map[string]any{"ok": false, "error": message}
		if errCode == "already saved" {
			payload["state"] = "done"
		}
		writeJSON(w, status, payload)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "state": receiveState(committed), "count": committed.Count,
		"saved": placed, "duplicates": duplicates,
		"folder": abs, "zip": zip, "received": s.receivedPayload(),
	})
}

// receiveSaveError maps the short reasons commitReceive returns to the HTTP
// status and the message the Save button has always shown.
func receiveSaveError(code string) (int, string) {
	switch code {
	case "expired":
		return http.StatusGone, "expired"
	case "not ready":
		return http.StatusConflict, "not ready"
	case "already saved":
		return http.StatusConflict, "already saved"
	case "cannot use that folder":
		return http.StatusBadRequest, "cannot use that folder"
	default:
		return http.StatusInternalServerError, "could not save"
	}
}

// commitReceive is the single save path shared by the Save button and the
// Auto-save switch. It holds the staging read lock and the receive lock for
// the whole copy, so a sweep or a second click can never race the files.
func (s *Server) commitReceive(id, folder string, zipOverride *bool) (committed inbox.Request, placedCount, duplicates int, abs string, zip bool, errCode string) {
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	s.receiveMu.Lock()
	defer s.receiveMu.Unlock()

	request, ok := s.inbox.Get(id)
	if !ok {
		return inbox.Request{}, 0, 0, "", false, "expired"
	}
	if request.Committed {
		return inbox.Request{}, 0, 0, "", false, "already saved"
	}
	if !request.Used || request.Sending {
		return inbox.Request{}, 0, 0, "", false, "not ready"
	}
	// The PC may be copying a large batch to a slow or network folder. Keep
	// the request alive for the duration of this save; a sweep must not delete
	// the staged originals underneath placeReceived.
	s.inbox.Lease(id)

	folder = strings.TrimSpace(folder)
	if folder == "" {
		folder = request.Folder
	}
	if folder == "" {
		folder = s.receiveFolder()
	}
	var err error
	abs, err = filepath.Abs(folder)
	if err != nil || os.MkdirAll(abs, 0o700) != nil {
		return inbox.Request{}, 0, 0, "", false, "cannot use that folder"
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return inbox.Request{}, 0, 0, "", false, "cannot use that folder"
	}

	zip = request.Zip
	if zipOverride != nil {
		zip = *zipOverride
	}

	placed, cleanup, duplicates, placeErr := s.placeReceived(sessionFiles(request.Files), abs, zip, func(working []session.File) {
		updated := inboxFiles(working)
		for index := range updated {
			updated[index].Permanent = filepath.Dir(updated[index].Path) == abs
		}
		s.inbox.UpdateFiles(id, updated)
	})
	if placeErr != nil {
		log.Printf("receive save: %v", placeErr)
		return inbox.Request{}, 0, 0, "", false, "could not save"
	}
	if len(request.Files) > 0 && len(placed) == 0 && duplicates == 0 {
		return inbox.Request{}, 0, 0, "", false, "could not save"
	}
	committed, ok = s.inbox.Commit(id, inboxFiles(placed), request.Count)
	if !ok {
		// A ZIP is only an intermediate artifact until the request is marked
		// committed. Never leave an orphan archive behind on a failed commit.
		for _, file := range placed {
			if file.Type == "application/zip" {
				_ = os.Remove(file.Path)
			}
		}
		return inbox.Request{}, 0, 0, "", false, "already saved"
	}
	if len(placed) > 0 {
		s.session.AddReceived(placed...)
		s.warmReceived(placed)
		s.recordHistory(placed, abs, "Phone")
	}
	for _, source := range cleanup {
		_ = os.Remove(source)
	}
	_ = os.RemoveAll(s.stagingDir(id))
	if err := s.saveReceivePreference(abs, zip); err != nil {
		log.Printf("receive preference: %v", err)
	}
	return committed, len(placed), duplicates, abs, zip, ""
}

// autoSaveReceive saves a finished phone batch without waiting for Save when
// the PC turned Auto-save on. It runs off the phone request so a big copy
// does not hold the response open; a failure leaves the batch pending, so the
// Save card and every staged byte are still there.
func (s *Server) autoSaveReceive(id string) {
	if !s.autoSave.Load() {
		return
	}
	request, ok := s.inbox.Get(id)
	if !ok || !request.Used || request.Committed || request.Sending {
		return
	}
	committed, placed, _, abs, _, errCode := s.commitReceive(id, "", nil)
	if errCode != "" {
		log.Printf("auto-save %s: %s", path.Base(id), errCode)
		return
	}
	log.Printf("auto-save %s: %d files into %s", committed.ID, placed, abs)
}

func sessionFiles(files []inbox.File) []session.File {
	out := make([]session.File, 0, len(files))
	for _, file := range files {
		out = append(out, session.File{
			ID: file.Name, Name: file.Name, Path: file.Path, Size: file.Size,
			Type: file.Type, PreviewPath: file.PreviewPath, PreviewType: file.PreviewType,
			Rel: file.Rel, At: time.Now(),
		})
	}
	return out
}

// handleReceiveDiscard is the Not now action. The staged bytes disappear and
// the code is spent; nothing reaches the user's folder or arrivals list.
func (s *Server) handleReceiveDiscard(w http.ResponseWriter, r *http.Request) {
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	id := path.Base(r.PathValue("id"))
	s.receiveMu.Lock()
	request, ok := s.inbox.Remove(id)
	s.receiveMu.Unlock()
	if ok {
		removeStaged(request)
		_ = os.RemoveAll(s.stagingDir(id))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReceiveQR(w http.ResponseWriter, r *http.Request) {
	request, ok := s.inbox.Get(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}

	png, err := qr.PNG(s.receiveURL(request.ID), 768)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "qr failed"})
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func (s *Server) handleReceivePage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.ReceiveFS, "frontend/receive/index.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

// handleReceiveScan mirrors the drop scan. A receive code must announce the
// phone before the PIN so the PC can leave the generic QR message and show
// what it is waiting for.
func (s *Server) handleReceiveScan(w http.ResponseWriter, r *http.Request) {
	request, ok := s.inbox.Scan(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	s.rememberReceiveTransport(request.ID, r)
	s.pinKey(w, r)
	payload := s.receiveGatePayload(request)
	payload["ok"] = true
	payload["security"] = s.security.Load()
	payload["expiresAt"] = request.ExpiresAt
	writeJSON(w, http.StatusOK, payload)
}

// handleReceiveUnlock is the phone-to-PC PIN gate. It is separate from the
// linked-phone /api/pin endpoint because this proof belongs to one code, not
// to the whole session. Each phone gets its own try budget; a wrong phone is
// blocked locally and cannot stop another phone from joining.
func (s *Server) handleReceiveUnlock(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	request, ok := s.inbox.Get(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	if !s.security.Load() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "security": false, "error": "no PIN required",
		})
		return
	}
	if cookie, err := r.Cookie(deviceCookie); err == nil && request.Allows(cookie.Value) && s.trust.Valid(cookie.Value, s.session.Token()) {
		payload := s.receiveGatePayload(request)
		payload["ok"] = true
		payload["security"] = true
		payload["expiresAt"] = request.ExpiresAt
		writeJSON(w, http.StatusOK, payload)
		return
	}

	key := s.pinKey(w, r)
	if blocked, _, retryAfter := s.pinGuard.status(key); blocked {
		writePINRequired(w, 0, true, retryAfter)
		return
	}

	var body struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "security": true, "error": "invalid body"})
		return
	}

	if !s.session.Authorize("", strings.TrimSpace(body.Pin)) {
		blocked, attemptsLeft, retryAfter := s.pinGuard.fail(key)
		writePINRequired(w, attemptsLeft, blocked, retryAfter)
		return
	}

	s.pinGuard.reset(key)
	device := s.trust.Issue(s.session.Token())
	updated, live := s.inbox.Authorize(id, device)
	if !live {
		s.trust.Revoke(device)
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	s.rememberReceiveTransport(id, r)
	s.setDeviceCookie(w, device)
	payload := s.receiveGatePayload(updated)
	payload["ok"] = true
	payload["security"] = true
	payload["expiresAt"] = updated.ExpiresAt
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleReceiveAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := fs.ReadFile(handdrop.ReceiveFS, "frontend/receive/"+name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		// The page HTML is no-store and these files change with the binary.
		// A long cache here leaves a phone running last version's script after
		// an update, which can hide UI changes or break a new endpoint, so the
		// ETag makes it a cheap revalidation instead of a full download.
		writeStatic(w, r, body, contentType)
	}
}

func (s *Server) handleReceivePageState(w http.ResponseWriter, r *http.Request) {
	s.sweep()

	id := path.Base(r.PathValue("id"))
	if _, ok := s.allowReceive(w, r, id); !ok {
		return
	}
	if _, ok := s.inbox.Open(id); !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	s.rememberReceiveTransport(id, r)
	request, ok := s.inbox.Get(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}

	writeJSONETag(w, r, http.StatusOK, map[string]any{
		"ok":         true,
		"pc":         s.session.Name(),
		"state":      receiveState(request),
		"count":      request.Count,
		"uploaded":   request.Uploaded,
		"pause":      s.pausePayload(),
		"expiresAt":  request.ExpiresAt,
		"limits":     map[string]any{"files": config.MaxBatchFiles, "bytes": config.MaxUploadBytes},
		"connection": connection.ReceiveWith(connection.Transport(request.Transport), request.Scanned, request.Sending, request.Used, request.Committed),
	})
}

// handleReceiveSend stages the phone's photos. They are not written into the
// user's chosen folder yet: the PC reviews the batch and chooses Save/Not now
// (and a folder or ZIP) before anything is committed.
func (s *Server) handleReceiveSend(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	id := path.Base(r.PathValue("id"))
	request, ok := s.allowReceive(w, r, id)
	if !ok {
		return
	}
	if request.Used {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "already used", "count": request.Count})
		return
	}

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid form"})
		return
	}

	declared := 0
	if value := r.Header.Get("X-Photo-Count"); value != "" {
		if count, err := strconv.Atoi(value); err == nil && count >= 0 && count <= config.MaxBatchFiles {
			declared = count
		}
	}
	if _, ok := s.inbox.BeginExpected(id, declared); !ok {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "already used"})
		return
	}
	s.rememberReceiveTransport(id, r)

	device := decodeHeader(r.Header.Get("X-Device"))
	stage := s.stagingDir(id)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		s.inbox.Reopen(id)
		writeUploadFailure(w, err, true)
		return
	}
	added, already, failed, tooLarge, tooMany, err := s.saveUploadsTo(w, r, device, stage, func(uploaded int) {
		// The PC polls this while the phone is still sending, so a paused
		// receive can show real landed files instead of PAUSED.
		s.inbox.Progress(id, uploaded)
	})
	if err != nil {
		s.inbox.Reopen(id)
		_ = os.RemoveAll(stage)
		writeUploadFailure(w, err, true)
		return
	}
	count := len(added) + already

	if count == 0 {
		s.inbox.Reopen(id)
		_ = os.RemoveAll(stage)
		switch {
		case tooLarge:
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
		case failed > 0:
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save"})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "no files"})
		}
		return
	}

	files := inboxFiles(added)

	// A chunked upload can cross the server limit after some files landed.
	// Keep those staged files and say exactly what happened instead of
	// pretending the whole batch succeeded. The PC may still save the part
	// that arrived. The code is spent, so the phone gets a clean path.
	if tooLarge {
		connected := s.linkPhone(w, r, device)
		finished, ok := s.inbox.Finish(id, files, count)
		if !ok {
			_ = os.RemoveAll(stage)
		} else {
			go s.autoSaveReceive(id)
		}
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"ok":        false,
			"error":     "too large",
			"partial":   true,
			"count":     count,
			"saved":     len(added),
			"already":   already,
			"failed":    failed,
			"connected": connected,
			"state":     receiveState(finished),
			"expiresAt": finished.ExpiresAt,
		})
		return
	}

	// The completed receive code proves this phone is the owner's. Link it
	// now, so the next send is one tap on the stable /phone page.
	connected := s.linkPhone(w, r, device)

	finished, ok := s.inbox.Finish(id, files, count)
	if !ok {
		// The card was closed while the upload was in flight. Nothing was
		// committed, so the staged bytes are discarded rather than leaving
		// an orphan folder behind.
		_ = os.RemoveAll(stage)
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	go s.autoSaveReceive(id)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"state":     receiveState(finished),
		"count":     count,
		"already":   already,
		"failed":    failed,
		"too_many":  tooMany,
		"expiresAt": finished.ExpiresAt,
		"connected": connected,
	})
}

// sweep expires old drops and staged batches. It deliberately does not take
// tempMu: callers such as handleDropCreate already hold a read lock, and Go's
// RWMutex forbids recursive read locks once a reset writer is waiting.
func (s *Server) sweep() {
	for _, drop := range s.drops.Expired() {
		removeDropFiles(drop)
	}
	for _, request := range s.inbox.Expired() {
		removeStaged(request)
		_ = os.RemoveAll(s.stagingDir(request.ID))
	}
	// Abandoned chunked uploads must not wait for another chunk from the
	// same phone to be cleaned: state and window polls run this sweep.
	s.resumeMu.Lock()
	s.sweepResume(time.Now())
	s.resumeMu.Unlock()
}
