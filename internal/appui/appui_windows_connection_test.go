//go:build windows

package appui

import "testing"

func TestDropConnectionViewFollowsTheCode(t *testing.T) {
	cases := []struct {
		name  string
		batch *drop
		label string
		live  bool
	}{
		{"waiting", &drop{expires: clock()}, "READY TO CONNECT", false},
		{"scanned", &drop{scanned: true}, "CONNECTED · LOCAL NETWORK", true},
		{"saving", &drop{scanned: true, claims: 1}, "HANDING OFF", true},
		{"hotspot", &drop{scanned: true, connection: connectionInfo{Phase: "connected", Transport: "hotspot"}},
			"CONNECTED · HANDDROP HOTSPOT", true},
		{"delivered", &drop{scanned: true, claims: 1, done: true,
			connection: connectionInfo{Phase: "done", Transport: "hotspot"}}, "READY ON PHONE", true},
		{"transferring", &drop{scanned: true, claims: 1, sent: 50, total: 100,
			connection: connectionInfo{Phase: "handoff", Transport: "hotspot"}}, "HANDING OFF", true},
	}
	for _, test := range cases {
		view := dropConnectionView(test.batch)
		if view.label != test.label || view.live != test.live {
			t.Errorf("%s: view = %#v, want label %q live %v", test.name, view, test.label, test.live)
		}
	}
	if view := dropConnectionView(&drop{scanned: true, claims: 1, sent: 50, total: 100,
		connection: connectionInfo{Phase: "handoff", Transport: "hotspot"}}); view.detail != "50% transferred to your phone." {
		t.Fatalf("progress detail = %q", view.detail)
	}
}

func TestReceiveConnectionViewFollowsTheFiles(t *testing.T) {
	cases := []struct {
		name    string
		request *request
		label   string
		live    bool
	}{
		{"waiting", &request{}, "READY TO CONNECT", false},
		{"picker open", &request{scanned: true}, "CONNECTED · LOCAL NETWORK", true},
		{"uploading", &request{scanned: true, state: "sending"}, "RECEIVING PHOTOS", true},
		{"landed", &request{scanned: true, state: "pending"}, "PHOTOS RECEIVED", true},
		{"landed without a state field", &request{files: []receiveFile{{Name: "one.jpg"}}}, "PHOTOS RECEIVED", true},
		{"committed", &request{scanned: true, state: "done"}, "SAVED ON THIS PC", true},
	}
	for _, test := range cases {
		view := receiveConnectionView(test.request)
		if view.label != test.label || view.live != test.live {
			t.Errorf("%s: view = %#v, want label %q live %v", test.name, view, test.label, test.live)
		}
	}
}

func TestConnectionHintsDoNotShowALongGraceCountdown(t *testing.T) {
	now := clock()
	if hint := dropConnectionHint(&drop{expires: now, scanned: true}); hint != "KEEP THE PHONE PAGE OPEN UNTIL SAVED" {
		t.Fatalf("scanned drop hint = %q", hint)
	}
	if hint := dropConnectionHint(&drop{scanned: true, claims: 2, count: 3}); hint != "2 OF 3 SAVED" {
		t.Fatalf("partly saved drop hint = %q", hint)
	}
	if hint := dropConnectionHint(&drop{scanned: true, claims: 1, done: true}); hint != "HAND-OFF COMPLETE" {
		t.Fatalf("delivered drop hint = %q", hint)
	}
	if hint := receiveConnectionHint(&request{state: "pending"}); hint != "SAVE OR IGNORE ON THIS PC" {
		t.Fatalf("landed receive hint = %q", hint)
	}
	if hint := receiveConnectionHint(&request{scanned: true}); hint != "CHOOSE PHOTOS ON YOUR PHONE" {
		t.Fatalf("open receive hint = %q", hint)
	}
}
