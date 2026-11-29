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
		ink = rgb(0xf1, 0xed, 0xe3)
		inkSoft = rgb(0xd3, 0xcd, 0xbf)
		muted = rgb(0xa3, 0x9d, 0x8f)
		paper = rgb(0x17, 0x17, 0x13)
		paper2 = rgb(0x1f, 0x1f, 0x1a)
		paper3 = rgb(0x2a, 0x29, 0x22)
		rule = rgb(0x35, 0x34, 0x2b)
		ruleStrong = rgb(0x55, 0x52, 0x46)
		accent = rgb(0xd4, 0xb5, 0x8c)
		accentPress = rgb(0xe6, 0xcb, 0xa6)
		accentWash = rgb(0x2b, 0x27, 0x1e)
		accentSoft = rgb(0x5e, 0x51, 0x3d)
		ok = rgb(0xa9, 0xc7, 0xb1)
		bad = rgb(0xe4, 0xa0, 0x96)
		white = rgb(0x24, 0x24, 0x1e)
		shadow = rgb(0x0b, 0x0b, 0x09)
		backdropTop = rgb(0x1d, 0x1d, 0x18)
		backdropBottom = rgb(0x14, 0x14, 0x10)
		return
	}

	ink = rgb(0x17, 0x22, 0x1c)
	inkSoft = rgb(0x3b, 0x4a, 0x40)
	muted = rgb(0x66, 0x71, 0x66)
	paper = rgb(0xf1, 0xee, 0xe5)
	paper2 = rgb(0xfb, 0xfa, 0xf5)
	paper3 = rgb(0xe8, 0xe3, 0xd8)
	rule = rgb(0xdd, 0xd7, 0xca)
	ruleStrong = rgb(0xb5, 0xae, 0x9e)
	accent = rgb(0x2a, 0x5c, 0x46)
	accentPress = rgb(0x1d, 0x49, 0x36)
	accentWash = rgb(0xe6, 0xee, 0xe7)
	accentSoft = rgb(0xb8, 0xcd, 0xbd)
	ok = rgb(0x33, 0x79, 0x56)
	bad = rgb(0x96, 0x3e, 0x36)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xd9, 0xd3, 0xc6)
	backdropTop = rgb(0xf4, 0xf1, 0xe9)
	backdropBottom = rgb(0xec, 0xe7, 0xdc)
}
