package server

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

// Chunked phone uploads give every file a byte-level resume. The phone sends
// one small chunk at a time and names the offset it starts from; the server
// keeps the bytes it already received in a temporary copy, so a dropped Wi-Fi
// or a closed page never restarts a file from zero. The multipart door stays
// untouched for the receive codes and other clients.

const chunkCap = 4 << 20 // 4 MiB is the largest single chunk a phone may send

// chunkPool reuses the 128 KiB copy buffer across chunks, so a large upload
// does not allocate a fresh block for every request.
var chunkPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 128<<10)
		return &buf
	},
}

// resumeStale drops a half-received file after this long without a chunk, so
// an abandoned upload never leaves bytes behind forever.
const resumeStale = 30 * time.Minute

type resumeSession struct {
	tmpPath  string
	offset   int64
	size     int64
	name     string
	rel      string
	device   string
	deviceID string
	created  time.Time
}

// sweepResume removes stale sessions. It runs with resumeMu held.
func (s *Server) sweepResume(now time.Time) {
	for id, sess := range s.resumeSess {
		if now.Sub(sess.created) <= resumeStale {
			continue
		}
		if sess.tmpPath != "" {
			_ = os.Remove(sess.tmpPath)
		}
		delete(s.resumeSess, id)
	}
}

// handlePhoneChunk receives one chunk of a linked phone's file. It answers the
// offset the server holds after the chunk, and commits the file into the
// destination folder once the last byte arrives.
func (s *Server) handlePhoneChunk(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	device, ok := s.phoneDevice(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "not linked"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}

	id := strings.TrimSpace(r.Header.Get("X-Upload-Id"))
	offset, offsetErr := strconv.ParseInt(r.Header.Get("X-Upload-Offset"), 10, 64)
	size, sizeErr := strconv.ParseInt(r.Header.Get("X-Upload-Size"), 10, 64)
	name := strings.TrimSpace(r.Header.Get("X-Upload-Name"))
	relRaw := strings.TrimSpace(r.Header.Get("X-Upload-Rel"))
	if id == "" || offsetErr != nil || sizeErr != nil || offset < 0 || offset > size || size <= 0 || size > maxUpload || name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad chunk headers"})
		return
	}
	rel := ""
	if relRaw != "" {
		var err error
		rel, err = storage.SafeRel(relRaw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "bad path"})
			return
		}
	}

	now := time.Now()

	s.resumeMu.Lock()
	s.sweepResume(now)
	sess := s.resumeSess[id]
	if sess == nil {
		tmp, err := os.CreateTemp(s.tempDir, "resume-*")
		if err != nil {
			s.resumeMu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not stage upload"})
			return
		}
		tmpPath := tmp.Name()
		tmp.Close()
		sess = &resumeSession{tmpPath: tmpPath, size: size, name: name, rel: rel, device: device.Label, deviceID: device.ID, created: now}
		s.resumeSess[id] = sess
	} else if sess.size != size || sess.name != name || sess.device != device.Label || sess.deviceID != device.ID || sess.rel != rel {
		s.resumeMu.Unlock()
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "upload id reused for a different file"})
		return
	}
	if offset != sess.offset {
		// The phone is telling a different story about what arrived. Hand
		// it the offset the server holds so it can continue from there.
		held := sess.offset
		s.resumeMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "offset": held})
		return
	}
	sess.created = now
	tmpPath := sess.tmpPath
	s.resumeMu.Unlock()

	// Stream the block straight into the staged file with a small buffer.
	// A 4 MiB chunk no longer has to sit in memory first, and a cut or
	// oversized body leaves the partial file exactly at the previous offset.
	allowed := int64(chunkCap)
	if remaining := size - offset; remaining < allowed {
		allowed = remaining
	}
	tmp, err := os.OpenFile(tmpPath, os.O_WRONLY, 0o600)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not stage upload"})
		return
	}
	if err := tmp.Truncate(offset); err != nil {
		tmp.Close()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not stage upload"})
		return
	}
	if _, err := tmp.Seek(offset, io.SeekStart); err != nil {
		tmp.Close()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not stage upload"})
		return
	}
	var written int64
	var readFailed, writeFailed bool
	stored := chunkPool.Get().(*[]byte)
	buf := *stored
	defer chunkPool.Put(stored)
	body := &io.LimitedReader{R: r.Body, N: allowed + 1}
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if _, writeErr := tmp.Write(buf[:n]); writeErr != nil {
				writeFailed = true
				break
			}
			written += int64(n)
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				readFailed = true
			}
			break
		}
	}
	closeErr := tmp.Close()
	if readFailed {
		_ = os.Truncate(tmpPath, offset)
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unreadable chunk"})
		return
	}
	if written > allowed {
		_ = os.Truncate(tmpPath, offset)
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "chunk does not fit"})
		return
	}
	if writeFailed || closeErr != nil {
		_ = os.Truncate(tmpPath, offset)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not stage upload"})
		return
	}

	s.resumeMu.Lock()
	sess.offset += written
	held := sess.offset
	s.resumeMu.Unlock()

	if held < size {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "offset": held, "done": false})
		return
	}

	// The last byte just landed: commit it into the destination folder, with
	// the same duplicate check and naming the multipart door uses.
	s.resumeMu.Lock()
	delete(s.resumeSess, id)
	s.resumeMu.Unlock()
	s.commitResume(w, r, tmpPath, sess, device.Label)
}

// commitResume finishes a fully received chunked file. It removes the staged
// copy no matter how the save ends, so a failed commit never leaves a stray
// file behind.
func (s *Server) commitResume(w http.ResponseWriter, r *http.Request, tmpPath string, sess *resumeSession, device string) {
	defer os.Remove(tmpPath)

	// Adopt the staged file: its bytes are already on disk, so it is hashed
	// once and moved into the destination. A same-drive move is a rename; a
	// cross-drive move is one copy. Nothing is written a second time. A phone
	// with its own folder in Settings lands there instead of the default.
	root := s.phoneFolder(sess.deviceID)
	saved, err := s.store.SaveStagedTo(root, tmpPath, sess.rel, device, sess.name)
	if errors.Is(err, storage.ErrDuplicate) {
		s.refreshPhoneCookie(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "done": true, "duplicate": true, "count": 0, "already": 1})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save"})
		return
	}

	added := session.File{
		ID:          saved.Name,
		Name:        saved.Name,
		Path:        saved.Path,
		PreviewPath: saved.PreviewPath,
		PreviewType: saved.PreviewType,
		Size:        saved.Size,
		Type:        saved.ContentType,
		Rel:         saved.Rel,
		At:          time.Now(),
	}
	s.refreshPhoneCookie(w, r)
	s.session.AddReceived(added)
	s.warmReceived([]session.File{added})
	s.enqueuePhone([]session.File{added})
	if root == "" {
		root = s.store.Root()
	}
	s.recordHistory([]session.File{added}, root, device)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "done": true, "count": 1, "already": 0})
}

// handlePhoneShare is the PWA share target: a phone sharing text or a link
// into HandDrop lands on the send page with that content ready to go.
func (s *Server) handlePhoneShare(w http.ResponseWriter, r *http.Request) {
	parts := []string{}
	for _, key := range []string{"title", "text", "url"} {
		value := strings.TrimSpace(r.URL.Query().Get(key))
		if value != "" {
			parts = append(parts, value)
		}
	}
	target := "/phone"
	if len(parts) > 0 {
		target += "?handdrop_share_text=" + url.QueryEscape(strings.Join(parts, "\n"))
	}
	http.Redirect(w, r, target, http.StatusFound)
}
