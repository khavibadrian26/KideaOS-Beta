// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"testing"
)

func TestValidateUSBMountCandidate(t *testing.T) {
	lsblkSample := []byte(`{
		"blockdevices": [
			{
				"name": "sda", "type": "disk", "tran": "sata", "rm": false, "hotplug": false,
				"children": [
					{"name": "sda1", "type": "part", "fstype": "vfat", "mountpoints": ["/boot/efi"]},
					{"name": "sda2", "type": "part", "fstype": "ext4", "mountpoints": ["/"]}
				]
			},
			{
				"name": "sdb", "type": "disk", "tran": "usb", "rm": true, "hotplug": true,
				"children": [
					{"name": "sdb1", "type": "part", "fstype": "exfat", "label": "CADANGAN NAS", "mountpoints": [null]},
					{"name": "sdb2", "type": "part", "fstype": "crypto_LUKS", "mountpoints": []},
					{"name": "sdb3", "type": "part", "fstype": "ext4", "mountpoints": ["/mnt/kidea-usb/usb-ext"]}
				]
			},
			{
				"name": "sdc", "type": "disk", "tran": "sata", "rm": false, "hotplug": false,
				"children": [
					{"name": "sdc1", "type": "part", "fstype": "ext4", "mountpoints": []}
				]
			}
		]
	}`)

	// Valid USB partition with label sanitization
	got, err := ValidateUSBMountCandidate(lsblkSample, "sdb1", "")
	if err != nil {
		t.Fatalf("unexpected error for sdb1: %v", err)
	}
	if got.MountPoint != "/mnt/kidea-usb/CADANGAN-NAS" || got.Filesystem != "exfat" || got.DevicePath != "/dev/sdb1" {
		t.Fatalf("unexpected mount candidate: %+v", got)
	}

	// Custom requested label overrides disk label
	custom, err := ValidateUSBMountCandidate(lsblkSample, "sdb1", "backup_kantor")
	if err != nil || custom.MountPoint != "/mnt/kidea-usb/backup_kantor" {
		t.Fatalf("unexpected custom label result: %+v err=%v", custom, err)
	}

	// Already mounted inside /mnt/kidea-usb -> idempotent report
	already, err := ValidateUSBMountCandidate(lsblkSample, "sdb3", "")
	if err != nil || !already.AlreadyMounted || already.MountPoint != "/mnt/kidea-usb/usb-ext" {
		t.Fatalf("expected AlreadyMounted=true, got %+v err=%v", already, err)
	}

	// Must refuse system disk partition, whole parent disk, non-removable internal disk, LUKS, missing disk
	refusals := []string{"sda1", "sda2", "sdb", "sdb2", "sdc1", "nvme9n9"}
	for _, dev := range refusals {
		if _, err := ValidateUSBMountCandidate(lsblkSample, dev, ""); err == nil {
			t.Fatalf("expected refusal for %q", dev)
		}
	}
}
