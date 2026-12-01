//go:build !windows

package imageconv

// Non-Windows builds have no WIC. Previewing a HEIC stays on the external
// converter path (heif-convert, magick, ffmpeg, sips, convert).
func nativeAvailable() bool {
	return false
}

func convertNative(src, dst string) error {
	return ErrUnavailable
}
