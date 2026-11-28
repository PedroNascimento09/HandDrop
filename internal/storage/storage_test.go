package storage

import (
	"bytes"
	"errors"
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
	root, err := os.MkdirTemp("", "fotoshare-storage-*")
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
	source := image.NewRGBA(image.Rect(0, 0, 900, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 900; x++ {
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
	if config.Width > 512 || config.Height > 512 || config.Width != 512 {
		t.Fatalf("preview dimensions = %dx%d", config.Width, config.Height)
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
