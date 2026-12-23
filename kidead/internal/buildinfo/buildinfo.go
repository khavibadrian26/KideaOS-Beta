// SPDX-License-Identifier: Apache-2.0

package buildinfo

import "fmt"

// Version, Commit, and BuildTime are overridden at link time via -ldflags -X.
var (
	Version   = "0.4.0-beta.1"
	Commit    = "dev"
	BuildTime = ""
)

func FullVersion() string {
	if BuildTime != "" {
		return fmt.Sprintf("%s+%s (%s)", Version, Commit, BuildTime)
	}
	return fmt.Sprintf("%s+%s", Version, Commit)
}
