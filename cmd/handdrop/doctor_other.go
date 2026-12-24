//go:build !windows

package main

import "fmt"

func writeDoctorReport(text string) {
	fmt.Print(text)
}

// firewallNote is Windows-only: other systems have no Windows Firewall.
func firewallNote(port int) string { return "" }
