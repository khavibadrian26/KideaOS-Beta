// SPDX-License-Identifier: Apache-2.0

package storage

import "testing"

func TestParseMDStatHealthyDegradedAndRebuilding(t *testing.T) {
	sample := `Personalities : [raid1] [raid5] [linear]
md0 : active raid1 sdb[1] sda[0]
      1953382400 blocks super 1.2 [2/2] [UU]

md1 : active raid5 sde[3](S) sdd[2](F) sdc[1] sdb[0]
      3906764800 blocks super 1.2 level 5, 512k chunk, algorithm 2 [3/2] [UU_]
      [=====>...............]  recovery = 28.4% (554760192/1953382400) finish=120.5min speed=193120K/sec

unused devices: <none>
`
	pools := ParseMDStat(sample)
	if len(pools) != 2 {
		t.Fatalf("expected 2 pools, got %d (%+v)", len(pools), pools)
	}

	p0 := pools[0]
	if p0.Name != "md0" || p0.RaidLevel != "RAID1" || p0.Status != "online" || p0.Degraded || p0.DiskCount != 2 {
		t.Fatalf("unexpected healthy md0: %+v", p0)
	}

	p1 := pools[1]
	if p1.Name != "md1" || p1.RaidLevel != "RAID5" || p1.Status != "rebuilding" || !p1.Degraded {
		t.Fatalf("unexpected rebuilding md1: %+v", p1)
	}
	if p1.RebuildPercent == nil || *p1.RebuildPercent != 28.4 {
		t.Fatalf("expected rebuild percent 28.4, got %+v", p1.RebuildPercent)
	}
	faultyFound, spareFound := false, false
	for _, m := range p1.Members {
		if m.Device == "/dev/sdd" && m.State == "faulty" {
			faultyFound = true
		}
		if m.Device == "/dev/sde" && m.State == "spare" {
			spareFound = true
		}
	}
	if !faultyFound || !spareFound {
		t.Fatalf("expected faulty /dev/sdd and spare /dev/sde, got %+v", p1.Members)
	}
}
