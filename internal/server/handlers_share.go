// Uploading a batch into the desktop share session.

package server

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

func (s *Server) handleShareUpload(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	release, err := s.acquireUpload()
	if err != nil {
		writeUploadFailure(w, err, true)
		return
	}
	defer release()

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid form"})
		return
	}

	body := http.MaxBytesReader(w, r.Body, maxUpload)
	reader := multipart.NewReader(body, params["boundary"])

	added := make([]session.File, 0, 4)

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
				return
			}
			for _, file := range added {
				_ = os.Remove(file.Path)
			}
			writeUploadFailure(w, describeUploadError(err), true)
			return
		}

		name := part.FileName()
		if name == "" {
			part.Close()
			continue
		}
		if len(added) >= config.MaxBatchFiles {
			part.Close()
			for _, file := range added {
				os.Remove(file.Path)
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": uploadMessage(errTooManyFiles), "limit": config.MaxBatchFiles,
			})
			return
		}

		saved, err := s.saveShared(part, name)
		if err != nil {
			part.Close()
			for _, file := range added {
				_ = os.Remove(file.Path)
			}
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
				return
			}
			if errors.Is(err, storage.ErrEmpty) {
				writeUploadFailure(w, err, false)
				return
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				writeUploadFailure(w, describeUploadError(err), true)
				return
			}
			writeUploadFailure(w, err, true)
			return
		}
		added = append(added, saved)
		part.Close()
	}

	if len(added) > 0 {
		s.session.AddShared(added...)
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "shared": s.sharedPayload()})
}

func (s *Server) handleShareReset(w http.ResponseWriter, r *http.Request) {
	s.tempMu.Lock()
	defer s.tempMu.Unlock()
	// Reset the hand-off token, not the PIN the owner chose in Settings. The
	// PIN is never displayed, so rotating it here would leave them locked out.
	s.session.RotateToken()
	s.trust.Clear()
	s.drops.Clear()
	s.inbox.Clear()
	os.RemoveAll(s.tempDir)
	os.MkdirAll(s.tempDir, 0o700)

	http.SetCookie(w, &http.Cookie{
		Name:     deviceCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	s.clearSessionCookie(w)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"url":     s.shareURL(),
		"trusted": 0,
	})
}
