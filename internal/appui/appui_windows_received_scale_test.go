//go:build windows

package appui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func scaleThumbPNG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			picture.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 2), B: 90, A: 255})
		}
	}
	var body bytes.Buffer
	if err := png.Encode(&body, picture); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

// The viewport and its four-row margins are the only candidates. This is a
// pure count, so it cannot pass just because a cache made requests fast.
func TestReceivedThumbJobsCoverOnlyViewportAndMargin(t *testing.T) {
	w := proofReceivedWindow(240, -1)
	w.receivedThumbs = nil
	w.receivedPreview = nil
	w.arrivalsVisible = 5
	w.receivedScroll = 150

	w.mu.Lock()
	jobs := w.receivedThumbJobsLocked()
	w.mu.Unlock()
	if len(jobs) != 13 {
		t.Fatalf("jobs = %d, want 5 visible + 4 ahead + 4 behind", len(jobs))
	}
	want := []int{150, 151, 152, 153, 154, 155, 156, 157, 158, 149, 148, 147, 146}
	for i, index := range want {
		if jobs[i].ID != w.state.Received[index].ID {
			t.Fatalf("job %d = %q, want row %d %q", i, jobs[i].ID, index, w.state.Received[index].ID)
		}
	}
}

func TestReceivedThousandRequestsOnlyNewViewportRows(t *testing.T) {
	thumbPNG := scaleThumbPNG(t)
	var mu sync.Mutex
	var requests, warmed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/received/warm" {
			var body struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			warmed = append(warmed, body.IDs...)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/received/")
		mu.Lock()
		requests = append(requests, id)
		mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(thumbPNG)
	}))
	defer server.Close()

	w := proofReceivedWindow(1000, -1)
	w.receivedThumbs = nil
	w.receivedPreview = nil
	w.arrivalsVisible = 5
	w.receivedScroll = 150
	w.base = server.URL
	countRequests := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(requests)
	}
	countThumbs := func() int {
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.receivedThumbs)
	}
	waitFor := func(what string, want int, read func() int) {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if read() >= want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s stayed at %d, want %d", what, read(), want)
	}

	w.ensureReceivedThumbs()
	waitFor("first requests", 13, countRequests)
	waitFor("first thumbnails", 13, countThumbs)
	mu.Lock()
	firstRequests := append([]string(nil), requests...)
	firstWarmed := append([]string(nil), warmed...)
	mu.Unlock()
	order := receivedThumbOrder(1000, -1, 150, 5, receivedMargin, receivedDirectionDown)
	wantWarm := make([]string, 0, len(order))
	for _, index := range order {
		wantWarm = append(wantWarm, w.state.Received[index].ID)
	}
	if fmt.Sprint(firstWarmed) != fmt.Sprint(wantWarm) {
		t.Fatalf("warm order = %v, want %v", firstWarmed, wantWarm)
	}
	for i := 0; i < 5; i++ {
		want := w.state.Received[150+i].ID
		if firstRequests[i] != want || firstWarmed[i] != want {
			t.Fatalf("visible request %d = %q / warm %q, want %q", i, firstRequests[i], firstWarmed[i], want)
		}
	}
	for _, request := range firstRequests {
		index := -1
		for i, item := range w.state.Received {
			if item.ID == request {
				index = i
				break
			}
		}
		if index < 146 || index > 158 {
			t.Fatalf("first viewport requested off-screen row %d (%q)", index, request)
		}
	}

	// Repainting the same viewport must not ask for the same tile again.
	w.ensureReceivedThumbs()
	time.Sleep(80 * time.Millisecond)
	if got := countRequests(); got != 13 {
		t.Fatalf("second ensure added %d duplicate requests", got-13)
	}

	w.receivedScroll = 160
	w.ensureReceivedThumbs()
	waitFor("scrolled requests", 23, countRequests)
	waitFor("scrolled thumbnails", 23, countThumbs)
	mu.Lock()
	afterScroll := append([]string(nil), requests...)
	mu.Unlock()
	for _, id := range afterScroll[13:] {
		index := -1
		for i, item := range w.state.Received {
			if item.ID == id {
				index = i
				break
			}
		}
		if index < 156 || index > 168 {
			t.Fatalf("scroll requested invisible row %d (%q)", index, id)
		}
	}
}

func TestReceivedWarmSendsSelectionAndScrollDirectionInOrder(t *testing.T) {
	thumbPNG := scaleThumbPNG(t)
	var mu sync.Mutex
	var warmed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/received/warm" {
			var body struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			warmed = append(warmed, body.IDs...)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(thumbPNG)
	}))
	defer server.Close()

	selected := 700
	offset := 740
	w := proofReceivedWindow(1000, selected)
	w.receivedThumbs = nil
	w.receivedPreview = nil
	w.arrivalsVisible = 5
	w.receivedScroll = offset
	w.receivedDir = receivedDirectionUp
	w.base = server.URL
	w.ensureReceivedThumbs()
	order := receivedThumbOrder(1000, selected, offset, 5, receivedMargin, receivedDirectionUp)
	want := make([]string, 0, len(order))
	for _, index := range order {
		want = append(want, w.state.Received[index].ID)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := append([]string(nil), warmed...)
		mu.Unlock()
		if len(got) >= len(want) {
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("warm order = %v, want %v", got, want)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	got := append([]string(nil), warmed...)
	mu.Unlock()
	t.Fatalf("warm order = %v, want %v", got, want)
}

func TestReceivedPlaceholderTransitionsWithoutLayoutShift(t *testing.T) {
	w := proofReceivedWindow(240, 137)
	w.receivedThumbs = make(map[string]*frame)
	w.receivedPreview = make(map[string]receivedPreviewState)
	for i := 130; i < 160; i++ {
		w.receivedPreview[w.state.Received[i].ID] = receivedPreviewLoading
	}
	w.receivedPreview[w.state.Received[136].ID] = receivedPreviewFailed

	frame := proofFrame(t, w, 1000, 680, 1)
	if w.receivedScroll < 1 {
		t.Fatalf("selected row was not scrolled into view: %d", w.receivedScroll)
	}
	if frame.audit.flags["received-loading-rows"] == 0 || frame.audit.flags["received-failed-rows"] == 0 {
		t.Fatalf("frame did not expose both placeholder states: %v", frame.audit.flags)
	}
	if frame.audit.flags["received-shimmer-rows"] == 0 || frame.audit.flags["received-shimmer-rows"] != frame.audit.flags["received-loading-rows"] {
		t.Fatalf("visible shimmer rows = %v, loading rows = %v",
			frame.audit.flags["received-shimmer-rows"], frame.audit.flags["received-loading-rows"])
	}
	firstPhase := frame.audit.flags["received-shimmer-phase"]
	frame = proofFrame(t, w, 1000, 680, 1)
	if frame.audit.flags["received-shimmer-phase"] == firstPhase {
		t.Fatal("the visible shimmer did not advance between frames")
	}
	beforeScroll, beforeVisible := w.receivedScroll, w.arrivalsVisible

	selected := w.state.Received[137].ID
	w.mu.Lock()
	delete(w.receivedPreview, selected)
	w.receivedThumbs[selected] = proofPhoto(2)
	w.mu.Unlock()
	frame = proofFrame(t, w, 1000, 680, 1)
	if w.receivedScroll != beforeScroll || w.arrivalsVisible != beforeVisible {
		t.Fatalf("thumbnail arrival moved the list: scroll %d->%d visible %d->%d", beforeScroll, w.receivedScroll, beforeVisible, w.arrivalsVisible)
	}
	if frame.audit.flags["received-selected-row"] != 137 {
		t.Fatalf("selected marker moved to %d", frame.audit.flags["received-selected-row"])
	}

	// A failed row gets a fresh chance once it leaves the window.
	failedID := w.state.Received[180].ID
	loadingID := w.state.Received[181].ID
	w.receivedPreview[failedID] = receivedPreviewFailed
	w.receivedPreview[loadingID] = receivedPreviewLoading
	w.mu.Lock()
	w.pruneReceivedPreviewWindowLocked(137, 5)
	w.mu.Unlock()
	if _, exists := w.receivedPreview[failedID]; exists {
		t.Fatalf("failed state for off-screen %s was not cleared", failedID)
	}
	if _, exists := w.receivedPreview[loadingID]; exists {
		t.Fatalf("loading state for off-screen %s was not cleared", loadingID)
	}

	// A shorter list also drops state for the IDs that no longer exist.
	removedID := w.state.Received[200].ID
	w.receivedPreview[removedID] = receivedPreviewFailed
	w.state.Received = w.state.Received[:200]
	w.mu.Lock()
	w.rebuildReceivedIndexLocked()
	w.dropMissingReceivedPreviewsLocked()
	w.reconcileReceivedSelectionLocked()
	w.mu.Unlock()
	if _, exists := w.receivedPreview[removedID]; exists {
		t.Fatalf("state survived removal from the list: %s", removedID)
	}
}

func TestReceived240FramesKeepPlaceholderInsideStableRows(t *testing.T) {
	for _, zoom := range proofZooms {
		for _, size := range proofSizes {
			w := proofPendingReceivedWindow(240, 137)
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("240/%s/%gx", size.name, zoom)
			if w.receivedScroll < 1 || w.arrivalsVisible < 1 {
				t.Fatalf("%s: no scrolled viewport (%d/%d)", name, w.receivedScroll, w.arrivalsVisible)
			}
			if frame.audit.flags["received-selected-row"] != 137 {
				t.Fatalf("%s: selected row = %d", name, frame.audit.flags["received-selected-row"])
			}
			if frame.audit.flags["received-loading-rows"] == 0 || frame.audit.flags["received-failed-rows"] == 0 {
				t.Fatalf("%s: placeholder states missing: %v", name, frame.audit.flags)
			}
			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s: %q is outside the frame at %v", name, draw.text, box)
				}
				if room := box.bottom - box.top; draw.height > room+1 {
					t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
				}
				if !draw.ellipsis && !draw.wraps && draw.width > box.right-box.left+1 {
					t.Fatalf("%s: %q is %dpx wide in a %dpx row", name, draw.text, draw.width, box.right-box.left)
				}
			}
		}
	}
}

func TestReceived1000FramesKeepShimmerInsideStableRows(t *testing.T) {
	for _, zoom := range proofZooms {
		for _, size := range proofSizes {
			w := proofPendingReceivedWindow(1000, 737)
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("1000/%s/%gx", size.name, zoom)
			if w.receivedScroll < 1 || w.arrivalsVisible < 1 {
				t.Fatalf("%s: no scrolled viewport (%d/%d)", name, w.receivedScroll, w.arrivalsVisible)
			}
			if got := frame.audit.flags["received-selected-row"]; got != 737 {
				t.Fatalf("%s: selected row = %d", name, got)
			}
			if frame.audit.flags["received-row-height"] != 30 {
				t.Fatalf("%s: row height = %d", name, frame.audit.flags["received-row-height"])
			}
			if frame.audit.flags["received-shimmer-rows"] != frame.audit.flags["received-loading-rows"] {
				t.Fatalf("%s: shimmer rows = %d, loading = %d", name,
					frame.audit.flags["received-shimmer-rows"], frame.audit.flags["received-loading-rows"])
			}
			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s: %q is outside the frame at %v", name, draw.text, box)
				}
				if room := box.bottom - box.top; draw.height > room+1 {
					t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
				}
				if !draw.ellipsis && !draw.wraps && draw.width > box.right-box.left+1 {
					t.Fatalf("%s: %q is %dpx wide in a %dpx row", name, draw.text, draw.width, box.right-box.left)
				}
			}
		}
	}
}

// A giant list is still painted one window at a time. The audit numbers make
// that claim falsifiable: rows visited and ordered candidates must stay tied
// to the viewport, not to the list length.
func TestReceivedThousandPaintVisitsOnlyWindow(t *testing.T) {
	for _, count := range []int{1000, 2000} {
		w := proofPendingReceivedWindow(count, count-263)
		frame := proofFrame(t, w, 1000, 680, 1)
		visited := int(frame.audit.flags["received-rows-visited"])
		loading := int(frame.audit.flags["received-loading-rows"])
		candidates := int(frame.audit.flags["received-order-candidates"])
		visible := w.arrivalsVisible
		if visited != visible || loading > visited || int(frame.audit.flags["received-shimmer-rows"]) != loading {
			t.Fatalf("%d items: visited=%d loading=%d shimmer=%d visible=%d", count, visited, loading,
				frame.audit.flags["received-shimmer-rows"], visible)
		}
		if candidates < visible || candidates > visible+2*receivedMargin+1 {
			t.Fatalf("%d items: candidates=%d for visible=%d", count, candidates, visible)
		}
		if got := frame.audit.flags["received-selected-row"]; got != int32(count-263) {
			t.Fatalf("%d items: selected row = %d", count, got)
		}
		phase := frame.audit.flags["received-shimmer-phase"]
		scroll := w.receivedScroll
		frame = proofFrame(t, w, 1000, 680, 1)
		if w.receivedScroll != scroll || int(frame.audit.flags["received-rows-visited"]) != visited {
			t.Fatalf("%d items: shimmer changed layout (%d -> %d, visited %d -> %d)",
				count, scroll, w.receivedScroll, visited, frame.audit.flags["received-rows-visited"])
		}
		if frame.audit.flags["received-shimmer-phase"] == phase {
			t.Fatalf("%d items: shimmer did not advance", count)
		}
	}
}

func BenchmarkReceivedPaintScale(b *testing.B) {
	for _, count := range []int{1000, 2000} {
		b.Run(fmt.Sprintf("%d", count), func(b *testing.B) {
			w := proofPendingReceivedWindow(count, count-263)
			var rows int32
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				frame, err := w.renderOffscreen(1000, 680, 1)
				if err != nil {
					b.Fatal(err)
				}
				rows = frame.audit.flags["received-rows-visited"]
			}
			b.StopTimer()
			b.ReportMetric(float64(rows), "rows/frame")
			b.ReportMetric(float64(count), "items")
		})
	}
}

func TestReceivedShimmerIsVisibleOnlyAndFailureIsStable(t *testing.T) {
	w := proofPendingReceivedWindow(240, 137)
	frame := proofFrame(t, w, 1000, 680, 1)
	visible := w.arrivalsVisible
	if rows := int(frame.audit.flags["received-shimmer-rows"]); rows < 1 || rows > visible {
		t.Fatalf("shimmer rows = %d for %d visible rows", rows, visible)
	}
	if frame.audit.flags["received-row-height"] != 30 {
		t.Fatalf("row height = %d, want 30", frame.audit.flags["received-row-height"])
	}
	if strings.Contains(fmt.Sprint(frame.audit.texts), "...") || strings.Contains(fmt.Sprint(frame.audit.texts), "!") {
		t.Fatal("the loading or failed tile still contains text")
	}

	for id := range w.receivedPreview {
		w.receivedPreview[id] = receivedPreviewFailed
	}
	beforeScroll, beforeVisible := w.receivedScroll, w.arrivalsVisible
	stable := proofFrame(t, w, 1000, 680, 1)
	phase := stable.audit.flags["received-shimmer-phase"]
	if stable.audit.flags["received-shimmer-rows"] != 0 || stable.audit.flags["received-failed-rows"] == 0 {
		t.Fatalf("failed state still animates: shimmer=%d failed=%d",
			stable.audit.flags["received-shimmer-rows"], stable.audit.flags["received-failed-rows"])
	}
	stable = proofFrame(t, w, 1000, 680, 1)
	if stable.audit.flags["received-shimmer-phase"] != phase {
		t.Fatalf("failed state advanced shimmer from %d to %d", phase, stable.audit.flags["received-shimmer-phase"])
	}
	if w.receivedScroll != beforeScroll || w.arrivalsVisible != beforeVisible {
		t.Fatalf("failed state moved layout: scroll %d -> %d, visible %d -> %d",
			beforeScroll, w.receivedScroll, beforeVisible, w.arrivalsVisible)
	}
}
