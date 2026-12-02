//go:build windows

package appui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The window must not download and decode the same state on every tick.
func TestFetchUsesStateETag(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The window also posts its one-time welcome flag in the background;
		// only the state round-trip is what this test measures.
		if r.URL.Path != "/api/state" {
			http.NotFound(w, r)
			return
		}
		requests++
		const tag = `W/"state-one"`
		if r.Header.Get("If-None-Match") == tag {
			w.Header().Set("ETag", tag)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"pc":"Test PC","theme":"light"}`)
	}))
	defer server.Close()

	window := &Window{base: server.URL, fast: server.Client()}
	if !window.fetch() {
		t.Fatal("the first state response should be painted")
	}
	if window.fetch() {
		t.Fatal("an unchanged state must not cause a repaint")
	}
	if requests != 2 {
		t.Fatalf("state requests = %d, want 2", requests)
	}
	if window.state.PC != "Test PC" {
		t.Fatalf("last good state was lost: %#v", window.state)
	}
}

func TestPollReceiveUsesETag(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		const tag = `W/"receive-one"`
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"state":"open","scanned":true,"files":[]}`)
	}))
	defer server.Close()

	window := &Window{
		base:    server.URL,
		fast:    server.Client(),
		receive: &request{id: "req1"},
	}
	window.pollReceive(server.Client(), "req1")
	if window.receive == nil || !window.receive.scanned || window.receive.etag == "" {
		t.Fatalf("first receive state was not kept: %#v", window.receive)
	}
	window.pollReceive(server.Client(), "req1")
	if requests != 2 {
		t.Fatalf("receive requests = %d, want 2", requests)
	}
}
