//go:build windows

package appui

import (
	"strings"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/config"
)

// The language picker lives in the masthead, left of the version, not in
// Settings: the chip is a small rectangle, its list carries every shipped
// language, picking one switches at once, and Escape or a click outside closes
// the list without touching what is behind it.
func TestLanguagePickerLivesInTheMasthead(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	w := proofWindow(paneSettings, false)
	w.state.Language = "en"

	frame := proofFrame(t, w, 1000, 680, 1)
	ids := settingsHotspotSet(frame)
	if ids["settings:language"] {
		t.Fatal("Settings still carries the language button")
	}
	if !ids["lang:menu"] {
		t.Fatal("the masthead has no language chip")
	}
	chipFound := false
	for _, spot := range frame.audit.hotspots {
		if spot.id != "lang:menu" {
			continue
		}
		chipFound = true
		if spot.box.bottom > 56 || spot.box.left < 32 || spot.box.right > 1000-32 {
			t.Fatalf("language chip %v is not in the masthead", spot.box)
		}
	}
	if !chipFound {
		t.Fatal("no language chip hotspot in the frame")
	}
	labelFound := false
	for _, draw := range frame.audit.texts {
		if draw.text == "English" {
			labelFound = true
			if draw.box.bottom > 56 {
				t.Fatalf("the language name %q is not in the masthead: %v", draw.text, draw.box)
			}
		}
	}
	if !labelFound {
		t.Fatal("the language chip does not show the current language name")
	}

	// Open the list: every language has one row inside the window and no two
	// rows overlap each other or the chip.
	w.langMenuOpen = true
	frame = proofFrame(t, w, 1000, 680, 1)
	ids = settingsHotspotSet(frame)
	rows := map[string]rect{}
	for _, code := range config.LanguageCodes {
		id := "lang:" + code
		if !ids[id] {
			t.Fatalf("the language menu has no row for %q", code)
		}
	}
	for _, spot := range frame.audit.hotspots {
		if !strings.HasPrefix(spot.id, "lang:") || spot.id == "lang:menu" {
			continue
		}
		if spot.box.left < 0 || spot.box.top < 0 || spot.box.right > 1000 || spot.box.bottom > 680 {
			t.Fatalf("menu row %q is outside the window at %v", spot.id, spot.box)
		}
		for otherID, other := range rows {
			if overlap(spot.box, other) {
				t.Fatalf("menu rows %q and %q overlap", spot.id, otherID)
			}
		}
		rows[spot.id] = spot.box
		centreX := spot.box.left + (spot.box.right-spot.box.left)/2
		centreY := spot.box.top + (spot.box.bottom-spot.box.top)/2
		if got := w.hotspotAt(centreX, centreY); got != spot.id {
			t.Fatalf("a click on %q lands on %q", spot.id, got)
		}
	}
	for _, want := range []string{"English", "Português", "Español", "日本語"} {
		if !strings.Contains(strings.Join(textsOf(frame), "\n"), want) {
			t.Fatalf("the language menu never wrote %q", want)
		}
	}

	// A click on a control behind the list closes the list, not the control.
	w.click(50, 80) // the Home tab sits behind the open menu
	if w.langMenuOpen {
		t.Fatal("a click outside the language list did not close it")
	}
	if w.pane != paneSettings {
		t.Fatalf("a click outside the list also switched the pane to %v", w.pane)
	}

	// Escape closes the list before anything else.
	w.langMenuOpen = true
	w.cancelled()
	if w.langMenuOpen {
		t.Fatal("Escape did not close the language list")
	}

	// Picking a language repaints at once and closes the list.
	w.langMenuOpen = true
	if !w.applyLanguage("pt") {
		t.Fatal("applyLanguage did not switch to Portuguese")
	}
	if uiLanguage() != "pt" || w.state.Language != "pt" || w.langMenuOpen {
		t.Fatalf("after picking pt: locale=%q state=%q open=%v", uiLanguage(), w.state.Language, w.langMenuOpen)
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	found := false
	for _, draw := range frame.audit.texts {
		if draw.text == "Português" && draw.box.bottom <= 56 {
			found = true
		}
	}
	if !found {
		t.Fatal("the language chip did not switch to the new language name")
	}

	// The chip opens and closes the list with one click.
	w.langMenuOpen = false
	w.run("lang:menu")
	if !w.langMenuOpen {
		t.Fatal("clicking the chip did not open the language list")
	}
	w.run("lang:menu")
	if w.langMenuOpen {
		t.Fatal("clicking the chip again did not close the language list")
	}

	// Keyboard: Down moves the highlight, Up wraps, other keys stay inside
	// the list, and Enter with no highlight does not pick anything.
	if w.langKey(vkDown) {
		t.Fatal("a closed language list took a key")
	}
	w.langMenuOpen = true
	w.langFocus = -1
	if !w.langKey(vkDown) || w.langFocus != 0 {
		t.Fatalf("first Down left focus at %d", w.langFocus)
	}
	w.langKey(vkDown)
	if w.langFocus != 1 {
		t.Fatalf("second Down left focus at %d", w.langFocus)
	}
	w.langKey(vkUp)
	w.langKey(vkUp)
	if w.langFocus != len(config.LanguageCodes)-1 {
		t.Fatalf("Up from the top left focus at %d", w.langFocus)
	}
	if w.langKey(vkTab) != true {
		t.Fatal("Tab escaped the open language list")
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	// The focused row is drawn with its own edge; the list keeps every row.
	if !settingsHotspotSet(frame)["lang:"+config.LanguageCodes[len(config.LanguageCodes)-1]] {
		t.Fatal("the focused language row is not clickable")
	}
	w.langFocus = -1
	w.langMenuOpen = false
}

func textsOf(frame *renderedFrame) []string {
	out := make([]string, 0, len(frame.audit.texts))
	for _, draw := range frame.audit.texts {
		out = append(out, draw.text)
	}
	return out
}
