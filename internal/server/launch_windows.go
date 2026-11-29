//go:build windows

package server

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

// The two indirections let the action tests observe the exact path without
// launching a real viewer or Explorer window on the developer's desktop.
var (
	openTarget   = openWithSystem
	revealTarget = revealWithSystem
)

var shellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

// openWithSystem hands the file to its registered Windows handler. Explorer
// as a launcher is unreliable for files and rewrites some paths; ShellExecute
// takes UTF-16 directly, so names with accents and spaces are preserved.
func openWithSystem(target string) error {
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	result, _, callErr := shellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0, 0, 1)
	if result <= 32 {
		return fmt.Errorf("ShellExecuteW: %v (code %d)", callErr, result)
	}
	return nil
}

// revealWithSystem selects the file in Explorer. The /select argument is one
// argument, not a shell string, so spaces and accents survive unchanged.
func revealWithSystem(target string) error {
	cmd := exec.Command("explorer.exe", "/select,"+target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
