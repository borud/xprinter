// Package appinfo holds build information injected at link time by the
// Makefile. The zero values are what you get from a plain "go build".
package appinfo

import "fmt"

// Build information, populated via -ldflags -X. See LINKER_OPTS in the Makefile.
var (
	CommitHash    = "unknown"
	BuildTime     = "unknown"
	TaggedVersion = "unknown"
	BuiltBy       = "unknown"
)

// String returns a one-line summary of the build.
func String() string {
	return fmt.Sprintf("%s commit=%s built=%s by=%s", TaggedVersion, CommitHash, BuildTime, BuiltBy)
}
