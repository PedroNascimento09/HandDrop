//go:build windows

package appui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func hotspotBox(frame *renderedFrame, id string) (rect, bool) {
	for _, spot := range frame.audit.hotspots {
		if spot.id == id {
			return spot.box, true
		}
	}
	return rect{}, false
}

// The Send sheet keeps its quiet line for the shortcut and gives the right
// end to the text-or-link door: one bordered button, one click, one modal.
func TestSendPaneOpensTheTextCard(t *testing.T) {
	w := proofWindow(paneSend, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	box, ok := hotspotBox(frame, "send:note")
	if !ok {
		t.Fatal("the Send pane has no send:note button")
	}
	if !settingsTextSet(frame)["Send text or link"] {
		t.Fatal("the text-or-link button has no label")
	}
	centreX := box.left + (box.right-box.left)/2
	centreY := box.top + (box.bottom-box.top)/2
	if got := w.hotspotAt(centreX, centreY); got != "send:note" {
		t.Fatalf("a click on the text-or-link button lands on %q", got)
	}

	w.run("send:note")
	if !w.noteOpen {
		t.Fatal("send:note did not open the text card")
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	ids := settingsHotspotSet(frame)
	for _, want := range []string{"note:send", "note:paste", "note:cancel"} {
		if !ids[want] {
			t.Fatalf("the text card never drew %q: %v", want, ids)
		}
	}
	texts := settingsTextSet(frame)
	for _, want := range []string{"SEND TO PHONE", "Text or link", "Paste a link or type a note…", "Paste", "Send to phone"} {
		if !texts[want] {
			t.Fatalf("the text card never wrote %q", want)
		}
	}
}

// Keys reach the field only while the card is open, Backspace removes one
// character, Escape closes without sending, and Enter on an empty field
// explains itself instead of posting a blank note.
func TestNoteFieldTakesKeysAndEscapeCloses(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.typed('x')
	if w.noteInput != "" {
		t.Fatalf("a closed text card collected %q", w.noteInput)
	}
	w.run("send:note")
	w.typed('h')
	w.typed('i')
	w.typed(0)
	w.typed('!')
	if w.noteInput != "h!" {
		t.Fatalf("noteInput = %q, want %q", w.noteInput, "h!")
	}
	// An empty field explains itself instead of posting a blank note.
	w.noteInput = ""
	w.pressed()
	w.mu.Lock()
	invalid, errText, sending := w.noteInvalid, w.noteError, w.noteSending
	w.mu.Unlock()
	if !invalid || errText != "Write a note or paste a link first." || sending {
		t.Fatalf("empty send left invalid=%v error=%q sending=%v", invalid, errText, sending)
	}
	w.typed('x')
	w.mu.Lock()
	invalid, errText = w.noteInvalid, w.noteError
	w.mu.Unlock()
	if invalid || errText != "" {
		t.Fatalf("typing did not clear the error: invalid=%v error=%q", invalid, errText)
	}
	w.cancelled()
	if w.noteOpen || w.noteInput != "" || w.noteInvalid || w.noteError != "" {
		t.Fatalf("Escape left open=%v input=%q invalid=%v error=%q", w.noteOpen, w.noteInput, w.noteInvalid, w.noteError)
	}
}

// Sending posts the note once, closes the card and lets the state poll adopt
// the drop the server created, so the QR replaces the sheet as usual.
func TestNoteSendPostsAndOpensTheDrop(t *testing.T) {
	posted := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/drop/text":
			var body struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			posted <- body.Text
			_, _ = rw.Write([]byte(`{"ok":true,"id":"note1"}`))
		case "/api/state":
			_, _ = rw.Write([]byte(`{"ok":true,"pc":"TEST","onboarded":true,"drop":{"id":"note1","count":1,"summary":{"documents":1},"expiresAt":"2026-12-24T12:00:00Z"}}`))
		default:
			http.NotFound(rw, r)
		}
	}))
	defer server.Close()

	w := proofWindow(paneSend, false)
	w.base, w.fast = server.URL, server.Client()
	w.run("send:note")
	w.typed('h')
	w.typed('i')
	w.pressed()
	select {
	case text := <-posted:
		if text != "hi" {
			t.Fatalf("posted note = %q, want hi", text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("send never posted the note")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w.mu.Lock()
		done := !w.noteOpen && !w.noteSending && w.send != nil && w.send.id == "note1"
		w.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.noteOpen || w.noteInput != "" || w.noteSending {
		t.Fatalf("after send: open=%v input=%q sending=%v", w.noteOpen, w.noteInput, w.noteSending)
	}
	if w.notice != "Text ready for your phone." {
		t.Fatalf("notice = %q", w.notice)
	}
	if w.send == nil || w.send.id != "note1" {
		t.Fatalf("the window did not adopt the note drop: %+v", w.send)
	}
}

// A server refusal stays on the card, marks it red and keeps the typed text
// so the person can shorten it without retyping.
func TestNoteSendRefusalKeepsTheCardOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusBadRequest)
		_, _ = rw.Write([]byte(`{"ok":false,"error":"The note is too long."}`))
	}))
	defer server.Close()

	w := proofWindow(paneSend, false)
	w.base, w.fast = server.URL, server.Client()
	w.run("send:note")
	w.typed('x')
	w.pressed()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w.mu.Lock()
		done := !w.noteSending && w.noteError != ""
		w.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.noteOpen || w.noteInput != "x" || !w.noteInvalid || w.noteError != "The note is too long." {
		t.Fatalf("after refusal: open=%v input=%q invalid=%v error=%q", w.noteOpen, w.noteInput, w.noteInvalid, w.noteError)
	}
}

// The card fits the smallest window at every display scale and speaks the
// chosen language; a long translation moves the buttons, never clips them.
func TestNoteDialogFitsEverySizeAndSpeaksTheChosenLanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	setUILanguage("de")
	w := proofWindow(paneSend, false)
	w.noteOpen = true
	w.noteInput = "https://example.com/um-link-muito-comprido-para-ver-o-campo?x=123"
	for _, size := range proofSizes {
		for _, zoom := range proofZooms {
			frame := proofFrame(t, w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
			name := fmt.Sprintf("%s/%gx", size.name, zoom)
			ids := settingsHotspotSet(frame)
			for _, want := range []string{"note:send", "note:paste", "note:cancel"} {
				if !ids[want] {
					t.Fatalf("%s: the text card has no %q hotspot", name, want)
				}
			}
			for _, draw := range frame.audit.texts {
				box := draw.pixels
				if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
					t.Fatalf("%s: %q is drawn outside the window at %v", name, draw.text, box)
				}
				if !draw.ellipsis && !draw.wraps && draw.width > box.right-box.left+1 {
					t.Fatalf("%s: %q needs %dpx but has %dpx", name, draw.text, draw.width, box.right-box.left)
				}
			}
		}
	}
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := strings.Join(textsOf(frame), "\n")
	for _, want := range []string{"ANS TELEFON SENDEN", "Text oder Link", "Einfügen", "Ans Telefon senden"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("the German card never wrote %q", want)
		}
	}
}
