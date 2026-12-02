//go:build windows

package appui

import "testing"

func TestTabShortcutOnlyUsesCtrlAndDigits(t *testing.T) {
	cases := []struct {
		name string
		vk   uint32
		ctrl bool
		want string
	}{
		{"ctrl one", '1', true, "tab:send"},
		{"ctrl two", '2', true, "tab:receive"},
		{"ctrl three", '3', true, "tab:settings"},
		{"plain one", '1', false, ""},
		{"ctrl zero", '0', true, ""},
	}
	for _, test := range cases {
		if got := tabShortcut(test.vk, test.ctrl); got != test.want {
			t.Errorf("%s: tabShortcut = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestHoveredIDReturnsTheTopmostMatch(t *testing.T) {
	hits := []hotspot{
		{id: "behind", box: rect{0, 0, 100, 100}},
		{id: "front", box: rect{10, 10, 50, 50}},
	}
	if got := hoveredID(hits, 20, 20); got != "behind" {
		t.Fatalf("hoveredID = %q, want the first painted hotspot", got)
	}
	if got := hoveredID(hits, 200, 200); got != "" {
		t.Fatalf("hoveredID outside every box = %q, want empty", got)
	}
}

// BenchmarkHoverLookup keeps the pointer path honest: the scan must not
// allocate, while copying the slice first is one allocation per event.
func BenchmarkHoverLookup(b *testing.B) {
	hits := make([]hotspot, 64)
	for i := range hits {
		hits[i] = hotspot{id: "hit", box: rect{int32(i) * 10, 0, int32(i)*10 + 8, 30}}
	}
	b.Run("copy", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			copied := append([]hotspot(nil), hits...)
			if hoveredID(copied, 5, 5) == "" {
				b.Fatal("missed")
			}
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if hoveredID(hits, 5, 5) == "" {
				b.Fatal("missed")
			}
		}
	})
}
