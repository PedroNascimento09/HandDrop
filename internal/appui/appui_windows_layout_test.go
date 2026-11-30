//go:build windows

package appui

import "testing"

// The dump the probe reads is built from the same rectangles the frame drew, so
// this test checks the contract rather than coordinates: the ids exist, and the
// dialog's parts sit inside the card the dialog reported.

func dumpHotspot(t *testing.T, dump layoutDump, id string) rect {
	t.Helper()
	for _, spot := range dump.Hotspots {
		if spot.ID == id {
			return rect{spot.Box.Left, spot.Box.Top, spot.Box.Right, spot.Box.Bottom}
		}
	}
	t.Fatalf("the layout dump has no hotspot %q", id)
	return rect{}
}

func dumpRegion(t *testing.T, dump layoutDump, name string) rect {
	t.Helper()
	box, ok := dump.Regions[name]
	if !ok {
		t.Fatalf("the layout dump has no region %q", name)
	}
	return rect{box.Left, box.Top, box.Right, box.Bottom}
}

func containsBox(outer, inner rect) bool {
	return inner.left >= outer.left && inner.top >= outer.top &&
		inner.right <= outer.right && inner.bottom <= outer.bottom
}

func TestLayoutDumpFollowsThePaintedFrame(t *testing.T) {
	w := proofWindow(paneSettings, true)
	proofFrame(t, w, 1000, 680, 1)
	closed := w.layoutSnapshot()

	if closed.ClientW != 1000 || closed.ClientH != 680 || closed.Zoom != 1 {
		t.Fatalf("dump geometry = %dx%d at %g", closed.ClientW, closed.ClientH, closed.Zoom)
	}
	dumpHotspot(t, closed, "tab:settings")
	dumpHotspot(t, closed, "settings:pin-edit")
	zip := dumpHotspot(t, closed, "settings:zip")
	footer := dumpRegion(t, closed, "footer")
	if zip.top >= footer.top {
		t.Fatalf("the ZIP switch (%v) is not above the footer (%v)", zip, footer)
	}
	if _, ok := closed.Regions["pin-dialog"]; ok {
		t.Fatal("the closed pane reported a PIN card")
	}

	w.pinEditing = true
	w.pin = "12"
	proofFrame(t, w, 1000, 680, 1)
	open := w.layoutSnapshot()

	card := dumpRegion(t, open, "pin-dialog")
	boxes := dumpRegion(t, open, "pin-boxes")
	for _, id := range []string{"settings:pin", "settings:pin-cancel"} {
		if box := dumpHotspot(t, open, id); !containsBox(card, box) {
			t.Fatalf("%s at %v is outside the PIN card %v", id, box, card)
		}
	}
	if !containsBox(card, boxes) {
		t.Fatalf("the six boxes at %v are outside the PIN card %v", boxes, card)
	}
	if !containsBox(rect{0, 0, open.ClientW, open.ClientH}, card) {
		t.Fatalf("the PIN card at %v leaves the %dx%d client", card, open.ClientW, open.ClientH)
	}
	if open.Zoom != closed.Zoom || open.ClientW != closed.ClientW || open.ClientH != closed.ClientH {
		t.Fatalf("the dialog changed the frame geometry: %+v", open)
	}
}
