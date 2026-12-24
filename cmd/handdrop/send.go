package main

import (
	"bytes"
	"encoding/json"
	"errors"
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
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
	"github.com/PedroNascimento09/handdrop/internal/qr"
)

// cliPort turns --port (0 means "not given") into the port to talk to.
func cliPort(port int) int {
	if port > 0 {
		return port
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
	return cfg.Normalize().Port
}

// expandPaths turns file and folder arguments into a flat file list, the same
// way the window and the tray do, so the CLI is not the one path that cannot
// send a folder.
func expandPaths(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		root := filepath.Clean(arg)
		if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			files = append(files, path)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return files, nil
}

type createdDrop struct {
	ID  string
	URL string
}

// postDrop uploads files as one open drop through the loopback server and
// returns its id and phone URL. `send` and `beam` share this path.
func postDrop(base string, files []string) (createdDrop, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return createdDrop{}, fmt.Errorf("%s: %w", path, err)
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filepath.Base(path)))
		part, err := writer.CreatePart(header)
		if err != nil {
			f.Close()
			return createdDrop{}, err
		}
		if _, err := io.Copy(part, f); err != nil {
			f.Close()
			return createdDrop{}, fmt.Errorf("%s: %w", path, err)
		}
		f.Close()
	}
	writer.Close()

	req, err := http.NewRequest(http.MethodPost, base+"/api/drop", &body)
	if err != nil {
		return createdDrop{}, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := localhttp.Client(0).Do(req)
	if err != nil {
		return createdDrop{}, fmt.Errorf("HandDrop is not running (%v)", err)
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
		if created.Error != "" {
			return createdDrop{}, errors.New(created.Error)
		}
		return createdDrop{}, fmt.Errorf("unexpected answer: %s", string(raw))
	}
	return createdDrop{ID: created.ID, URL: created.URL}, nil
}

// textNoteFile writes the note the phone will open as a .txt, named after the
// moment it was sent so two notes never collide in one batch.
func textNoteFile(dir, text string, now time.Time) (string, error) {
	path := filepath.Join(dir, "note-"+now.Format("20060102-150405")+".txt")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// printQR prints a title, the URL and a scannable QR in the console.
func printQR(title, url string) {
	fmt.Println(title)
	fmt.Println(url)
	if modules, err := qr.Modules(url); err == nil {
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
}

// runSend creates a PC-to-phone batch through the loopback server, prints
// the phone URL and the QR in the terminal, and with --wait polls until
// the phone says done or the deadline passes.
func runSend(args []string) {
	flags := flag.NewFlagSet("send", flag.ExitOnError)
	port := flags.Int("port", 0, "HandDrop port (default: from config)")
	wait := flags.Bool("wait", false, "wait until the phone finishes the batch")
	timeout := flags.Duration("timeout", 5*time.Minute, "wait deadline with --wait")
	text := flags.String("text", "", "send a text note or link as a .txt file")
	flags.Parse(args)
	if flags.NArg() == 0 && *text == "" {
		fmt.Fprintln(os.Stderr, "usage: handdrop send [--wait] [--text MESSAGE] <file...>")
		os.Exit(2)
	}
	portNum := cliPort(*port)
	var files []string
	if flags.NArg() > 0 {
		expanded, err := expandPaths(flags.Args())
		if err != nil {
			fmt.Fprintf(os.Stderr, "send: %v\n", err)
			os.Exit(1)
		}
		files = expanded
	}
	if *text != "" {
		dir, err := os.MkdirTemp("", "handdrop-note-*")
		if err != nil {
			fmt.Fprintf(os.Stderr, "send: %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(dir)
		note, err := textNoteFile(dir, *text, time.Now())
		if err != nil {
			fmt.Fprintf(os.Stderr, "send: %v\n", err)
			os.Exit(1)
		}
		files = append(files, note)
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "send: no files found")
		os.Exit(1)
	}

	base := loopbackBase(portNum, 1200*time.Millisecond)
	if base == "" {
		base = fmt.Sprintf("http://127.0.0.1:%d", portNum)
	}
	created, err := postDrop(base, files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: %v\n", err)
		os.Exit(1)
	}

	label := fmt.Sprintf("%d file(s)", len(files))
	if *text != "" && flags.NArg() == 0 {
		label = "1 note"
	}
	printQR(fmt.Sprintf("HandDrop: %s\nScan with your phone camera:\n", label), created.URL)
	if !*wait {
		return
	}
	client := localhttp.Client(5 * time.Second)
	deadline := time.Now().Add(*timeout)
	for time.Now().Before(deadline) {
		status, err := client.Get(base + "/api/drop/" + created.ID + "/status")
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
