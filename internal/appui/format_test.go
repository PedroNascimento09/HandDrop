package appui

import (
	"strings"
	"testing"
	"time"
)

func TestHumanSizeStaysReadable(t *testing.T) {
	cases := map[int64]string{
		0:                      "0 B",
		900:                    "900 B",
		1536:                   "1.5 KB",
		5 * 1024 * 1024:        "5.0 MB",
		3 * 1024 * 1024 * 1024: "3.0 GB",
	}
	for bytes, want := range cases {
		if got := humanSize(bytes); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestShortenMiddleKeepsBothEnds(t *testing.T) {
	path := `C:\Users\ana\Pictures\HandDrop\2026-11-28`
	short := shortenMiddle(path, 28)
	if len([]rune(short)) > 28 {
		t.Fatalf("%q is longer than the budget", short)
	}
	if !strings.HasPrefix(short, "C:") || !strings.HasSuffix(short, "2026-11-28") {
		t.Fatalf("%q lost an end of the path", short)
	}
	if shortenMiddle("short", 28) != "short" {
		t.Fatal("a short string must be left alone")
	}
}

func TestAgoAndPlural(t *testing.T) {
	if got := ago(time.Time{}); got != "never" {
		t.Fatalf("zero time says %q", got)
	}
	if got := ago(time.Now().Add(-90 * time.Minute)); got != "1 h ago" {
		t.Fatalf("90 minutes says %q", got)
	}
	if plural(1, "photo", "photos") != "photo" || plural(2, "photo", "photos") != "photos" {
		t.Fatal("plural picked the wrong word")
	}
}
