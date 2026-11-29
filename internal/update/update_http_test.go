package update

import "testing"

func TestAssetHostsAreRestricted(t *testing.T) {
	for _, raw := range []string{
		"http://github.com/PedroNascimento09/HandDrop/releases/download/v1/a.exe",
		"https://example.com/PedroNascimento09/HandDrop/releases/download/v1/a.exe",
		"https://github.com/other/repo/releases/download/v1/a.exe",
	} {
		if _, err := get(t.Context(), nil, raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
