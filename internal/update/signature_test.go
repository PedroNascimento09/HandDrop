package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchRefusesAnInstallerWithABrokenSignature(t *testing.T) {
	installer := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(installer, []byte("not an installer"), 0o600); err != nil {
		t.Fatal(err)
	}

	previous := signatureCheck
	signatureCheck = func(string) error {
		return errors.New("the signature does not match the file")
	}
	t.Cleanup(func() { signatureCheck = previous })

	if err := Launch(installer); err == nil {
		t.Fatal("Launch accepted an installer whose signature does not verify")
	}
}

func TestAnUnsignedInstallerKeepsTheChecksumAsItsOnlyGuarantee(t *testing.T) {
	previous := signatureCheck
	signatureCheck = func(string) error { return nil }
	t.Cleanup(func() { signatureCheck = previous })

	if err := checkInstallerSignature("setup.exe"); err != nil {
		t.Fatalf("an unsigned installer was refused: %v", err)
	}
}

func TestAPreparedInstallerStillNeedsToExist(t *testing.T) {
	previous := signatureCheck
	signatureCheck = func(string) error { return nil }
	t.Cleanup(func() { signatureCheck = previous })

	if err := Launch(filepath.Join(t.TempDir(), "missing.exe")); err == nil {
		t.Fatal("Launch accepted a missing installer")
	}
}
