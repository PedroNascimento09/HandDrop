//go:build !windows

package server

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

var (
	openTarget   = openWithSystem
	revealTarget = revealWithSystem
)

func start(command *exec.Cmd) error {
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}

func openWithSystem(target string) error {
	if runtime.GOOS == "darwin" {
		return start(exec.Command("open", target))
	}
	return start(exec.Command("xdg-open", target))
}

func revealWithSystem(target string) error {
	if runtime.GOOS == "darwin" {
		return start(exec.Command("open", "-R", target))
	}
	return start(exec.Command("xdg-open", filepath.Dir(target)))
}
