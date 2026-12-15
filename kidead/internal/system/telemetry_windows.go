// SPDX-License-Identifier: Apache-2.0

//go:build windows

package system

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGetTickCount64       = kernel32.NewProc("GetTickCount64")
	procGetLogicalDrives     = kernel32.NewProc("GetLogicalDrives")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetDriveTypeW        = kernel32.NewProc("GetDriveTypeW")

	iphlpapi        = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIfTable  = iphlpapi.NewProc("GetIfTable")
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

type fileTime struct {
	dwLowDateTime  uint32
	dwHighDateTime uint32
}

func (ft fileTime) toUint64() uint64 {
	return (uint64(ft.dwHighDateTime) << 32) | uint64(ft.dwLowDateTime)
}

type mibIfRow struct {
	wszName           [256]uint16
	dwIndex           uint32
	dwType            uint32
	dwMtu             uint32
	dwSpeed           uint32
	dwPhysAddrLen     uint32
	bPhysAddr         [8]byte
	dwAdminStatus     uint32
	dwOperStatus      uint32
	dwLastChange      uint32
	dwInOctets        uint32
	dwInUcastPkts     uint32
	dwInNUcastPkts    uint32
	dwInDiscards      uint32
	dwInErrors        uint32
	dwInUnknownProtos uint32
	dwOutOctets       uint32
	dwOutUcastPkts    uint32
	dwOutNUcastPkts   uint32
	dwOutDiscards     uint32
	dwOutErrors       uint32
	dwOutQLen         uint32
	dwDescrLen        uint32
	bDescr            [256]byte
}

var (
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64
	hasPrevCPU bool
)

func readCPUPercent() float64 {
	var idle, kernel, user fileTime
	ret, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if ret == 0 {
		return 0
	}

	curIdle := idle.toUint64()
	curKernel := kernel.toUint64()
	curUser := user.toUint64()

	if !hasPrevCPU {
		prevIdle, prevKernel, prevUser = curIdle, curKernel, curUser
		hasPrevCPU = true
		return 0
	}

	idleDiff := curIdle - prevIdle
	kernelDiff := curKernel - prevKernel
	userDiff := curUser - prevUser
	prevIdle, prevKernel, prevUser = curIdle, curKernel, curUser

	total := kernelDiff + userDiff
	if total == 0 {
		return 0
	}
	busy := total - idleDiff
	pct := (float64(busy) / float64(total)) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func readMemory() (total, used, free uint64, pct float64) {
	var ms memoryStatusEx
	ms.dwLength = uint32(unsafe.Sizeof(ms))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if ret == 0 {
		return 0, 0, 0, 0
	}
	total = ms.ullTotalPhys
	free = ms.ullAvailPhys
	if total >= free {
		used = total - free
	}
	if total > 0 {
		pct = (float64(used) / float64(total)) * 100.0
	}
	return
}

func readUptimeSeconds() uint64 {
	ret, _, _ := procGetTickCount64.Call()
	return uint64(ret) / 1000
}

func readDisks() []DiskInfo {
	mask, _, _ := procGetLogicalDrives.Call()
	var disks []DiskInfo
	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		drive := fmt.Sprintf("%c:\\", 'A'+i)
		ptr, err := syscall.UTF16PtrFromString(drive)
		if err != nil {
			continue
		}
		// DRIVE_FIXED == 3
		dtype, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr)))
		if dtype != 3 {
			continue
		}
		var freeBytesAvail, totalBytes, totalFreeBytes uint64
		ret, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(ptr)),
			uintptr(unsafe.Pointer(&freeBytesAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFreeBytes)),
		)
		if ret == 0 || totalBytes == 0 {
			continue
		}
		used := totalBytes - totalFreeBytes
		pct := (float64(used) / float64(totalBytes)) * 100.0
		health := "Healthy"
		if pct > 90 {
			health = "Warning (Low Space)"
		}
		disks = append(disks, DiskInfo{
			Device:      fmt.Sprintf("Local Disk (%c:)", 'A'+i),
			MountPoint:  drive,
			Filesystem:  "NTFS",
			TotalBytes:  totalBytes,
			UsedBytes:   used,
			FreeBytes:   totalFreeBytes,
			UsedPercent: pct,
			Health:      health,
		})
	}
	return disks
}

func readNetworkStats() (rxBytes, txBytes uint64, perIface map[string][2]uint64, supported bool) {
	var size uint32
	ret, _, _ := procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	// ERROR_INSUFFICIENT_BUFFER == 122
	if ret != 122 || size < 4 {
		return 0, 0, nil, false
	}
	buf := make([]byte, size)
	ret, _, _ = procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if ret != 0 {
		return 0, 0, nil, false
	}
	numEntries := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibIfRow{})
	if uintptr(len(buf)) < 4+uintptr(numEntries)*rowSize {
		return 0, 0, nil, false
	}

	perIface = make(map[string][2]uint64)
	for i := uint32(0); i < numEntries; i++ {
		offset := 4 + uintptr(i)*rowSize
		row := (*mibIfRow)(unsafe.Pointer(&buf[offset]))
		// IF_TYPE_SOFTWARE_LOOPBACK == 24
		if row.dwType == 24 {
			continue
		}
		rxBytes += uint64(row.dwInOctets)
		txBytes += uint64(row.dwOutOctets)
		if row.dwPhysAddrLen > 0 && row.dwPhysAddrLen <= 8 {
			mac := formatMAC(row.bPhysAddr[:row.dwPhysAddrLen])
			cur := perIface[mac]
			cur[0] += uint64(row.dwInOctets)
			cur[1] += uint64(row.dwOutOctets)
			perIface[mac] = cur
		}
	}
	return rxBytes, txBytes, perIface, true
}

func formatMAC(b []byte) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprintf("%02x", v)
	}
	return strings.Join(parts, ":")
}

func readCPUTemp() *float64 {
	return nil
}

func readCPUModel() string {
	cmd := exec.Command("reg", "query", `HKLM\HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "/v", "ProcessorNameString")
	out, err := cmd.Output()
	if err == nil {
		lines := strings.Split(string(out), "\n")
		for _, line := range lines {
			if strings.Contains(line, "ProcessorNameString") {
				parts := strings.SplitN(line, "REG_SZ", 2)
				if len(parts) == 2 {
					return strings.TrimSpace(parts[1])
				}
			}
		}
	}
	return "x86_64 Processor"
}

func readKernelVersion() string {
	return "Windows Host (Target: Debian 12 Linux 6.6 LTS)"
}
