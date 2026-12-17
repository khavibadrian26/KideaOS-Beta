// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package backup

import (
	"path/filepath"
	"strings"
)

// SameFilesystemDevice checks volume letters on non-Linux hosts; returns verifiable=false when physical boundaries cannot be proven.
func SameFilesystemDevice(nasRoot, targetPath string) (separate bool, verifiable bool) {
	volA := strings.ToUpper(filepath.VolumeName(filepath.Clean(nasRoot)))
	volB := strings.ToUpper(filepath.VolumeName(filepath.Clean(targetPath)))
	if volA != "" && volB != "" && volA != volB {
		return true, true
	}
	return false, false
}
