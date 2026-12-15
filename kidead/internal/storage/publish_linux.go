// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Jika didukung, inode belum mempunyai nama sampai transfer sukses. Kernel
// dapat melepaskannya saat proses mati tanpa menyapu file lama milik pengguna.
func createUpload(dir *os.Root, folder *os.File) (*os.File, string, error) {
	fd, err := unix.Openat(int(folder.Fd()), ".", unix.O_TMPFILE|unix.O_WRONLY|unix.O_CLOEXEC, 0o600)
	switch err {
	case nil:
		return os.NewFile(uintptr(fd), "kidea-transfer"), "", nil
	case unix.EOPNOTSUPP, unix.EINVAL, unix.EISDIR, unix.ENOENT:
		return namedUpload(dir)
	default:
		return nil, "", err
	}
}

func publishUpload(folder, f *os.File, tmp, name string) error {
	fd := int(folder.Fd())
	if tmp == "" {
		src := fmt.Sprintf("/proc/self/fd/%d", f.Fd())
		return unix.Linkat(unix.AT_FDCWD, src, fd, name, unix.AT_SYMLINK_FOLLOW)
	}
	return unix.Linkat(fd, tmp, fd, name, 0)
}
