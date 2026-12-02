package storage

import (
	"strings"
	"testing"
)

func TestContentTypeKnownExtensions(t *testing.T) {
	cases := []struct {
		ext  string
		want string
	}{
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".png", "image/png"},
		{".gif", "image/gif"},
		{".webp", "image/webp"},
		{".heic", "image/heic"},
		{".heif", "image/heic"},
		{".mp4", "video/mp4"},
		{".pdf", "application/pdf"},
	}

	for _, tc := range cases {
		t.Run(tc.ext, func(t *testing.T) {
			got := contentType(tc.ext)
			if got != tc.want {
				t.Errorf("contentType(%q) = %q, want %q", tc.ext, got, tc.want)
			}
		})
	}
}

func TestContentTypeUnknownExtension(t *testing.T) {
	got := contentType(".xyz")
	if got != "application/octet-stream" {
		t.Errorf("contentType(%q) = %q, want %q", ".xyz", got, "application/octet-stream")
	}
}

func TestContentTypeLowercases(t *testing.T) {
	// contentType expects lowercase input (caller lowercases)
	got := contentType(strings.ToLower(".JPG"))
	if got != "image/jpeg" {
		t.Errorf("contentType(%q) = %q, want %q", ".jpg", got, "image/jpeg")
	}
}

func TestContentTypeHandlesKnown(t *testing.T) {
	cases := []struct {
		ext  string
		want string
	}{
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".png", "image/png"},
		{".gif", "image/gif"},
		{".webp", "image/webp"},
		{".heic", "image/heic"},
		{".heif", "image/heic"},
		{".mp4", "video/mp4"},
		{".pdf", "application/pdf"},
	}

	for _, tc := range cases {
		t.Run(tc.ext, func(t *testing.T) {
			got := contentType(tc.ext)
			if got != tc.want {
				t.Errorf("contentType(%q) = %q, want %q", tc.ext, got, tc.want)
			}
		})
	}
}

func TestContentTypeHandlesUnknown(t *testing.T) {
	unknown := []string{".abc", ".xyz", ".foo", ".bar", ".baz"}
	for _, ext := range unknown {
		t.Run(ext, func(t *testing.T) {
			got := contentType(ext)
			if got != "application/octet-stream" {
				t.Errorf("contentType(%q) = %q, want %q", ext, got, "application/octet-stream")
			}
		})
	}
}
