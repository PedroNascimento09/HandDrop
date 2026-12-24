// One QR per batch: PC to phone.

package server

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/connection"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/imageconv"
	"github.com/PedroNascimento09/handdrop/internal/qr"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

// handleDropCreate is the tray's path: one screenshot, one link. It answers
// with the URL the popup turns into a QR code.
func (s *Server) handleDropCreate(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	s.sweep()

	id := drops.NewID()
	if id == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not allocate a link"})
		return
	}

	dir := filepath.Join(s.tempDir, "drops", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeUploadFailure(w, err, true)
		return
	}

	files, err := s.receiveParts(w, r, dir)
	if err != nil {
		os.RemoveAll(dir)
		writeJSON(w, uploadStatus(err), map[string]any{
			"ok": false, "error": uploadMessage(err),
			"retryable": errors.Is(err, errUploadInterrupted) || errors.Is(err, errBusy),
		})
		return
	}

	drop := s.drops.Add(id, files)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"id":        drop.ID,
		"url":       s.base() + "/d/" + drop.ID,
		"qr":        "/d/" + drop.ID + "/qr.png",
		"expiresAt": drop.ExpiresAt,
		"count":     len(drop.Files),
		"name":      drop.Files[0].Name,
		"size":      drop.Files[0].Size,
		"type":      drop.Files[0].Type,
	})
}

// maxNoteRunes bounds a text note from the window. It is generous for a link
// or a paragraph and small enough to stay instant on any phone.
const maxNoteRunes = 4000

// handleDropText is the window's note door: one text note becomes a .txt drop
// with the same QR, lifetime and phone page as a file batch. The phone page
// already previews and copies text files, so nothing new is needed there.
func (s *Server) handleDropText(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNoteRunes*4+1024))
	if err := decoder.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Could not read the note."})
		return
	}
	text := strings.ReplaceAll(body.Text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Write a note or paste a link first."})
		return
	}
	if len([]rune(text)) > maxNoteRunes {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "The note is too long."})
		return
	}

	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	s.sweep()

	id := drops.NewID()
	if id == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not allocate a link"})
		return
	}
	dir := filepath.Join(s.tempDir, "drops", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeUploadFailure(w, err, true)
		return
	}
	name := "note-" + time.Now().Format("20060102-150405") + ".txt"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		os.RemoveAll(dir)
		writeUploadFailure(w, err, true)
		return
	}
	drop := s.drops.Add(id, []drops.File{{
		ID:   name,
		Name: name,
		Path: path,
		Type: "text/plain; charset=utf-8",
		Size: int64(len(text)),
	}})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"id":        drop.ID,
		"url":       s.base() + "/d/" + drop.ID,
		"qr":        "/d/" + drop.ID + "/qr.png",
		"expiresAt": drop.ExpiresAt,
		"count":     len(drop.Files),
		"name":      drop.Files[0].Name,
		"size":      drop.Files[0].Size,
		"type":      drop.Files[0].Type,
	})
}

// dropStatePayload is the batch the PC should be showing, if any: the window
// adopts it, so a hotkey or tray drop appears where one chosen from the Send
// tab appears.
func (s *Server) dropStatePayload() any {
	drop, ok := s.drops.Latest()
	if !ok {
		return nil
	}
	return map[string]any{
		"id":         drop.ID,
		"url":        "/d/" + drop.ID,
		"count":      len(drop.Files),
		"summary":    summarizeDrop(drop.Files),
		"expiresAt":  drop.ExpiresAt,
		"scanned":    drop.Scanned,
		"unlocked":   drop.Unlocked,
		"devices":    len(drop.Devices),
		"claims":     drop.Claims,
		"done":       drop.Done,
		"sentBytes":  drop.SentBytes(),
		"totalBytes": drop.TotalBytes(),
		"connection": connection.DropWithDone(connection.Transport(drop.Transport), drop.Scanned, drop.Claims, drop.Done),
	}
}

func (s *Server) handleDropDelete(w http.ResponseWriter, r *http.Request) {
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	if drop, ok := s.drops.Remove(path.Base(r.PathValue("id"))); ok {
		removeDropFiles(drop)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDropPage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.DropFS, "frontend/drop/index.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

// handleDropScan is the phone's first call after opening a QR. It is allowed
// before the PIN and deliberately reveals only the gate state, never a file
// name or a path. This is what lets the PC say "QR code scanned" while the
// phone is still typing the PIN.
func (s *Server) handleDropScan(w http.ResponseWriter, r *http.Request) {
	drop, ok := s.drops.Scan(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	s.rememberDropTransport(drop.ID, r)
	s.pinKey(w, r)
	payload := s.dropGatePayload(drop)
	payload["ok"] = true
	payload["security"] = s.security.Load()
	payload["expiresAt"] = drop.ExpiresAt
	writeJSON(w, http.StatusOK, payload)
}

// handleDropUnlock validates the PIN for this phone and adds its trusted
// cookie to the drop. Several phones may prove the same PIN; only the phone
// that runs out of tries is blocked, never the code or the owner's PIN.
func (s *Server) handleDropUnlock(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	drop, ok := s.drops.Get(id)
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
	if cookie, err := r.Cookie(deviceCookie); err == nil && drop.Allows(cookie.Value) && s.trust.Valid(cookie.Value, s.session.Token()) {
		payload := s.dropGatePayload(drop)
		payload["ok"] = true
		payload["security"] = true
		payload["expiresAt"] = drop.ExpiresAt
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
	updated, live := s.drops.Authorize(id, device)
	if !live {
		s.trust.Revoke(device)
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	s.rememberDropTransport(id, r)
	s.setDeviceCookie(w, device)
	payload := s.dropGatePayload(updated)
	payload["ok"] = true
	payload["security"] = true
	payload["expiresAt"] = updated.ExpiresAt
	writeJSON(w, http.StatusOK, payload)
}

// handleDropStatus is loopback-only. It gives the PC the live handshake state
// without exposing it to the phone or adding it to every gallery response.
func (s *Server) handleDropStatus(w http.ResponseWriter, r *http.Request) {
	drop, ok := s.drops.Get(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	payload := s.dropGatePayload(drop)
	payload["ok"] = true
	payload["id"] = drop.ID
	payload["security"] = s.security.Load()
	payload["opened"] = drop.Opened
	payload["claims"] = drop.Claims
	payload["done"] = drop.Done
	payload["summary"] = summarizeDrop(drop.Files)
	payload["sentBytes"] = drop.SentBytes()
	payload["totalBytes"] = drop.TotalBytes()
	payload["connection"] = connection.DropWithDone(connection.Transport(drop.Transport), drop.Scanned, drop.Claims, drop.Done)
	payload["expiresAt"] = drop.ExpiresAt
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleDropAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := fs.ReadFile(handdrop.DropFS, "frontend/drop/"+name)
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

func (s *Server) handleDropState(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, id); !ok {
		return
	}
	s.sweep()

	drop, ok := s.drops.Open(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}

	// Discarding every photo leaves an empty batch, and an empty batch has no
	// first file to describe. The page still needs an answer to show its end
	// state instead of a 500 from an index out of range.
	first := drops.File{}
	if len(drop.Files) > 0 {
		first = drop.Files[0]
	}
	files := make([]map[string]any, 0, len(drop.Files))
	for index, file := range drop.Files {
		original := "/d/" + drop.ID + "/photo?i=" + strconv.Itoa(index)
		entry := map[string]any{
			"index":   index,
			"name":    file.Name,
			"size":    file.Size,
			"type":    file.Type,
			"rel":     file.Rel,
			"url":     original,
			"preview": original + "&preview=1",
		}
		// Android browsers cannot decode HEIC, and saving the original left
		// many galleries with an unreadable file. HEIC therefore has a
		// full-resolution JPEG for display and saving; the original stays
		// available for anyone who wants it.
		if imageconv.IsHEIC(file.Name) {
			jpeg := original + "&jpeg=1"
			entry["url"] = jpeg
			entry["jpeg"] = jpeg
			entry["original"] = original
		}
		files = append(files, entry)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"pc":         s.session.Name(),
		"name":       first.Name,
		"size":       first.Size,
		"type":       first.Type,
		"count":      len(drop.Files),
		"files":      files,
		"claims":     drop.Claims,
		"done":       drop.Done,
		"sentBytes":  drop.SentBytes(),
		"totalBytes": drop.TotalBytes(),
		"opened":     drop.Opened,
		"expiresAt":  drop.ExpiresAt,
	})
}

// dropSummary tells the window what kind of batch this is without sending
// every file name on every poll: one photo, five photos and a video, one ZIP,
// or a folder with its tree.
type dropSummary struct {
	Photos    int    `json:"photos"`
	Videos    int    `json:"videos"`
	Audio     int    `json:"audio"`
	Documents int    `json:"documents"`
	Archives  int    `json:"archives"`
	Other     int    `json:"other"`
	Folders   int    `json:"folders"`
	Folder    string `json:"folder,omitempty"`
}

func summarizeDrop(files []drops.File) dropSummary {
	var summary dropSummary
	roots := make(map[string]bool)
	for _, file := range files {
		if file.Rel != "" {
			root := strings.SplitN(filepath.ToSlash(file.Rel), "/", 2)[0]
			if root != "" {
				roots[root] = true
			}
		}
		name := strings.ToLower(file.Name)
		kind := strings.ToLower(file.Type)
		ext := strings.ToLower(filepath.Ext(name))
		switch {
		case strings.HasPrefix(kind, "image/"), isOneOf(ext, ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".avif", ".bmp", ".tif", ".tiff"):
			summary.Photos++
		case strings.HasPrefix(kind, "video/"), isOneOf(ext, ".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v"):
			summary.Videos++
		case strings.HasPrefix(kind, "audio/"), isOneOf(ext, ".mp3", ".m4a", ".wav", ".flac", ".ogg", ".aac"):
			summary.Audio++
		case isOneOf(ext, ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz"):
			summary.Archives++
		case isOneOf(ext, ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".csv", ".md", ".rtf", ".odt", ".ods", ".odp", ".json", ".xml"):
			summary.Documents++
		default:
			summary.Other++
		}
	}
	summary.Folders = len(roots)
	if len(roots) == 1 {
		for root := range roots {
			summary.Folder = root
		}
	}
	return summary
}

func isOneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

// handleDropPhoto serves one photo from a multi-photo drop. The default is
// still the first file, so old links keep working.
// handleDropZip gives a large batch one download instead of asking a phone
// browser to start dozens of separate downloads, which mobile browsers
// routinely block. Files are stored, not compressed: JPEG/HEIC payloads are
// already compressed and the phone only has to unpack names.
func (s *Server) handleDropZip(w http.ResponseWriter, r *http.Request) {
	dropID := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, dropID); !ok {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	drop, ok := s.drops.Retain(dropID)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	defer s.drops.Release(dropID)

	if len(drop.Files) == 0 {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "no files left"})
		return
	}

	zipPath := filepath.Join(filepath.Dir(drop.Files[0].Path), ".handdrop.zip")
	lockValue, _ := s.zipLocks.LoadOrStore(dropID, &sync.Mutex{})
	zipLock := lockValue.(*sync.Mutex)
	zipLock.Lock()
	buildErr := s.ensureDropZip(drop, zipPath)
	zipLock.Unlock()
	if buildErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not prepare archive"})
		return
	}

	handle, err := os.Open(zipPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not read archive"})
		return
	}
	defer handle.Close()

	info, err := handle.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "read failed"})
		return
	}

	name := fmt.Sprintf("handdrop-%d-files.zip", len(drop.Files))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, name, info.ModTime(), handle)
}

func (s *Server) ensureDropZip(drop drops.Drop, target string) (err error) {
	if info, err := os.Stat(target); err == nil && info.Size() > 0 {
		return nil
	}

	tmp := target + ".part"
	_ = os.Remove(tmp)
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	success := false
	defer func() {
		// The success path closed the archive already; this only reclaims the
		// handle, and removes the partial file, when an earlier step returned.
		if cerr := file.Close(); cerr != nil && !success && err == nil {
			err = fmt.Errorf("close the archive: %w", cerr)
		}
		if !success {
			os.Remove(tmp)
		}
	}()

	writer := zip.NewWriter(file)
	buf := make([]byte, 256<<10)
	used := make(map[string]bool, len(drop.Files))
	for index, entry := range drop.Files {
		// A phone cannot open HEIC, so the archive carries the same
		// full-resolution JPEG the single-photo path serves. Without a
		// converter the original keeps its place instead of vanishing from
		// a batch the phone asked to save whole.
		sourcePath := entry.Path
		name := storage.SafeBase(entry.Name)
		if entry.Rel != "" {
			if clean, relErr := storage.SafeRel(entry.Rel); relErr == nil {
				name = filepath.ToSlash(clean)
			}
		}
		if imageconv.IsHEIC(entry.Name) {
			if full, _, ok := s.store.FullJPEGFor(entry.Path); ok {
				sourcePath = full
				name = strings.TrimSuffix(name, filepath.Ext(name)) + ".jpg"
			}
		}
		if used[name] {
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(name, ext) + "-" + strconv.Itoa(index) + ext
		}
		used[name] = true

		part, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		source, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyBuffer(part, source, buf)
		source.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	if err := writer.Close(); err != nil {
		return err
	}
	// The archive is a temporary cache for a live drop, not durable storage:
	// skipping the flush lets the phone start downloading sooner.
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	success = true
	return nil
}

func (s *Server) handleDropPhoto(w http.ResponseWriter, r *http.Request) {
	dropID := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, dropID); !ok {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	drop, ok := s.drops.Retain(dropID)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	defer s.drops.Release(dropID)

	// Discarding every photo leaves a live but empty batch. Without this the
	// default index below indexes an empty slice and the handler panics on a
	// request the page can still make while it settles.
	if len(drop.Files) == 0 {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "no files left"})
		return
	}

	index := 0
	if raw := r.URL.Query().Get("i"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed >= len(drop.Files) {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such file"})
			return
		}
		index = parsed
	}

	file := drop.Files[index]
	if r.URL.Query().Get("jpeg") == "1" && imageconv.IsHEIC(file.Name) {
		if full, fullType, ok := s.store.FullJPEGFor(file.Path); ok {
			name := strings.TrimSuffix(file.Name, filepath.Ext(file.Name)) + ".jpg"
			serveInline(w, r, full, name, fullType)
			return
		}
	}
	if r.URL.Query().Get("preview") == "1" {
		if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
			serveInline(w, r, preview, filepath.Base(preview), previewType)
			return
		}
	}
	// "Open on this phone" reads the file in the browser's own viewer instead
	// of downloading it. It is display-only, so it never counts as progress,
	// and serveView still refuses anything that could become a page.
	if r.URL.Query().Get("view") == "1" {
		serveView(w, r, file.Path, file.Name, file.Type)
		return
	}
	// Only the original counts towards progress. The preview and HEIC fallback
	// are display-only requests and must not make the PC look nearly finished
	// before the phone has asked for the real bytes.
	counted := &dropWriteCounter{ResponseWriter: w, store: s.drops, id: dropID, index: index}
	serveInline(counted, r, file.Path, file.Name, file.Type)
	counted.flush()
}

// dropProgressStep is how much of a file is written between two progress
// records. A 32 GiB photo arrives in buffered writes; recording every one of them
// took the store's lock ~65,000 times to draw one bar.
const dropProgressStep = 128 << 10

// dropCopyPool reuses the 256 KiB copy buffer across downloads. The buffer is
// only borrowed during ReadFrom, so a burst of downloads does not leave a
// large allocation for the garbage collector to chase.
var dropCopyPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 256<<10)
		return &buf
	},
}

type dropWriteCounter struct {
	http.ResponseWriter
	store    *drops.Store
	id       string
	index    int
	written  int64
	reported int64
}

// ReadFrom copies with a larger buffer than the standard 32 KiB fallback so
// a big video does not pay a write syscall every small block while still
// updating the PC's sent-bytes progress as it goes.
func (w *dropWriteCounter) ReadFrom(src io.Reader) (int64, error) {
	stored := dropCopyPool.Get().(*[]byte)
	buf := *stored
	defer dropCopyPool.Put(stored)
	var total int64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			written, writeErr := w.Write(buf[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written < n {
				return total, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

func (w *dropWriteCounter) Write(p []byte) (int, error) {
	// codeql[go/reflected-xss] p is the file bytes the handler serves, not HTML built here.
	n, err := w.ResponseWriter.Write(p)
	if n > 0 {
		w.written += int64(n)
		if w.written-w.reported >= dropProgressStep {
			w.reported = w.written
			w.store.RecordSent(w.id, w.index, w.written)
		}
	}
	return n, err
}

// flush records the tail so the PC's bar reaches the end of the file even
// though the last write was below the step.
func (w *dropWriteCounter) flush() {
	if w.written > w.reported {
		w.reported = w.written
		w.store.RecordSent(w.id, w.index, w.written)
	}
}

// Unwrap keeps http.ResponseController working through the counter.
func (w *dropWriteCounter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) handleDropQR(w http.ResponseWriter, r *http.Request) {
	drop, ok := s.drops.Get(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}

	png, err := qr.PNG(s.base()+"/d/"+drop.ID, 768)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "qr failed"})
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func (s *Server) handleDropClaim(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, id); !ok {
		return
	}
	drop, ok := s.drops.Claim(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "claims": drop.Claims, "expiresAt": drop.ExpiresAt})
}

// handleDropDiscard removes one photo without ending the transfer, or the
// whole batch when no index is sent. A phone discarding the photo on screen
// keeps the others: the batch, its code and the PC's window all stay open.
func (s *Server) handleDropDiscard(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, id); !ok {
		return
	}

	var body struct {
		Index *int `json:"index"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body)
	}
	if body.Index == nil {
		if drop, ok := s.drops.Remove(id); ok {
			removeDropFiles(drop)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": 0})
		return
	}

	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	file, ok := s.drops.DiscardFile(id, *body.Index)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such file"})
		return
	}
	removeDropFile(file)

	remaining := 0
	if drop, ok := s.drops.Get(id); ok {
		remaining = len(drop.Files)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": remaining})
}

// handleDropDone is the phone's page acknowledgement. The PC cannot know
// whether iOS kept a photo or Android wrote it to Downloads, so this endpoint
// means the phone page reached its save point, not that a gallery indexed it.
func (s *Server) handleDropDone(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	if _, ok := s.allowDrop(w, r, id); !ok {
		return
	}
	drop, ok := s.drops.MarkDone(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "done": true, "claims": drop.Claims})
}
