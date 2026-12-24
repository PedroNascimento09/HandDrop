//go:build !windows

package main

import "errors"

// setContextMenu is Windows-only: other systems do not have the Explorer
// right-click menu.
func setContextMenu(bool) error {
	return errors.New("The Explorer menu is only available on Windows.")
}

func refreshContextMenuPath() {}
