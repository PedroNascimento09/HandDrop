//go:build !windows

package native

func SetOpener(func() bool) {}

func SetQuitter(func()) {}

func SetFileDropper(func([]string)) {}

func SetPauseToggler(func()) {}

func SetTransfersPaused(bool) {}

func SetPauseStatus(bool, bool, int, int) {}

func Available() bool {
	return false
}

func Start(Options) error {
	return ErrUnsupported
}

func Stop() {}

func SetHotkeys(string, string) error {
	return ErrUnsupported
}

func SetHotkeysPaused(bool) {}
