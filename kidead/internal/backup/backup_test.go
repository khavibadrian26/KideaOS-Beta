// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeEncryptedBackupRetentionAndVerifiedRestore(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	nasRoot := filepath.Join(tmp, "nas-storage")
	docsDir := filepath.Join(nasRoot, "Documents")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origFile := filepath.Join(docsDir, "laporan-penting.txt")
	origBody := "Data penting KideaOS Tahap 2 - wajib pulih utuh!"
	if err := os.WriteFile(origFile, []byte(origBody), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(dataDir, nasRoot, nil)
	ctx := context.Background()

	job, err := mgr.UpsertJob(BackupJobRequest{
		Name:          "Dokumen Harian",
		SourceFolders: []string{"/Documents"},
		TargetPath:    "/Backups/Arsip-Uji",
		Engine:        "native",
		Schedule:      "daily",
		Hour:          2,
		KeepLast:      2,
		Encrypted:     true,
		Passphrase:    "SandiKuatBackup123!",
		Enabled:       true,
	})
	if err != nil {
		t.Fatalf("UpsertJob failed: %v", err)
	}
	if !job.HasPassphrase {
		t.Fatalf("expected HasPassphrase=true")
	}

	// Verify public Status JSON never leaks raw passphrase while HasPassphrase stays true
	rawStatus, _ := json.Marshal(mgr.Status(ctx))
	if strings.Contains(string(rawStatus), "SandiKuatBackup123!") {
		t.Fatalf("raw passphrase leaked in public Status JSON: %s", string(rawStatus))
	}

	// Run 3 backups with KeepLast=2 to verify retention pruning
	var snaps []BackupSnapshot
	for i := 0; i < 3; i++ {
		s, err := mgr.RunJob(ctx, job.ID)
		if err != nil {
			t.Fatalf("RunJob %d failed: %v", i, err)
		}
		if s.FileCount != 1 || s.SHA256 == "" || !s.Encrypted || !strings.HasSuffix(s.ArchivePath, ".kidea.enc") {
			t.Fatalf("unexpected snapshot metadata: %+v", s)
		}
		snaps = append(snaps, s)
		time.Sleep(1100 * time.Millisecond) // distinct 1-sec archive filename stamp
	}

	st := mgr.Status(ctx)
	listedSnaps := st["snapshots"].([]BackupSnapshot)
	if len(listedSnaps) != 2 {
		t.Fatalf("expected retention pruning to keep 2 snapshots, got %d", len(listedSnaps))
	}
	// Oldest archive file must be deleted from disk
	if _, err := os.Stat(snaps[0].ArchivePath); !os.IsNotExist(err) {
		t.Fatalf("expected oldest pruned archive to be deleted from disk")
	}

	latestSnap := listedSnaps[0]

	// Wrong passphrase must fail cleanly
	if _, err := mgr.RestoreSnapshot(ctx, latestSnap.ID, "SandiSalah!", false); err == nil {
		t.Fatalf("expected restore with wrong passphrase to fail")
	}

	// Restore with valid passphrase to alternative folder
	res, err := mgr.RestoreSnapshot(ctx, latestSnap.ID, "", false)
	if err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	if res.FilesRestored != 1 || !strings.HasPrefix(res.RestoredPath, "/Backups/Pulih-") {
		t.Fatalf("unexpected restore result: %+v", res)
	}
	restoredFile := filepath.Join(nasRoot, filepath.FromSlash(strings.TrimPrefix(res.RestoredPath, "/")), "Documents", "laporan-penting.txt")
	gotBytes, err := os.ReadFile(restoredFile)
	if err != nil || string(gotBytes) != origBody {
		t.Fatalf("restored content mismatch: got=%q err=%v", string(gotBytes), err)
	}

	// Tampered archive must fail SHA-256 verification before decryption
	f, err := os.OpenFile(latestSnap.ArchivePath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte{0xde, 0xad})
	_ = f.Close()
	if _, err := mgr.RestoreSnapshot(ctx, latestSnap.ID, "", false); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 integrity failure on tampered archive, got: %v", err)
	}
}

func TestExtractTarGzSafely_RejectsZipSlip(t *testing.T) {
	tmp := t.TempDir()
	badTar := filepath.Join(tmp, "evil.tar.gz")

	out, err := os.Create(badTar)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(out)
	tw := tar.NewWriter(gw)
	payload := []byte("pwn")
	_ = tw.WriteHeader(&tar.Header{
		Name:     "../../outside.txt",
		Mode:     0o644,
		Size:     int64(len(payload)),
		Typeflag: tar.TypeReg,
	})
	_, _ = tw.Write(payload)
	_ = tw.Close()
	_ = gw.Close()
	_ = out.Close()

	if _, _, err := extractTarGzSafely(badTar, filepath.Join(tmp, "restore"), false); err == nil {
		t.Fatalf("expected zip-slip tar path to be rejected")
	}
}

func TestIsJobDue(t *testing.T) {
	mon := time.Date(2026, 12, 21, 2, 15, 0, 0, time.Local) // Monday, Weekday=1
	daily := BackupJob{Enabled: true, Schedule: "daily", Hour: 2}
	if !isJobDue(daily, mon) {
		t.Fatalf("expected daily job at hour 2 to be due")
	}
	daily.LastRunAt = mon.Format(time.RFC3339)
	if isJobDue(daily, mon.Add(10*time.Minute)) {
		t.Fatalf("expected already-run daily job not to repeat in same hour slot")
	}
	weekly := BackupJob{Enabled: true, Schedule: "weekly", DayOfWeek: 1, Hour: 2}
	if !isJobDue(weekly, mon) {
		t.Fatalf("expected weekly job on Monday hour 2 to be due")
	}
	weekly.DayOfWeek = 3
	if isJobDue(weekly, mon) {
		t.Fatalf("expected weekly job on Wednesday not to trigger on Monday")
	}
}
