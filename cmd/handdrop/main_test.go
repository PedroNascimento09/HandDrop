package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

func TestBannerShowsBothDoorsAndTheDestination(t *testing.T) {
	text := banner("http://127.0.0.1:8778", "http://192.168.1.20:8778", "/photos", "0.0.0.0:8778", true, "heif-convert")

	for _, want := range []string{
		"http://127.0.0.1:8778/",
		"http://192.168.1.20:8778",
		"/photos",
		"heif-convert",
		"announced with mDNS",
		"Access PIN:     set in Settings",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("banner is missing %q:\n%s", want, text)
		}
	}
}

func TestBannerIsHonestWithoutDiscoveryOrConversion(t *testing.T) {
	text := banner("http://127.0.0.1:8778", "http://192.168.1.20:8778", "/photos", "0.0.0.0:8778", false, "")
	if !strings.Contains(text, "Automatic discovery is off") {
		t.Fatalf("a host without discovery must say so:\n%s", text)
	}
	if !strings.Contains(text, "HEIC preview:   disabled") {
		t.Fatalf("no converter must be reported, not hidden:\n%s", text)
	}
}

func TestStatusReportNamesTheRunningState(t *testing.T) {
	state := statusState{
		PC:       "Office PC",
		Version:  "9.9.9",
		Address:  "http://192.168.1.20:8778",
		Folder:   `C:\Users\me\Downloads\HandDrop`,
		Paused:   true,
		Received: []any{1, 2},
		Pairs:    []any{1},
	}
	drop := struct {
		ID    string `json:"id"`
		Count int    `json:"count"`
	}{ID: "abc", Count: 3}
	state.Drop = &drop

	report := statusReport(state, 8778)
	for _, want := range []string{
		"HandDrop 9.9.9", "http://127.0.0.1:8778", "Office PC",
		"http://192.168.1.20:8778", `C:\Users\me\Downloads\HandDrop`,
		"paused", "2 files", "Linked phones: 1", "3 files waiting",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("status report is missing %q:\n%s", want, report)
		}
	}
}

// `handdrop history` probes HTTPS first on each port and falls back to HTTP,
// so it must find a plain loopback server and read its history rows.
func TestHistoryFindsTheServerOnAPlainLoopbackPort(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"folder":"C:\\Inbox","count":1,"entries":[{"at":"2026-12-18T10:00:00Z","name":"photo.jpg","path":"C:\\Inbox\\photo.jpg","size":2048,"source":"phone","exists":true}]}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	port, err := strconv.Atoi(strings.TrimPrefix(server.URL, "http://127.0.0.1:"))
	if err != nil {
		t.Fatalf("test server url %q: %v", server.URL, err)
	}
	raw, err := fetchHistory(localhttp.Client(2*time.Second), port)
	if err != nil {
		t.Fatalf("fetchHistory: %v", err)
	}
	if !strings.Contains(string(raw), "photo.jpg") {
		t.Fatalf("history reply = %s, want the row from the test server", raw)
	}
}

func TestListenWithFallbackSkipsABusyPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port

	listener, actual, err := listenWithFallback("127.0.0.1", port)
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	defer listener.Close()

	if actual == port {
		t.Fatal("the busy port was reported as taken")
	}
	if actual <= port || actual > port+9 {
		t.Fatalf("fallback used port %d, wanted one of %d..%d", actual, port+1, port+9)
	}
	if got := listener.Addr().(*net.TCPAddr).Port; got != actual {
		t.Fatalf("reported port %d does not match the listener %d", actual, got)
	}
}
