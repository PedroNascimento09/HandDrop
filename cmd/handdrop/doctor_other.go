//go:build !windows

package main

import "fmt"

func writeDoctorReport(text string) {
	fmt.Print(text)
}
