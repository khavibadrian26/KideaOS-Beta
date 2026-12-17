// SPDX-License-Identifier: Apache-2.0

package system

import "testing"

func TestInventory(t *testing.T) {
	d := parseDrives([]byte(`{"blockdevices":[{"name":"nvme0n1","type":"disk","rota":false,"size":4294967296},{"name":"loop0","type":"loop","size":512}]}`))
	if len(d) != 1 || d[0].Name != "nvme0n1" {
		t.Fatal(d)
	}
	if parseDrives([]byte("invalid")) != nil {
		t.Fatal("malformed inventory accepted")
	}
}

func TestInventoryMountTree(t *testing.T) {
	disks := parseDrives([]byte(`{"blockdevices":[
		{"name":"sda","type":"disk","size":8000,"maj:min":"8:0","mountpoints":[null],
		"children":[{"name":"sda1","type":"part","maj:min":"8:1","mountpoints":["/boot"]},
		{"name":"sda2","type":"part","children":[
		{"name":"vg-data","type":"lvm","maj:min":"253:0","fstype":"ext4","mountpoints":["/srv/nas",null,"/mnt/data"]}]}]},
		{"name":"sdb","type":"disk","size":9000,"maj:min":"8:16","tran":"usb","rm":true,"hotplug":true,"label":"USB_NAS","fstype":"ext4","mountpoints":["/media/tim"]},
		{"name":"sr0","type":"rom","size":700}
	]}`))
	if len(disks) != 2 || len(disks[0].Mounts) != 0 || len(disks[0].Children) != 2 || len(disks[0].Children[1].Children) != 1 {
		t.Fatalf("unexpected device tree: %+v", disks)
	}
	data := disks[0].Children[1].Children[0]
	if data.ID != "253:0" || data.Filesystem != "ext4" || len(data.Mounts) != 2 || data.Mounts[1] != "/mnt/data" || disks[1].Mounts[0] != "/media/tim" {
		t.Fatalf("lost mount metadata: %+v", disks)
	}
	if !disks[1].Removable || !disks[1].Hotplug || disks[1].Label != "USB_NAS" {
		t.Fatalf("lost removable USB metadata: %+v", disks[1])
	}
}
