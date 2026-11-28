package pinauth

import "testing"

func TestHashVerifyAndReject(t *testing.T) {
	salt, hash, err := Hash("314159")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if salt == "" || hash == "" {
		t.Fatal("hash returned an empty value")
	}
	if !Verify("314159", salt, hash) {
		t.Fatal("the correct PIN did not verify")
	}
	if Verify("000000", salt, hash) {
		t.Fatal("a wrong PIN verified")
	}
	if Verify("314159", "not-base64", hash) || Verify("314159", salt, "wrong") {
		t.Fatal("malformed stored values verified")
	}
}

func TestValidPIN(t *testing.T) {
	for _, pin := range []string{"000000", "123456", "999999"} {
		if !Valid(pin) {
			t.Fatalf("%q should be valid", pin)
		}
	}
	for _, pin := range []string{"", "12345", "1234567", "12345a"} {
		if Valid(pin) {
			t.Fatalf("%q should be invalid", pin)
		}
	}
}
