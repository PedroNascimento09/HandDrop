//go:build windows

package appui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// A display can change under a running window: the user drags it to a monitor
// at another scale. Windows announces that with WM_DPICHANGED; these tests send
// that very message to the real window procedure and measure the frames that
// come out, in an up series (100 → 125 → 150 → 200) and a down series
// (200 → 150 → 100), at the four window sizes.

var hotSeriesUp = []float64{1, 1.25, 1.5, 2}
var hotSeriesDown = []float64{2, 1.5, 1}

// pinClock fixes the app's clock so two frames of the same state are comparable
// pixel for pixel.
func pinClock(t *testing.T) {
	t.Helper()
	fixed := time.Date(2026, 11, 28, 21, 40, 0, 0, time.UTC)
	previous := clock
	clock = func() time.Time { return fixed }
	t.Cleanup(func() { clock = previous })
}

// sendDpiChange delivers a WM_DPICHANGED the way Windows does: wParam carries
// the new dpi in both halves and lParam points at the suggested window
// rectangle. In-process that pointer is a real pointer, so the message reaches
// windowProc and w.setDPI exactly as a monitor move would.
func sendDpiChange(w *Window, dpi int32, suggested rect) {
	activeMu.Lock()
	previous := active
	active = w
	activeMu.Unlock()
	defer func() {
		activeMu.Lock()
		active = previous
		activeMu.Unlock()
	}()
	windowProc(syscall.Handle(1), wmDpiChanged, uintptr(uint32(dpi)|uint32(dpi)<<16),
		uintptr(unsafe.Pointer(&suggested)))
}

// suggestedFor is the window rectangle Windows hands over for a window whose
// client is design units at the given scale: the client plus the window frame.
func suggestedFor(designW, designH int32, zoom float64) (rect, int32, int32) {
	clientW := devicePixels(designW, zoom)
	clientH := devicePixels(designH, zoom)
	frame := rect{0, 0, clientW, clientH}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&frame)), wsOverlappedWindow, 0, 0)
	return rect{0, 0, frame.right - frame.left, frame.bottom - frame.top}, clientW, clientH
}

// checkHotFrame runs on every frame of the hot series the same measurements the
// cold-scale proofs make: the buffer is the client, text fits and is not cut,
// controls do not overlap, the reflow decision matches the width, clicks land on
// what was drawn, and the type really is the new scale.
func checkHotFrame(t *testing.T, name string, w *Window, frame *renderedFrame, designW, designH int32, zoom float64, baseHeight int32) {
	t.Helper()
	if wantW, wantH := devicePixels(designW, zoom), devicePixels(designH, zoom); frame.width != wantW || frame.height != wantH {
		t.Fatalf("%s: buffer is %dx%d, the client is %dx%d", name, frame.width, frame.height, wantW, wantH)
	}
	if math.Abs(frame.audit.zoom-zoom) > 1e-9 {
		t.Fatalf("%s: frame recorded zoom %.3f, wanted %.3f", name, frame.audit.zoom, zoom)
	}

	for _, draw := range frame.audit.texts {
		box := draw.pixels
		if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
			t.Fatalf("%s: %q is drawn outside the window at %v", name, draw.text, box)
		}
		if room := box.bottom - box.top; draw.height > room+1 {
			t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
		}
		if draw.ellipsis && draw.width > box.right-box.left+1 {
			t.Fatalf("%s: %q needs %dpx but has %dpx: a cut string after the scale change",
				name, draw.text, draw.width, box.right-box.left)
		}
		if strings.ContainsRune(draw.text, '\n') || draw.ellipsis || draw.wraps {
			continue
		}
		if room := box.right - box.left; draw.width > room+1 {
			t.Fatalf("%s: %q is %dpx wide in a %dpx box", name, draw.text, draw.width, room)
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
			if hotspots[i].id != hotspots[j].id && overlap(box, hotspots[j].box) {
				t.Fatalf("%s: hotspots %q and %q overlap", name, hotspots[i].id, hotspots[j].id)
			}
		}
	}

	// The reflow decisions of this frame are the ones its width asks for.
	total := designW - 2*32
	w.mu.Lock()
	openDrop := w.send != nil
	openReceive := w.receive != nil
	w.mu.Unlock()
	switch w.pane {
	case paneSend:
		if openDrop {
			// An open batch replaces the sheet; the aside belongs to the sheet.
			if _, set := frame.audit.flags["aside"]; set {
				t.Fatalf("%s: the aside was laid out above an open batch", name)
			}
		} else if got, want := frame.audit.flags["aside"], boolValue(asideFits(total)); got != want {
			t.Fatalf("%s: aside flag is %d at %d design units", name, got, total)
		}
	case paneReceive:
		if openReceive {
			if _, set := frame.audit.flags["receive-art"]; set {
				t.Fatalf("%s: the art was laid out above an open receive code", name)
			}
		} else if got, want := frame.audit.flags["receive-art"], boolValue(receiveArtFits(total)); got != want {
			t.Fatalf("%s: receive art flag is %d at %d design units", name, got, total)
		}
	case paneSettings:
		if got, want := frame.audit.flags["settings-column"], settingsColumnWidth(total); got != want {
			t.Fatalf("%s: settings column is %d at %d design units", name, got, total)
		}
	}
	if got, want := frame.audit.flags["footer-right"], boolValue(footerRightFits(designW)); got != want {
		t.Fatalf("%s: footer flag is %d at %d design units", name, got, designW)
	}

	// Clicks land where this frame drew the controls.
	for _, spot := range hotspots {
		centreX := spot.box.left + (spot.box.right-spot.box.left)/2
		centreY := spot.box.top + (spot.box.bottom-spot.box.top)/2
		deviceX := int32(math.Round(float64(centreX) * zoom))
		deviceY := int32(math.Round(float64(centreY) * zoom))
		if got := w.hotspotAt(deviceX, deviceY); got != spot.id {
			t.Fatalf("%s: click at %d,%d hits %q, the frame drew %q there", name, deviceX, deviceY, got, spot.id)
		}
	}

	// The wordmark is cut at the new pixel size: its height has to follow the
	// scale, not stay at the old one.
	if baseHeight > 0 {
		if draw, ok := findDraw(frame, "HandDrop"); ok {
			if ratio := float64(draw.height) / float64(baseHeight); math.Abs(ratio-zoom) > 0.05*zoom {
				t.Fatalf("%s: the wordmark is %.2fx its 100%% height at %gx", name, ratio, zoom)
			}
		}
	}
}

func findDraw(frame *renderedFrame, text string) (textDraw, bool) {
	for _, draw := range frame.audit.texts {
		if draw.text == text {
			return draw, true
		}
	}
	return textDraw{}, false
}

// compareFrames reports how far apart two frames are, channel by channel.
func compareFrames(a, b *renderedFrame) (mean, worst float64) {
	if a.width != b.width || a.height != b.height {
		return 255, 255
	}
	sum := 0.0
	pixels := 0
	for i := 0; i < len(a.pix); i += 4 {
		for c := 0; c < 3; c++ {
			d := math.Abs(float64(a.pix[i+c]) - float64(b.pix[i+c]))
			sum += d
			if d > worst {
				worst = d
			}
		}
		pixels++
	}
	if pixels == 0 {
		return 255, 255
	}
	return sum / float64(pixels*3), worst
}

func coldFrame(t *testing.T, item struct {
	name string
	pane pane
	data bool
}, size struct {
	name   string
	width  int32
	height int32
}, zoom float64) *renderedFrame {
	t.Helper()
	w := proofWindow(item.pane, item.data)
	return proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
}

// TestHotScaleSeriesUpAndDown is the proof that a live scale change produces
// the window a window started at that scale would be, in both directions.
func TestHotScaleSeriesUpAndDown(t *testing.T) {
	pinClock(t)

	for _, item := range proofPanes {
		for _, size := range proofSizes {
			cold := map[float64]*renderedFrame{}
			for _, zoom := range []float64{1, 1.25, 1.5, 2} {
				cold[zoom] = coldFrame(t, item, size, zoom)
			}
			baseHeight := int32(0)
			if draw, ok := findDraw(cold[1], "HandDrop"); ok {
				baseHeight = draw.height
			}

			hot := proofWindow(item.pane, item.data)
			hot.dpi = 96

			steps := append(append([]float64{}, hotSeriesUp[1:]...), hotSeriesDown[1:]...)
			for _, zoom := range steps {
				name := fmt.Sprintf("%s/%s/hot-to-%gx", item.name, size.name, zoom)
				suggested, clientW, clientH := suggestedFor(size.width, size.height, zoom)
				sendDpiChange(hot, int32(math.Round(zoom*96)), suggested)

				// Nothing may survive from the previous scale.
				if hot.surface != nil {
					t.Fatalf("%s: the frame buffer is still the old one", name)
				}
				if hot.fonts.brand != 0 || hot.fontScale != 0 {
					t.Fatalf("%s: the glyphs are still cut for the old scale", name)
				}
				if len(widthCache) != 0 {
					t.Fatalf("%s: %d measured widths survived the scale change", name, len(widthCache))
				}
				if got, want := hot.dpi, int32(math.Round(zoom*96)); got != want {
					t.Fatalf("%s: the window took dpi %d, wanted %d", name, got, want)
				}

				frame, err := hot.renderOffscreen(clientW, clientH, 0)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if math.Abs(hot.fontScale-zoom) > 0.001 {
					t.Fatalf("%s: the first frame after the change used zoom %.3f, wanted %g", name, hot.fontScale, zoom)
				}
				checkHotFrame(t, name, hot, frame, size.width, size.height, zoom, baseHeight)

				if mean, worst := compareFrames(frame, cold[zoom]); mean > 0.01 || worst > 0 {
					t.Fatalf("%s: the hot window differs from one started at %gx (mean %.3f, worst %.0f)",
						name, zoom, mean, worst)
				}

				if *framesDir != "" {
					dir := filepath.Join(*framesDir, "hot")
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					path := filepath.Join(dir, fmt.Sprintf("%s-%s-%gx.png", item.name, size.name, zoom))
					if err := frame.save(path); err != nil {
						t.Fatal(err)
					}
				}
			}

			// The down series ended at 100%: the window must be exactly a 100%
			// window again, with nothing left from the scales it passed through.
			if hot.fontScale != 1 || hot.surface != nil {
				t.Fatalf("%s/%s: after the down series the window is at zoom %.2f with %v surface",
					item.name, size.name, hot.fontScale, hot.surface != nil)
			}
			fresh, err := hot.renderOffscreen(size.width, size.height, 0)
			if err != nil {
				t.Fatal(err)
			}
			if mean, worst := compareFrames(fresh, cold[1]); mean > 0.01 || worst > 0 {
				t.Fatalf("%s/%s: the window changed by %.3f with a max of %.0f on the way down",
					item.name, size.name, mean, worst)
			}
		}
	}
}

// TestDpiMessageIsTheOnlyEntryPoint makes sure the message itself is what drives
// the change: if windowProc stopped routing WM_DPICHANGED, the scale would not
// move and this fails before anything is measured.
func TestDpiMessageIsTheOnlyEntryPoint(t *testing.T) {
	pinClock(t)
	hot := proofWindow(paneSend, false)
	hot.dpi = 96

	suggested, clientW, clientH := suggestedFor(1000, 680, 1.5)
	sendDpiChange(hot, 144, suggested)
	if hot.dpi != 144 || hot.fontScale != 0 {
		t.Fatalf("after the message the window is at dpi %d with fonts for %.2f", hot.dpi, hot.fontScale)
	}

	frame, err := hot.renderOffscreen(clientW, clientH, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(frame.zoom-1.5) > 1e-9 {
		t.Fatalf("the message left the window drawing at %.3fx", frame.zoom)
	}
	cold := coldFrame(t, proofPanes[0], proofSizes[1], 1.5)
	if mean, worst := compareFrames(frame, cold); mean > 0.01 || worst > 0 {
		t.Fatalf("the message's frame differs from a cold 1.5x frame (mean %.3f, worst %.0f)", mean, worst)
	}
}
