//go:build windows

package appui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func assertReceivedSelectedVisible(t *testing.T, w *Window, index int) {
	t.Helper()
	if w.arrivalsVisible < 1 {
		t.Fatalf("no visible rows recorded")
	}
	if index < w.receivedScroll || index >= w.receivedScroll+w.arrivalsVisible {
		t.Fatalf("selection %d is outside rows %d..%d", index, w.receivedScroll, w.receivedScroll+w.arrivalsVisible-1)
	}
}

func TestReceivedListKeyboardNavigationFollowsSelection(t *testing.T) {
	w := proofReceivedWindow(60, -1)
	w.arrivalsVisible = 3
	if !w.listKey(vkDown) {
		t.Fatal("Down was not handled")
	}
	if w.receivedSel != w.state.Received[0].ID {
		t.Fatalf("first Down selected %q", w.receivedSel)
	}
	assertReceivedSelectedVisible(t, w, 0)

	for i := 1; i <= 4; i++ {
		if !w.listKey(vkDown) {
			t.Fatal("Down was not handled")
		}
		if w.receivedSel != w.state.Received[i].ID {
			t.Fatalf("Down at %d selected %q", i, w.receivedSel)
		}
		assertReceivedSelectedVisible(t, w, i)
	}

	if !w.listKey(vkNext) {
		t.Fatal("PageDown was not handled")
	}
	if w.receivedSel != w.state.Received[7].ID {
		t.Fatalf("PageDown selected %q, want row 7", w.receivedSel)
	}
	assertReceivedSelectedVisible(t, w, 7)

	if !w.listKey(vkEnd) {
		t.Fatal("End was not handled")
	}
	if w.receivedSel != w.state.Received[59].ID {
		t.Fatalf("End selected %q", w.receivedSel)
	}
	assertReceivedSelectedVisible(t, w, 59)
	if w.receivedScroll != 57 {
		t.Fatalf("End left scroll at %d, want 57", w.receivedScroll)
	}

	if !w.listKey(vkPrior) {
		t.Fatal("PageUp was not handled")
	}
	if w.receivedSel != w.state.Received[56].ID {
		t.Fatalf("PageUp selected %q, want row 56", w.receivedSel)
	}
	assertReceivedSelectedVisible(t, w, 56)

	if !w.listKey(vkHome) {
		t.Fatal("Home was not handled")
	}
	if w.receivedSel != w.state.Received[0].ID || w.receivedScroll != 0 {
		t.Fatalf("Home left selection %q scroll %d", w.receivedSel, w.receivedScroll)
	}
	if !w.listKey(vkUp) {
		t.Fatal("Up at the first row was not handled")
	}
	if w.receivedSel != w.state.Received[0].ID {
		t.Fatalf("Up at the top moved to %q", w.receivedSel)
	}
}

func TestReceivedListNavigationStartsAtTheOppositeEnd(t *testing.T) {
	w := proofReceivedWindow(12, -1)
	w.arrivalsVisible = 3
	if !w.listKey(vkUp) {
		t.Fatal("Up was not handled")
	}
	if w.receivedSel != w.state.Received[11].ID {
		t.Fatalf("first Up selected %q, want the last row", w.receivedSel)
	}
	assertReceivedSelectedVisible(t, w, 11)
}

func TestReceivedRowClickSelectsTheSamePhoto(t *testing.T) {
	w := proofReceivedWindow(12, -1)
	w.arrivalsVisible = 3
	id := w.state.Received[8].ID
	w.run("received:select:" + id)
	if w.receivedSel != id {
		t.Fatalf("row click selected %q, want %q", w.receivedSel, id)
	}
	if w.receivedScroll != 6 {
		t.Fatalf("row click scroll = %d, want 6", w.receivedScroll)
	}
	assertReceivedSelectedVisible(t, w, 8)
}

func TestReceivedSelectionClearsWhenTheListChanges(t *testing.T) {
	w := proofReceivedWindow(20, 15)
	w.state.Received = w.state.Received[:10]
	w.mu.Lock()
	w.reconcileReceivedSelectionLocked()
	w.mu.Unlock()
	if w.receivedSel != "" {
		t.Fatalf("selection survived a shorter list: %q", w.receivedSel)
	}

	w.receivedSel = w.state.Received[2].ID
	w.state.Received = nil
	w.mu.Lock()
	w.reconcileReceivedSelectionLocked()
	w.mu.Unlock()
	if w.receivedSel != "" || w.receivedScroll != 0 {
		t.Fatalf("empty list left selection %q scroll %d", w.receivedSel, w.receivedScroll)
	}
	if w.listKey(vkReturn) || w.listKey(vkR) {
		t.Fatal("Enter or R was handled on an empty list")
	}
}

func TestReceivedKeyboardUsesTheSameIDActionsAsTheMouse(t *testing.T) {
	paths := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()

	w := proofReceivedWindow(3, 0)
	w.base = server.URL
	id := "foto ç 1.jpg"
	w.state.Received[0].ID = id
	w.receivedSel = id
	w.receivedThumbs[id] = proofPhoto(1)

	if !w.listKey(vkReturn) {
		t.Fatal("Enter was not handled")
	}
	wantOpen := "/api/received/" + url.PathEscape(id) + "/open"
	select {
	case got := <-paths:
		if got != wantOpen {
			t.Fatalf("Enter called %q, want %q", got, wantOpen)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Enter never reached the server")
	}

	if !w.listKey(vkR) {
		t.Fatal("R was not handled")
	}
	wantReveal := "/api/received/" + url.PathEscape(id) + "/reveal"
	select {
	case got := <-paths:
		if got != wantReveal {
			t.Fatalf("R called %q, want %q", got, wantReveal)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("R never reached the server")
	}
}

func TestReceivedSelectionIsScrolledIntoTheProvenFrame(t *testing.T) {
	for _, zoom := range proofZooms {
		for _, size := range proofSizes {
			w := proofReceivedWindow(60, 37)
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("%s at %gx", size.name, zoom)
			if w.receivedScroll < 1 {
				t.Fatalf("%s: selection at row 37 was not scrolled (offset %d)", name, w.receivedScroll)
			}
			assertReceivedSelectedVisible(t, w, 37)
			if got := frame.audit.flags["received-selected-row"]; got != 37 {
				t.Fatalf("%s: frame marked selected row %d, want 37", name, got)
			}
			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s: %q is outside the long-list frame at %v", name, draw.text, box)
				}
				if room := box.bottom - box.top; draw.height > room+1 {
					t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
				}
			}
			for i, spot := range frame.audit.hotspots {
				for j := i + 1; j < len(frame.audit.hotspots); j++ {
					if spot.id != frame.audit.hotspots[j].id && overlap(spot.box, frame.audit.hotspots[j].box) {
						t.Fatalf("%s: hotspots %q and %q overlap", name, spot.id, frame.audit.hotspots[j].id)
					}
				}
			}
		}
	}
}
