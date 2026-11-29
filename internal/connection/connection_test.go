package connection

import (
	"encoding/json"
	"testing"
)

func TestDropPhases(t *testing.T) {
	cases := []struct {
		name    string
		scanned bool
		claims  int
		want    State
	}{
		{"untouched code", false, 0, State{Phase: Waiting}},
		{"phone opened the sheet", true, 0, State{Phase: Connected, Transport: Local}},
		{"phone started saving", true, 1, State{Phase: Handoff, Transport: Local}},
	}
	for _, test := range cases {
		if got := Drop(test.scanned, test.claims); got != test.want {
			t.Errorf("%s: Drop(%v, %d) = %#v, want %#v", test.name, test.scanned, test.claims, got, test.want)
		}
	}
}

func TestReceivePhases(t *testing.T) {
	cases := []struct {
		name                         string
		scanned, sending, used, done bool
		want                         State
	}{
		{"untouched code", false, false, false, false, State{Phase: Waiting}},
		{"phone opened the picker", true, false, false, false, State{Phase: Connected, Transport: Local}},
		{"phone is uploading", true, true, false, false, State{Phase: Transferring, Transport: Local}},
		{"files landed", true, false, true, false, State{Phase: Ready, Transport: Local}},
		{"PC committed the files", true, false, true, true, State{Phase: Done, Transport: Local}},
	}
	for _, test := range cases {
		got := Receive(test.scanned, test.sending, test.used, test.done)
		if got != test.want {
			t.Errorf("%s: Receive(%v, %v, %v, %v) = %#v, want %#v",
				test.name, test.scanned, test.sending, test.used, test.done, got, test.want)
		}
	}
}

func TestWaitingHasNoTransport(t *testing.T) {
	encoded, err := json.Marshal(State{Phase: Waiting})
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"phase":"waiting"}` {
		t.Fatalf("waiting state = %s, want no transport field", encoded)
	}
}
