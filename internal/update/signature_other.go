//go:build !windows

package update

// Only the Windows build ships an installer this program runs. On the other
// systems Prepare still verifies the release checksum, and Launch has nothing
// to sign-check.
func signatureState(string) error {
	return nil
}
