// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

const (
	ActionDiskSMART  = "disk.smart"
	ActionUSBMount   = "disk.usb.mount"
	ActionUSBUnmount = "disk.usb.unmount"

	DefaultUSBMountRoot = "/mnt/kidea-usb"
)

var (
	blockDeviceNameRe = regexp.MustCompile(`^[a-z0-9]{2,16}$`)
	usbLabelRe        = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)
)

// DiskSMARTParams holds parameters for disk.smart.
type DiskSMARTParams struct {
	Device string `json:"device"`
}

// DiskSMARTData holds structured SMART health diagnostics returned by kidea-helper.
type DiskSMARTData struct {
	Device             string `json:"device"`
	Available          bool   `json:"available"`
	Healthy            *bool  `json:"healthy,omitempty"`
	Status             string `json:"status"` // "healthy" | "warning" | "failing" | "unsupported" | "unavailable"
	TemperatureC       *int   `json:"temperatureC,omitempty"`
	PowerOnHours       *int64 `json:"powerOnHours,omitempty"`
	ReallocatedSectors *int64 `json:"reallocatedSectors,omitempty"`
	WearLevelPct       *int   `json:"wearLevelPct,omitempty"`
	Model              string `json:"model,omitempty"`
	Serial             string `json:"serial,omitempty"`
	Detail             string `json:"detail,omitempty"`
}

// USBMountParams holds parameters for disk.usb.mount.
type USBMountParams struct {
	Device string `json:"device"`
	Label  string `json:"label,omitempty"`
}

// USBMountResult reports a completed removable USB mount operation.
type USBMountResult struct {
	Device     string `json:"device"`
	MountPoint string `json:"mountPoint"`
	Filesystem string `json:"filesystem"`
	Mounted    bool   `json:"mounted"`
	Detail     string `json:"detail,omitempty"`
}

// USBUnmountParams holds parameters for disk.usb.unmount.
type USBUnmountParams struct {
	MountPoint string `json:"mountPoint"`
}

// USBUnmountResult reports a completed safe USB unmount operation.
type USBUnmountResult struct {
	MountPoint string `json:"mountPoint"`
	Unmounted  bool   `json:"unmounted"`
	Detail     string `json:"detail,omitempty"`
}

// ValidateBlockDeviceName allows only short Linux block device names (e.g. sda, sdb1, nvme0n1).
func ValidateBlockDeviceName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed != name || trimmed == "" {
		return fmt.Errorf("nama perangkat disk tidak valid")
	}
	if !blockDeviceNameRe.MatchString(trimmed) {
		return fmt.Errorf("nama perangkat harus 2-16 karakter alfanumerik huruf kecil tanpa path (mis. sda, nvme0n1)")
	}
	return nil
}

// ValidateUSBLabel checks an optional USB mount folder label.
func ValidateUSBLabel(label string) error {
	if label == "" {
		return nil
	}
	if strings.TrimSpace(label) != label || !usbLabelRe.MatchString(label) {
		return fmt.Errorf("label mount USB hanya boleh berisi huruf, angka, '-', dan '_' (maks. 32 karakter)")
	}
	return nil
}

// ValidateUSBMountPoint ensures unmount targets strictly a single safe subdirectory under /mnt/kidea-usb.
func ValidateUSBMountPoint(mountPoint string) error {
	if mountPoint == "" || strings.TrimSpace(mountPoint) != mountPoint || strings.ContainsAny(mountPoint, "\\\x00\r\n") {
		return fmt.Errorf("path mountPoint USB tidak valid")
	}
	if strings.Contains(mountPoint, "..") {
		return fmt.Errorf("path mountPoint USB tidak boleh mengandung '..'")
	}
	cleaned := path.Clean(mountPoint)
	if cleaned != mountPoint || !strings.HasPrefix(cleaned, DefaultUSBMountRoot+"/") {
		return fmt.Errorf("mountPoint harus berada di dalam %s/<nama>", DefaultUSBMountRoot)
	}
	if path.Dir(cleaned) != DefaultUSBMountRoot {
		return fmt.Errorf("mountPoint harus menunjuk langsung subfolder di %s", DefaultUSBMountRoot)
	}
	base := path.Base(cleaned)
	if !usbLabelRe.MatchString(base) {
		return fmt.Errorf("nama folder mount USB tidak valid")
	}
	return nil
}
