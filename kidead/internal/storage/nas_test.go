// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafePathTraversal(t *testing.T) {
	tmp := t.TempDir()
	mgr := NewManager(tmp)

	if _, _, err := mgr.safePath("/"); err != nil {
		t.Fatalf("expected root path to succeed: %v", err)
	}
	if _, _, err := mgr.safePath("/Documents/test.txt"); err != nil {
		t.Fatalf("expected valid path to succeed: %v", err)
	}

	sibling := filepath.Join(tmp, "nas-storage-evil")
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	full, _, err := mgr.safePath("/../nas-storage-evil/secret.txt")
	if err == nil {
		absRoot, _ := filepath.Abs(mgr.RootDir())
		if full == sibling || len(full) >= len(sibling) && full[:len(sibling)] == sibling {
			t.Fatalf("path traversal escaped into sibling directory: %s (root=%s)", full, absRoot)
		}
	}
}

func TestNASFileAndShareCRUD(t *testing.T) {
	tmp := t.TempDir()
	mgr := NewManager(tmp)

	if err := mgr.CreateFolder("/Projects"); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := mgr.WriteFile("/Projects/note.txt", "hello kidea"); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	content, err := mgr.ReadFile("/Projects/note.txt")
	if err != nil || content != "hello kidea" {
		t.Fatalf("read mismatch: %q, err=%v", content, err)
	}

	s := mgr.AddShare("Team", "/Team", "SMB", "Read/Write", "Team Share")
	if s.Name != "Team" {
		t.Fatalf("unexpected share name: %s", s.Name)
	}

	mgr2 := NewManager(tmp)
	found := false
	for _, sh := range mgr2.GetShares() {
		if sh.ID == s.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected added share to persist across Manager instances")
	}

	if err := mgr2.DeleteShare(s.ID); err != nil {
		t.Fatalf("delete share failed: %v", err)
	}
	if err := mgr2.DeletePath("/Projects"); err != nil {
		t.Fatalf("delete folder failed: %v", err)
	}
}
