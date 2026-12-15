// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func probeVolume(folder *os.File) (Volume, error) {
	var stats unix.Statfs_t
	var file unix.Stat_t
	fd := int(folder.Fd())
	if err := unix.Fstatfs(fd, &stats); err != nil {
		return Volume{}, err
	}
	if err := unix.Fstat(fd, &file); err != nil {
		return Volume{}, err
	}
	if stats.Bsize <= 0 || stats.Blocks == 0 {
		return Volume{}, ErrCapacity
	}
	available := stats.Bavail
	if available > stats.Blocks {
		available = 0
	}
	return Volume{
		DeviceID:   fmt.Sprintf("%d:%d", unix.Major(file.Dev), unix.Minor(file.Dev)),
		TotalBytes: stats.Blocks * uint64(stats.Bsize),
		FreeBytes:  available * uint64(stats.Bsize),
		ReadOnly:   stats.Flags&unix.ST_RDONLY != 0,
	}, nil
}

func describeVolume(folder *os.File, v *Volume) {
	// Identitas mount dari fd juga membedakan bind mount di namespace systemd.
	fd := strconv.FormatUint(uint64(folder.Fd()), 10)
	info, err := os.ReadFile("/proc/self/fdinfo/" + fd)
	if err != nil {
		return
	}
	mounts, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return
	}
	defer mounts.Close()
	for _, line := range strings.Split(string(info), "\n") {
		if id, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			readMount(mounts, strings.TrimSpace(id), v)
			return
		}
	}
}

func readMount(r io.Reader, id string, v *Volume) {
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		before, after, ok := strings.Cut(sc.Text(), " - ")
		fields, fs := strings.Fields(before), strings.Fields(after)
		if !ok || len(fields) < 6 || len(fs) < 2 || fields[0] != id || fields[2] != v.DeviceID {
			continue
		}
		v.MountPoint = unescape.Replace(fields[4])
		v.Filesystem = fs[0]
		v.Device = unescape.Replace(fs[1])
		return
	}
}
