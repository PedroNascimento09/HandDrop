package storage

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var pngHeader = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

var heicHeader = append([]byte{0x00, 0x00, 0x00, 0x1c}, []byte("ftypheicmif1heic")...)

type fakeConverter struct {
	err     error
	payload []byte
	calls   int
}

func (f *fakeConverter) ConvertHEIC(src, dst string) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if f.payload == nil {
		f.payload = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46}
	}
	return os.WriteFile(dst, f.payload, 0o644)
}

func newStore(t *testing.T, converter Converter) *Store {
	t.Helper()
	root, err := os.MkdirTemp("", "handdrop-storage-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() {
		for attempt := 0; attempt < 20; attempt++ {
			if err := os.RemoveAll(root); err == nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	})
	store, err := New(root, converter)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store
}

func TestNewLeavesTheDefaultFolderForTheFirstSave(t *testing.T) {
	root := filepath.Join(t.TempDir(), "HandDrop")
	store, err := New(root, nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("New created the destination before any file arrived: %v", err)
	}

	payload := append(pngHeader, bytes.Repeat([]byte{2}, 32)...)
	if _, err := store.Save(bytes.NewReader(payload), "Phone", "foto.png"); err != nil {
		t.Fatalf("save: %v", err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("the first save did not create the destination: %v", err)
	}
}

func TestSaveWritesFileInsideDateFolder(t *testing.T) {
	store := newStore(t, nil)
	payload := append(pngHeader, bytes.Repeat([]byte{1}, 64)...)

	saved, err := store.Save(bytes.NewReader(payload), "iPhone do João", "IMG_2231.png")
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	if !strings.HasSuffix(saved.Name, ".png") {
		t.Fatalf("unexpected name: %s", saved.Name)
	}
	if !strings.Contains(saved.Name, "iphone-do-joao") {
		t.Fatalf("device slug missing from %s", saved.Name)
	}
	if saved.Size != int64(len(payload)) {
		t.Fatalf("size mismatch: %d", saved.Size)
	}
	if saved.ContentType != "image/png" {
		t.Fatalf("content type mismatch: %s", saved.ContentType)
	}
	if saved.Converted {
		t.Fatal("png must not be marked as converted")
	}

	info, err := os.Stat(saved.Path)
	if err != nil || info.Size() != int64(len(payload)) {
		t.Fatalf("file not written: %v", err)
	}

	rel, err := filepath.Rel(store.Root(), saved.Path)
	if err != nil || strings.Contains(rel, "..") {
		t.Fatalf("file escaped the root: %v", err)
	}
}

func TestDuplicateIsRejected(t *testing.T) {
	store := newStore(t, nil)
	payload := append(pngHeader, bytes.Repeat([]byte{7}, 32)...)

	if _, err := store.Save(bytes.NewReader(payload), "iPhone", "a.png"); err != nil {
		t.Fatalf("first save: %v", err)
	}

	_, err := store.Save(bytes.NewReader(payload), "iPhone", "a.png")
	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate, got %v", err)
	}
}

func TestExtensionComesFromContentNotFromName(t *testing.T) {
	store := newStore(t, nil)
	payload := append(pngHeader, bytes.Repeat([]byte{3}, 16)...)

	saved, err := store.Save(bytes.NewReader(payload), "android", "photo.exe")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if !strings.HasSuffix(saved.Name, ".png") {
		t.Fatalf("expected png from magic bytes, got %s", saved.Name)
	}
}

func TestHEICKeepsOriginalAndAddsPreview(t *testing.T) {
	converter := &fakeConverter{}
	store := newStore(t, converter)
	payload := append(heicHeader, bytes.Repeat([]byte{4}, 64)...)

	saved, err := store.Save(bytes.NewReader(payload), "iPhone", "IMG_0001.heic")
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	if saved.Converted {
		t.Fatal("conversion must be lazy, not part of Save")
	}
	if !strings.HasSuffix(saved.Name, ".heic") {
		t.Fatalf("expected the canonical original name, got %s", saved.Name)
	}
	if saved.ContentType != "image/heic" {
		t.Fatalf("expected image/heic, got %s", saved.ContentType)
	}
	if saved.Size != int64(len(payload)) {
		t.Fatalf("canonical size changed: %d", saved.Size)
	}
	originalInfo, err := os.Stat(saved.Original)
	if err != nil || originalInfo.Size() != int64(len(payload)) {
		t.Fatalf("original was not preserved: %v", err)
	}
	if !strings.HasSuffix(saved.Original, ".heic") {
		t.Fatalf("original path lost its extension: %s", saved.Original)
	}
	if saved.Path != saved.Original {
		t.Fatalf("canonical path is not the original: %s vs %s", saved.Path, saved.Original)
	}
	preview, previewType, ok := store.PreviewFor(saved.Path)
	if !ok || preview == "" || previewType != "image/jpeg" {
		t.Fatalf("expected a lazy jpeg preview, got %q %q", preview, previewType)
	}
	if _, err := os.Stat(preview); err != nil {
		t.Fatalf("preview file missing: %v", err)
	}
	if filepath.Dir(preview) == filepath.Dir(saved.Path) {
		t.Fatal("preview must not sit next to the original in the destination")
	}
	if converter.calls != 1 {
		t.Fatalf("converter called %d times", converter.calls)
	}
}

func TestHEICKeepsOriginalWhenConversionFails(t *testing.T) {
	converter := &fakeConverter{err: errors.New("no decoder")}
	store := newStore(t, converter)
	payload := append(heicHeader, bytes.Repeat([]byte{5}, 64)...)

	saved, err := store.Save(bytes.NewReader(payload), "iPhone", "IMG_0002.heic")
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	if saved.Converted {
		t.Fatal("failed conversion must not be reported as converted")
	}
	if !strings.HasSuffix(saved.Name, ".heic") {
		t.Fatalf("expected the original name, got %s", saved.Name)
	}
	if saved.ContentType != "image/heic" {
		t.Fatalf("expected image/heic, got %s", saved.ContentType)
	}
	if saved.Size != int64(len(payload)) {
		t.Fatalf("size changed on failure: %d", saved.Size)
	}

	info, err := os.Stat(saved.Path)
	if err != nil || info.Size() != int64(len(payload)) {
		t.Fatalf("original missing after failure: %v", err)
	}
}

func TestRasterPreviewIsSmallAndNotBesideOriginal(t *testing.T) {
	store := newStore(t, nil)
	// Larger than the preview edge: this is the path a phone photo takes,
	// not the pass-through path a small image takes.
	source := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	for y := 0; y < 2000; y++ {
		for x := 0; x < 3000; x++ {
			source.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	var body bytes.Buffer
	if err := png.Encode(&body, source); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	saved, err := store.Save(&body, "phone", "large.png")
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	preview, previewType, ok := store.PreviewFor(saved.Path)
	if !ok || previewType != "image/jpeg" {
		t.Fatalf("preview = %q %q %v", preview, previewType, ok)
	}
	if filepath.Dir(preview) == filepath.Dir(saved.Path) {
		t.Fatal("preview sits beside the original")
	}
	file, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	config, err := jpeg.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if config.Width != thumbnailEdge || config.Height != 1365 {
		t.Fatalf("preview dimensions = %dx%d", config.Width, config.Height)
	}

	tile, tileType, ok := store.TileFor(saved.Path)
	if !ok || tileType != "image/jpeg" {
		t.Fatalf("tile = %q %q %v", tile, tileType, ok)
	}
	if tile == preview || tile == saved.Path {
		t.Fatal("the small preview must have its own cache entry")
	}
	tileFile, err := os.Open(tile)
	if err != nil {
		t.Fatal(err)
	}
	tileConfig, err := jpeg.DecodeConfig(tileFile)
	tileFile.Close()
	if err != nil {
		t.Fatalf("decode tile: %v", err)
	}
	if tileConfig.Width > tileEdge || tileConfig.Height > tileEdge {
		t.Fatalf("tile dimensions = %dx%d, want at most %d px", tileConfig.Width, tileConfig.Height, tileEdge)
	}
	if tileConfig.Width != tileEdge {
		t.Fatalf("a 3:2 photo should use the full tile width, got %d", tileConfig.Width)
	}
}

func TestActiveDocumentGetsAnInertExtension(t *testing.T) {
	store := newStore(t, nil)
	saved, err := store.Save(strings.NewReader("<html><script>alert(1)</script></html>"), "phone", "page.html")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if filepath.Ext(saved.Path) != ".bin" {
		t.Fatalf("active document kept extension %q", filepath.Ext(saved.Path))
	}
	if saved.ContentType == "text/html" {
		t.Fatal("active document was classified as HTML")
	}
}

func TestJPEGThumbnailHonoursEXIFOrientation(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			source.Set(x, y, color.RGBA{R: uint8(40 + x*80), G: uint8(40 + y*100), B: 90, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("encode: %v", err)
	}
	photo := encoded.Bytes()
	if len(photo) < 2 || photo[0] != 0xff || photo[1] != 0xd8 {
		t.Fatal("jpeg has no SOI")
	}

	tiff := []byte{
		'I', 'I', 0x2a, 0x00, 0x08, 0x00, 0x00, 0x00,
		0x01, 0x00,
		0x12, 0x01, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xff, 0xe1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	segment = append(segment, payload...)

	withEXIF := append([]byte{}, photo[:2]...)
	withEXIF = append(withEXIF, segment...)
	withEXIF = append(withEXIF, photo[2:]...)
	path := filepath.Join(t.TempDir(), "rotated.jpg")
	if err := os.WriteFile(path, withEXIF, 0o600); err != nil {
		t.Fatal(err)
	}
	thumb, err := thumbnailJPEG(path)
	if err != nil {
		t.Fatalf("thumbnail: %v", err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(thumb))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if config.Width != 2 || config.Height != 3 {
		t.Fatalf("orientation 6 thumbnail = %dx%d, want 2x3", config.Width, config.Height)
	}
	small, err := tileJPEG(path)
	if err != nil {
		t.Fatalf("tile: %v", err)
	}
	smallConfig, err := jpeg.DecodeConfig(bytes.NewReader(small))
	if err != nil {
		t.Fatalf("decode tile: %v", err)
	}
	if smallConfig.Width != 2 || smallConfig.Height != 3 {
		t.Fatalf("orientation 6 tile = %dx%d, want 2x3", smallConfig.Width, smallConfig.Height)
	}
}

func TestSafeBaseStripsTraversal(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd":     "passwd",
		"..\\..\\windows\\ini": "ini",
		"my photo (1).jpeg":    "my-photo-1.jpeg",
		"":                     "file",
		"..":                   "file",
	}

	for input, want := range cases {
		if got := SafeBase(input); got != want {
			t.Fatalf("SafeBase(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTileCacheInvalidatesWhenTheSamePathIsReplaced(t *testing.T) {
	store := newStore(t, nil)
	previewDir := filepath.Join(t.TempDir(), "previews")
	store.SetPreviewDir(previewDir)
	t.Cleanup(func() { removePreviewDir(t, previewDir) })
	path := filepath.Join(t.TempDir(), "replaced.png")

	writeSolidPNG(t, path, color.RGBA{R: 230, A: 255})
	first, _, ok := store.TileFor(path)
	if !ok {
		t.Fatal("first tile was not built")
	}
	firstBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}

	// Same path, same dimensions, different pixels. The mtime is forced ahead
	// because a fast Windows replacement can otherwise land in the same clock
	// tick as the first write.
	writeSolidPNG(t, path, color.RGBA{B: 230, A: 255})
	stamp := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	second, _, ok := store.TileFor(path)
	if !ok {
		t.Fatal("replacement tile was not built")
	}
	secondBytes, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("cache key did not change for a replaced path: %s", first)
	}
	if bytes.Equal(firstBytes, secondBytes) {
		t.Fatal("the old tile bytes were served after replacing the source")
	}
}

func TestPrunePreviewCacheRemovesOldDeletedEntriesAndExcess(t *testing.T) {
	store := newStore(t, nil)
	previewDir := filepath.Join(t.TempDir(), "previews")
	store.SetPreviewDir(previewDir)
	t.Cleanup(func() { removePreviewDir(t, previewDir) })
	source := filepath.Join(t.TempDir(), "deleted.png")
	writeSolidPNG(t, source, color.RGBA{G: 210, A: 255})
	tile, _, ok := store.TileFor(source)
	if !ok {
		t.Fatal("tile was not built")
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	entries, err := os.ReadDir(previewDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			_ = os.Chtimes(filepath.Join(previewDir, entry.Name()), old, old)
		}
	}
	removed := store.prunePreviews(previewDir, time.Hour, 100)
	if removed == 0 {
		t.Fatal("an old cache entry for a deleted source was not pruned")
	}
	if _, err := os.Stat(tile); !os.IsNotExist(err) {
		t.Fatalf("deleted source still has its tile: %v", err)
	}

	for i := 0; i < 5; i++ {
		path := filepath.Join(previewDir, fmt.Sprintf("excess-%d.jpg", i))
		if err := os.WriteFile(path, []byte("cache"), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Now().Add(time.Duration(i) * time.Second)
		_ = os.Chtimes(path, stamp, stamp)
	}
	store.prunePreviews(previewDir, 0, 2)
	entries, err = os.ReadDir(previewDir)
	if err != nil {
		t.Fatal(err)
	}
	// Count what the cap governs: cache entries are the *.jpg files without a
	// .part staging name, the same filter prunePreviews applies. The directory
	// lives in the system temp folder, which scanners and indexers share and
	// where they sometimes drop files of their own; none of those is a cache
	// entry, and counting them made this test fail once in fifty runs.
	cached, all := make([]string, 0, len(entries)), make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		all = append(all, name)
		if entry.IsDir() || !strings.HasSuffix(name, ".jpg") || strings.Contains(name, ".part") {
			continue
		}
		cached = append(cached, name)
	}
	if len(cached) != 2 {
		t.Fatalf("cache cap left %d entries, want 2: %v (all files: %v)", len(cached), cached, all)
	}
}

func writeSolidPNG(t *testing.T, path string, fill color.RGBA) {
	t.Helper()
	source := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			source.SetRGBA(x, y, fill)
		}
	}
	var body bytes.Buffer
	if err := png.Encode(&body, source); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Windows can briefly hold a directory after a just-closed image decode (for
// example while an on-access scanner inspects it). Keep the test cleanup
// deterministic without hiding a real open file: retry a bounded number of
// times and fail if it still cannot be removed.
func removePreviewDir(t *testing.T, dir string) {
	t.Helper()
	var err error
	for i := 0; i < 20; i++ {
		if err = os.RemoveAll(dir); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("remove preview dir %s: %v", dir, err)
}

func TestContentTypeForKnownExtensions(t *testing.T) {
	cases := map[string]string{
		"a.jpg":  "image/jpeg",
		"a.PNG":  "image/png",
		"a.heic": "image/heic",
		"a.heif": "image/heic",
		"a.mp4":  "video/mp4",
		"a.pdf":  "application/pdf",
		"a.zzz":  "application/octet-stream",
	}

	for name, want := range cases {
		if got := ContentTypeFor(name); got != want {
			t.Fatalf("ContentTypeFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPrewarmQueueStatsSeparateHighAndLow(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	p := newPrewarmer(1, func(string) {
		started <- struct{}{}
		<-release
	})
	p.add([]string{"low"}, false)
	<-started
	p.add([]string{"high-1", "high-2"}, true)
	high, low, active := p.queueStats()
	if high != 2 || low != 0 || active != 1 {
		t.Fatalf("queue stats high=%d low=%d active=%d", high, low, active)
	}
	close(release)
	p.waitIdle()
	p.close()
}

func TestPreviewStatsTrackBuildCacheHitAndFailure(t *testing.T) {
	store := newStore(t, nil)
	previewDir := filepath.Join(t.TempDir(), "previews")
	store.SetPreviewDir(previewDir)
	t.Cleanup(func() { removePreviewDir(t, previewDir) })

	source := filepath.Join(t.TempDir(), "stats.png")
	writeSolidPNG(t, source, color.RGBA{R: 190, A: 255})
	if _, _, ok := store.TileFor(source); !ok {
		t.Fatal("first tile was not served")
	}
	if _, _, ok := store.TileFor(source); !ok {
		t.Fatal("second tile was not served")
	}
	// TileFor builds the tile straight from the photo and never creates the
	// large preview; the second call is served from the cache.
	stats := store.PreviewStats()
	if stats.TilesBuilt != 1 || stats.CacheHits != 1 || stats.Failures != 0 {
		t.Fatalf("stats after build+hit = %+v", stats)
	}
	previewPath, ok := cachePath(previewDir, previewRevision, source, ".jpg")
	if !ok {
		t.Fatal("preview cache path was not resolved")
	}
	if _, err := os.Stat(previewPath); !os.IsNotExist(err) {
		t.Fatalf("TileFor created the large preview: %v", err)
	}

	// A preview already in the cache still gets its own tile entry on the
	// first request.
	legacy := filepath.Join(t.TempDir(), "legacy.png")
	writeSolidPNG(t, legacy, color.RGBA{B: 200, A: 255})
	previewPath, ok = cachePath(previewDir, previewRevision, legacy, ".jpg")
	if !ok {
		t.Fatal("preview cache path was not resolved")
	}
	thumb, err := thumbnailJPEG(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(previewPath, thumb, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := store.TileFor(legacy); !ok {
		t.Fatal("legacy tile was not built")
	}
	if stats = store.PreviewStats(); stats.TilesBuilt != 2 {
		t.Fatalf("legacy preview did not build one tile: %+v", stats)
	}

	broken := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(broken, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := store.TileFor(broken); ok {
		t.Fatal("broken image produced a tile")
	}
	if stats = store.PreviewStats(); stats.Failures != 1 || stats.TilesBuilt != 2 || stats.CacheHits != 1 {
		t.Fatalf("stats after failure = %+v", stats)
	}
}
