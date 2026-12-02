//go:build windows

package appui

import (
	"strings"
	"testing"
)

func TestUICatalogsCoverEveryLanguageAndString(t *testing.T) {
	if len(uiCatalogs) < 14 {
		t.Fatalf("only %d native catalogues", len(uiCatalogs))
	}
	base := uiCatalogs["es"].Strings
	if len(base) < 200 {
		t.Fatalf("catalogue looks empty: %d strings", len(base))
	}
	for code, catalog := range uiCatalogs {
		if catalog.Name == "" {
			t.Fatalf("%s has no native name", code)
		}
		if len(catalog.Strings) != len(base) {
			t.Fatalf("%s has %d strings, want %d", code, len(catalog.Strings), len(base))
		}
		for key, value := range catalog.Strings {
			if value == "" {
				t.Fatalf("%s: empty translation for %q", code, key)
			}
			if strings.Contains(value, "⟦") {
				t.Fatalf("%s: unreplaced brand token in %q", code, key)
			}
			if strings.Contains(key, "HandDrop") && !strings.Contains(value, "HandDrop") {
				t.Fatalf("%s: brand translated in %q => %q", code, key, value)
			}
		}
		if len(catalog.Rules) != 9 {
			t.Fatalf("%s has %d rules, want 9", code, len(catalog.Rules))
		}
	}
}

func TestTranslateUIUsesTheChosenLanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	setUILanguage("es")
	if got := translateUI("Settings"); got == "Settings" || got == "" {
		t.Fatalf("Settings = %q", got)
	}
	if got := translateUI("READY TO CONNECT"); got == "READY TO CONNECT" || got == "" {
		t.Fatalf("heading = %q", got)
	}
	if got := translateUI("and 3 more"); got == "and 3 more" || got == "" {
		t.Fatalf("rule = %q", got)
	}
	if got := translateUI("Sending 3 files…"); got == "Sending 3 files…" || got == "" {
		t.Fatalf("sending rule = %q", got)
	}
	if got := translateUI("Or press Ctrl+Shift+H"); got == "Or press Ctrl+Shift+H" || got == "" {
		t.Fatalf("shortcut rule = %q", got)
	}

	setUILanguage("ru")
	if got := translateUI("3 files · 12 MB"); !strings.HasPrefix(got, "3 файла") {
		t.Fatalf("russian few = %q", got)
	}
	if got := translateUI("5 files · 12 MB"); !strings.HasPrefix(got, "5 файлов") {
		t.Fatalf("russian many = %q", got)
	}
	setUILanguage("pl")
	if got := translateUI("3 files · 12 MB"); !strings.HasPrefix(got, "3 pliki") {
		t.Fatalf("polish few = %q", got)
	}
	if got := translateUI("5 files · 12 MB"); !strings.HasPrefix(got, "5 plików") {
		t.Fatalf("polish many = %q", got)
	}
	setUILanguage("ar")
	if got := translateUI("2 files · 12 MB"); !strings.HasPrefix(got, "2 ملفان") {
		t.Fatalf("arabic two = %q", got)
	}
	if got := translateUI("3 files · 12 MB"); !strings.HasPrefix(got, "3 ملفات") {
		t.Fatalf("arabic few = %q", got)
	}
	setUILanguage("en")
	if got := translateUI("Settings"); got != "Settings" {
		t.Fatalf("English changed: %q", got)
	}
}

func TestUILanguageCyclesThroughEveryCode(t *testing.T) {
	if got := nextUILanguage("en"); got != "pt" {
		t.Fatalf("after en = %q", got)
	}
	if got := nextUILanguage("zh-CN"); got != "en" {
		t.Fatalf("after zh-CN = %q", got)
	}
}
