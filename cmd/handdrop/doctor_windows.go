//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// attachParentProcess is (DWORD)-1.
const attachParentProcess = ^uintptr(0)

var procAttachConsole = syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")

// doctorReportPath is where the report goes when there is no terminal at all.
func doctorReportPath() string {
	return filepath.Join(os.TempDir(), "handdrop-doctor.txt")
}

// writeDoctorReport prints the report into the terminal that launched the app.
// Release builds use the Windows GUI subsystem, so a detached process starts
// without a console: the direct write fails, AttachConsole borrows the
// parent's terminal, and CONOUT$ reopens the handle the process never had.
// With no terminal (double-clicked, or started by a file manager) the report is
// written to a file instead of being lost.
func writeDoctorReport(text string) {
	if _, err := fmt.Fprint(os.Stdout, text); err == nil {
		return
	}

	if ok, _, _ := procAttachConsole.Call(attachParentProcess); ok != 0 {
		if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = out
			fmt.Print(text)
			return
		}
	}

	_ = os.WriteFile(doctorReportPath(), []byte(text), 0o600)
}

// doctorReportHint is shown by the window-less caller: a console build prints
// the report, a GUI build without a terminal has to point at the file.
func doctorReportHint() string {
	if _, err := os.Stat(doctorReportPath()); err == nil {
		return ""
	}
	return doctorReportPath()
}
