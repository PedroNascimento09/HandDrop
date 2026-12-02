package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/inbox"
)

// streamEvents opens the SSE route against a real loopback server and returns
// everything it wrote until the handler returned or the timeout expired.
func streamEvents(t *testing.T, server *httptest.Server, id string, wait time.Duration) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/receive/"+id+"/events", nil)
	if err != nil {
		t.Fatalf("build the stream request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open the stream: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if got := resp.Header.Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

func TestReceiveEventsStreamsTheOpenState(t *testing.T) {
	h := newHarness(t)
	server := httptest.NewServer(h.server.Handler())
	defer server.Close()

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &reply); err != nil || reply.ID == "" {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}

	text := streamEvents(t, server, reply.ID, 300*time.Millisecond)

	if !strings.Contains(text, "retry: 1500") {
		t.Fatalf("the stream did not ask for a reconnect delay: %q", text)
	}
	if !strings.Contains(text, "data: ") {
		t.Fatalf("the stream carried no state: %q", text)
	}
	if !strings.Contains(text, `"state":"open"`) {
		t.Fatalf("the first state is not open: %q", text)
	}
}

func TestReceiveEventsEndsWithGone(t *testing.T) {
	h := newHarness(t)
	server := httptest.NewServer(h.server.Handler())
	defer server.Close()

	created := h.local(http.MethodPost, "/api/receive", nil, nil)
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &reply); err != nil || reply.ID == "" {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}

	// The card is closed while the phone-side panel is still listening.
	h.local(http.MethodDelete, "/api/receive/"+reply.ID, nil, nil)

	text := streamEvents(t, server, reply.ID, time.Second)
	if !strings.Contains(text, "event: gone") {
		t.Fatalf("a closed batch did not end the stream with gone: %q", text)
	}
}

func TestReceiveEventsFinishesOnDone(t *testing.T) {
	h := newHarness(t)
	server := httptest.NewServer(h.server.Handler())
	defer server.Close()

	request, ok := h.server.inbox.Add()
	if !ok {
		t.Fatal("inbox refused a new request")
	}
	files := []inbox.File{{Name: "IMG_1.png", Size: 8, Type: "image/png"}}
	if _, ok := h.server.inbox.BeginExpected(request.ID, 1); !ok {
		t.Fatal("begin failed")
	}
	if _, ok := h.server.inbox.Finish(request.ID, files, 1); !ok {
		t.Fatal("finish failed")
	}
	if _, ok := h.server.inbox.Commit(request.ID, files, 1); !ok {
		t.Fatal("commit failed")
	}

	// A committed batch is the end of the flow: one last event, then the
	// handler must return instead of ticking forever.
	start := time.Now()
	text := streamEvents(t, server, request.ID, 2*time.Second)
	if !strings.Contains(text, `"state":"done"`) {
		t.Fatalf("the final state is not done: %q", text)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("the stream kept the connection for %v after done", elapsed)
	}
}

// plainWriter is a ResponseWriter with no Flush, like an old middleware would
// produce. Streaming must be refused instead of silently buffering.
type plainWriter struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (w *plainWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *plainWriter) WriteHeader(code int) { w.code = code }

func (w *plainWriter) Write(body []byte) (int, error) { return w.body.Write(body) }

func TestReceiveEventsRefusesAWriterThatCannotStream(t *testing.T) {
	h := newHarness(t)
	writer := &plainWriter{}
	req := httptest.NewRequest(http.MethodGet, "/api/receive/anything/events", nil)

	h.server.handleReceiveEvents(writer, req)

	if writer.code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", writer.code)
	}
	if !strings.Contains(writer.body.String(), "streaming unavailable") {
		t.Fatalf("body = %q, want a clear refusal", writer.body.String())
	}
}
