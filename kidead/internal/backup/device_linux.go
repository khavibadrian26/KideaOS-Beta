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

// SameFilesystemDevice compares filesystem device IDs. Two filesystems can share one physical disk.
func SameFilesystemDevice(sourcePath, targetPath string) (separate bool, verifiable bool) {
	infoA, okA := statNearestExisting(sourcePath)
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
