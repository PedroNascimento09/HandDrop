package storage

import "testing"

// Windows refuses to create CON, NUL, COM1 and friends as files, extension or
// not. A phone photo called "con.jpg" used to reach the disk with exactly that
// name, so the save failed after the upload had already finished.
func TestSafeBaseMakesDeviceNamesCreatable(t *testing.T) {
	cases := map[string]string{
		"CON":         "file-CON",
		"con.jpg":     "file-con.jpg",
		"NUL.mp4":     "file-NUL.mp4",
		"prn":         "file-prn",
		"aux.HEIC":    "file-aux.HEIC",
		"COM1.jpg":    "file-COM1.jpg",
		"lpt9":        "file-lpt9",
		"nul.tar.gz":  "file-nul.tar.gz",
		"console.jpg": "console.jpg",
		"com10.jpg":   "com10.jpg",
		"my-con.jpg":  "my-con.jpg",
	}

	for name, want := range cases {
		if got := SafeBase(name); got != want {
			t.Errorf("SafeBase(%q) = %q, want %q", name, got, want)
		}
	}
}

// The prefix has to survive the length cap too: a name that is exactly at the
// limit grows by five bytes, and the result still has to be a usable name.
func TestSafeBaseKeepsTheDevicePrefixWithinTheLimit(t *testing.T) {
	got := SafeBase("CON" + ".jpg")
	if got != "file-CON.jpg" {
		t.Fatalf("SafeBase = %q", got)
	}
	if len(got) > 120 {
		t.Fatalf("SafeBase returned %d bytes, over the 120 limit", len(got))
	}
}
