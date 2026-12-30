// SPDX-License-Identifier: Apache-2.0

package system

import (
	"io"
	"os"
	"runtime"
	"strings"
)

// HostProbeEnv holds raw host signals used to classify runtime mode and feature availability.
type HostProbeEnv struct {
	GOOS            string
	EnvOverride     string
	KernelRelease   string
	ProductName     string
	SysVendor       string
	CPUInfo         string
	KideaRelease    string
	HasKideaConsole bool
	HasWSLInterop   bool
	HasDocker       bool
}

func detectVirtualization(env HostProbeEnv) string {
	if env.GOOS != "" && env.GOOS != "linux" {
		return "non-linux"
	}
	kern := strings.ToLower(env.KernelRelease)
	if env.HasWSLInterop || strings.Contains(kern, "microsoft") || strings.Contains(kern, "wsl") {
		return "wsl2"
	}
	combined := strings.ToLower(env.ProductName + " " + env.SysVendor)
	switch {
	case strings.Contains(combined, "hyper-v") ||
		strings.Contains(combined, "microsoft corporation") ||
		strings.Contains(combined, "virtual machine"):
		return "hyperv"
	case strings.Contains(combined, "apple virtualization") || strings.Contains(combined, "vz"):
		return "vz"
	case strings.Contains(combined, "qemu") || strings.Contains(combined, "bochs"):
		return "qemu"
	case strings.Contains(combined, "kvm"):
		return "kvm"
	case strings.Contains(combined, "vmware"):
		return "vmware"
	case strings.Contains(combined, "virtualbox") || strings.Contains(combined, "innotek"):
		return "virtualbox"
	case strings.Contains(combined, "parallels"):
		return "parallels"
	case strings.Contains(combined, "xen"):
		return "xen"
	case strings.Contains(combined, "bhyve"):
		return "bhyve"
	}
	if strings.Contains(strings.ToLower(env.CPUInfo), "hypervisor") {
		return "vm"
	}
	return ""
}

// DetectHostCapabilities classifies the host mode and available hardware/OS features.
func DetectHostCapabilities(env HostProbeEnv) HostCapabilities {
	virt := detectVirtualization(env)
	override := HostMode(strings.ToLower(strings.TrimSpace(env.EnvOverride)))

	var caps HostCapabilities
	switch {
	case override == HostModeVMDesktop:
		caps = HostCapabilities{
			HostMode:       HostModeVMDesktop,
			Virtualization: virt,
			SMBPort445:     virt != "wsl2" && virt != "non-linux",
			PowerControl:   virt != "wsl2" && virt != "non-linux",
			Notice:         "Berjalan dalam mode VM/Desktop. Fitur perangkat keras fisik (S.M.A.R.T, RAID, USB passthrough) tidak tersedia.",
		}
	case override == HostModeBareMetal:
		caps = HostCapabilities{
			HostMode:       HostModeBareMetal,
			Virtualization: virt,
			SMART:          true,
			RAID:           false,
			USBPassthrough: true,
			SMBPort445:     true,
			PowerControl:   true,
		}
	case override == HostModeLinuxPackage:
		caps = HostCapabilities{
			HostMode:       HostModeLinuxPackage,
			Virtualization: virt,
			SMART:          true,
			RAID:           false,
			USBPassthrough: true,
			SMBPort445:     true,
			PowerControl:   true,
		}
	case virt == "non-linux":
		caps = HostCapabilities{
			HostMode:       HostModeVMDesktop,
			Virtualization: "non-linux",
			Notice:         "Mode pratinjau non-Linux aktif. Fitur host (S.M.A.R.T, RAID, USB, SMB port 445, daya) tidak tersedia.",
		}
	case virt == "wsl2":
		caps = HostCapabilities{
			HostMode:       HostModeVMDesktop,
			Virtualization: "wsl2",
			Notice:         "Mode ringan WSL2 aktif: SMB port 445 dan kontrol disk fisik (S.M.A.R.T/RAID/USB) tidak tersedia. Gunakan File Saya untuk transfer berkas web.",
		}
	case virt != "":
		caps = HostCapabilities{
			HostMode:       HostModeVMDesktop,
			Virtualization: virt,
			SMBPort445:     true,
			PowerControl:   true,
			Notice:         "Berjalan sebagai server pribadi di dalam VM. Layanan aktif selama komputer host menyala; S.M.A.R.T, RAID, dan USB passthrough tidak tersedia.",
		}
	case env.HasKideaConsole ||
		strings.Contains(strings.ToLower(env.KideaRelease), "profil iso") ||
		strings.Contains(strings.ToLower(env.KideaRelease), "appliance"):
		caps = HostCapabilities{
			HostMode:       HostModeBareMetal,
			SMART:          true,
			RAID:           false,
			USBPassthrough: true,
			SMBPort445:     true,
			PowerControl:   true,
		}
	default:
		caps = HostCapabilities{
			HostMode:       HostModeLinuxPackage,
			SMART:          true,
			RAID:           false,
			USBPassthrough: true,
			SMBPort445:     true,
			PowerControl:   true,
		}
	}

	caps.DockerApps = env.HasDocker
	return caps
}

func readTrimmedFile(path string, maxBytes int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ProbeHostCapabilities collects runtime host signals and derives HostCapabilities.
func ProbeHostCapabilities(hasDocker bool) HostCapabilities {
	env := HostProbeEnv{
		GOOS:        runtime.GOOS,
		EnvOverride: os.Getenv("KIDEA_HOST_MODE"),
		HasDocker:   hasDocker,
	}
	if runtime.GOOS == "linux" {
		env.KernelRelease = readTrimmedFile("/proc/sys/kernel/osrelease", 512)
		env.ProductName = readTrimmedFile("/sys/class/dmi/id/product_name", 512)
		env.SysVendor = readTrimmedFile("/sys/class/dmi/id/sys_vendor", 512)
		env.CPUInfo = readTrimmedFile("/proc/cpuinfo", 16*1024)
		env.KideaRelease = readTrimmedFile("/etc/kidea-release", 2048)
		env.HasKideaConsole = fileExists("/etc/systemd/system/kidea-console.service")
		env.HasWSLInterop = fileExists("/proc/sys/fs/binfmt_misc/WSLInterop")
	}
	return DetectHostCapabilities(env)
}
