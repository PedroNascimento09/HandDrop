package update

import (
	"regexp"
	"strings"
	"testing"
)

// checksumFor parses the release's installer-checksums.txt, which comes from
// the network. It must either find a well-formed SHA-256 for the exact asset
// or say nothing is available: returning a short or malformed digest would
// turn the update path into a comparison that can never fail.
func FuzzChecksumFor(f *testing.F) {
	const asset = "handdrop-setup_1.2.9.1_windows_amd64.exe"
	f.Add([]byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  "+asset+"\n"), asset)
	f.Add([]byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef *"+asset+"\n"), asset)
	f.Add([]byte(""), asset)
	f.Add([]byte("zz  "+asset), asset)
	f.Add([]byte(strings.Repeat("a", 63)), asset)

	shape := regexp.MustCompile(`^[0-9a-f]{64}$`)
	f.Fuzz(func(t *testing.T, body []byte, name string) {
		got := checksumFor(body, name)
		if got == "" {
			return
		}
		if !shape.MatchString(got) {
			t.Fatalf("checksumFor returned %q, which is not 64 lowercase hex characters", got)
		}
	})
}
