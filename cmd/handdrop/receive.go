package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

// runReceive makes a receive code through the loopback server, shows the URL
// and QR for the phone, and waits for one batch. When the phone finishes, the
// batch is saved to the chosen folder unless auto-save already did it.
func runReceive(args []string) {
	flags := flag.NewFlagSet("receive", flag.ExitOnError)
	port := flags.Int("port", 0, "HandDrop port (default: from config)")
	folder := flags.String("folder", "", "save into this folder (default: the app's receive folder)")
	zipBatch := flags.Bool("zip", false, "store the batch as one ZIP file")
	timeout := flags.Duration("timeout", 10*time.Minute, "how long to wait for a phone")
	flags.Parse(args)
	zipSet := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "zip" {
			zipSet = true
		}
	})
	portNum := cliPort(*port)
	base := loopbackBase(portNum, 1500*time.Millisecond)
	if base == "" {
		base = fmt.Sprintf("http://127.0.0.1:%d", portNum)
	}
	client := localhttp.Client(10 * time.Second)

	request := map[string]any{}
	if *folder != "" {
		request["folder"] = *folder
	}
	if zipSet {
		request["zip"] = *zipBatch
	}
	body, _ := json.Marshal(request)
	response, err := client.Post(base+"/api/receive", "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "receive: HandDrop is not running on port %d (%v)\n", portNum, err)
		os.Exit(1)
	}
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	response.Body.Close()
	var created struct {
		OK      bool   `json:"ok"`
		ID      string `json:"id"`
		URL     string `json:"url"`
		Folder  string `json:"folder"`
		Zip     bool   `json:"zip"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || !created.OK {
		reason := created.Error
		if reason == "" {
			reason = created.Message
		}
		if reason == "" {
			reason = "unexpected answer: " + string(raw)
		}
		fmt.Fprintf(os.Stderr, "receive: %s\n", reason)
		os.Exit(1)
	}

	mode := "files"
	if created.Zip {
		mode = "one ZIP file"
	}
	printQR(fmt.Sprintf("HandDrop receive code\nScan with your phone. Saving as %s to:\n%s\n", mode, created.Folder), created.URL)
	fmt.Println("Waiting for a phone batch… (Ctrl+C cancels the code)")

	deadline := time.Now().Add(*timeout)
	for time.Now().Before(deadline) {
		stateRaw, status, err := getJSONBytes(client, base+"/api/receive/"+created.ID)
		if err != nil || status == http.StatusNotFound || status == http.StatusGone {
			fmt.Fprintln(os.Stderr, "receive: that code expired or was cancelled")
			os.Exit(1)
		}
		if status != http.StatusOK {
			time.Sleep(time.Second)
			continue
		}
		var state struct {
			State  string `json:"state"`
			Count  int    `json:"count"`
			Error  string `json:"error"`
			Folder string `json:"folder"`
			Saved  int    `json:"saved"`
			Files  []struct {
				Name string `json:"name"`
			} `json:"files"`
		}
		_ = json.Unmarshal(stateRaw, &state)
		switch state.State {
		case "open", "sending", "":
			time.Sleep(time.Second)
			continue
		case "pending":
			saveRaw, saveStatus, saveErr := postJSONBytes(client, base+"/api/receive/"+created.ID+"/save", map[string]any{})
			var saved struct {
				OK      bool   `json:"ok"`
				Saved   int    `json:"saved"`
				Folder  string `json:"folder"`
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(saveRaw, &saved)
			if saveErr != nil || saveStatus != http.StatusOK || !saved.OK {
				reason := saved.Error
				if reason == "" {
					reason = saved.Message
				}
				if reason == "" && saveErr != nil {
					reason = saveErr.Error()
				}
				if saveStatus == http.StatusConflict && saved.Error == "already saved" {
					fmt.Printf("Saved to %s\n", state.Folder)
					return
				}
				fmt.Fprintf(os.Stderr, "receive: could not save: %s\n", reason)
				os.Exit(1)
			}
			target := saved.Folder
			if target == "" {
				target = state.Folder
			}
			reportSaved(target, saved.Saved, state.Files)
			return
		case "done":
			reportSaved(created.Folder, state.Count, state.Files)
			return
		default:
			// A state this CLI does not know is reported, not looped on.
			if state.Error != "" {
				fmt.Fprintf(os.Stderr, "receive: %s\n", state.Error)
			} else {
				fmt.Fprintf(os.Stderr, "receive: unexpected state %q\n", state.State)
			}
			os.Exit(1)
		}
	}
	// The code is short-lived and nobody used it: remove it so it does not
	// sit in the window's Receive list after the CLI gives up.
	cancel, cancelErr := http.NewRequest(http.MethodDelete, base+"/api/receive/"+created.ID, nil)
	if cancelErr == nil {
		if response, err := client.Do(cancel); err == nil {
			response.Body.Close()
		}
	}
	fmt.Fprintln(os.Stderr, "receive: timed out waiting for a phone")
	os.Exit(1)
}

func reportSaved(folder string, count int, files []struct {
	Name string `json:"name"`
}) {
	if count == 0 {
		count = len(files)
	}
	if folder != "" {
		fmt.Printf("Saved %d file(s) to %s\n", count, folder)
	} else {
		fmt.Printf("Saved %d file(s)\n", count)
	}
	for _, file := range files {
		if file.Name != "" {
			fmt.Printf("  %s\n", file.Name)
		}
	}
}

// getJSONBytes and postJSONBytes are the small loopback calls the CLI shares.
func getJSONBytes(client *http.Client, url string) ([]byte, int, error) {
	response, err := client.Get(url)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return body, response.StatusCode, err
}

func postJSONBytes(client *http.Client, url string, payload any) ([]byte, int, error) {
	raw, _ := json.Marshal(payload)
	response, err := client.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return body, response.StatusCode, err
}
