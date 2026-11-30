//go:build windows

package appui

import "testing"

// Pixel proof for the PIN editor: the six boxes must be drawn where the dialog
// says, at every display scale, inside the window, and the row must not collapse
// into a blank band or a single filled bar. The geometry comes from the marks
// the dialog records while it paints, so a redesign moves the proof with it.

func rgbTriple(color uintptr) [3]uint8 {
	return [3]uint8{uint8(color), uint8(color >> 8), uint8(color >> 16)}
}

func nearShade(r, g, b uint8, shade [3]uint8) bool {
	dr, dg, db := int(r)-int(shade[0]), int(g)-int(shade[1]), int(b)-int(shade[2])
	return dr*dr+dg*dg+db*db <= 900
}

// shadeNear looks one device pixel around the point, because a scale of 1.25 or
// 1.5 can land a rounded border on either side of the computed coordinate.
func shadeNear(frame *renderedFrame, x, y int32, shade [3]uint8) bool {
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			if r, g, b := frame.at(x+dx, y+dy); nearShade(r, g, b, shade) {
				return true
			}
		}
	}
	return false
}

type pinBoxes struct {
	left, top, width, height, gap int32
}

func pinGeometry(t *testing.T, frame *renderedFrame) pinBoxes {
	t.Helper()
	for _, key := range []string{"pin-boxes-left", "pin-boxes-top", "pin-box-width", "pin-box-height", "pin-box-gap"} {
		if _, ok := frame.audit.flags[key]; !ok {
			t.Fatalf("the PIN dialog did not record %q", key)
		}
	}
	return pinBoxes{
		left:   frame.audit.flags["pin-boxes-left"],
		top:    frame.audit.flags["pin-boxes-top"],
		width:  frame.audit.flags["pin-box-width"],
		height: frame.audit.flags["pin-box-height"],
		gap:    frame.audit.flags["pin-box-gap"],
	}
}

func TestPinBoxesAreDrawnWhereTheLayoutSays(t *testing.T) {
	accentShade, ruleShade, badShade := rgbTriple(accent), rgbTriple(ruleStrong), rgbTriple(bad)

	for _, step := range []struct {
		name    string
		digits  string
		invalid bool
	}{
		{"empty", "", false},
		{"typed", "123", false},
		{"full", "123456", false},
		{"invalid", "12", true},
	} {
		for _, zoom := range []float64{1, 1.25, 1.5, 2} {
			w := proofWindow(paneSettings, true)
			w.pinEditing = true
			w.pin = step.digits
			w.pinInvalid = step.invalid
			frame := proofFrame(t, w, devicePixels(1000, zoom), devicePixels(680, zoom), zoom)
			boxes := pinGeometry(t, frame)
			mid := devicePixels(boxes.top+boxes.height/2, zoom)

			// A refused PIN turns every edge red, so the invalid case insists on
			// the error shade instead of accepting any ink.
			edgeShade := func(x int32) bool {
				if step.invalid {
					return shadeNear(frame, x, mid, badShade)
				}
				return shadeNear(frame, x, mid, accentShade) || shadeNear(frame, x, mid, ruleShade)
			}
			borderShade := func(x, y int32) bool {
				return shadeNear(frame, x, y, accentShade) || shadeNear(frame, x, y, ruleShade) ||
					shadeNear(frame, x, y, badShade)
			}

			for i := int32(0); i < 6; i++ {
				cellLeft := devicePixels(boxes.left+i*(boxes.width+boxes.gap), zoom)
				cellRight := devicePixels(boxes.left+i*(boxes.width+boxes.gap)+boxes.width, zoom) - 1
				if cellRight >= frame.width {
					t.Fatalf("%s at %gx: box %d runs past the window (%d >= %d)",
						step.name, zoom, i, cellRight, frame.width)
				}
				for _, edge := range []int32{cellLeft + 1, cellRight - 1} {
					if !edgeShade(edge) {
						r, g, b := frame.at(edge, mid)
						t.Fatalf("%s at %gx: box %d has no border at x=%d, y=%d (pixel is rgb(%d,%d,%d))",
							step.name, zoom, i, edge, mid, r, g, b)
					}
				}
				// The gap between boxes has to stay background: six boxes, not a
				// frame around one long field.
				seam := devicePixels(boxes.left+i*(boxes.width+boxes.gap)+boxes.width+boxes.gap/2, zoom)
				if borderShade(seam, mid) {
					t.Fatalf("%s at %gx: boxes run together at x=%d, y=%d", step.name, zoom, seam, mid)
				}
			}

			// And the row is not a blank band: it carries the boxes' ink across
			// the whole width they claim.
			ink := 0
			for y := devicePixels(boxes.top, zoom); y < devicePixels(boxes.top+boxes.height, zoom); y++ {
				for x := devicePixels(boxes.left, zoom); x < devicePixels(boxes.left+6*(boxes.width+boxes.gap), zoom); x++ {
					if borderShade(x, y) {
						ink++
					}
				}
			}
			if minInk := int(float64(6*boxes.width*3) * zoom * zoom); ink < minInk {
				t.Fatalf("%s at %gx: the box row only has %d border pixels, wanted %d", step.name, zoom, ink, minInk)
			}
		}
	}
}

// TestPinDialogFitsTheWindow keeps the editor inside the client at every size
// the layout allows, with its two actions separate targets.
func TestPinDialogFitsTheWindow(t *testing.T) {
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			w := proofWindow(paneSettings, true)
			w.pinEditing = true
			w.pin = "123"
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)

			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s/%gx: %q is drawn outside the window at %v", size.name, zoom, draw.text, box)
				}
			}
			var save, cancel rect
			found := 0
			for _, spot := range frame.audit.hotspots {
				switch spot.id {
				case "settings:pin":
					save, found = spot.box, found+1
				case "settings:pin-cancel":
					cancel, found = spot.box, found+1
				}
			}
			if found != 2 {
				t.Fatalf("%s/%gx: the dialog drew %d of its two actions", size.name, zoom, found)
			}
			if overlap(save, cancel) {
				t.Fatalf("%s/%gx: Save and Cancel overlap: %v %v", size.name, zoom, save, cancel)
			}
		}
	}
}
