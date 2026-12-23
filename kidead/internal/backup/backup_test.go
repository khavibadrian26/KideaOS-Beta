// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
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

func TestBackupRejectsMissingOrEmptySource(t *testing.T) {
	for _, makeSource := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "empty"}[makeSource], func(t *testing.T) {
			data := t.TempDir()
			nas := filepath.Join(data, "nas")
			if makeSource {
				if err := os.MkdirAll(filepath.Join(nas, "Documents"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			mgr := NewManager(data, nas, nil)
			job, err := mgr.UpsertJob(BackupJobRequest{Name: "Documents", TargetPath: "/Backups/Archive"})
			if err != nil {
				t.Fatal(err)
			}
			snap, err := mgr.RunJob(context.Background(), job.ID)
			if err == nil || snap.Status != "failed" || snap.ArchivePath != "" {
				t.Fatalf("expected a failed backup with no archive, got %+v, %v", snap, err)
			}
			if _, err := mgr.RestoreSnapshot(context.Background(), snap.ID, "", true); err == nil {
				t.Fatal("a failed backup must not receive a verified restore")
			}
		})
	}
}

func TestBackupReloadMakesInterruptedJobRetryableAndClearsLegacyVerification(t *testing.T) {
	data := t.TempDir()
	nas := filepath.Join(data, "nas")
	source := filepath.Join(nas, "Documents")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "note.txt"), []byte("backup after restart"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(data, nas, nil)
	job, err := mgr.UpsertJob(BackupJobRequest{Name: "Documents", TargetPath: "/Backups/Archive"})
	if err != nil {
		t.Fatal(err)
	}
	saved := mgr.jobs[job.ID]
	saved.LastStatus = "running"
	mgr.jobs[job.ID] = saved
	for _, engine := range []string{"native", "restic", "rclone"} {
		mgr.snapshots = append(mgr.snapshots, BackupSnapshot{
			ID: engine + "-legacy", Engine: engine, Status: "completed", VerifiedRestoreAt: "2026-12-17T01:00:00Z",
		})
	}
	if err := mgr.saveLocked(); err != nil {
		t.Fatal(err)
	}
	mgr = NewManager(data, nas, nil)
	ctx := context.Background()
	if last := mgr.ListJobs()[0]; last.LastStatus != "error" || last.LastError == "" {
		t.Fatalf("stale running job was not reset: %+v", last)
	}
	for _, snap := range mgr.Status(ctx)["snapshots"].([]BackupSnapshot) {
		if snap.VerifiedRestoreAt != "" || snap.RestoreBlockedReason == "" {
			t.Fatalf("old verification was accepted: %+v", snap)
		}
		if _, err := mgr.RestoreSnapshot(ctx, snap.ID, "", false); err == nil {
			t.Fatalf("unidentified snapshot version accepted: %+v", snap)
		}
	}
	if snap, err := mgr.RunJob(ctx, job.ID); err != nil || snap.FileCount != 1 {
		t.Fatalf("retry after restart failed: %+v %v", snap, err)
	}
}

func TestExternalBackupRestoresTheSelectedVersion(t *testing.T) {
	for _, engine := range []string{"restic", "rclone"} {
		t.Run(engine, func(t *testing.T) {
			if _, err := exec.LookPath(engine); err != nil {
				t.Skipf("%s is not on PATH", engine)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			data := t.TempDir()
			nas := filepath.Join(data, "nas")
			source := filepath.Join(nas, "Documents")
			if err := os.MkdirAll(source, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(data, "external-storage")
			if engine == "rclone" {
				config := filepath.Join(data, "rclone.conf")
				if err := os.WriteFile(config, []byte("[kideaaudit]\ntype = local\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RCLONE_CONFIG", config)
				target = "kideaaudit:" + filepath.ToSlash(target)
			}

			mgr := NewManager(data, nas, nil)
			job, err := mgr.UpsertJob(BackupJobRequest{
				Name: "Versioned", TargetPath: target, Engine: engine, KeepLast: 2,
				Encrypted: true, Passphrase: "test-backup-password",
			})
			if err != nil {
				t.Fatal(err)
			}
			var snaps []BackupSnapshot
			for _, body := range []string{"versi lama", "versi baru"} {
				if err := os.WriteFile(filepath.Join(source, "note.txt"), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				snap, err := mgr.RunJob(ctx, job.ID)
				if err != nil || snap.FileCount != 1 {
					t.Fatalf("backup %q failed: %+v, %v", body, snap, err)
				}
				snaps = append(snaps, snap)
			}
			mgr = NewManager(data, nas, nil)
			for i, body := range []string{"versi lama", "versi baru"} {
				result, err := mgr.RestoreSnapshot(ctx, snaps[i].ID, "", false)
				if err != nil || result.FilesRestored != 1 {
					t.Fatalf("restore %q failed: %+v, %v", body, result, err)
				}
				root := filepath.Join(nas, filepath.FromSlash(strings.TrimPrefix(result.RestoredPath, "/")))
				var got []byte
				if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
					if err == nil && entry.Name() == "note.txt" {
						got, err = os.ReadFile(path)
					}
					return err
				}); err != nil || string(got) != body {
					t.Fatalf("selected version differs: %q, want %q, error %v", got, body, err)
				}
			}
			if engine == "restic" {
				other, err := mgr.UpsertJob(BackupJobRequest{
					Name: "Unrelated", TargetPath: target, Engine: engine, Passphrase: "test-backup-password",
				})
				if err != nil {
					t.Fatal(err)
				}
				otherSnap, err := mgr.RunJob(ctx, other.ID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := mgr.RunJob(ctx, job.ID); err != nil {
					t.Fatal(err)
				}
				if _, err := mgr.RestoreSnapshot(ctx, otherSnap.ID, "", false); err != nil {
					t.Fatalf("retention affected another job in the same repository: %v", err)
				}
				if _, err := mgr.RestoreSnapshot(ctx, snaps[0].ID, "", false); err == nil {
					t.Fatal("oldest snapshot is still available after retention")
				}
			}
		})
	}
}

func TestArchiveRejectsDuplicateDestinationFile(t *testing.T) {
	tmp := t.TempDir()
	archive := filepath.Join(tmp, "duplicate.tar.gz")
	out, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(out)
	tw := tar.NewWriter(gw)
	for i := 0; i < 2; i++ {
		if err := tw.WriteHeader(&tar.Header{Name: "same.txt", Typeflag: tar.TypeReg, Mode: 0o644}); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), gw.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := extractTarGzSafely(archive, filepath.Join(tmp, "restore"), false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate entry did not fail with file already exists: %v", err)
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
