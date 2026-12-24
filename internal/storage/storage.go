package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var ErrDuplicate = errors.New("duplicate file")
var ErrEmpty = errors.New("empty file")

const maxSeen = 20000

const (
	// The preview directory is temporary, but a long-running desktop session
	// can still collect thousands of revisions after files are replaced or
	// cleared. These are the explicit housekeeping limits: every 32 cache
	// writes, remove entries older than previewMaxAge and then the oldest
	// entries above previewMaxEntries.
	previewMaxAge     = 6 * time.Hour
	previewMaxEntries = 1200
	previewPruneEvery = 32
)

type Converter interface {
	ConvertHEIC(src, dst string) error
}

type Saved struct {
	Name string
	// Path is always the file exactly as it arrived. Resolution, pixels and
	// metadata are never rewritten. HEIC gets a separate PreviewPath for the
	// desktop thumbnail; that JPEG is never the canonical download.
	Path        string
	Original    string
	PreviewPath string
	PreviewType string
	Size        int64
	ContentType string
	Duplicate   bool
	Converted   bool
	// Rel is the relative path a folder upload arrived with, "" when the
	// file was picked on its own. It is only a description of the staged
	// path; the server re-validates it before writing into a destination.
	Rel string
}

type Store struct {
	root          string
	converter     Converter
	mu            sync.Mutex
	seen          map[string]struct{}
	seenOrder     []string
	pending       map[string]struct{}
	counter       int
	previewMu     sync.Mutex
	previewDir    string
	previewLocks  sync.Map
	previewWrites int
	lastPrune     time.Time
	prewarm       *prewarmer

	// Preview diagnostics are updated by the cache hot paths. They are
	// counters, never a place to record a source path or a client identity.
	tilesBuilt    atomic.Int64
	tileCacheHits atomic.Int64
	tileFailures  atomic.Int64
	tileCoalesced atomic.Int64
}

func New(root string, converter Converter) (*Store, error) {
	// The destination is created by the first save, never by opening the app:
	// the default Downloads/HandDrop folder must not appear empty.
	if info, err := os.Stat(root); err == nil {
		if !info.IsDir() {
			return nil, fmt.Errorf("destination %s is not a folder", root)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	store := &Store{
		root:       root,
		converter:  converter,
		seen:       make(map[string]struct{}),
		pending:    make(map[string]struct{}),
		previewDir: filepath.Join(os.TempDir(), "handdrop-previews"),
	}
	store.prewarm = newPrewarmer(2, store.buildTile)
	return store, nil
}

// SetPreviewDir keeps thumbnails out of the user's destination. The server
// points this at its own temporary cache and removes it on shutdown.
func (s *Store) SetPreviewDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	s.previewMu.Lock()
	s.previewDir = dir
	s.previewMu.Unlock()
}

func (s *Store) Root() string {
	return s.root
}

// WarmTiles queues small tiles for files that have just been registered as
// received. Only the small tile is built here; the larger preview is made on
// demand when someone opens the photo. It returns after a short queue
// operation; the fixed worker pool does the decoding. Non-images are ignored
// here, and a closed store simply drops the request instead of starting a
// goroutine that outlives shutdown.
func (s *Store) WarmTiles(paths []string) {
	s.warmTiles(paths, false)
}

// WarmTilesFirst promotes paths the desktop is showing. A path already in
// the backlog is moved into the high queue without changing the order of the
// other visible rows; a path already decoding is left alone.
func (s *Store) WarmTilesFirst(paths []string) {
	s.warmTiles(paths, true)
}

func (s *Store) warmTiles(paths []string, first bool) {
	if s == nil || s.prewarm == nil {
		return
	}
	filtered := make([]string, 0, len(paths))
	for _, path := range paths {
		if isRaster(path) || isHEIC(path) {
			filtered = append(filtered, path)
		}
	}
	if len(filtered) > 0 {
		s.prewarm.add(filtered, first)
	}
}

// StopPreviews closes the queue and waits for any preview already being
// decoded. It must run before the server removes the temporary preview
// directory, or a worker could recreate it during shutdown.
func (s *Store) StopPreviews() {
	if s == nil || s.prewarm == nil {
		return
	}
	s.prewarm.close()
}

func (s *Store) buildTile(path string) {
	_, _, _ = s.TileFor(path)
}

func cachePath(dir, revision, source, suffix string) (string, bool) {
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	identity := fmt.Sprintf("%s\x00%d\x00%d", filepath.Clean(source), info.ModTime().UnixNano(), info.Size())
	sum := sha256.Sum256([]byte(revision + "\x00" + identity))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+suffix), true
}

// notePreviewWrite keeps cache housekeeping off the hot path. The queue and
// the handlers only pay a counter increment; every 32 completed previews (or
// after ten quiet minutes) the oldest excess and stale files are removed.
func (s *Store) notePreviewWrite(dir string) {
	s.previewMu.Lock()
	s.previewWrites++
	due := s.previewWrites%previewPruneEvery == 0 || time.Since(s.lastPrune) >= 10*time.Minute
	if due {
		s.lastPrune = time.Now()
	}
	s.previewMu.Unlock()
	if due {
		s.prunePreviews(dir, previewMaxAge, previewMaxEntries)
	}
}

// prunePreviews applies the explicit cache policy: files older than maxAge
// are removed, then the oldest files above maxEntries are removed. A deleted
// original cannot be detected from a hashed cache name, so the age and cap are
// intentionally source-agnostic and bounded. The directory is also removed
// wholesale when the server shuts down.
func (s *Store) prunePreviews(dir string, maxAge time.Duration, maxEntries int) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	type cacheEntry struct {
		path string
		mod  time.Time
	}
	files := make([]cacheEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".jpg") || strings.Contains(name, ".part") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, cacheEntry{path: filepath.Join(dir, name), mod: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	removed := 0
	for index, file := range files {
		remaining := len(files) - index
		stale := maxAge > 0 && time.Since(file.mod) > maxAge
		excess := maxEntries >= 0 && remaining > maxEntries
		if !stale && !excess {
			continue
		}
		if err := os.Remove(file.path); err == nil {
			removed++
		}
	}
	return removed
}

func (s *Store) Save(r io.Reader, device, original string) (Saved, error) {
	return s.save(s.root, r, device, original, true, true, "")
}

// SaveInto stages an upload under a caller-owned directory while keeping the
// store's duplicate detection. The receive flow uses this so a phone batch is
// not committed to the user's destination until the PC confirms Save.
func (s *Store) SaveInto(root string, r io.Reader, device, original string) (Saved, error) {
	if root == "" {
		root = s.root
	}
	// Staged files may later be discarded, so they must not poison the
	// duplicate set for a future genuine upload of the same photo.
	return s.save(root, r, device, original, false, false, "")
}

// SaveIntoRel stages a file under a folder-upload's relative path, keeping
// every subdirectory below the caller-owned root. SafeRel must have accepted
// the path first; the segment is sanitised again here so a caller cannot
// smuggle a separator through.
func (s *Store) SaveIntoRel(root, rel string, r io.Reader, device, original string) (Saved, error) {
	if root == "" {
		root = s.root
	}
	return s.save(root, r, device, original, false, false, rel)
}

// SaveTo saves a file into a caller-chosen destination folder with the same
// duplicate tracking and sync as Save. An empty root means the store's
// default destination. Linked phones with a folder of their own use this.
func (s *Store) SaveTo(root string, r io.Reader, device, original string) (Saved, error) {
	if root == "" {
		root = s.root
	}
	return s.save(root, r, device, original, true, true, "")
}

// SaveToRel is SaveTo for a folder upload's relative path, keeping every
// subdirectory below the chosen root.
func (s *Store) SaveToRel(root, rel string, r io.Reader, device, original string) (Saved, error) {
	if root == "" {
		root = s.root
	}
	return s.save(root, r, device, original, true, true, rel)
}

// saveBufferSize is the copy buffer for uploads: large enough to keep disk
// and network streams busy without holding a whole file in memory.
const saveBufferSize = 256 << 10

func (s *Store) save(root string, r io.Reader, device, original string, trackDuplicate, syncTemp bool, rel string) (Saved, error) {
	now := time.Now()
	dir := filepath.Join(root, now.Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Saved{}, err
	}

	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return Saved{}, err
	}
	tmpName := tmp.Name()
	discard := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	var digest hash.Hash
	if trackDuplicate {
		digest = sha256.New()
	}
	head := make([]byte, 0, 16)
	buf := make([]byte, saveBufferSize)
	var size int64

	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			if len(head) < 16 {
				take := 16 - len(head)
				if take > n {
					take = n
				}
				head = append(head, buf[:take]...)
			}
			if digest != nil {
				digest.Write(buf[:n])
			}
			if _, writeErr := tmp.Write(buf[:n]); writeErr != nil {
				discard()
				return Saved{}, writeErr
			}
			size += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			discard()
			return Saved{}, readErr
		}
	}

	// Staged copies (receive previews, folder batches waiting for Save) are
	// temporary until the user commits them, so they skip the disk flush. The
	// final Save still syncs before the file goes into the destination.
	if syncTemp {
		if err := tmp.Sync(); err != nil {
			os.Remove(tmpName)
			return Saved{}, err
		}
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return Saved{}, err
	}
	if size == 0 {
		os.Remove(tmpName)
		return Saved{}, ErrEmpty
	}

	sum := ""
	if digest != nil {
		sum = hex.EncodeToString(digest.Sum(nil))
	}

	s.mu.Lock()
	if trackDuplicate {
		_, seen := s.seen[sum]
		_, inFlight := s.pending[sum]
		if seen || inFlight {
			s.mu.Unlock()
			os.Remove(tmpName)
			return Saved{Name: original, Size: size, Duplicate: true}, ErrDuplicate
		}
		s.pending[sum] = struct{}{}
	}
	s.counter++
	index := s.counter
	s.mu.Unlock()
	release := func() {
		if !trackDuplicate {
			return
		}
		s.mu.Lock()
		delete(s.pending, sum)
		s.mu.Unlock()
	}

	saved, err := s.placeTemp(tmpName, now, root, rel, device, original, head, size, index)
	if err != nil {
		os.Remove(tmpName)
		release()
		return Saved{}, err
	}
	if trackDuplicate {
		s.mu.Lock()
		delete(s.pending, sum)
		s.rememberSeenLocked(sum)
		s.mu.Unlock()
	}
	return saved, nil
}

// SaveStaged adopts a complete temporary file as a final upload. The phone
// chunk door already wrote every byte to disk; this hashes that copy and
// moves it into the destination, so a multi-gigabyte file is never written
// twice just to change its name. On the same drive the move is a rename; on
// another drive it falls back to one copy. The caller owns path if this
// returns an error, so a duplicate or failed save leaves cleanup to it.
func (s *Store) SaveStaged(path, rel, device, original string) (Saved, error) {
	return s.SaveStagedTo(s.root, path, rel, device, original)
}

// SaveStagedTo is SaveStaged into a caller-chosen destination folder; an
// empty root keeps the store's default destination.
func (s *Store) SaveStagedTo(root, path, rel, device, original string) (Saved, error) {
	if root == "" {
		root = s.root
	}
	now := time.Now()
	file, err := os.Open(path)
	if err != nil {
		return Saved{}, err
	}
	digest := sha256.New()
	head := make([]byte, 0, 16)
	buf := make([]byte, saveBufferSize)
	var size int64
	for {
		n, readErr := file.Read(buf)
		if n > 0 {
			if len(head) < 16 {
				take := 16 - len(head)
				if take > n {
					take = n
				}
				head = append(head, buf[:take]...)
			}
			digest.Write(buf[:n])
			size += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			file.Close()
			return Saved{}, readErr
		}
	}
	if err := file.Close(); err != nil {
		return Saved{}, err
	}
	if size == 0 {
		return Saved{}, ErrEmpty
	}

	sum := hex.EncodeToString(digest.Sum(nil))
	s.mu.Lock()
	_, seen := s.seen[sum]
	_, inFlight := s.pending[sum]
	if seen || inFlight {
		s.mu.Unlock()
		return Saved{Name: original, Size: size, Duplicate: true}, ErrDuplicate
	}
	s.pending[sum] = struct{}{}
	s.counter++
	index := s.counter
	s.mu.Unlock()

	saved, err := s.placeTemp(path, now, root, rel, device, original, head, size, index)
	if err != nil {
		s.mu.Lock()
		delete(s.pending, sum)
		s.mu.Unlock()
		return Saved{}, err
	}
	s.mu.Lock()
	delete(s.pending, sum)
	s.rememberSeenLocked(sum)
	s.mu.Unlock()
	return saved, nil
}

// placeTemp gives a written temp file its final name inside the dated folder
// (or a folder batch's relative directory). Same-drive moves are one rename;
// a cross-drive move is a single copy that keeps the source until it works.
func (s *Store) placeTemp(tmpName string, now time.Time, root, rel, device, original string, head []byte, size int64, index int) (Saved, error) {
	dir := filepath.Join(root, now.Format("2006-01-02"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Saved{}, err
	}
	ext := sniff(head, original)
	name := ""
	if rel != "" {
		// A folder keeps its own structure and names; only the last segment is
		// sanitised, and the relative directory is created below the root.
		if dirRel := filepath.Dir(rel); dirRel != "." {
			dir = filepath.Join(dir, dirRel)
			// codeql[go/path-injection]
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return Saved{}, err
			}
		}
		name = safeSegment(filepath.Base(rel))
		if name == "" {
			name = "file"
		}
		if filepath.Ext(name) == "" {
			name += ext
		}
	} else {
		name = fmt.Sprintf("%s_%s_%03d%s", now.Format("15-04-05"), slug(device), index, ext)
		if !mediaExtension(ext) {
			// A document keeps the name it was sent with: "Quarterly report.pdf"
			// is what the person will look for on the PC, and a timestamp in front
			// of it helps nobody. Photos and videos keep the time-ordered name the
			// gallery flow has always produced, and an unnamed upload keeps it too.
			if base := documentBase(original); base != "" {
				name = base + ext
			}
		}
	}
	base := strings.TrimSuffix(name, ext)
	final := filepath.Join(dir, name)
	for suffix := 1; ; suffix++ {
		if _, err := os.Stat(final); errors.Is(err, os.ErrNotExist) {
			break
		}
		final = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, suffix, ext))
	}

	if err := moveStagedFile(tmpName, final); err != nil {
		return Saved{}, err
	}

	relOut := ""
	if rel != "" {
		relOut = filepath.ToSlash(filepath.Join(filepath.Dir(rel), filepath.Base(final)))
	}
	return Saved{
		Name:        filepath.Base(final),
		Path:        final,
		Original:    final,
		Size:        size,
		ContentType: contentType(ext),
		Rel:         relOut,
	}, nil
}

// moveStagedFile renames source over target; when the two live on different
// drives it copies once, syncs the destination and removes the source.
func moveStagedFile(source, target string) error {
	if err := os.Rename(source, target); err == nil {
		return nil
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, saveBufferSize)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		out.Close()
		os.Remove(target)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(target)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(target)
		return err
	}
	in.Close()
	os.Remove(source)
	return nil
}

// PreviewFor builds (or reuses) a display JPEG in the preview cache. It is
// deliberately lazy: a phone upload must not wait up to 45 seconds for a
// converter, and the original must never be accompanied by a sidecar JPEG in
// the user's folder.
func (s *Store) PreviewFor(path string) (string, string, bool) {
	if !isHEIC(path) && !isRaster(path) {
		return "", "", false
	}

	s.previewMu.Lock()
	dir := s.previewDir
	s.previewMu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", false
	}
	final, ok := cachePath(dir, previewRevision, path, ".jpg")
	if !ok {
		return "", "", false
	}
	lockValue, _ := s.previewLocks.LoadOrStore(final, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	if info, err := os.Stat(final); err == nil && info.Size() > 0 {
		return final, "image/jpeg", true
	}
	tmp := final + ".part.jpg"
	_ = os.Remove(tmp)
	var thumb, tile []byte
	if isHEIC(path) {
		if s.converter == nil {
			return "", "", false
		}
		if err := s.converter.ConvertHEIC(path, tmp); err != nil {
			_ = os.Remove(tmp)
			return "", "", false
		}
		// The converter writes the full frame; the card wants a crisp but
		// bounded thumbnail, so the converted JPEG is scaled here too. A
		// 1024 px preview is sharp on a 3x phone instead of looking soft.
		// If the converter produced a JPEG this decoder cannot read, still
		// hand it to the browser instead of losing the preview entirely.
		var err error
		thumb, tile, err = previewAndTileJPEG(tmp)
		if err != nil {
			converted, readErr := os.ReadFile(tmp)
			if readErr != nil {
				_ = os.Remove(tmp)
				return "", "", false
			}
			thumb = converted
		}
	} else {
		var err error
		thumb, tile, err = previewAndTileJPEG(path)
		if err != nil {
			return "", "", false
		}
	}
	if err := os.WriteFile(tmp, thumb, 0o600); err != nil {
		_ = os.Remove(tmp)
		return "", "", false
	}
	if info, err := os.Stat(tmp); err != nil || info.Size() == 0 {
		_ = os.Remove(tmp)
		return "", "", false
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", "", false
	}
	s.notePreviewWrite(dir)
	// The tile came from the same frame, so TileFor never decodes the preview
	// file again just to fill a 32 px row. A tile already in the cache (built
	// straight from the photo by TileFor) is kept as it is.
	if len(tile) > 0 {
		if name, ok := cachePath(dir, tileRevision, path, "-tile.jpg"); ok {
			if info, err := os.Stat(name); err != nil || info.Size() == 0 {
				part := name + ".part.jpg"
				if err := os.WriteFile(part, tile, 0o600); err == nil {
					if err := os.Rename(part, name); err != nil {
						_ = os.Remove(part)
					}
				}
			}
		}
	}
	return final, "image/jpeg", true
}

// TileFor builds (or reuses) the small preview used by compact received rows.
// For raster photos it decodes the original straight to tile size and never
// creates the large 2048 px preview, which keeps a photo batch light: the big
// preview is only made when the photo is actually opened. If the small cache
// cannot be built the caller keeps a safe fallback: the large preview still
// exists and can be served instead.
func (s *Store) TileFor(path string) (string, string, bool) {
	if !isHEIC(path) && !isRaster(path) {
		return "", "", false
	}
	fail := func() (string, string, bool) {
		s.tileFailures.Add(1)
		return "", "", false
	}
	s.previewMu.Lock()
	dir := s.previewDir
	s.previewMu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail()
	}

	final, ok := cachePath(dir, tileRevision, path, "-tile.jpg")
	if !ok {
		return fail()
	}
	lockValue, _ := s.previewLocks.LoadOrStore(final, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	if !lock.TryLock() {
		// Another request is already building this exact cache entry. Join
		// that completion instead of decoding the source a second time.
		s.tileCoalesced.Add(1)
		lock.Lock()
	}
	defer lock.Unlock()

	if info, err := os.Stat(final); err == nil && info.Size() > 0 {
		s.tileCacheHits.Add(1)
		return final, "image/jpeg", true
	}
	if !isHEIC(path) {
		tile, err := tileJPEG(path)
		if err != nil {
			return fail()
		}
		if s.writeTile(dir, final, tile) {
			s.tilesBuilt.Add(1)
			return final, "image/jpeg", true
		}
		return fail()
	}
	// HEIC has no direct raster decode, so the converter writes a temporary
	// JPEG; PreviewFor converts once and leaves the tile beside the preview.
	preview, _, available := s.PreviewFor(path)
	if !available {
		return fail()
	}
	if info, err := os.Stat(final); err == nil && info.Size() > 0 {
		s.tileCacheHits.Add(1)
		return final, "image/jpeg", true
	}
	tile, err := tileJPEG(preview)
	if err != nil {
		return fail()
	}
	if !s.writeTile(dir, final, tile) {
		return fail()
	}
	s.tilesBuilt.Add(1)
	return final, "image/jpeg", true
}

// writeTile stores a finished tile atomically in the cache, so a reader never
// sees a half-written file.
func (s *Store) writeTile(dir, final string, tile []byte) bool {
	tmp := final + ".part.jpg"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, tile, 0o600); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	if info, err := os.Stat(tmp); err != nil || info.Size() == 0 {
		_ = os.Remove(tmp)
		return false
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	s.notePreviewWrite(dir)
	return true
}

// FullJPEGFor converts a HEIC photo to a full-resolution JPEG, which is what
// phones that cannot decode HEIC need for the gallery. The conversion is
// cached in the preview directory; the HEIC original is never modified.
func (s *Store) FullJPEGFor(path string) (string, string, bool) {
	if !isHEIC(path) {
		return "", "", false
	}

	s.previewMu.Lock()
	dir := s.previewDir
	s.previewMu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", false
	}
	final, ok := cachePath(dir, "full-jpeg-v1", path, "-full.jpg")
	if !ok {
		return "", "", false
	}
	lockValue, _ := s.previewLocks.LoadOrStore(final, &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	if info, err := os.Stat(final); err == nil && info.Size() > 0 {
		return final, "image/jpeg", true
	}
	if s.converter == nil {
		return "", "", false
	}
	tmp := final + ".part.jpg"
	_ = os.Remove(tmp)
	if err := s.converter.ConvertHEIC(path, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", "", false
	}
	if info, err := os.Stat(tmp); err != nil || info.Size() == 0 {
		_ = os.Remove(tmp)
		return "", "", false
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", "", false
	}
	s.notePreviewWrite(dir)
	return final, "image/jpeg", true
}

func isHEIC(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".heic" || ext == ".heif"
}

func (s *Store) rememberSeenLocked(sum string) {
	if _, exists := s.seen[sum]; exists {
		return
	}
	s.seen[sum] = struct{}{}
	s.seenOrder = append(s.seenOrder, sum)
	if len(s.seenOrder) <= maxSeen {
		return
	}
	oldest := s.seenOrder[0]
	s.seenOrder = s.seenOrder[1:]
	delete(s.seen, oldest)
}

var accents = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a',
	'æ': 'a', 'ç': 'c', 'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i', 'ñ': 'n', 'ó': 'o',
	'ò': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o', 'ú': 'u',
	'ù': 'u', 'û': 'u', 'ü': 'u', 'ý': 'y', 'ÿ': 'y', 'ß': 's',
}

// SafeJoin joins a base directory with a filename, ensuring the result stays
// within the base directory. This prevents path-injection by normalizing the
// path and rejecting any component that escapes the base directory.
// CodeQL recognizes this as path-injection sanitization.
func SafeJoin(base, name string) (string, bool) {
	// Normalize base to current directory if empty
	if base == "" {
		base = "."
	}
	base = filepath.Clean(base)

	// Reject absolute paths (Windows and Unix style)
	if filepath.IsAbs(name) {
		return "", false
	}
	// Also reject Unix-style absolute paths on Windows
	if len(name) > 0 && (name[0] == '/' || name[0] == '\\') {
		return "", false
	}

	// Normalize the name
	name = filepath.Clean(name)

	// Reject any path component that is ".."
	parts := strings.Split(name, string(filepath.Separator))
	for _, part := range parts {
		if part == ".." {
			return "", false
		}
	}

	// Join the paths
	joined := filepath.Join(base, name)

	// Clean and verify the joined path
	joined = filepath.Clean(joined)

	// Check if the joined path escapes the base directory
	rel, relErr := filepath.Rel(base, joined)
	if relErr != nil {
		return "", false
	}

	// If the relative path starts with "..", the joined path escaped the base
	if strings.HasPrefix(rel, "..") {
		return "", false
	}

	// Also verify that joined starts with base + separator (or equals base)
	// Skip this check when base is "." since joined may be a relative path
	if base != "." && joined != base && !strings.HasPrefix(joined, base+string(filepath.Separator)) {
		return "", false
	}

	return joined, true
}

func slug(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	lower = strings.Map(func(r rune) rune {
		if mapped, ok := accents[r]; ok {
			return mapped
		}
		return r
	}, lower)
	var b strings.Builder
	for _, r := range lower {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	if out == "" {
		return "device"
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

func sniff(head []byte, original string) string {
	hexHead := hex.EncodeToString(head)

	switch {
	case strings.HasPrefix(hexHead, "ffd8ff"):
		return ".jpg"
	case strings.HasPrefix(hexHead, "89504e47"):
		return ".png"
	case strings.HasPrefix(hexHead, "47494638"):
		return ".gif"
	case strings.HasPrefix(hexHead, "52494646") && len(head) >= 12 && string(head[8:12]) == "WEBP":
		return ".webp"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		brand := string(head[8:12])
		switch {
		case strings.HasPrefix(brand, "heic"), strings.HasPrefix(brand, "heix"),
			strings.HasPrefix(brand, "hevc"), strings.HasPrefix(brand, "mif1"):
			return ".heic"
		default:
			return ".mp4"
		}
	case strings.HasPrefix(hexHead, "25504446"):
		return ".pdf"
	}

	// The bytes are not a media type this build renders, so the sender's own
	// name is the only description left. Keep it: a ZIP, a DOCX or an audio
	// file is something HandDrop moves byte for byte without understanding it,
	// and renaming it to .bin would break the hand-off on the PC.
	ext := strings.ToLower(filepath.Ext(original))
	if activeDocument[ext] {
		return ".bin"
	}
	if saneExtension(ext) {
		return ext
	}
	return ".bin"
}

// activeDocument lists the names that would make a saved file an active page
// on the PC's own origin if a browser ever rendered it. They are stored as
// .bin; inlineSafe is the second line of the same defence. Everything else is
// a document to carry, not a program to run.
var activeDocument = map[string]bool{
	".html": true, ".htm": true, ".xhtml": true, ".shtml": true,
	".svg": true, ".svgz": true, ".xml": true, ".xsl": true, ".xslt": true,
	".js": true, ".mjs": true, ".cjs": true, ".hta": true, ".htc": true,
	".swf": true, ".php": true, ".phtml": true, ".asp": true, ".aspx": true,
	".jsp": true, ".vbs": true, ".wsf": true,
}

// saneExtension accepts the shape of a normal file extension and nothing that
// could travel as a path separator or a control character.
func saneExtension(ext string) bool {
	if len(ext) < 2 || len(ext) > 12 || ext[0] != '.' {
		return false
	}
	for _, char := range ext[1:] {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') {
			return false
		}
	}
	return true
}

func ContentTypeFor(name string) string {
	return contentType(strings.ToLower(filepath.Ext(name)))
}

// mediaExtension reports the types the gallery flow names by time. Everything
// else is a named document, so its own name is worth more than a timestamp.
func mediaExtension(ext string) bool {
	t := contentType(ext)
	return strings.HasPrefix(t, "image/") || strings.HasPrefix(t, "video/")
}

// documentBase is the sender's own name without its extension, reduced to a
// bare file name. An empty answer means there is nothing worth keeping.
func documentBase(original string) string {
	name := SafeBase(original)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" || base == "." || base == ".." {
		return ""
	}
	return base
}

// windowsReserved are the device names Windows refuses to create as files,
// with or without an extension: "CON.jpg" fails exactly like "CON".
var windowsReserved = map[string]bool{
	"CON":  true,
	"PRN":  true,
	"AUX":  true,
	"NUL":  true,
	"COM1": true,
	"COM2": true,
	"COM3": true,
	"COM4": true,
	"COM5": true,
	"COM6": true,
	"COM7": true,
	"COM8": true,
	"COM9": true,
	"LPT1": true,
	"LPT2": true,
	"LPT3": true,
	"LPT4": true,
	"LPT5": true,
	"LPT6": true,
	"LPT7": true,
	"LPT8": true,
	"LPT9": true,
}

// reservedDevice reports a name whose stem is one of those devices. The stem
// is what comes before the first dot, because the extension does not matter.
func reservedDevice(name string) bool {
	stem := name
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	return windowsReserved[strings.ToUpper(stem)]
}

func SafeBase(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '.' || r == '-' || r == '_':
			return r
		case r == ' ':
			return '-'
		default:
			return -1
		}
	}, base)
	cleaned = strings.Trim(cleaned, "-. ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "file"
	}
	// A device name is a name Windows will not create, so the save would fail
	// after the transfer had already completed. Shifting it keeps the photo
	// and its extension.
	if reservedDevice(cleaned) {
		cleaned = "file-" + cleaned
	}
	if len(cleaned) > 120 {
		ext := filepath.Ext(cleaned)
		if len(ext) >= 120 {
			// A name that is almost nothing but extension ("0.000…") has no
			// room for both halves. Keeping the stem is the useful half; the
			// slice arithmetic for the other case would go negative here.
			cleaned = cleaned[:120]
		} else {
			cleaned = cleaned[:120-len(ext)] + ext
		}
		// Truncation can leave a trailing dot, which Windows silently strips
		// from the name it creates — and the file would then not be found
		// under the name the server recorded.
		cleaned = strings.TrimRight(cleaned, ". ")
		if cleaned == "" {
			return "file"
		}
	}
	return cleaned
}

func contentType(ext string) string {
	switch ext {
	case ".jpg", ".jpeg", ".jpe":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".heic", ".heif":
		return "image/heic"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"

	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".3gp":
		return "video/3gpp"

	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	case ".wav":
		return "audio/wav"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".flac":
		return "audio/flac"

	case ".pdf":
		return "application/pdf"
	case ".zip":
		return "application/zip"
	case ".rar":
		return "application/vnd.rar"
	case ".7z":
		return "application/x-7z-compressed"
	case ".tar":
		return "application/x-tar"
	case ".gz":
		return "application/gzip"
	case ".epub":
		return "application/epub+zip"

	case ".txt":
		return "text/plain; charset=utf-8"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".json":
		return "application/json"

	case ".doc":
		return "application/msword"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".ppt":
		return "application/vnd.ms-powerpoint"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".odt":
		return "application/vnd.oasis.opendocument.text"
	case ".ods":
		return "application/vnd.oasis.opendocument.spreadsheet"
	case ".odp":
		return "application/vnd.oasis.opendocument.presentation"

	default:
		// Anything this build does not name is still carried unchanged; the
		// browser is told to download it rather than guess a type for it.
		return "application/octet-stream"
	}
}

// ErrUnsafePath rejects a relative path that could leave the destination:
// absolute roots, drive letters, "..", or an empty result. The server treats
// it as a failed part, never as a reason to write somewhere else.
var ErrUnsafePath = errors.New("unsafe path")

// SafeRel turns a browser's relative folder path into a clean relative path.
// It preserves the structure, drops empty and "." segments, and refuses any
// "..", absolute path or drive letter instead of trying to repair it.
func SafeRel(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	if name == "" || strings.HasPrefix(name, "/") || filepath.IsAbs(name) || strings.Contains(name, ":") {
		return "", ErrUnsafePath
	}
	parts := strings.Split(name, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", ErrUnsafePath
		}
		clean := safeSegment(part)
		if clean == "" {
			return "", ErrUnsafePath
		}
		out = append(out, clean)
	}
	if len(out) == 0 || len(out) > 32 {
		return "", ErrUnsafePath
	}
	return filepath.Join(out...), nil
}

// safeSegment keeps a folder or file name readable while removing the
// characters Windows cannot create and the separators that would let a name
// become a path.
func safeSegment(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f:
			return -1
		case strings.ContainsRune(`<>:"/\|?*`, r):
			return '-'
		default:
			return r
		}
	}, value)
	cleaned = strings.Trim(cleaned, ". ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	if reservedDevice(cleaned) {
		cleaned = "file-" + cleaned
	}
	if len(cleaned) > 120 {
		ext := filepath.Ext(cleaned)
		if len(ext) >= 120 {
			cleaned = cleaned[:120]
		} else {
			cleaned = cleaned[:120-len(ext)] + ext
		}
		cleaned = strings.TrimRight(cleaned, ". ")
	}
	return cleaned
}
