// SPDX-License-Identifier: Apache-2.0

package system

import (
	"context"
	"encoding/json"
	"os/exec"
	"time"
)

type Drive struct {
	BlockDevice
	Model      string `json:"model"`
	Transport  string `json:"tran"`
	Rotational bool   `json:"rota"`
}

// Pertahankan semua cabang. Satu volume LVM atau RAID dapat muncul
// di bawah beberapa disk, dan bind mount bisa mempunyai beberapa lokasi.
type BlockDevice struct {
	Name       string        `json:"name"`
	Type       string        `json:"type"`
	Size       uint64        `json:"size"`
	ID         string        `json:"maj:min"`
	Filesystem string        `json:"fstype"`
	Mounts     []string      `json:"mountpoints"`
	Removable  bool          `json:"rm,omitempty"`
	Hotplug    bool          `json:"hotplug,omitempty"`
	Label      string        `json:"label,omitempty"`
	UUID       string        `json:"uuid,omitempty"`
	Children   []BlockDevice `json:"children,omitempty"`
}

func (d *BlockDevice) cleanMounts() {
	mounts := make([]string, 0, len(d.Mounts))
	for _, mount := range d.Mounts {
		if mount != "" {
			mounts = append(mounts, mount)
		}
	}
	d.Mounts = mounts
	for i := range d.Children {
		d.Children[i].cleanMounts()
	}
}

func PhysicalDrives(parent context.Context) []Drive {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "lsblk", "--json", "--bytes", "--tree", "--output", "NAME,MODEL,TYPE,TRAN,RM,HOTPLUG,LABEL,UUID,SIZE,ROTA,MAJ:MIN,FSTYPE,MOUNTPOINTS").Output()
	if err != nil {
		return nil
	}
	return parseDrives(raw)
}
func parseDrives(raw []byte) []Drive {
	var result struct{ Blockdevices []Drive }
	if json.Unmarshal(raw, &result) != nil {
		return nil
	}
	disks := []Drive{}
	for _, d := range result.Blockdevices {
		if d.Type == "disk" && d.Size > 0 {
			d.cleanMounts()
			disks = append(disks, d)
		}
	}
	return disks
}
