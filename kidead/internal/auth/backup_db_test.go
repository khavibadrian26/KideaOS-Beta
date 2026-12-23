// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupDBExportsConsistentSnapshot(t *testing.T) {
	dir := t.TempDir()
	mgr, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	code := mgr.SetupCode()
	if code == "" {
		t.Fatal("expected activation code on clean DB")
	}
	if err := mgr.Activate(code, "owner", "KideaTest!987654"); err != nil {
		t.Fatalf("activate owner failed: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "kidea-snapshot.db")
	if err := mgr.BackupDB(context.Background(), dest); err != nil {
		t.Fatalf("BackupDB failed: %v", err)
	}
	if err := mgr.BackupDB(context.Background(), dest); err == nil {
		t.Fatal("BackupDB should refuse overwriting an existing file")
	}

	snapDB, err := sql.Open("sqlite3", dest)
	if err != nil {
		t.Fatal(err)
	}
	defer snapDB.Close()

	var raw string
	if err := snapDB.QueryRow("SELECT state FROM auth_v1 WHERE id=1").Scan(&raw); err != nil {
		t.Fatalf("failed reading auth_v1 from snapshot: %v", err)
	}
	var st persistedState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("invalid auth_v1 JSON: %v", err)
	}
	if len(st.Users) != 1 || st.Users[0].Username != "owner" || st.Users[0].Role != "admin" {
		t.Fatalf("unexpected users in snapshot: %+v", st.Users)
	}
}

func TestVerifySetupCodeAndRestoreDB(t *testing.T) {
	// Create source DB with an activated admin account.
	srcDir := t.TempDir()
	srcMgr, err := Open(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	defer srcMgr.Close()
	if err := srcMgr.Activate(srcMgr.SetupCode(), "pemilik", "KideaTest!987654"); err != nil {
		t.Fatal(err)
	}
	snapPath := filepath.Join(t.TempDir(), "kidea-restore.db")
	if err := srcMgr.BackupDB(context.Background(), snapPath); err != nil {
		t.Fatal(err)
	}

	// Prepare clean target server with activation-code file.
	dstDir := t.TempDir()
	dstMgr, err := Open(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dstMgr.Close()
	code := dstMgr.SetupCode()
	if !dstMgr.VerifySetupCode(code) || dstMgr.VerifySetupCode("wrong-code") {
		t.Fatal("VerifySetupCode returned unexpected result")
	}
	codeFile := filepath.Join(dstDir, "activation-code")
	if err := os.WriteFile(codeFile, []byte(code+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Corrupt DB must be rejected without damaging the active unactivated DB.
	badPath := filepath.Join(t.TempDir(), "corrupt.db")
	if err := os.WriteFile(badPath, []byte("not-a-sqlite-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dstMgr.RestoreDB(badPath); err == nil {
		t.Fatal("expected RestoreDB to reject corrupt DB")
	}
	if !dstMgr.VerifySetupCode(code) {
		t.Fatal("active DB setup code should remain valid after failed RestoreDB")
	}

	// Valid snapshot restore clears setup code, removes activation-code file, and enables login.
	if err := dstMgr.RestoreDB(snapPath); err != nil {
		t.Fatalf("RestoreDB failed: %v", err)
	}
	if dstMgr.SetupCode() != "" || dstMgr.VerifySetupCode(code) {
		t.Fatal("expected setup code to be cleared after RestoreDB")
	}
	if _, err := os.Stat(codeFile); !os.IsNotExist(err) {
		t.Fatal("expected activation-code file to be removed after RestoreDB")
	}
	if _, user, err := dstMgr.Login("pemilik", "KideaTest!987654"); err != nil || user.Role != "admin" {
		t.Fatalf("expected login with restored owner credentials: %+v %v", user, err)
	}
}
