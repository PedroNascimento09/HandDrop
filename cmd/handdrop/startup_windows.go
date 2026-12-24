//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// startupEntryName is the value name under HKCU\...\Run. It is a current-user
// entry, so it needs no administrator rights and only affects this account.
const startupEntryName = "HandDrop"

// setStartWithWindows writes or removes the current-user sign-in entry that
// opens HandDrop when this person signs in.
func setStartWithWindows(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not find this HandDrop program: %w", err)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("could not open the sign-in list: %w", err)
	}
	defer key.Close()
	if !on {
		if err := key.DeleteValue(startupEntryName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("could not remove the sign-in entry: %w", err)
		}
		return nil
	}
	if err := key.SetStringValue(startupEntryName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("could not write the sign-in entry: %w", err)
	}
	return nil
}

// refreshStartupPath points an existing sign-in entry at the running program,
// because an update or a moved folder changes the path. A copy running from a
// temporary folder (a test build) leaves the entry alone.
func refreshStartupPath() {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "handdrop.exe") {
		return
	}
	_ = setStartWithWindows(true)
}
