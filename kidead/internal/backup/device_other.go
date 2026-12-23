// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package backup

import (
	"path/filepath"
	"strings"
)

// SameFilesystemDevice compares volume names when the platform provides them.
func SameFilesystemDevice(sourcePath, targetPath string) (separate bool, verifiable bool) {
	volA := strings.ToUpper(filepath.VolumeName(filepath.Clean(sourcePath)))
	volB := strings.ToUpper(filepath.VolumeName(filepath.Clean(targetPath)))
	if volA != "" && volB != "" {
		return volA != volB, true
	}
	return false, false
}
