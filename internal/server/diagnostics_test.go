package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

func TestDiagnosticsExposePreviewCountersWithoutPaths(t *testing.T) {
	h := newHarness(t)
	picture := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			picture.SetRGBA(x, y, color.RGBA{R: uint8(40 + x), G: uint8(60 + y), B: 120, A: 255})
		}
	}
	var body bytes.Buffer
	if err := png.Encode(&body, picture); err != nil {
		t.Fatal(err)
	}
	rec := h.request(http.MethodPost, "/api/upload?t="+h.sess.Token(), body.Bytes(), map[string]string{
		"X-Device":   "Diagnostics phone",
		"X-Filename": "diagnostics.png",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	received := h.sess.Received()
	if len(received) != 1 {
		t.Fatalf("received = %d", len(received))
	}
	item := received[0]
	if _, _, ok := h.store.TileFor(item.Path); !ok {
		t.Fatal("tile was not built")
	}
	if _, _, ok := h.store.TileFor(item.Path); !ok {
		t.Fatal("tile was not served from cache")
	}

	rec = h.local(http.MethodGet, "/api/diagnostics", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("diagnostics: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK       bool             `json:"ok"`
		Previews map[string]int64 `json:"previews"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("diagnostics JSON: %v", err)
	}
	if !payload.OK {
		t.Fatal("diagnostics did not report ok")
	}
	wantKeys := []string{"high", "low", "active", "tiles_built", "cache_hits", "failures", "coalesced"}
	for _, key := range wantKeys {
		if _, ok := payload.Previews[key]; !ok {
			t.Fatalf("diagnostics missing %q: %s", key, rec.Body.String())
		}
	}
	// Warming and the first TileFor share one tile build; the next call is a
	// cache hit. The warm queue may still be running when diagnostics are read.
	if payload.Previews["cache_hits"] < 1 || payload.Previews["tiles_built"] != 1 {
		t.Fatalf("diagnostics counters did not move: %s", rec.Body.String())
	}
	if payload.Previews["failures"] != 0 {
		t.Fatalf("unexpected failures: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), item.Path) || strings.Contains(rec.Body.String(), item.ID) {
		t.Fatalf("diagnostics leaked a local path or ID: %s", rec.Body.String())
	}
}

// The report behind Copy diagnostics is plain text for a public issue: it
// names the build and switches and keeps every path, address and token out.
func TestDiagnosticsReportIsCopyableAndCarriesNoPaths(t *testing.T) {
	h := newHarness(t)
	rec := h.local(http.MethodGet, "/api/diagnostics/report", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("diagnostics report: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("report content type = %q, want text/plain", ct)
	}
	report := rec.Body.String()
	for _, want := range []string{
		"HandDrop diagnostics\n",
		"version: " + Version + "\n",
		"platform: " + runtime.GOOS + "/" + runtime.GOARCH + "\n",
		"port: ",
		"bind_lan: ",
		"security_mode: ",
		"context_menu: false\n",
		"hotspot_available: ",
		"previews_tiles_built: ",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
	for _, banned := range []string{"handdrop-share-", h.server.session.Token(), "127.0.0.1", "http://", "https://"} {
		if banned != "" && strings.Contains(report, banned) {
			t.Fatalf("report leaked %q:\n%s", banned, report)
		}
	}
}
