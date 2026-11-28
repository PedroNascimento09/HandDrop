//go:build windows && native

package native

import (
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
)

func TestIsPNG(t *testing.T) {
	good := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	if !isPNG(good) {
		t.Fatal("valid png header was rejected")
	}
	for _, bad := range [][]byte{nil, {}, {0x89}, good[:7], append([]byte{0xff, 0xd8}, good[2:]...)} {
		if isPNG(bad) {
			t.Fatalf("invalid header accepted: %v", bad)
		}
	}
}

func TestImageExt(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		orig string
		want string
	}{
		{"jpeg", []byte{0xff, 0xd8, 0xff, 0xe0}, ".bmp", ".jpg"},
		{"png", []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, ".bmp", ".png"},
		{"gif89", []byte("GIF89a...."), ".bin", ".gif"},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBP"), ".bin", ".webp"},
		{"unknown keeps ext", []byte("hello world, not an image"), ".pdf", ".pdf"},
		{"unknown without ext", []byte("hello"), "", ".png"},
	}
	for _, tc := range cases {
		if got := imageExt(tc.data, tc.orig); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestIsExplorerClass(t *testing.T) {
	for _, class := range []string{"CabinetWClass", "ExploreWClass", "Progman", "WorkerW"} {
		if !isExplorerClass(class) {
			t.Errorf("%s should count as an Explorer selection", class)
		}
	}
	for _, class := range []string{"", "Chrome_WidgetWin_1", "Notepad", "CabinetWClass ", "#32770"} {
		if isExplorerClass(class) {
			t.Errorf("%q should not count as an Explorer selection", class)
		}
	}
}

func TestLoopbackOf(t *testing.T) {
	if got := loopbackOf("http://192.168.1.99:8778"); got != "http://127.0.0.1:8778" {
		t.Errorf("lan url should map to loopback, got %q", got)
	}
	if got := loopbackOf("http://127.0.0.1:8778"); got != "http://127.0.0.1:8778" {
		t.Errorf("loopback url should stay, got %q", got)
	}
	if got := loopbackOf("http://[fe80::1]:8778"); got != "http://127.0.0.1:8778" {
		t.Errorf("ipv6 host should map to loopback, got %q", got)
	}
	if got := loopbackOf("not a url"); got != "not a url" {
		t.Errorf("garbage should pass through, got %q", got)
	}
}

func TestToBGRA(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.Set(0, 0, color.NRGBA{R: 255, A: 255})
	src.Set(1, 0, color.NRGBA{G: 255, B: 255, A: 255})

	frame := toBGRA(src, 2)
	if frame.size != 2 || len(frame.pix) != 2*2*4 {
		t.Fatalf("unexpected frame: size=%d len=%d", frame.size, len(frame.pix))
	}
	// (0,0) red -> BGRA(0,0,255,255); (1,0) cyan -> BGRA(255,255,0,255).
	if frame.pix[0] != 0 || frame.pix[1] != 0 || frame.pix[2] != 255 || frame.pix[3] != 255 {
		t.Errorf("red pixel mapped wrong: %v", frame.pix[:4])
	}
	if frame.pix[4] != 255 || frame.pix[5] != 255 || frame.pix[6] != 0 || frame.pix[7] != 255 {
		t.Errorf("cyan pixel mapped wrong: %v", frame.pix[4:8])
	}

	if empty := toBGRA(image.NewNRGBA(image.Rect(0, 0, 0, 0)), 320); len(empty.pix) != 0 {
		t.Error("empty source should give an empty frame, not crash")
	}
}

func TestToSquareBGRA(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			pixel := color.NRGBA{R: 255, A: 255}
			if x >= 2 {
				pixel = color.NRGBA{B: 255, A: 255}
			}
			src.Set(x, y, pixel)
		}
	}

	square := toSquareBGRA(src, 2)
	if square.size != 2 || len(square.pix) != 2*2*4 {
		t.Fatalf("unexpected square: size=%d len=%d", square.size, len(square.pix))
	}

	// The 4x2 source is center-cropped to x=1..2: red first, then blue.
	if square.pix[0] != 0 || square.pix[2] != 255 {
		t.Errorf("left sample should be red, got %v", square.pix[:4])
	}
	if square.pix[4] != 255 || square.pix[6] != 0 {
		t.Errorf("right sample should be blue, got %v", square.pix[4:8])
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		512:             "512 B",
		2048:            "2 KB",
		412 * 1024:      "412 KB",
		5 * 1024 * 1024: "5.0 MB",
	}
	for bytes, want := range cases {
		if got := humanSize(bytes); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestDescribePhoto(t *testing.T) {
	if got := describePhoto(dropReply{Name: "print.png", Size: 412 * 1024}); got != "412 KB · PNG" {
		t.Errorf("unexpected description: %q", got)
	}
	if got := describePhoto(dropReply{Name: "file", Size: 10}); got != "10 B" {
		t.Errorf("a name without an extension must not add one: %q", got)
	}
}

func TestParseHotkeySupportsCapturedKeys(t *testing.T) {
	mods, key, err := parseHotkey("Ctrl+Alt+F7")
	if err != nil {
		t.Fatalf("parse F7: %v", err)
	}
	if mods != modControl|modAlt || key != 0x76 {
		t.Fatalf("unexpected F7 mapping: mods=%d key=0x%x", mods, key)
	}
	if _, _, err := parseHotkey("Shift"); err == nil {
		t.Fatal("a modifier-only shortcut must be rejected")
	}
}

func TestReceiveTitle(t *testing.T) {
	cases := map[int]string{
		1: "1 photo received",
		3: "3 photos received",
		0: "Photo received",
	}
	for count, want := range cases {
		if got := receiveTitle(count); got != want {
			t.Errorf("receiveTitle(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestReceiveResultIsConsumedOnce(t *testing.T) {
	receiveResult = receiveResultMessage{
		id:    "abc",
		count: 2,
		files: []string{`C:\pics\a.png`, `C:\pics\b.jpg`},
		done:  true,
	}

	if count, files, ok := takeReceiveResult("other"); ok || count != 0 || files != nil {
		t.Fatal("a result for another card must be ignored")
	}
	count, files, ok := takeReceiveResult("abc")
	if !ok || count != 2 || len(files) != 2 || files[0] != `C:\pics\a.png` {
		t.Fatalf("unexpected result: count=%d files=%v ok=%v", count, files, ok)
	}
	if _, _, ok := takeReceiveResult("abc"); ok {
		t.Fatal("a result must only be read once")
	}
}

func TestDropFileBytes(t *testing.T) {
	data, err := dropFileBytes([]string{`C:\pics\a.png`, ``, `C:\pics\b.jpg`})
	if err != nil {
		t.Fatalf("drop payload: %v", err)
	}
	if len(data) <= 20 {
		t.Fatalf("payload has no paths: %d bytes", len(data))
	}
	if got := binary.LittleEndian.Uint32(data[0:4]); got != 20 {
		t.Fatalf("pFiles must point past the 20-byte header, got %d", got)
	}
	if got := binary.LittleEndian.Uint32(data[16:20]); got != 1 {
		t.Fatalf("paths must be UTF-16, fWide=%d", got)
	}

	units := make([]uint16, (len(data)-20)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[20+2*i:])
	}
	text := string(utf16.Decode(units))
	if !strings.Contains(text, `C:\pics\a.png`) || !strings.Contains(text, `C:\pics\b.jpg`) {
		t.Fatalf("paths missing from the drop payload: %q", text)
	}
	if data[len(data)-1] != 0 || data[len(data)-2] != 0 {
		t.Fatal("the file list must be double-NUL terminated")
	}

	if _, err := dropFileBytes(nil); err == nil {
		t.Fatal("an empty copy must be rejected")
	}
}

func TestCreateDropSendsEveryPhoto(t *testing.T) {
	var names []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			t.Errorf("multipart reader: %v", err)
			return
		}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("part: %v", err)
				return
			}
			names = append(names, part.FileName())
			part.Close()
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"id":"abc","url":"http://127.0.0.1/d/abc","expiresAt":"`+time.Now().Add(time.Minute).Format(time.RFC3339)+`","count":2}`)
	}))
	defer server.Close()

	stateMu.Lock()
	previous := opts.loopback
	opts.loopback = server.URL
	stateMu.Unlock()
	defer func() {
		stateMu.Lock()
		opts.loopback = previous
		stateMu.Unlock()
	}()

	info, err := createDrop([]clipPhoto{
		{data: []byte("one"), name: "one.png"},
		{data: []byte("two"), name: "two.png"},
	})
	if err != nil {
		t.Fatalf("create drop: %v", err)
	}
	if info.Count != 2 || info.ID != "abc" {
		t.Fatalf("unexpected reply: %+v", info)
	}
	if len(names) != 2 || names[0] != "one.png" || names[1] != "two.png" {
		t.Fatalf("upload did not carry both photos: %v", names)
	}
}

// The tray and the QR card draw through user32's FillRect, FrameRect and
// DrawTextW. Resolving them against gdi32 used to panic when the card painted.
func TestUser32DrawingProceduresResolve(t *testing.T) {
	for name, proc := range map[string]*syscall.LazyProc{
		"FillRect":  procFillRect,
		"FrameRect": procFrameRect,
		"DrawTextW": procDrawTextW,
	} {
		if err := proc.Find(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPhotoName(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

	if got := photoName(`C:\pics\foto.bmp`, png); got != "foto.png" {
		t.Errorf("bmp holding a png should become foto.png, got %q", got)
	}
	if got := photoName(`C:\pics\ferias 2024.jpg`, []byte{0xff, 0xd8, 0xff}); got != "ferias-2024.jpg" {
		t.Errorf("spaces should be dashed by SafeBase, got %q", got)
	}
	if got := photoName(`C:\pics\???`, png); !strings.HasPrefix(got, "clipboard-") || !strings.HasSuffix(got, ".png") {
		t.Errorf("unusable name should fall back to clipboard-*.png, got %q", got)
	}
}
