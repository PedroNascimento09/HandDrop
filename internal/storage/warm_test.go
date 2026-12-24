package storage

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeWarmPNG(t *testing.T, dir, name string, side int) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for x := 0; x < side; x++ {
		for y := 0; y < side; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 40, A: 255})
		}
	}

	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
	return path
}

func writeWarmHEIC(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	payload := append(append([]byte{}, heicHeader...), bytes.Repeat([]byte{8}, 256)...)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestWarmTilesBuildsTheTileInTheBackground(t *testing.T) {
	store := newStore(t, nil)
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	path := writeWarmPNG(t, store.Root(), "IMG_1.png", 64)

	// A document and an empty entry must never reach the decoder.
	store.WarmTiles([]string{path, "notes.txt", ""})
	store.prewarm.waitIdle()

	// The queue writes only the small tile; the big preview waits until the
	// photo is opened, so a batch of photos stays light.
	entries, err := os.ReadDir(filepath.Join(store.Root(), "previews"))
	if err != nil {
		t.Fatalf("preview dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("the queue wrote %d cache files, want only the tile", len(entries))
	}
	if _, _, ok := store.TileFor(path); !ok {
		t.Fatal("the queued tile was not built")
	}
	if got := store.tileCacheHits.Load(); got == 0 {
		t.Fatal("the warmed tile was decoded again instead of served from the cache")
	}
	previewPath, ok := cachePath(filepath.Join(store.Root(), "previews"), previewRevision, path, ".jpg")
	if !ok {
		t.Fatal("preview cache path was not resolved")
	}
	if _, err := os.Stat(previewPath); !os.IsNotExist(err) {
		t.Fatalf("warming wrote the large preview before anyone opened the photo: %v", err)
	}
	if _, _, ok := store.PreviewFor(path); !ok {
		t.Fatal("the preview was not built on demand")
	}
	if queued, active, closed := store.prewarm.stats(); queued != 0 || active != 0 || closed {
		t.Fatalf("queue left over: queued=%d active=%d closed=%v", queued, active, closed)
	}
}

func TestWarmTilesFirstBuildsTheVisibleRow(t *testing.T) {
	store := newStore(t, nil)
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	path := writeWarmPNG(t, store.Root(), "IMG_2.png", 32)

	store.WarmTilesFirst([]string{path})
	store.prewarm.waitIdle()

	if _, _, ok := store.TileFor(path); !ok {
		t.Fatal("a promoted row's tile was never built")
	}
}

func TestStopPreviewsIsIdempotentAndDropsLaterWork(t *testing.T) {
	store := newStore(t, nil)
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	store.StopPreviews()
	// Shutdown runs it twice: once from the window and once from Close.
	store.StopPreviews()

	path := writeWarmPNG(t, store.Root(), "IMG_3.png", 32)
	store.WarmTiles([]string{path})
	store.WarmTilesFirst([]string{path})

	queued, active, closed := store.prewarm.stats()
	if queued != 0 || active != 0 || !closed {
		t.Fatalf("queued=%d active=%d closed=%v after StopPreviews", queued, active, closed)
	}
	// StopPreviews closes the background queue before the server removes
	// the preview directory. It is not a gate on decoding: a row the person
	// actually asks for is still served.
	if _, _, ok := store.PreviewFor(path); !ok {
		t.Fatal("a stopped queue stopped serving previews on demand")
	}
}

func TestWarmTilesToleratesANilStore(t *testing.T) {
	// A headless shutdown can reach this with no store, and it must not
	// panic on a nil receiver.
	var store *Store
	store.WarmTiles([]string{"a.png"})
	store.WarmTilesFirst([]string{"a.png"})
	store.StopPreviews()

	empty := newStore(t, nil)
	empty.WarmTiles(nil)
	empty.WarmTilesFirst(nil)
	empty.StopPreviews()
}

func TestSaveIntoDoesNotPoisonDuplicateDetection(t *testing.T) {
	store := newStore(t, nil)
	payload := append(append([]byte{}, pngHeader...), bytes.Repeat([]byte{3}, 64)...)
	stage := filepath.Join(store.Root(), "staging")

	staged, err := store.SaveInto(stage, bytes.NewReader(payload), "iPhone", "IMG_1.png")
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	if _, err := os.Stat(staged.Path); err != nil {
		t.Fatalf("the staged file is missing: %v", err)
	}
	if !strings.HasPrefix(staged.Path, stage) {
		t.Fatalf("the staged file landed outside the staging root: %s", staged.Path)
	}

	// The phone may still discard the batch, so a staged copy must not make
	// the same photo a duplicate when it arrives for real.
	saved, err := store.Save(bytes.NewReader(payload), "iPhone", "IMG_1.png")
	if err != nil {
		t.Fatalf("the staged copy poisoned the duplicate set: %v", err)
	}
	if saved.Duplicate {
		t.Fatal("a staged copy was reported as a duplicate")
	}

	// Once committed, the same bytes are still refused a second time.
	if _, err := store.Save(bytes.NewReader(payload), "iPhone", "IMG_1.png"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("a genuine duplicate was accepted: %v", err)
	}
}

func TestFullJPEGForIgnoresFormatsThatAreNotHEIC(t *testing.T) {
	store := newStore(t, &fakeConverter{})
	path := filepath.Join(store.Root(), "IMG_1.png")

	for _, name := range []string{"IMG_1.png", "IMG_1.jpg", "IMG_1"} {
		if _, _, ok := store.FullJPEGFor(filepath.Join(store.Root(), name)); ok {
			t.Fatalf("%s was converted as if it were HEIC", name)
		}
	}
	if _, _, ok := store.FullJPEGFor(path); ok {
		t.Fatal("a PNG was converted as if it were HEIC")
	}

	// The extension decides, not the bytes: a HEIC name is accepted.
	if lower := strings.ToLower(filepath.Ext("IMG_1.HEIC")); lower != ".heic" {
		t.Fatalf("the test assumption about the extension is wrong: %q", lower)
	}
}

func TestFullJPEGForNeedsAConverter(t *testing.T) {
	store := newStore(t, nil)
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	path := writeWarmHEIC(t, store.Root(), "IMG_1.heic")

	if _, _, ok := store.FullJPEGFor(path); ok {
		t.Fatal("a HEIC was converted without a converter")
	}
}

func TestFullJPEGForCachesTheConvertedJPEG(t *testing.T) {
	converter := &fakeConverter{}
	store := newStore(t, converter)
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	path := writeWarmHEIC(t, store.Root(), "IMG_1.HEIC")

	first, contentType, ok := store.FullJPEGFor(path)
	if !ok {
		t.Fatal("a HEIC with a converter was not converted")
	}
	if contentType != "image/jpeg" {
		t.Fatalf("content type = %q, want image/jpeg", contentType)
	}
	if info, err := os.Stat(first); err != nil || info.Size() == 0 {
		t.Fatalf("the converted JPEG is missing or empty: %v", err)
	}

	second, _, ok := store.FullJPEGFor(path)
	if !ok || second != first {
		t.Fatalf("the second call returned %q, want the cached %q", second, first)
	}
	if converter.calls != 1 {
		t.Fatalf("the conversion ran %d times; the cached JPEG was ignored", converter.calls)
	}

	// The canonical HEIC is never replaced by the conversion.
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the HEIC original is gone: %v", err)
	}
}

func TestFullJPEGForFailsQuietlyWithoutADecoder(t *testing.T) {
	store := newStore(t, &fakeConverter{err: errors.New("no decoder")})
	store.SetPreviewDir(filepath.Join(store.Root(), "previews"))
	path := writeWarmHEIC(t, store.Root(), "IMG_2.heic")

	if _, _, ok := store.FullJPEGFor(path); ok {
		t.Fatal("a failed conversion was reported as a JPEG")
	}
}
