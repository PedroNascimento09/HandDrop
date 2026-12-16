package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/qr"
)

// runSend creates a PC-to-phone batch through the loopback server, prints
// the phone URL and the QR in the terminal, and with --wait polls until
// the phone says done or the deadline passes.
func runSend(args []string) {
	flags := flag.NewFlagSet("send", flag.ExitOnError)
	port := flags.Int("port", 0, "HandDrop port (default: from config)")
	wait := flags.Bool("wait", false, "wait until the phone finishes the batch")
	timeout := flags.Duration("timeout", 5*time.Minute, "wait deadline with --wait")
	flags.Parse(args)
	if flags.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: handdrop send [--wait] <file...>")
		os.Exit(2)
	}
	if *port <= 0 {
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "config: %v\n", err)
			os.Exit(1)
		}
		*port = cfg.Normalize().Port
	}

	// Expand folders: the window and the tray do the same, so the CLI
	// does not become the one path that cannot send a folder.
	var files []string
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "send: %v\n", err)
			os.Exit(1)
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		root := filepath.Clean(arg)
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			files = append(files, path)
			return nil
		})
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "send: no files found")
		os.Exit(1)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "send: %s: %v\n", path, err)
			os.Exit(1)
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filepath.Base(path)))
		part, err := writer.CreatePart(header)
		if err != nil {
			f.Close()
			fmt.Fprintf(os.Stderr, "send: %v\n", err)
			os.Exit(1)
		}
		if _, err := io.Copy(part, f); err != nil {
			f.Close()
			fmt.Fprintf(os.Stderr, "send: %s: %v\n", path, err)
			os.Exit(1)
		}
		f.Close()
	}
	writer.Close()

	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/drop", *port), &body)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: HandDrop is not running on port %d (%v)\n", *port, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var created struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || !created.OK {
		fmt.Fprintf(os.Stderr, "send: %s\n", created.Error)
		if created.Error == "" {
			fmt.Fprintf(os.Stderr, "send: unexpected answer: %s\n", string(raw))
		}
		os.Exit(1)
	}

	fmt.Printf("HandDrop: %d file(s)\nScan with your phone camera:\n\n", len(files))
	fmt.Println(created.URL)
	if modules, err := qr.Modules(created.URL); err == nil {
		for _, row := range modules {
			line := make([]byte, 0, len(row)*2)
			for _, dark := range row {
				if dark {
					line = append(line, ' ', ' ')
				} else {
					line = append(line, '#', '#')
				}
			}
			fmt.Println(string(line))
		}
	}
	if !*wait {
		return
	}
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(*timeout)
	for time.Now().Before(deadline) {
		status, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/drop/%s/status", *port, created.ID))
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		var state struct {
			Done bool `json:"done"`
		}
		_ = json.NewDecoder(io.LimitReader(status.Body, 4096)).Decode(&state)
		status.Body.Close()
		if state.Done {
			fmt.Println("done: the phone finished the batch")
			return
		}
		time.Sleep(time.Second)
	}
	fmt.Fprintln(os.Stderr, "send: timed out waiting for the phone")
	os.Exit(1)
}
