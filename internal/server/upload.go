// Multipart streaming and the upload error vocabulary.

package server

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

var (
	errInvalidForm  = errors.New("invalid form")
	errTooLarge     = errors.New("file too large")
	errTooManyFiles = errors.New("too many files")
	errEmptyFile    = storage.ErrEmpty
	// errBusy means every upload slot was taken for longer than the caller is
	// willing to wait. It is retryable: nothing was read and nothing was lost.
	errBusy = errors.New("server busy")
	// errUploadInterrupted means the multipart stream ended before the
	// client's declared/expected body was complete. It is deliberately
	// separate from a malformed form: the phone may retry the same code.
	errUploadInterrupted = errors.New("upload interrupted")
)

// receiveParts streams a multipart body into dir and returns one entry per
// file. Names are generated on the server, never taken from the client.
// maxConcurrentUploads is the number of batches written to disk at once. The
// byte and file limits bound one batch; this bounds the queue behind it.
const maxConcurrentUploads = 4

// defaultUploadWait is how long a new batch waits for a slot before it is told
// to retry. A phone that is told to try again in a moment is better served
// than one that spends a minute trickling into a full disk queue. The server
// keeps its own copy in uploadWait so a test can shorten it.
const defaultUploadWait = 20 * time.Second

// acquireUpload takes one of the batch slots, or gives up after uploadWait.
// Every path that writes a phone batch to disk goes through it: the tray's
// drop, the Send tab and a linked phone. The gate lived only in the drop, so
// the two paths a returning phone uses every day could queue any number of
// batches on one disk, which is the case the cap exists for.
func (s *Server) acquireUpload() (func(), error) {
	if s.uploads == nil {
		return func() {}, nil
	}
	wait := s.uploadWait
	if wait <= 0 {
		wait = defaultUploadWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case s.uploads <- struct{}{}:
		return func() { <-s.uploads }, nil
	case <-timer.C:
		return nil, errBusy
	}
}

func (s *Server) receiveParts(w http.ResponseWriter, r *http.Request, dir string) ([]drops.File, error) {
	release, err := s.acquireUpload()
	if err != nil {
		return nil, err
	}
	defer release()

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, errInvalidForm
	}

	body := http.MaxBytesReader(w, r.Body, maxUpload)
	reader := multipart.NewReader(body, params["boundary"])

	var files []drops.File
	pendingRel := ""
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, errTooLarge
			}
			return nil, describeUploadError(err)
		}

		// A folder batch names each file's relative path in a `path` field
		// before its bytes, the same wire form the phone folder picker uses.
		if part.FormName() == "path" {
			raw, readErr := io.ReadAll(io.LimitReader(part, 4096))
			part.Close()
			if readErr != nil {
				return nil, describeUploadError(readErr)
			}
			pendingRel = string(raw)
			continue
		}

		name := part.FileName()
		if name == "" {
			part.Close()
			continue
		}
		if len(files) >= config.MaxBatchFiles {
			part.Close()
			return nil, errTooManyFiles
		}

		rel := pendingRel
		pendingRel = ""
		saved, err := s.saveIntoRel(dir, rel, part, name)
		part.Close()
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, errTooLarge
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, describeUploadError(err)
			}
			return nil, err
		}

		files = append(files, drops.File{
			ID:          saved.ID,
			Name:        saved.Name,
			Path:        saved.Path,
			PreviewPath: saved.PreviewPath,
			PreviewType: saved.PreviewType,
			Type:        saved.Type,
			Size:        saved.Size,
			Rel:         saved.Rel,
		})
	}

	if len(files) == 0 {
		return nil, errInvalidForm
	}
	return files, nil
}

func uploadStatus(err error) int {
	switch {
	case errors.Is(err, errTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errInvalidForm):
		return http.StatusBadRequest
	case errors.Is(err, errTooManyFiles):
		return http.StatusBadRequest
	case errors.Is(err, errEmptyFile):
		return http.StatusBadRequest
	case errors.Is(err, errBusy):
		return http.StatusServiceUnavailable
	case errors.Is(err, errUploadInterrupted):
		return http.StatusBadRequest
	default:
		if diskFull(err) {
			return http.StatusInsufficientStorage
		}
		return http.StatusInternalServerError
	}
}

// uploadMessage keeps raw filesystem paths and operating-system wording out
// of a phone response. The phone gets a short, actionable explanation; the
// detailed error is still available to the PC's log/tests.
func uploadMessage(err error) string {
	switch {
	case errors.Is(err, errUploadInterrupted):
		return "Upload interrupted. Try again; files already on the PC will not be duplicated."
	case errors.Is(err, errTooLarge):
		return "That batch is too large. Try fewer or smaller files."
	case errors.Is(err, errTooManyFiles):
		return "That batch has too many files. The limit is 1,000."
	case errors.Is(err, errBusy):
		return "The PC is already receiving another batch. Try again in a moment."
	case errors.Is(err, errEmptyFile):
		return "An empty file was not saved."
	case diskFull(err):
		return "The PC is out of disk space. Free some space and try again."
	case err != nil && (os.IsPermission(err) || strings.Contains(strings.ToLower(err.Error()), "access is denied")):
		return "The PC cannot write to the save folder. Choose another folder or fix its permissions."
	case errors.Is(err, errInvalidForm):
		return "The upload form was incomplete. Try again."
	default:
		return "The PC could not save the files. Try again."
	}
}

func diskFull(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "no space left on device") ||
		strings.Contains(text, "not enough space on the disk") ||
		strings.Contains(text, "disk full") ||
		strings.Contains(text, "insufficient storage")
}

func writeUploadFailure(w http.ResponseWriter, err error, retryable bool) {
	status := uploadStatus(err)
	if errors.Is(err, errUploadInterrupted) || errors.Is(err, errBusy) {
		retryable = true
	}
	writeJSON(w, status, map[string]any{
		"ok":        false,
		"error":     uploadMessage(err),
		"retryable": retryable,
	})
}

// rejectBodyTooLarge is the cheap door in front of a multipart parser. A
// browser sends Content-Length for FormData, so an obviously oversized batch
// is refused before the server creates a temp directory or reads a byte.
func rejectBodyTooLarge(w http.ResponseWriter, r *http.Request) bool {
	if r.ContentLength > maxUpload {
		w.Header().Set("Connection", "close")
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"ok":    false,
			"error": "too large",
			"limit": maxUpload,
		})
		return true
	}
	return false
}

// describeUploadError is used by tests and by the multipart parsers that
// need to keep the cause while returning a stable sentinel to the caller.
func describeUploadError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", errUploadInterrupted, err)
}
