package imageconv

import (
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func samplePath(t *testing.T) string {
	t.Helper()
	candidates := []string{
		filepath.Join("..", "..", "testdata", "sample.heic"),
		filepath.Join("testdata", "sample.heic"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func TestIsHEIC(t *testing.T) {
	cases := map[string]bool{
		"IMG_0001.heic": true,
		"IMG_0001.HEIC": true,
		"photo.heif":    true,
		"photo.jpg":     false,
		"heic":          false,
		"":              false,
	}

	for name, want := range cases {
		if got := IsHEIC(name); got != want {
			t.Fatalf("IsHEIC(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestConvertRealSample(t *testing.T) {
	converter := New()
	if !converter.Available() {
		t.Skip("no converter on this machine")
	}

	src := samplePath(t)
	if src == "" {
		t.Skip("sample.heic not present")
	}

	dst := filepath.Join(t.TempDir(), "out.jpg")
	if err := converter.ConvertHEIC(src, dst); err != nil {
		t.Fatalf("convert with %s: %v", converter.Name(), err)
	}

	handle, err := os.Open(dst)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer handle.Close()

	config, err := jpeg.DecodeConfig(handle)
	if err != nil {
		t.Fatalf("output is not a readable jpeg: %v", err)
	}
	if config.Width < 100 || config.Height < 100 {
		t.Fatalf("unexpected dimensions: %dx%d", config.Width, config.Height)
	}
}

func TestConvertRejectsGarbage(t *testing.T) {
	converter := New()
	if !converter.Available() {
		t.Skip("no converter on this machine")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "broken.heic")
	if err := os.WriteFile(src, []byte("not a heic file at all"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	dst := filepath.Join(dir, "out.jpg")
	if err := converter.ConvertHEIC(src, dst); err == nil {
		t.Fatal("garbage input produced a conversion")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("failed conversion left a file behind")
	}
}

func TestNameReportsTool(t *testing.T) {
	converter := New()
	if !converter.Available() {
		t.Skip("no converter on this machine")
	}
	if name := converter.Name(); !strings.Contains("heif-convert magick ffmpeg sips convert", name) {
		t.Fatalf("unexpected converter name: %s", name)
	}
}
