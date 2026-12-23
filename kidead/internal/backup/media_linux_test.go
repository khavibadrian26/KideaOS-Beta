// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// QEMU has no block devices. Supply just the lsblk topology, using the real
// device numbers of the guest's root, NAS and removable tmpfs mounts.
func TestMountedBackupQEMU(t *testing.T) {
	if os.Getenv("KIDEA_TEST_QEMU") != "1" {
		t.Skip("requires diskless QEMU guest")
	}
	const mount = "/mnt/kidea-usb/QEMU"
	deviceID := func(dir string) string {
		var stat unix.Stat_t
		if err := unix.Stat(dir, &stat); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%d:%d", unix.Major(stat.Dev), unix.Minor(stat.Dev))
	}
	rootID, nasID, mediaID := deviceID("/"), deviceID("/tmp"), deviceID(mount)
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	inventory := func(separate bool, uuid string) {
		boundary := ""
		if separate {
			boundary = `]}, {"type":"disk","size":8388608,"maj:min":"8:16","children":[`
		} else {
			boundary = ","
		}
		script := fmt.Sprintf(`#!/bin/sh
echo '{"blockdevices":[{"type":"disk","size":100663296,"maj:min":"8:0","children":[
{"maj:min":"%s"},{"maj:min":"%s"}%s
{"maj:min":"%s","uuid":"%s","mountpoints":["%s"]}]}]}'
`, rootID, nasID, boundary, mediaID, uuid, mount)
		if err := os.WriteFile(filepath.Join(dir, "lsblk"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	nas := filepath.Join(dir, "nas")
	if err := os.MkdirAll(filepath.Join(nas, "Documents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nas, "Documents", "item"), []byte("media"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(dir, nas, nil)
	ctx := context.Background()
	target := mount + "/kidea-backups"
	job, err := m.UpsertJob(BackupJobRequest{
		Name: "QEMU", TargetPath: target, RequireExternalDisk: true, TargetVolumeUUID: "expected",
	})
	if err != nil {
		t.Fatal(err)
	}
	reject := func(reason string) {
		t.Helper()
		if _, err := m.RunJob(ctx, job.ID); err == nil {
			t.Fatalf("accepted %s", reason)
		}
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Fatalf("wrote to %s: %v", reason, err)
		}
	}
	inventory(false, "expected")
	reject("another partition on the same disk")
	inventory(true, "wrong")
	reject("replaced volume")
	inventory(true, "expected")
	media := m.RecoveryMedia(ctx)
	if len(media) != 1 || !media[0].SeparateDisk || media[0].FreeBytes == 0 || media[0].UUID != "expected" {
		t.Fatalf("unexpected mounted media: %+v (sources %v)", media, sourceDeviceIDs(nas, nil))
	}
	snap, err := m.RunJob(ctx, job.ID)
	if err != nil || !snap.SeparatePhysicalDisk || snap.TargetVolumeUUID != "expected" {
		t.Fatalf("mounted backup: %+v %v", snap, err)
	}
	fresh := NewManager(t.TempDir(), t.TempDir(), nil)
	archives, err := fresh.ListRecoveryArchives(target)
	if err != nil || len(archives) != 1 || !archives[0].HasManifest {
		t.Fatalf("media scan: %v %v", archives, err)
	}
	result, err := fresh.RestoreArchive(ctx, ArchiveRestoreRequest{Folder: target, Name: archives[0].Name})
	if err != nil || !result.ManifestMatched || result.FilesRestored != 1 {
		t.Fatalf("media restore: %v %v", result, err)
	}
	inventory(true, "wrong")
	if err := m.DeleteSnapshot(snap.ID); err == nil {
		t.Fatal("accepted deletion on the wrong volume")
	}
	if _, err := os.Stat(snap.ArchivePath); err != nil {
		t.Fatal(err)
	}
	inventory(true, "expected")
	if err := m.DeleteSnapshot(snap.ID); err != nil {
		t.Fatal(err)
	}
	if err := unix.Unmount(mount, 0); err != nil {
		t.Fatal(err)
	}
	// lsblk still reports the previous mount. The live mount identity must win.
	reject("unmounted directory")
}

func TestDisconnectedUSB(t *testing.T) {
	dir := t.TempDir()
	nas := filepath.Join(dir, "nas")
	if err := os.MkdirAll(filepath.Join(nas, "Documents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nas, "Documents", "file"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := "/mnt/kidea-usb/" + randomID("absent")
	mgr := NewManager(dir, nas, nil)
	job, err := mgr.UpsertJob(BackupJobRequest{
		Name: "USB", TargetPath: missing + "/kidea-backups", RequireExternalDisk: true, TargetVolumeUUID: "expected",
	})
	if err != nil {
		t.Fatal(err)
	}
	mgr = NewManager(dir, nas, nil)
	if !mgr.ListJobs()[0].RequireExternalDisk || mgr.ListJobs()[0].TargetVolumeUUID != "expected" {
		t.Fatal("lost volume binding after restart")
	}
	snap, err := mgr.RunJob(context.Background(), job.ID)
	if err == nil || snap.Status != "failed" || snap.ArchivePath != "" {
		t.Fatalf("unexpected disconnected backup: %+v %v", snap, err)
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("unexpected fallback path: %v", err)
	}
}
