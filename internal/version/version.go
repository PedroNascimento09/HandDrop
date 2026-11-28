// Package version is the single source of truth for the displayed build
// version. Release builds may override Version with:
//
//	-ldflags "-X github.com/fotoshare/fotoshare/internal/version.Version=x.y.z"
package version

// Version is the current FotoShare release.
var Version = "0.1.0"
