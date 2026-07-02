// Package version provides build version information.
// Variables are injected via ldflags at build time.
package version

var (
	// Version is the git tag or commit hash.
	Version = "dev"
	// BuildTime is the build timestamp.
	BuildTime = "unknown"
)
