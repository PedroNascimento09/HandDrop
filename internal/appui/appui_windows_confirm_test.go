//go:build windows

package appui

import (
	"testing"
	"time"
)

// TestConfirmationDialogDrawsBothExitsAndChangesNothing: every destructive
// action opens the one modal first. Cancel and the corner X are the way back,
// and neither the phone nor the drop is touched until confirm:yes.
func TestConfirmationDialogDrawsBothExitsAndChangesNothing(t *testing.T) {
	w := proofWindow(paneSettings, true)
	if w.confirm != nil {
		t.Fatal("a fresh window already has a confirmation open")
	}
	w.run("pair:p1")
	if w.confirm == nil || w.confirm.Kind != "pair" || w.confirm.Target != "p1" {
		t.Fatalf("Forget did not open the pair confirmation: %#v", w.confirm)
	}
	if len(w.state.Pairs) != 1 {
		t.Fatalf("the pair was removed before confirmation: %d", len(w.state.Pairs))
	}

	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	for _, want := range []string{"PLEASE CONFIRM", "Forget Pixel 8?", "Keep phone", "Forget phone"} {
		if !texts[want] {
			t.Fatalf("the confirmation never drew %q: %v", want, texts)
		}
	}
	ids := settingsHotspotSet(frame)
	for _, want := range []string{"confirm:yes", "confirm:no"} {
		if !ids[want] {
			t.Fatalf("the confirmation has no %q exit: %v", want, ids)
		}
	}

	w.run("confirm:no")
	if w.confirm != nil {
		t.Fatal("Keep did not close the confirmation")
	}
	if len(w.state.Pairs) != 1 {
		t.Fatalf("Keep changed the pairs: %d", len(w.state.Pairs))
	}

	// Escape is the same exit as Keep: it must close the slip, not the pane.
	w.run("pair:p1")
	w.cancelled()
	if w.confirm != nil {
		t.Fatal("Escape left the confirmation open")
	}
	if len(w.state.Pairs) != 1 {
		t.Fatalf("Escape changed the pairs: %d", len(w.state.Pairs))
	}
}

// TestEmptyArrivalsHasNoDeadClearAction: Open folder is useful with an empty
// list; Clear is not, so it must not be drawn until there is something to clear.
func TestEmptyArrivalsHasNoDeadClearAction(t *testing.T) {
	empty := proofFrame(t, proofWindow(paneSend, false), 1000, 680, 1)
	if settingsHotspotSet(empty)["received:clear"] {
		t.Fatal("an empty arrivals card still offers Clear")
	}
	populated := proofWindow(paneSend, true)
	populated.send = nil // the live-drop card has no arrivals card below it
	full := proofFrame(t, populated, 1000, 680, 1)
	if !settingsHotspotSet(full)["received:clear"] {
		t.Fatal("a populated arrivals card lost its Clear action")
	}
}

// TestStartReceiveIgnoresASecondClick: the first call owns the busy slot; a
// second click must not create a second code.
func TestStartReceiveIgnoresASecondClick(t *testing.T) {
	w := proofWindow(paneReceive, false)
	w.busy = "Creating a code…"
	w.startReceive()
	if w.receive != nil {
		t.Fatal("a second Generate click created another code")
	}
}

// TestDestructivePanesAskFirst covers the other irreversible actions: discarding
// a PC drop, cancelling a receive with staged photos, discarding those photos,
// clearing arrivals and changing an existing PIN. Each one has to open the modal
// without mutating the live state.
func TestDestructivePanesAskFirst(t *testing.T) {
	cases := []struct {
		name string
		w    *Window
		run  string
		kind string
	}{
		{"drop", proofWindow(paneSend, true), "send:reset", "send-reset"},
		{"receive-discard", proofWindow(paneReceive, true), "receive:discard", "receive-discard"},
		{"receive-cancel", proofWindow(paneReceive, true), "receive:cancel", "receive-cancel"},
		{"arrivals", proofWindow(paneSend, true), "received:clear", "received-clear"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.w.run(tc.run)
			if tc.w.confirm == nil || tc.w.confirm.Kind != tc.kind {
				t.Fatalf("%s opened %#v, want kind %q", tc.run, tc.w.confirm, tc.kind)
			}
			if tc.w.send == nil && tc.kind == "send-reset" {
				t.Fatal("the drop was mutated before confirmation")
			}
			if tc.w.receive == nil && (tc.kind == "receive-discard" || tc.kind == "receive-cancel") {
				t.Fatal("the receive was mutated before confirmation")
			}
			if len(tc.w.state.Received) == 0 && tc.kind == "received-clear" {
				t.Fatal("the arrivals were cleared before confirmation")
			}
			tc.w.run("confirm:no")
			if tc.w.confirm != nil {
				t.Fatal("Keep did not close the confirmation")
			}
		})
	}

	pin := proofWindow(paneSettings, true)
	pin.pinEditing = true
	pin.pin = "654321"
	pin.run("settings:pin")
	if pin.confirm == nil || pin.confirm.Kind != "pin" || pin.confirm.Target != "654321" {
		t.Fatalf("a PIN change skipped the confirmation: %#v", pin.confirm)
	}
	if len(pin.state.Pairs) != 1 {
		t.Fatal("the PIN confirmation already changed the phone state")
	}
	pin.run("confirm:no")
	if pin.confirm != nil || !pin.pinEditing || pin.pin != "654321" {
		t.Fatalf("Keep did not return to the PIN editor: %#v editing=%v pin=%q", pin.confirm, pin.pinEditing, pin.pin)
	}
}

// TestFlashNoticeDisappearsAndANewerOneSurvives: receipts leave on their own,
// but a receipt posted later must not be erased by the older timer.
func TestFlashNoticeDisappearsAndANewerOneSurvives(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.flashNoticeFor("Saved to your PC.", 5*time.Millisecond)
	if w.notice != "Saved to your PC." {
		t.Fatalf("receipt = %q", w.notice)
	}
	time.Sleep(25 * time.Millisecond)
	if w.notice != "" {
		t.Fatalf("old receipt did not disappear: %q", w.notice)
	}

	w.flashNoticeFor("old", 5*time.Millisecond)
	w.flashNoticeFor("new", time.Second)
	time.Sleep(25 * time.Millisecond)
	if w.notice != "new" {
		t.Fatalf("the older timer erased the newer receipt: %q", w.notice)
	}
}

// TestANewDropDoesNotSilentlyReplaceALiveOne: a second drop would strand the
// phone link whose card just disappeared. The old batch has to be discarded
// deliberately first.
func TestANewDropDoesNotSilentlyReplaceALiveOne(t *testing.T) {
	w := proofWindow(paneSend, true)
	live := w.send
	w.deliver([]string{"second.jpg"})
	if w.send != live {
		t.Fatal("a second drop replaced the live one")
	}
	if !w.noticeBad || w.notice == "" {
		t.Fatalf("replacing a live drop was silent: %q", w.notice)
	}
}
