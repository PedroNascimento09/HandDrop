//go:build windows

package appui

import (
	"testing"
	"time"
)

func frameHotspotCenter(frame *renderedFrame, id string) (int32, int32, bool) {
	for _, spot := range frame.audit.hotspots {
		if spot.id == id {
			return spot.box.centerX(), spot.box.centerY(), true
		}
	}
	return 0, 0, false
}

func TestQRZoomControlsResizeTheCodeAndRespectTheWindow(t *testing.T) {
	w := proofWindow(paneSend, true)
	frame := proofFrame(t, w, 1000, 680, 1)
	if got := frame.audit.flags["qr-side"]; got != 260 {
		t.Fatalf("default code side = %d, want 260", got)
	}
	ids := frameHotspotIDs(frame)
	for _, want := range []string{"qr:minus", "qr:plus", "qr:full"} {
		if !ids[want] {
			t.Fatalf("send QR frame has no %q control: %v", want, ids)
		}
	}

	w.run("qr:plus")
	frame = proofFrame(t, w, 1000, 680, 1)
	if got := frame.audit.flags["qr-side"]; got != 300 {
		t.Fatalf("after plus, code side = %d, want 300", got)
	}
	assertFrameFits(t, "send/300", w, frame, 1)

	w.run("qr:plus")
	frame = proofFrame(t, w, 1000, 680, 1)
	if got := frame.audit.flags["qr-side"]; got != 300 {
		t.Fatalf("plus passed the largest preset: %d", got)
	}
	if frameHotspotIDs(frame)["qr:plus"] {
		t.Fatal("plus stayed clickable at the largest preset")
	}

	w.run("qr:minus")
	w.run("qr:minus")
	frame = proofFrame(t, w, 1000, 680, 1)
	if got := frame.audit.flags["qr-side"]; got != 220 {
		t.Fatalf("after two minus clicks, code side = %d, want 220", got)
	}
	if frameHotspotIDs(frame)["qr:minus"] {
		t.Fatal("minus stayed clickable at the smallest preset")
	}
	assertFrameFits(t, "send/220", w, frame, 1)

	// A large choice saved on a tall window must fall back on the minimum
	// window instead of spilling out of the card.
	w.qrZoom = 1
	frame = proofFrame(t, w, 820, 660, 1)
	if got := frame.audit.flags["qr-side"]; got != 260 {
		t.Fatalf("large choice on the minimum window drew %d, want the fitting 260", got)
	}
	if frameHotspotIDs(frame)["qr:plus"] {
		t.Fatal("plus was offered where 300 does not fit")
	}
	assertFrameFits(t, "send/min-zoom", w, frame, 1)

	// Receive carries the same controls and the same fit rule.
	recv := proofWindow(paneReceive, false)
	recv.recvQR = proofQR()
	recv.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
	frame = proofFrame(t, recv, 1000, 680, 1)
	for _, want := range []string{"qr:minus", "qr:plus", "qr:full"} {
		if !frameHotspotIDs(frame)[want] {
			t.Fatalf("receive QR frame has no %q control", want)
		}
	}
	recv.run("qr:plus")
	frame = proofFrame(t, recv, 1000, 680, 1)
	if got := frame.audit.flags["qr-side"]; got != 300 {
		t.Fatalf("receive after plus = %d, want 300", got)
	}
	assertFrameFits(t, "receive/300", recv, frame, 1)
}

func TestFullScreenQRIsModalAndClosesWithEsc(t *testing.T) {
	w := proofWindow(paneSend, true)
	frame := proofFrame(t, w, 1280, 900, 1)
	x, y, ok := frameHotspotCenter(frame, "qr:full")
	if !ok {
		t.Fatal("the send card has no full screen control")
	}
	w.click(devicePixels(x, 1), devicePixels(y, 1))
	frame = proofFrame(t, w, 1280, 900, 1)
	if !w.qrFull {
		t.Fatal("the full screen control did not open the code view")
	}
	if side := frame.audit.flags["qr-full-side"]; side < 520 {
		t.Fatalf("full screen code side = %d, want the large 560 view", side)
	}
	closeX, closeY, ok := frameHotspotCenter(frame, "qr:close")
	if !ok {
		t.Fatal("the full screen code has no close cross")
	}
	// Clicking a tab underneath the overlay must not leave the pane.
	tabX, tabY, ok := frameHotspotCenter(frame, "tab:home")
	if ok {
		w.click(devicePixels(tabX, 1), devicePixels(tabY, 1))
		if w.pane != paneSend {
			t.Fatalf("a click behind the full screen code changed pane to %v", w.pane)
		}
	}
	w.click(devicePixels(closeX, 1), devicePixels(closeY, 1))
	frame = proofFrame(t, w, 1280, 900, 1)
	if w.qrFull {
		t.Fatal("the close cross left the full screen code open")
	}
	if frameHotspotIDs(frame)["qr:close"] {
		t.Fatal("the full screen close cross stayed after closing")
	}

	// Escape also closes the view.
	w.run("qr:full")
	w.cancelled()
	if w.qrFull {
		t.Fatal("Escape did not close the full screen code")
	}

	// A code that disappears closes the overlay instead of trapping clicks.
	w.run("qr:full")
	w.mu.Lock()
	w.qr = nil
	w.mu.Unlock()
	frame = proofFrame(t, w, 1280, 900, 1)
	if w.qrFull {
		t.Fatal("the overlay stayed open after the code disappeared")
	}
}
