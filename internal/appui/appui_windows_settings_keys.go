//go:build windows

package appui

import (
	"sort"
	"strings"
)

// settingsFirstFocus is the control Tab lands on first. The Transfers card is
// always painted first, at the top of the page, in every state.
const settingsFirstFocus = "settings:folder"

// settingsFooterLink reports whether a control is one of the two links pinned
// in the Settings footer. They stay in view at every scroll offset and close
// the tab order after the page itself.
func settingsFooterLink(id string) bool {
	return id == "settings:log" || id == "settings:update"
}

// settingsFocusable reports whether a hotspot is a control the Settings tab
// order walks. Window chrome, the tab row and the footer notice stay out of
// it; the two links pinned in the Settings footer belong to the page and go
// last.
func settingsFocusable(id string) bool {
	switch {
	case id == "hotspot:open":
		return true
	case strings.HasPrefix(id, "settings:"), strings.HasPrefix(id, "pair:"),
		strings.HasPrefix(id, "pair-folder:"), strings.HasPrefix(id, "pair-default:"),
		strings.HasPrefix(id, "shortcut:"):
		return true
	}
	return false
}

// settingsFocusOrderLocked lists the Settings controls of the last frame in
// reading order: the left column from the top, the right column from the top,
// then the pinned footer links. The rectangles come from the paint that drew
// them, so keys can only land on a control the person can see, and a row below
// the fold comes into the order once scrolling brings it into view.
func (w *Window) settingsFocusOrderLocked() []hotspot {
	if w.lastZoom <= 0 || w.lastClient.right <= 0 {
		return nil
	}
	mid := int32(float64(w.lastClient.right) / w.lastZoom / 2)
	type keyed struct {
		spot             hotspot
		group, col, y, x int32
	}
	all := make([]keyed, 0, len(w.hits))
	for _, spot := range w.hits {
		if !settingsFocusable(spot.id) {
			continue
		}
		k := keyed{spot: spot}
		if settingsFooterLink(spot.id) {
			k.group = 1
		} else if spot.box.centerX() >= mid {
			k.col = 1
		}
		k.y, k.x = spot.box.top, spot.box.left
		all = append(all, k)
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.group != b.group {
			return a.group < b.group
		}
		if a.col != b.col {
			return a.col < b.col
		}
		if a.y != b.y {
			return a.y < b.y
		}
		return a.x < b.x
	})
	order := make([]hotspot, len(all))
	for i, item := range all {
		order[i] = item.spot
	}
	return order
}

// settingsKey is the keyboard face of the Settings page. It ignores the key
// when a modifier that belongs to a shortcut is held, and reads Shift for the
// reverse tab order.
func (w *Window) settingsKey(vk uint32) bool {
	ctrl, alt, shift, _ := modifierKeys()
	if ctrl || alt {
		return false
	}
	return w.settingsKeyWith(vk, shift)
}

// settingsKeyWith moves the focus ring across the Settings controls: Tab,
// Shift+Tab, the arrows and PageUp/PageDown walk them, Enter or Space runs the
// focused control, and Escape drops the focus. At the end of the controls in
// view, moving on scrolls the page one step so the rest comes up, instead of
// wrapping past rows that are still below the fold.
func (w *Window) settingsKeyWith(vk uint32, shift bool) bool {
	w.mu.Lock()
	blocked := w.pane != paneSettings || w.pinEditing || w.nameEditing || w.recording != "" ||
		w.updatePrompt || w.hotspotPrompt || w.langMenuOpen || w.qrFull || w.tutorialOpen ||
		w.beamPicker || w.beamLink || firstPendingOffer(w.state.Beam) != nil
	if blocked {
		w.mu.Unlock()
		return false
	}
	items := w.settingsFocusOrderLocked()
	if len(items) == 0 {
		w.mu.Unlock()
		return false
	}
	current := -1
	for i, spot := range items {
		if spot.id == w.settingsFocus {
			current = i
			break
		}
	}
	// A control that scrolled out of view cannot hold the ring.
	if current < 0 {
		w.settingsFocus = ""
	}
	scrollStep := func(dir int) bool {
		next := w.settingsScroll + dir*int(settingsScrollStep)
		if next < 0 {
			next = 0
		}
		if next > w.settingsMax {
			next = w.settingsMax
		}
		changed := next != w.settingsScroll
		w.settingsScroll = next
		return changed
	}
	forward := func() {
		switch {
		case current < 0:
			w.settingsFocus = items[0].id
		case current < len(items)-1:
			next := items[current+1]
			// The footer links stay painted at every scroll offset. When the
			// next control in order is one of them but the page still has rows
			// below the fold, scroll instead: the ring stays on this control
			// and the next press lands on the row that just came into view.
			if settingsFooterLink(next.id) && !settingsFooterLink(items[current].id) && scrollStep(1) {
				return
			}
			w.settingsFocus = next.id
		case !settingsFooterLink(items[current].id) && scrollStep(1):
		default:
			// Wrapping goes back to the top of the page, with the page.
			w.settingsScroll = 0
			w.settingsFocus = settingsFirstFocus
		}
	}
	backward := func() {
		switch {
		case current < 0:
			w.settingsFocus = items[len(items)-1].id
		case current > 0:
			w.settingsFocus = items[current-1].id
		case scrollStep(-1):
		default:
			w.settingsFocus = items[len(items)-1].id
		}
	}

	switch vk {
	case vkTab:
		if shift {
			backward()
		} else {
			forward()
		}
	case vkDown, vkRight, vkNext:
		forward()
	case vkUp, vkLeft, vkPrior:
		backward()
	case vkReturn, vkSpace:
		if current < 0 {
			w.mu.Unlock()
			return false
		}
		id := items[current].id
		w.mu.Unlock()
		w.run(id)
		return true
	case vkEscape:
		if w.settingsFocus == "" {
			w.mu.Unlock()
			return false
		}
		w.settingsFocus = ""
		w.mu.Unlock()
		w.repaint()
		return true
	default:
		w.mu.Unlock()
		return false
	}
	w.mu.Unlock()
	w.repaint()
	return true
}

// settingsFocusRing draws the keyboard focus around the control the tab order
// is on, from the same rectangle the click target used, so the ring can never
// sit somewhere the control is not.
func (w *Window) settingsFocusRing(hdc uintptr) {
	w.mu.Lock()
	id := w.settingsFocus
	var box rect
	found := false
	if id != "" {
		for _, spot := range w.hits {
			if spot.id == id {
				box, found = spot.box, true
				break
			}
		}
	}
	w.mu.Unlock()
	if !found {
		return
	}
	stroke(hdc, rect{box.left - 4, box.top - 3, box.right + 4, box.bottom + 3}, accent, 2, 0, 8)
}
