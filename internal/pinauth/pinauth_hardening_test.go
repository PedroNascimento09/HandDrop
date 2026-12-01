package pinauth

import "testing"

// A PIN is the only thing standing between a stranger on the Wi-Fi and the
// folder, so every value that is not exactly six digits must be refused at
// the door rather than hashed into something weaker.
func TestHashRejectsAnythingButSixDigits(t *testing.T) {
	for _, pin := range []string{"", "1", "12345", "1234567", "12345a", " 12345", "123 45", "１２３４５６", "abcdef"} {
		salt, hash, err := Hash(pin)
		if err == nil {
			t.Fatalf("Hash(%q) accepted a value that is not six digits", pin)
		}
		if salt != "" || hash != "" {
			t.Fatalf("Hash(%q) returned material alongside its error", pin)
		}
	}
}

// Verify is given whatever sits in config.json. A pair that was truncated, or
// written by something else, must fail closed instead of panicking or
// comparing a short key.
func TestVerifyFailsClosedOnMalformedStoredValues(t *testing.T) {
	salt, hash, err := Hash("123456")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !Verify("123456", salt, hash) {
		t.Fatal("a freshly stored PIN did not verify")
	}

	cases := []struct {
		name       string
		salt, hash string
	}{
		{"empty salt", "", hash},
		{"empty hash", salt, ""},
		{"both empty", "", ""},
		{"salt is not base64", "!!!!", hash},
		{"hash is not base64", salt, "!!!!"},
		{"salt too short", "AAAA", hash},
		{"hash truncated", salt, hash[:8]},
		{"hash is the salt", salt, salt},
	}
	for _, c := range cases {
		if Verify("123456", c.salt, c.hash) {
			t.Fatalf("%s: Verify accepted a malformed stored pair", c.name)
		}
	}

	if Verify("654321", salt, hash) {
		t.Fatal("Verify accepted the wrong PIN")
	}
}

// WellFormed gates whether a persisted PIN is trusted at startup. Accepting a
// short or undecodable pair would mean starting with a lock that is not a lock.
func TestWellFormedOnlyAcceptsARealSaltAndKey(t *testing.T) {
	salt, hash, err := Hash("123456")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !WellFormed(salt, hash) {
		t.Fatal("WellFormed rejected a pair Hash just produced")
	}

	bad := []struct {
		name       string
		salt, hash string
	}{
		{"empty", "", ""},
		{"no hash", salt, ""},
		{"no salt", "", hash},
		{"garbage salt", "!!", hash},
		{"garbage hash", salt, "!!"},
		{"short salt", "AAAA", hash},
		{"short hash", salt, "AAAA"},
		{"swapped order", hash, salt},
	}
	for _, c := range bad {
		if WellFormed(c.salt, c.hash) {
			t.Fatalf("%s: WellFormed accepted a pair it cannot verify", c.name)
		}
	}

	// Same shape, different bytes: well formed, but not this PIN. The two
	// checks answer different questions and must not collapse into one.
	otherSalt, otherHash, err := Hash("654321")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !WellFormed(otherSalt, otherHash) {
		t.Fatal("WellFormed rejected a second valid pair")
	}
	if Verify("123456", otherSalt, otherHash) {
		t.Fatal("Verify accepted a PIN against another PIN's salt")
	}
}
