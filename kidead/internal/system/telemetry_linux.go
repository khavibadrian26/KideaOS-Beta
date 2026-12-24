// SPDX-License-Identifier: Apache-2.0

//go:build linux

package system

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

var (
	prevIdleLinux       uint64
	prevTotalLinux      uint64
	hasPrevLinux        bool
	mountFieldUnescaper = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	cpuTempMu           sync.Mutex
	cachedCPUTempPath   string
)

func readCPUPercent() float64 {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
	if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
		data = data[:nl]
	}
	fields := strings.Fields(string(data))
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0
	}
	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		val, _ := strconv.ParseUint(fields[i], 10, 64)
		total += val
		if i == 4 || i == 5 {
			idle += val
		}
	}
	if !hasPrevLinux {
		prevIdleLinux, prevTotalLinux = idle, total
		hasPrevLinux = true
		return 0
	}
	totalDiff := total - prevTotalLinux
	idleDiff := idle - prevIdleLinux
	prevIdleLinux, prevTotalLinux = idle, total
	if totalDiff == 0 {
		return 0
	}
	return (float64(totalDiff-idleDiff) / float64(totalDiff)) * 100.0
}

func readMemory() (total, used, free uint64, pct float64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()

	var memTotal, memAvail uint64
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			memTotal = val * 1024
		case "MemAvailable:":
			memAvail = val * 1024
		}
	}
	total = memTotal
	free = memAvail
	if total >= free {
		used = total - free
	}
	if total > 0 {
		pct = (float64(used) / float64(total)) * 100.0
	}
	return
}

func readUptimeSeconds() uint64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	secs, _ := strconv.ParseFloat(fields[0], 64)
	return uint64(secs)
}

func isVirtualFS(fsType, device string) bool {
	switch fsType {
	case "proc", "sysfs", "tmpfs", "devtmpfs", "devpts", "cgroup", "cgroup2",
		"pstore", "securityfs", "debugfs", "tracefs", "configfs", "fusectl",
		"mqueue", "hugetlbfs", "autofs", "efivarfs", "binfmt_misc", "squashfs",
		"overlay", "ramfs", "rpc_pipefs", "nfsd", "nsfs":
		return true
	}
	if strings.HasPrefix(fsType, "fuse.") && fsType != "fuse.sshfs" && fsType != "fuseblk" {
		return true
	}
	if device == "none" || device == "udev" || device == "tmpfs" {
		return true
	}
	return false
}

func unescapeMountField(s string) string {
	return mountFieldUnescaper.Replace(s)
}

func readDisks() []DiskInfo {
	f, err := os.Open("/proc/mounts")
	var disks []DiskInfo
	seenDev := make(map[string]bool)

	if err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 3 {
				continue
			}
			device := unescapeMountField(fields[0])
			mountPoint := unescapeMountField(fields[1])
			fsType := fields[2]

			if isVirtualFS(fsType, device) {
				continue
			}
			// Ignore docker/container bind mounts & snap loops
			if strings.HasPrefix(mountPoint, "/var/lib/docker") ||
				strings.HasPrefix(mountPoint, "/snap") ||
				strings.HasPrefix(mountPoint, "/run") ||
				strings.HasPrefix(mountPoint, "/sys") ||
				strings.HasPrefix(mountPoint, "/proc") ||
				strings.HasPrefix(mountPoint, "/dev") {
				continue
			}
			if seenDev[device] {
				continue
			}

			var stat syscall.Statfs_t
			if err := syscall.Statfs(mountPoint, &stat); err != nil || stat.Blocks == 0 {
				continue
			}
			total := stat.Blocks * uint64(stat.Bsize)
			if total == 0 {
				continue
			}
			seenDev[device] = true
			free := stat.Bavail * uint64(stat.Bsize)
			var used uint64
			if total >= free {
				used = total - free
			}
			pct := (float64(used) / float64(total)) * 100.0
			health := "Unknown"
			if pct > 90 {
				health = "Warning (Low Space)"
			}
			disks = append(disks, DiskInfo{
				Device:      device,
				MountPoint:  mountPoint,
				Filesystem:  fsType,
				TotalBytes:  total,
				UsedBytes:   used,
				FreeBytes:   free,
				UsedPercent: pct,
				Health:      health,
			})
		}
	}

	if len(disks) == 0 {
		var stat syscall.Statfs_t
		if err := syscall.Statfs("/", &stat); err == nil && stat.Blocks > 0 {
			total := stat.Blocks * uint64(stat.Bsize)
			free := stat.Bavail * uint64(stat.Bsize)
			used := total - free
			pct := (float64(used) / float64(total)) * 100.0
			health := "Unknown"
			if pct > 90 {
				health = "Warning (Low Space)"
			}
			disks = append(disks, DiskInfo{
				Device:      "rootfs",
				MountPoint:  "/",
				Filesystem:  "linux",
				TotalBytes:  total,
				UsedBytes:   used,
				FreeBytes:   free,
				UsedPercent: pct,
				Health:      health,
			})
		}
	}
	return disks
}

func readNetworkStats() (rxBytes, txBytes uint64, perIface map[string][2]uint64, supported bool) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0, nil, false
	}
	defer f.Close()

	perIface = make(map[string][2]uint64)
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if lineNo <= 2 {
			continue
		}
		line := strings.TrimSpace(scanner.Text())
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		iface := strings.TrimSpace(line[:colon])
		fields := strings.Fields(line[colon+1:])
		if len(fields) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		perIface[iface] = [2]uint64{rx, tx}
		if iface != "lo" {
			rxBytes += rx
			txBytes += tx
		}
	}
	return rxBytes, txBytes, perIface, true
}

func readCPUTemp() *float64 {
	cpuTempMu.Lock()
	cached := cachedCPUTempPath
	cpuTempMu.Unlock()

	if cached != "" {
		if raw, err := os.ReadFile(cached); err == nil {
			if val, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && val > 0 {
				tempC := val / 1000.0
				if tempC > 5 && tempC < 130 {
					return &tempC
				}
			}
		}
		cpuTempMu.Lock()
		cachedCPUTempPath = ""
		cpuTempMu.Unlock()
	}

	matches, err := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	if err != nil || len(matches) == 0 {
		return nil
	}
	for _, p := range matches {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		val, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil || val <= 0 {
			continue
		}
		tempC := val / 1000.0
		if tempC > 5 && tempC < 130 {
			cpuTempMu.Lock()
			cachedCPUTempPath = p
			cpuTempMu.Unlock()
			return &tempC
		}
	}
	return nil
}

func readCPUModel() string {
	cpuinfo, _ := os.ReadFile("/proc/cpuinfo")
	dtModel, _ := os.ReadFile("/proc/device-tree/model")
	return parseLinuxCPUModel(string(cpuinfo), string(dtModel), runtime.GOARCH)
}

func readKernelVersion() string {
	data, err := os.ReadFile("/proc/version")
	if err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 3 {
			return "Linux " + fields[2]
		}
	}
	return "Linux 6.6 LTS"
}
