//go:build windows

package appui

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

// PC to PC in the window: nearby PCs, the multi-PC chooser, the send action,
// the incoming offer card and the small text that says what a batch carries.

type peerInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	IP      string `json:"ip"`
	URL     string `json:"url"`
	Paired  bool   `json:"paired"`
	Link    bool   `json:"link"`
	Manual  bool   `json:"manual"`
	Offline bool   `json:"offline"`
}

type offerFileMeta struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Type string `json:"type"`
	Rel  string `json:"rel"`
}

type beamOffer struct {
	ID        string          `json:"id"`
	FromName  string          `json:"fromName"`
	FromID    string          `json:"fromId"`
	State     string          `json:"state"`
	Count     int             `json:"count"`
	Total     int64           `json:"total"`
	Files     []offerFileMeta `json:"files"`
	ExpiresAt time.Time       `json:"expiresAt"`
}

type outboundBeam struct {
	ID       string `json:"id"`
	DropID   string `json:"dropId"`
	PeerID   string `json:"peerId"`
	PeerName string `json:"peerName"`
	State    string `json:"state"`
	Sent     int64  `json:"sent"`
	Total    int64  `json:"total"`
	Error    string `json:"error"`
}

type beamLinkInfo struct {
	Joined   bool   `json:"joined"`
	SSID     string `json:"ssid"`
	HostName string `json:"hostName"`
	HostURL  string `json:"hostUrl"`
}

type beamState struct {
	Self     string         `json:"self"`
	Peers    []peerInfo     `json:"peers"`
	Offers   []beamOffer    `json:"offers"`
	Outbound []outboundBeam `json:"outbound"`
	Link     *beamLinkInfo  `json:"link"`
}

// dropSummary mirrors the server's count of each kind in an open drop.
type dropSummary struct {
	Photos    int    `json:"photos"`
	Videos    int    `json:"videos"`
	Audio     int    `json:"audio"`
	Documents int    `json:"documents"`
	Archives  int    `json:"archives"`
	Other     int    `json:"other"`
	Folders   int    `json:"folders"`
	Folder    string `json:"folder"`
}

const beamPickerPageSize = 5

func firstPendingOffer(beam beamState) *beamOffer {
	for i := range beam.Offers {
		if beam.Offers[i].State == "pending" {
			offer := beam.Offers[i]
			return &offer
		}
	}
	return nil
}

// forgetBeamPeer drops a paired PC: the next send to it asks for Accept
// again, and an offline entry disappears from the nearby list.
func (w *Window) forgetBeamPeer(peerID string) {
	peerID = strings.TrimSpace(peerID)
	if peerID == "" {
		return
	}
	if _, err := w.postTimeout("/api/beam/forget", map[string]string{"peerId": peerID}, 10*time.Second); err != nil {
		w.setError("Could not forget that PC.")
		return
	}
	w.fetch()
	w.repaint()
}

// addBeamPeer reads the other PC's address from the clipboard and asks the
// server to probe it and list the PC. It is the way in when automatic
// discovery is off on this network.
func (w *Window) addBeamPeer() {
	w.mu.Lock()
	busy := w.busy != ""
	w.mu.Unlock()
	if busy {
		return
	}
	address, err := native.ClipboardText()
	address = strings.TrimSpace(address)
	if err != nil || address == "" {
		w.setError("No PC address on the clipboard.")
		w.repaint()
		return
	}
	w.setBusy("Working…")
	go func() {
		_, err := w.postTimeout("/api/peers/add", map[string]string{"address": address}, 12*time.Second)
		w.mu.Lock()
		w.busy = ""
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		} else {
			w.setNotice("PC added. Pick it on the list.")
		}
		w.fetch()
		w.repaint()
	}()
}

func (w *Window) pendingBeamOffer() *beamOffer {
	w.mu.Lock()
	defer w.mu.Unlock()
	return firstPendingOffer(w.state.Beam)
}

func (w *Window) beamPickerOpen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.beamPicker
}

func (w *Window) beamLinkOpen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.beamLink
}

// describeSummary turns the counts into one honest line: "5 photos · 1 video",
// "1 ZIP archive", "Folder “Trip” · 12 photos". The window never guesses from
// the first file alone.
func describeSummary(sum dropSummary) string {
	type part struct {
		n         int
		one, many string
	}
	parts := []part{
		{sum.Photos, "photo", "photos"},
		{sum.Videos, "video", "videos"},
		{sum.Audio, "audio file", "audio files"},
		{sum.Documents, "document", "documents"},
		{sum.Archives, "ZIP archive", "ZIP archives"},
		{sum.Other, "file", "files"},
	}
	out := make([]string, 0, len(parts)+1)
	if sum.Folders == 1 && sum.Folder != "" {
		out = append(out, "Folder “"+sum.Folder+"”")
	} else if sum.Folders > 1 {
		out = append(out, fmt.Sprintf("%d folders", sum.Folders))
	}
	for _, item := range parts {
		if item.n > 0 {
			out = append(out, fmt.Sprintf("%d %s", item.n, plural(item.n, item.one, item.many)))
		}
	}
	return strings.Join(out, " · ")
}

func classifyName(name, kind string) string {
	lower := strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(lower))
	switch {
	case strings.HasPrefix(strings.ToLower(kind), "image/") || isAnyExt(ext, ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".avif", ".bmp", ".tif", ".tiff"):
		return "photo"
	case strings.HasPrefix(strings.ToLower(kind), "video/") || isAnyExt(ext, ".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v"):
		return "video"
	case strings.HasPrefix(strings.ToLower(kind), "audio/") || isAnyExt(ext, ".mp3", ".m4a", ".wav", ".flac", ".ogg", ".aac"):
		return "audio"
	case isAnyExt(ext, ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz"):
		return "archive"
	case isAnyExt(ext, ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".csv", ".md", ".rtf", ".odt", ".ods", ".odp", ".json", ".xml"):
		return "document"
	}
	return "other"
}

func isAnyExt(ext string, options ...string) bool {
	for _, option := range options {
		if ext == option {
			return true
		}
	}
	return false
}

func describeOfferFiles(files []offerFileMeta) string {
	var sum dropSummary
	roots := make(map[string]bool)
	for _, file := range files {
		if file.Rel != "" {
			root := strings.SplitN(filepath.ToSlash(file.Rel), "/", 2)[0]
			if root != "" {
				roots[root] = true
			}
		}
		switch classifyName(file.Name, file.Type) {
		case "photo":
			sum.Photos++
		case "video":
			sum.Videos++
		case "audio":
			sum.Audio++
		case "archive":
			sum.Archives++
		case "document":
			sum.Documents++
		default:
			sum.Other++
		}
	}
	sum.Folders = len(roots)
	if len(roots) == 1 {
		for root := range roots {
			sum.Folder = root
		}
	}
	return describeSummary(sum)
}

// fitText trims with an ellipsis until the string fits the box it was given.
// The layout audit requires drawn text to fit its rectangle, and a dynamic
// name or composition has no fixed width to design around.
func fitText(hdc uintptr, text string, font syscall.Handle, maxWidth int32) string {
	if maxWidth <= 0 || text == "" {
		return ""
	}
	if textWidth(hdc, text, font) <= maxWidth {
		return text
	}
	runes := []rune(text)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		candidate := strings.TrimRight(string(runes), " ") + "…"
		if textWidth(hdc, candidate, font) <= maxWidth {
			return candidate
		}
	}
	if textWidth(hdc, "…", font) <= maxWidth {
		return "…"
	}
	return ""
}

// peerRowText is the label under a nearby PC. A PC that came from the saved
// list (offline or added by address) also shows its address, so the person
// knows which route the send will take.
func peerRowText(peer peerInfo, peers []peerInfo) string {
	label := peerChipText(peer, peers)
	if (peer.Manual || peer.Offline) && peer.IP != "" && !strings.Contains(label, peer.IP) {
		label += " · " + peer.IP
	}
	return label
}

// peerChipText adds the network address only when two PCs share a name, so
// one chip per PC stays readable and identical names never look like one PC.
func peerChipText(peer peerInfo, peers []peerInfo) string {
	label := peer.Name
	if peer.IP == "" {
		return label
	}
	same := 0
	for _, other := range peers {
		if strings.EqualFold(strings.TrimSpace(other.Name), strings.TrimSpace(peer.Name)) {
			same++
		}
	}
	if same > 1 {
		label += " · " + peer.IP
	}
	return label
}

// drawTick paints a check mark in a small box, used by the PC chooser.
func drawTick(hdc uintptr, box rect, color uintptr, width int32) {
	pen := penFor(color, width)
	previous, _, _ := procSelectObject.Call(hdc, pen)
	pixels := deviceRect(box)
	dx := pixels.right - pixels.left
	dy := pixels.bottom - pixels.top
	procMoveToEx.Call(hdc, uintptr(pixels.left), uintptr(pixels.top+dy*45/100), 0)
	procLineTo.Call(hdc, uintptr(pixels.left+dx*38/100), uintptr(pixels.top+dy*80/100))
	procLineTo.Call(hdc, uintptr(pixels.right), uintptr(pixels.top+dy*20/100))
	procSelectObject.Call(hdc, previous)
}

// beamOfferDialog is the one question a PC-to-PC transfer asks: an unknown PC
// wants to send files. Accept pairs it, so the same PC never asks again.
func (w *Window) beamOfferDialog(hdc uintptr, width, height int32, offer beamOffer, busy string, receiveFolder string) {
	const cardW, cardH = int32(440), int32(326)
	left := (width - cardW) / 2
	if left < 16 {
		left = 16
	}
	top := (height - cardH) / 2
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + cardW, top + cardH}
	w.region("beam-dialog", card)
	raisedPanel(hdc, card, paper2, accentSoft, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)

	innerW := cardW - 52
	drawText(hdc, "PC TO PC · INCOMING", rect{card.left + 26, card.top + 18, card.right - 26, card.top + 34},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	title := fitText(hdc, offer.FromName, w.fonts.display, innerW)
	drawText(hdc, title, rect{card.left + 26, card.top + 36, card.right - 26, card.top + 90},
		w.fonts.display, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "wants to send you", rect{card.left + 26, card.top + 90, card.right - 26, card.top + 110},
		w.fonts.body, inkSoft, dtSingleLine|dtVCenter|dtNoPrefix)

	composition := describeOfferFiles(offer.Files)
	if composition == "" {
		composition = fmt.Sprintf("%d %s", offer.Count, plural(offer.Count, "file", "files"))
	}
	if offer.Total > 0 {
		composition += " · " + humanSize(offer.Total)
	}
	composition = fitText(hdc, composition, w.fonts.lead, innerW)
	drawText(hdc, composition, rect{card.left + 26, card.top + 114, card.right - 26, card.top + 150},
		w.fonts.lead, ink, dtSingleLine|dtVCenter|dtNoPrefix)

	trail := folderTrail(receiveFolder, homeFolder())
	if trail == "" {
		trail = "The default folder"
	}
	line := fitText(hdc, "Saves to "+trail, w.fonts.small, innerW)
	drawText(hdc, line, rect{card.left + 26, card.top + 158, card.right - 26, card.top + 178},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	drawText(hdc, "Accept saves it straight into that folder and remembers this PC for next time.",
		rect{card.left + 26, card.top + 184, card.right - 26, card.top + 236},
		w.fonts.small, inkSoft, dtWordBreak|dtNoPrefix)

	accept := rect{card.left + 26, card.bottom - 62, card.left + 196, card.bottom - 22}
	refuse := rect{accept.right + 16, accept.top, accept.right + 166, accept.bottom}
	locked := busy == offer.ID
	if locked {
		panel(hdc, accept, accentWash, accentSoft, buttonRadius)
		drawText(hdc, "Accept", rect{accept.left + 10, accept.top, accept.right - 10, accept.bottom},
			w.fonts.bodyBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		panel(hdc, refuse, paper2, rule, buttonRadius)
		drawText(hdc, "Refuse", rect{refuse.left + 10, refuse.top, refuse.right - 10, refuse.bottom},
			w.fonts.bodyBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
		return
	}
	w.button(hdc, "beam:accept:"+offer.ID, accept, "Accept", true)
	w.button(hdc, "beam:refuse:"+offer.ID, refuse, "Refuse", false)
}

// beamPickerDialog lists every nearby PC with its address and Linked state,
// so two PCs with the same name are still easy to tell apart, and lets the
// person tick one or several before sending once.
func (w *Window) beamPickerDialog(hdc uintptr, width, height int32, peers []peerInfo, picked map[string]bool, page int) {
	const cardW, cardH = int32(470), int32(456)
	left := (width - cardW) / 2
	if left < 16 {
		left = 16
	}
	top := (height - cardH) / 2
	if top < 16 {
		top = 16
	}
	card := rect{left, top, left + cardW, top + cardH}
	w.region("beam-picker", card)
	raisedPanel(hdc, card, paper2, accentSoft, 18)
	fill(hdc, rect{card.left + 18, card.top, card.right - 18, card.top + 3}, accent)
	innerW := cardW - 44

	drawText(hdc, "PC TO PC · NEARBY PCS", rect{card.left + 22, card.top + 18, card.right - 22, card.top + 34},
		w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtNoPrefix)
	heading := fitText(hdc, "Send to which PC?", w.fonts.mid, innerW)
	drawText(hdc, heading, rect{card.left + 22, card.top + 38, card.right - 22, card.top + 76},
		w.fonts.mid, ink, dtSingleLine|dtVCenter|dtNoPrefix)
	sub := fitText(hdc, "Pick one or more PCs on this Wi-Fi. Linked PCs ask no more.", w.fonts.small, innerW)
	drawText(hdc, sub, rect{card.left + 22, card.top + 78, card.right - 22, card.top + 98},
		w.fonts.small, muted, dtSingleLine|dtVCenter|dtNoPrefix)

	pages := (len(peers) + beamPickerPageSize - 1) / beamPickerPageSize
	if pages < 1 {
		pages = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	start := page * beamPickerPageSize
	end := start + beamPickerPageSize
	if end > len(peers) {
		end = len(peers)
	}
	listTop := card.top + 110
	for index := start; index < end; index++ {
		peer := peers[index]
		rowTop := listTop + int32(index-start)*46
		row := rect{card.left + 22, rowTop, card.right - 22, rowTop + 40}
		on := picked[peer.ID]
		id := "beam:toggle:" + peer.ID
		background, border := paper, rule
		if on {
			background, border = accentWash, accent
		} else if w.hover == id {
			background, border = paper3, ruleStrong
		}
		panel(hdc, row, background, border, 10)
		check := rect{row.left + 12, rowTop + 11, row.left + 30, rowTop + 29}
		if on {
			panel(hdc, check, accent, accent, 5)
			drawTick(hdc, rect{check.left + 5, check.top + 5, check.right - 5, check.bottom - 5}, paper,
				max32(1, devicePixels(2, gdiZoom)))
		} else {
			stroke(hdc, check, ruleStrong, max32(1, devicePixels(1, gdiZoom)), 0, 5)
		}

		// Right cluster: optional Linked pill, then the address. Measuring
		// it first gives the name every remaining pixel on the row.
		ip := peer.IP
		right := row.right - 12
		ipWide := int32(0)
		if ip != "" {
			ip = fitText(hdc, ip, w.fonts.mono, 118)
			ipWide = textWidth(hdc, ip, w.fonts.mono)
			drawText(hdc, ip, rect{right - ipWide, row.top, right, row.bottom}, w.fonts.mono, muted,
				dtSingleLine|dtVCenter|dtNoPrefix)
			right -= ipWide + 8
		}
		if peer.Paired {
			badgeText := "Linked"
			badgeWide := textWidth(hdc, badgeText, w.fonts.monoBold) + 16
			badge := rect{right - badgeWide, rowTop + 10, right, rowTop + 30}
			panel(hdc, badge, accentWash, accentSoft, 7)
			drawText(hdc, badgeText, rect{badge.left + 8, badge.top, badge.right - 8, badge.bottom},
				w.fonts.monoBold, accent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
			right -= badgeWide + 8
		}
		name := fitText(hdc, peer.Name, w.fonts.bodyBold, right-row.left-42)
		drawText(hdc, name, rect{row.left + 40, row.top, right, row.bottom}, w.fonts.bodyBold, ink,
			dtSingleLine|dtVCenter|dtNoPrefix)
		w.hit(id, row)
	}
	if len(peers) == 0 {
		drawText(hdc, "No HandDrop PC is nearby right now.", rect{card.left + 22, listTop, card.right - 22, listTop + 40},
			w.fonts.body, muted, dtSingleLine|dtVCenter|dtNoPrefix)
	}

	if pages > 1 {
		y := card.top + 342
		prevLabel, nextLabel := "‹ Previous", "Next ›"
		prevWide := textWidth(hdc, prevLabel, w.fonts.smallBold)
		nextWide := textWidth(hdc, nextLabel, w.fonts.smallBold)
		prevBox := rect{card.left + 22, y, card.left + 22 + prevWide, y + 24}
		nextBox := rect{card.right - 22 - nextWide, y, card.right - 22, y + 24}
		if page > 0 {
			color := ink
			if w.hover == "beam:prev" {
				color = accent
			}
			drawText(hdc, prevLabel, prevBox, w.fonts.smallBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
			w.hit("beam:prev", prevBox)
		} else {
			drawText(hdc, prevLabel, prevBox, w.fonts.smallBold, ruleStrong, dtSingleLine|dtVCenter|dtNoPrefix)
		}
		if page < pages-1 {
			color := ink
			if w.hover == "beam:next" {
				color = accent
			}
			drawText(hdc, nextLabel, nextBox, w.fonts.smallBold, color, dtSingleLine|dtVCenter|dtNoPrefix)
			w.hit("beam:next", nextBox)
		} else {
			drawText(hdc, nextLabel, nextBox, w.fonts.smallBold, ruleStrong, dtSingleLine|dtVCenter|dtNoPrefix)
		}
		count := fmt.Sprintf("%d–%d of %d PCs", start+1, end, len(peers))
		countWide := textWidth(hdc, count, w.fonts.mono)
		drawText(hdc, count, rect{card.centerX() - countWide/2, y, card.centerX() + countWide/2, y + 24},
			w.fonts.mono, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}

	selected := 0
	for _, peer := range peers {
		if picked[peer.ID] {
			selected++
		}
	}
	buttonY := card.bottom - 60
	buttonBottom := card.bottom - 20
	allLabel := "Select all"
	allOn := len(peers) > 0 && selected == len(peers)
	if allOn {
		allLabel = "Clear all"
	}
	allWide := textWidth(hdc, allLabel, w.fonts.smallBold)
	if len(peers) > 0 {
		w.textButton(hdc, "beam:pickall", rect{card.left + 22, buttonY, card.left + 22 + allWide, buttonBottom}, allLabel)
	} else {
		linkLabel := "Different Wi-Fi? Beam link"
		w.textButton(hdc, "beam:link:open", rect{card.left + 22, buttonY, card.left + 22 + textWidth(hdc, linkLabel, w.fonts.smallBold), buttonBottom}, linkLabel)
	}
	sendLabel := "Send"
	if selected == 1 {
		sendLabel = "Send to 1 PC"
	} else if selected > 1 {
		sendLabel = fmt.Sprintf("Send to %d PCs", selected)
	}
	sendWide := textWidth(hdc, sendLabel, w.fonts.bodyBold) + 40
	if sendWide < 132 {
		sendWide = 132
	}
	send := rect{card.right - 24 - sendWide, buttonY, card.right - 24, buttonBottom}
	cancelText := "Cancel"
	cancelWide := textWidth(hdc, cancelText, w.fonts.bodyBold) + 36
	cancel := rect{send.left - 10 - cancelWide, buttonY, send.left - 10, buttonBottom}
	w.button(hdc, "beam:cancel", cancel, cancelText, false)
	if selected > 0 {
		w.button(hdc, "beam:send", send, sendLabel, true)
	} else {
		panel(hdc, send, paper3, rule, buttonRadius)
		drawText(hdc, sendLabel, rect{send.left + 14, send.top, send.right - 14, send.bottom},
			w.fonts.bodyBold, muted, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}
}

func (w *Window) openBeamPicker() {
	w.mu.Lock()
	w.beamPicker = true
	w.beamPick = make(map[string]bool)
	w.beamPickPage = 0
	// A manual open starts fresh: files from an earlier drag are not reused.
	w.beamDrop = nil
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) closeBeamPicker() {
	w.mu.Lock()
	w.beamPicker = false
	w.beamPick = nil
	w.beamPickPage = 0
	w.beamDrop = nil
	w.mu.Unlock()
	w.repaint()
}

// toggleBeamZip flips the delivery format for PC batches: one ZIP file, or
// loose originals with folders kept.
func (w *Window) toggleBeamZip() {
	w.mu.Lock()
	w.beamZip = !w.beamZip
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) toggleBeamPick(peerID string) {
	w.mu.Lock()
	if w.beamPick == nil {
		w.beamPick = make(map[string]bool)
	}
	if w.beamPick[peerID] {
		delete(w.beamPick, peerID)
	} else {
		w.beamPick[peerID] = true
	}
	w.mu.Unlock()
	w.repaint()
}

// toggleBeamPickAll selects every nearby PC, or clears the selection when all
// of them are already ticked. Selection survives page changes.
func (w *Window) toggleBeamPickAll() {
	w.mu.Lock()
	if w.beamPick == nil {
		w.beamPick = make(map[string]bool)
	}
	all := len(w.state.Beam.Peers) > 0
	for _, peer := range w.state.Beam.Peers {
		if !w.beamPick[peer.ID] {
			all = false
			break
		}
	}
	if all {
		w.beamPick = make(map[string]bool)
	} else {
		for _, peer := range w.state.Beam.Peers {
			w.beamPick[peer.ID] = true
		}
	}
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) stepBeamPickPage(delta int) {
	w.mu.Lock()
	pages := (len(w.state.Beam.Peers) + beamPickerPageSize - 1) / beamPickerPageSize
	if pages < 1 {
		pages = 1
	}
	next := w.beamPickPage + delta
	if next < 0 {
		next = 0
	}
	if next >= pages {
		next = pages - 1
	}
	w.beamPickPage = next
	w.mu.Unlock()
	w.repaint()
}

// confirmBeamPick sends the open drop to every ticked PC, or remembers the
// chosen PCs and opens the file picker when there is no drop yet.
func (w *Window) confirmBeamPick() {
	w.mu.Lock()
	chosen := make([]peerInfo, 0, len(w.beamPick))
	hadSelection := false
	for _, peer := range w.state.Beam.Peers {
		if w.beamPick[peer.ID] {
			chosen = append(chosen, peer)
		}
	}
	for _, on := range w.beamPick {
		if on {
			hadSelection = true
			break
		}
	}
	dropID := ""
	if w.send != nil {
		dropID = w.send.id
	}
	w.beamPicker = false
	w.beamPick = nil
	w.beamPickPage = 0
	if len(chosen) == 0 {
		w.mu.Unlock()
		if hadSelection {
			w.setError("Those PCs are no longer nearby.")
		}
		w.repaint()
		return
	}
	// Files dropped on the PC page and waiting for the chooser travel with
	// the chosen PCs; with no waiting files the chooser opens the file picker.
	items := w.beamDrop
	w.beamDrop = nil
	if dropID == "" {
		w.beamTargets = chosen
	}
	w.mu.Unlock()
	if dropID != "" {
		w.sendBeamToPeers(dropID, chosen)
		return
	}
	if len(items) > 0 {
		go w.deliver(items)
		return
	}
	w.chooseFiles()
}

// beamPeerAt names the nearby PC whose chip is under a design-unit point, so
// a file drop over that chip can address the batch to it without a click.
func (w *Window) beamPeerAt(x, y int32) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	id := hoveredID(w.hits, x, y)
	if !strings.HasPrefix(id, "beam:peer:") {
		return ""
	}
	peerID := strings.TrimPrefix(id, "beam:peer:")
	for _, peer := range w.state.Beam.Peers {
		if peer.ID == peerID {
			return peerID
		}
	}
	return ""
}

// startBeamToPeer is the one click on a quick peer chip. With an open drop it
// beams at once; without one it remembers the PC and opens the picker, so
// choosing the files sends them there directly.
func (w *Window) startBeamToPeer(peerID string) {
	w.mu.Lock()
	var peer peerInfo
	found := false
	for _, candidate := range w.state.Beam.Peers {
		if candidate.ID == peerID {
			peer, found = candidate, true
			break
		}
	}
	dropID := ""
	if w.send != nil {
		dropID = w.send.id
	}
	if !found {
		w.mu.Unlock()
		return
	}
	if dropID == "" {
		w.beamTargets = []peerInfo{peer}
		w.mu.Unlock()
		w.chooseFiles()
		return
	}
	w.mu.Unlock()
	w.sendBeamToPeers(dropID, []peerInfo{peer})
}

func (w *Window) sendBeamToPeers(dropID string, peers []peerInfo) {
	if len(peers) == 0 {
		return
	}
	w.mu.Lock()
	beamZip := w.beamZip
	w.notice = ""
	w.mu.Unlock()
	body := map[string]any{"dropId": dropID, "zip": beamZip}
	message := "Sending to " + peers[0].Name + "…"
	if len(peers) == 1 {
		body["peerId"] = peers[0].ID
	} else {
		ids := make([]string, 0, len(peers))
		for _, peer := range peers {
			ids = append(ids, peer.ID)
		}
		body["peerIds"] = ids
		message = fmt.Sprintf("Sending to %d PCs…", len(peers))
	}
	go func() {
		_, err := w.post("/api/beam", body)
		if err != nil {
			w.setError(err.Error())
		} else {
			w.setNotice(message)
		}
		w.fetch()
		w.repaint()
	}()
}

// decideBeamOffer answers the Accept/Refuse card. The server pairs the PC on
// Accept and saves the uploaded files into the receive folder.
func (w *Window) decideBeamOffer(id string, accept bool) {
	offer := w.pendingBeamOffer()
	if offer == nil || offer.ID != id {
		return
	}
	name := offer.FromName
	w.mu.Lock()
	w.beamBusy = id
	w.mu.Unlock()
	w.repaint()
	action := "refuse"
	message := "Refused " + name + "."
	if accept {
		action = "accept"
		message = "Accepted from " + name + ". Saving into your folder."
	}
	go func() {
		_, err := w.post("/api/beam/offers/"+id+"/"+action, nil)
		w.mu.Lock()
		if w.beamBusy == id {
			w.beamBusy = ""
		}
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		} else {
			w.setNotice(message)
		}
		w.fetch()
		w.repaint()
	}()
}
