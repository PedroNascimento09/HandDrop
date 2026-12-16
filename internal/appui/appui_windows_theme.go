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
		// Midnight ink and a lifted sky blue, not a neon terminal. The page
		// should feel like the same printed object under a desk lamp after
		// dark: the cards sit a step above the page, the rules a step above
		// the cards, and the blue is the only saturated thing in the room.
		ink = rgb(0xf2, 0xf5, 0xf8)
		inkSoft = rgb(0xc4, 0xcc, 0xd8)
		muted = rgb(0x94, 0xa0, 0xb0)
		paper = rgb(0x0e, 0x12, 0x18)
		paper2 = rgb(0x16, 0x1c, 0x25)
		paper3 = rgb(0x1e, 0x25, 0x30)
		rule = rgb(0x28, 0x31, 0x3d)
		ruleStrong = rgb(0x3b, 0x47, 0x57)
		// The same blue, lifted for the dark room so it stays one product
		// instead of a second identity.
		accent = rgb(0x96, 0xb6, 0xf2)
		accentPress = rgb(0x7c, 0x9e, 0xe0)
		accentWash = rgb(0x1a, 0x27, 0x40)
		accentSoft = rgb(0x3b, 0x51, 0x77)
		bad = rgb(0xff, 0x7b, 0x6e)
		white = rgb(0x0b, 0x15, 0x26)
		shadow = rgb(0x05, 0x07, 0x0b)
		backdropTop = rgb(0x12, 0x18, 0x21)
		backdropBottom = rgb(0x0b, 0x0f, 0x15)
		return
	}

	// The same tokens as tokens.css: cool paper, ink-blue accent. The page is
	// a shade deeper than the cards, and the rules are blue-grey rather than
	// warm, so the sheets read as clean paper laid on a desk.
	ink = rgb(0x14, 0x18, 0x21)
	inkSoft = rgb(0x3f, 0x47, 0x56)
	muted = rgb(0x5e, 0x68, 0x78)
	paper = rgb(0xf2, 0xf4, 0xf6)
	paper2 = rgb(0xff, 0xff, 0xff)
	paper3 = rgb(0xe9, 0xee, 0xf3)
	rule = rgb(0xdc, 0xe2, 0xe9)
	ruleStrong = rgb(0xc2, 0xcc, 0xd8)
	// Ink blue on cool paper: the colour of the hand mark, so the window and
	// the phone are the same product.
	accent = rgb(0x21, 0x48, 0xa8)
	accentPress = rgb(0x16, 0x32, 0x78)
	accentWash = rgb(0xe4, 0xeb, 0xf8)
	accentSoft = rgb(0xb3, 0xc5, 0xe8)
	bad = rgb(0xb3, 0x26, 0x1e)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xd2, 0xda, 0xe5)
	backdropTop = rgb(0xf7, 0xf9, 0xfb)
	backdropBottom = rgb(0xe9, 0xed, 0xf2)
}
