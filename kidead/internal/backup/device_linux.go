// SPDX-License-Identifier: Apache-2.0

//go:build linux

package backup

import (
	"os"
	"path/filepath"
	"syscall"
)

func statNearestExisting(p string) (os.FileInfo, bool) {
	cur := filepath.Clean(p)
	for {
		if info, err := os.Stat(cur); err == nil {
			return info, true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return nil, false
		}
		cur = parent
	}
}

// SameFilesystemDevice checks via st_dev whether targetPath resides on a distinct filesystem/device from nasRoot.
func SameFilesystemDevice(nasRoot, targetPath string) (separate bool, verifiable bool) {
	infoA, okA := statNearestExisting(nasRoot)
	infoB, okB := statNearestExisting(targetPath)
	if !okA || !okB {
		return false, false
	}
	stA, okA := infoA.Sys().(*syscall.Stat_t)
	stB, okB := infoB.Sys().(*syscall.Stat_t)
	if !okA || !okB {
		return false, false
	}
	return stA.Dev != stB.Dev, true
}
