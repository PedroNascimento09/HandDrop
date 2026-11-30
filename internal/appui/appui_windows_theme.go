//go:build windows

package appui

// The window is painted with a small set of package colours, so switching the
// room is one palette swap instead of a second renderer. The phone pages carry
// the same theme through /theme.js.

// toggleTheme writes the new mode before painting it, so the phone pages and
// the next launch agree with the window. The frame changes at once; the save
// and the refreshed server state land a moment later.
func (w *Window) toggleTheme() {
	next := "dark"
	if w.snapshot().Theme == "dark" {
		next = "light"
	}
	if _, err := w.post("/api/settings", map[string]any{"theme": next}); err != nil {
		w.setError("Could not change the theme.")
		w.repaint()
		return
	}
	w.mu.Lock()
	w.state.Theme = next
	w.theme = next
	w.mu.Unlock()
	w.repaint()
	w.fetch()
}

func applyPalette(dark bool) {
	if dark {
		// Warm graphite and brass, not a neon terminal. The page should feel
		// like the same printed object under a desk lamp after dark.
		// The same tokens as tokens.css: espresso surfaces, brass accent.
		ink = rgb(0xf5, 0xf0, 0xe6)
		inkSoft = rgb(0xc4, 0xbc, 0xac)
		muted = rgb(0x9a, 0x93, 0x84)
		paper = rgb(0x12, 0x11, 0x0e)
		paper2 = rgb(0x1a, 0x19, 0x14)
		paper3 = rgb(0x22, 0x1f, 0x19)
		rule = rgb(0x26, 0x23, 0x1c)
		ruleStrong = rgb(0x3a, 0x36, 0x2d)
		accent = rgb(0xe2, 0xbe, 0x8a)
		accentPress = rgb(0xcf, 0xa9, 0x74)
		accentWash = rgb(0x30, 0x2b, 0x22)
		accentSoft = rgb(0x5e, 0x51, 0x3c)
		bad = rgb(0xf0, 0x8a, 0x7b)
		white = rgb(0x1e, 0x1c, 0x16)
		shadow = rgb(0x0a, 0x09, 0x08)
		backdropTop = rgb(0x19, 0x18, 0x13)
		backdropBottom = rgb(0x12, 0x11, 0x0e)
		return
	}

	// The same tokens as tokens.css: ivory paper, forest green accent.
	ink = rgb(0x1c, 0x19, 0x12)
	inkSoft = rgb(0x4d, 0x47, 0x3a)
	muted = rgb(0x6b, 0x64, 0x55)
	paper = rgb(0xf4, 0xef, 0xe5)
	paper2 = rgb(0xff, 0xfd, 0xf8)
	paper3 = rgb(0xfa, 0xf6, 0xec)
	rule = rgb(0xe7, 0xe1, 0xd2)
	ruleStrong = rgb(0xd2, 0xc9, 0xb6)
	accent = rgb(0x2b, 0x5c, 0x45)
	accentPress = rgb(0x1b, 0x3d, 0x2e)
	accentWash = rgb(0xec, 0xee, 0xe8)
	accentSoft = rgb(0xb7, 0xc6, 0xbb)
	bad = rgb(0xb3, 0x41, 0x2f)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xdc, 0xd4, 0xc4)
	backdropTop = rgb(0xf7, 0xf3, 0xea)
	backdropBottom = rgb(0xef, 0xe9, 0xdc)
}
