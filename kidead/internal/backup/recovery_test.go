// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"kidead/internal/storage"
	"kidead/internal/system"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreStagingHiddenFromNAS(t *testing.T) {
	dir := t.TempDir()
	nas := storage.NewManager(dir)
	m := NewManager(dir, nas.RootDir(), nil)
	stage, err := m.newRestoreStage()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "file"), []byte("pending"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, items, err := nas.ListDir("/Backups")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Name == filepath.Base(stage) {
			t.Fatal("unfinished restore visible in NAS")
		}
	}
	if _, err := nas.ReadFile("/Backups/" + filepath.Base(stage) + "/file"); err == nil {
		t.Fatal("unfinished restore readable from NAS")
	}
	path, err := publishRestore(stage)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := nas.ReadFile(path + "/file"); err != nil || data != "pending" {
		t.Fatalf("published file unreadable: %q %v", data, err)
	}
}

func TestExternalDiskPolicy(t *testing.T) {
	const mount = "/mnt/kidea-usb/Arsip"
	index := indexDisks([]system.Drive{
		{BlockDevice: system.BlockDevice{ID: "8:0", Children: []system.BlockDevice{
			{ID: "8:1"}, {ID: "8:2"}, {ID: "253:0"},
		}}},
		{BlockDevice: system.BlockDevice{ID: "8:16", Children: []system.BlockDevice{
			{ID: "8:17", Mounts: []string{mount}}, {ID: "253:0"},
		}}},
	})
	if index.separate("8:2", []string{"8:1"}) || index.separate("8:17", []string{"8:1", "253:0"}) ||
		index.separate("8:17", []string{"unknown"}) || !index.separate("8:17", []string{"8:1", "8:2"}) {
		t.Fatal("incorrect physical disk separation")
	}
	if index.targetMount(mount+"/kidea-backups") != mount || index.targetMount(mount+"-other/archive") != "" {
		t.Fatal("target did not use an exact mount boundary")
	}
	media := BackupMedia{UUID: "A", SeparateDisk: true}
	job := BackupJob{RequireExternalDisk: true, TargetVolumeUUID: "B"}
	if media.validate(job) == nil {
		t.Fatal("accepted a different volume")
	}
	job.TargetVolumeUUID = "A"
	if err := media.validate(job); err != nil {
		t.Fatal(err)
	}
	media.SeparateDisk = false
	if media.validate(job) == nil {
		t.Fatal("accepted same physical disk")
	}
}

func TestRecoveryOnFreshServer(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		name := "plain"
		if encrypted {
			name = "encrypted"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			original := NewManager(t.TempDir(), t.TempDir(), nil)
			fresh := NewManager(t.TempDir(), t.TempDir(), nil)
			src := filepath.Join(original.nasRoot, "Documents")
			if err := os.Mkdir(src, 0o700); err != nil {
				t.Fatal(err)
			}
			payload := make([]byte, 4*encChunkSize+19)
			if _, err := rand.Read(payload); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "foto.bin"), payload, 0o600); err != nil {
				t.Fatal(err)
			}
			const password = "uji-pemulihan-lokal"
			job, err := original.UpsertJob(BackupJobRequest{
				Name: "Foto", TargetPath: "/Backups/Lama", Encrypted: encrypted, Passphrase: password,
			})
			if err != nil {
				t.Fatal(err)
			}
			// Native backups and archive imports must work without a second temporary archive.
			original.tmpDir = filepath.Join(original.nasRoot, "unavailable")
			fresh.tmpDir = filepath.Join(fresh.nasRoot, "unavailable")
			snap, err := original.RunJob(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, sample := range []bool{true, false} {
				result, err := original.RestoreSnapshot(ctx, snap.ID, "", sample)
				if err != nil || result.FilesRestored != 1 {
					t.Fatalf("restore without temporary archive (sample=%t): %+v %v", sample, result, err)
				}
			}
			base := filepath.Base(snap.ArchivePath)
			dst := filepath.Join(fresh.nasRoot, "Arsip")
			if err := os.Mkdir(dst, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, suffix := range []string{"", manifestSuffix} {
				data, err := os.ReadFile(snap.ArchivePath + suffix)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(data, []byte(password)) {
					t.Fatal("passphrase found on recovery media")
				}
				if err := os.WriteFile(filepath.Join(dst, base)+suffix, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := fresh.RestoreSnapshot(ctx, snap.ID, password, false); err == nil {
				t.Fatal("fresh server should not have the old snapshot index")
			}
			archives, err := fresh.ListRecoveryArchives("/Arsip")
			if err != nil || len(archives) != 1 || !archives[0].HasManifest || archives[0].Problem != "" ||
				archives[0].FileCount != 1 || archives[0].Encrypted != encrypted || archives[0].SizeBytes != snap.SizeBytes ||
				archives[0].SHA256 != snap.SHA256 {
				t.Fatalf("scan: %+v %v", archives, err)
			}
			req := ArchiveRestoreRequest{Folder: "/Arsip", Name: base, Passphrase: password, ExpectedSHA256: archives[0].SHA256}
			stale := req
			stale.ExpectedSHA256 = strings.Repeat("0", 64)
			if _, err := fresh.RestoreArchive(ctx, stale); err == nil {
				t.Fatal("accepted different archive after scan")
			}
			if encrypted {
				wrong := req
				wrong.Passphrase = "salah"
				if _, err := fresh.RestoreArchive(ctx, wrong); err == nil {
					t.Fatal("accepted incorrect password")
				}
			}
			result, err := fresh.RestoreArchive(ctx, req)
			if err != nil || result.FilesRestored != 1 || !result.ManifestMatched {
				t.Fatalf("restore: %+v %v", result, err)
			}
			restored := filepath.Join(fresh.nasRoot, result.RestoredPath, "Documents", "foto.bin")
			got, err := os.ReadFile(restored)
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("restored data differs: %v", err)
			}
			manifest := filepath.Join(dst, base) + manifestSuffix
			req.ExpectedSHA256 = ""
			bad, err := json.Marshal(recoveryManifest{Version: 1, FileCount: 1, SizeBytes: snap.SizeBytes, SHA256: strings.Repeat("0", 64)})
			if err != nil {
				t.Fatal(err)
			}
			for _, corrupt := range [][]byte{bad, []byte("{")} {
				if err := os.WriteFile(manifest, corrupt, 0o600); err != nil {
					t.Fatal(err)
				}
				req.AllowLegacy = true
				if _, err := fresh.RestoreArchive(ctx, req); err == nil {
					t.Fatal("damaged manifest accepted in legacy mode")
				}
			}
			if err := os.Remove(manifest); err != nil {
				t.Fatal(err)
			}
			req.AllowLegacy = false
			if _, err := fresh.RestoreArchive(ctx, req); err == nil {
				t.Fatal("missing manifest should require confirmation")
			}
			req.AllowLegacy = true
			legacy, err := fresh.RestoreArchive(ctx, req)
			if err != nil || legacy.ManifestMatched || legacy.RestoredPath == result.RestoredPath {
				t.Fatalf("legacy restore: %+v %v", legacy, err)
			}
			cancelled, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := fresh.RestoreArchive(cancelled, req); err == nil {
				t.Fatal("cancelled restore succeeded")
			}
			if err := os.Truncate(filepath.Join(dst, base), snap.SizeBytes-1); err != nil {
				t.Fatal(err)
			}
			if _, err := fresh.RestoreArchive(ctx, req); err == nil {
				t.Fatal("incomplete legacy archive accepted")
			}
			entries, err := os.ReadDir(filepath.Join(fresh.nasRoot, "Backups"))
			if err != nil || len(entries) != 2 {
				t.Fatalf("unexpected files after failed restores: %v, %v", entries, err)
			}
			if err := original.DeleteSnapshot(snap.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(snap.ArchivePath + manifestSuffix); !os.IsNotExist(err) {
				t.Fatal("manifest retained after deletion")
			}
		})
	}
}
