//go:build windows

package appui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

// The window can describe the frame it last painted: every hotspot and named
// region in design units, plus the scale it was drawn at. tools/hdprobe asks
// for this instead of copying coordinates, so a click in a proof lands on the
// rectangle the running layout actually used.
//
// The answer goes to a file the caller names, because WM_COPYDATA only carries
// data towards the window. Same-user programs can already read the screen, so
// the dump exposes nothing but geometry.

const (
	wmCopyData      = 0x004A
	layoutDumpTag   = 0x4844504C // "HDPL"
	layoutPathLimit = 4096
	layoutDumpFile  = "handdrop-layout.json"
)

type copyDataStruct struct {
	dwData uintptr
	cbData uint32
	lpData uintptr
}

type layoutBox struct {
	Left   int32 `json:"left"`
	Top    int32 `json:"top"`
	Right  int32 `json:"right"`
	Bottom int32 `json:"bottom"`
}

func boxOf(box rect) layoutBox {
	return layoutBox{Left: box.left, Top: box.top, Right: box.right, Bottom: box.bottom}
}

type layoutHotspot struct {
	ID  string    `json:"id"`
	Box layoutBox `json:"box"`
}

type layoutDump struct {
	Tag      string               `json:"tag"`
	Zoom     float64              `json:"zoom"`
	ClientW  int32                `json:"client_w"`
	ClientH  int32                `json:"client_h"`
	Hotspots []layoutHotspot      `json:"hotspots"`
	Regions  map[string]layoutBox `json:"regions"`
}

// region names a part of the frame that is not a click target, such as the PIN
// card or the footer band, so a proof can measure it without guessing where it
// was drawn. It is reset with the hotspots on every frame.
func (w *Window) region(name string, box rect) {
	if w.regions == nil {
		w.regions = map[string]rect{}
	}
	w.regions[name] = box
}

// layoutSnapshot copies what the last frame recorded. Painting, input and this
// reader all run on the window's message thread, so no lock is needed for the
// maps; the copy keeps the answer consistent while the encoder walks it.
func (w *Window) layoutSnapshot() layoutDump {
	dump := layoutDump{
		Tag:     "handdrop-layout-1",
		Zoom:    w.lastZoom,
		ClientW: w.clientW,
		ClientH: w.clientH,
		Regions: make(map[string]layoutBox, len(w.regions)),
	}
	dump.Hotspots = make([]layoutHotspot, 0, len(w.hits))
	for _, spot := range w.hits {
		dump.Hotspots = append(dump.Hotspots, layoutHotspot{ID: spot.id, Box: boxOf(spot.box)})
	}
	for name, box := range w.regions {
		dump.Regions[name] = boxOf(box)
	}
	return dump
}

// describeLayout answers a WM_COPYDATA that carries a UTF-8 path: it writes the
// last painted layout there as JSON and returns 1 when the file was written.
func (w *Window) describeLayout(lParam uintptr) uintptr {
	if lParam == 0 {
		return 0
	}
	request := (*copyDataStruct)(pointerAt(lParam))
	if request.dwData != layoutDumpTag || request.cbData == 0 || request.cbData > layoutPathLimit || request.lpData == 0 {
		return 0
	}
	raw := unsafe.Slice((*byte)(pointerAt(request.lpData)), request.cbData)
	path := strings.TrimRight(string(raw), "\x00")
	if !filepath.IsAbs(path) || !strings.HasSuffix(strings.ToLower(path), ".json") {
		return 0
	}
	payload, err := json.Marshal(w.layoutSnapshot())
	if err != nil {
		return 0
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return 0
	}
	return 1
}
