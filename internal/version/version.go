// Package version is the single source of truth for the displayed build
// version. Release builds may override Version with:
//
//	-ldflags "-X github.com/PedroNascimento09/handdrop/internal/version.Version=x.y.z"
package version

// Version is the current HandDrop release. It must match a tag: the packaging
// manifests are rendered for it and packaging's tests check that the tag
// exists. A local build is stamped over it with
//
//	-X .../internal/version.Version=<number>
//
// (scripts/build-installer.sh does exactly that), so the window, /health and
// the installer name always agree with each other within one build.
var Version = "1.3.2"
