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
		ink = rgb(0xfa, 0xf3, 0xea)
		inkSoft = rgb(0xd0, 0xc3, 0xb4)
		muted = rgb(0xa8, 0x9b, 0x8b)
		paper = rgb(0x14, 0x11, 0x0e)
		paper2 = rgb(0x1e, 0x19, 0x15)
		paper3 = rgb(0x27, 0x20, 0x1a)
		rule = rgb(0x33, 0x2a, 0x23)
		ruleStrong = rgb(0x4a, 0x3c, 0x31)
		// The same green, lifted for the dark room so it stays one product
		// instead of a second identity.
		accent = rgb(0x9b, 0xd3, 0xb4)
		accentPress = rgb(0x7c, 0xbd, 0x97)
		accentWash = rgb(0x1e, 0x2e, 0x26)
		accentSoft = rgb(0x3f, 0x5f, 0x4c)
		bad = rgb(0xff, 0x6f, 0x5e)
		white = rgb(0x10, 0x1f, 0x18)
		shadow = rgb(0x0a, 0x08, 0x07)
		backdropTop = rgb(0x18, 0x14, 0x11)
		backdropBottom = rgb(0x11, 0x0e, 0x0c)
		return
	}

	// The same tokens as tokens.css: warm paper, forest green accent. The
	// page is a shade deeper than the cards, and the rules are warm rather
	// than grey, so the sheets read as paper laid on a desk.
	ink = rgb(0x1c, 0x17, 0x12)
	inkSoft = rgb(0x4a, 0x41, 0x37)
	muted = rgb(0x6d, 0x63, 0x55)
	paper = rgb(0xf6, 0xf0, 0xe4)
	paper2 = rgb(0xff, 0xfd, 0xf7)
	paper3 = rgb(0xfb, 0xf5, 0xe9)
	rule = rgb(0xe7, 0xdd, 0xcb)
	ruleStrong = rgb(0xd2, 0xc5, 0xac)
	// Forest green on warm paper: the colour the phone pages have always
	// used, so the window and the phone are the same product.
	accent = rgb(0x2b, 0x5c, 0x45)
	accentPress = rgb(0x1b, 0x3d, 0x2e)
	accentWash = rgb(0xe6, 0xed, 0xe8)
	accentSoft = rgb(0xa9, 0xc6, 0xb6)
	bad = rgb(0xa8, 0x25, 0x1c)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xd8, 0xcc, 0xb8)
	backdropTop = rgb(0xf8, 0xf2, 0xe7)
	backdropBottom = rgb(0xef, 0xe6, 0xd6)
}
