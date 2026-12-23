// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"kidead/internal/apps"
	"kidead/internal/auth"
	"kidead/internal/backup"
	"kidead/internal/settings"
	"kidead/internal/storage"
	"net/http"
	"net/http/httptest"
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

type staticAppControl struct {
	appDataDir string
}

func (s staticAppControl) AppDataDir() string                                      { return s.appDataDir }
func (s staticAppControl) PauseForBackup(context.Context, string) (bool, error)    { return false, nil }
func (s staticAppControl) ResumeAfterBackup(context.Context, string) error         { return nil }

func TestCleanMachinePreSetupFullRecovery(t *testing.T) {
	ctx := context.Background()
	const password = "server-backup-secret-123"
	const ownerPass = "KideaOwner!987654"

	// --- Server A: create encrypted full-server backup ---
	dataA := t.TempDir()
	appDataA := t.TempDir()
	authA, err := auth.Open(dataA)
	if err != nil {
		t.Fatal(err)
	}
	defer authA.Close()
	if err := authA.Activate(authA.SetupCode(), "pemilik", ownerPass); err != nil {
		t.Fatal(err)
	}
	nasA := storage.NewManager(dataA)
	nasA.AddShareWithUsers("Dokumen", "/Documents", "SMB", "Read/Write", "Folder keluarga", []string{"pemilik"})
	setA := settings.NewManager(dataA)
	setA.Update(settings.ServerSettings{ServerName: "NAS Keluarga", Theme: "dark"})

	docsA := filepath.Join(nasA.RootDir(), "Documents")
	if err := os.MkdirAll(docsA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsA, "kontrak.txt"), []byte("data penting"), 0o600); err != nil {
		t.Fatal(err)
	}

	appsDirA := filepath.Join(dataA, "apps")
	if err := os.MkdirAll(filepath.Join(appsDirA, "demo-db"), 0o700); err != nil {
		t.Fatal(err)
	}
	stateJSON, _ := json.Marshal([]apps.AppItem{{ID: "demo-db", Name: "Demo DB", Installed: true, Status: "stopped"}})
	if err := os.WriteFile(filepath.Join(appsDirA, "apps_state.json"), stateJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appsDirA, "demo-db", "docker-compose.yml"), []byte("services:\n  db:\n    image: busybox\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	demoDataA := filepath.Join(appDataA, "demo-db")
	if err := os.MkdirAll(demoDataA, 0o700); err != nil {
		t.Fatal(err)
	}
	dbA, err := sql.Open("sqlite3", filepath.Join(demoDataA, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbA.Exec("CREATE TABLE items (id INTEGER PRIMARY KEY, val TEXT); INSERT INTO items (val) VALUES ('pulih-utuh');"); err != nil {
		dbA.Close()
		t.Fatal(err)
	}
	dbA.Close()

	mgrA := backup.NewManager(dataA, nasA.RootDir(), nil)
	mgrA.SetSystemHooks(backup.SystemBackupHooks{
		ExportAuthDB: authA.BackupDB,
		AppControl:   staticAppControl{appDataDir: appDataA},
		KideaVersion: "0.4.0-test",
	})
	job, err := mgrA.UpsertJob(backup.BackupJobRequest{
		Name:               "Full",
		SourceFolders:      []string{"/Documents"},
		IncludeSystemState: true,
		IncludeApps:        []string{"demo-db"},
		TargetPath:         "/Backups/Full",
		Encrypted:          true,
		Passphrase:         password,
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := mgrA.RunJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("Server A RunJob failed: %v", err)
	}

	// --- Server B: clean unactivated machine ---
	dataB := t.TempDir()
	appDataB := t.TempDir()
	t.Setenv("KIDEA_APPDATA_DIR", appDataB)
	authB, err := auth.Open(dataB)
	if err != nil {
		t.Fatal(err)
	}
	defer authB.Close()
	setupCode := authB.SetupCode()
	if setupCode == "" {
		t.Fatal("expected clean Server B to have an activation code")
	}
	if err := os.WriteFile(filepath.Join(dataB, "activation-code"), []byte(setupCode+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nasB := storage.NewManager(dataB)
	setB := settings.NewManager(dataB)
	appStoreB := apps.NewStore(dataB, false, nil)
	mgrB := backup.NewManager(dataB, nasB.RootDir(), nil)
	mgrB.SetSystemHooks(backup.SystemBackupHooks{
		ExportAuthDB:    authB.BackupDB,
		RestoreAuthDB:   authB.RestoreDB,
		ReloadShares:    nasB.ReloadShares,
		ReloadSettings:  setB.Reload,
		ReloadStartApps: appStoreB.ReloadAndStartRestored,
		AppControl:      staticAppControl{appDataDir: appDataB},
		SyncSMB: func(context.Context) (bool, []string, string) {
			return false, []string{"pemilik"}, "Samba belum aktif dalam pengujian."
		},
		KideaVersion: "0.4.0-test",
	})

	// Copy only the archive + manifest to Server B's /Backups/Full (no backups/state.json).
	dstFolder := filepath.Join(nasB.RootDir(), "Backups", "Full")
	if err := os.MkdirAll(dstFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(snap.ArchivePath)
	for _, suffix := range []string{"", ".recovery.json"} {
		raw, err := os.ReadFile(snap.ArchivePath + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dstFolder, base)+suffix, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/backups/recovery/scan", requireAdminOrSetupCode(authB, newRecoveryScanHandler(mgrB)))
	mux.HandleFunc("POST /api/backups/recovery/restore", requireAdminOrSetupCode(authB, newRecoveryRestoreHandler(mgrB)))

	doReq := func(method, path, codeHeader string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		if codeHeader != "" {
			req.Header.Set("X-Kidea-Activation-Code", codeHeader)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Unauthenticated and wrong setup code must be rejected (401).
	if rec := doReq(http.MethodGet, "/api/backups/recovery/scan?folder=/Backups/Full", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without code, got %d", rec.Code)
	}
	if rec := doReq(http.MethodGet, "/api/backups/recovery/scan?folder=/Backups/Full", "wrong-code", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong code, got %d", rec.Code)
	}

	// Valid activation code scans archive metadata.
	scanRec := doReq(http.MethodGet, "/api/backups/recovery/scan?folder=/Backups/Full", setupCode, nil)
	if scanRec.Code != http.StatusOK {
		t.Fatalf("expected 200 scan with setup code, got %d: %s", scanRec.Code, scanRec.Body.String())
	}
	var scanned []backup.RecoveryArchive
	if err := json.Unmarshal(scanRec.Body.Bytes(), &scanned); err != nil || len(scanned) != 1 || scanned[0].ManifestVersion != 2 {
		t.Fatalf("unexpected scan response: %s", scanRec.Body.String())
	}

	// Valid activation code performs full system restore.
	restoreRec := doReq(http.MethodPost, "/api/backups/recovery/restore", setupCode, backup.ArchiveRestoreRequest{
		Folder:         "/Backups/Full",
		Name:           scanned[0].Name,
		Passphrase:     password,
		ExpectedSHA256: scanned[0].SHA256,
		ApplySystem:    true,
	})
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("expected 200 restore, got %d: %s", restoreRec.Code, restoreRec.Body.String())
	}
	var res backup.ArchiveRestoreResult
	if err := json.Unmarshal(restoreRec.Body.Bytes(), &res); err != nil || !res.AppliedSystemState || len(res.RestoredApps) != 1 || res.RestoredApps[0] != "demo-db" {
		t.Fatalf("unexpected restore result: %s", restoreRec.Body.String())
	}

	// Old activation code must now be invalid (401).
	if authB.SetupCode() != "" {
		t.Fatal("expected SetupCode to be cleared after full restore")
	}
	if rec := doReq(http.MethodGet, "/api/backups/recovery/scan?folder=/Backups/Full", setupCode, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old setup code rejected (401) after restore, got %d", rec.Code)
	}

	// Verify restored auth login, shares, settings, NAS files, apps_state, and app SQLite data.
	if _, user, err := authB.Login("pemilik", ownerPass); err != nil || user.Role != "admin" {
		t.Fatalf("expected login with restored owner credentials: %+v %v", user, err)
	}
	foundShare := false
	for _, sh := range nasB.GetShares() {
		if sh.Name == "Dokumen" {
			foundShare = true
			break
		}
	}
	if !foundShare {
		t.Fatalf("expected restored share 'Dokumen', got %+v", nasB.GetShares())
	}
	if got := setB.Get().ServerName; got != "NAS Keluarga" {
		t.Fatalf("expected restored serverName 'NAS Keluarga', got %q", got)
	}
	if data, err := os.ReadFile(filepath.Join(nasB.RootDir(), "Documents", "kontrak.txt")); err != nil || string(data) != "data penting" {
		t.Fatalf("expected restored NAS file intact: %q %v", string(data), err)
	}
	foundApp := false
	for _, item := range appStoreB.List() {
		if item.ID == "demo-db" && item.Installed {
			foundApp = true
			break
		}
	}
	if !foundApp {
		t.Fatal("expected demo-db to appear installed in appStoreB after reload")
	}
	dbB, err := sql.Open("sqlite3", filepath.Join(appDataB, "demo-db", "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer dbB.Close()
	var val string
	if err := dbB.QueryRow("SELECT val FROM items WHERE id=1").Scan(&val); err != nil || val != "pulih-utuh" {
		t.Fatalf("expected restored app DB value 'pulih-utuh', got %q %v", val, err)
	}

	// Ensure staging/system files are never left inside /Backups.
	entries, err := os.ReadDir(filepath.Join(nasB.RootDir(), "Backups"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "_kidea_system" || (len(e.Name()) >= 6 && e.Name()[:6] == "Pulih-") {
			t.Fatalf("unexpected system/published artifact left in /Backups: %s", e.Name())
		}
	}
}
