package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/native"
	"github.com/PedroNascimento09/handdrop/internal/netif"
	"github.com/PedroNascimento09/handdrop/internal/version"
)

// runDoctor prints the facts a bug report needs without starting the server or
// opening the window. A double-clicked app has no console, so "the phone cannot
// connect" is otherwise impossible to answer from the outside.
func runDoctor(args []string) {
	flags := flag.NewFlagSet("doctor", flag.ExitOnError)
	flags.Parse(args)

	var report strings.Builder
	fmt.Fprintf(&report, "HandDrop %s · %s/%s · %s\n\n", version.Version, runtime.GOOS, runtime.GOARCH, runtime.Version())

	configPath, err := config.Path()
	if err != nil {
		fmt.Fprintf(&report, "  config:      unavailable (%v)\n", err)
	} else {
		fmt.Fprintf(&report, "  config:      %s\n", configPath)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(&report, "  config read: %v (defaults in use)\n", err)
	}
	cfg = cfg.Normalize()

	fmt.Fprintf(&report, "  save folder: %s\n", cfg.Destination)
	fmt.Fprintf(&report, "  port:        %d\n", cfg.Port)
	fmt.Fprintf(&report, "  LAN access:  %t\n", cfg.BindLAN)
	fmt.Fprintf(&report, "  hotkeys:     %s (send) · %s (receive)\n", cfg.Hotkey, cfg.ReceiveHotkey)
	if native.Available() {
		fmt.Fprintf(&report, "  tray:        yes, with both global hotkeys\n")
	} else {
		fmt.Fprintf(&report, "  tray:        no — this build has no native tray layer\n")
	}

	// Whether the folder can be written matters more than whether it exists:
	// moving Downloads or restoring a backup leaves the path but not the
	// permission, and every upload then fails with a generic message. The
	// default folder is created on the first save, so probe its nearest
	// existing parent instead of creating the folder from doctor.
	if err := probeWritable(cfg.Destination); err != nil {
		fmt.Fprintf(&report, "  writable:    no (%v)\n", err)
	} else {
		fmt.Fprintf(&report, "  writable:    yes\n")
	}

	// A busy port is the other silent failure. Distinguish "HandDrop is
	// already running" from "something else owns 8778".
	// Windows lets a second socket bind 127.0.0.1 while another process owns
	// 0.0.0.0 on the same port, so ask the running app before trusting a
	// successful bind.
	if existingInstance(cfg.Port) {
		fmt.Fprintf(&report, "  port %d:     already serving HandDrop\n", cfg.Port)
	} else if listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.Port)); err == nil {
		listener.Close()
		fmt.Fprintf(&report, "  port %d:     free\n", cfg.Port)
	} else {
		fmt.Fprintf(&report, "  port %d:     in use by another program\n", cfg.Port)
	}

	ip := netif.LANIP()
	if ip == "" {
		fmt.Fprintf(&report, "  LAN address: none found — the phone cannot reach this PC\n")
	} else {
		fmt.Fprintf(&report, "  LAN address: http://%s:%d\n", ip, cfg.Port)
	}

	if configPath != "" {
		fmt.Fprintf(&report, "  log:         %s\n", filepath.Join(filepath.Dir(configPath), "handdrop.log"))
	}
	if note := firewallNote(cfg.Port); note != "" {
		fmt.Fprintf(&report, "  firewall:    %s\n", note)
	}

	fmt.Fprintf(&report, "\n  If the phone still cannot connect: allow HandDrop through Windows\n")
	fmt.Fprintf(&report, "  Firewall for Private networks, keep both devices on the same Wi-Fi,\n")
	fmt.Fprintf(&report, "  and check that the router does not isolate wireless clients.\n\n")

	writeDoctorReport(report.String())
}

// probeWritable tests the nearest existing folder on the way to dir. It does
// not create dir: the default download folder must only appear with a file.
func probeWritable(dir string) error {
	for {
		info, err := os.Stat(dir)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("%s is not a folder", dir)
			}
			break
		}
		if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return err
		}
		dir = parent
	}
	probe, err := os.CreateTemp(dir, ".handdrop-doctor-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	probe.Close()
	return os.Remove(name)
}
