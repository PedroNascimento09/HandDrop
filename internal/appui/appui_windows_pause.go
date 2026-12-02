//go:build windows

package appui

import (
	"fmt"
	"math"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

// A pause is deliberate, so every surface says so in the same words. While
// hand-offs drain, the pause is still on but the progress is real: hiding it
// would make the window look stuck, and a percentage that falls when one
// direction finishes would be a lie.
const (
	pausedLabel         = "PAUSED"
	pausedFinishing     = "PAUSED · FINISHING"
	pausedDetail        = "New transfers are refused until you resume."
	pausedFinishingHint = "NEW TRANSFERS REFUSED · LET IT FINISH"
	pausedHint          = "RESUME FROM SETTINGS OR THE TRAY"
	pausedTab           = "Paused · new transfers refused"
	pausedToast         = "Transfers paused. New transfers are refused."
)

// pauseState is the aggregate the whole frame and the tray share. It is
// derived from the ledger, never stored as a percentage, so the moment every
// hand-off is done the next frame falls back to plain PAUSED.
type pauseState struct {
	paused   bool
	draining bool
	percent  int
	// drains counts hand-offs still active; episode also counts finished ones
	// retained in the denominator until the pause has no work left.
	drains   int
	episode  int
	progress string
}

type drainEntry struct {
	weight   int
	fraction float64
	progress string
	active   bool
}

// drainLedger keeps the work seen during one paused episode. A hand-off that
// finishes stays in the denominator until every active hand-off is done, so
// removing it can never make the shown percentage fall.
type drainLedger struct {
	entries map[string]drainEntry
}

func derivePause(paused bool, batch *drop, request *request) pauseState {
	var ledger drainLedger
	return ledger.observe(paused, batch, request)
}

func (l *drainLedger) observe(paused bool, batch *drop, request *request) pauseState {
	if !paused {
		l.entries = nil
		return pauseState{}
	}
	if l.entries == nil {
		l.entries = make(map[string]drainEntry, 2)
	}

	seen := make(map[string]bool, 2)
	if entry, ok := dropDrain(batch); ok {
		key := "send:" + batch.id
		previous, tracked := l.entries[key]
		// A finished hand-off that was never part of this pause is not work
		// this pause made. Only active ones or already-tracked ones join.
		if tracked || entry.active {
			if tracked && entry.fraction < previous.fraction {
				entry.fraction, entry.progress = previous.fraction, previous.progress
			}
			l.entries[key] = entry
			seen[key] = true
		}
	}
	if entry, ok := requestDrain(request); ok {
		key := "receive:" + request.id
		previous, tracked := l.entries[key]
		if tracked || entry.active {
			if tracked && entry.fraction < previous.fraction {
				entry.fraction, entry.progress = previous.fraction, previous.progress
			}
			l.entries[key] = entry
			seen[key] = true
		}
	}

	for key, entry := range l.entries {
		if !seen[key] {
			// The hand-off went away (completed, expired or cleared). Its
			// completed work stays in the ledger, but it no longer keeps the
			// pause in the draining state.
			entry.active = false
			l.entries[key] = entry
		}
	}

	active, drains := false, 0
	weight, completed := 0, 0.0
	for _, entry := range l.entries {
		active = active || entry.active
		if entry.active {
			drains++
		}
		weight += entry.weight
		completed += float64(entry.weight) * entry.fraction
	}
	if !active || weight == 0 {
		l.entries = nil
		return pauseState{paused: true}
	}

	state := pauseState{
		paused:   true,
		draining: true,
		percent:  clampPercent(int(math.Round(completed / float64(weight) * 100))),
		drains:   drains,
		episode:  len(l.entries),
	}
	if len(l.entries) == 1 {
		for _, entry := range l.entries {
			state.progress = entry.progress
		}
	}
	return state
}

// dropDrain describes the PC→phone work still moving. A code waiting to be
// scanned is not a drain; a finished one is complete work for this episode.
func dropDrain(batch *drop) (drainEntry, bool) {
	if batch == nil || !batch.scanned {
		return drainEntry{}, false
	}
	started := batch.done || batch.sent > 0 || batch.claims > 0 || batch.total > 0
	if !started {
		return drainEntry{}, false
	}
	weight := batch.count
	if weight < 1 {
		weight = 1
	}
	fraction := 0.0
	progress := "starting"
	switch {
	case batch.done:
		fraction = 1
	case batch.total > 0:
		fraction = float64(batch.sent) / float64(batch.total)
	case batch.count > 0:
		fraction = float64(batch.claims) / float64(batch.count)
	}
	if batch.done {
		progress = "hand-off complete"
	} else if batch.total > 0 && batch.sent > 0 {
		progress = fmt.Sprintf("%d%% transferred", clampPercent(int(math.Round(fraction*100))))
	} else if batch.count > 0 && batch.claims > 0 {
		progress = fmt.Sprintf("%d of %d photos saved", batch.claims, batch.count)
	}
	if fraction > 1 {
		fraction = 1
	}
	return drainEntry{
		weight: weight, fraction: fraction, progress: progress,
		active: !batch.done,
	}, true
}

// requestDrain describes the phone→PC upload still moving. Landed files over
// the promised count is the real progress the receive endpoint exposes.
func requestDrain(request *request) (drainEntry, bool) {
	if request == nil {
		return drainEntry{}, false
	}
	active := request.state == "sending"
	if !active && len(request.files) == 0 && request.count <= 0 {
		return drainEntry{}, false
	}

	landed := len(request.files)
	// Files stay hidden until Finish; the staged count is the live progress
	// the receive endpoint exposes while the phone is still uploading.
	if active && request.uploaded > landed {
		landed = request.uploaded
	}
	weight := request.count
	if weight > 0 && landed > weight {
		landed = weight
	}
	if weight <= 0 {
		// An old phone did not declare its batch size. Keep the direction
		// active without pretending one file is the whole batch.
		weight = 1
		landed = 0
	}
	fraction := float64(landed) / float64(weight)
	progress := fmt.Sprintf("%d of %d photos landed", landed, weight)
	if active && request.count <= 0 {
		progress = "receiving photos"
	}
	if !active {
		// The upload finished; its work is complete even if the files still
		// wait for Save on this PC.
		fraction = 1
	}
	return drainEntry{
		weight: weight, fraction: fraction, progress: progress,
		active: active,
	}, true
}

// needsMinimizedPoll keeps the cheap minimized path only while there is
// nothing to watch. A paused drain is the exception: its percentage has to
// reach the tray and clear itself when the last file lands.
func needsMinimizedPoll(paused bool, batch *drop, request *request) bool {
	return request != nil || (paused && derivePause(true, batch, nil).draining)
}

// cloneDrop and cloneRequest freeze one instant for the painter. Their slices
// are copied by header; the pointed-to elements are never mutated in place.
func cloneDrop(source *drop) *drop {
	if source == nil {
		return nil
	}
	copy := *source
	return &copy
}

func cloneRequest(source *request) *request {
	if source == nil {
		return nil
	}
	copy := *source
	copy.files = append([]receiveFile(nil), source.files...)
	copy.thumbs = append([]*frame(nil), source.thumbs...)
	return &copy
}

// pauseStateLocked folds the current hand-offs into this window's episode.
// The caller holds w.mu.
func (w *Window) pauseStateLocked() pauseState {
	return w.pauseLedger.observe(w.state.Paused, w.send, w.receive)
}

// publishPause mirrors the derived state to the tray, which paints outside
// this window. Called after every fetch, including the cheap 304 path.
func (w *Window) publishPause() {
	w.mu.Lock()
	pause := w.pauseStateLocked()
	w.mu.Unlock()
	native.SetPauseStatus(pause.paused, pause.draining, pause.percent, pause.drains)
	// The phone page cannot see this process's ledger directly. Publish the
	// same derived line to the loopback server so /r can render it verbatim;
	// this is a write after an existing state fetch, not a new poll.
	go w.postPauseReport(pause)
}

// pauseReport is what the phone reads. The line is produced by the same
// pauseTabLine used by the desktop tab, so the two surfaces cannot invent
// separate wording or percentages.
type pauseReport struct {
	Paused   bool   `json:"paused"`
	Draining bool   `json:"draining"`
	Percent  int    `json:"percent"`
	Drains   int    `json:"drains"`
	Episode  int    `json:"episode"`
	Line     string `json:"line"`
	Seq      uint64 `json:"seq"`
}

func (report pauseReport) sameState(other pauseReport) bool {
	report.Seq, other.Seq = 0, 0
	return report == other
}

func (w *Window) postPauseReport(pause pauseState) {
	w.mu.Lock()
	w.pauseSeq++
	report := pauseReport{
		Paused: pause.paused, Draining: pause.draining, Percent: pause.percent,
		Drains: pause.drains, Episode: pause.episode, Line: pauseTabLine(pause),
		Seq: w.pauseSeq,
	}
	if w.pausePosted && w.lastPauseReport.sameState(report) {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()

	w.pausePostMu.Lock()
	defer w.pausePostMu.Unlock()
	// A newer report may have won while this one waited for the network. The
	// server also rejects an older Seq, so a late write cannot move backward.
	w.mu.Lock()
	if w.pausePosted && w.lastPauseReport.sameState(report) {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	if _, err := w.postTimeout("/api/pause-report", report, 2*time.Second); err != nil {
		return
	}
	w.mu.Lock()
	if !w.pausePosted || report.Seq >= w.lastPauseReport.Seq {
		w.lastPauseReport = report
		w.pausePosted = true
	}
	w.mu.Unlock()
}

func clampPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// connectionStatus is the last word before the strip is painted. It replaces
// the phase as a whole, so a paused strip can never carry the normal phase's
// percentage by accident.
func connectionStatus(view connectionView, hint string, pause pauseState) (connectionView, string) {
	if !pause.paused {
		return view, hint
	}
	if pause.draining {
		detail := fmt.Sprintf("Finishing %d %s · %d%% of the work done.",
			pause.drains, plural(pause.drains, "hand-off", "hand-offs"), pause.percent)
		if pause.drains == 1 && pause.episode == 1 {
			detail = fmt.Sprintf("Finishing the current hand-off · %s.", pause.progress)
		}
		return connectionView{label: pausedFinishing, detail: detail, paused: true}, pausedFinishingHint
	}
	return connectionView{label: pausedLabel, detail: pausedDetail, paused: true}, pausedHint
}

func pauseSettingHint(pause pauseState) string {
	switch {
	case pause.draining && pause.drains > 1:
		return fmt.Sprintf("Paused. Finishing %d hand-offs (%d%%); new transfers are refused.", pause.drains, pause.percent)
	case pause.draining && pause.episode > 1:
		return fmt.Sprintf("Paused. Finishing 1 hand-off (%d%%); new transfers are refused.", pause.percent)
	case pause.draining:
		return fmt.Sprintf("Paused. Finishing hand-off (%d%%); new transfers are refused.", pause.percent)
	case pause.paused:
		return "Paused. New transfers are refused until you turn this off."
	default:
		return "Refuse new batches until you turn this off."
	}
}

func pauseTabLine(pause pauseState) string {
	switch {
	case pause.draining && pause.drains > 1:
		return fmt.Sprintf("Paused · finishing %d hand-offs · %d%%", pause.drains, pause.percent)
	case pause.draining && pause.episode > 1:
		return fmt.Sprintf("Paused · finishing 1 hand-off · %d%%", pause.percent)
	case pause.draining:
		return fmt.Sprintf("Paused · finishing hand-off · %d%%", pause.percent)
	case pause.paused:
		return pausedTab
	default:
		return ""
	}
}
