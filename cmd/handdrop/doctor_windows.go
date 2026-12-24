//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// attachParentProcess is (DWORD)-1.
const attachParentProcess = ^uintptr(0)

var procAttachConsole = syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")

// firewallNote answers the question the doctor report used to only hint at:
// does Windows Firewall let HandDrop in on Private networks? It reads the
// enabled inbound allow rules with PowerShell, which needs no administrator
// rights, and accepts either a rule for this port or one for this program.
// The script arrives on stdin so no quoting rule can mangle a path.
func firewallNote(port int) string {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	script := fmt.Sprintf(`$port = '%d'
$exe = '%s'
$rules = Get-NetFirewallRule -Direction Inbound -Enabled True -Action Allow -ErrorAction SilentlyContinue
foreach ($r in $rules) {
  if ($r.Profile -notmatch 'Private|Any') { continue }
  $pf = $r | Get-NetFirewallPortFilter -ErrorAction SilentlyContinue
  if ($pf -and ($pf.LocalPort -eq $port -or $pf.LocalPort -eq 'Any' -or ($pf.LocalPort -is [array] -and $pf.LocalPort -contains $port))) { 'allow'; exit }
  $af = $r | Get-NetFirewallApplicationFilter -ErrorAction SilentlyContinue
  if ($exe -and $af -and $af.Program -and ($af.Program -ieq $exe)) { 'allow'; exit }
}
'none'
`, port, strings.ReplaceAll(exe, "'", "''"))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.Output()
	if err != nil {
		return "could not read the Windows Firewall rules"
	}
	if strings.Contains(strings.ToLower(string(out)), "allow") {
		return fmt.Sprintf("an inbound rule allows HandDrop on port %d (Private networks)", port)
	}
	return fmt.Sprintf("no inbound rule for port %d — allow HandDrop through Windows Firewall for Private networks", port)
}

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
