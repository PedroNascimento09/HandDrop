//go:build !windows

// hdprobe drives the Windows window with Win32 messages, so elsewhere it only
// explains itself; the product and its tests still build on every system.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "hdprobe: the HandDrop window is Windows only")
	os.Exit(2)
}
