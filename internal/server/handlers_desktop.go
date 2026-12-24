// The PC window: settings, state, session and local sharing.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/applog"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/folderpicker"
	"github.com/PedroNascimento09/handdrop/internal/hotkey"
	"github.com/PedroNascimento09/handdrop/internal/qr"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/version"
)

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SecurityMode     *bool   `json:"security_mode"`
		ReceiveZip       *bool   `json:"receive_zip"`
		AutoSave         *bool   `json:"auto_save"`
		HTTPS            *bool   `json:"https"`
		CheckUpdates     *bool   `json:"check_updates"`
		StartWithWindows *bool   `json:"start_with_windows"`
		CloseToTray      *bool   `json:"close_to_tray"`
		ContextMenu      *bool   `json:"context_menu"`
		Pin              *string `json:"pin"`
		Hotkey           *string `json:"hotkey"`
		ReceiveHotkey    *string `json:"receive_hotkey"`
		Theme            *string `json:"theme"`
		LastPane         *string `json:"last_pane"`
		Paused           *bool   `json:"paused"`
		Onboarded        *bool   `json:"onboarded"`
		DeviceName       *string `json:"device_name"`
		WindowWidth      *int    `json:"window_width"`
		WindowHeight     *int    `json:"window_height"`
		WindowX          *int    `json:"window_x"`
		WindowY          *int    `json:"window_y"`
		PhoneID          *string `json:"phone_id"`
		PhoneFolder      *string `json:"phone_folder"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}

	s.cfgMu.RLock()
	currentSend, currentReceive := s.cfg.Hotkey, s.cfg.ReceiveHotkey
	s.cfgMu.RUnlock()

	send, receive := currentSend, currentReceive
	hotkeysChanged := false
	if body.Hotkey != nil {
		normalized, err := hotkey.Normalize(*body.Hotkey)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "Choose Ctrl, Alt, Shift or Win plus a letter, number or F-key.",
			})
			return
		}
		send = normalized
		hotkeysChanged = true
	}
	if body.ReceiveHotkey != nil {
		normalized, err := hotkey.Normalize(*body.ReceiveHotkey)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "Choose Ctrl, Alt, Shift or Win plus a letter, number or F-key.",
			})
			return
		}
		receive = normalized
		hotkeysChanged = true
	}
	if hotkeysChanged && send == receive {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "Send and Receive cannot use the same shortcut.",
		})
		return
	}
	if body.Theme != nil && *body.Theme != "light" && *body.Theme != "dark" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown theme."})
		return
	}
	if body.LastPane != nil {
		switch *body.LastPane {
		case "send", "receive", "settings":
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown tab."})
			return
		}
	}
	var deviceName string
	if body.DeviceName != nil {
		cleaned, ok := config.CleanDeviceName(*body.DeviceName)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "Choose a PC name from 1 to 32 characters.",
			})
			return
		}
		deviceName = cleaned
	}
	if body.WindowWidth != nil && (*body.WindowWidth < 0 || *body.WindowWidth > 10000) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown window width."})
		return
	}
	if body.WindowHeight != nil && (*body.WindowHeight < 0 || *body.WindowHeight > 10000) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown window height."})
		return
	}
	for _, position := range []*int{body.WindowX, body.WindowY} {
		if position != nil && (*position < -32768 || *position > 32767) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Unknown window position."})
			return
		}
	}

	var pin string
	var pinSalt, pinHash string
	if body.Pin != nil {
		pin = strings.TrimSpace(*body.Pin)
		if !config.ValidPIN(pin) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "The Access PIN must be exactly six digits.",
			})
			return
		}
		var err error
		pinSalt, pinHash, err = config.HashPIN(pin)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not protect the PIN"})
			return
		}
	}

	// Security mode without a PIN the owner chose is a locked door with no
	// key: Settings never displays the PIN, so do not silently generate one.
	if body.SecurityMode != nil && *body.SecurityMode && body.Pin == nil && !s.pinSet() {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "Set a six-digit Access PIN before turning on Security mode.",
		})
		return
	}

	// A linked phone's own folder is checked before saving, like the receive
	// folder: it must be a directory HandDrop can create and read. An empty
	// folder clears the choice, so the phone saves to the default again.
	phoneID := ""
	phoneFolder := ""
	if body.PhoneID != nil && body.PhoneFolder != nil {
		phoneID = strings.TrimSpace(*body.PhoneID)
		if phoneID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "choose a phone first"})
			return
		}
		raw := strings.TrimSpace(*body.PhoneFolder)
		if raw != "" {
			abs, err := filepath.Abs(raw)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
				return
			}
			if err := os.MkdirAll(abs, 0o700); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
				return
			}
			if info, err := os.Stat(abs); err != nil || !info.IsDir() {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
				return
			}
			phoneFolder = abs
		}
	}

	// Try the native registration before persisting anything. If the keys are
	// already owned by another app, the drawer keeps the old values instead of
	// promising a shortcut that will not work.
	if hotkeysChanged && (send != currentSend || receive != currentReceive) {
		if err := s.updateHotkeys(send, receive); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "error": err.Error(),
			})
			return
		}
	}

	// Same rule for the sign-in entry: write it before saving, so a refused
	// registry write leaves the switch where it was.
	s.cfgMu.RLock()
	startupChanged := body.StartWithWindows != nil && *body.StartWithWindows != s.cfg.StartWithWindows
	s.cfgMu.RUnlock()
	if startupChanged {
		if err := s.syncStartup(*body.StartWithWindows); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}

	// Same rule for the Explorer right-click entry. A failed write rolls the
	// first switch back too, so the config never disagrees with the registry.
	s.cfgMu.RLock()
	contextMenuChanged := body.ContextMenu != nil && *body.ContextMenu != s.cfg.ContextMenu
	s.cfgMu.RUnlock()
	if contextMenuChanged {
		if err := s.syncContextMenu(*body.ContextMenu); err != nil {
			if startupChanged {
				_ = s.syncStartup(!*body.StartWithWindows)
			}
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}

	s.cfgMu.Lock()
	next := s.cfg
	pauseChanged := body.Paused != nil && next.Paused != *body.Paused
	if body.SecurityMode != nil {
		next.SecurityMode = *body.SecurityMode
	}
	if body.ReceiveZip != nil {
		next.ReceiveZip = *body.ReceiveZip
	}
	if body.AutoSave != nil {
		next.AutoSave = *body.AutoSave
	}
	if body.HTTPS != nil {
		next.HTTPS = *body.HTTPS
	}
	if body.CheckUpdates != nil {
		next.DisableUpdateCheck = !*body.CheckUpdates
	}
	if body.StartWithWindows != nil {
		next.StartWithWindows = *body.StartWithWindows
	}
	if body.CloseToTray != nil {
		next.CloseToTray = *body.CloseToTray
	}
	if body.ContextMenu != nil {
		next.ContextMenu = *body.ContextMenu
	}
	if body.PhoneID != nil && body.PhoneFolder != nil {
		// Copy the map before changing it: if Save fails, the running config
		// must keep the folders it already had.
		folders := make(map[string]string, len(next.PhoneFolders)+1)
		for id, folder := range next.PhoneFolders {
			folders[id] = folder
		}
		if phoneFolder == "" {
			delete(folders, phoneID)
		} else {
			folders[phoneID] = phoneFolder
		}
		next.PhoneFolders = folders
	}
	if body.Pin != nil {
		next.SecurityPIN = ""
		next.SecurityPINSalt = pinSalt
		next.SecurityPINHash = pinHash
	}
	if body.Theme != nil {
		next.Theme = *body.Theme
	}
	if body.LastPane != nil {
		next.LastPane = *body.LastPane
	}
	if body.Paused != nil {
		next.Paused = *body.Paused
	}
	if body.Onboarded != nil {
		next.Onboarded = *body.Onboarded
	}
	if body.DeviceName != nil {
		next.DeviceName = deviceName
	}
	if body.WindowWidth != nil {
		next.WindowWidth = *body.WindowWidth
	}
	if body.WindowHeight != nil {
		next.WindowHeight = *body.WindowHeight
	}
	if body.WindowX != nil {
		next.WindowX = *body.WindowX
	}
	if body.WindowY != nil {
		next.WindowY = *body.WindowY
	}
	if hotkeysChanged {
		next.Hotkey = send
		next.ReceiveHotkey = receive
	}
	saveErr := next.Save()
	if saveErr == nil {
		s.cfg = next
		if pauseChanged {
			// A report belongs to one pause episode. Do not let the previous
			// episode's percentage survive into a new pause, or into READY.
			s.pauseMu.Lock()
			s.pauseReport = pauseReport{}
			s.pauseMu.Unlock()
		}
		s.security.Store(next.SecurityMode)
		s.receiveZip.Store(next.ReceiveZip)
		s.autoSave.Store(next.AutoSave)
		s.https.Store(next.HTTPS)
		s.updateCheck.Store(!next.DisableUpdateCheck)
		if body.DeviceName != nil {
			// The new name is live for phone pages, PC offers and the
			// HandDrop-only lookup other PCs use; mDNS never carries it.
			s.session.SetName(deviceName)
		}
		if body.Pin != nil {
			// A changed PIN must invalidate old links and remembered browsers.
			s.session.SetPin(pin)
			s.session.RotateToken()
			s.trust.Clear()
		}
		if body.SecurityMode != nil && *body.SecurityMode {
			// An old remembered cookie must not turn the new protection off.
			s.trust.Clear()
		}
	}
	s.cfgMu.Unlock()

	if saveErr != nil {
		if hotkeysChanged {
			// The runtime changed but the config did not. Put the old bindings
			// back so a restart does not silently disagree with the window.
			_ = s.updateHotkeys(currentSend, currentReceive)
		}
		if startupChanged {
			_ = s.syncStartup(!*body.StartWithWindows)
		}
		if contextMenuChanged {
			_ = s.syncContextMenu(!*body.ContextMenu)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save settings"})
		return
	}
	if body.CheckUpdates != nil && *body.CheckUpdates {
		// Asking for update checks by hand that are on means one now, not
		// after the next timer tick.
		go s.refreshUpdate(context.Background())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"security_mode":      s.security.Load(),
		"receive_zip":        s.receiveZip.Load(),
		"auto_save":          s.autoSave.Load(),
		"https":              s.https.Load(),
		"check_updates":      s.updateCheck.Load(),
		"start_with_windows": next.StartWithWindows,
		"close_to_tray":      next.CloseToTray,
		"context_menu":       next.ContextMenu,
		"pin_set":            s.pinSet(),
		"hotkey":             send,
		"receive_hotkey":     receive,
		"theme":              next.Theme,
		"last_pane":          next.LastPane,
		"paused":             next.Paused,
		"pc":                 s.session.Name(),
		"device_name":        next.DeviceName,
	})
}

// handleHealth is the one route a phone may call before it proves anything,
// so it says as little as possible: that HandDrop answers. The PC name and
// the build number stay private; only the PC itself gets the version.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	payload := map[string]any{
		"ok":  true,
		"app": "HandDrop",
	}
	if s.isLocal(r) {
		payload["version"] = Version
	}
	writeJSON(w, http.StatusOK, payload)
}

// handlePeer is the HandDrop-only name lookup other HandDrop PCs use after
// discovering a service. mDNS advertises an opaque HandDrop-<id> instance so
// a generic network scanner never sees the person's PC name.
func (s *Server) handlePeer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"app": "HandDrop", "id": s.beam.ID(), "name": s.session.Name(),
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if !s.remoteAllowed(r) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "security": true, "trusted": false,
		})
		return
	}
	known := s.isLocal(r) || s.trusted(r)
	if !known {
		if cookie, err := r.Cookie(sessionCookie); err == nil && s.session.Authorize(cookie.Value, "") {
			known = true
		}
	}
	if !known {
		if query := r.URL.Query().Get("t"); query != "" && s.session.Authorize(query, "") {
			known = true
		}
	}

	payload := map[string]any{
		"ok":      true,
		"version": Version,
		"trusted": s.trusted(r),
	}
	if known {
		s.setSessionCookie(w)
		payload["token"] = s.session.Token()
		payload["pc"] = s.session.Name()
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handlePin(w http.ResponseWriter, r *http.Request) {
	// The PIN door spends from the same per-phone budget as a QR code, so a
	// wrong PIN here cannot buy a second set of tries by moving to another
	// route. A blocked phone is told when to come back instead of guessing.
	key := s.pinKey(w, r)
	if blocked, left, retryAfter := s.pinGuard.status(key); blocked {
		writePINRequired(w, left, blocked, retryAfter)
		return
	}

	var body struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}

	if !s.session.Authorize("", body.Pin) {
		blocked, left, retryAfter := s.pinGuard.fail(key)
		writePINRequired(w, left, blocked, retryAfter)
		return
	}

	s.pinGuard.reset(key)
	s.setSessionCookie(w)

	id := s.trust.Issue(s.session.Token())
	s.setDeviceCookie(w, id)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"token":   s.session.Token(),
		"pc":      s.session.Name(),
		"address": s.base(),
		"trusted": true,
	})
}

// handleSecurityPIN is the PC-side confirmation used by the Save dialog. It
// deliberately does not issue a trust cookie: only this browser interaction
// needs the answer, and the actual save route remains loopback-only.
func (s *Server) handleSecurityPIN(w http.ResponseWriter, r *http.Request) {
	key := s.pinKey(w, r)
	if blocked, left, retryAfter := s.pinGuard.status(key); blocked {
		writePINRequired(w, left, blocked, retryAfter)
		return
	}
	var body struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	if !s.session.Authorize("", body.Pin) {
		blocked, left, retryAfter := s.pinGuard.fail(key)
		writePINRequired(w, left, blocked, retryAfter)
		return
	}
	s.pinGuard.reset(key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleFolderPick opens the native Windows folder browser. The returned
// path is also saved as the next default, so the user does not repeat it.
func (s *Server) handleFolderPick(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Initial string `json:"initial"`
		Path    string `json:"path"`
		// Save is nil for the Settings destination button, which remembers
		// the pick as the next default. A per-phone folder passes false so
		// picking a folder for one phone leaves the default alone.
		Save *bool `json:"save"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body)
	}

	selected := strings.TrimSpace(body.Path)
	if selected == "" {
		var err error
		selected, err = folderpicker.Pick(body.Initial)
		if errors.Is(err, folderpicker.ErrCancelled) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": true})
			return
		}
		if err != nil {
			log.Printf("folder picker: %v", err)
			writeJSON(w, http.StatusNotImplemented, map[string]any{
				"ok": false, "error": "the native folder chooser is not available",
			})
			return
		}
	}

	abs, err := filepath.Abs(selected)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid folder"})
		return
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "cannot use that folder"})
		return
	}
	if body.Save == nil || *body.Save {
		if err := s.saveReceivePreference(abs, s.receiveZip.Load()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not remember that folder"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "folder": abs})
}

func (s *Server) handleForget(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(deviceCookie); err == nil {
		s.trust.Revoke(cookie.Value)
	}

	s.putCookie(w, &http.Cookie{
		Name:     deviceCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	s.clearSessionCookie(w)

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"address": s.base(),
		"url":     s.shareURL(),
	})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}

	files := s.session.Shared()
	out := make([]map[string]any, 0, len(files))
	for _, file := range files {
		entry := map[string]any{
			"id":   file.ID,
			"name": file.Name,
			"size": file.Size,
			"type": file.Type,
			"url":  "/f/" + url.PathEscape(file.ID),
		}
		if strings.HasPrefix(file.Type, "image/") {
			entry["preview"] = "/f/" + url.PathEscape(file.ID) + "?preview=1"
		}
		out = append(out, entry)
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "files": out})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}

	device := decodeHeader(r.Header.Get("X-Device"))
	original := decodeHeader(r.Header.Get("X-Filename"))
	body := http.MaxBytesReader(w, r.Body, maxUpload)

	saved, err := s.store.Save(body, device, original)
	if err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.Is(err, storage.ErrDuplicate):
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "duplicate"})
		case errors.Is(err, storage.ErrEmpty):
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "empty file"})
		case errors.As(err, &tooLarge):
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "write failed"})
		}
		return
	}

	s.session.AddReceived(session.File{
		ID:          saved.Name,
		Name:        saved.Name,
		Path:        saved.Path,
		PreviewPath: saved.PreviewPath,
		PreviewType: saved.PreviewType,
		Size:        saved.Size,
		Type:        saved.ContentType,
		At:          time.Now(),
	})
	s.warmReceived([]session.File{{
		Path: saved.Path,
	}})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"saved":     saved.Name,
		"bytes":     saved.Size,
		"type":      saved.ContentType,
		"converted": saved.Converted,
	})
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
		return
	}
	if !s.requireRemoteAccess(w, r) {
		return
	}

	file, ok := s.session.Find(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	if r.URL.Query().Get("preview") == "1" {
		if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
			serveInline(w, r, preview, filepath.Base(preview), previewType)
			return
		}
	}

	serveInline(w, r, file.Path, file.Name, file.Type)
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	png, err := qr.PNG(s.shareURL(), 768)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "qr failed"})
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.sweep()
	s.cfgMu.RLock()
	hotkey, receiveHotkey := s.cfg.Hotkey, s.cfg.ReceiveHotkey
	theme := s.cfg.Theme
	language := s.cfg.Language
	lastPane := s.cfg.LastPane
	paused := s.cfg.Paused
	onboarded := s.cfg.Onboarded
	startWithWindows := s.cfg.StartWithWindows
	closeToTray := s.cfg.CloseToTray
	contextMenu := s.cfg.ContextMenu
	s.cfgMu.RUnlock()

	payload := map[string]any{
		"ok":                 true,
		"pc":                 s.session.Name(),
		"pin_set":            s.pinSet(),
		"address":            s.base(),
		"url":                s.shareURL(),
		"drop":               s.dropStatePayload(),
		"shared":             s.sharedPayload(),
		"received":           s.receivedPayload(),
		"expiresAt":          s.session.ExpiresAt(),
		"version":            Version,
		"local_build":        version.IsLocal(),
		"folder":             s.store.Root(),
		"receive_folder":     s.receiveFolder(),
		"trusted":            s.trust.Count(),
		"hotkey":             hotkey,
		"receive_hotkey":     receiveHotkey,
		"theme":              theme,
		"language":           language,
		"last_pane":          lastPane,
		"paused":             paused,
		"onboarded":          onboarded,
		"pairs":              s.pairsPayload(),
		"security_mode":      s.security.Load(),
		"receive_zip":        s.receiveZip.Load(),
		"auto_save":          s.autoSave.Load(),
		"https":              s.https.Load(),
		"https_active":       s.httpsActive.Load(),
		"check_updates":      s.updateCheck.Load(),
		"start_with_windows": startWithWindows,
		"close_to_tray":      closeToTray,
		"context_menu":       contextMenu,
		"phone_folders":      s.phoneFoldersPayload(),
		"max_files":          config.MaxBatchFiles,
		"max_bytes":          int64(maxUpload),
		"log_file":           applog.Path(),
		"discovery_note":     s.discoveryStatus(),
		"hotspot":            s.hotspotSnapshot(),
		"update":             s.updateSnapshot(),
		"beam":               s.beamPayload(),
	}
	writeJSONETag(w, r, http.StatusOK, payload)
}

// handleKeepAlive extends the desktop session while its tab is visible. A
// short-lived QR must not expire merely because the user left the window open.
func (s *Server) handleKeepAlive(w http.ResponseWriter, r *http.Request) {
	if !s.session.KeepAlive() {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "session expired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "expiresAt": s.session.ExpiresAt()})
}

// handleDiagnosticsReport is the plain-text report behind the window's Copy
// diagnostics action. It is meant to be pasted into a public issue, so it
// carries only the build, the switches and health counters: no file names,
// paths, device ids or addresses.
func (s *Server) handleDiagnosticsReport(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	bindLAN := s.cfg.BindLAN
	port := s.cfg.Port
	startWithWindows := s.cfg.StartWithWindows
	closeToTray := s.cfg.CloseToTray
	contextMenu := s.cfg.ContextMenu
	s.cfgMu.RUnlock()
	previews := storage.PreviewStats{}
	if s.store != nil {
		previews = s.store.PreviewStats()
	}
	hotspot := s.hotspotSnapshot()

	var b strings.Builder
	b.WriteString("HandDrop diagnostics\n")
	fmt.Fprintf(&b, "version: %s\n", Version)
	fmt.Fprintf(&b, "local_build: %t\n", version.IsLocal())
	fmt.Fprintf(&b, "platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "port: %d\n", port)
	fmt.Fprintf(&b, "bind_lan: %t\n", bindLAN)
	fmt.Fprintf(&b, "https: %t\n", s.https.Load())
	fmt.Fprintf(&b, "https_active: %t\n", s.httpsActive.Load())
	fmt.Fprintf(&b, "security_mode: %t\n", s.security.Load())
	fmt.Fprintf(&b, "receive_zip: %t\n", s.receiveZip.Load())
	fmt.Fprintf(&b, "auto_save: %t\n", s.autoSave.Load())
	fmt.Fprintf(&b, "check_updates: %t\n", s.updateCheck.Load())
	fmt.Fprintf(&b, "start_with_windows: %t\n", startWithWindows)
	fmt.Fprintf(&b, "close_to_tray: %t\n", closeToTray)
	fmt.Fprintf(&b, "context_menu: %t\n", contextMenu)
	fmt.Fprintf(&b, "hotspot_available: %t\n", hotspot.Available)
	fmt.Fprintf(&b, "hotspot_state: %s\n", hotspot.State)
	fmt.Fprintf(&b, "received_files: %d\n", len(s.session.Received()))
	fmt.Fprintf(&b, "paired_phones: %d\n", len(s.pairsPayload()))
	fmt.Fprintf(&b, "trusted_devices: %d\n", s.trust.Count())
	fmt.Fprintf(&b, "previews_queued: %d\n", previews.High+previews.Low)
	fmt.Fprintf(&b, "previews_active: %d\n", previews.Active)
	fmt.Fprintf(&b, "previews_tiles_built: %d\n", previews.TilesBuilt)
	fmt.Fprintf(&b, "previews_cache_hits: %d\n", previews.CacheHits)
	fmt.Fprintf(&b, "previews_failures: %d\n", previews.Failures)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(b.String()))
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	bindLAN := s.cfg.BindLAN
	port := s.cfg.Port
	s.cfgMu.RUnlock()
	previews := storage.PreviewStats{}
	if s.store != nil {
		previews = s.store.PreviewStats()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"address":  s.base(),
		"bind_lan": bindLAN,
		"port":     port,
		"hint":     "If the phone cannot connect, allow HandDrop through Windows Firewall and keep both devices on the same Wi-Fi.",
		"previews": previews,
	})
}
