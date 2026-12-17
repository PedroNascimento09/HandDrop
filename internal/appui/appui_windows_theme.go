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
		// Deep ink with a soft lifted blue. Cards sit one step above the page
		// and the accent is the only saturated colour in the room.
		ink = rgb(0xf3, 0xf4, 0xf6)
		inkSoft = rgb(0xc4, 0xc8, 0xd0)
		muted = rgb(0x92, 0x9b, 0xa8)
		paper = rgb(0x0f, 0x11, 0x14)
		paper2 = rgb(0x16, 0x19, 0x1e)
		paper3 = rgb(0x1e, 0x22, 0x28)
		rule = rgb(0x26, 0x2a, 0x31)
		ruleStrong = rgb(0x3a, 0x40, 0x48)
		accent = rgb(0x9a, 0xb8, 0xf0)
		accentPress = rgb(0x7c, 0x9e, 0xe0)
		accentWash = rgb(0x1a, 0x24, 0x35)
		accentSoft = rgb(0x39, 0x51, 0x6f)
		bad = rgb(0xff, 0x7b, 0x6e)
		white = rgb(0x0b, 0x12, 0x20)
		shadow = rgb(0x09, 0x0b, 0x0e)
		backdropTop = rgb(0x0f, 0x11, 0x14)
		backdropBottom = rgb(0x0f, 0x11, 0x14)
		return
	}

	// Warm paper, near-black ink and one restrained ink-blue accent.
	ink = rgb(0x1a, 0x1b, 0x1f)
	inkSoft = rgb(0x4a, 0x4e, 0x57)
	muted = rgb(0x68, 0x6d, 0x77)
	paper = rgb(0xf7, 0xf6, 0xf2)
	paper2 = rgb(0xff, 0xff, 0xff)
	paper3 = rgb(0xef, 0xed, 0xe7)
	rule = rgb(0xe7, 0xe4, 0xdc)
	ruleStrong = rgb(0xd4, 0xd1, 0xc7)
	accent = rgb(0x21, 0x48, 0xa8)
	accentPress = rgb(0x16, 0x32, 0x78)
	accentWash = rgb(0xed, 0xf2, 0xfa)
	accentSoft = rgb(0xc5, 0xd4, 0xec)
	bad = rgb(0xb3, 0x26, 0x1e)
	white = rgb(0xff, 0xff, 0xff)
	shadow = rgb(0xe9, 0xe6, 0xdf)
	backdropTop = rgb(0xf7, 0xf6, 0xf2)
	backdropBottom = rgb(0xf7, 0xf6, 0xf2)
}
