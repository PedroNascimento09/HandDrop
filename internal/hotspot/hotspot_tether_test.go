//go:build windows

package hotspot

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// The sidecar speaks in words, the window speaks in sentences. Both mappings
// are small, and both are the only thing between a PowerShell failure and a
// person reading a useful message.
func TestStateFromScriptMapsEveryWordTheSidecarSends(t *testing.T) {
	cases := map[string]State{
		"on":          On,
		"ON\n":        On,
		" off ":       Off,
		"starting":    Starting,
		"stopping":    Stopping,
		"":            Unavailable,
		"who knows":   Unavailable,
		"unavailable": Unavailable,
	}
	for input, want := range cases {
		if got := stateFromScript(input); got != want {
			t.Errorf("stateFromScript(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestFriendlyTetherErrorNamesTheCause(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("a hotspot is already on"), "already on"},
		{errors.New("The system cannot find any network connection"), "Connect this PC"},
		{errors.New("Access is denied."), "Windows did not allow"},
		{errors.New("acesso negado"), "Windows did not allow"},
		{context.DeadlineExceeded, "too long"},
		{errors.New("something else"), "could not create the direct link"},
	}
	for _, entry := range cases {
		got := friendlyTetherError(entry.err)
		if !strings.Contains(got, entry.want) {
			t.Errorf("friendlyTetherError(%v) = %q; want it to mention %q", entry.err, got, entry.want)
		}
	}
	if got := friendlyTetherError(nil); got != "" {
		t.Errorf("friendlyTetherError(nil) = %q; want an empty note", got)
	}
}

func TestFriendlyNoteFallsBackWhenWindowsSaysNothing(t *testing.T) {
	if got := friendlyNote("   "); got == "" {
		t.Fatal("an empty note must become a sentence")
	}
	if got := friendlyNote("  a real note "); got != "a real note" {
		t.Fatalf("friendlyNote trimmed to %q", got)
	}
}

func TestFirstNonEmptyKeepsTheFirstRealValue(t *testing.T) {
	if got := firstNonEmpty("", "  ", " second ", "third"); got != "second" {
		t.Fatalf("firstNonEmpty = %q; want second", got)
	}
	if got := firstNonEmpty("", " "); got != "" {
		t.Fatalf("firstNonEmpty of blanks = %q; want empty", got)
	}
}
