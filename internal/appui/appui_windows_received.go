//go:build windows

package appui

type receivedPreviewState uint8

const (
	receivedPreviewLoading receivedPreviewState = iota + 1
	receivedPreviewFailed
)

// dropMissingReceivedPreviewsLocked keeps the row state and thumbnail cache
// tied to the current list. A cleared or replaced file cannot leave a spinner
// attached to an ID that no longer exists. Kept thumbnails make scrolling back
// free; failed/loading state is not a permanent property of the file.
func (w *Window) dropMissingReceivedPreviewsLocked() {
	w.ensureReceivedIndexLocked()
	if len(w.state.Received) == 0 {
		w.receivedPreview = nil
		w.receivedThumbs = nil
		w.receivedInflight = nil
		return
	}
	for id := range w.receivedPreview {
		if _, ok := w.receivedIndex[id]; !ok {
			delete(w.receivedPreview, id)
		}
	}
	for id := range w.receivedInflight {
		if _, ok := w.receivedIndex[id]; !ok {
			delete(w.receivedInflight, id)
		}
	}
	for id := range w.receivedThumbs {
		if _, ok := w.receivedIndex[id]; !ok {
			delete(w.receivedThumbs, id)
		}
	}
}

// rebuildReceivedIndexLocked turns ID lookup into O(1). The state poll calls
// this only when the list actually changed; paint must not walk all received
// rows just to find the selected one.
func (w *Window) rebuildReceivedIndexLocked() {
	w.receivedIndex = make(map[string]int, len(w.state.Received))
	for index := range w.state.Received {
		w.receivedIndex[w.state.Received[index].ID] = index
	}
	w.receivedIndexLen = len(w.state.Received)
}

func (w *Window) ensureReceivedIndexLocked() {
	if w.receivedIndex == nil || w.receivedIndexLen != len(w.state.Received) {
		w.rebuildReceivedIndexLocked()
	}
}

// pruneReceivedPreviewWindowLocked gives a failed row a fresh chance after it
// leaves the viewport and removes stale loading paint anywhere outside the
// viewport. The separate inflight set still coalesces a request that is
// finishing off-screen, so a quick scroll back cannot decode it twice.
func (w *Window) pruneReceivedPreviewWindowLocked(offset, visible int) {
	if len(w.receivedPreview) == 0 {
		return
	}
	start := max(0, offset-receivedMargin)
	end := min(len(w.state.Received), offset+visible+receivedMargin)
	keep := make(map[string]struct{}, end-start)
	for index := start; index < end; index++ {
		keep[w.state.Received[index].ID] = struct{}{}
	}
	for id := range w.receivedPreview {
		if _, ok := keep[id]; !ok {
			delete(w.receivedPreview, id)
		}
	}
}

func (w *Window) receivedItemInWindowLocked(id string) bool {
	w.ensureReceivedIndexLocked()
	index, ok := w.receivedIndex[id]
	if !ok || index < 0 || index >= len(w.state.Received) {
		return false
	}
	visible := w.receivedVisibleLocked()
	offset := clampReceivedScroll(w.receivedScroll, len(w.state.Received), visible)
	return index >= max(0, offset-receivedMargin) && index < min(len(w.state.Received), offset+visible+receivedMargin)
}

// receivedIndexLocked returns the selected row or -1. The lock is held by the
// caller; selection is stored by ID so a new arrival cannot silently move the
// highlight to a different photo.
func (w *Window) receivedIndexLocked() int {
	if w.receivedSel == "" {
		return -1
	}
	w.ensureReceivedIndexLocked()
	if index, ok := w.receivedIndex[w.receivedSel]; ok && index < len(w.state.Received) &&
		w.state.Received[index].ID == w.receivedSel {
		return index
	}
	// A test or a late structural edit can replace an ID without changing the
	// length. Rebuild once only on that mismatch; the normal path stays O(1).
	w.rebuildReceivedIndexLocked()
	if index, ok := w.receivedIndex[w.receivedSel]; ok && index < len(w.state.Received) &&
		w.state.Received[index].ID == w.receivedSel {
		return index
	}
	return -1
}

func (w *Window) receivedVisibleLocked() int {
	visible := w.arrivalsVisible
	if visible < 1 {
		visible = 4
	}
	if visible > len(w.state.Received) {
		visible = len(w.state.Received)
	}
	if visible < 1 {
		visible = 1
	}
	return visible
}

// keepReceivedVisibleLocked scrolls by whole rows until the selected row is
// inside the viewport. It is the single rule used by keyboard movement, row
// clicks, window resizes and late state updates.
func (w *Window) keepReceivedVisibleLocked(index int) {
	if index < 0 || len(w.state.Received) == 0 {
		return
	}
	visible := w.receivedVisibleLocked()
	offset := clampReceivedScroll(w.receivedScroll, len(w.state.Received), visible)
	if index < offset {
		offset = index
	}
	if index >= offset+visible {
		offset = index - visible + 1
	}
	w.receivedScroll = clampReceivedScroll(offset, len(w.state.Received), visible)
}

// reconcileReceivedSelectionLocked drops a selection that no longer exists,
// so a clear or a shorter list never leaves a hidden, stuck focus.
func (w *Window) reconcileReceivedSelectionLocked() {
	if len(w.state.Received) == 0 {
		w.receivedSel = ""
		w.receivedScroll = 0
		return
	}
	index := w.receivedIndexLocked()
	if index < 0 {
		w.receivedSel = ""
		return
	}
	w.keepReceivedVisibleLocked(index)
}

func (w *Window) selectReceived(id string) {
	w.mu.Lock()
	w.ensureReceivedIndexLocked()
	index, ok := w.receivedIndex[id]
	if !ok || index < 0 || index >= len(w.state.Received) || w.state.Received[index].ID != id {
		w.rebuildReceivedIndexLocked()
		index, ok = w.receivedIndex[id]
	}
	if !ok || index < 0 || index >= len(w.state.Received) || w.state.Received[index].ID != id {
		w.mu.Unlock()
		return
	}
	old := w.receivedIndexLocked()
	if old >= 0 && old != index {
		if index > old {
			w.receivedDir = receivedDirectionDown
		} else {
			w.receivedDir = receivedDirectionUp
		}
	} else {
		visible := w.receivedVisibleLocked()
		offset := clampReceivedScroll(w.receivedScroll, len(w.state.Received), visible)
		if index >= offset+visible {
			w.receivedDir = receivedDirectionDown
		} else if index < offset {
			w.receivedDir = receivedDirectionUp
		}
	}
	w.receivedSel = id
	w.keepReceivedVisibleLocked(index)
	w.mu.Unlock()
	w.ensureReceivedThumbs()
	w.repaint()
}

// listKey is the keyboard face of the received list. Enter and R call the
// exact receivedAction used by the row buttons, so the mouse and keyboard
// cannot drift into different endpoints. It returns true only when it owned
// the key; Settings and empty lists keep their normal key handling.
func (w *Window) listKey(vk uint32) bool {
	w.mu.Lock()
	listHidden := (w.pane == paneSend && w.send != nil) || (w.pane == paneReceive && w.receive != nil) ||
		w.pane == paneHome || w.tutorialOpen
	if w.pane == paneSettings || w.updatePrompt || listHidden || len(w.state.Received) == 0 {
		w.mu.Unlock()
		return false
	}
	index := w.receivedIndexLocked()
	visible := w.receivedVisibleLocked()
	target := index
	moving := true
	switch vk {
	case vkUp:
		w.receivedDir = receivedDirectionUp
		if target < 0 {
			target = len(w.state.Received) - 1
		} else {
			target--
		}
	case vkDown:
		w.receivedDir = receivedDirectionDown
		if target < 0 {
			target = 0
		} else {
			target++
		}
	case vkPrior:
		w.receivedDir = receivedDirectionUp
		if target < 0 {
			target = 0
		} else {
			target -= visible
		}
	case vkNext:
		w.receivedDir = receivedDirectionDown
		if target < 0 {
			target = 0
		} else {
			target += visible
		}
	case vkHome:
		w.receivedDir = receivedDirectionUp
		target = 0
	case vkEnd:
		w.receivedDir = receivedDirectionDown
		target = len(w.state.Received) - 1
	case vkReturn, vkR:
		moving = false
	default:
		w.mu.Unlock()
		return false
	}

	if !moving {
		if index < 0 {
			w.mu.Unlock()
			return false
		}
		id := w.state.Received[index].ID
		w.mu.Unlock()
		if vk == vkR {
			w.receivedAction(id, true)
		} else {
			w.receivedAction(id, false)
		}
		return true
	}

	if target < 0 {
		target = 0
	}
	if target >= len(w.state.Received) {
		target = len(w.state.Received) - 1
	}
	w.receivedSel = w.state.Received[target].ID
	w.keepReceivedVisibleLocked(target)
	w.mu.Unlock()
	w.ensureReceivedThumbs()
	w.repaint()
	return true
}
