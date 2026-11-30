//go:build windows

package appui

import (
	"strings"
	"testing"
)

// The destination card must never show a trail that names a folder the person
// is not saving into, so the home shortcut only applies when the path really
// is under the home folder.
func TestFolderTrailShortensWithoutInventing(t *testing.T) {
	home := `C:\Users\pedro`
	cases := []struct{ path, want string }{
		{`C:\Users\pedro\Pictures\HandDrop`, "Home › Pictures › HandDrop"},
		{`C:\Users\pedro\Pictures`, "Home › Pictures"},
		{`C:\Users\pedro`, "Home"},
		{`c:\users\pedro\Pictures\HandDrop`, "Home › Pictures › HandDrop"},
		{`C:\Users\pedro\Pictures\2026\Trip\Day 2`, "Home › … › Day 2"},
		{`C:\Users\pedro\Pictures\HandDrop\`, "Home › Pictures › HandDrop"},
		{`D:\Fotos\Festa`, `D: › Fotos › Festa`},
		{`D:\Fotos\2026\Festa\Noite`, `D: › … › Noite`},
		{`C:\Users\pedro2\Pictures`, "C: › … › Pictures"},
		{`C:\`, "C:"},
		{"", ""},
	}
	for _, test := range cases {
		if got := folderTrail(test.path, home); got != test.want {
			t.Errorf("folderTrail(%q) = %q, want %q", test.path, got, test.want)
		}
	}
}

// The exact path is a receipt, so its last segment matters more than the head.
func TestFolderTailKeepsTheFolderName(t *testing.T) {
	const path = `C:\Users\pedro\Pictures\HandDrop`
	tail := folderTail(path, 14)
	if !strings.HasPrefix(tail, "…") || !strings.HasSuffix(path, strings.TrimPrefix(tail, "…")) {
		t.Fatalf("tail = %q, want a leading ellipsis and the end of the path", tail)
	}
	if got := folderTail(`C:\Fotos`, 40); got != `C:\Fotos` {
		t.Fatalf("short path = %q", got)
	}
	if got := folderTail("", 40); got != "" {
		t.Fatalf("empty path = %q", got)
	}
}

// A code opened with a folder keeps it; without one the saved preference and
// then the send folder answer instead, and an empty trail never reaches the
// card as a blank line.
func TestReceiveStartFolderFallsBackInOrder(t *testing.T) {
	state := snapshot{ReceiveFolder: `C:\Users\pedro\Pictures\HandDrop`, Folder: `C:\Users\pedro\Downloads`}
	if got := receiveStartFolder(&request{folder: `C:\Users\pedro\Desktop`}, state); got != `C:\Users\pedro\Desktop` {
		t.Fatalf("code folder = %q", got)
	}
	if got := receiveStartFolder(&request{}, state); got != state.ReceiveFolder {
		t.Fatalf("preference = %q", got)
	}
	if got := receiveStartFolder(nil, snapshot{Folder: `C:\Users\pedro\Downloads`}); got != `C:\Users\pedro\Downloads` {
		t.Fatalf("send folder = %q", got)
	}
	if got := receiveStartFolder(nil, snapshot{}); got != "" {
		t.Fatalf("empty state = %q", got)
	}
}
