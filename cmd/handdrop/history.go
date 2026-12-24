package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

// runHistory prints what HandDrop received, newest first, from the loopback
// history endpoint. It never changes anything and works whether the running
// app serves plain HTTP or its own HTTPS.
func runHistory(args []string) {
	flags := flag.NewFlagSet("history", flag.ExitOnError)
	port := flags.Int("port", 0, "HandDrop port (default: from config)")
	limit := flags.Int("limit", 20, "how many entries to print (0 = all)")
	asJSON := flags.Bool("json", false, "print the raw JSON")
	flags.Parse(args)
	if *port <= 0 {
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "config: %v\n", err)
			os.Exit(1)
		}
		*port = cfg.Normalize().Port
	}
	raw, err := fetchHistory(localhttp.Client(1500*time.Millisecond), *port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "HandDrop is not running on port %d.\n", *port)
		os.Exit(1)
	}
	if *asJSON {
		fmt.Println(string(raw))
		return
	}
	var reply struct {
		Folder  string `json:"folder"`
		Entries []struct {
			At     time.Time `json:"at"`
			Name   string    `json:"name"`
			Rel    string    `json:"rel"`
			Size   int64     `json:"size"`
			Source string    `json:"source"`
			Exists bool      `json:"exists"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		fmt.Fprintf(os.Stderr, "history: %v\n", err)
		os.Exit(1)
	}
	if len(reply.Entries) == 0 {
		fmt.Println("Nothing received yet.")
		return
	}
	entries := reply.Entries
	if *limit > 0 && len(entries) > *limit {
		entries = entries[:*limit]
	}
	if reply.Folder != "" {
		fmt.Printf("Saving to %s\n", reply.Folder)
	}
	for _, entry := range entries {
		name := entry.Name
		if entry.Rel != "" {
			name = entry.Rel
		}
		missing := ""
		if !entry.Exists {
			missing = "  (missing)"
		}
		fmt.Printf("%s  %-10s  %-10s  %s%s\n", entry.At.Local().Format("2006-01-02 15:04"),
			humanBytes(entry.Size), entry.Source, name, missing)
	}
}

// fetchHistory reads /api/history from the first HandDrop server on port or
// the nine ports above it, trying HTTPS before HTTP on each one.
func fetchHistory(client *http.Client, port int) ([]byte, error) {
	for offset := 0; offset < 10; offset++ {
		candidate := port + offset
		for _, scheme := range []string{"https", "http"} {
			response, err := client.Get(fmt.Sprintf("%s://127.0.0.1:%d/api/history", scheme, candidate))
			if err != nil {
				continue
			}
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
			response.Body.Close()
			if readErr != nil || response.StatusCode != http.StatusOK {
				continue
			}
			return body, nil
		}
	}
	return nil, fmt.Errorf("no HandDrop server answered")
}

// humanBytes formats a size the way the window and the pages do: one decimal
// for KB and above, whole bytes below.
func humanBytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(size)
	for _, unit := range units {
		value /= 1024
		if value < 1024 || unit == units[len(units)-1] {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%d B", size)
}
