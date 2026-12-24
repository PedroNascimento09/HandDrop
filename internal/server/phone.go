package server

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

// phoneDevice reads the persistent link cookie. It deliberately grants
// nothing beyond uploading into the destination folder.
func (s *Server) phoneDevice(r *http.Request) (pair.Device, bool) {
	cookie, err := r.Cookie(phoneCookie)
	if err != nil {
		return pair.Device{}, false
	}
	return s.pairs.Valid(cookie.Value)
}

func (s *Server) setPhoneCookie(w http.ResponseWriter, token string) {
	maxAge := int(s.pairs.TTL().Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	s.putCookie(w, &http.Cookie{
		Name:     phoneCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// refreshPhoneCookie slides the browser's copy of the cookie as well as the
// server's expiry, so a phone used every day never has to be linked again.
func (s *Server) refreshPhoneCookie(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(phoneCookie); err == nil {
		s.setPhoneCookie(w, cookie.Value)
	}
}

func (s *Server) clearPhoneCookie(w http.ResponseWriter) {
	s.putCookie(w, &http.Cookie{
		Name:     phoneCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// linkPhone makes this browser a linked phone. It is called only after a
// receive code was completed, so the QR on the PC is the proof of consent.
func (s *Server) linkPhone(w http.ResponseWriter, r *http.Request, label string) bool {
	if _, ok := s.phoneDevice(r); ok {
		return true
	}

	token, _, err := s.pairs.Issue(label)
	if err != nil {
		log.Printf("phone pairing: %v", err)
	}
	if token == "" {
		return false
	}
	s.setPhoneCookie(w, token)
	return true
}

// saveUploads is shared by the receive code and the linked phone page. It
// streams every file part into the destination folder, never trusting the
// client's name.
// saveUploads stores a linked phone's batch. An empty dir is the normal
// destination; a phone with its own folder in Settings saves there with the
// same permanent duplicate tracking as the default folder.
func (s *Server) saveUploads(w http.ResponseWriter, r *http.Request, device, dir string) ([]session.File, int, int, bool, bool, error) {
	return s.saveUploadsMode(w, r, device, dir, false, nil)
}

// saveUploadsTo stages bytes under dir, which lets the QR receive flow park
// them until the PC confirms where they should go.
func (s *Server) saveUploadsTo(w http.ResponseWriter, r *http.Request, device, dir string, onSaved func(int)) ([]session.File, int, int, bool, bool, error) {
	return s.saveUploadsMode(w, r, device, dir, true, onSaved)
}

func (s *Server) saveUploadsMode(w http.ResponseWriter, r *http.Request, device, dir string, staging bool, onSaved func(int)) ([]session.File, int, int, bool, bool, error) {
	release, err := s.acquireUpload()
	if err != nil {
		return nil, 0, 0, false, false, err
	}
	defer release()

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, 0, 0, false, false, errInvalidForm
	}

	body := http.MaxBytesReader(w, r.Body, maxUpload)
	reader := multipart.NewReader(body, params["boundary"])

	added := make([]session.File, 0, 4)
	already, failed := 0, 0
	tooLarge := false
	tooMany := false
	seen := 0
	var pendingPath string
	havePath := false
	var readFailure error
	var firstSaveFailure error

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				tooLarge = true
			} else {
				// A closed browser, dropped Wi-Fi or a truncated multipart
				// body is an interrupted upload, not a complete batch.
				readFailure = err
			}
			break
		}

		// A folder upload names each file's relative path in a `path` field
		// before its bytes. The value is validated below; a rejected path
		// fails only that file, never the whole batch.
		if part.FormName() == "path" {
			raw, pathErr := io.ReadAll(io.LimitReader(part, 4096))
			part.Close()
			if pathErr != nil {
				readFailure = pathErr
				break
			}
			pendingPath = string(raw)
			havePath = true
			continue
		}

		name := part.FileName()
		if name == "" {
			part.Close()
			continue
		}
		if seen >= config.MaxBatchFiles {
			tooMany = true
			part.Close()
			break
		}
		seen++

		rel := ""
		if havePath {
			havePath = false
			candidate := pendingPath
			pendingPath = ""
			if strings.TrimSpace(candidate) != "" {
				rel, err = storage.SafeRel(candidate)
				if err != nil {
					part.Close()
					failed++
					continue
				}
			}
		}

		var saved storage.Saved
		root := dir
		if root == "" {
			root = s.store.Root()
		}
		switch {
		case staging && rel != "":
			saved, err = s.store.SaveIntoRel(root, rel, part, device, name)
		case staging:
			saved, err = s.store.SaveInto(root, part, device, name)
		case rel != "":
			saved, err = s.store.SaveToRel(root, rel, part, device, name)
		case dir != "":
			saved, err = s.store.SaveTo(root, part, device, name)
		default:
			saved, err = s.store.Save(part, device, name)
		}
		part.Close()
		if errors.Is(err, storage.ErrDuplicate) {
			already++
			if onSaved != nil {
				onSaved(len(added) + already)
			}
			continue
		}
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				tooLarge = true
			} else if errors.Is(err, io.ErrUnexpectedEOF) {
				// The part reader hit the end of a truncated multipart body
				// while storage was copying it. Treat the batch as
				// interrupted, not as a disk failure.
				readFailure = err
				break
			}
			if firstSaveFailure == nil {
				firstSaveFailure = err
			}
			failed++
			continue
		}

		added = append(added, session.File{
			ID:          saved.Name,
			Name:        saved.Name,
			Path:        saved.Path,
			PreviewPath: saved.PreviewPath,
			PreviewType: saved.PreviewType,
			Size:        saved.Size,
			Type:        saved.ContentType,
			Rel:         saved.Rel,
			At:          time.Now(),
		})
		if onSaved != nil {
			onSaved(len(added) + already)
		}
	}
	if readFailure != nil {
		return added, already, failed, tooLarge, tooMany, describeUploadError(readFailure)
	}
	// If every part failed and none made it, surface the real cause (disk
	// full, permission denied, ...) instead of returning an empty success.
	if len(added) == 0 && already == 0 && failed > 0 && !tooLarge && !tooMany && firstSaveFailure != nil {
		return added, already, failed, tooLarge, tooMany, firstSaveFailure
	}

	return added, already, failed, tooLarge, tooMany, nil
}

func (s *Server) handlePhonePage(w http.ResponseWriter, r *http.Request) {
	body, err := fs.ReadFile(handdrop.PhoneFS, "frontend/phone/index.html")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "page missing"})
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

func (s *Server) handlePhoneAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if name == "sw.js" {
			// The page registers the worker for /phone without the trailing
			// slash; this header lets that scope extend to the page itself.
			w.Header().Set("Service-Worker-Allowed", "/phone")
		}
		body, err := fs.ReadFile(handdrop.PhoneFS, "frontend/phone/"+name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		// Keep this in step with the binary; a new build must not be hidden by
		// a ten-minute browser cache on the phone, and the ETag keeps the
		// revalidation free when nothing changed.
		writeStatic(w, r, body, contentType)
	}
}

func (s *Server) handlePhoneManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	body, err := fs.ReadFile(handdrop.PhoneFS, "frontend/phone/phone.webmanifest")
	if err != nil {
		http.Error(w, "manifest unavailable", http.StatusInternalServerError)
		return
	}
	w.Write(body)
}

// handlePhoneInfo lets the phone page know whether this browser is still
// linked. It never returns a token or a path.
func (s *Server) handlePhoneInfo(w http.ResponseWriter, r *http.Request) {
	payload := map[string]any{
		"ok":       true,
		"paired":   false,
		"pc":       s.session.Name(),
		"version":  Version,
		"security": s.security.Load(),
		"limits":   map[string]any{"files": config.MaxBatchFiles, "bytes": config.MaxUploadBytes},
		// locked is true only when the optional security mode is on and this
		// browser has not proved itself with the Access PIN yet.
		"locked": s.security.Load() && !s.isLocal(r) && !s.trusted(r),
	}
	if device, ok := s.phoneDevice(r); ok {
		s.refreshPhoneCookie(w, r)
		payload["paired"] = true
		payload["label"] = device.Label
		payload["linkedAt"] = device.CreatedAt
		payload["expiresAt"] = device.ExpiresAt
	}
	writeJSON(w, http.StatusOK, payload)
}

// handlePhoneUpload is the daily door: a linked phone sends straight into
// the destination folder, without a receive code or a PIN.
func (s *Server) handlePhoneUpload(w http.ResponseWriter, r *http.Request) {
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

	dir := s.phoneFolder(device.ID)
	added, already, failed, tooLarge, tooMany, err := s.saveUploads(w, r, device.Label, dir)
	if err != nil {
		// A dropped phone connection can still leave complete files behind.
		// Keep those files and tell the phone how many arrived so a retry can
		// send the rest; the duplicate set makes the retry safe.
		if errors.Is(err, errUploadInterrupted) && len(added) > 0 {
			s.refreshPhoneCookie(w, r)
			s.session.AddReceived(added...)
			s.warmReceived(added)
			s.enqueuePhone(added)
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": uploadMessage(err), "retryable": true,
				"partial": true, "count": len(added), "already": already, "failed": failed,
			})
			return
		}
		writeUploadFailure(w, err, true)
		return
	}

	s.refreshPhoneCookie(w, r)
	if len(added) > 0 {
		s.session.AddReceived(added...)
		s.warmReceived(added)
		s.enqueuePhone(added)
		folder := dir
		if folder == "" {
			folder = s.store.Root()
		}
		s.recordHistory(added, folder, device.Label)
	}

	payload := map[string]any{
		"ok":       true,
		"count":    len(added),
		"already":  already,
		"failed":   failed,
		"too_many": tooMany,
	}

	if tooLarge {
		if len(added) > 0 {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"ok": false, "error": "too large", "partial": true,
				"count": len(added), "already": already, "failed": failed,
			})
			return
		}
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
		return
	}

	switch {
	case len(added) > 0:
		writeJSON(w, http.StatusOK, payload)
	case tooLarge:
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
	case failed > 0:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save"})
	case already > 0:
		writeJSON(w, http.StatusOK, payload)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "no files"})
	}
}

// handlePhoneInbox is polled by the native tray, which is the only caller
// allowed to see the local paths of the photos.
func (s *Server) handlePhoneInbox(w http.ResponseWriter, r *http.Request) {
	s.phoneMu.Lock()
	files := s.phoneFiles
	s.phoneFiles = nil
	s.phoneMu.Unlock()

	if files == nil {
		files = []phoneFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(files), "files": files})
}

func (s *Server) enqueuePhone(files []session.File) {
	s.phoneMu.Lock()
	defer s.phoneMu.Unlock()

	for _, file := range files {
		s.phoneFiles = append(s.phoneFiles, phoneFile{
			Name: file.Name,
			Path: file.Path,
			Size: file.Size,
			Type: file.Type,
		})
	}
	if len(s.phoneFiles) > 200 {
		s.phoneFiles = s.phoneFiles[len(s.phoneFiles)-200:]
	}
}

func (s *Server) handlePhoneForget(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(phoneCookie); err == nil {
		s.pairs.RevokeToken(cookie.Value)
	}
	s.clearPhoneCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePairs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"count": s.pairs.Count(),
		"pairs": s.pairsPayload(),
	})
}

func (s *Server) handlePairDelete(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	removed := s.pairs.Revoke(id)
	if removed {
		// A forgotten phone takes its private folder choice with it, so a
		// future phone that happens to get the same id starts clean.
		s.cfgMu.Lock()
		if _, ok := s.cfg.PhoneFolders[id]; ok {
			next := s.cfg
			folders := make(map[string]string, len(next.PhoneFolders))
			for key, folder := range next.PhoneFolders {
				if key != id {
					folders[key] = folder
				}
			}
			next.PhoneFolders = folders
			if err := next.Save(); err == nil {
				s.cfg = next
			}
		}
		s.cfgMu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"removed": removed,
		"count":   s.pairs.Count(),
	})
}

func (s *Server) pairsPayload() []map[string]any {
	devices := s.pairs.List()
	out := make([]map[string]any, 0, len(devices))
	for _, device := range devices {
		out = append(out, map[string]any{
			"id":        device.ID,
			"label":     device.Label,
			"linkedAt":  device.CreatedAt,
			"lastSeen":  device.LastSeen,
			"expiresAt": device.ExpiresAt,
		})
	}
	return out
}
