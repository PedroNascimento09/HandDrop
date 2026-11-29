//go:build windows

package appui

import (
	"testing"
	"unsafe"
)

// TestFileDialogStructMatchesWindows guards the layout of OPENFILENAMEW. When a
// field was missing the structure was shorter than Windows expects, the call
// failed and "click to choose files" did nothing at all.
func TestFileDialogStructMatchesWindows(t *testing.T) {
	const openFileNameSize = 152
	if size := unsafe.Sizeof(openFileName{}); size != openFileNameSize {
		t.Fatalf("openFileName is %d bytes, OPENFILENAMEW on 64-bit Windows is %d", size, openFileNameSize)
	}
	if offset := unsafe.Offsetof(openFileName{}.filter); offset != 24 {
		t.Fatalf("lpstrFilter sits at %d, it has to be at 24", offset)
	}
	if offset := unsafe.Offsetof(openFileName{}.flags); offset != 96 {
		t.Fatalf("Flags sits at %d, it has to be at 96", offset)
	}
}
