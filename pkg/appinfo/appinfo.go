// Package appinfo holds the build information that the xprinter command
// reports. The Makefile sets it at link time; a plain "go build" leaves every
// value as "unknown".
package appinfo

import "fmt"

// Build information, set with -ldflags -X (see LINKER_OPTS in the Makefile):
// the git commit, the build time, the release version, and who built it.
var (
	CommitHash    = "unknown"
	BuildTime     = "unknown"
	TaggedVersion = "unknown"
	BuiltBy       = "unknown"
)

// String returns the build information on one line, version first.
func String() string {
	return fmt.Sprintf("%s commit=%s built=%s by=%s", TaggedVersion, CommitHash, BuildTime, BuiltBy)
}
