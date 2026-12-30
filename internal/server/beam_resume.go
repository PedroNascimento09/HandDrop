// Resumable Beam uploads: one file per request, kept as a partial on the
// receiving PC, so a Wi-Fi drop mid-file continues from the byte already
// received instead of starting the batch again.

package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

const beamUploadAttempts = 8

// beamTransferClient is the one client for Beam uploads. A large file can
// take hours over slow Wi-Fi, so only connection setup has a timeout. It
// clones the local transport so a paired PC serving HTTPS with its own
// certificate keeps working, while the release check still verifies TLS.
var beamTransferClient = func() *http.Client {
	transport := localhttp.Transport.Clone()
	transport.DialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	transport.ResponseHeaderTimeout = 2 * time.Hour
	return &http.Client{Transport: transport}
}()

// beamRetryPause backs off gently: quick after a hiccup, never longer than
// three seconds between attempts.
func beamRetryPause(attempt int) time.Duration {
	pause := time.Duration(attempt) * 300 * time.Millisecond
	if pause > 3*time.Second {
		pause = 3 * time.Second
	}
	return pause
}

func (s *Server) beamStage(id string) string {
	return filepath.Join(s.tempDir, "beam", id)
}

// beamPartPath is where one file of an offer waits until every file is whole.
// It lives under the offer's stage folder, so the existing cleanup paths keep
// working and a restart of the offer never touches another offer's bytes.
func (s *Server) beamPartPath(id string, index int) string {
	return filepath.Join(s.beamStage(id), "parts", strconv.Itoa(index)+".part")
}

func (s *Server) beamPartReceived(id string, offer beam.Offer, index int) int64 {
	info, err := os.Stat(s.beamPartPath(id, index))
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	size := info.Size()
	if expected := offer.Files[index].Size; size > expected {
		size = expected
	}
	return size
}

// handleBeamFilePart takes the bytes of one file, starting at ?offset=. A
// second call with the offset the receiver reports continues the same partial;
// an interrupted call keeps what arrived and answers with how much is on disk.
func (s *Server) handleBeamFilePart(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	id := path.Base(r.PathValue("id"))
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid file index"})
		return
	}

	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	offer, ok := s.beam.Authorize(id, r.Header.Get("X-Beam-Token"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "not accepted"})
		return
	}
	if index < 0 || index >= len(offer.Files) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid file index"})
		return
	}
	expected := offer.Files[index].Size
	if expected < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid file size"})
		return
	}
	// Plaintext bytes are never accepted: a peer that does not speak the
	// encrypted protocol gets a clear refusal instead of a silent downgrade.
	if r.Header.Get("X-Beam-E2E") != beamE2EVersion {
		writeJSON(w, http.StatusUpgradeRequired, map[string]any{
			"ok": false, "error": "this PC requires encrypted Beam transfers", "retryable": false,
		})
		return
	}
	sessionKey, ok := s.beam.SessionKey(id)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "not accepted"})
		return
	}
	aead, err := newBeamAEAD(sessionKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "encryption unavailable"})
		return
	}

	offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if offset < 0 {
		offset = 0
	}
	part := s.beamPartPath(id, index)
	if expected == 0 {
		// An empty file is a real file: keep its zero-byte part so finish can
		// place it like any other. A batch with a note or a marker file used
		// to fail on this one entry.
		if offset != 0 {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "error": "offset mismatch", "received": 0, "retryable": true,
			})
			return
		}
		if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
			writeUploadFailure(w, err, true)
			return
		}
		empty, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			writeUploadFailure(w, err, true)
			return
		}
		if err := empty.Close(); err != nil {
			writeUploadFailure(w, err, true)
			return
		}
		s.beam.SetState(id, beam.StateUploading)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "received": 0, "complete": true})
		return
	}
	s.beam.SetState(id, beam.StateUploading)
	if err := os.MkdirAll(filepath.Dir(part), 0o700); err != nil {
		writeUploadFailure(w, err, true)
		return
	}
	current := int64(0)
	if info, statErr := os.Stat(part); statErr == nil {
		current = info.Size()
	}
	if offset != current {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "offset mismatch", "received": current, "retryable": true,
		})
		return
	}
	if offset == expected {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "received": expected, "complete": true})
		return
	}
	if offset%beamChunkSize != 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "error": "offset mismatch", "received": current, "retryable": true,
		})
		return
	}

	file, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		writeUploadFailure(w, err, true)
		return
	}
	if err := file.Truncate(offset); err != nil {
		if cerr := file.Close(); cerr != nil {
			log.Printf("beam upload cleanup: %v", cerr)
		}
		writeUploadFailure(w, err, true)
		return
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		if cerr := file.Close(); cerr != nil {
			log.Printf("beam upload cleanup: %v", cerr)
		}
		writeUploadFailure(w, err, true)
		return
	}
	remaining := expected - offset
	written, copyErr := decryptBeamFrames(aead, r.Body, file, id, index, uint64(offset/beamChunkSize), remaining)
	closeErr := file.Close()
	got := offset + written
	if copyErr == errBeamTampered {
		// A forged or altered frame ends the offer: nothing from this batch
		// is kept, and the sender is told the frame did not authenticate.
		_ = os.RemoveAll(s.beamStage(id))
		s.beam.SetState(id, beam.StateFailed)
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": errBeamTampered.Error(), "retryable": false,
		})
		return
	}
	if copyErr != nil || closeErr != nil || written != remaining {
		// Keep the partial: the next request resumes from "received".
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "upload interrupted", "received": got, "retryable": true,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "received": got, "complete": true})
}

// handleBeamProgress tells the sender how many bytes of each file are already
// on disk, so a retry asks for the exact remaining range.
func (s *Server) handleBeamProgress(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	offer, ok := s.beam.Authorize(id, r.Header.Get("X-Beam-Token"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "not accepted"})
		return
	}
	received := make([]int64, len(offer.Files))
	for i := range offer.Files {
		received[i] = s.beamPartReceived(id, offer, i)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "state": offer.State, "received": received,
	})
}

// handleBeamFinish places the whole files with the receiver's folder and ZIP
// preference, records history, and removes the staging folder.
func (s *Server) handleBeamFinish(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	// A finish that already worked answers OK again, so a lost reply on a
	// flaky link does not turn a saved batch into a failed send on retry.
	if current, ok := s.beam.Get(id); ok && current.State == beam.StateDone {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": beam.StateDone})
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()
	offer, ok := s.beam.Authorize(id, r.Header.Get("X-Beam-Token"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "not accepted"})
		return
	}

	stage := s.beamStage(id)
	files := make([]session.File, 0, len(offer.Files))
	for index, meta := range offer.Files {
		part := s.beamPartPath(id, index)
		info, err := os.Stat(part)
		if err != nil || !info.Mode().IsRegular() || meta.Size < 0 || info.Size() != meta.Size {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "error": "file incomplete", "index": index, "retryable": true,
			})
			return
		}
		contentType := meta.Type
		if contentType == "" {
			contentType = storage.ContentTypeFor(meta.Name)
		}
		files = append(files, session.File{
			ID: strconv.Itoa(index), Name: meta.Name, Path: part, Size: meta.Size,
			Type: contentType, Rel: meta.Rel, At: time.Now(),
		})
	}

	folder := s.receiveFolder()
	// The sender's choice for this batch wins; with no choice, the receiving
	// PC's own ZIP setting decides, as it always did.
	asZip := s.receiveZip.Load()
	if choice, ok := s.beam.ZipChoice(id); ok && choice != nil {
		asZip = *choice
	}
	placed, cleanup, duplicates, placeErr := s.placeReceived(files, folder, asZip, nil)
	if placeErr != nil {
		log.Printf("beam save: %s", logLine.Replace(placeErr.Error()))
		_ = os.RemoveAll(stage)
		s.beam.SetState(id, beam.StateFailed)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save"})
		return
	}
	if len(placed) > 0 {
		s.session.AddReceived(placed...)
		s.warmReceived(placed)
		s.recordHistory(placed, folder, offer.FromName)
	}
	for _, source := range cleanup {
		// codeql[go/path-injection]
		_ = os.Remove(source)
	}
	_ = os.RemoveAll(stage)
	s.beam.SetState(id, beam.StateDone)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"state":      beam.StateDone,
		"saved":      len(placed),
		"duplicates": duplicates,
		"folder":     folder,
	})
}

// sendBeamPart streams the not-yet-received bytes of one file as encrypted
// frames. It reports the count the receiver confirmed and whether a failure
// is worth retrying.
func sendBeamPart(client *http.Client, base, offerID, token string, key []byte, index int, sourcePath string, size, offset int64, progress func(int64)) (int64, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if offset > size {
		offset = size
	}
	// Only whole frames are written on the receiver, so a resume always starts
	// at a chunk boundary.
	if offset%beamChunkSize != 0 {
		offset -= offset % beamChunkSize
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return offset, false, err
	}
	defer source.Close()
	if offset > 0 {
		if _, err := source.Seek(offset, io.SeekStart); err != nil {
			return offset, false, err
		}
	}
	aead, err := newBeamAEAD(key)
	if err != nil {
		return offset, false, err
	}
	remaining := size - offset
	target := base + "/api/beam/offer/" + url.PathEscape(offerID) + "/file/" + strconv.Itoa(index) +
		"?offset=" + strconv.FormatInt(offset, 10)
	reader := newBeamEncryptReader(aead, io.LimitReader(source, remaining), offerID, index, uint64(offset/beamChunkSize), progress)
	var body io.Reader = reader
	if remaining == 0 {
		// An empty file has no frames; a plain POST with no body asks the
		// receiver to keep its zero-byte part.
		body = http.NoBody
	}
	req, err := http.NewRequest(http.MethodPost, target, body)
	if err != nil {
		return offset, false, err
	}
	if remaining > 0 {
		req.ContentLength = beamEncryptedSize(remaining)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Beam-Token", token)
	req.Header.Set("X-Beam-E2E", beamE2EVersion)
	resp, err := client.Do(req)
	if err != nil {
		return offset, true, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	var reply struct {
		OK        bool   `json:"ok"`
		Received  int64  `json:"received"`
		Error     string `json:"error"`
		Retryable bool   `json:"retryable"`
	}
	_ = json.Unmarshal(raw, &reply)
	if resp.StatusCode == http.StatusOK && reply.OK {
		return size, false, nil
	}
	if reply.Error == errBeamTampered.Error() {
		return offset, false, errBeamTampered
	}
	retryable := reply.Retryable || resp.StatusCode == http.StatusConflict ||
		resp.StatusCode == http.StatusBadRequest || resp.StatusCode >= 500
	message := reply.Error
	if message == "" {
		message = resp.Status
	}
	received := reply.Received
	if received < 0 {
		received = offset
	}
	return received, retryable, fmt.Errorf("receiver answered %d: %s", resp.StatusCode, message)
}

// beamReceived asks the receiver how much of one file it kept, so a retry
// continues from the exact byte on disk.
func beamReceived(client *http.Client, base, offerID, token string, index int) (int64, bool) {
	target := base + "/api/beam/offer/" + url.PathEscape(offerID) + "/progress"
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("X-Beam-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return 0, false
	}
	var reply struct {
		OK       bool    `json:"ok"`
		Received []int64 `json:"received"`
	}
	if json.Unmarshal(raw, &reply) != nil || !reply.OK || index < 0 || index >= len(reply.Received) {
		return 0, false
	}
	return reply.Received[index], true
}

// finishBeam asks the receiver to place the batch. A dropped connection or a
// 5xx answer is retried a few times; the receiver answers OK for a finish that
// already worked, so the retry can never place the batch twice.
func finishBeam(client *http.Client, base, offerID, token string) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 600 * time.Millisecond)
		}
		err, retry := finishBeamOnce(client, base, offerID, token)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
	}
	return lastErr
}

func finishBeamOnce(client *http.Client, base, offerID, token string) (error, bool) {
	target := base + "/api/beam/offer/" + url.PathEscape(offerID) + "/finish"
	req, err := http.NewRequest(http.MethodPost, target, nil)
	if err != nil {
		return err, false
	}
	req.Header.Set("X-Beam-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return err, true
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	var reply struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &reply)
	if resp.StatusCode != http.StatusOK || !reply.OK {
		if reply.Error != "" {
			return fmt.Errorf("receiver answered %d: %s", resp.StatusCode, reply.Error), resp.StatusCode >= 500
		}
		return fmt.Errorf("receiver answered %d", resp.StatusCode), resp.StatusCode >= 500
	}
	return nil, false
}
