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
		// like the same printed object under a desk lamp after dark: the cards
		// sit a step above the page, the rules a step above the cards, and the
		// brass is the only saturated thing in the room.
		ink = rgb(0xf7, 0xf2, 0xe7)
		inkSoft = rgb(0xcb, 0xc2, 0xb0)
		muted = rgb(0xa4, 0x9b, 0x89)
		paper = rgb(0x10, 0x0f, 0x0c)
		paper2 = rgb(0x1b, 0x1a, 0x14)
		paper3 = rgb(0x23, 0x20, 0x19)
		rule = rgb(0x2c, 0x28, 0x1f)
		ruleStrong = rgb(0x40, 0x3a, 0x2e)
		accent = rgb(0xe6, 0xc2, 0x8e)
		accentPress = rgb(0xd3, 0xab, 0x76)
		accentWash = rgb(0x32, 0x2c, 0x20)
		accentSoft = rgb(0x64, 0x56, 0x40)
		bad = rgb(0xf0, 0x8a, 0x7b)
		white = rgb(0x22, 0x1f, 0x18)
		shadow = rgb(0x07, 0x06, 0x05)
		backdropTop = rgb(0x15, 0x13, 0x0f)
		backdropBottom = rgb(0x0d, 0x0c, 0x0a)
		return
	}

	// The same tokens as tokens.css: ivory paper, forest green accent. The
	// page is a shade deeper than the cards, and the rules are warm rather
	// than grey, so the sheets read as paper laid on a desk.
	ink = rgb(0x1b, 0x18, 0x11)
	inkSoft = rgb(0x4b, 0x45, 0x38)
	muted = rgb(0x6a, 0x63, 0x53)
	paper = rgb(0xf3, 0xee, 0xe3)
	paper2 = rgb(0xff, 0xfe, 0xfa)
	paper3 = rgb(0xf8, 0xf3, 0xe8)
	rule = rgb(0xe6, 0xdf, 0xcf)
	ruleStrong = rgb(0xcf, 0xc5, 0xb0)
	accent = rgb(0x2b, 0x5c, 0x45)
	accentPress = rgb(0x1b, 0x3d, 0x2e)
	accentWash = rgb(0xea, 0xec, 0xe4)
	accentSoft = rgb(0xb3, 0xc3, 0xb6)
	bad = rgb(0xb3, 0x41, 0x2f)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xd9, 0xd0, 0xbe)
	backdropTop = rgb(0xf5, 0xf0, 0xe5)
	backdropBottom = rgb(0xeb, 0xe4, 0xd6)
}
