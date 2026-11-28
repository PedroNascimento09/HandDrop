// Package applog keeps a small log file beside config.json. FotoShare is
// usually started by double-clicking an executable or a shortcut, so stderr
// goes nowhere: without this file, "it does not open" is the only report a
// user can give.
package applog

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// maxBytes keeps the file small enough to paste into a bug report. One old
// generation (fotoshare.log.1) is kept, so the pair never exceeds ~2 MB.
const maxBytes = 1 << 20

var (
	mu   sync.RWMutex
	path string
	file *os.File
)

// Setup opens fotoshare.log next to configPath and sends the standard logger
// to both the file and stderr. A failure is reported to the caller and leaves
// the default stderr logger untouched.
func Setup(configPath string) (string, error) {
	if configPath == "" {
		return "", errors.New("no config path")
	}
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "fotoshare.log")
	rotate(target)

	opened, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", err
	}

	mu.Lock()
	file = opened
	path = target
	mu.Unlock()

	log.SetOutput(io.MultiWriter(os.Stderr, opened))
	log.SetFlags(log.LstdFlags)
	return target, nil
}

// Close restores the plain stderr logger and releases the file, which Windows
// needs before the directory that holds it can be removed.
func Close() error {
	mu.Lock()
	opened := file
	file = nil
	path = ""
	mu.Unlock()

	log.SetOutput(os.Stderr)
	if opened != nil {
		return opened.Close()
	}
	return nil
}

// Path is the log file opened by Setup, or "" when logging to a file was not
// possible. It is safe to call from any goroutine.
func Path() string {
	mu.RLock()
	defer mu.RUnlock()
	return path
}

func rotate(target string) {
	info, err := os.Stat(target)
	if err != nil || info.Size() < maxBytes {
		return
	}
	_ = os.Remove(target + ".1")
	_ = os.Rename(target, target+".1")
}
