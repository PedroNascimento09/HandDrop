package config

import "testing"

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
