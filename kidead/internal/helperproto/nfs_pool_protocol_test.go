// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"strings"
	"testing"
)

func TestValidateNFSClientAndSync(t *testing.T) {
	for _, ok := range []string{"192.168.1.0/24", "10.0.0.5", "nas-client.local", "fe80::1/64"} {
		if err := ValidateNFSClient(ok); err != nil {
			t.Fatalf("expected valid client %q, got %v", ok, err)
		}
	}
	for _, bad := range []string{"", "*", "192.168.1.0/24(rw,no_root_squash)", "10.0.0.1;rm -rf /", "192.168.1.1 10.0.0.1", "999.999.999.999/24"} {
		if err := ValidateNFSClient(bad); err == nil {
			t.Fatalf("expected invalid NFS client %q to be rejected", bad)
		}
	}

	req := `{"action":"nfs.sync","params":{"exports":[{"id":"share-media","name":"Media","path":"/Media","access":"Read/Write","allowedClients":["192.168.1.0/24"],"enabled":true}]}}`
	v, err := DecodeAndValidateRequest(strings.NewReader(req))
	if err != nil || v.Action != ActionNFSSync || v.NFSSync == nil || len(v.NFSSync.Exports) != 1 {
		t.Fatalf("expected valid nfs.sync request, got %+v err=%v", v, err)
	}
}

func TestValidatePoolCreateAndReplace(t *testing.T) {
	valid := PoolCreateParams{
		Name:           "nas_pool1",
		RaidLevel:      "raid1",
		Filesystem:     "ext4",
		Devices:        []string{"/dev/sdb", "/dev/sdc"},
		ConfirmDestroy: true,
	}
	if err := ValidatePoolCreateParams(valid); err != nil {
		t.Fatalf("expected valid pool create, got %v", err)
	}

	// Must require confirmDestroy
	noConfirm := valid
	noConfirm.ConfirmDestroy = false
	if err := ValidatePoolCreateParams(noConfirm); err == nil {
		t.Fatal("expected confirmDestroy=false to be rejected")
	}

	// Must enforce min disks for RAID5 (3) and reject partitions / shell injection
	badRaid5 := valid
	badRaid5.RaidLevel = "raid5"
	if err := ValidatePoolCreateParams(badRaid5); err == nil {
		t.Fatal("expected RAID5 with 2 disks to be rejected")
	}
	badPart := valid
	badPart.Devices = []string{"/dev/sdb1", "/dev/sdc"}
	if err := ValidatePoolCreateParams(badPart); err == nil {
		t.Fatal("expected partition path /dev/sdb1 to be rejected")
	}

	// Replace validation
	rep := PoolReplaceDiskParams{
		ArrayDevice:    "/dev/md0",
		RemoveDevice:   "/dev/sdb",
		AddDevice:      "/dev/sdd",
		ConfirmDestroy: true,
	}
	if err := ValidatePoolReplaceDiskParams(rep); err != nil {
		t.Fatalf("expected valid pool replace, got %v", err)
	}
	repSame := rep
	repSame.AddDevice = "/dev/sdb"
	if err := ValidatePoolReplaceDiskParams(repSame); err == nil {
		t.Fatal("expected same add/remove disk to be rejected")
	}
}
