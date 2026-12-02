package storage

import (
	"path/filepath"
	"strings"
	"testing"
)

// A file HandDrop does not understand is still a file the user asked to move:
// the name has to arrive on the PC exactly as it left the phone.
func TestSniffKeepsAnyFileExtension(t *testing.T) {
	cases := []struct {
		name string
		head string
		want string
	}{
		{"archive.zip", "PK\x03\x04rest", ".zip"},
		{"report.docx", "PK\x03\x04rest", ".docx"},
		{"notes.txt", "hello there", ".txt"},
		{"song.flac", "fLaC\x00\x00", ".flac"},
		{"clip.mkv", "not a known header", ".mkv"},
		{"scan.pdf", "%PDF-1.7", ".pdf"},
		{"no-extension", "", ".bin"},
		{"trailing.", "hello", ".bin"},
		{"weird.tar.gz", "not a known header", ".gz"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := sniff([]byte(test.head), test.name); got != test.want {
				t.Fatalf("sniff(%q) = %q, want %q", test.name, got, test.want)
			}
		})
	}
}

// The bytes decide when they are a type this build renders, so a HEIC that a
// phone labelled .jpg is stored as the HEIC it really is.
func TestSniffLetsContentWinOverTheName(t *testing.T) {
	jpeg := "\xff\xd8\xff\xe0"
	if got := sniff([]byte(jpeg), "photo.heic"); got != ".jpg" {
		t.Fatalf("sniff of JPEG bytes named .heic = %q, want .jpg", got)
	}
	if got := sniff([]byte("%PDF-1.7"), "invoice.txt"); got != ".pdf" {
		t.Fatalf("sniff of PDF bytes named .txt = %q, want .pdf", got)
	}
}

// The one name that never survives: a page that would run on the PC's origin.
func TestSniffInertsActiveDocuments(t *testing.T) {
	for _, name := range []string{"page.html", "icon.svg", "app.js", "feed.xml", "shell.php"} {
		if got := sniff([]byte("plain text"), name); got != ".bin" {
			t.Fatalf("sniff(%q) = %q, want .bin", name, got)
		}
	}
}

func TestSaveKeepsDocumentExtensionAndType(t *testing.T) {
	store := newStore(t, nil)
	saved, err := store.Save(strings.NewReader("PK\x03\x04fake docx bytes"), "phone", "Quarterly report.docx")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if ext := filepath.Ext(saved.Path); ext != ".docx" {
		t.Fatalf("document kept extension %q, want .docx", ext)
	}
	if saved.ContentType != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Fatalf("document classified as %q", saved.ContentType)
	}
}

func TestSaveKeepsUnknownExtensionAsAttachment(t *testing.T) {
	store := newStore(t, nil)
	saved, err := store.Save(strings.NewReader("opaque project bytes"), "phone", "model.obj")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if ext := filepath.Ext(saved.Path); ext != ".obj" {
		t.Fatalf("unknown type kept extension %q, want .obj", ext)
	}
	if saved.ContentType != "application/octet-stream" {
		t.Fatalf("unknown type classified as %q", saved.ContentType)
	}
}
