package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/version"
)

// The help and the shell completions read one command list, so every command
// is named by both and the version line carries the build number.
func TestHelpVersionAndCompletionsCoverEveryCommand(t *testing.T) {
	if got := versionText(); !strings.Contains(got, "HandDrop "+version.Version) {
		t.Fatalf("version line = %q", got)
	}
	usage := usageText()
	for _, command := range commands {
		if !strings.Contains(usage, "handdrop "+command.name) {
			t.Errorf("help does not list %q", command.name)
		}
	}
	for _, flag := range []string{"-port", "-lan", "-dir", "-announce", "-window", "-browser"} {
		if !strings.Contains(usage, flag) {
			t.Errorf("help does not list the run flag %q", flag)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell", "PowerShell"} {
		script, ok := completionScript(shell)
		if !ok || script == "" {
			t.Fatalf("no completion script for %q", shell)
		}
		for _, command := range commands {
			if !strings.Contains(script, command.name) {
				t.Errorf("%s completion does not list %q", shell, command.name)
			}
		}
	}
	if _, ok := completionScript("tcsh"); ok {
		t.Fatal("an unknown shell must not get a script")
	}
}

// `beam` accepts a PC's id, its full name, or the start of a name; an
// ambiguous or unknown choice lists what the person can type instead.
func TestPickPeerMatchesNameIDAndReportsChoices(t *testing.T) {
	peers := []beamPeer{
		{ID: "HandDrop-aaaa", Name: "Ana PC"},
		{ID: "HandDrop-bbbb", Name: "Ana Home", Offline: true},
		{ID: "HandDrop-cccc", Name: "Rui"},
	}
	peer, problem := pickPeer(peers, "rui")
	if problem != "" || peer.ID != "HandDrop-cccc" {
		t.Fatalf("pick rui = %+v, %q", peer, problem)
	}
	peer, problem = pickPeer(peers, "handdrop-aaaa")
	if problem != "" || peer.Name != "Ana PC" {
		t.Fatalf("pick by id = %+v, %q", peer, problem)
	}
	_, problem = pickPeer(peers, "ana")
	if !strings.Contains(problem, "more than one PC") || !strings.Contains(problem, "Ana PC") || !strings.Contains(problem, "Ana Home") {
		t.Fatalf("ambiguous pick = %q", problem)
	}
	_, problem = pickPeer(peers, "Zé")
	if !strings.Contains(problem, "no PC matches") || !strings.Contains(problem, "Rui") || !strings.Contains(problem, "(offline, paired)") {
		t.Fatalf("unknown pick = %q", problem)
	}
	_, problem = pickPeer(nil, "ana")
	if !strings.Contains(problem, "no HandDrop PC is nearby") {
		t.Fatalf("empty pick = %q", problem)
	}
}

func TestProgressLineShowsPercentAndBytes(t *testing.T) {
	if got := progressLine(512, 1024); got != "50%  512 B / 1.0 KB" {
		t.Fatalf("progress = %q", got)
	}
	if got := progressLine(10, 0); got != "10 B" {
		t.Fatalf("progress without total = %q", got)
	}
}

// `postDrop` builds the same multipart upload the window uses, and reads the
// drop id and phone URL the loopback server answers.
func TestPostDropUploadsTheFilesAndReturnsTheLink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, []byte("fake-jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/drop" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("file part: %v", err)
			return
		}
		defer file.Close()
		body, _ := io.ReadAll(file)
		if header.Filename != "photo.jpg" || string(body) != "fake-jpeg" {
			t.Errorf("uploaded %q with %q", header.Filename, body)
			return
		}
		io.WriteString(w, `{"ok":true,"id":"drop-1","url":"http://192.168.1.2:8778/d/drop-1"}`)
	}))
	defer server.Close()
	drop, err := postDrop(server.URL, []string{path})
	if err != nil {
		t.Fatalf("postDrop: %v", err)
	}
	if drop.ID != "drop-1" || drop.URL != "http://192.168.1.2:8778/d/drop-1" {
		t.Fatalf("drop = %+v", drop)
	}
}

// The app may fall back to the next free port when its preferred port is busy;
// the CLI commands that talk to it must find the server there too.
func TestLoopbackBaseFindsTheServerOnAFallbackPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if port < 3 {
		listener.Close()
		t.Skipf("port %d has no room below it", port)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"ok":true,"app":"HandDrop"}`)
	}))
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	defer server.Close()

	base := loopbackBase(port-2, time.Second)
	if want := fmt.Sprintf("http://127.0.0.1:%d", port); base != want {
		t.Fatalf("loopbackBase(%d) = %q, want %q", port-2, base, want)
	}
}

func TestTextNoteFileCarriesMessageAndTimestampName(t *testing.T) {
	dir := t.TempDir()
	stamp := time.Date(2026, 12, 24, 13, 5, 9, 0, time.Local)
	path, err := textNoteFile(dir, "hello from the PC", stamp)
	if err != nil {
		t.Fatalf("textNoteFile: %v", err)
	}
	if got := filepath.Base(path); got != "note-20261224-130509.txt" {
		t.Fatalf("note name = %q", got)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read note: %v", err)
	}
	if string(body) != "hello from the PC" {
		t.Fatalf("note body = %q", body)
	}
}

func TestExpandPathsWalksFoldersAndKeepsFiles(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "trip")
	if err := os.MkdirAll(filepath.Join(nested, "day1"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", filepath.Join("day1", "b.jpg")} {
		if err := os.WriteFile(filepath.Join(nested, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := expandPaths([]string{nested})
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expanded %d files: %v", len(files), files)
	}
	if _, err := expandPaths([]string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("a missing path must be reported")
	}
}
