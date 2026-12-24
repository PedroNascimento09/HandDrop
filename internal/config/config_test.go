package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func configTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "handdrop-config-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for attempt := 0; attempt < 20; attempt++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	})
	return dir
}

func TestDefaultsAreUsable(t *testing.T) {
	cfg := Default()

	if cfg.Port != 8778 {
		t.Fatalf("unexpected default port: %d", cfg.Port)
	}
	if cfg.DeviceName == "" || cfg.Destination == "" {
		t.Fatal("defaults must fill the device name and the destination")
	}
	if cfg.RememberDays != 30 {
		t.Fatalf("unexpected default remember days: %d", cfg.RememberDays)
	}
	if cfg.ReceiveHotkey != "Ctrl+Shift+R" {
		t.Fatalf("unexpected default receive hotkey: %q", cfg.ReceiveHotkey)
	}
	if cfg.Theme != "light" {
		t.Fatalf("unexpected default theme: %q", cfg.Theme)
	}
	if cfg.SessionTTL() != 10*time.Minute {
		t.Fatalf("unexpected session ttl: %s", cfg.SessionTTL())
	}
	if cfg.DropTTL() != 5*time.Minute {
		t.Fatalf("a QR code must live five minutes, got %s", cfg.DropTTL())
	}
}

func TestNormalizeKeepsValidValues(t *testing.T) {
	cfg := Config{
		SchemaVersion:  1,
		Port:           9000,
		BindLAN:        false,
		Hotkey:         "Ctrl+Alt+S",
		ReceiveHotkey:  "Ctrl+Alt+R",
		Destination:    "/tmp/photos",
		SessionMinutes: 25,
		DropMinutes:    5,
		RememberDays:   7,
		DeviceName:     "Portatil",
		LastPane:       "receive",
		Theme:          "dark",
	}

	normalized := cfg.Normalize()

	if !reflect.DeepEqual(normalized, cfg) {
		t.Fatalf("normalize changed a valid config: %+v", normalized)
	}
}

func TestNormalizeRepairsInvalidValues(t *testing.T) {
	cfg := Config{Port: 70000, SessionMinutes: -3, DropMinutes: 0, RememberDays: 0, SecurityPIN: "12ab"}
	if got := cfg.Normalize(); got.SchemaVersion != 1 {
		t.Fatalf("missing schema_version = %d, want 1", got.SchemaVersion)
	}

	normalized := cfg.Normalize()

	if normalized.Port != 8778 {
		t.Fatalf("port was not repaired: %d", normalized.Port)
	}
	if normalized.SessionMinutes != 10 {
		t.Fatalf("session minutes were not repaired: %d", normalized.SessionMinutes)
	}
	if normalized.DropMinutes != 5 {
		t.Fatalf("drop minutes were not repaired: %d", normalized.DropMinutes)
	}
	if normalized.RememberDays != 30 {
		t.Fatalf("remember days were not repaired: %d", normalized.RememberDays)
	}
	if normalized.Hotkey == "" || normalized.ReceiveHotkey == "" || normalized.DeviceName == "" || normalized.Destination == "" {
		t.Fatal("empty values must fall back to defaults")
	}
	if normalized.SecurityPIN != "" {
		t.Fatalf("invalid PIN was kept: %q", normalized.SecurityPIN)
	}
}

func TestValidPIN(t *testing.T) {
	for _, pin := range []string{"000000", "123456", "999999"} {
		if !ValidPIN(pin) {
			t.Errorf("%q should be valid", pin)
		}
	}
	for _, pin := range []string{"", "12345", "1234567", "12345a", " 123456"} {
		if ValidPIN(pin) {
			t.Errorf("%q should be invalid", pin)
		}
	}
}

func TestSessionTTLUsesMinutes(t *testing.T) {
	cfg := Default()
	cfg.SessionMinutes = 3

	if cfg.SessionTTL() != 3*time.Minute {
		t.Fatalf("unexpected ttl: %s", cfg.SessionTTL())
	}
}

func TestDropTTLUsesItsMinutes(t *testing.T) {
	cfg := Default()
	cfg.DropMinutes = 2

	if cfg.DropTTL() != 2*time.Minute {
		t.Fatalf("unexpected drop ttl: %s", cfg.DropTTL())
	}
}

func TestSaveIsAtomicAndLeavesNoTemporaryFile(t *testing.T) {
	path := filepath.Join(configTempDir(t), "config.json")
	t.Setenv("HANDDROP_CONFIG", path)
	cfg := Default()
	cfg.DeviceName = "Portatil de teste"
	cfg.ReceiveFolder = configTempDir(t)

	if err := cfg.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.DeviceName != cfg.DeviceName || loaded.ReceiveFolder != cfg.ReceiveFolder {
		t.Fatalf("saved config did not round-trip: %+v", loaded)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "config.json" {
			t.Fatalf("atomic save left %q behind", entry.Name())
		}
	}
}

func TestLoadMigratesLegacyPlaintextPIN(t *testing.T) {
	path := filepath.Join(configTempDir(t), "config.json")
	t.Setenv("HANDDROP_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{"security_pin":"314159","security_mode":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.SecurityPIN != "" {
		t.Fatalf("legacy PIN remained in memory: %q", loaded.SecurityPIN)
	}
	if !loaded.PINSet() || !VerifyPIN("314159", loaded.SecurityPINSalt, loaded.SecurityPINHash) {
		t.Fatal("the migrated PIN does not verify")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "314159") || strings.Contains(string(raw), "security_pin\"") {
		t.Fatalf("plaintext PIN is still on disk: %s", raw)
	}
}

func TestNormalizeBoundsDurations(t *testing.T) {
	cfg := Config{SessionMinutes: 999999, DropMinutes: 999999, RememberDays: 999999}
	got := cfg.Normalize()
	if got.SessionMinutes != 10080 || got.DropMinutes != 1440 || got.RememberDays != 3650 {
		t.Fatalf("durations were not bounded: %+v", got)
	}
}

func TestNormalizeKeepsOnlyShippedLanguages(t *testing.T) {
	cfg := Default()
	cfg.Language = "de"
	if got := cfg.Normalize().Language; got != "de" {
		t.Fatalf("language = %q, want de", got)
	}
	cfg.Language = "klingon"
	if got := cfg.Normalize().Language; got != "" {
		t.Fatalf("invalid language = %q, want empty", got)
	}
}

func TestMatchLanguageReadsRegionsAndChinese(t *testing.T) {
	cases := map[string]string{
		"pt-BR":          "pt",
		"es-419":         "es",
		"zh-Hans-CN":     "zh-CN",
		"de":             "de",
		"fr-FR,en;q=0.8": "fr",
		"en-US":          "en",
		"":               "",
		"xx-YY":          "",
	}
	for tag, want := range cases {
		if got := MatchLanguage(tag); got != want {
			t.Errorf("MatchLanguage(%q) = %q, want %q", tag, got, want)
		}
	}
}
