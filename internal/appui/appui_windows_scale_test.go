//go:build windows

package appui

import (
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/version"
)

// These tests are the proof that the window is sharp and correctly laid out at
// every display scale, without needing a HiDPI monitor: they compose real
// frames off screen at 100, 125, 150 and 200 percent, in four window sizes, and
// measure the pixels instead of trusting them.

var framesDir = flag.String("frames", "", "write the off-screen scale frames to this directory")

var proofZooms = []float64{1, 1.25, 1.5, 2}

var proofSizes = []struct {
	name   string
	width  int32
	height int32
}{
	{"min", 820, 660},
	{"default", 1000, 680},
	{"wide", 1440, 900},
	{"ultrawide", 1920, 720},
}

var proofPanes = []struct {
	name string
	pane pane
	data bool
}{
	{"send-empty", paneSend, false},
	{"send-drop", paneSend, true},
	{"receive-empty", paneReceive, false},
	{"receive-save", paneReceive, true},
	{"settings", paneSettings, true},
	{"home", paneHome, false},
}

func proofQR() *frame {
	const side = 64
	pix := make([]byte, side*side*4)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			dark := (x/4+y/4)%2 == 0 || x < 3 || y < 3
			value := byte(0xff)
			if dark {
				value = 0x00
			}
			i := (y*side + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = value, value, value, 0xff
		}
	}
	return &frame{pix: pix, size: side}
}

// proofPhoto gives the contact-sheet fixture three distinct, correctly cropped
// tiles without touching disk or the network.
func proofPhoto(warm int) *frame {
	const side = 64
	pix := make([]byte, side*side*4)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			i := (y*side + x) * 4
			pix[i] = byte(40 + (x*3+warm*20)%150)
			pix[i+1] = byte(50 + (y*2+warm*15)%140)
			pix[i+2] = byte(60 + ((x+y)+warm*30)%120)
			pix[i+3] = 0xff
		}
	}
	return &frame{pix: pix, size: side}
}

func proofWindow(p pane, withData bool) *Window {
	w := &Window{dpi: 96, pane: p, base: "http://127.0.0.1:8778"}
	// clock, not time.Now: two windows of the same state have to draw the same
	// pixels, countdown included.
	now := clock()
	w.state = snapshot{
		PC: "STUDIO", Version: version.Version,
		Address:       "192.168.1.24:8778",
		URL:           "http://192.168.1.24:8778/",
		Folder:        `C:\Users\ana\Drop`,
		ReceiveFolder: `C:\Users\ana\Pictures\HandDrop`,
		Hotkey:        "Ctrl+Shift+V",
		ReceiveHotkey: "Ctrl+Shift+R",
		Hotspot:       hotspotStatus{Available: true, State: "off"},
	}
	if withData {
		w.state.PinSet = true
		w.state.SecurityMode = true
		for i := 0; i < 8; i++ {
			name := fmt.Sprintf("IMG_482%d.HEIC", i)
			w.state.Received = append(w.state.Received, file{
				ID: name, Name: name, Type: "image/heic", Size: int64(3412000 - i*90000),
				At:    now.Add(-time.Duration(8-i) * time.Minute).Format(time.RFC3339),
				Thumb: "/received/" + name + "?thumb=1", Preview: "/received/" + name + "?preview=1",
			})
		}
		w.receivedThumbs = map[string]*frame{
			"IMG_4820.HEIC": proofPhoto(0),
			"IMG_4821.HEIC": proofPhoto(1),
			"IMG_4822.HEIC": proofPhoto(2),
		}
		for i := 3; i < len(w.state.Received); i++ {
			w.receivedThumbs[w.state.Received[i].ID] = proofPhoto(i % 3)
		}
		w.state.Pairs = []pair{{ID: "p1", Label: "Pixel 8", LastSeen: now.Add(-2 * time.Hour).Format(time.RFC3339)}}
		w.pin = "1234"
		w.notice = "PIN saved."
	}
	if p == paneSend && withData {
		w.send = &drop{id: "drop1", count: 3, expires: now.Add(4 * time.Minute), scanned: true}
		w.qr = proofQR()
	}
	if p == paneReceive && withData {
		w.recvQR = proofQR()
		w.receive = &request{id: "req1", count: 3, expires: now.Add(4 * time.Minute), state: "pending", scanned: true, files: []receiveFile{
			{Name: `IMG_20261128_214012.jpg`, Size: 3412000, Type: "image/jpeg"},
			{Name: `IMG_20261128_214013.jpg`, Size: 2894000, Type: "image/jpeg"},
			{Name: `PXL_20261128_214014.jpg`, Size: 3102000, Type: "image/jpeg"},
		}, thumbs: []*frame{proofPhoto(0), proofPhoto(1), proofPhoto(2)}}
	}
	w.rebuildReceivedIndexLocked()
	return w
}

// proofReceivedWindow is a long list with a selection deliberately outside the
// start viewport. It exercises scroll-follow rather than only the first page.
func proofReceivedWindow(count, selected int) *Window {
	w := proofWindow(paneSend, false)
	w.send = nil
	now := clock()
	w.receivedThumbs = make(map[string]*frame, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("IMG_%04d.HEIC", i)
		w.state.Received = append(w.state.Received, file{
			ID: name, Name: name, Type: "image/heic", Size: int64(3412000 - (i%300)*9000),
			At:    now.Add(-time.Duration(count-i) * time.Minute).Format(time.RFC3339),
			Thumb: "/received/" + name + "?thumb=1", Preview: "/received/" + name + "?preview=1",
		})
		w.receivedThumbs[name] = proofPhoto(i % 3)
	}
	if selected >= 0 && selected < count {
		w.receivedSel = w.state.Received[selected].ID
	}
	w.rebuildReceivedIndexLocked()
	return w
}

func proofPendingReceivedWindow(count, selected int) *Window {
	w := proofReceivedWindow(count, selected)
	w.receivedThumbs = nil
	w.receivedPreview = make(map[string]receivedPreviewState)
	for i := 0; i < count; i++ {
		w.receivedPreview[w.state.Received[i].ID] = receivedPreviewLoading
	}
	if selected > 0 {
		w.receivedPreview[w.state.Received[selected-1].ID] = receivedPreviewFailed
	}
	return w
}

func proofFrame(t *testing.T, w *Window, width, height int32, zoom float64) *renderedFrame {
	t.Helper()
	frame, err := w.renderOffscreen(width, height, zoom)
	if err != nil {
		t.Fatalf("render %dx%d at %.2fx: %v", width, height, zoom, err)
	}
	return frame
}

// isInk is "not the paper": type, rules, panels and the accent, but not the
// background the frame was filled with.
// isInk reads the palette instead of a frozen hex value, so a palette change
// moves the reference with it instead of turning every background pixel into
// "ink" and failing the mapping proof for the wrong reason.
func isInk(r, g, b uint8) bool {
	dr := int(r) - int(paper&0xff)
	dg := int(g) - int((paper>>8)&0xff)
	db := int(b) - int((paper>>16)&0xff)
	return dr*dr+dg*dg+db*db > 64
}

// TestTheAuditIsRecording keeps the proofs honest: if the frame ever stops
// recording what it drew, every measurement below would pass on an empty list.
func TestTheAuditIsRecording(t *testing.T) {
	w := proofWindow(paneSettings, true)
	frame := proofFrame(t, w, 1000, 680, 1)
	if len(frame.audit.texts) < 25 {
		t.Fatalf("the frame recorded %d text draws", len(frame.audit.texts))
	}
	if len(frame.audit.hotspots) < 5 {
		t.Fatalf("the frame recorded %d hotspots", len(frame.audit.hotspots))
	}
	seen := map[string]bool{}
	for _, draw := range frame.audit.texts {
		seen[draw.text] = true
	}
	for _, want := range []string{"Hand", "Drop", "Settings", "This PC", "Home"} {
		if !seen[want] {
			t.Fatalf("the audit never saw %q", want)
		}
	}
	send := proofFrame(t, proofWindow(paneSend, false), 1000, 680, 1)
	if !strings.Contains(fmt.Sprint(send.audit.texts), "Received files") {
		t.Fatal("the Send pane never drew the arrivals heading")
	}
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	for _, want := range []string{"tab:home", "tab:settings", "settings:pin-edit", "settings:name-edit"} {
		if !ids[want] {
			t.Fatalf("the audit never saw hotspot %q", want)
		}
	}
	if frame.audit.flags["zoom"] != 100 {
		t.Fatalf("the frame recorded zoom %d", frame.audit.flags["zoom"])
	}
}

func TestFrameBufferMatchesTheClientPixels(t *testing.T) {
	for _, item := range proofPanes {
		w := proofWindow(item.pane, item.data)
		for _, zoom := range proofZooms {
			for _, size := range proofSizes {
				name := fmt.Sprintf("%s/%s/%gx", item.name, size.name, zoom)
				width := devicePixels(size.width, zoom)
				height := devicePixels(size.height, zoom)
				frame := proofFrame(t, w, width, height, zoom)

				if frame.width != width || frame.height != height {
					t.Fatalf("%s: buffer is %dx%d, client is %dx%d", name, frame.width, frame.height, width, height)
				}
				if math.Abs(frame.audit.zoom-zoom) > 1e-9 {
					t.Fatalf("%s: frame recorded zoom %.3f, wanted %.3f", name, frame.audit.zoom, zoom)
				}
				if got := frame.audit.flags["zoom"]; got != int32(math.Round(zoom*100)) {
					t.Fatalf("%s: layout zoom flag is %d, wanted %d", name, got, int32(math.Round(zoom*100)))
				}
				if zoom != 1 && size != proofSizes[1] {
					// Every combination must map a design frame onto the client
					// exactly: the pane's rule proves the mapping with a pixel span.
					assertMappedRule(t, name, frame, size.width, zoom)
				}
			}
		}
	}
}

// assertMappedRule checks that the masthead rule, which is drawn from x=32 to
// x=designW-32 in design units, covers exactly that span in device pixels. A
// stretched or offset frame would miss it by a pixel or more.
func assertMappedRule(t *testing.T, name string, frame *renderedFrame, designW int32, zoom float64) {
	t.Helper()
	row := devicePixels(56, zoom)
	if row <= 0 || row >= frame.height-1 {
		return
	}
	first, last := int32(-1), int32(-1)
	for x := int32(0); x < frame.width; x++ {
		if isInk(frame.at(x, row)) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	wantFirst := devicePixels(32, zoom)
	wantLast := devicePixels(designW-32, zoom) - 1
	if first != wantFirst || last != wantLast {
		t.Fatalf("%s: rule covers %d..%d, the design margins map to %d..%d",
			name, first, last, wantFirst, wantLast)
	}
}

// measure runs a string through GDI at the pixel size a frame would cut it at.
func measure(t *testing.T, pixels int32) (width, height int32) {
	t.Helper()
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		t.Skip("no screen DC")
	}
	defer procReleaseDC.Call(0, screen)

	font := makeFont(pixels, fwSemibold, false, "Georgia")
	if font == 0 {
		t.Fatal("no font")
	}
	defer procDeleteObject.Call(uintptr(font))

	old, _, _ := procSelectObject.Call(screen, uintptr(font))
	defer procSelectObject.Call(screen, old)

	value, _ := syscall.UTF16PtrFromString("HandDrop")
	var size struct{ width, height, a, b int32 }
	procGetTextExtentPoint32W.Call(screen, uintptr(unsafe.Pointer(value)), uintptr(len("HandDrop")),
		uintptr(unsafe.Pointer(&size)))
	tm := textMetric{}
	procGetTextMetricsW.Call(screen, uintptr(unsafe.Pointer(&tm)))
	return size.width, tm.height
}

func TestTextMetricsScaleExactly(t *testing.T) {
	baseW, baseH := measure(t, devicePixels(21, 1))
	if baseW == 0 || baseH == 0 {
		t.Fatal("measured nothing at 1x")
	}
	for _, zoom := range proofZooms[1:] {
		w, h := measure(t, devicePixels(21, zoom))
		if ratio := float64(w) / float64(baseW); math.Abs(ratio-zoom) > 0.05*zoom {
			t.Fatalf("%gx: text width grew %.3fx, wanted %.2fx", zoom, ratio, zoom)
		}
		if ratio := float64(h) / float64(baseH); math.Abs(ratio-zoom) > 0.05*zoom {
			t.Fatalf("%gx: text height grew %.3fx, wanted %.2fx", zoom, ratio, zoom)
		}
	}
}

func TestNothingIsClippedOrOverlapping(t *testing.T) {
	for _, item := range proofPanes {
		w := proofWindow(item.pane, item.data)
		for _, zoom := range proofZooms {
			for _, size := range proofSizes {
				name := fmt.Sprintf("%s/%s/%gx", item.name, size.name, zoom)
				frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)

				for _, draw := range frame.audit.texts {
					box := draw.pixels
					if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
						t.Fatalf("%s: %q is drawn outside the window at %v", name, draw.text, box)
					}
					if room := box.bottom - box.top; draw.height > room+1 {
						t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
					}
					// A wrapped or ellipsised string is allowed to be narrower than its
					// single-line width; its height is still checked above.
					if strings.ContainsRune(draw.text, '\n') || draw.ellipsis || draw.wraps {
						continue
					}
					if room := box.right - box.left; draw.width > room+1 {
						t.Fatalf("%s: %q is %dpx wide in a %dpx box", name, draw.text, draw.width, room)
					}
				}

				if zoom == 1 {
					for _, draw := range frame.audit.texts {
						if draw.ellipsis && draw.width > draw.pixels.right-draw.pixels.left+1 {
							t.Fatalf("%s: %q needs %dpx but has %dpx: that is a cut string",
								name, draw.text, draw.width, draw.pixels.right-draw.pixels.left)
						}
					}
				}

				hotspots := frame.audit.hotspots
				for i := range hotspots {
					box := hotspots[i].box
					if box.left < 0 || box.top < 0 || devicePixels(box.right, zoom) > frame.width ||
						devicePixels(box.bottom, zoom) > frame.height {
						t.Fatalf("%s: hotspot %q is outside the window at %v", name, hotspots[i].id, box)
					}
					for j := i + 1; j < len(hotspots); j++ {
						if hotspots[i].id == hotspots[j].id {
							continue
						}
						if overlap(box, hotspots[j].box) {
							t.Fatalf("%s: hotspots %q and %q overlap", name, hotspots[i].id, hotspots[j].id)
						}
					}
				}
			}
		}
	}
}

func overlap(a, b rect) bool {
	return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom
}

// TestReceivedRowsScrollWithTheirActions proves the list uses a row offset,
// not a guessed pixel offset: after jumping to the end, the action hitboxes
// still name the photos actually drawn there, and a long list keeps a
// scrollbar without pushing anything outside the card.
func TestReceivedRowsScrollWithTheirActions(t *testing.T) {
	for _, zoom := range proofZooms {
		for _, size := range proofSizes {
			w := proofWindow(paneSend, true)
			// Keep the received list but close the live drop so the Send pane uses
			// the card layout that shows it beneath the picker.
			w.send = nil
			w.qr = nil
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("received/%s/%gx", size.name, zoom)
			visible := w.arrivalsVisible
			if visible < 1 {
				t.Fatalf("%s: no received rows visible", name)
			}
			start := w.receivedScroll
			checkActions := func(frame *renderedFrame, offset int) {
				seen := 0
				rowBoxes := make([]rect, 0, visible*2)
				for _, spot := range frame.audit.hotspots {
					if !strings.HasPrefix(spot.id, "received:open:") && !strings.HasPrefix(spot.id, "received:reveal:") {
						continue
					}
					seen++
					box := spot.box
					if box.left < w.arrivalsBox.left || box.top < w.arrivalsBox.top ||
						box.right > w.arrivalsBox.right || box.bottom > w.arrivalsBox.bottom {
						t.Fatalf("%s: row action %q overflows the received card: %v outside %v", name, spot.id, box, w.arrivalsBox)
					}
					for _, other := range rowBoxes {
						if overlap(box, other) {
							t.Fatalf("%s: row actions %q and a previous action overlap: %v / %v", name, spot.id, box, other)
						}
					}
					rowBoxes = append(rowBoxes, box)
					row := -1
					for i := 0; i < visible; i++ {
						if strings.HasSuffix(spot.id, ":"+w.state.Received[offset+i].ID) {
							row = i
						}
					}
					if row < 0 {
						t.Fatalf("%s: action %q does not name a visible row", name, spot.id)
					}
				}
				if seen != visible*2 {
					t.Fatalf("%s: saw %d row actions for %d rows", name, seen, visible)
				}
			}
			checkActions(frame, start)

			w.receivedScroll = 1000
			frame = proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s: %q is outside the received frame at %v", name, draw.text, box)
				}
				if !draw.ellipsis && !draw.wraps && draw.width > box.right-box.left+1 {
					t.Fatalf("%s: %q is %dpx wide in a %dpx row", name, draw.text, draw.width, box.right-box.left)
				}
			}
			wantOffset := len(w.state.Received) - visible
			if w.receivedScroll != wantOffset {
				t.Fatalf("%s: clamped scroll = %d, want %d", name, w.receivedScroll, wantOffset)
			}
			checkActions(frame, wantOffset)
		}
	}
}

func TestReceivedErrorIsExplainedInsteadOfBlank(t *testing.T) {
	w := proofWindow(paneReceive, false)
	w.state.Err = "HandDrop is not answering on this PC."
	frame := proofFrame(t, w, 1000, 680, 1)
	if !strings.Contains(fmt.Sprint(frame.audit.texts), w.state.Err) {
		t.Fatal("an unreachable server left the received card blank")
	}
}

func TestReflowHappensAtTheRightWidths(t *testing.T) {
	if asideFits(asideMinTotal-1) || !asideFits(asideMinTotal) {
		t.Fatalf("aside breakpoint is %d", asideMinTotal)
	}
	if receiveArtFits(receiveArtMinTotal-1) || !receiveArtFits(receiveArtMinTotal) {
		t.Fatalf("receive art breakpoint is %d", receiveArtMinTotal)
	}
	if footerRightFits(footerRightMinWidth-1) || !footerRightFits(footerRightMinWidth) {
		t.Fatalf("footer breakpoint is %d", footerRightMinWidth)
	}

	const margin = 32
	send := proofWindow(paneSend, false)
	for _, step := range []struct {
		total int32
		want  int32
	}{{asideMinTotal - 1, 0}, {asideMinTotal, 0}} {
		frame := proofFrame(t, send, step.total+2*margin, 680, 1)
		if got := frame.audit.flags["aside"]; got != step.want {
			t.Fatalf("aside flag at %d design units is %d, wanted %d", step.total, got, step.want)
		}
	}

	receive := proofWindow(paneReceive, false)
	for _, step := range []struct {
		total int32
		want  int32
	}{{receiveArtMinTotal - 1, 0}, {receiveArtMinTotal, 0}} {
		frame := proofFrame(t, receive, step.total+2*margin, 680, 1)
		if got := frame.audit.flags["receive-art"]; got != step.want {
			t.Fatalf("receive art flag at %d design units is %d, wanted %d", step.total, got, step.want)
		}
	}

	for _, step := range []struct {
		width int32
		want  int32
	}{{footerRightMinWidth - 1, 0}, {footerRightMinWidth, 1}} {
		frame := proofFrame(t, send, step.width, 680, 1)
		if got := frame.audit.flags["footer-right"]; got != step.want {
			t.Fatalf("footer flag at %d is %d, wanted %d", step.width, got, step.want)
		}
	}

	settings := proofWindow(paneSettings, true)
	for _, width := range []int32{1000, 1440, 1920} {
		frame := proofFrame(t, settings, width, 900, 1)
		total := width - 2*margin
		if got := frame.audit.flags["settings-column"]; got != settingsColumnWidth(total) {
			t.Fatalf("settings column at %d is %d, wanted %d", width, got, settingsColumnWidth(total))
		}
	}
	// One column of cards beside the category sidebar, capped so a row never
	// becomes a journey; the narrowest window still leaves the column its
	// width, and a pane too narrow for both gets no column at all.
	for _, total := range []int32{756, 936, 1856} {
		want := total - settingsSidebarW - settingsGutter - settingsScrollPad
		if want > settingsCardMax {
			want = settingsCardMax
		}
		if want < 0 {
			want = 0
		}
		if got := settingsColumnWidth(total); got != want {
			t.Fatalf("settings column at %d is %d, wanted %d", total, got, want)
		}
	}
	if got := settingsColumnWidth(200); got != 0 {
		t.Fatalf("a pane narrower than the sidebar should have no column: got %d", got)
	}
}

// TestClicksLandWhereTheButtonIsDrawn walks every hotspot of every frame, maps
// its centre back the way a real click does, and checks that something visible
// is actually under it.
func TestClicksLandWhereTheButtonIsDrawn(t *testing.T) {
	for _, item := range proofPanes {
		w := proofWindow(item.pane, item.data)
		for _, zoom := range proofZooms {
			for _, size := range proofSizes {
				name := fmt.Sprintf("%s/%s/%gx", item.name, size.name, zoom)
				frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)

				for _, spot := range frame.audit.hotspots {
					centreX := spot.box.left + (spot.box.right-spot.box.left)/2
					centreY := spot.box.top + (spot.box.bottom-spot.box.top)/2
					deviceX := int32(math.Round(float64(centreX) * zoom))
					deviceY := int32(math.Round(float64(centreY) * zoom))

					if got := w.hotspotAt(deviceX, deviceY); got != spot.id {
						t.Fatalf("%s: click at %d,%d hits %q, the frame drew %q there",
							name, deviceX, deviceY, got, spot.id)
					}

					drawn, total := 0, 0
					for y := devicePixels(spot.box.top, zoom); y < devicePixels(spot.box.bottom, zoom); y++ {
						for x := devicePixels(spot.box.left, zoom); x < devicePixels(spot.box.right, zoom); x++ {
							total++
							if r, g, b := frame.at(x, y); isInk(r, g, b) {
								drawn++
							}
						}
					}
					if total > 0 && drawn*200 < total {
						t.Fatalf("%s: hotspot %q has almost nothing drawn in it (%d of %d pixels)",
							name, spot.id, drawn, total)
					}
				}
			}
		}
	}
}

// upscale stretches an image the way the compositor would have stretched a
// 100% frame on a 150% display.
func upscale(src *image.RGBA, width, height int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	sx := float64(src.Bounds().Dx()) / float64(width)
	sy := float64(src.Bounds().Dy()) / float64(height)
	for y := 0; y < height; y++ {
		fy := float64(y) * sy
		y0 := int(fy)
		y1 := y0 + 1
		if y1 >= src.Bounds().Dy() {
			y1 = src.Bounds().Dy() - 1
		}
		wy := fy - float64(y0)
		for x := 0; x < width; x++ {
			fx := float64(x) * sx
			x0 := int(fx)
			x1 := x0 + 1
			if x1 >= src.Bounds().Dx() {
				x1 = src.Bounds().Dx() - 1
			}
			wx := fx - float64(x0)
			for c := 0; c < 3; c++ {
				p00 := float64(src.Pix[src.PixOffset(x0, y0)+c])
				p10 := float64(src.Pix[src.PixOffset(x1, y0)+c])
				p01 := float64(src.Pix[src.PixOffset(x0, y1)+c])
				p11 := float64(src.Pix[src.PixOffset(x1, y1)+c])
				top := p00 + (p10-p00)*wx
				bottom := p01 + (p11-p01)*wx
				dst.Pix[dst.PixOffset(x, y)+c] = uint8(math.Round(top + (bottom-top)*wy))
			}
			dst.Pix[dst.PixOffset(x, y)+3] = 0xff
		}
	}
	return dst
}

// edgeContrast reports how hard the glyph edges are: the strongest gradient in
// the frame and the average gradient of the strongest edges.
func edgeContrast(img *image.RGBA) (peak, strong float64) {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	luma := make([]float64, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := img.PixOffset(x, y)
			luma[y*width+x] = 0.299*float64(img.Pix[i]) + 0.587*float64(img.Pix[i+1]) + 0.114*float64(img.Pix[i+2])
		}
	}
	edges := make([]float64, 0, width*height/8)
	peak = 0
	for y := 1; y < height-1; y++ {
		for x := 1; x < width-1; x++ {
			dx := (luma[y*width+x+1] - luma[y*width+x-1]) / 2
			dy := (luma[(y+1)*width+x] - luma[(y-1)*width+x]) / 2
			g := math.Hypot(dx, dy) / 255
			if g > peak {
				peak = g
			}
			if g > 0.1 {
				edges = append(edges, g)
			}
		}
	}
	if len(edges) == 0 {
		return 0, 0
	}
	sort.Float64s(edges)
	top := len(edges) / 100 // the strongest 1% of edges
	if top < 1 {
		top = 1
	}
	sum := 0.0
	for _, g := range edges[len(edges)-top:] {
		sum += g
	}
	return peak, sum / float64(top)
}

// TestOneAndAHalfIsSharperThanAStretchedFrame renders the same design at 1x
// and at 1.5x, stretches the 1x frame to the 1.5x size the way the compositor
// used to, and measures both: the real frame must have harder edges (higher
// peak gradient) and narrower ones (fewer pixels per transition).
func TestOneAndAHalfIsSharperThanAStretchedFrame(t *testing.T) {
	w := proofWindow(paneSend, true)
	plain := proofFrame(t, w, 1000, 680, 1)
	dense := proofFrame(t, w, 1500, 1020, 1.5)

	soft := upscale(plain.image(), 1500, 1020)
	softPeak, softStrong := edgeContrast(soft)
	sharpPeak, sharpStrong := edgeContrast(dense.image())

	t.Logf("glyph edge contrast: real 1.5x peak %.3f, top edges %.3f; stretched 1x peak %.3f, top edges %.3f",
		sharpPeak, sharpStrong, softPeak, softStrong)

	if sharpPeak < softPeak*1.2 {
		t.Fatalf("1.5x peak edge contrast %.3f is not clearly sharper than the stretched %.3f",
			sharpPeak, softPeak)
	}
	if sharpStrong < softStrong*1.1 {
		t.Fatalf("1.5x glyph edges average %.3f, the stretched frame averages %.3f",
			sharpStrong, softStrong)
	}
}

// downscale shrinks a frame by averaging blocks, the inverse of upscale.
func downscale(src *image.RGBA, width, height int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	fx := float64(src.Bounds().Dx()) / float64(width)
	fy := float64(src.Bounds().Dy()) / float64(height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			x0, x1 := int(float64(x)*fx), int(float64(x+1)*fx)
			y0, y1 := int(float64(y)*fy), int(float64(y+1)*fy)
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			var sum [3]float64
			count := 0.0
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					for c := 0; c < 3; c++ {
						sum[c] += float64(src.Pix[src.PixOffset(xx, yy)+c])
					}
					count++
				}
			}
			for c := 0; c < 3; c++ {
				dst.Pix[dst.PixOffset(x, y)+c] = uint8(math.Round(sum[c] / count))
			}
			dst.Pix[dst.PixOffset(x, y)+3] = 0xff
		}
	}
	return dst
}

// TestLayoutIsIdenticalAtEveryScale renders the same window at 100% and 150%
// and shrinks the 150% frame back: if the layout used the scale instead of
// design units, the two frames would not line up.
func TestLayoutIsIdenticalAtEveryScale(t *testing.T) {
	w := proofWindow(paneSettings, true)
	base := proofFrame(t, w, 1000, 680, 1).image()
	for _, zoom := range []float64{1.25, 1.5, 2} {
		scaled := proofFrame(t, w, devicePixels(1000, zoom), devicePixels(680, zoom), zoom)
		back := downscale(scaled.image(), 1000, 680)

		diff, worst := 0.0, 0.0
		for i := 0; i < len(back.Pix); i += 4 {
			for c := 0; c < 3; c++ {
				d := math.Abs(float64(back.Pix[i+c]) - float64(base.Pix[i+c]))
				diff += d
				if d > worst {
					worst = d
				}
			}
		}
		mean := diff / float64(len(back.Pix)/4*3)
		t.Logf("%gx: mean channel difference %.2f/255, worst pixel %.0f/255", zoom, mean, worst)
		if mean > 6 {
			t.Fatalf("%gx frame does not line up with the 100%% frame: mean difference %.2f/255", zoom, mean)
		}
	}
}

// TestNoticeStaysInTheFooter covers a real defect found by reading the layout:
// at the minimum height the Settings notice was drawn on top of the PIN field,
// so it belongs to the footer band. Since the result of Check for updates has
// to read as the answer to that link, it also has to sit at the right end of
// that band, under the button, not at the far left corner.
func TestNoticeStaysInTheFooter(t *testing.T) {
	for _, zoom := range proofZooms {
		for _, size := range proofSizes {
			w := proofWindow(paneSettings, true)
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			found := 0
			for _, draw := range frame.audit.texts {
				if draw.text != "PIN saved." {
					continue
				}
				found++
				if draw.box.top < size.height-58 {
					t.Fatalf("settings/%s/%gx: the notice is drawn at y=%d, inside the pane",
						size.name, zoom, draw.box.top)
				}
				if draw.box.left < size.width/2 {
					t.Fatalf("settings/%s/%gx: the notice starts at x=%d, at the far end from the link it reports",
						size.name, zoom, draw.box.left)
				}
			}
			if found != 1 {
				t.Fatalf("settings/%s/%gx: the notice is drawn %d times", size.name, zoom, found)
			}
		}
	}
}

func TestForcedScaleOverridesTheMonitor(t *testing.T) {
	w := &Window{dpi: 96}
	if got := w.zoomFor(2000, 1200); math.Abs(got-1) > 1e-9 {
		t.Fatalf("96 dpi zooms to %.3f", got)
	}
	w.forced = 1.5
	if got := w.zoomFor(2000, 1200); got != 1.5 {
		t.Fatalf("forced zoom is %.3f", got)
	}
	if got := w.clientZoom(); got != 1.5 {
		t.Fatalf("hit testing would use %.3f", got)
	}

	for _, step := range []struct {
		value string
		want  float64
	}{
		{"1.25", 1.25}, {"2", 2}, {"", 0}, {"nonsense", 0}, {"0.1", 0}, {"4", 0},
	} {
		if got := scaleOverrideFromEnv(step.value); got != step.want {
			t.Fatalf("HANDDROP_SCALE=%q reads as %g, wanted %g", step.value, got, step.want)
		}
	}
}

// TestWindowSurfaceIsClientSized pins the window's own frame buffer to the
// client's device pixels: the same buffer the off-screen proofs measure.
func TestWindowSurfaceIsClientSized(t *testing.T) {
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		t.Skip("no screen DC")
	}
	defer procReleaseDC.Call(0, screen)

	w := &Window{dpi: 144}
	for _, zoom := range proofZooms {
		width := devicePixels(1000, zoom)
		height := devicePixels(680, zoom)
		dc := w.ensureSurface(screen, width, height)
		if dc == 0 {
			t.Fatal("no surface")
		}
		surface := w.surface
		if surface.width != width || surface.height != height {
			t.Fatalf("surface is %dx%d for a %dx%d client", surface.width, surface.height, width, height)
		}
	}
	w.dropSurface()
}

// TestScaleFrames writes the deliverable PNGs. It only runs with -frames.
func TestScaleFrames(t *testing.T) {
	if *framesDir == "" {
		t.Skip("pass -frames <dir> to write the frames")
	}
	if err := os.MkdirAll(*framesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	written := 0
	for _, item := range proofPanes {
		w := proofWindow(item.pane, item.data)
		for _, size := range proofSizes {
			for _, zoom := range proofZooms {
				frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
				name := fmt.Sprintf("%s-%s-%gx.png", item.name, size.name, zoom)
				if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
					t.Fatal(err)
				}
				written++
			}
		}
	}
	// The PIN editor is the panel most likely to shift when the settings pane
	// changes, so it gets its own frames: one being typed and one refused.
	for _, pin := range []struct {
		name    string
		digits  string
		invalid bool
	}{
		{"settings-pin", "123", false},
		{"settings-pin-invalid", "12", true},
	} {
		w := proofWindow(paneSettings, true)
		w.pinEditing = true
		w.pin = pin.digits
		w.pinInvalid = pin.invalid
		for _, size := range proofSizes {
			for _, zoom := range proofZooms {
				frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
				name := fmt.Sprintf("%s-%s-%gx.png", pin.name, size.name, zoom)
				if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
					t.Fatal(err)
				}
				written++
			}
		}
	}

	// The text-or-link card is the Send pane's modal: one frame with a link
	// typed and one with the empty-field error show its two states.
	for _, note := range []struct {
		name, input, errText string
		invalid              bool
	}{
		{"send-note", "https://example.com/trip?day=2", "", false},
		{"send-note-empty", "", "Write a note or paste a link first.", true},
	} {
		w := proofWindow(paneSend, false)
		w.noteOpen = true
		w.noteInput = note.input
		w.noteInvalid = note.invalid
		w.noteError = note.errText
		for _, size := range proofSizes {
			for _, zoom := range proofZooms {
				frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
				name := fmt.Sprintf("%s-%s-%gx.png", note.name, size.name, zoom)
				if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
					t.Fatal(err)
				}
				written++
			}
		}
	}

	// The ordinary Send pane is the one that shows arrivals, so the delivered
	// proof set needs a frame with both the picker and a full received list.
	w := proofWindow(paneSend, true)
	w.send = nil
	w.qr = nil
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	w = proofReceivedWindow(60, 37)
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-selected-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	w = proofReceivedWindow(240, 137)
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-240-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	w = proofPendingReceivedWindow(240, 137)
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-pending-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	w = proofReceivedWindow(1000, 737)
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-1000-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	w = proofPendingReceivedWindow(1000, 737)
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("send-received-1000-shimmer-%s-%gx.png", size.name, zoom)
			if err := frame.save(filepath.Join(*framesDir, name)); err != nil {
				t.Fatal(err)
			}
			written++
		}
	}
	t.Logf("wrote %d frames to %s", written, *framesDir)
}
