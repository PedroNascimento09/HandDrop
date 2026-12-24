package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/pinauth"
)

// MaxBatchFiles is the number of parts one batch may contain. The byte limit
// still governs the actual transfer; this keeps multipart parsing, previews
// and archive creation bounded. It is deliberately generous: a normal phone
// album selection is far smaller.
const MaxBatchFiles = 1000

// MaxUploadBytes is the whole multipart body limit for one batch. The phone
// and the server enforce the same number; it is shown in the app and docs so
// "how many photos?" has an honest answer instead of an accidental one.
const MaxUploadBytes = 32 << 30

type Config struct {
	// SchemaVersion names the layout of this file. It is written on every
	// save so a future migration can tell an old file from a new one instead
	// of guessing from which fields happen to be present.
	SchemaVersion  int    `json:"schema_version,omitempty"`
	Port           int    `json:"port"`
	BindLAN        bool   `json:"bind_lan"`
	Hotkey         string `json:"hotkey"`
	ReceiveHotkey  string `json:"receive_hotkey"`
	Destination    string `json:"destination"`
	SessionMinutes int    `json:"session_minutes"`
	DropMinutes    int    `json:"drop_minutes"`
	RememberDays   int    `json:"remember_days"`
	DeviceName     string `json:"device_name"`
	// LastPane is the tab the window opens on: "send", "receive" or
	// "settings". It is a convenience, not a mode.
	LastPane string `json:"last_pane"`
	// Paused refuses new batches without closing the app or spending the
	// links already open. A hand-off that is under way keeps working.
	Paused bool `json:"paused"`
	// Onboarded records that the first-run hint was shown, so it never
	// becomes a permanent banner.
	Onboarded bool `json:"onboarded"`
	// WindowWidth and WindowHeight remember the size the window was left at.
	// Zero means the centred default. Position is not stored: a monitor that
	// is no longer attached must not strand the window off-screen.
	WindowWidth  int `json:"window_width,omitempty"`
	WindowHeight int `json:"window_height,omitempty"`
	// WindowX and WindowY are the screen position, written together with the
	// size. With no size there is no placement, and the window is centred.
	WindowX int `json:"window_x,omitempty"`
	WindowY int `json:"window_y,omitempty"`
	// Theme is the desktop window's palette, mirrored by the phone pages so
	// the hand-off opens in the same light or dark room as the PC.
	Theme string `json:"theme"`
	// Language is the PC's chosen interface language. Empty means "follow
	// the phone": the server seeds hd_lang from Accept-Language instead.
	// A chosen code is handed to every phone that scans a fresh code.
	Language string `json:"language,omitempty"`
	// SecurityMode makes every remote hand-off ask for the current six-digit
	// Access PIN, in both directions, even when a phone has a remembered
	// device cookie. It is opt-in and off by default.
	SecurityMode bool `json:"security_mode"`
	// ReceiveZip is the saved default for the Receive tab: store the next
	// phone batch as one archive instead of loose photos. The per-code choice
	// in the window overrides it without changing other sessions.
	ReceiveZip bool `json:"receive_zip"`
	// AutoSave commits a finished phone batch straight into the receive
	// folder, without waiting for the Save card. A failed save leaves the
	// batch pending, so nothing is discarded when the folder is unavailable.
	AutoSave bool `json:"auto_save"`
	// ReceiveFolder is the folder the user picked in the Windows folder dialog.
	// Empty means the normal destination folder. It is remembered across
	// hand-offs and only used as the default in the Save dialog.
	ReceiveFolder string `json:"receive_folder"`
	// SecurityPIN is the legacy plaintext field. It is read once for migration
	// and is never written again; new saves use the salted scrypt fields below.
	SecurityPIN string `json:"security_pin,omitempty"`
	// SecurityPINHash and SecurityPINSalt are the only persisted form of the
	// Access PIN. Empty means Security mode has no configured PIN.
	SecurityPINHash string `json:"security_pin_hash,omitempty"`
	SecurityPINSalt string `json:"security_pin_salt,omitempty"`
	// HTTPS serves the same pages over TLS with a self-signed certificate
	// generated on first use. Off by default: HTTP keeps the QR scannable
	// without a browser warning.
	HTTPS bool `json:"https,omitempty"`
	// DisableUpdateCheck stops the background release check that asks GitHub
	// for a newer version. The manual "Check for updates" link still works.
	DisableUpdateCheck bool `json:"disable_update_check,omitempty"`
	// StartWithWindows writes a current-user Run entry so HandDrop opens at
	// sign-in. Off by default and never set without the owner's switch.
	StartWithWindows bool `json:"start_with_windows,omitempty"`
	// CloseToTray keeps HandDrop running in the notification area when the
	// window is closed, so the phone links stay open. Off by default: closing
	// the window quits unless the owner asks for the tray.
	CloseToTray bool `json:"close_to_tray,omitempty"`
	// ContextMenu adds "Send to phone via HandDrop" to the Explorer right-click
	// menu for files. It is a current-user registry entry under
	// HKCU\Software\Classes\*\shell, so it needs no administrator rights.
	ContextMenu bool `json:"context_menu,omitempty"`
	// PhoneFolders maps a linked phone's id to its own destination folder.
	// A phone without an entry saves into the default destination, like the
	// window shows in Settings -> Phones. Removed when the phone is forgotten.
	PhoneFolders map[string]string `json:"phone_folders,omitempty"`
	// WatchFolders are folders whose new files are sent to the phone as a
	// drop automatically. Empty means off.
	WatchFolders []string `json:"watch_folders,omitempty"`
}

// defaultDeviceName is what a phone sees in its own hand-off page. "HandDrop"
// was the same name on every computer, which makes two PCs in one room
// indistinguishable; the computer's own name is what people already call it.
func defaultDeviceName() string {
	host, err := os.Hostname()
	if err != nil {
		return "HandDrop"
	}
	return deviceNameFrom(host)
}

// CleanDeviceName validates a name typed in Settings. It is 1 to 32
// characters with no control characters; the trimmed value is returned.
func CleanDeviceName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > 32 {
		return "", false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return name, true
}

// deviceNameFrom keeps the part of a computer name a person would say out
// loud: the NetBIOS-style head, without the DNS domain, trimmed and bounded.
func deviceNameFrom(host string) string {
	if dot := strings.IndexByte(host, '.'); dot > 0 {
		host = host[:dot]
	}
	host = strings.TrimSpace(host)
	if host == "" || host == "." {
		return "HandDrop"
	}
	if runes := []rune(host); len(runes) > 32 {
		host = string(runes[:32])
	}
	return host
}

func Default() Config {
	destination := ""
	if home, err := os.UserHomeDir(); err == nil {
		destination = filepath.Join(home, "Downloads", "HandDrop")
	}
	return Config{
		SchemaVersion:  1,
		Port:           8778,
		BindLAN:        true,
		Hotkey:         "Ctrl+Shift+V",
		ReceiveHotkey:  "Ctrl+Shift+R",
		Destination:    destination,
		SessionMinutes: 10,
		DropMinutes:    5,
		RememberDays:   30,
		DeviceName:     defaultDeviceName(),
		LastPane:       "send",
		Theme:          "light",
		SecurityMode:   false,
		ReceiveZip:     false,
	}
}

// languages are the interface languages the phone pages ship. The web
// catalogue is the source of the list; this one guards the local endpoint and
// keeps a corrupted config from handing the phone a code it cannot render.
var LanguageCodes = []string{
	"en", "pt", "es", "fr", "de", "it", "nl", "pl",
	"ru", "tr", "ar", "hi", "ja", "ko", "zh-CN",
}

var languages = func() map[string]bool {
	known := make(map[string]bool, len(LanguageCodes))
	for _, code := range LanguageCodes {
		known[code] = true
	}
	return known
}()

// ValidLanguage reports whether code names a shipped phone language.
func ValidLanguage(code string) bool { return languages[code] }

// MatchLanguage maps an Accept-Language tag (pt-BR, es-419, zh-Hans, ...) to
// one of the shipped codes. Unknown tags return the empty string so the
// caller can fall back to English.
func MatchLanguage(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(strings.Split(tag, ",")[0]))
	if tag == "" {
		return ""
	}
	if languages[tag] {
		return tag
	}
	base := strings.SplitN(tag, "-", 2)[0]
	if base == "zh" {
		return "zh-CN"
	}
	if languages[base] {
		return base
	}
	return ""
}

func Path() (string, error) {
	// Let the test harness and embedded launches choose an isolated config
	// file. On Windows UserConfigDir uses the known-folder API and ignores
	// AppData/XDG_CONFIG_HOME, so those environment variables are not enough
	// to keep a test from rewriting the developer's own settings.
	if override := os.Getenv("HANDDROP_CONFIG"); override != "" {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "HandDrop", "config.json"), nil
}

// legacyDir is where the preview builds before the HandDrop rename kept
// config.json and paired.json. The name is frozen on purpose: it is the old
// product name, not something new code should use.
func legacyDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "FotoShare"), nil
}

// adoptLegacy copies the settings and the linked phones from the old folder
// the first time a renamed build starts, so an existing install keeps its
// port, hotkeys, folder and PIN instead of silently starting from defaults.
func adoptLegacy() {
	if os.Getenv("HANDDROP_CONFIG") != "" {
		return
	}
	current, err := Path()
	if err != nil {
		return
	}
	if _, err := os.Stat(current); err == nil {
		return
	}
	old, err := legacyDir()
	if err != nil {
		return
	}
	dir := filepath.Dir(current)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	for _, name := range []string{"config.json", "paired.json"} {
		raw, err := os.ReadFile(filepath.Join(old, name))
		if err != nil {
			continue
		}
		_ = os.WriteFile(filepath.Join(dir, name), raw, 0o600)
	}
}

func Load() (Config, error) {
	adoptLegacy()

	path, err := Path()
	if err != nil {
		return Default(), err
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := Default()
			return cfg, cfg.Save()
		}
		return Default(), err
	}

	cfg := Default()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Default(), err
	}
	legacyName := strings.EqualFold(cfg.DeviceName, "FotoShare")
	cfg = cfg.Normalize()
	if legacyName {
		_ = cfg.Save()
	}
	// Migrate an old config that still contains the PIN in plaintext. The
	// migration is best effort: if the hash cannot be written, the in-memory
	// config still uses the hash and the next successful Save completes it.
	legacyPIN := cfg.SecurityPIN != ""
	if pinauth.Valid(cfg.SecurityPIN) && cfg.SecurityPINHash == "" {
		if salt, hash, err := pinauth.Hash(cfg.SecurityPIN); err == nil {
			cfg.SecurityPINHash, cfg.SecurityPINSalt = hash, salt
		}
	}
	cfg.SecurityPIN = ""
	if legacyPIN {
		// Persist the migration now; otherwise the plaintext would stay on
		// disk until the owner happens to change another setting.
		_ = cfg.Save()
	}
	return cfg, nil
}

// ValidPIN reports whether value is exactly six decimal digits. The PIN is
// used as a local access code, not as a password for an online account.
func ValidPIN(value string) bool {
	return pinauth.Valid(value)
}

// HashPIN returns the persisted form of a PIN. Callers must validate the PIN
// first; Hash also checks it defensively.
func HashPIN(pin string) (salt, hash string, err error) {
	return pinauth.Hash(pin)
}

// VerifyPIN reports whether a PIN matches a persisted salt/hash pair.
func VerifyPIN(pin, salt, hash string) bool {
	return pinauth.Verify(pin, salt, hash)
}

// PINSet reports whether this config has a usable Access PIN.
func (c Config) PINSet() bool {
	return pinauth.Valid(c.SecurityPIN) || pinauth.WellFormed(c.SecurityPINSalt, c.SecurityPINHash)
}

func (c Config) Normalize() Config {
	// Every fallback comes from Default(), never from a second copy of the
	// numbers. Changing the default port used to leave Normalize quietly
	// rewriting an old config back to the previous one.
	d := Default()
	if c.SchemaVersion <= 0 {
		c.SchemaVersion = d.SchemaVersion
	}
	if c.Port <= 0 || c.Port > 65535 {
		c.Port = d.Port
	}
	if c.SessionMinutes <= 0 {
		c.SessionMinutes = d.SessionMinutes
	} else if c.SessionMinutes > 10080 {
		c.SessionMinutes = 10080
	}
	if c.DropMinutes <= 0 {
		c.DropMinutes = d.DropMinutes
	} else if c.DropMinutes > 1440 {
		c.DropMinutes = 1440
	}
	if c.RememberDays <= 0 {
		c.RememberDays = d.RememberDays
	} else if c.RememberDays > 3650 {
		c.RememberDays = 3650
	}
	if c.Hotkey == "" {
		c.Hotkey = d.Hotkey
	}
	if c.ReceiveHotkey == "" {
		c.ReceiveHotkey = d.ReceiveHotkey
	}
	if c.DeviceName == "" || strings.EqualFold(c.DeviceName, "FotoShare") {
		c.DeviceName = d.DeviceName
	}
	if cleaned, ok := CleanDeviceName(c.DeviceName); ok {
		c.DeviceName = cleaned
	} else if runes := []rune(strings.TrimSpace(c.DeviceName)); len(runes) > 32 {
		c.DeviceName = string(runes[:32])
	} else {
		c.DeviceName = d.DeviceName
	}
	if c.Theme != "dark" {
		c.Theme = d.Theme
	}
	if c.Language != "" && !ValidLanguage(c.Language) {
		c.Language = ""
	}
	switch c.LastPane {
	case "send", "receive", "settings":
	default:
		c.LastPane = d.LastPane
	}
	// The pair is restored together, so a half-valid size is no size at all.
	if c.WindowWidth <= 0 || c.WindowHeight <= 0 || c.WindowWidth > 10000 || c.WindowHeight > 10000 {
		c.WindowWidth, c.WindowHeight, c.WindowX, c.WindowY = 0, 0, 0, 0
	}
	if c.WindowX < -32768 || c.WindowX > 32767 || c.WindowY < -32768 || c.WindowY > 32767 {
		c.WindowX, c.WindowY = 0, 0
	}
	if c.Destination == "" {
		c.Destination = d.Destination
	}
	if c.SecurityPIN != "" && !ValidPIN(c.SecurityPIN) {
		c.SecurityPIN = ""
	}
	if !pinauth.WellFormed(c.SecurityPINSalt, c.SecurityPINHash) {
		c.SecurityPINSalt, c.SecurityPINHash = "", ""
	}
	return c
}

func (c Config) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Never write the legacy plaintext field, even if a caller still has it in
	// memory. A save made before migration simply omits the PIN and keeps the
	// already-hashed pair.
	clean := c
	if pinauth.Valid(clean.SecurityPIN) && clean.SecurityPINHash == "" {
		salt, hash, err := pinauth.Hash(clean.SecurityPIN)
		if err != nil {
			return err
		}
		clean.SecurityPINSalt, clean.SecurityPINHash = salt, hash
	}
	clean.SecurityPIN = ""
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (c Config) SessionTTL() time.Duration {
	return time.Duration(c.SessionMinutes) * time.Minute
}

// DropTTL is how long a QR code stays valid, in either direction: the
// screenshot's send card and the PC's receive card. Five minutes by default.
func (c Config) DropTTL() time.Duration {
	return time.Duration(c.DropMinutes) * time.Minute
}
