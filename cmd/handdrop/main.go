package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/applog"
	"github.com/PedroNascimento09/handdrop/internal/appui"
	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/hotspot"
	"github.com/PedroNascimento09/handdrop/internal/imageconv"
	"github.com/PedroNascimento09/handdrop/internal/native"
	"github.com/PedroNascimento09/handdrop/internal/netif"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/server"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/trust"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "discover":
			runDiscover(args[1:])
			return
		case "doctor":
			runDoctor(args[1:])
			return
		case "send":
			runSend(args[1:])
			return
		}
	}
	runServe(args)
}

func runServe(args []string) {
	// This used to pin the runtime to four threads "to keep idle small". The
	// preview benchmark disagrees: one 12 MP decode costs the same 72 ms per
	// operation at four and at eight, so the cap never made a single photo
	// faster, while it did take CPU away from the preview pool, the zipper and
	// the garbage collector on a large album. The runtime keeps its default.
	cfg, err := config.Load()

	flags := flag.NewFlagSet("handdrop", flag.ExitOnError)
	port := flags.Int("port", cfg.Port, "port to listen on")
	lan := flags.Bool("lan", cfg.BindLAN, "accept connections from the local network")
	dir := flags.String("dir", cfg.Destination, "folder for received files")
	announce := flags.Bool("announce", true, "announce the service with mDNS")
	useWindow := flags.Bool("window", true, "show the app in its own window instead of only printing the address")
	browser := flags.Bool("browser", false, "open the app in your browser instead of its own window")
	flags.Parse(args)

	// The window is the app's face. Hide a console this process created before
	// anything can be written to it. A terminal launch keeps its shell console,
	// and a server-only launch keeps the banner. Release builds also use the
	// Windows GUI subsystem, so a normal double-click creates no console at all.
	windowsApp := *useWindow && !*browser
	ownConsole := appui.OwnsConsole()
	if windowsApp && ownConsole {
		appui.HideConsoleIfOwned()
	}
	tellTheTerminal := !windowsApp || !ownConsole

	// A double-clicked binary has no console. This file is the only place a
	// failed start, a refused port or a broken folder can be explained later.
	if configPath, pathErr := config.Path(); pathErr == nil {
		if logPath, setupErr := applog.Setup(configPath); setupErr == nil {
			defer applog.Close()
			log.Printf("logging to %s", logPath)
		} else {
			log.Printf("log file: %v", setupErr)
		}
	}
	if err != nil {
		log.Printf("config: %v", err)
	}

	cleanupStaleTempDirs(24 * time.Hour)

	// A config written while phone access was off left the phone link pointing
	// at 127.0.0.1, an address no phone can open. Unless -lan=false is asked
	// for on this run, the app keeps the local network reachable.
	lanGiven := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "lan" {
			lanGiven = true
		}
	})
	if !lanGiven && !*lan {
		*lan = true
		cfg.BindLAN = true
		if err := cfg.Save(); err != nil {
			log.Printf("config: %v", err)
		}
		log.Printf("phone access on: the phone link needs the local network")
	}

	// One window per PC, whatever port this launch would have used. The port
	// scan below only recognises an instance started with the same port, so a
	// second launch with different flags used to start a second server and a
	// second window; asking the window itself settles it first.
	if windowsApp && appui.Activate() {
		if tellTheTerminal {
			fmt.Print("\n  HandDrop is already running.\n\n")
		}
		return
	}

	cfg.Port = *port
	cfg.BindLAN = *lan
	cfg.Destination = *dir
	cfg = cfg.Normalize()

	converter := imageconv.New()
	if !converter.Available() {
		log.Printf("heic conversion unavailable: no heif-convert, magick, ffmpeg or sips on PATH")
	}

	store, err := storage.New(cfg.Destination, converter)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}

	sess := session.New(cfg.DeviceName, cfg.SessionTTL())
	trusted := trust.New(time.Duration(cfg.RememberDays) * 24 * time.Hour)

	pairPath := ""
	if configPath, err := config.Path(); err == nil {
		pairPath = filepath.Join(filepath.Dir(configPath), "paired.json")
	}
	pairs, err := pair.New(pairPath, time.Duration(cfg.RememberDays)*24*time.Hour)
	if err != nil {
		log.Printf("paired phones: %v", err)
	}

	host := "127.0.0.1"
	advertised := "127.0.0.1"
	if cfg.BindLAN {
		host = "0.0.0.0"
		if ip := netif.LANIP(); ip != "" {
			advertised = ip
		}
	}

	for offset := 0; offset < 10; offset++ {
		port := cfg.Port + offset
		if existingInstance(port) {
			url := fmt.Sprintf("http://127.0.0.1:%d/", port)
			if tellTheTerminal {
				fmt.Printf("\n  HandDrop is already running.\n  Phone link: %s\n\n", url)
			}
			// Launching the icon twice should still show the app: open a window
			// onto the running instance instead of a second server.
			if windowsApp {
				// The server now starts before the window, so a very quick
				// second launch can see /health while the first window is still
				// being created. Give that window a moment to exist instead of
				// drawing a duplicate.
				for attempt := 0; attempt < 20; attempt++ {
					if appui.Activate() {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
				if win, err := appui.Open(appui.Options{Title: "HandDrop", BaseURL: fmt.Sprintf("http://127.0.0.1:%d", port), Theme: cfg.Theme}); err == nil {
					<-win.Closed()
					win.Close()
				}
			}
			return
		}
	}

	listener, actualPort, err := listenWithFallback(host, cfg.Port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	cfg.Port = actualPort
	scheme := "http"
	windowScheme := "http"
	if cfg.HTTPS {
		scheme = "https"
		windowScheme = "https"
		// The certificate is self-signed for the LAN. Every in-process
		// client (the window, Beam, the CLI) talks to loopback or a paired
		// PC, so skipping verification here is safe and keeps the window
		// working without a CA install step.
		if tr, ok := http.DefaultTransport.(*http.Transport); ok {
			// codeql[go/disabled-certificate-check] the certificate is self-signed for the LAN, and this transport only talks to loopback or a paired PC.
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
		}
	}
	baseURL := fmt.Sprintf("%s://%s:%d", scheme, advertised, actualPort)
	windowURL := fmt.Sprintf("%s://127.0.0.1:%d", windowScheme, actualPort)
	handler := server.New(cfg, sess, store, trusted, pairs, baseURL)
	handler.SetHotspot(hotspot.New())
	// Nearby PCs are paired once and remembered in beam.json beside the
	// config, so a restart does not ask for Accept again.
	beamPath := ""
	if path, err := config.Path(); err == nil {
		beamPath = filepath.Join(filepath.Dir(path), "beam.json")
	}
	if beamStore, err := beam.Open(beamPath, time.Duration(cfg.RememberDays)*24*time.Hour); err != nil {
		log.Printf("beam pairings: %v", err)
	} else {
		handler.SetBeamStore(beamStore)
	}
	handler.SetPeerFinder(func() ([]discovery.Service, error) {
		return discovery.Find(2500*time.Millisecond, "")
	})
	defer handler.Close()

	srv := &http.Server{
		Addr:              listener.Addr().String(),
		Handler:           handler.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		// TLSConfig is nil unless HTTPS is on in config.json.
		TLSConfig: func() *tls.Config {
			if !cfg.HTTPS {
				return nil
			}
			dir := ""
			if p, err := config.Path(); err == nil {
				dir = filepath.Dir(p)
			}
			tlsCfg, err := tlsConfigFor(true, dir)
			if err != nil {
				log.Printf("https: %v (serving http)", err)
				return nil
			}
			return tlsCfg
		}(),
		// A 32 GiB transfer can legitimately take many hours on a slow phone
		// or Wi-Fi link. Slowloris is covered by ReadHeaderTimeout; these
		// bounds stop a stuck request without cutting a large, active transfer.
		ReadTimeout:    24 * time.Hour,
		WriteTimeout:   24 * time.Hour,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}

	// Serve before the window fetches /api/state. The window opens only after
	// that first fetch, so starting the listener later made every launch wait
	// for the HTTP timeout and show an error frame before the entrance.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve: %v", err)
			stop()
		}
	}()

	go handler.WatchPeers(ctx)
	go watchFolders(ctx, cfg, actualPort)

	if native.Available() {
		if err := native.Start(native.Options{
			BaseURL:       baseURL,
			Hotkey:        cfg.Hotkey,
			ReceiveHotkey: cfg.ReceiveHotkey,
			Destination:   cfg.Destination,
		}); err != nil {
			log.Printf("tray: %v", err)
		} else {
			defer native.Stop()
			handler.SetHotkeyUpdater(native.SetHotkeys)
			handler.SetHotkeySuspender(native.SetHotkeysPaused)
		}
	}

	var advertiser *discovery.Advertiser
	var advertiserMu sync.Mutex
	discoveryNote := "Automatic discovery is off; use the QR code or the direct LAN URL."
	if *announce {
		discoveryNote = ""
		advertiser, err = discovery.Advertise(discovery.Service{
			Port:    actualPort,
			Version: server.Version,
			ID:      handler.BeamID(),
			Beam:    true,
			Private: true,
		})
		if err != nil {
			discoveryNote = discovery.Note(err)
			log.Printf("%s", discoveryNote)
		}
	}
	handler.SetDiscoveryNote(discoveryNote)

	if tellTheTerminal {
		fmt.Print(banner(windowURL, handler.PhoneURL(), cfg.Destination, listener.Addr().String(), advertiser != nil, converter.Name()))
	}

	// On Windows the app is its own window. Elsewhere, and on request, the
	// address is opened in the browser instead. The tray build already has a
	// home in the notification area, so it does not open a window too.
	homeURL := windowURL + "/"
	var windowClosed <-chan struct{}
	switch {
	case *browser:
		openInBrowser(homeURL)
	case windowsApp:
		win, err := appui.Open(appui.Options{Title: "HandDrop", BaseURL: windowURL, Theme: cfg.Theme,
			SavedWidth: cfg.WindowWidth, SavedHeight: cfg.WindowHeight,
			SavedX: cfg.WindowX, SavedY: cfg.WindowY})
		if err != nil {
			log.Printf("window: %v; opening the browser instead", err)
			openInBrowser(homeURL)
			break
		}
		windowClosed = win.Closed()
		defer win.Close()
		native.SetOpener(appui.Activate)
		native.SetQuitter(win.Close)
		native.SetFileDropper(appui.AcceptFiles)
		native.SetPauseToggler(appui.TogglePause)
	}

	go handler.WatchUpdates(ctx)
	go watchNetwork(ctx, handler, cfg.BindLAN, advertised, actualPort, func() {
		if !*announce {
			return
		}
		advertiserMu.Lock()
		defer advertiserMu.Unlock()
		if advertiser != nil {
			advertiser.Stop()
		}
		next, err := discovery.Advertise(discovery.Service{
			Port:    actualPort,
			Version: server.Version,
			ID:      handler.BeamID(),
			Beam:    true,
			Private: true,
		})
		if err != nil {
			note := discovery.Note(err)
			log.Printf("after network change: %s", note)
			handler.SetDiscoveryNote(note)
			advertiser = nil
			return
		}
		advertiser = next
		handler.SetDiscoveryNote("")
	})

	select {
	case <-ctx.Done():
	case <-windowClosed:
		// Closing the window is how a desktop app quits.
		stop()
	}

	advertiserMu.Lock()
	if advertiser != nil {
		advertiser.Stop()
	}
	advertiserMu.Unlock()

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdown)
}

// openInBrowser hands the address to the desktop's default browser. It is the
// fallback for systems without a window backend and for -browser.
func openInBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("could not open the browser: %v", err)
	}
}

// cleanupStaleTempDirs removes staging folders left behind by a crash or a
// power loss. A running instance owns its current folder; the age check keeps
// a second instance from deleting a transfer that is still in progress.
func cleanupStaleTempDirs(maxAge time.Duration) {
	patterns := []string{
		filepath.Join(os.TempDir(), "handdrop-share-*"),
		filepath.Join(os.TempDir(), "handdrop-previews"),
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, path := range matches {
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() || time.Since(info.ModTime()) < maxAge {
				continue
			}
			if err := os.RemoveAll(path); err != nil {
				log.Printf("cleanup %s: %v", path, err)
				continue
			}
			log.Printf("removed stale temporary folder %s", path)
		}
	}
}

func runDiscover(args []string) {
	flags := flag.NewFlagSet("discover", flag.ExitOnError)
	timeout := flags.Duration("timeout", 5*time.Second, "how long to look for services")
	name := flags.String("name", "", "only this instance name")
	flags.Parse(args)

	services, err := discovery.Find(*timeout, *name)
	if err != nil {
		log.Fatalf("discover: %v", err)
	}

	if len(services) == 0 {
		fmt.Println("no HandDrop service found on this network")
		return
	}

	for _, service := range services {
		address := service.URL
		if address == "" {
			address = fmt.Sprintf("http://%s:%d", service.IP, service.Port)
		}
		fmt.Printf("%s  %s  version %s\n", service.Name, address, service.Version)
	}
}

func existingInstance(port int) bool {
	client := &http.Client{Timeout: 700 * time.Millisecond}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		App string `json:"app"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&body); err != nil {
		return false
	}
	return body.App == "HandDrop"
}

func listenWithFallback(host string, preferred int) (net.Listener, int, error) {
	var lastErr error
	for offset := 0; offset < 10; offset++ {
		port := preferred + offset
		if port < 1 || port > 65535 {
			break
		}
		listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
		if err == nil {
			if offset > 0 {
				log.Printf("port %d is busy; using %d", preferred, port)
			}
			return listener, port, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

func watchNetwork(ctx context.Context, handler *server.Server, lan bool, initial string, port int, onNetworkChange func()) {
	if !lan {
		return
	}
	last := initial
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ip := netif.LANIP()
			if ip == "" || ip == last {
				continue
			}
			last = ip
			next := fmt.Sprintf("http://%s:%d", ip, port)
			handler.SetBaseURL(next)
			log.Printf("network changed; new phone links use %s", next)
			if onNetworkChange != nil {
				onNetworkChange()
			}
		}
	}
}

func banner(windowURL, phoneURL, destination, listener string, announced bool, converter string) string {
	conversion := "disabled"
	if converter != "" {
		conversion = converter
	}

	detection := "announced with mDNS"
	if !announced {
		detection = "mDNS unavailable — use the QR code or the direct LAN URL"
	}

	return fmt.Sprintf(
		"\n  HandDrop %s\n\n  App window:     %s/\n  Phone link:     %s\n  Saving to:      %s\n  Listening on:   %s\n  HEIC preview:   %s\n  Discovery:      %s\n  Access PIN:     set in Settings → Security\n\n  The QR code is in the window, not here. Press Ctrl+C to stop.\n\n",
		server.Version, windowURL, phoneURL, destination, listener, conversion, detection,
	)
}
