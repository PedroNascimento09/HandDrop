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
var Version = "0.1.6"

// Channel marks official release builds. The release workflow stamps it with
// "release"; any other value is a local build, which the updater must never
// replace with a published release.
var Channel = ""

// IsLocal reports whether this binary was built outside the release workflow.
func IsLocal() bool { return Channel != "release" }
