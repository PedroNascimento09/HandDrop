package main

import (
	"bytes"
	"context"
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
)

// watchFolders polls each configured folder every few seconds. A new stable
// file is sent to the phone as a drop, exactly like a tray drop. Stability
// (same size twice, 2 seconds old) avoids sending a file that is still being
// written by another app.
func watchFolders(ctx context.Context, cfg config.Config, port int) {
	if len(cfg.WatchFolders) == 0 {
		return
	}
	seen := map[string]int64{}
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for _, folder := range cfg.WatchFolders {
			files, err := filepath.Glob(filepath.Join(folder, "*"))
			if err != nil {
				continue
			}
			for _, path := range files {
				info, err := os.Stat(path)
				if err != nil || info.IsDir() || info.Size() == 0 {
					continue
				}
				if time.Since(info.ModTime()) < 2*time.Second {
					continue
				}
				if prev, ok := seen[path]; ok && prev == info.Size() {
					continue
				}
				seen[path] = info.Size()
				sendOne(port, path)
			}
		}
	}
}

func sendOne(port int, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, filepath.Base(path)))
	part, err := writer.CreatePart(header)
	if err != nil {
		return
	}
	if _, err := io.Copy(part, f); err != nil {
		return
	}
	writer.Close()
	base := loopbackBase(port, 1200*time.Millisecond)
	if base == "" {
		base = fmt.Sprintf("http://127.0.0.1:%d", port)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/api/drop", &body)
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	client := localhttp.Client(6 * time.Hour)
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
