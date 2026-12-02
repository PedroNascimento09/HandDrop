package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/session"
)

func TestKeepAliveExtendsTheSessionWhileTheTabIsOpen(t *testing.T) {
	h := newHarness(t)

	rec := h.local(http.MethodPost, "/api/keepalive", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("keep-alive: %d %s", rec.Code, rec.Body.String())
	}

	var reply struct {
		OK        bool      `json:"ok"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("keep-alive reply is not JSON: %v", err)
	}
	if !reply.OK {
		t.Fatal("keep-alive did not report ok")
	}
	if !reply.ExpiresAt.After(time.Now()) {
		t.Fatalf("expiresAt = %v, want a future instant", reply.ExpiresAt)
	}
	if got, want := reply.ExpiresAt, h.sess.ExpiresAt(); !got.Equal(want) {
		t.Fatalf("expiresAt = %v, want the session's own %v", got, want)
	}
}

func TestKeepAliveRefusesAnExpiredSession(t *testing.T) {
	// A tab left open past the code's life must be told the session is
	// gone instead of extending it forever. The harness keeps a ten-minute
	// session, so this test installs an already expired one.
	h := newHarness(t)
	h.server.session = session.New("Test PC", time.Millisecond)
	time.Sleep(5 * time.Millisecond)

	rec := h.local(http.MethodPost, "/api/keepalive", nil, nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("keep-alive on an expired session: %d %s", rec.Code, rec.Body.String())
	}
}
