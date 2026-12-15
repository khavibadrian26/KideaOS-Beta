// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package storage

import (
	"os"
	"path/filepath"
)

func createUpload(dir *os.Root, folder *os.File) (*os.File, string, error) {
	return namedUpload(dir)
}

func publishUpload(folder, f *os.File, tmp, name string) error {
	if err := f.Close(); err != nil {
		return err
	}
	return os.Link(filepath.Join(folder.Name(), tmp), filepath.Join(folder.Name(), name))
}
