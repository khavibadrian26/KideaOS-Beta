// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"encoding/json"
	"fmt"
	"kidead/internal/helperproto"
	"path"
	"strings"
)

type lsblkDiskNode struct {
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Tran       string          `json:"tran"`
	RM         bool            `json:"rm"`
	Hotplug    bool            `json:"hotplug"`
	FSType     string          `json:"fstype"`
	Mountpoint string          `json:"mountpoint"`
	Mounts     []string        `json:"mountpoints"`
	PKName     string          `json:"pkname"`
	Label      string          `json:"label"`
	Children   []lsblkDiskNode `json:"children"`
}

// ValidatedUSBMount describes a verified removable USB filesystem ready to mount under /mnt/kidea-usb.
type ValidatedUSBMount struct {
	Device         string
	DevicePath     string
	Filesystem     string
	MountPoint     string
	AlreadyMounted bool
}

var allowedUSBFilesystems = map[string]bool{
	"ext4":  true,
	"exfat": true,
	"vfat":  true,
	"ntfs":  true,
	"ntfs3": true,
	"btrfs": true,
	"xfs":   true,
}

var protectedSystemMounts = map[string]bool{
	"/":         true,
	"/boot":     true,
	"/boot/efi": true,
	"/usr":      true,
	"/var":      true,
	"/etc":      true,
	"/home":     true,
	"/opt":      true,
	"/srv":      true,
	"/root":     true,
}

func (n lsblkDiskNode) allMounts() []string {
	seen := make(map[string]bool)
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	add(n.Mountpoint)
	for _, m := range n.Mounts {
		add(m)
	}
	return out
}

func hasProtectedMountInSubtree(node lsblkDiskNode) (string, bool) {
	for _, m := range node.allMounts() {
		cleaned := path.Clean(m)
		if protectedSystemMounts[cleaned] {
			return cleaned, true
		}
	}
	for _, c := range node.Children {
		if m, ok := hasProtectedMountInSubtree(c); ok {
			return m, true
		}
	}
	return "", false
}

func sanitizeUSBFolderName(raw, fallback string) string {
	src := strings.TrimSpace(raw)
	if src == "" {
		src = strings.TrimSpace(fallback)
	}
	var b strings.Builder
	for _, r := range src {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
		if b.Len() >= 32 {
			break
		}
	}
	name := strings.Trim(b.String(), "-_")
	if name == "" {
		name = fallback
	}
	if len(name) > 32 {
		name = name[:32]
	}
	return name
}

// ValidateUSBMountCandidate inspects lsblk JSON to guarantee only removable non-system USB filesystems are mounted.
func ValidateUSBMountCandidate(lsblkJSON []byte, device, requestedLabel string) (ValidatedUSBMount, error) {
	if err := helperproto.ValidateBlockDeviceName(device); err != nil {
		return ValidatedUSBMount{}, err
	}
	if err := helperproto.ValidateUSBLabel(requestedLabel); err != nil {
		return ValidatedUSBMount{}, err
	}

	var parsed struct {
		Blockdevices []lsblkDiskNode `json:"blockdevices"`
	}
	if err := json.Unmarshal(lsblkJSON, &parsed); err != nil {
		return ValidatedUSBMount{}, fmt.Errorf("gagal membaca struktur perangkat lsblk: %w", err)
	}

	// Find target node together with its root top-level disk node.
	var target *lsblkDiskNode
	var rootDisk *lsblkDiskNode

	var walk func(node lsblkDiskNode, root lsblkDiskNode)
	walk = func(node lsblkDiskNode, root lsblkDiskNode) {
		if target != nil {
			return
		}
		if node.Name == device {
			nCopy := node
			rCopy := root
			target = &nCopy
			rootDisk = &rCopy
			return
		}
		for _, ch := range node.Children {
			walk(ch, root)
		}
	}
	for _, top := range parsed.Blockdevices {
		walk(top, top)
	}

	if target == nil || rootDisk == nil {
		return ValidatedUSBMount{}, fmt.Errorf("perangkat '%s' tidak ditemukan", device)
	}

	// Resolve pkname parent disk if lsblk wasn't hierarchical.
	if target.PKName != "" && rootDisk.Name == target.Name {
		for _, top := range parsed.Blockdevices {
			if top.Name == target.PKName {
				rCopy := top
				rootDisk = &rCopy
				break
			}
		}
	}

	// Safety guard 1: Refuse if ANY partition on the physical disk is a protected system mount.
	if protMount, isSys := hasProtectedMountInSubtree(*rootDisk); isSys {
		return ValidatedUSBMount{}, fmt.Errorf("ditolak: disk fisik '%s' memuat partisi sistem (%s)", rootDisk.Name, protMount)
	}
	for _, dev := range parsed.Blockdevices {
		if dev.PKName == rootDisk.Name {
			if protMount, isSys := hasProtectedMountInSubtree(dev); isSys {
				return ValidatedUSBMount{}, fmt.Errorf("ditolak: disk fisik '%s' memuat partisi sistem (%s)", rootDisk.Name, protMount)
			}
		}
	}

	// Safety guard 2: Device or parent disk must genuinely be USB/removable/hotplug.
	isRemovable := strings.EqualFold(target.Tran, "usb") || target.RM || target.Hotplug ||
		strings.EqualFold(rootDisk.Tran, "usb") || rootDisk.RM || rootDisk.Hotplug
	if !isRemovable {
		return ValidatedUSBMount{}, fmt.Errorf("ditolak: perangkat '%s' bukan drive USB atau media lepas-pasang (tran=%q)", device, firstNonEmptyStr(rootDisk.Tran, target.Tran))
	}

	// Safety guard 3: Target must have a mountable allowlisted filesystem (not a raw partitioned disk).
	if len(target.Children) > 0 {
		return ValidatedUSBMount{}, fmt.Errorf("pilih partisi di dalam '%s' untuk dipasang, bukan disk induknya", device)
	}
	fs := strings.ToLower(strings.TrimSpace(target.FSType))
	if !allowedUSBFilesystems[fs] {
		if fs == "" {
			return ValidatedUSBMount{}, fmt.Errorf("partisi '%s' belum memiliki filesystem terformat yang didukung", device)
		}
		return ValidatedUSBMount{}, fmt.Errorf("filesystem '%s' pada '%s' tidak diizinkan untuk mount otomatis", fs, device)
	}

	// Check existing mount points.
	for _, m := range target.allMounts() {
		cleaned := path.Clean(m)
		if strings.HasPrefix(cleaned, helperproto.DefaultUSBMountRoot+"/") {
			return ValidatedUSBMount{
				Device:         device,
				DevicePath:     "/dev/" + device,
				Filesystem:     fs,
				MountPoint:     cleaned,
				AlreadyMounted: true,
			}, nil
		}
		return ValidatedUSBMount{}, fmt.Errorf("perangkat '%s' sudah terpasang di lokasi lain (%s)", device, cleaned)
	}

	folderName := sanitizeUSBFolderName(requestedLabel, device)
	if requestedLabel == "" && target.Label != "" {
		folderName = sanitizeUSBFolderName(target.Label, device)
	}
	mountPoint := helperproto.DefaultUSBMountRoot + "/" + folderName
	if err := helperproto.ValidateUSBMountPoint(mountPoint); err != nil {
		return ValidatedUSBMount{}, err
	}

	return ValidatedUSBMount{
		Device:     device,
		DevicePath: "/dev/" + device,
		Filesystem: fs,
		MountPoint: mountPoint,
	}, nil
}
