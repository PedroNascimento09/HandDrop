//go:build windows

package appui

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The window and the phone pages are the same product in two renderers, so a
// colour that means one thing in tokens.css must not mean something else in
// appui_windows_theme.go. This test reads the stylesheet and compares it with
// the palette the window actually installs, in both rooms.
//
// It is a tolerance, not an equality: the two rooms were tuned by eye and a
// couple of channels differ by design (the window's paper sits a shade deeper
// than the phone's). The point is to catch a drift someone would see — a blue
// accent, a grey rule, a card that stopped being lighter than its page — not
// to freeze a value that was chosen against glass.
const paletteTolerance = 12

// maxChannelDelta is a cheap perceptual stand-in: any single channel moving
// more than the tolerance is the kind of change a person notices.
func maxChannelDelta(a, b [3]uint8) int {
	worst := 0
	for i := 0; i < 3; i++ {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		if d > worst {
			worst = d
		}
	}
	return worst
}

var hexColor = regexp.MustCompile(`^\s*(--[a-z0-9-]+)\s*:\s*#([0-9A-Fa-f]{6})\s*;`)

// cssVars returns every plain hex custom property in one block of the sheet.
func cssVars(t *testing.T, sheet, opening string) map[string]string {
	t.Helper()
	lines := strings.Split(sheet, "\n")
	start := -1
	for i, line := range lines {
		if strings.Contains(line, opening) {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("tokens.css has no %q block", opening)
	}
	depth := 0
	seen := false
	vars := make(map[string]string)
	for _, line := range lines[start:] {
		if match := hexColor.FindStringSubmatch(line); match != nil {
			vars[match[1]] = match[2]
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if strings.Contains(line, "{") {
			seen = true
		}
		if seen && depth <= 0 {
			break
		}
	}
	return vars
}

func parseHex(t *testing.T, value string) [3]uint8 {
	t.Helper()
	number, err := strconv.ParseUint(value, 16, 32)
	if err != nil || len(value) != 6 {
		t.Fatalf("bad colour %q", value)
	}
	return [3]uint8{uint8(number >> 16), uint8(number >> 8), uint8(number)}
}

func TestPaletteMatchesThePhonePages(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "frontend", "tokens.css"))
	if err != nil {
		t.Fatalf("read tokens.css: %v", err)
	}
	sheet := string(raw)

	type pair struct {
		token string
		prop  string
		value func() uintptr
	}
	pairs := []pair{
		{"ink", "--text-1", func() uintptr { return ink }},
		{"inkSoft", "--text-2", func() uintptr { return inkSoft }},
		{"muted", "--text-3", func() uintptr { return muted }},
		{"paper", "--bg", func() uintptr { return paper }},
		{"paper2", "--surface-1", func() uintptr { return paper2 }},
		{"paper3", "--surface-2", func() uintptr { return paper3 }},
		{"accent", "--accent", func() uintptr { return accent }},
		{"accentPress", "--accent-press", func() uintptr { return accentPress }},
		{"bad", "--danger", func() uintptr { return bad }},
	}

	rooms := []struct {
		name  string
		dark  bool
		block string
	}{
		{"light", false, ":root {"},
		{"dark", true, `:root:not([data-theme="light"]) {`},
	}
	for _, room := range rooms {
		applyPalette(room.dark)
		vars := cssVars(t, sheet, room.block)
		for _, item := range pairs {
			hex, ok := vars[item.prop]
			if !ok {
				t.Errorf("%s: tokens.css no longer defines %s", room.name, item.prop)
				continue
			}
			want := parseHex(t, hex)
			got := rgbTriple(item.value())
			if delta := maxChannelDelta(got, want); delta > paletteTolerance {
				t.Errorf("%s: window %s = %02X%02X%02X, tokens.css %s = %s (%d apart)",
					room.name, item.token, got[0], got[1], got[2], item.prop, strings.ToUpper(hex), delta)
			}
		}
	}
	applyPalette(false)
}
