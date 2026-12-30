//go:build windows

package appui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func beamProofWindow(p pane, withDrop bool) *Window {
	w := proofWindow(p, false)
	w.state.Beam = beamState{
		Self: "pc-self",
		Peers: []peerInfo{
			{ID: "pc-ana", Name: "ANA-PC", IP: "192.168.1.31", URL: "http://192.168.1.31:8778", Paired: true},
			{ID: "pc-office", Name: "Office Desktop", IP: "192.168.1.44", URL: "http://192.168.1.44:8778"},
		},
	}
	now := clock()
	if withDrop {
		w.send = &drop{
			id:         "drop1",
			count:      6,
			summary:    dropSummary{Photos: 5, Videos: 1},
			expires:    now.Add(4 * time.Minute),
			scanned:    true,
			connection: connectionInfo{Phase: "handoff", Transport: "local"},
		}
		w.qr = proofQR()
	}
	if p == paneReceive {
		w.state.Beam.Offers = []beamOffer{{
			ID:       "offer1",
			FromName: "Studio Desktop",
			FromID:   "pc-studio",
			State:    "pending",
			Count:    6,
			Total:    48200000,
			Files: []offerFileMeta{
				{Name: "clip.mp4", Size: 42000000, Type: "video/mp4"},
				{Name: "IMG_1.jpg", Size: 1200000, Type: "image/jpeg"},
				{Name: "IMG_2.jpg", Size: 1100000, Type: "image/jpeg"},
				{Name: "IMG_3.jpg", Size: 1000000, Type: "image/jpeg"},
				{Name: "IMG_4.jpg", Size: 950000, Type: "image/jpeg"},
				{Name: "IMG_5.jpg", Size: 900000, Type: "image/jpeg"},
			},
			ExpiresAt: now.Add(2 * time.Minute),
		}}
	}
	return w
}

// The window states that carry PC-to-PC text get the same layout audit as the
// plain send and receive panes: nothing clipped, nothing outside the window,
// and no overlapping hotspots, at every scale.
func TestBeamPanesFitAtEveryScale(t *testing.T) {
	cases := []struct {
		name string
		w    *Window
	}{
		{"pc-peers", beamProofWindow(panePC, false)},
		{"pc-jobs", func() *Window {
			w := beamProofWindow(panePC, false)
			w.state.Beam.Outbound = []outboundBeam{
				{ID: "job1", DropID: "drop1", PeerID: "pc-ana", PeerName: "ANA-PC", State: "sending", Sent: 24100000, Total: 48200000},
				{ID: "job2", DropID: "drop2", PeerID: "pc-office", PeerName: "Office Desktop", State: "waiting"},
			}
			return w
		}()},
		{"send-peers", beamProofWindow(paneSend, false)},
		{"send-mixed", beamProofWindow(paneSend, true)},
		{"link-off", beamLinkProofWindow("off")},
		{"link-ready", beamLinkProofWindow("ready")},
		{"link-joined", beamLinkProofWindow("joined")},
	}
	pickerEmpty := beamProofWindow(paneSend, true)
	pickerEmpty.beamPicker = true
	pickerEmpty.beamPick = map[string]bool{}
	pickerEmpty.state.Beam.Peers = nil
	cases = append(cases, struct {
		name string
		w    *Window
	}{"picker-empty", pickerEmpty})
	sending := beamProofWindow(paneSend, true)
	sending.state.Beam.Outbound = []outboundBeam{{ID: "job1", DropID: "drop1", PeerID: "pc-ana",
		PeerName: "ANA-PC", State: "sending", Sent: 24100000, Total: 48200000}}
	cases = append(cases, struct {
		name string
		w    *Window
	}{"send-progress", sending})
	multi := beamProofWindow(paneSend, true)
	multi.state.Beam.Outbound = []outboundBeam{
		{ID: "job1", DropID: "drop1", PeerID: "pc-ana", PeerName: "ANA-PC", State: "done", Sent: 48200000, Total: 48200000},
		{ID: "job2", DropID: "drop1", PeerID: "pc-office", PeerName: "Office Desktop", State: "sending", Sent: 16000000, Total: 48200000},
	}
	cases = append(cases, struct {
		name string
		w    *Window
	}{"send-multi", multi})
	cases = append(cases, struct {
		name string
		w    *Window
	}{"picker", beamPickerProofWindow()})
	cases = append(cases, struct {
		name string
		w    *Window
	}{"receive-offer", beamProofWindow(paneReceive, false)})

	for _, item := range cases {
		for _, zoom := range []float64{1, 1.25, 1.5, 2} {
			for _, size := range []struct {
				name   string
				width  int32
				height int32
			}{{"min", 820, 660}, {"default", 1000, 680}} {
				name := fmt.Sprintf("%s/%s/%gx", item.name, size.name, zoom)
				frame := proofFrame(t, item.w, devicePixels(size.width, zoom), devicePixels(size.height, zoom), zoom)
				for _, draw := range frame.audit.texts {
					box := draw.pixels
					if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
						t.Fatalf("%s: %q is drawn outside the window at %v", name, draw.text, box)
					}
					if room := box.bottom - box.top; draw.height > room+1 {
						t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
					}
					if strings.ContainsRune(draw.text, '\n') || draw.ellipsis || draw.wraps {
						continue
					}
					if room := box.right - box.left; draw.width > room+1 {
						t.Fatalf("%s: %q is %dpx wide in a %dpx box", name, draw.text, draw.width, room)
					}
				}
				spots := frame.audit.hotspots
				if item.name == "picker" {
					// The modal sits above the pane; clicks are gated to the card,
					// so only the chooser's own hotspots are checked together.
					modal := make([]hotspot, 0, len(spots))
					for _, spot := range spots {
						if strings.HasPrefix(spot.id, "beam:") {
							modal = append(modal, spot)
						}
					}
					for i := range modal {
						for j := i + 1; j < len(modal); j++ {
							if modal[i].id == modal[j].id {
								continue
							}
							if overlap(modal[i].box, modal[j].box) {
								t.Fatalf("%s: hotspots %q and %q overlap", name, modal[i].id, modal[j].id)
							}
						}
					}
					continue
				}
				for i := range spots {
					box := spots[i].box
					if box.left < 0 || box.top < 0 || devicePixels(box.right, zoom) > frame.width ||
						devicePixels(box.bottom, zoom) > frame.height {
						t.Fatalf("%s: hotspot %q is outside the window at %v", name, spots[i].id, box)
					}
					for j := i + 1; j < len(spots); j++ {
						if spots[i].id == spots[j].id {
							continue
						}
						if overlap(box, spots[j].box) {
							t.Fatalf("%s: hotspots %q and %q overlap", name, spots[i].id, spots[j].id)
						}
					}
				}
			}
		}
	}
}

// The incoming card names the sender, says exactly what the batch holds, and
// offers one Accept and one Refuse button; both stay inside the card.
func TestBeamOfferCardSaysWhatArrives(t *testing.T) {
	w := beamProofWindow(paneReceive, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	text := fmt.Sprint(frame.audit.texts)
	for _, want := range []string{"Studio Desktop", "5 photos · 1 video", "Accept", "Refuse"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the incoming card never drew %q", want)
		}
	}
	dump := w.layoutSnapshot()
	card := dumpRegion(t, dump, "beam-dialog")
	for _, id := range []string{"beam:accept:offer1", "beam:refuse:offer1"} {
		box := dumpHotspot(t, dump, id)
		if !containsBox(card, box) {
			t.Fatalf("%s at %v is outside the incoming card %v", id, box, card)
		}
	}
}

// A live mixed drop shows its composition on the header line and the PC row
// under the status strip. Nearby PCs are offered by name.
func TestBeamSendCardOffersNearbyPCs(t *testing.T) {
	frame := proofFrame(t, beamProofWindow(panePC, false), 1000, 680, 1)
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	for _, want := range []string{"beam:peer:pc-ana", "beam:peer:pc-office"} {
		if !ids[want] {
			t.Fatalf("the PC page has no %q hotspot", want)
		}
	}
	if !strings.Contains(fmt.Sprint(frame.audit.texts), "Send to another PC") {
		t.Fatal("the PC page header does not name its destination")
	}

	frame = proofFrame(t, beamProofWindow(paneSend, true), 1000, 680, 1)
	text := fmt.Sprint(frame.audit.texts)
	if !strings.Contains(text, "5 photos · 1 video") {
		t.Fatal("the live drop card lost its batch summary")
	}
	if strings.Contains(text, "Choose…") {
		t.Fatal("the live phone drop still drew the PC chooser")
	}

	// Once every job ended, the PC page keeps the nearby rows and shows the
	// result in its transfers card, ready to send another batch.
	done := beamProofWindow(panePC, false)
	done.state.Beam.Outbound = []outboundBeam{{ID: "job1", DropID: "drop1", PeerID: "pc-ana",
		PeerName: "ANA-PC", State: "done", Sent: 48200000, Total: 48200000}}
	frame = proofFrame(t, done, 1000, 680, 1)
	again := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		again[spot.id] = true
	}
	if !again["beam:peer:pc-ana"] || !again["beam:choose"] {
		t.Fatalf("after a finished send the PC choices did not return: %v", again)
	}
	if !strings.Contains(fmt.Sprint(frame.audit.texts), "Sent.") {
		t.Fatal("the PC page did not show the finished transfer")
	}
}

// The PC page is the same-Wi-Fi destination: it lists nearby PCs as full rows,
// keeps the multi-PC chooser and the Beam link close, and the Send page stays
// focused on the phone with no PC chips or link rows.
func TestPCPageOwnsNearbyPCsAndSendIsPhoneOnly(t *testing.T) {
	frame := proofFrame(t, beamProofWindow(panePC, false), 1000, 680, 1)
	ids := frameHotspotIDs(frame)
	for _, want := range []string{"beam:peer:pc-ana", "beam:peer:pc-office", "beam:choose", "beam:link:open"} {
		if !ids[want] {
			t.Fatalf("the PC page has no %q hotspot: %v", want, ids)
		}
	}
	text := frameText(frame)
	for _, want := range []string{"PC TO PC · SAME WI-FI", "Send to another PC", "Choose the PC, then the files.",
		"ANA-PC", "Office Desktop", "Different Wi-Fi? Beam link"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PC page never drew %q", want)
		}
	}

	empty := proofFrame(t, proofWindow(panePC, false), 1000, 680, 1)
	if emptyIDs := frameHotspotIDs(empty); emptyIDs["beam:peer:pc-ana"] || emptyIDs["beam:choose"] {
		t.Fatalf("an empty PC page drew peer actions: %v", emptyIDs)
	}
	if !strings.Contains(frameText(empty), "No HandDrop PC nearby yet.") ||
		!strings.Contains(frameText(empty), "Another PC? Open HandDrop there on the same Wi-Fi.") {
		t.Fatal("the empty PC page does not explain what to open on the other PC")
	}

	send := proofFrame(t, beamProofWindow(paneSend, false), 1000, 680, 1)
	sendIDs := frameHotspotIDs(send)
	for _, gone := range []string{"beam:peer:pc-ana", "beam:peer:pc-office", "beam:choose", "beam:link:open", "hotspot:open"} {
		if sendIDs[gone] {
			t.Fatalf("the phone Send page still has the PC/link hotspot %q", gone)
		}
	}
	if !strings.Contains(frameText(send), "Files for your phone") {
		t.Fatal("the Send page header does not say it is for the phone")
	}

	live := proofFrame(t, beamProofWindow(paneSend, true), 1000, 680, 1)
	if strings.Contains(frameText(live), "Choose…") {
		t.Fatal("the live phone drop still drew the PC chooser")
	}

	jobs := beamProofWindow(panePC, false)
	jobs.state.Beam.Outbound = []outboundBeam{
		{ID: "job1", DropID: "drop1", PeerID: "pc-ana", PeerName: "ANA-PC", State: "sending", Sent: 24100000, Total: 48200000},
		{ID: "job2", DropID: "drop2", PeerID: "pc-office", PeerName: "Office Desktop", State: "waiting"},
	}
	text = frameText(proofFrame(t, jobs, 1000, 680, 1))
	for _, want := range []string{"ANA-PC", "Sending…", "50%", "Office Desktop", "Waiting for Accept on the other PC…"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PC transfers card never drew %q", want)
		}
	}
}

// The chooser lists every nearby PC with its address and Linked badge, shows
// both pages through Previous/Next, and keeps one Send button for every tick.
func TestBeamPickerChoosesSeveralPCs(t *testing.T) {
	w := beamPickerProofWindow()
	frame := proofFrame(t, w, 1000, 680, 1)
	text := fmt.Sprint(frame.audit.texts)
	for _, want := range []string{"Send to which PC?", "Send to 2 PCs", "Select all", "Linked", "192.168.1.36", "6–8 of 8 PCs"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PC chooser never drew %q", want)
		}
	}
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	for _, want := range []string{"beam:toggle:pc-6", "beam:cancel", "beam:send", "beam:prev", "beam:pickall"} {
		if !ids[want] {
			t.Fatalf("the PC chooser has no %q hotspot", want)
		}
	}
	dump := w.layoutSnapshot()
	card := dumpRegion(t, dump, "beam-picker")
	for _, id := range []string{"beam:send", "beam:cancel", "beam:prev", "beam:toggle:pc-6"} {
		box := dumpHotspot(t, dump, id)
		if !containsBox(card, box) {
			t.Fatalf("%s at %v is outside the PC chooser card %v", id, box, card)
		}
	}
}

// A received video gets its own Preview action and the row still fits its
// three actions at the narrow window.
func TestReceivedVideoOffersPreview(t *testing.T) {
	w := proofWindow(paneSend, true)
	w.send = nil
	w.qr = nil
	now := clock()
	name := "Warsaw summit demo booths_original.MOV"
	w.state.Received = append([]file{{
		ID: name, Name: name, Type: "video/quicktime", Size: 48200000,
		At: now.Format(time.RFC3339),
	}}, w.state.Received...)
	w.rebuildReceivedIndexLocked()
	for _, size := range []struct {
		name   string
		width  int32
		height int32
	}{{"min", 820, 660}, {"default", 1000, 680}} {
		frame := proofFrame(t, w, size.width, size.height, 1)
		found := false
		for _, spot := range frame.audit.hotspots {
			if spot.id == "received:preview:"+name {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: a received video row has no Preview action", size.name)
		}
		if !strings.Contains(fmt.Sprint(frame.audit.texts), "VID") {
			t.Fatalf("%s: a received video row has no VID tile label", size.name)
		}
		for _, draw := range frame.audit.texts {
			box := draw.pixels
			if strings.ContainsRune(draw.text, '\n') || draw.ellipsis || draw.wraps {
				continue
			}
			if room := box.right - box.left; draw.width > room+1 {
				t.Fatalf("%s: %q is %dpx wide in a %dpx box", size.name, draw.text, draw.width, room)
			}
		}
	}
}

// A received photo gets the same Preview action as a video, from a large
// preview that renders HEIC, and the longer filename still fits beside it.
func TestReceivedPhotoOffersPreview(t *testing.T) {
	w := proofWindow(paneSend, true)
	w.send = nil
	w.qr = nil
	now := clock()
	name := "Family lunch at the lake_original.HEIC"
	w.state.Received = append([]file{{
		ID: name, Name: name, Type: "image/heic", Size: 3200000,
		At: now.Format(time.RFC3339),
	}}, w.state.Received...)
	w.rebuildReceivedIndexLocked()
	for _, size := range []struct {
		name   string
		width  int32
		height int32
	}{{"min", 820, 660}, {"default", 1000, 680}} {
		frame := proofFrame(t, w, size.width, size.height, 1)
		found := false
		for _, spot := range frame.audit.hotspots {
			if spot.id == "received:preview:"+name {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: a received photo row has no Preview action", size.name)
		}
		if !strings.Contains(fmt.Sprint(frame.audit.texts), "IMG") {
			t.Fatalf("%s: a received photo row has no IMG tile label", size.name)
		}
	}
}

func beamPickerProofWindow() *Window {
	w := beamProofWindow(paneSend, false)
	w.state.Beam.Peers = []peerInfo{
		{ID: "pc-1", Name: "ANA-PC", IP: "192.168.1.31", Paired: true, URL: "http://192.168.1.31:8778"},
		{ID: "pc-2", Name: "Studio Desktop", IP: "192.168.1.32", URL: "http://192.168.1.32:8778"},
		{ID: "pc-3", Name: "Office Desktop", IP: "192.168.1.33", Paired: true, URL: "http://192.168.1.33:8778"},
		{ID: "pc-4", Name: "Living room", IP: "192.168.1.34", URL: "http://192.168.1.34:8778"},
		{ID: "pc-5", Name: "ANA-PC", IP: "192.168.1.51", URL: "http://192.168.1.51:8778"},
		{ID: "pc-6", Name: "Workshop PC with a very long computer name", IP: "192.168.1.36", URL: "http://192.168.1.36:8778"},
		{ID: "pc-7", Name: "Bedroom TV PC", IP: "192.168.1.37", URL: "http://192.168.1.37:8778"},
		{ID: "pc-8", Name: "Reception", IP: "192.168.1.38", URL: "http://192.168.1.38:8778"},
	}
	w.beamPicker = true
	w.beamPick = map[string]bool{"pc-1": true, "pc-3": true}
	w.beamPickPage = 1
	return w
}

func TestBeamCompositionLines(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"one photo", describeSummary(dropSummary{Photos: 1}), "1 photo"},
		{"several photos", describeSummary(dropSummary{Photos: 5}), "5 photos"},
		{"one zip", describeSummary(dropSummary{Archives: 1}), "1 ZIP archive"},
		{"video and photos", describeSummary(dropSummary{Photos: 5, Videos: 1}), "5 photos · 1 video"},
		{"folder", describeSummary(dropSummary{Photos: 12, Videos: 2, Folders: 1, Folder: "Trip"}), "Folder “Trip” · 12 photos · 2 videos"},
		{"single file", describeSummary(dropSummary{Other: 1}), "1 file"},
		{
			"offer files",
			describeOfferFiles([]offerFileMeta{
				{Name: "clip.mp4", Type: "video/mp4"},
				{Name: "a.jpg", Type: "image/jpeg"},
				{Name: "b.jpg", Type: "image/jpeg"},
			}),
			"2 photos · 1 video",
		},
		{
			"offer folder",
			describeOfferFiles([]offerFileMeta{
				{Name: "a.jpg", Rel: "Trip/a.jpg"},
				{Name: "b.jpg", Rel: "Trip/day2/b.jpg"},
			}),
			"Folder “Trip” · 2 photos",
		},
	}
	for _, item := range cases {
		if item.got != item.want {
			t.Fatalf("%s: got %q, want %q", item.name, item.got, item.want)
		}
	}
}

// beamLinkProofWindow builds the three faces of the Beam link card: off (start
// or paste), ready to copy the invite, and joined on the other PC's link.
func beamLinkProofWindow(face string) *Window {
	w := beamProofWindow(paneSend, false)
	w.beamLink = true
	w.state.Hotspot = hotspotStatus{Available: true, State: "off"}
	switch face {
	case "ready":
		w.state.Hotspot = hotspotStatus{
			Available: true, State: "on", SSID: "HandDrop-ABCDEF", Password: "JuniperLake482",
			Address: "192.168.137.1", Owned: true,
			Invite: "HDB1|HandDrop-ABCDEF|JuniperLake482|192.168.137.1|8778",
		}
		w.state.Beam.Peers = append(w.state.Beam.Peers, peerInfo{
			ID: "pc-joined", Name: "New PC", IP: "192.168.137.7", URL: "http://192.168.137.7:8778", Link: true,
		})
	case "joined":
		w.state.Beam.Link = &beamLinkInfo{
			Joined: true, SSID: "HandDrop-ABCDEF", HostName: "ANA-PC", HostURL: "http://192.168.137.1:8778",
		}
	}
	return w
}

// The Beam link card explains both sides in plain words and keeps every
// action inside the card.
func TestBeamLinkDialogTalksBothSides(t *testing.T) {
	offWindow := beamLinkProofWindow("off")
	off := proofFrame(t, offWindow, 1000, 680, 1)
	offText := fmt.Sprint(off.audit.texts)
	for _, want := range []string{"BEAM LINK · DIFFERENT WI-FI", "Send to a PC on another network", "Create link", "Paste invite"} {
		if !strings.Contains(offText, want) {
			t.Fatalf("the off card never drew %q", want)
		}
	}
	offIDs := map[string]bool{}
	for _, spot := range off.audit.hotspots {
		offIDs[spot.id] = true
	}
	for _, want := range []string{"beam:link:create", "beam:link:join", "beam:link:close"} {
		if !offIDs[want] {
			t.Fatalf("the off card has no %q hotspot", want)
		}
	}
	card := dumpRegion(t, offWindow.layoutSnapshot(), "beam-link")
	for _, id := range []string{"beam:link:create", "beam:link:join", "beam:link:close"} {
		box := dumpHotspot(t, offWindow.layoutSnapshot(), id)
		if !containsBox(card, box) {
			t.Fatalf("%s at %v is outside the Beam link card %v", id, box, card)
		}
	}

	ready := beamLinkProofWindow("ready")
	readyFrame := proofFrame(t, ready, 1000, 680, 1)
	readyText := fmt.Sprint(readyFrame.audit.texts)
	for _, want := range []string{"BEAM LINK · READY", "Send to a PC anywhere", "HandDrop-ABCDEF", "JuniperLake482", "Copy invite", "1 PC joined the link. Pick it on the PC page."} {
		if !strings.Contains(readyText, want) {
			t.Fatalf("the ready card never drew %q", want)
		}
	}
	readyIDs := map[string]bool{}
	for _, spot := range readyFrame.audit.hotspots {
		readyIDs[spot.id] = true
	}
	for _, want := range []string{"beam:link:copy", "beam:link:close", "hotspot:stop"} {
		if !readyIDs[want] {
			t.Fatalf("the ready card has no %q hotspot", want)
		}
	}

	joinedFrame := proofFrame(t, beamLinkProofWindow("joined"), 1000, 680, 1)
	joinedText := fmt.Sprint(joinedFrame.audit.texts)
	for _, want := range []string{"BEAM LINK · CONNECTED", "Linked to ANA-PC", "Leave link", "Done"} {
		if !strings.Contains(joinedText, want) {
			t.Fatalf("the joined card never drew %q", want)
		}
	}
}

// The PC page offers the address fallback for networks where discovery is
// off, names the address of a PC added that way, and shows the reason a send
// failed instead of a generic line.
func TestPCPageExplainsDiscoveryOffAndSendFailures(t *testing.T) {
	w := beamProofWindow(panePC, false)
	w.state.DiscoveryNote = "Automatic discovery is off on this network. Use the QR code or the typed address — everything else works."
	w.state.Beam.Peers = []peerInfo{{
		ID: "pc-manual", Name: "Studio", IP: "192.168.1.90", URL: "http://192.168.1.90:8778", Manual: true,
	}}
	w.state.Beam.Outbound = []outboundBeam{{
		ID: "job1", DropID: "drop1", PeerID: "pc-office", PeerName: "Office Desktop",
		State: "failed", Error: "no answer on the other PC",
	}}
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := frameHotspotIDs(frame)
	if !ids["beam:add"] {
		t.Fatalf("the PC page has no Add PC by address action: %v", ids)
	}
	if !ids["beam:forget:pc-manual"] {
		t.Fatalf("a PC added by address has no Forget action: %v", ids)
	}
	text := frameText(frame)
	for _, want := range []string{"Add PC by address", "no answer on the other PC", "192.168.1.90"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PC page never drew %q", want)
		}
	}

	empty := proofWindow(panePC, false)
	empty.state.DiscoveryNote = "Automatic discovery is off on this network. Use the QR code or the typed address — everything else works."
	if !strings.Contains(frameText(proofFrame(t, empty, 1000, 680, 1)), "Automatic discovery is off") {
		t.Fatal("an empty PC page hides why discovery found nothing")
	}

	if status, _ := beamJobStatus(outboundBeam{State: "failed"}); status != "Could not send." {
		t.Fatalf("failed without a reason = %q", status)
	}
	if status, _ := beamJobStatus(outboundBeam{State: "failed", Error: "no answer on the other PC"}); status != "no answer on the other PC" {
		t.Fatalf("failed with a reason = %q", status)
	}
}

// Dropping files on a nearby PC chip picks that PC for the new batch without
// a second click; a drop anywhere else leaves the target empty.
func TestDropOnPeerChipPicksThatPC(t *testing.T) {
	w := beamProofWindow(panePC, false)
	proofFrame(t, w, 1000, 680, 1)
	dump := w.layoutSnapshot()
	box := dumpHotspot(t, dump, "beam:peer:pc-office")
	center := func(b rect) (int32, int32) { return (b.left + b.right) / 2, (b.top + b.bottom) / 2 }
	x, y := center(box)
	if got := w.beamPeerAt(x, y); got != "pc-office" {
		t.Fatalf("drop on the Office Desktop chip picked %q, want pc-office", got)
	}
	if got := w.beamPeerAt(8, 8); got != "" {
		t.Fatalf("drop on empty space picked %q, want no PC", got)
	}
}

// The empty PC page says the search keeps running, and the transfers card
// carries the "Send as ZIP" tick for the next batch.
func TestPCPageKeepsSearchingAndOffersZipChoice(t *testing.T) {
	empty := proofFrame(t, proofWindow(panePC, false), 1000, 680, 1)
	if !strings.Contains(frameText(empty), "Looking for PCs on this Wi-Fi…") {
		t.Fatal("the empty PC page does not say it keeps looking for PCs")
	}

	w := beamProofWindow(panePC, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	if !frameHotspotIDs(frame)["beam:zip"] {
		t.Fatalf("the PC page has no Send as ZIP action: %v", frameHotspotIDs(frame))
	}
	if !strings.Contains(frameText(frame), "Send as ZIP") {
		t.Fatal("the transfers card never drew Send as ZIP")
	}
	if w.beamZip {
		t.Fatal("Send as ZIP must default to loose files")
	}
	w.run("beam:zip")
	if !w.beamZip {
		t.Fatal("the Send as ZIP tick did not flip the delivery format")
	}
	if !frameHotspotIDs(proofFrame(t, w, 1000, 680, 1))["beam:zip"] {
		t.Fatal("the Send as ZIP action vanished when ticked")
	}
}

// A drop on the PC page never falls through to the phone page: with no PC
// nearby it says so, and with several PCs it keeps the files for the chooser.
func TestDropOnPCPageAimsAtPCs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	empty := proofWindow(panePC, false)
	empty.acceptFilesFor([]string{file}, "")
	if empty.notice != "No HandDrop PC nearby yet." || !empty.noticeBad {
		t.Fatalf("a drop with no PC nearby = %q (bad %v)", empty.notice, empty.noticeBad)
	}
	if empty.send != nil || empty.beamPicker {
		t.Fatal("a drop with no PC nearby started a phone upload or a chooser")
	}

	several := beamProofWindow(panePC, false)
	several.acceptFilesFor([]string{file}, "")
	if !several.beamPicker || len(several.beamDrop) != 1 || several.beamDrop[0].Path != file {
		t.Fatalf("a drop with several PCs = picker %v, files %+v", several.beamPicker, several.beamDrop)
	}
	several.closeBeamPicker()
	if several.beamPicker || len(several.beamDrop) != 0 {
		t.Fatal("closing the chooser kept the dropped files for a later batch")
	}
}
