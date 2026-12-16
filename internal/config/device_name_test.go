package config

import (
	"strings"
	"testing"
)

func TestDeviceNameFromKeepsWhatPeopleCallTheComputer(t *testing.T) {
	cases := map[string]string{
		"Pedro-PC":        "Pedro-PC",
		"Pedro-PC.local":  "Pedro-PC",
		"  Sala-3  ":      "Sala-3",
		"DESKTOP-ABC123.": "DESKTOP-ABC123",
		"":                "HandDrop",
		".":               "HandDrop",
	}
	for host, want := range cases {
		if got := deviceNameFrom(host); got != want {
			t.Errorf("deviceNameFrom(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestCleanDeviceNameAcceptsTypedNamesAndRejectsBadOnes(t *testing.T) {
	if got, ok := CleanDeviceName("  Sala de Estar  "); !ok || got != "Sala de Estar" {
		t.Fatalf("CleanDeviceName trimmed = %q ok=%v", got, ok)
	}
	if got, ok := CleanDeviceName("  José's PC  "); !ok || got != "José's PC" {
		t.Fatalf("CleanDeviceName accents = %q ok=%v", got, ok)
	}
	for _, bad := range []string{"", "   ", "Sala\nCozinha", "Sala\tCozinha", strings.Repeat("a", 33)} {
		if _, ok := CleanDeviceName(bad); ok {
			t.Fatalf("CleanDeviceName accepted %q", bad)
		}
	}
}

func TestDeviceNameFromBoundsALongName(t *testing.T) {
	long := ""
	for i := 0; i < 60; i++ {
		long += "a"
	}
	if got := deviceNameFrom(long); len([]rune(got)) != 32 {
		t.Errorf("deviceNameFrom kept %d characters, want 32", len([]rune(got)))
	}
}

func TestTheDefaultNameIsSet(t *testing.T) {
	if got := Default().DeviceName; got == "" {
		t.Fatal("the default device name is empty")
	}
}

func TestNormalizeKeepsAKnownLastPane(t *testing.T) {
	for _, want := range []string{"send", "receive", "settings"} {
		if got := (Config{LastPane: want}).Normalize().LastPane; got != want {
			t.Errorf("Normalize kept %q, want %q", got, want)
		}
	}
	if got := (Config{LastPane: "nowhere"}).Normalize().LastPane; got != "send" {
		t.Errorf("Normalize turned an unknown tab into %q, want send", got)
	}
}
