package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

// beamPeer is one PC from GET /api/beam: a nearby PC, a paired PC from an
// earlier session, or both.
type beamPeer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	IP      string `json:"ip"`
	Paired  bool   `json:"paired"`
	Offline bool   `json:"offline"`
	Link    bool   `json:"link"`
}

// runBeam sends files to another HandDrop PC through the same loopback routes
// the window uses: make an open drop, start a Beam job for the chosen PC, then
// follow the job until the other PC accepts and the files arrive.
func runBeam(args []string) {
	flags := flag.NewFlagSet("beam", flag.ExitOnError)
	port := flags.Int("port", 0, "HandDrop port (default: from config)")
	timeout := flags.Duration("timeout", 3*time.Minute, "how long to wait for the other PC")
	flags.Parse(args)
	rest := flags.Args()
	if len(rest) < 2 {
		fmt.Fprintln(os.Stderr, "usage: handdrop beam [--timeout 3m] <PC name or id> <file...>")
		os.Exit(2)
	}
	portNum := cliPort(*port)
	files, err := expandPaths(rest[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "beam: %v\n", err)
		os.Exit(1)
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "beam: no files found")
		os.Exit(1)
	}
	base := loopbackBase(portNum, 1500*time.Millisecond)
	if base == "" {
		base = fmt.Sprintf("http://127.0.0.1:%d", portNum)
	}
	client := localhttp.Client(10 * time.Second)

	raw, status, err := getJSONBytes(client, base+"/api/beam")
	if err != nil || status != http.StatusOK {
		if err != nil {
			fmt.Fprintf(os.Stderr, "beam: HandDrop is not running on port %d (%v)\n", portNum, err)
		} else {
			fmt.Fprintf(os.Stderr, "beam: could not list nearby PCs (HTTP %d)\n", status)
		}
		os.Exit(1)
	}
	var listing struct {
		Peers []beamPeer `json:"peers"`
	}
	if err := json.Unmarshal(raw, &listing); err != nil {
		fmt.Fprintf(os.Stderr, "beam: unexpected answer: %v\n", err)
		os.Exit(1)
	}
	peer, problem := pickPeer(listing.Peers, rest[0])
	if problem != "" {
		fmt.Fprint(os.Stderr, problem)
		os.Exit(1)
	}

	drop, err := postDrop(base, files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "beam: %v\n", err)
		os.Exit(1)
	}
	// The drop belongs to this CLI call. Remove it on every exit so the
	// window's Send card does not keep an open code nobody can use.
	defer func() {
		request, reqErr := http.NewRequest(http.MethodDelete, base+"/api/drop/"+drop.ID, nil)
		if reqErr == nil {
			if response, err := client.Do(request); err == nil {
				response.Body.Close()
			}
		}
	}()

	sendRaw, sendStatus, sendErr := postJSONBytes(client, base+"/api/beam", map[string]any{
		"dropId": drop.ID,
		"peerId": peer.ID,
	})
	var started struct {
		OK      bool   `json:"ok"`
		Error   string `json:"error"`
		Message string `json:"message"`
		Jobs    []struct {
			ID       string `json:"id"`
			PeerID   string `json:"peerId"`
			PeerName string `json:"peerName"`
		} `json:"jobs"`
	}
	_ = json.Unmarshal(sendRaw, &started)
	if sendErr != nil || sendStatus != http.StatusOK || !started.OK || len(started.Jobs) == 0 {
		reason := started.Error
		if reason == "" {
			reason = started.Message
		}
		if reason == "" && sendErr != nil {
			reason = sendErr.Error()
		}
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d", sendStatus)
		}
		fmt.Fprintf(os.Stderr, "beam: %s\n", reason)
		os.Exit(1)
	}
	jobID := started.Jobs[0].ID
	peerName := started.Jobs[0].PeerName
	if peerName == "" {
		peerName = peer.Name
	}
	fmt.Printf("HandDrop: sending %d file(s) to %s\n", len(files), peerName)
	fmt.Printf("Accept the offer once on %s.\n", peerName)

	deadline := time.Now().Add(*timeout)
	lastLine := ""
	for time.Now().Before(deadline) {
		stateRaw, stateStatus, stateErr := getJSONBytes(client, base+"/api/beam")
		if stateErr == nil && stateStatus == http.StatusOK {
			var state struct {
				Outbound []struct {
					ID    string `json:"id"`
					State string `json:"state"`
					Sent  int64  `json:"sent"`
					Total int64  `json:"total"`
					Error string `json:"error"`
					Peer  string `json:"peerName"`
				} `json:"outbound"`
			}
			_ = json.Unmarshal(stateRaw, &state)
			for _, job := range state.Outbound {
				if job.ID != jobID {
					continue
				}
				switch job.State {
				case "offering", "waiting":
					if lastLine != "waiting" {
						fmt.Printf("Waiting for %s to accept…\n", peerName)
						lastLine = "waiting"
					}
				case "sending":
					line := progressLine(job.Sent, job.Total)
					if line != lastLine {
						fmt.Printf("Sending… %s\n", line)
						lastLine = line
					}
				case "done":
					fmt.Printf("Sent to %s (%d file(s), %s).\n", peerName, len(files), humanBytes(job.Total))
					return
				case "refused":
					fmt.Fprintf(os.Stderr, "beam: %s refused the offer.\n", peerName)
					os.Exit(1)
				case "failed":
					reason := job.Error
					if reason == "" {
						reason = "the send failed"
					}
					fmt.Fprintf(os.Stderr, "beam: %s\n", reason)
					os.Exit(1)
				}
			}
		}
		time.Sleep(700 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "beam: timed out waiting for the other PC")
	os.Exit(1)
}

// pickPeer resolves what the person typed (id, full name, or the start of a
// name) to exactly one PC, or explains what they can choose from.
func pickPeer(peers []beamPeer, query string) (beamPeer, string) {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return beamPeer{}, "beam: choose a PC by name or id.\n"
	}
	var exact []beamPeer
	var prefix []beamPeer
	for _, peer := range peers {
		id := strings.ToLower(peer.ID)
		name := strings.ToLower(strings.TrimSpace(peer.Name))
		switch {
		case id == needle || name == needle:
			exact = append(exact, peer)
		case strings.HasPrefix(name, needle) || strings.HasPrefix(id, needle):
			prefix = append(prefix, peer)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = prefix
	}
	if len(matches) == 1 {
		return matches[0], ""
	}
	var out strings.Builder
	if len(matches) > 1 {
		fmt.Fprintf(&out, "beam: %q matches more than one PC. Use the exact name or id:\n", query)
		for _, peer := range matches {
			fmt.Fprintf(&out, "  %-24s %s\n", peer.Name, peer.ID)
		}
		return beamPeer{}, out.String()
	}
	if len(peers) == 0 {
		return beamPeer{}, "beam: no HandDrop PC is nearby. Open HandDrop on the other PC on the same Wi-Fi, or join a Beam link in the window.\n"
	}
	fmt.Fprintf(&out, "beam: no PC matches %q. Nearby PCs:\n", query)
	for _, peer := range peers {
		note := ""
		if peer.Offline {
			note = " (offline, paired)"
		}
		fmt.Fprintf(&out, "  %-24s %s%s\n", peer.Name, peer.ID, note)
	}
	return beamPeer{}, out.String()
}

func progressLine(sent, total int64) string {
	if total <= 0 {
		return humanBytes(sent)
	}
	percent := sent * 100 / total
	if percent > 100 {
		percent = 100
	}
	return fmt.Sprintf("%d%%  %s / %s", percent, humanBytes(sent), humanBytes(total))
}
