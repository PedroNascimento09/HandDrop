//go:build !windows

package folderpicker

import "errors"

var (
	ErrCancelled   = errors.New("folder selection cancelled")
	ErrUnsupported = errors.New("native folder chooser is only available on Windows")
)

func Pick(string) (string, error) {
	return "", ErrUnsupported
}
