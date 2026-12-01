package applog

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tempDir is t.TempDir with the patience Windows needs. A guard or the search
// indexer can hold a freshly written log for a moment, and RemoveAll then
// reports ERROR_DIR_NOT_EMPTY instead of waiting for the handle to go.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "applog-"+t.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = Close()
		for attempt := 0; attempt < 40; attempt++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	})
	return dir
}

func TestSetupWritesNextToTheConfig(t *testing.T) {
	dir := tempDir(t)
	configPath := filepath.Join(dir, "HandDrop", "config.json")

	target, err := Setup(configPath)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if target != filepath.Join(dir, "HandDrop", "handdrop.log") {
		t.Fatalf("log path = %s", target)
	}
	if Path() != target {
		t.Fatalf("Path() = %q, want %q", Path(), target)
	}

	log.Print("hello from the test")

	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(body), "hello from the test") {
		t.Fatalf("the message did not reach the file: %q", body)
	}
}

func TestSetupRotatesAFullLog(t *testing.T) {
	dir := tempDir(t)
	configPath := filepath.Join(dir, "config.json")
	target := filepath.Join(dir, "handdrop.log")

	if err := os.WriteFile(target, []byte(strings.Repeat("x", maxBytes)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Setup(configPath); err != nil {
		t.Fatalf("setup: %v", err)
	}

	if _, err := os.Stat(target + ".1"); err != nil {
		t.Fatalf("the full log was not kept as .1: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("a fresh log was not created: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("the fresh log should start empty, got %d bytes", info.Size())
	}
}

func TestSetupRefusesAnEmptyPath(t *testing.T) {
	if _, err := Setup(""); err == nil {
		t.Fatal("an empty config path must be refused")
	}
}
