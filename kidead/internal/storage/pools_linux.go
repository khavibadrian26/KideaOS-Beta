// SPDX-License-Identifier: Apache-2.0

//go:build linux

package storage

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func discoverHostPools() []StoragePool {
	var pools []StoragePool

	if raw, err := os.ReadFile("/proc/mdstat"); err == nil {
		mdPools := ParseMDStat(string(raw))
		if len(mdPools) > 0 {
			enrichPoolsFromLSBLK(mdPools)
			pools = append(pools, mdPools...)
		}
	}

	if zPools := discoverZFS(); len(zPools) > 0 {
		pools = append(pools, zPools...)
	}

	return pools
}

func enrichPoolsFromLSBLK(pools []StoragePool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "lsblk", "--json", "--bytes", "--paths", "--output", "NAME,FSTYPE,MOUNTPOINTS,SIZE,LABEL").Output()
	if err != nil {
		return
	}
	type node struct {
		Name        string   `json:"name"`
		FSType      string   `json:"fstype"`
		Mountpoints []string `json:"mountpoints"`
		Size        uint64   `json:"size"`
		Label       string   `json:"label"`
		Children    []node   `json:"children"`
	}
	var parsed struct {
		Blockdevices []node `json:"blockdevices"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return
	}

	byDev := make(map[string]node)
	var walk func(node)
	walk = func(n node) {
		if n.Name != "" {
			byDev[n.Name] = n
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, d := range parsed.Blockdevices {
		walk(d)
	}

	for i := range pools {
		info, ok := byDev[pools[i].ArrayDevice]
		if !ok {
			continue
		}
		if info.Label != "" {
			pools[i].Name = info.Label
		}
		if info.FSType != "" {
			pools[i].Filesystem = info.FSType
		}
		if info.Size > 0 {
			pools[i].TotalBytes = info.Size
		}
		for _, mp := range info.Mountpoints {
			if strings.TrimSpace(mp) != "" {
				pools[i].MountPath = mp
				var st syscall.Statfs_t
				if syscall.Statfs(mp, &st) == nil && st.Blocks > 0 {
					bsize := uint64(st.Bsize)
					total := st.Blocks * bsize
					free := st.Bavail * bsize
					used := total - (st.Bfree * bsize)
					pools[i].TotalBytes = total
					pools[i].FreeBytes = free
					pools[i].UsedBytes = used
					if total > 0 {
						pools[i].UsedPercent = math.Round((float64(used)/float64(total))*1000) / 10
					}
				}
				break
			}
		}
	}
}

func discoverZFS() []StoragePool {
	zpoolBin, err := exec.LookPath("zpool")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, zpoolBin, "list", "-H", "-p", "-o", "name,size,alloc,free,health,altroot").Output()
	if err != nil {
		return nil
	}
	var pools []StoragePool
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 5 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		name := strings.TrimSpace(fields[0])
		size, _ := strconv.ParseUint(strings.TrimSpace(fields[1]), 10, 64)
		alloc, _ := strconv.ParseUint(strings.TrimSpace(fields[2]), 10, 64)
		free, _ := strconv.ParseUint(strings.TrimSpace(fields[3]), 10, 64)
		health := strings.ToUpper(strings.TrimSpace(fields[4]))
		mp := "/" + name
		if len(fields) >= 6 && strings.TrimSpace(fields[5]) != "" && strings.TrimSpace(fields[5]) != "-" {
			mp = strings.TrimSpace(fields[5])
		}
		status := "online"
		degraded := false
		if health != "ONLINE" {
			status = "degraded"
			degraded = true
		}
		usedPct := 0.0
		if size > 0 {
			usedPct = math.Round((float64(alloc)/float64(size))*1000) / 10
		}
		pools = append(pools, StoragePool{
			ID:          "zfs-" + name,
			Name:        name,
			ArrayDevice: "zpool:" + name,
			RaidLevel:   "ZFS",
			Filesystem:  "zfs",
			Status:      status,
			MountPath:   mp,
			TotalBytes:  size,
			UsedBytes:   alloc,
			FreeBytes:   free,
			UsedPercent: usedPct,
			Degraded:    degraded,
			Detail:      "ZFS pool status: " + health,
		})
	}
	return pools
}
