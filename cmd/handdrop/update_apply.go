package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// runUpdateHelper is the detached second half of an in-app update. The app
// starts this copy of itself and exits; the helper waits for that process to
// disappear, then runs the verified installer. Setup finds no running
// handdrop.exe to close or trip over, and its /RELAUNCH opens the new build.
func runUpdateHelper(args []string) int {
	if len(args) != 2 {
		return 2
	}
	installer, err := filepath.Abs(args[0])
	if err != nil {
		return 2
	}
	pid, err := strconv.Atoi(args[1])
	if err != nil {
		return 2
	}
	waitForProcessExit(pid, 30*time.Second)
	command := exec.Command(installer,
		"/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/NOCLOSEAPPLICATIONS", "/RELAUNCH")
	command.Dir = filepath.Dir(installer)
	if err := command.Start(); err != nil {
		return 1
	}
	return 0
}

// waitForProcessExit waits for pid to end. A timeout keeps a stuck old process
// from blocking the installer forever; the installer's own close step then
// handles what is left.
func waitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}
