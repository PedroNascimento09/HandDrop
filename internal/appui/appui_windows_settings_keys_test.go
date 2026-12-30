//go:build windows

package appui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// Tab walks every Settings control in reading order: the card column from the
// top (Transfers, Security, This PC, Phones, App, Shortcuts), then the pinned
// footer links. Controls below the fold come up by scrolling, never skipped.
func TestSettingsKeyboardWalksEveryControl(t *testing.T) {
	w := proofWindow(paneSettings, true)
	proofFrame(t, w, 1000, 680, 1)

	want := []string{
		"settings:folder", "settings:zip", "settings:autosave", "settings:pause",
		"settings:security", "settings:pin-edit", "settings:https",
		"settings:name-edit", "hotspot:open",
		"pair:p1", "pair-folder:p1",
		"settings:updates", "settings:startup", "settings:tray",
		"settings:menu", "settings:diagnostics",
		"shortcut:send", "shortcut:receive",
		"settings:log", "settings:update",
	}
	var order []string
	seen := map[string]bool{}
	scroll := w.settingsScroll
	wrapped := false
	for i := 0; i < 80 && !wrapped; i++ {
		if !w.settingsKeyWith(vkTab, false) {
			t.Fatalf("Tab was not handled at step %d (focus %q)", i, w.settingsFocus)
		}
		if w.settingsScroll != scroll {
			scroll = w.settingsScroll
			proofFrame(t, w, 1000, 680, 1)
		}
		if !seen[w.settingsFocus] {
			seen[w.settingsFocus] = true
			order = append(order, w.settingsFocus)
		} else if len(order) == len(want) {
			wrapped = true
		}
	}
	if !wrapped {
		t.Fatalf("Tab never came back to the top: %v", order)
	}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("focus order =\n  %v\nwant\n  %v", order, want)
	}
	// After the last control the focus wraps back to the first one and the
	// page comes back to the top.
	if w.settingsFocus != "settings:folder" || w.settingsScroll != 0 {
		t.Fatalf("wrap left focus %q at scroll %d, want settings:folder at the top", w.settingsFocus, w.settingsScroll)
	}

	// Shift+Tab from the first control wraps to the last one.
	if !w.settingsKeyWith(vkTab, true) || w.settingsFocus != "settings:update" {
		t.Fatalf("Shift+Tab from the top = %q, want settings:update", w.settingsFocus)
	}
	proofFrame(t, w, 1000, 680, 1)
	if !w.settingsKeyWith(vkTab, true) || w.settingsFocus != "settings:log" {
		t.Fatalf("Shift+Tab from the update link = %q, want settings:log", w.settingsFocus)
	}
}

// Up and Down move the ring too; at the first visible row Up scrolls the page
// instead of jumping over the rows above.
func TestSettingsKeyboardArrowsScrollAtTheEdges(t *testing.T) {
	w := proofWindow(paneSettings, true)
	proofFrame(t, w, 1000, 680, 1)
	if !w.settingsKeyWith(vkDown, false) || w.settingsFocus != "settings:folder" {
		t.Fatalf("Down from nothing = %q, want settings:folder", w.settingsFocus)
	}
	if !w.settingsKeyWith(vkDown, false) || w.settingsFocus != "settings:zip" {
		t.Fatalf("Down = %q, want settings:zip", w.settingsFocus)
	}
	// Walk to the last control in view and scroll with Down.
	for i := 0; i < 30 && w.settingsScroll == 0; i++ {
		w.settingsKeyWith(vkDown, false)
		proofFrame(t, w, 1000, 680, 1)
	}
	if w.settingsScroll == 0 {
		t.Fatal("Down never scrolled the Settings page")
	}
}

// Enter or Space runs the focused control exactly like a click, and the focus
// stays on it so the keyboard can keep going.
func TestSettingsKeyboardActivatesTheFocusedControl(t *testing.T) {
	posted := make(chan map[string]any, 4)
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/settings":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			posted <- body
			_, _ = rw.Write([]byte(`{"ok":true}`))
		case "/api/state":
			_, _ = rw.Write([]byte(`{"pc":"TEST","onboarded":true,"auto_save":true}`))
		default:
			http.NotFound(rw, r)
		}
	}))
	defer server.Close()

	w := proofWindow(paneSettings, false)
	w.base, w.fast = server.URL, server.Client()
	proofFrame(t, w, 1000, 680, 1)
	w.settingsFocus = "settings:autosave"
	if !w.settingsKeyWith(vkReturn, false) {
		t.Fatal("Enter on a focused switch was not handled")
	}
	select {
	case body := <-posted:
		if body["auto_save"] != true {
			t.Fatalf("Enter posted %v, want auto_save true", body)
		}
	default:
		t.Fatal("Enter on the focused Auto-save switch sent nothing")
	}
	if w.settingsFocus != "settings:autosave" {
		t.Fatalf("the focus moved off the switch after Enter: %q", w.settingsFocus)
	}

	// Escape drops the ring; a second Escape is left to the rest of the window.
	if !w.settingsKeyWith(vkEscape, false) || w.settingsFocus != "" {
		t.Fatalf("Escape left focus %q", w.settingsFocus)
	}
	if w.settingsKeyWith(vkEscape, false) {
		t.Fatal("Escape without a focus was swallowed")
	}
}

// A control that is not on screen cannot be activated by the keyboard: a cell
// whose hotspot vanished (Reset) or that is below the fold is not run.
func TestSettingsKeyboardIgnoresVanishedControls(t *testing.T) {
	w := proofWindow(paneSettings, true)
	proofFrame(t, w, 1000, 680, 1)
	w.settingsFocus = "pair-default:p1" // no custom folder, so no Reset is drawn
	if w.settingsKeyWith(vkReturn, false) {
		t.Fatal("Enter ran a control that was not drawn")
	}
	if w.settingsFocus != "" {
		t.Fatalf("the vanished focus was kept: %q", w.settingsFocus)
	}
	if !w.settingsKeyWith(vkTab, false) || w.settingsFocus != "settings:folder" {
		t.Fatalf("Tab after a vanished focus = %q, want settings:folder", w.settingsFocus)
	}

	// Keys outside Settings (or under an open editor) are not ours.
	home := proofWindow(paneHome, false)
	proofFrame(t, home, 1000, 680, 1)
	if home.settingsKeyWith(vkTab, false) {
		t.Fatal("Tab on Home was taken by the Settings key handler")
	}
	editing := proofWindow(paneSettings, false)
	editing.pinEditing = true
	proofFrame(t, editing, 1000, 680, 1)
	if editing.settingsKeyWith(vkTab, false) {
		t.Fatal("Tab was taken while the PIN editor is open")
	}
}

// A pointer click takes the focus back from the keyboard.
func TestSettingsFocusDropsOnClick(t *testing.T) {
	w := proofWindow(paneSettings, false)
	proofFrame(t, w, 1000, 680, 1)
	w.settingsFocus = "settings:zip"
	w.click(5, 5)
	if w.settingsFocus != "" {
		t.Fatalf("a click left the keyboard focus on %q", w.settingsFocus)
	}
}

// The ring is real pixels around the control, and nothing is drawn around it
// while the pointer owns the page.
func TestSettingsFocusRingIsDrawnAroundTheControl(t *testing.T) {
	w := proofWindow(paneSettings, false)
	plain := proofFrame(t, w, 1000, 680, 1)
	var box rect
	for _, spot := range plain.audit.hotspots {
		if spot.id == "settings:autosave" {
			box = spot.box
		}
	}
	if box.right == box.left {
		t.Fatal("no Auto-save hotspot to focus")
	}
	w.settingsFocus = "settings:autosave"
	focused := proofFrame(t, w, 1000, 680, 1)
	if focused.width != plain.width || focused.height != plain.height {
		t.Fatal("the focus changed the frame size")
	}
	changed := 0
	for y := box.top - 6; y <= box.bottom+6; y++ {
		for x := box.left - 7; x <= box.right+7; x++ {
			if x < 0 || y < 0 || x >= focused.width || y >= focused.height {
				continue
			}
			r1, g1, b1 := plain.at(x, y)
			r2, g2, b2 := focused.at(x, y)
			if r1 != r2 || g1 != g2 || b1 != b2 {
				changed++
			}
		}
	}
	if changed < 20 {
		t.Fatalf("only %d pixels changed around the focused switch; no ring was drawn", changed)
	}
}
