package storage

import "testing"

func TestSlugHandlesVariousInputs(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"iPhone 15 Pro", "iphone-15-pro"},
		{"Samsung Galaxy S24", "samsung-galaxy-s24"},
		{"Pixel_8_Pro", "pixel-8-pro"},
		{"", "device"},
		{"   ", "device"},
		{"12345", "12345"},
		{"a.b.c", "a-b-c"},
		{"a--b--c", "a-b-c"},
		{"a___b___c", "a-b-c"},
		{"a   b   c", "a-b-c"},
		{"a-b-c", "a-b-c"},
		{"a.b.c.d.e", "a-b-c-d-e"},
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

func TestSlugTruncatesLongNames(t *testing.T) {
	longName := ""
	for i := 0; i < 50; i++ {
		longName += "a"
	}

	got := slug(longName)
	if len(got) > 24 {
		t.Fatalf("slug returned name longer than 24 chars: %d", len(got))
	}
}

func TestSlugHandlesUnicode(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"café", "cafe"},
		{"naïve", "naive"},
		{"über", "uber"},
		{"señor", "senor"},
		{"Björk", "bjork"},
		{"Düsseldorf", "dusseldorf"},
		{"Zürich", "zurich"},
		{"München", "munchen"},
		{"Köln", "koln"},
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

func TestSlugHandlesAccents(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"é", "e"},
		{"è", "e"},
		{"ê", "e"},
		{"ë", "e"},
		{"á", "a"},
		{"à", "a"},
		{"â", "a"},
		{"ã", "a"},
		{"ä", "a"},
		{"å", "a"},
		{"ç", "c"},
		{"í", "i"},
		{"ì", "i"},
		{"î", "i"},
		{"ï", "i"},
		{"ñ", "n"},
		{"ó", "o"},
		{"ò", "o"},
		{"ô", "o"},
		{"õ", "o"},
		{"ö", "o"},
		{"ø", "o"},
		{"ú", "u"},
		{"ù", "u"},
		{"û", "u"},
		{"ü", "u"},
		{"ý", "y"},
		{"ÿ", "y"},
		{"ß", "s"},
	}

	for _, tc := range cases {
		t.Run(string(tc.input[0]), func(t *testing.T) {
			got := slug(tc.input)
			if got != tc.expect {
				t.Errorf("slug(%q) = %q, want %q", tc.input, got, tc.expect)
			}
		})
	}
}

func TestSlugHandlesSpecialCharacters(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"iPhone 15 Pro Max", "iphone-15-pro-max"},
		{"Pixel 8 Pro", "pixel-8-pro"},
		{"Galaxy S24 Ultra", "galaxy-s24-ultra"},
		{"Xiaomi 14 Pro", "xiaomi-14-pro"},
		{"OnePlus 12", "oneplus-12"},
		{"Nothing Phone (2)", "nothing-phone-2"},
		{"Sony Xperia 1 V", "sony-xperia-1-v"},
		{"Motorola Edge 40", "motorola-edge-40"},
		{"Nokia G42", "nokia-g42"},
		{"Realme GT 5", "realme-gt-5"},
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

func TestSlugHandlesPhoneNames(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"Samsung Galaxy S23 Ultra", "samsung-galaxy-s23-ultra"},
		{"iPhone 14 Pro Max", "iphone-14-pro-max"},
		{"Google Pixel 7a", "google-pixel-7a"},
		{"Xiaomi Redmi Note 12", "xiaomi-redmi-note-12"},
		{"Huawei P60 Pro", "huawei-p60-pro"},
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
