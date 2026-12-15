package hotspot

import (
	"strings"
	"testing"
)

func TestCredentialsArePrivateAndPhoneFriendly(t *testing.T) {
	first, err := NewCredentials()
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if first.SSID == second.SSID || first.Password == second.Password {
		t.Fatalf("credentials repeated: %#v %#v", first, second)
	}
	if !strings.HasPrefix(first.SSID, "HandDrop-") || len(first.SSID) != len("HandDrop-")+6 {
		t.Fatalf("unexpected SSID %q", first.SSID)
	}
	if len(first.Password) != 16 {
		t.Fatalf("password is %d characters", len(first.Password))
	}
	for _, r := range first.Password {
		if !strings.ContainsRune(alphabet, r) {
			t.Fatalf("phone-hostile character %q in password %q", r, first.Password)
		}
	}
	for _, r := range strings.TrimPrefix(first.SSID, "HandDrop-") {
		if !(r >= 'A' && r <= 'Z') && !(r >= '2' && r <= '7') {
			t.Fatalf("phone-hostile character %q in SSID %q", r, first.SSID)
		}
	}
}

func TestWiFiPayloadIsScannableAndEscaped(t *testing.T) {
	got := WiFiPayload("HandDrop-ABC123", "JuniperLake482")
	want := "WIFI:T:WPA;S:HandDrop-ABC123;P:JuniperLake482;H:false;;"
	if got != want {
		t.Fatalf("payload = %q, want %q", got, want)
	}
	escaped := WiFiPayload(`a;b,c:d"e\f`, "p;w")
	if !strings.Contains(escaped, `S:a\;b\,c\:d\"e\\f`) {
		t.Fatalf("reserved punctuation was not escaped: %q", escaped)
	}
}

func TestDirectBaseRejectsClientControlledAddresses(t *testing.T) {
	for _, address := range []string{"", "not-an-ip", "::1", "127.0.0.1", "example.com"} {
		if _, err := DirectBase(address, 8778); err == nil {
			t.Fatalf("DirectBase(%q) accepted an invalid address", address)
		}
	}
	got, err := DirectBase("192.168.137.1", 8778)
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://192.168.137.1:8778" {
		t.Fatalf("base = %q", got)
	}
}

func TestIsHandDropSSIDRecognisesOnlyItsOwnNetworks(t *testing.T) {
	for _, ssid := range []string{"HandDrop-ABC123", "  HandDrop-ABC123  "} {
		if !IsHandDropSSID(ssid) {
			t.Fatalf("%q was not recognised as a HandDrop network", ssid)
		}
	}
	for _, ssid := range []string{"", "HandDrop", "MyHandDrop-ABC123", "SomeoneElsesPhone"} {
		if IsHandDropSSID(ssid) {
			t.Fatalf("%q was treated as a HandDrop network", ssid)
		}
	}
}

func TestInviteRoundTripsAndRejectsJunk(t *testing.T) {
	invite, err := EncodeInvite(Invite{
		SSID: "HandDrop-ABC123", Password: "JuniperLake482", Host: "192.168.137.1", Port: 8778,
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeInvite("  " + invite + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if decoded.SSID != "HandDrop-ABC123" || decoded.Password != "JuniperLake482" ||
		decoded.Host != "192.168.137.1" || decoded.Port != 8778 {
		t.Fatalf("invite decoded to %+v", decoded)
	}
	for _, bad := range []string{
		"",
		"hello",
		"HDB1|HandDrop-ABC123|short|192.168.137.1|8778",
		"HDB1|OtherNetwork|JuniperLake482|192.168.137.1|8778",
		"HDB1|HandDrop-ABC123|JuniperLake482|not-an-ip|8778",
		"HDB1|HandDrop-ABC123|JuniperLake482|192.168.137.1|99999",
		"HDB1|HandDrop-ABC123|JuniperLake482|192.168.137.1",
		"HDB1|HandDrop-ABC123|bad|pipe|192.168.137.1|8778",
	} {
		if _, err := DecodeInvite(bad); err == nil {
			t.Fatalf("DecodeInvite(%q) accepted junk", bad)
		}
	}
	if _, err := EncodeInvite(Invite{SSID: "HomeWiFi", Password: "JuniperLake482", Host: "192.168.137.1", Port: 8778}); err == nil {
		t.Fatal("EncodeInvite accepted a network HandDrop did not create")
	}
}
