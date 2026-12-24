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

// contextMenuKey is the per-user Explorer entry for files. It sits under
// HKCU\Software\Classes\*\shell, so it needs no administrator rights and only
// affects this account.
const contextMenuKey = `Software\Classes\*\shell\HandDropSend`

const contextMenuLabel = "Send to phone via HandDrop"

// setContextMenu writes or removes the Explorer right-click entry. The command
// points at this exact HandDrop program, so a moved or updated copy keeps
// sending through the right binary.
func setContextMenu(on bool) error {
	if !on {
		if err := registry.DeleteKey(registry.CURRENT_USER, contextMenuKey+`\command`); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("could not remove the Explorer menu: %w", err)
		}
		if err := registry.DeleteKey(registry.CURRENT_USER, contextMenuKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("could not remove the Explorer menu: %w", err)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not find this HandDrop program: %w", err)
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, contextMenuKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("could not open the Explorer menu: %w", err)
	}
	if err := key.SetStringValue("", contextMenuLabel); err != nil {
		key.Close()
		return fmt.Errorf("could not write the Explorer menu: %w", err)
	}
	key.Close()
	command, _, err := registry.CreateKey(registry.CURRENT_USER, contextMenuKey+`\command`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("could not open the Explorer menu command: %w", err)
	}
	defer command.Close()
	value := `"` + exe + `" send "%1"`
	if err := command.SetStringValue("", value); err != nil {
		return fmt.Errorf("could not write the Explorer menu command: %w", err)
	}
	return nil
}

// refreshContextMenuPath repoints an existing entry at the running program,
// because an update or a moved folder changes the path. A temporary test copy
// leaves the entry alone.
func refreshContextMenuPath() {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "handdrop.exe") {
		return
	}
	_ = setContextMenu(true)
}
