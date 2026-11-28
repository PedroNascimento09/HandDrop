//go:build !windows || !native

package native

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
