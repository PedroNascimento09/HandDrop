// Placing, archiving and listing received files.

package server

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/applog"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

// logLine removes the characters that let a value forge its own log entry: a
// file name from a phone can carry a newline, and a log entry is one line.
var logLine = strings.NewReplacer("\n", "\\n", "\r", "\\r")

// placeReceived applies the PC-side save choice after the bytes have landed.
// The canonical files are never rewritten; they are either moved to the
// chosen folder or copied into one stored archive. A failed archive falls
// back to loose photos, which is safer than losing a completed transfer.
func (s *Server) placeReceived(files []session.File, folder string, asZip bool, progress func([]session.File)) ([]session.File, []string, int, error) {
	if len(files) == 0 {
		return files, nil, 0, nil
	}
	if folder == "" {
		folder = s.store.Root()
	}
	abs, err := filepath.Abs(folder)
	if err != nil || os.MkdirAll(abs, 0o700) != nil {
		return nil, nil, 0, errors.New("cannot use the save folder")
	}

	// The same photo often leaves the phone twice: once after a retry and
	// once from a second phone. The destination folder is the source of
	// truth, so compare before moving and never create "photo (1).jpg" for
	// bytes that are already there.
	cleanup := make([]string, 0, len(files))
	unique := make([]session.File, 0, len(files))
	skipped := 0
	index := indexDestination(abs)
	for _, file := range files {
		if filepath.Dir(file.Path) != abs && index.contains(file.Path) {
			skipped++
			cleanup = append(cleanup, file.Path)
			if file.PreviewPath != "" {
				cleanup = append(cleanup, file.PreviewPath)
			}
			continue
		}
		unique = append(unique, file)
	}
	files = unique
	if len(files) == 0 {
		return nil, cleanup, skipped, nil
	}

	// A batch that is already one .zip file lands as that file: wrapping it in
	// a second archive would hide the name the sender chose.
	if asZip && !(len(files) == 1 && strings.EqualFold(filepath.Ext(files[0].Name), ".zip")) {
		if placed, ok := zipReceived(files, abs); ok {
			for _, file := range files {
				cleanup = append(cleanup, file.Path)
				if file.PreviewPath != "" {
					cleanup = append(cleanup, file.PreviewPath)
				}
			}
			return placed, cleanup, skipped, nil
		}
		log.Printf("received zip failed; keeping loose originals")
	}

	placed := make([]session.File, 0, len(files))
	working := append([]session.File(nil), files...)
	for at := range working {
		file := &working[at]
		target := file.Path
		if filepath.Dir(file.Path) != abs {
			if file.Rel != "" {
				target, err = s.folderTarget(abs, file.Rel)
				if err != nil {
					return placed, nil, skipped, fmt.Errorf("folder path %s: %w", file.Rel, err)
				}
			} else {
				target = uniquePath(abs, storage.SafeBase(file.Name))
			}
			if err := moveFile(file.Path, target); err != nil {
				// Leave this original in staging and report the failure. The
				// request stays pending with the successful files already
				// updated, so the next Save continues instead of retrying a
				// path that has already moved.
				return placed, nil, skipped, fmt.Errorf("move %s: %w", file.Name, err)
			}
		}
		file.Path = target
		file.Name = filepath.Base(target)
		file.ID = file.Name
		placed = append(placed, *file)
		if progress != nil {
			progress(append([]session.File(nil), working...))
		}
	}
	return placed, cleanup, skipped, nil
}

// destinationIndex answers "does this folder already contain these bytes?"
// without reading the whole folder: files are grouped by size first, and only
// a size match triggers a hash. A save into a folder with thousands of photos
// costs one stat per file plus one read per candidate.
type destinationIndex struct {
	bySize map[int64][]string
	hashes map[string][sha256.Size]byte
}

func indexDestination(folder string) *destinationIndex {
	index := &destinationIndex{
		bySize: make(map[int64][]string),
		hashes: make(map[string][sha256.Size]byte),
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return index
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".part-") || name == ".handdrop.zip" {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}
		index.bySize[info.Size()] = append(index.bySize[info.Size()], filepath.Join(folder, name))
	}
	return index
}

func (index *destinationIndex) digest(path string) ([sha256.Size]byte, bool) {
	if sum, ok := index.hashes[path]; ok {
		return sum, true
	}
	file, err := os.Open(path)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return [sha256.Size]byte{}, false
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	index.hashes[path] = sum
	return sum, true
}

// contains reports whether path holds the same bytes as a file already in the
// destination folder.
func (index *destinationIndex) contains(path string) bool {
	// codeql[go/path-injection]
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return false
	}
	candidates := index.bySize[info.Size()]
	if len(candidates) == 0 {
		return false
	}
	// A folder full of equal-sized files (an export, a camera roll synced
	// twice) would otherwise make one Save read every one of them. The cap is
	// deliberately on the safe side of the trade: an unexamined candidate can
	// only cause a duplicate, never a skipped photo.
	const maxCandidates = 200
	if len(candidates) > maxCandidates {
		candidates = candidates[:maxCandidates]
	}
	want, ok := index.digest(path)
	if !ok {
		return false
	}
	for _, candidate := range candidates {
		if have, ok := index.digest(candidate); ok && have == want {
			return true
		}
	}
	return false
}

func zipReceived(files []session.File, folder string) ([]session.File, bool) {
	name := uniquePath(folder, "handdrop-received-"+time.Now().Format("20060102-150405")+".zip")
	tmp := name + ".part"
	_ = os.Remove(tmp)
	handle, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, false
	}
	success := false
	defer func() {
		// The success path closed the handle already; this only reclaims it
		// and removes the partial archive when an earlier step returned.
		if cerr := handle.Close(); cerr != nil && !success {
			log.Printf("archive cleanup: %v", cerr)
		}
		if !success {
			os.Remove(tmp)
		}
	}()

	writer := zip.NewWriter(handle)
	used := make(map[string]bool, len(files))
	for index, file := range files {
		entryName := storage.SafeBase(file.Name)
		if file.Rel != "" {
			if clean, relErr := storage.SafeRel(file.Rel); relErr == nil {
				entryName = filepath.ToSlash(clean)
			}
		}
		if used[entryName] {
			ext := filepath.Ext(entryName)
			entryName = strings.TrimSuffix(entryName, ext) + "-" + strconv.Itoa(index) + ext
		}
		used[entryName] = true

		part, err := writer.CreateHeader(&zip.FileHeader{Name: entryName, Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return nil, false
		}
		// codeql[go/path-injection]
		source, err := os.Open(file.Path)
		if err != nil {
			return nil, false
		}
		_, copyErr := io.Copy(part, source)
		source.Close()
		if copyErr != nil {
			return nil, false
		}
	}
	if err := writer.Close(); err != nil {
		return nil, false
	}
	if err := handle.Sync(); err != nil {
		return nil, false
	}
	if err := handle.Close(); err != nil {
		return nil, false
	}
	if err := os.Rename(tmp, name); err != nil {
		return nil, false
	}
	success = true

	info, err := os.Stat(name)
	if err != nil {
		os.Remove(name)
		return nil, false
	}
	return []session.File{{
		ID: filepath.Base(name), Name: filepath.Base(name), Path: name,
		Size: info.Size(), Type: "application/zip", At: time.Now(),
	}}, true
}

func moveFile(source, target string) error {
	if source == target {
		return nil
	}
	// codeql[go/path-injection]
	if err := os.Rename(source, target); err == nil {
		return nil
	}

	// codeql[go/path-injection]
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := copyStream(out, in); err != nil {
		if cerr := out.Close(); cerr != nil {
			log.Printf("save cleanup: %v", cerr)
		}
		os.Remove(target)
		return err
	}
	if err := out.Sync(); err != nil {
		if cerr := out.Close(); cerr != nil {
			log.Printf("save cleanup: %v", cerr)
		}
		os.Remove(target)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(target)
		return err
	}

	// The bytes are in the destination now; the staged original is only
	// litter. Saving to another drive copies instead of renaming, and on
	// Windows a scanner or the indexer can hold the fresh source for a moment,
	// so a refused delete must not turn a completed save into an error.
	for attempt := 0; attempt < 5; attempt++ {
		// codeql[go/path-injection]
		if err := os.Remove(source); err == nil || os.IsNotExist(err) {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 40 * time.Millisecond)
	}
	log.Printf("placed %s but left the staged copy at %s", logLine.Replace(target), logLine.Replace(source))
	return nil
}

// maxUniqueAttempts bounds the search for a free name. A stat that fails for
// a reason other than "does not exist" — a permission problem, or a parent
// that is not a directory — answers the same way on every attempt, so an
// unbounded loop spins forever and the save never returns.
const maxUniqueAttempts = 1000

func uniquePath(folder, name string) string {
	candidate := filepath.Join(folder, storage.SafeBase(name))
	if settled := nameSettled(candidate); settled {
		return candidate
	}
	ext := filepath.Ext(candidate)
	base := strings.TrimSuffix(candidate, ext)
	for index := 1; index <= maxUniqueAttempts; index++ {
		candidate = fmt.Sprintf("%s-%d%s", base, index, ext)
		if settled := nameSettled(candidate); settled {
			return candidate
		}
	}
	// A thousand names are taken, which one folder full of identical photos
	// can reach. A timestamped name is the last resort; the write that
	// follows reports any real failure.
	return fmt.Sprintf("%s-%s%s", base, strconv.FormatInt(time.Now().UnixNano(), 36), ext)
}

// nameSettled reports whether another attempt cannot change the answer: the
// name is free, or stat failed for a reason (permissions, a parent that is not
// a directory) that will fail identically every time.
func nameSettled(path string) bool {
	// codeql[go/path-injection]
	_, err := os.Stat(path)
	return err != nil
}

// removeDropFile deletes one discarded photo and the archive built from the
// batch, so a ZIP the phone still asks for never carries a photo it discarded.
func removeDropFile(file drops.File) {
	for _, path := range []string{file.Path, file.PreviewPath} {
		if path != "" {
			os.Remove(path)
		}
	}
	if file.Path != "" {
		os.Remove(filepath.Join(filepath.Dir(file.Path), ".handdrop.zip"))
	}
}

func removeDropFiles(drop drops.Drop) {
	if len(drop.Files) > 0 {
		os.RemoveAll(filepath.Dir(drop.Files[0].Path))
	}
}

func (s *Server) handleReceived(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "received": s.receivedPayload()})
}

// warmReceived starts small-preview work only after the received list has
// been updated. WarmTiles only enqueues; it never decodes in the request path.
func (s *Server) warmReceived(files []session.File) {
	if s.store == nil || len(files) == 0 {
		return
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file.Path != "" {
			paths = append(paths, file.Path)
		}
	}
	warmPaths(s.store, paths)
}

// warmPaths is an indirection for the receive-handler test. Production always
// uses Store.WarmTiles, which only enqueues work.
var warmPaths = func(store *storage.Store, paths []string) {
	store.WarmTiles(paths)
}

// prioritizePaths is the visible-row promotion used by the desktop list.
// IDs are resolved against the session here, so a browser never supplies a
// filesystem path. It is a variable for the same reason as warmPaths: tests
// need to observe the resolved order without decoding a real image.
var prioritizePaths = func(store *storage.Store, paths []string) {
	store.WarmTilesFirst(paths)
}

// handleReceivedWarm promotes the rows the desktop is currently showing (and
// its small margin) ahead of the rest of a large receive batch. The body is
// only IDs; unknown or cleared IDs are ignored, and the response never echoes
// a local path.
func (s *Server) handleReceivedWarm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	if len(body.IDs) > 256 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "too many ids"})
		return
	}
	byID := make(map[string]session.File, len(body.IDs))
	for _, file := range s.session.Received() {
		byID[file.ID] = file
	}
	paths := make([]string, 0, len(body.IDs))
	seen := make(map[string]bool, len(body.IDs))
	for _, id := range body.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if file, ok := byID[id]; ok && file.Path != "" {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) > 0 {
		prioritizePaths(s.store, paths)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": len(paths)})
}

func (s *Server) handleClearReceived(w http.ResponseWriter, r *http.Request) {
	s.session.ClearReceived()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReceivedFile(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	for _, file := range s.session.Received() {
		if file.ID == id {
			if r.URL.Query().Get("thumb") == "1" {
				if thumb, thumbType, ok := s.store.TileFor(file.Path); ok {
					serveInline(w, r, thumb, filepath.Base(thumb), thumbType)
					return
				}
				// The small cache is optional. Falling back to the large preview
				// keeps old or exotic images visible without ever serving the
				// full original as a thumbnail.
				if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
					serveInline(w, r, preview, filepath.Base(preview), previewType)
					return
				}
				writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no preview"})
				return
			}
			if r.URL.Query().Get("preview") == "1" {
				if preview, previewType, ok := s.store.PreviewFor(file.Path); ok {
					serveInline(w, r, preview, filepath.Base(preview), previewType)
					return
				}
			}
			serveInline(w, r, file.Path, file.Name, file.Type)
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
}

// handleReceivedAction opens or reveals one received file. IDs, not client
// paths, cross the wire; the server resolves the path from its own session.
func (s *Server) handleReceivedAction(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	var target string
	for _, file := range s.session.Received() {
		if file.ID == id {
			target = file.Path
			break
		}
	}
	if target == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	if info, err := os.Stat(target); err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "that file is no longer on disk"})
		return
	}
	launch := openTarget
	if strings.HasSuffix(r.URL.Path, "/reveal") {
		launch = revealTarget
	}
	if err := launch(target); err != nil {
		log.Printf("received action %s: %v", logLine.Replace(r.URL.Path), err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not use the file"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOpenFolder(w http.ResponseWriter, r *http.Request) {
	target := s.receiveFolder()
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		target = s.store.Root()
	}
	// Before the first save the default folder does not exist yet. Open the
	// nearest folder that does instead of creating an empty HandDrop folder.
	target = nearestExistingDir(target)
	// openTarget is the same indirection the received-file actions use, so a
	// test can observe the path without opening Explorer on this desktop.
	if err := openTarget(target); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not open"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// usableFolder reports whether path is a folder or can be created inside an
// existing folder. It never creates anything, so asking for a receive code
// does not leave an empty destination behind.
func usableFolder(path string) bool {
	for {
		info, err := os.Stat(path)
		if err == nil {
			return info.IsDir()
		}
		if !os.IsNotExist(err) {
			return false
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func nearestExistingDir(path string) string {
	for {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}

// handleOpenLog opens the log file, or its folder when the file was never
// created (logging unavailable). It stays loopback-only like every other
// action that touches this PC.
func (s *Server) handleOpenLog(w http.ResponseWriter, r *http.Request) {
	target := applog.Path()
	if target == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no log file"})
		return
	}
	if _, err := os.Stat(target); err != nil {
		target = filepath.Dir(target)
	}
	if err := openTarget(target); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not open"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": applog.Path()})
}

// sharedEntry and receivedEntry are structs instead of maps: the state poll
// rebuilds these lists on every request, and a map per file dominated the
// allocation cost with a long received history. The JSON field names stay the
// same.
type sharedEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

type receivedEntry struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Type    string    `json:"type"`
	At      time.Time `json:"at"`
	URL     string    `json:"url"`
	Preview string    `json:"preview,omitempty"`
	Thumb   string    `json:"thumb,omitempty"`
}

func (s *Server) sharedPayload() []sharedEntry {
	files := s.session.Shared()
	out := make([]sharedEntry, 0, len(files))
	for _, file := range files {
		out = append(out, sharedEntry{
			ID:   file.ID,
			Name: file.Name,
			Size: file.Size,
			Type: file.Type,
		})
	}
	return out
}

func (s *Server) receivedPayload() []receivedEntry {
	files := s.session.Received()
	out := make([]receivedEntry, 0, len(files))
	for _, file := range files {
		escaped := url.PathEscape(file.ID)
		entry := receivedEntry{
			ID:   file.ID,
			Name: file.Name,
			Size: file.Size,
			Type: file.Type,
			At:   file.At,
			URL:  "/received/" + escaped,
		}
		if strings.HasPrefix(file.Type, "image/") {
			entry.Preview = "/received/" + escaped + "?preview=1"
			entry.Thumb = "/received/" + escaped + "?thumb=1"
		}
		out = append(out, entry)
	}
	return out
}

// folderTarget rebuilds a folder upload below the destination. The relative
// path is validated again here (never trusted from the phone), no component
// may be a symlink, and a name that already exists gets a suffix instead of
// overwriting what the person already has.
func (s *Server) folderTarget(root, rel string) (string, error) {
	clean, err := storage.SafeRel(rel)
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rootAbs, clean)
	inside, err := filepath.Rel(rootAbs, target)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(os.PathSeparator)) {
		return "", storage.ErrUnsafePath
	}
	// A destination that already contains a symlinked directory must not be
	// followed: writeFile would otherwise create the file wherever the link
	// points, outside the folder the person chose.
	current := rootAbs
	for _, part := range strings.Split(inside, string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		// codeql[go/path-injection]
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			break
		}
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", storage.ErrUnsafePath
		}
	}
	// codeql[go/path-injection]
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	return uniqueRawPath(filepath.Dir(target), filepath.Base(target)), nil
}

// uniqueRawPath is uniquePath for a name that storage already sanitised: it
// keeps spaces and other readable characters instead of running SafeBase on a
// folder segment a second time.
func uniqueRawPath(folder, name string) string {
	candidate := filepath.Join(folder, name)
	if nameSettled(candidate) {
		return candidate
	}
	ext := filepath.Ext(candidate)
	base := strings.TrimSuffix(candidate, ext)
	for index := 1; index <= maxUniqueAttempts; index++ {
		candidate = fmt.Sprintf("%s-%d%s", base, index, ext)
		if nameSettled(candidate) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%s%s", base, strconv.FormatInt(time.Now().UnixNano(), 36), ext)
}
