// Package localhttp builds the HTTP clients HandDrop uses for its own loopback
// server and for paired HandDrop PCs on the local network.
//
// When the user turns on HTTPS the server presents a self-signed certificate
// for the LAN, so these clients accept it without a CA install step. The rule
// is scoped to this package on purpose: the release check and the installer
// download talk to the internet and keep the standard transport, which
// verifies TLS normally.
package localhttp

import (
	"crypto/tls"
	"net/http"
	"time"
)

// Transport is the shared transport for loopback and paired-PC calls. It does
// not use a proxy: these requests never leave the local network.
var Transport = &http.Transport{
	ForceAttemptHTTP2:   true,
	MaxIdleConns:        64,
	IdleConnTimeout:     90 * time.Second,
	TLSHandshakeTimeout: 10 * time.Second,
	// codeql[go/disabled-certificate-check] HandDrop's own self-signed LAN certificate; never used for internet hosts.
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
}

// Client returns a client with the local transport and the given timeout.
// A non-positive timeout means no overall deadline, for long transfers.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: Transport}
}
