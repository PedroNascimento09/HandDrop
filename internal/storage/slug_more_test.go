package storage

import (
	"testing"
)

func TestSlugHandlesMixedAlphanumeric(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"a1b2c3", "a1b2c3"},
		{"1a2b3c", "1a2b3c"},
		{"test123test", "test123test"},
		{"2024-version", "2024-version"},
		{"v2.0.1", "v2-0-1"},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := slug(tc.input)
			if got != tc.expect {
				t.Errorf("slug(%q) = %q, want %q", tc.input, got, tc.expect)
			}
		})
	}
}

func TestSlugHandlesOnlyDashes(t *testing.T) {
	cases := []string{"-", "--", "---", "----"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			got := slug(name)
			// Should produce something reasonable, not panic
			if got == "" {
				t.Logf("slug(%q) = empty string", name)
			}
		})
	}
}

func TestSlugHandlesEdgeCases(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"", "device"},
		{"   ", "device"},
		{"...", "device"},
		{"---", "device"},
		{"...", "device"},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := slug(tc.input)
			if got != tc.expect {
				t.Errorf("slug(%q) = %q, want %q", tc.input, got, tc.expect)
			}
		})
	}
}
