// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	reMDHeader   = regexp.MustCompile(`^(md[0-9a-zA-Z_-]+)\s*:\s*(\w+)\s+(raid[0-9]+|linear|multipath)\s*(.*)$`)
	reMDMember   = regexp.MustCompile(`^([a-zA-Z0-9_-]+)\[(\d+)\](?:\(([FS])\))?$`)
	reMDHealth   = regexp.MustCompile(`\[(\d+)/(\d+)\]\s+\[([U_]+)\]`)
	reMDProgress = regexp.MustCompile(`(?:recovery|resync|reshape)\s*=\s*([0-9]+(?:\.[0-9]+)?)%`)
)

// ParseMDStat parses Linux /proc/mdstat text into structured StoragePool entries
// capturing RAID level, active/faulty/spare members, degraded status, and rebuild progress.
func ParseMDStat(raw string) []StoragePool {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var pools []StoragePool
	var cur *StoragePool

	flush := func() {
		if cur == nil {
			return
		}
		if cur.Status == "" {
			cur.Status = "online"
		}
		if cur.Detail == "" {
			switch cur.Status {
			case "rebuilding":
				if cur.RebuildPercent != nil {
					cur.Detail = fmt.Sprintf("Proses sinkronisasi/rebuild sedang berjalan (%.1f%%)", *cur.RebuildPercent)
				} else {
					cur.Detail = "Proses rebuild array sedang berjalan"
				}
			case "degraded":
				cur.Detail = "Array terdegradasi — segera ganti disk yang bermasalah untuk memulihkan redundansi"
			default:
				cur.Detail = "Array sehat dan aktif"
			}
		}
		pools = append(pools, *cur)
		cur = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "Personalities") || strings.HasPrefix(trimmed, "unused devices") {
			flush()
			continue
		}
		if m := reMDHeader.FindStringSubmatch(trimmed); m != nil {
			flush()
			mdName := m[1]
			stateWord := strings.ToLower(m[2])
			level := strings.ToUpper(m[3])
			rest := strings.Fields(m[4])

			var members []PoolMember
			hasFaulty := false
			for _, tok := range rest {
				if mm := reMDMember.FindStringSubmatch(tok); mm != nil {
					slot, _ := strconv.Atoi(mm[2])
					st := "active"
					switch mm[3] {
					case "F":
						st = "faulty"
						hasFaulty = true
					case "S":
						st = "spare"
					}
					members = append(members, PoolMember{
						Device: "/dev/" + mm[1],
						State:  st,
						Slot:   slot,
					})
				}
			}

			status := "online"
			degraded := false
			if stateWord != "active" {
				status = "inactive"
				degraded = true
			} else if hasFaulty {
				status = "degraded"
				degraded = true
			}
			cur = &StoragePool{
				ID:          "pool-" + mdName,
				Name:        mdName,
				ArrayDevice: "/dev/" + mdName,
				RaidLevel:   level,
				Filesystem:  "mdadm",
				Status:      status,
				DiskCount:   len(members),
				MountPath:   "(belum di-mount)",
				Members:     members,
				Degraded:    degraded,
			}
			continue
		}

		if cur == nil {
			continue
		}
		if hm := reMDHealth.FindStringSubmatch(trimmed); hm != nil {
			want, _ := strconv.Atoi(hm[1])
			have, _ := strconv.Atoi(hm[2])
			flags := hm[3]
			if have < want || strings.Contains(flags, "_") {
				cur.Degraded = true
				if cur.Status != "rebuilding" {
					cur.Status = "degraded"
				}
			}
		}
		if pm := reMDProgress.FindStringSubmatch(trimmed); pm != nil {
			if pct, err := strconv.ParseFloat(pm[1], 64); err == nil {
				pct = math.Round(pct*10) / 10
				cur.RebuildPercent = &pct
				cur.Status = "rebuilding"
				cur.Degraded = true
			}
		}
	}
	flush()
	return pools
}
