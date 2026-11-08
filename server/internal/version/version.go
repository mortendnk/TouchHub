// Package version carries build metadata injected via -ldflags.
package version

// Set at build time: -ldflags "-X github.com/mortendnk/touchhub/server/internal/version.Version=v1.2.3".
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns a one-line version description.
func String() string {
	return Version + " (" + Commit + ", " + Date + ")"
}
