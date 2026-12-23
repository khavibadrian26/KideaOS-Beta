// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"kidead/internal/backup"
	"os"
	"path/filepath"
	"testing"
)

// Bring only the archive and its manifest to the active daemon, without the
// backup history or job credentials of the original server.
func testRecoveryAPI(t *testing.T, dataDir string, call func(string, any, int) []byte) {
	t.Helper()
	const folder = "/Backups/Arsip-Harian"
	const password = "test-password-recovery"
	nas := filepath.Join(dataDir, "nas-storage")
	old := t.TempDir()
	src := filepath.Join(old, "nas", "Documents")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "lama.txt"), []byte("arsip lama"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := backup.NewManager(old, filepath.Join(old, "nas"), nil)
	job, err := mgr.UpsertJob(backup.BackupJobRequest{
		Name: "Pemulihan", TargetPath: folder, Encrypted: true, Passphrase: password,
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := mgr.RunJob(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Dir(snap.ArchivePath), filepath.Join(nas, folder)); err != nil {
		t.Fatal(err)
	}
	call("/api/backups/recovery/media", nil, 200)
	var items []backup.RecoveryArchive
	raw := call("/api/backups/recovery/scan?folder="+folder, nil, 200)
	if err := json.Unmarshal(raw, &items); err != nil || len(items) != 1 || !items[0].HasManifest || !items[0].Encrypted {
		t.Fatalf("scan: %s", raw)
	}
	if items[0].SHA256 != snap.SHA256 {
		t.Fatal("scan returned different checksum")
	}
	req := backup.ArchiveRestoreRequest{Folder: folder, Name: items[0].Name, Passphrase: password, ExpectedSHA256: items[0].SHA256}
	var result backup.ArchiveRestoreResult
	raw = call("/api/backups/recovery/restore", req, 200)
	if err := json.Unmarshal(raw, &result); err != nil || result.FilesRestored != 1 || !result.ManifestMatched {
		t.Fatalf("restore: %s", raw)
	}
	body, err := os.ReadFile(filepath.Join(nas, result.RestoredPath, "Documents", "lama.txt"))
	if err != nil || string(body) != "arsip lama" {
		t.Fatalf("restored file: %q, %v", body, err)
	}
	t.Log("HTTPS recovery: encrypted archive from another server, manifest and contents matched")
}
