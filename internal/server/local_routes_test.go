package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestEveryLocalRouteRefusesForeignCallers walks the routes the server itself
// recorded as loopback-only, so a new local route cannot be added without
// proving it refuses a LAN peer, a foreign Host, a foreign Origin, a
// proxy-forwarded request and a cross-site fetch.
func TestEveryLocalRouteRefusesForeignCallers(t *testing.T) {
	h := newHarness(t)
	if len(h.server.localRoutes) < 20 {
		t.Fatalf("only %d local routes recorded; registrations must go through s.local", len(h.server.localRoutes))
	}

	denied := []struct {
		name    string
		remote  string
		host    string
		headers map[string]string
	}{
		{"a LAN peer", "192.168.1.77:5555", "127.0.0.1:8778", nil},
		{"a foreign Host", "127.0.0.1:4444", "evil.example", nil},
		{"a foreign Origin", "127.0.0.1:4444", "127.0.0.1:8778", map[string]string{"Origin": "http://evil.example"}},
		{"a forwarded request", "127.0.0.1:4444", "127.0.0.1:8778", map[string]string{"X-Forwarded-For": "203.0.113.9"}},
		{"a cross-site fetch", "127.0.0.1:4444", "127.0.0.1:8778", map[string]string{"Sec-Fetch-Site": "cross-site"}},
	}

	for _, pattern := range h.server.localRoutes {
		method, path, ok := strings.Cut(pattern, " ")
		if !ok {
			t.Fatalf("route pattern %q has no method", pattern)
		}
		path = strings.ReplaceAll(path, "{id}", "example-id")

		for _, attempt := range denied {
			if code := localRouteCode(h, method, path, attempt.remote, attempt.host, attempt.headers); code != http.StatusForbidden {
				t.Errorf("%s %s from %s: status %d, want 403", method, path, attempt.name, code)
			}
		}
	}
}

// TestLoopbackStillReachesTheWindow proves the gate above is not simply
// refusing everything: the paths the window polls must stay reachable from
// loopback. Only read-only handlers are listed, because the write handlers
// open dialogs or reach the network.
func TestLoopbackStillReachesTheWindow(t *testing.T) {
	h := newHarness(t)

	for _, target := range []struct{ method, path string }{
		{"GET", "/api/state"},
		{"GET", "/api/received"},
		{"GET", "/api/pairs"},
		{"GET", "/api/diagnostics"},
		{"GET", "/api/update/progress"},
		{"GET", "/api/phone/inbox"},
		{"GET", "/api/drop/example-id/status"},
	} {
		if code := localRouteCode(h, target.method, target.path, "127.0.0.1:4444", "127.0.0.1:8778", nil); code == http.StatusForbidden {
			t.Errorf("%s %s refused a loopback request", target.method, target.path)
		}
	}
}

func localRouteCode(h *harness, method, path, remote, host string, headers map[string]string) int {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remote
	req.Host = host
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, req)
	return rec.Code
}
