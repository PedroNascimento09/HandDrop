//go:build !windows

package main

import "errors"

// setStartWithWindows is Windows-only: other systems use their own autostart
// folders and the window does not offer the switch there.
func setStartWithWindows(bool) error {
	return errors.New("Start with Windows is only available on Windows.")
}

func refreshStartupPath() {}
