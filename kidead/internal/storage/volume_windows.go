// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func probeVolume(folder *os.File) (Volume, error) {
	full, err := filepath.Abs(folder.Name())
	if err != nil {
		return Volume{}, err
	}
	p, err := windows.UTF16PtrFromString(full)
	if err != nil {
		return Volume{}, err
	}
	var mount [windows.MAX_PATH + 1]uint16
	if err = windows.GetVolumePathName(p, &mount[0], uint32(len(mount))); err != nil {
		return Volume{}, err
	}
	v := Volume{MountPoint: windows.UTF16ToString(mount[:])}
	v.DeviceID = strings.ToUpper(v.MountPoint)
	if err = windows.GetDiskFreeSpaceEx(p, &v.FreeBytes, &v.TotalBytes, nil); err != nil {
		return Volume{}, err
	}
	return v, nil
}

func describeVolume(folder *os.File, v *Volume) {
	var name [64]uint16
	if windows.GetVolumeInformationByHandle(windows.Handle(folder.Fd()), nil, 0, nil, nil, nil, &name[0], uint32(len(name))) == nil {
		v.Filesystem = windows.UTF16ToString(name[:])
	}
}
