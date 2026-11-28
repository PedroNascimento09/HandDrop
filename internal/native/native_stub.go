//go:build !windows

package native

func SetOpener(func() bool) {}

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
