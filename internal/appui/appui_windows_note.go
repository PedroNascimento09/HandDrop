//go:build windows

package appui

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
	"github.com/PedroNascimento09/handdrop/internal/native"
)

// maxNoteRunes is the same bound the server enforces, so the field stops at
// the limit the phone page will actually accept.
const maxNoteRunes = 4000

// cleanNote keeps one newline convention and drops control characters that
// would make the .txt unreadable.
func cleanNote(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r == 0 || r == 0x7f || (r < 0x20 && r != '\n' && r != '\t') {
			return -1
		}
		return r
	}, text)
}

// closeNote puts the card away without sending anything.
func (w *Window) closeNote() {
	w.mu.Lock()
	w.noteOpen = false
	w.noteInput = ""
	w.noteInvalid = false
	w.noteError = ""
	w.noteSending = false
	w.mu.Unlock()
	w.repaint()
}

// pasteNote copies the clipboard into the note field. It is the one-tap path
// for a link, which is what most notes are.
func (w *Window) pasteNote() {
	w.mu.Lock()
	open := w.pane == paneSend && w.noteOpen && !w.noteSending
	w.mu.Unlock()
	if !open {
		return
	}
	text, err := native.ClipboardText()
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil {
		w.noteInvalid = true
		w.noteError = "Could not read the clipboard."
		w.repaint()
		return
	}
	cleaned := cleanNote(text)
	switch {
	case strings.TrimSpace(cleaned) == "":
		w.noteInvalid = true
		w.noteError = "The clipboard is empty."
	case utf8.RuneCountInString(strings.TrimSpace(cleaned)) > maxNoteRunes:
		w.noteInvalid = true
		w.noteError = "The note is too long."
	default:
		w.noteInput = strings.TrimSpace(cleaned)
		w.noteInvalid = false
		w.noteError = ""
	}
	w.repaint()
}

// sendNote turns the typed text into a .txt drop. On success the card closes
// and the open drop replaces the Send sheet with its QR code.
func (w *Window) sendNote() {
	w.mu.Lock()
	if w.pane != paneSend || !w.noteOpen || w.noteSending {
		w.mu.Unlock()
		return
	}
	text := w.noteInput
	switch {
	case strings.TrimSpace(text) == "":
		w.noteInvalid = true
		w.noteError = "Write a note or paste a link first."
		w.mu.Unlock()
		w.repaint()
		return
	case utf8.RuneCountInString(text) > maxNoteRunes:
		w.noteInvalid = true
		w.noteError = "The note is too long."
		w.mu.Unlock()
		w.repaint()
		return
	}
	w.noteSending = true
	w.noteInvalid = false
	w.noteError = ""
	w.mu.Unlock()
	w.repaint()

	go func() {
		_, err := w.post("/api/drop/text", map[string]any{"text": text})
		w.mu.Lock()
		w.noteSending = false
		if err != nil {
			// The server's own refusals are already written for people; any
			// other failure (the server is down, the socket closed) gets the
			// one retry sentence instead of raw transport wording.
			message := err.Error()
			switch message {
			case "Write a note or paste a link first.", "The note is too long.", "Could not read the note.":
			default:
				message = "Could not send the note. Try again."
			}
			w.noteInvalid = true
			w.noteError = message
			w.mu.Unlock()
			w.repaint()
			return
		}
		w.noteOpen = false
		w.noteInput = ""
		w.noteInvalid = false
		w.noteError = ""
		w.notice = "Text ready for your phone."
		w.noticeBad = false
		w.mu.Unlock()
		w.fetch()
		w.repaint()
	}()
}

// copyDiagnostics reads the plain-text support report and puts it on the
// clipboard. The report carries no paths, names or device ids, so it is safe
// to paste into a public issue.
func (w *Window) copyDiagnostics() {
	w.setBusy("Copying diagnostics…")
	go func() {
		var report string
		err := errors.New("diagnostics refused")
		request, requestErr := http.NewRequest(http.MethodGet, w.base+"/api/diagnostics/report", nil)
		if requestErr == nil {
			if response, callErr := localhttp.Client(10 * time.Second).Do(request); callErr == nil {
				body, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
				response.Body.Close()
				switch {
				case readErr != nil:
					err = readErr
				case response.StatusCode >= 300:
				default:
					report = string(body)
					err = nil
				}
			}
		}
		if err == nil {
			err = native.SetClipboardText(report)
		}
		w.mu.Lock()
		w.busy = ""
		if err != nil {
			w.notice = "Could not copy diagnostics."
			w.noticeBad = true
		} else {
			w.notice = "Diagnostics copied to the clipboard."
			w.noticeBad = false
		}
		w.mu.Unlock()
		w.repaint()
	}()
}

// noteDialog is the text-or-link card on the Send pane. One field, one
// primary action, and Paste beside the title: most notes are a link copied a
// second earlier. The card is sized for the minimum window and never grows.
func (w *Window) noteDialog(hdc uintptr, width, height int32, input string, invalid, sending bool, noteError string) {
	const dialogW, dialogH = int32(560), int32(326)
	left := (width - dialogW) / 2
	top := (height - dialogH) / 2
	if left < 16 {
		left = 16
	}
	if top < 16 {
		top = 16
	}
	if left+dialogW > width-16 && width > dialogW+32 {
		left = width - 16 - dialogW
	}
	if top+dialogH > height-16 && height > dialogH+32 {
		top = height - 16 - dialogH
	}
	card := rect{left, top, left + dialogW, top + dialogH}
	w.region("note-dialog", card)
	raisedPanel(hdc, card, paper2, ruleStrong, 18)

	mark := accent
	if invalid {
		mark = bad
	}
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, mark)
	drawText(hdc, "SEND TO PHONE", rect{card.left + 28, card.top + 20, card.right - 92, card.top + 36},
		w.fonts.monoBold, mark, dtSingleLine|dtVCenter|dtNoPrefix)

	// Paste sits beside the title: it is the one action a link needs.
	pasteWide := textWidth(hdc, "Paste", w.fonts.smallBold) + 24
	if pasteWide < 64 {
		pasteWide = 64
	}
	pasteBox := rect{card.right - 28 - pasteWide, card.top + 44, card.right - 28, card.top + 70}
	drawText(hdc, "Text or link", rect{card.left + 28, card.top + 40, pasteBox.left - 12, card.top + 78},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	if !sending {
		w.textButton(hdc, "note:paste", pasteBox, "Paste")
	}

	// The × in the corner is a second way out, like every other card.
	shut := rect{card.right - 42, card.top + 10, card.right - 10, card.top + 42}
	if w.hover == "note:cancel" {
		panel(hdc, shut, paper3, paper3, 16)
	}
	crossMark(hdc, rect{shut.left + 11, shut.top + 11, shut.right - 11, shut.bottom - 11}, ink,
		max32(1, devicePixels(2, gdiZoom)))
	w.hit("note:cancel", shut)

	// The field is a quiet well, not a boxed form control: the text is the
	// hero and the border only turns red when something needs fixing.
	field := rect{card.left + 28, card.top + 92, card.right - 28, card.top + 206}
	border := ruleStrong
	if invalid {
		border = bad
	}
	panel(hdc, field, paper, border, 10)
	content := rect{field.left + 14, field.top + 12, field.right - 14, field.bottom - 12}
	if input == "" {
		drawText(hdc, "Paste a link or type a note…", rect{content.left, content.top, content.right, content.top + 24},
			w.fonts.body, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	} else {
		shown := input
		// Keep the end of a long paragraph in view: that is where typing
		// happens and where the link's last characters live.
		if runes := []rune(shown); len(runes) > 220 {
			shown = "…" + string(runes[len(runes)-216:])
		}
		drawText(hdc, shown+"|", content, w.fonts.body, ink, dtWordBreak|dtNoPrefix)
	}

	hint := "The phone gets a .txt file it can copy in one tap."
	hintInk := muted
	if noteError != "" {
		hint = noteError
		hintInk = bad
	}
	drawText(hdc, hint, rect{card.left + 28, field.bottom + 8, card.right - 28, field.bottom + 26},
		w.fonts.small, hintInk, dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	sendLabel := "Send to phone"
	if sending {
		sendLabel = "SENDING…"
	}
	sendWide := textWidth(hdc, sendLabel, w.fonts.bodyBold) + 36
	if sendWide < 140 {
		sendWide = 140
	}
	cancelWide := textWidth(hdc, "Cancel", w.fonts.bodyBold) + 28
	if cancelWide < 96 {
		cancelWide = 96
	}
	btnTop := card.bottom - 56
	cancelBox := rect{card.right - 28 - cancelWide, btnTop, card.right - 28, btnTop + 32}
	sendBox := rect{cancelBox.left - 10 - sendWide, btnTop, cancelBox.left - 10, btnTop + 32}
	if sending {
		panel(hdc, sendBox, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "SENDING…", rect{sendBox.left, sendBox.top, sendBox.right, sendBox.bottom},
			w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	} else {
		w.button(hdc, "note:send", sendBox, "Send to phone", len([]rune(strings.TrimSpace(input))) > 0)
		w.button(hdc, "note:cancel", cancelBox, "Cancel", false)
	}
}
