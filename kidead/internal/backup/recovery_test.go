// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"kidead/internal/auth"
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

type mockAppBackupControl struct {
	appDataDir string
	paused     []string
	resumed    []string
}

func (c *mockAppBackupControl) AppDataDir() string {
	return c.appDataDir
}

func (c *mockAppBackupControl) PauseForBackup(ctx context.Context, appID string) (bool, error) {
	c.paused = append(c.paused, appID)
	return true, nil
}

func (c *mockAppBackupControl) ResumeAfterBackup(ctx context.Context, appID string) error {
	c.resumed = append(c.resumed, appID)
	return nil
}

func TestFullServerBackupAndManifestV2(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		name := "plain"
		if encrypted {
			name = "encrypted"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dataDir := t.TempDir()
			nasDir := t.TempDir()
			appDataDir := t.TempDir()

			authMgr, err := auth.Open(dataDir)
			if err != nil {
				t.Fatal(err)
			}
			defer authMgr.Close()
			if err := authMgr.Activate(authMgr.SetupCode(), "admin", "KideaTest!987654"); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(dataDir, "shares.json"), []byte(`[{"id":"docs","name":"Documents"}]`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dataDir, "settings.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			appMetaDir := filepath.Join(dataDir, "apps", "demo-db")
			if err := os.MkdirAll(appMetaDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(appMetaDir, "docker-compose.yml"), []byte("services:\n  demo:\n    image: busybox\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			demoAppData := filepath.Join(appDataDir, "demo-db")
			if err := os.MkdirAll(demoAppData, 0o700); err != nil {
				t.Fatal(err)
			}
			appDBPath := filepath.Join(demoAppData, "app.sqlite")
			appDB, err := sql.Open("sqlite3", appDBPath)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := appDB.Exec("CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (body) VALUES ('hello-kidea');"); err != nil {
				appDB.Close()
				t.Fatal(err)
			}
			appDB.Close()

			docsDir := filepath.Join(nasDir, "Documents")
			if err := os.MkdirAll(docsDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(docsDir, "catatan.txt"), []byte("isi dokumen"), 0o600); err != nil {
				t.Fatal(err)
			}

			mockApps := &mockAppBackupControl{appDataDir: appDataDir}
			original := NewManager(dataDir, nasDir, nil)
			original.SetSystemHooks(SystemBackupHooks{
				ExportAuthDB: authMgr.BackupDB,
				AppControl:   mockApps,
				KideaVersion: "0.4.0-test",
			})

			const password = "uji-full-backup-pass"
			job, err := original.UpsertJob(BackupJobRequest{
				Name:               "Server Penuh",
				SourceFolders:      []string{"/Documents"},
				IncludeSystemState: true,
				IncludeApps:        []string{"demo-db"},
				TargetPath:         "/Backups/Full",
				Encrypted:          encrypted,
				Passphrase:         password,
			})
			if err != nil {
				t.Fatal(err)
			}

			snap, err := original.RunJob(ctx, job.ID)
			if err != nil {
				t.Fatalf("RunJob failed: %v", err)
			}
			if !snap.IncludesSystemState || len(snap.IncludedApps) != 1 || snap.IncludedApps[0] != "demo-db" {
				t.Fatalf("unexpected snapshot metadata: %+v", snap)
			}
			if len(mockApps.paused) != 1 || mockApps.paused[0] != "demo-db" || len(mockApps.resumed) != 1 || mockApps.resumed[0] != "demo-db" {
				t.Fatalf("expected app pause/resume around backup, got paused=%v resumed=%v", mockApps.paused, mockApps.resumed)
			}

			// Verify v2 manifest on disk
			rawManifest, err := os.ReadFile(snap.ArchivePath + manifestSuffix)
			if err != nil {
				t.Fatal(err)
			}
			var meta recoveryManifest
			if err := json.Unmarshal(rawManifest, &meta); err != nil {
				t.Fatal(err)
			}
			if meta.Version != 2 || meta.KideaVersion != "0.4.0-test" || meta.Encrypted != encrypted ||
				meta.Scope == nil || !meta.Scope.SystemState || len(meta.Scope.Apps) != 1 || meta.Scope.Apps[0] != "demo-db" ||
				len(meta.Scope.Folders) != 1 || meta.Scope.Folders[0] != "/Documents" ||
				meta.Scope.AppConsistency["demo-db"] != "stopped" {
				t.Fatalf("unexpected v2 manifest: %+v", meta)
			}

			// Scan & restore on a clean server instance
			fresh := NewManager(t.TempDir(), t.TempDir(), nil)
			dst := filepath.Join(fresh.nasRoot, "Media")
			if err := os.MkdirAll(dst, 0o700); err != nil {
				t.Fatal(err)
			}
			base := filepath.Base(snap.ArchivePath)
			for _, suffix := range []string{"", manifestSuffix} {
				b, err := os.ReadFile(snap.ArchivePath + suffix)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dst, base)+suffix, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			archives, err := fresh.ListRecoveryArchives("/Media")
			if err != nil || len(archives) != 1 || archives[0].Problem != "" ||
				archives[0].ManifestVersion != 2 || archives[0].Scope == nil || !archives[0].Scope.SystemState {
				t.Fatalf("unexpected scan result: %+v %v", archives, err)
			}

			res, err := fresh.RestoreArchive(ctx, ArchiveRestoreRequest{
				Folder:         "/Media",
				Name:           base,
				Passphrase:     password,
				ExpectedSHA256: archives[0].SHA256,
			})
			if err != nil || !res.ManifestMatched {
				t.Fatalf("RestoreArchive failed: %+v %v", res, err)
			}

			restoredRoot := filepath.Join(fresh.nasRoot, res.RestoredPath)
			for _, rel := range []string{
				"Documents/catatan.txt",
				"_kidea_system/state/kidea.db",
				"_kidea_system/state/shares.json",
				"_kidea_system/state/settings.json",
				"_kidea_system/state/apps/demo-db/docker-compose.yml",
				"_kidea_system/appdata/demo-db/app.sqlite",
			} {
				if _, err := os.Stat(filepath.Join(restoredRoot, filepath.FromSlash(rel))); err != nil {
					t.Fatalf("missing restored file %s: %v", rel, err)
				}
			}

			// Verify restored kidea.db opens and preserves the admin account
			restoredAuthDB, err := sql.Open("sqlite3", filepath.Join(restoredRoot, "_kidea_system", "state", "kidea.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer restoredAuthDB.Close()
			var authJSON string
			if err := restoredAuthDB.QueryRow("SELECT state FROM auth_v1 WHERE id=1").Scan(&authJSON); err != nil {
				t.Fatalf("restored kidea.db unreadable: %v", err)
			}
			if !strings.Contains(authJSON, `"admin"`) {
				t.Fatalf("restored kidea.db missing admin user: %s", authJSON)
			}

			// Verify restored app SQLite DB opens and preserves data
			restoredAppDB, err := sql.Open("sqlite3", filepath.Join(restoredRoot, "_kidea_system", "appdata", "demo-db", "app.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer restoredAppDB.Close()
			var body string
			if err := restoredAppDB.QueryRow("SELECT body FROM notes WHERE id=1").Scan(&body); err != nil || body != "hello-kidea" {
				t.Fatalf("restored app.sqlite mismatch: %q %v", body, err)
			}
		})
	}
}

func TestRecoveryManifestV1BackwardCompatibility(t *testing.T) {
	ctx := context.Background()
	original := NewManager(t.TempDir(), t.TempDir(), nil)
	src := filepath.Join(original.nasRoot, "Documents")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "lama.txt"), []byte("arsip v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	job, err := original.UpsertJob(BackupJobRequest{Name: "Arsip Lama", TargetPath: "/Backups/V1"})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := original.RunJob(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Overwrite manifest with legacy v1 schema
	v1Raw, err := json.Marshal(map[string]any{
		"version":   1,
		"fileCount": snap.FileCount,
		"sizeBytes": snap.SizeBytes,
		"sha256":    snap.SHA256,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snap.ArchivePath+manifestSuffix, v1Raw, 0o600); err != nil {
		t.Fatal(err)
	}

	archives, err := original.ListRecoveryArchives("/Backups/V1")
	if err != nil || len(archives) != 1 || archives[0].Problem != "" || archives[0].ManifestVersion != 1 {
		t.Fatalf("expected v1 manifest scan success, got %+v %v", archives, err)
	}
	res, err := original.RestoreArchive(ctx, ArchiveRestoreRequest{
		Folder:         "/Backups/V1",
		Name:           filepath.Base(snap.ArchivePath),
		ExpectedSHA256: archives[0].SHA256,
	})
	if err != nil || !res.ManifestMatched || res.FilesRestored != 1 {
		t.Fatalf("expected v1 manifest restore success, got %+v %v", res, err)
	}
}

func TestParseResticSnapshotsJSON(t *testing.T) {
	raw := []byte(`[
		{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","short_id":"aaaaaaaa","time":"2026-12-20T02:00:00Z","hostname":"nas-lama","paths":["/var/lib/kidea/nas-storage/Documents"],"tags":["kidea-1"]},
		{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","time":"2026-12-21T02:00:00Z","hostname":"nas-lama","paths":["/var/lib/kidea/nas-storage/Media"]},
		{"id":"invalid-id","time":"2026-12-22T02:00:00Z"}
	]`)
	snaps, err := parseResticSnapshotsJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 valid snapshots, got %d: %+v", len(snaps), snaps)
	}
	if snaps[0].ShortID != "bbbbbbbb" || snaps[1].ShortID != "aaaaaaaa" {
		t.Fatalf("expected newest snapshot first with fallback shortId, got %+v", snaps)
	}
	empty, err := parseResticSnapshotsJSON([]byte("null"))
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected empty slice for null JSON, got %+v %v", empty, err)
	}
	if _, err := parseResticSnapshotsJSON([]byte("{broken")); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestFullServerBackupRestoresFleetNotificationsAndRemoteState(t *testing.T) {
	ctx := context.Background()
	srcDataDir := t.TempDir()
	srcNasDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(srcNasDir, "Documents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcNasDir, "Documents", "doc.txt"), []byte("halo"), 0o600); err != nil {
		t.Fatal(err)
	}

	authMgr, err := auth.Open(srcDataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer authMgr.Close()
	if err := authMgr.Activate(authMgr.SetupCode(), "admin", "RahasiaKuat123!"); err != nil {
		t.Fatal(err)
	}

	seedFiles := map[string]string{
		"shares.json":        `[{"id":"sh-nfs","name":"Proyek","path":"/Documents","protocol":"SMB/NFS","access":"Read/Write","enabled":true,"nfsClients":["192.168.1.0/24"]}]`,
		"settings.json":      `{"serverName":"NAS-Asal","simpleMode":true}`,
		"ai_config.json":     `{"provider":"ollama","model":"llama3","ollamaUrl":"http://127.0.0.1:11434"}`,
		"fleet.json":         `{"version":2,"token":"kidea_hub_saved123","heartbeatIntervalSec":20,"offlineAfterSec":60,"records":[]}`,
		"notifications.json": `{"config":{"enabled":true,"cooldownMinutes":15,"rules":{"diskThresholdPct":88,"cpuTempThresholdC":78,"alertDiskFull":true,"alertCpuTemp":true,"alertSmartFail":true,"alertBackupFail":true,"alertFleetOffline":true},"ntfy":{"enabled":true,"serverUrl":"https://ntfy.sh","topic":"kidea-asal"}}}`,
		"remote.json":        `{"publicUrl":"https://nas.contoh.id","preferredMethod":"tailscale","proxyEnabled":true}`,
	}
	for name, content := range seedFiles {
		if err := os.WriteFile(filepath.Join(srcDataDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	original := NewManager(srcDataDir, srcNasDir, nil)
	original.SetSystemHooks(SystemBackupHooks{
		ExportAuthDB: authMgr.BackupDB,
		KideaVersion: "0.6.0-test",
	})
	job, err := original.UpsertJob(BackupJobRequest{
		Name:               "Server Lengkap",
		SourceFolders:      []string{"/Documents"},
		IncludeSystemState: true,
		TargetPath:         "/Backups/Full",
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := original.RunJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("RunJob failed: %v", err)
	}

	// Copy archive + manifest onto a completely clean replacement server.
	dstDataDir := t.TempDir()
	dstNasDir := t.TempDir()
	dstAuth, err := auth.Open(dstDataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dstAuth.Close()

	mediaDir := filepath.Join(dstNasDir, "USBBackup")
	if err := os.MkdirAll(mediaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(snap.ArchivePath)
	for _, suffix := range []string{"", manifestSuffix} {
		b, err := os.ReadFile(snap.ArchivePath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mediaDir, base)+suffix, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	extraReloaded := false
	nfsSynced := false
	fresh := NewManager(dstDataDir, dstNasDir, nil)
	fresh.SetSystemHooks(SystemBackupHooks{
		RestoreAuthDB: dstAuth.RestoreDB,
		ReloadExtraState: func() error {
			extraReloaded = true
			return nil
		},
		SyncNFS: func(ctx context.Context) (bool, string) {
			nfsSynced = true
			return true, ""
		},
	})

	archives, err := fresh.ListRecoveryArchives("/USBBackup")
	if err != nil || len(archives) != 1 {
		t.Fatalf("ListRecoveryArchives: %+v %v", archives, err)
	}
	res, err := fresh.RestoreArchive(ctx, ArchiveRestoreRequest{
		Folder:         "/USBBackup",
		Name:           base,
		ExpectedSHA256: archives[0].SHA256,
		ApplySystem:    true,
	})
	if err != nil {
		t.Fatalf("RestoreArchive ApplySystem failed: %v", err)
	}
	if !res.AppliedSystemState || !extraReloaded || !nfsSynced || !res.NFSSynced {
		t.Fatalf("expected extra state reload and NFS sync: res=%+v extraReloaded=%v nfsSynced=%v", res, extraReloaded, nfsSynced)
	}

	for name, want := range seedFiles {
		got, err := os.ReadFile(filepath.Join(dstDataDir, name))
		if err != nil {
			t.Fatalf("missing restored %s: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("restored %s mismatch:\ngot:  %s\nwant: %s", name, string(got), want)
		}
	}
}
