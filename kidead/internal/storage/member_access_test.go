// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMemberShareAccessAndListing(t *testing.T) {
	m := NewManager(t.TempDir())
	rw := m.AddShareWithUsers("Keluarga", "/Keluarga", "SMB", "Read/Write", "Folder keluarga", []string{"Budi", "admin1"})
	ro := m.AddShareWithUsers("Arsip", "/Arsip", "SMB", "Read-Only", "Arsip baca saja", []string{"budi"})
	dis := m.AddShareWithUsers("Nonaktif", "/Nonaktif", "SMB", "Read/Write", "Share dimatikan", []string{"budi"})
	if _, err := m.ToggleShare(dis.ID); err != nil {
		t.Fatal(err)
	}
	_ = m.AddShareWithUsers("Privat", "/Privat", "SMB", "Read/Write", "Khusus admin", []string{"admin1"})
	// Create a sibling folder whose name starts with the same prefix as /Keluarga.
	if err := os.MkdirAll(filepath.Join(m.RootDir(), "Keluarga-Rahasia"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile("/Keluarga/catatan.txt", "halo"); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile("/Arsip/dokumen.txt", "arsip"); err != nil {
		t.Fatal(err)
	}

	shares := m.AccessibleSharesForUser("budi")
	if len(shares) != 2 || shares[0].ID != rw.ID || shares[1].ID != ro.ID {
		t.Fatalf("unexpected accessible shares for budi: %+v", shares)
	}

	// Root listing shows only assigned enabled shares and is read-only.
	norm, items, readOnly, err := m.ListDirForUser("budi", "/")
	if err != nil || norm != "/" || !readOnly {
		t.Fatalf("unexpected root listing meta: norm=%q ro=%v err=%v", norm, readOnly, err)
	}
	if len(items) != 2 || items[0].Name != "Arsip" || items[1].Name != "Keluarga" {
		t.Fatalf("unexpected root listing items: %+v", items)
	}

	// Subdirectory listings reflect per-share access mode.
	if _, _, roRW, err := m.ListDirForUser("budi", "/Keluarga"); err != nil || roRW {
		t.Fatalf("expected /Keluarga writable, ro=%v err=%v", roRW, err)
	}
	if _, _, roRO, err := m.ListDirForUser("budi", "/Arsip"); err != nil || !roRO {
		t.Fatalf("expected /Arsip read-only, ro=%v err=%v", roRO, err)
	}
	if _, _, _, err := m.ListDirForUser("budi", "/Privat"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on /Privat, got %v", err)
	}
	if _, _, _, err := m.ListDirForUser("budi", "/Keluarga-Rahasia"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on prefix sibling /Keluarga-Rahasia, got %v", err)
	}

	// Read/write checks including traversal, prefix bypass, disabled share, and read-only share.
	cases := []struct {
		path      string
		needWrite bool
		wantOK    bool
		wantErr   bool
	}{
		{"/", false, true, false},
		{"/", true, false, false},
		{"/Keluarga", false, true, false},
		{"/Keluarga/foto/baru.jpg", true, true, false},
		{"/Keluarga-Rahasia/x.txt", false, false, false},
		{"/Arsip/dokumen.txt", false, true, false},
		{"/Arsip/dokumen.txt", true, false, false},
		{"/Nonaktif/file.txt", false, false, false},
		{"/Privat/rahasia.txt", false, false, false},
		{"/Keluarga/../Privat/rahasia.txt", false, false, true},
	}
	for _, tc := range cases {
		_, ok, err := m.CheckUserPathAccess("budi", tc.path, tc.needWrite)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("expected error for path=%q write=%v", tc.path, tc.needWrite)
			}
			continue
		}
		if err != nil || ok != tc.wantOK {
			t.Fatalf("CheckUserPathAccess(%q, write=%v): got ok=%v err=%v, want ok=%v", tc.path, tc.needWrite, ok, err, tc.wantOK)
		}
	}

	// Delete checks: share roots and read-only shares are forbidden; files inside RW share allowed.
	if _, ok, err := m.CanUserDeletePath("budi", "/"); err != nil || ok {
		t.Fatalf("must not allow deleting /")
	}
	if _, ok, err := m.CanUserDeletePath("budi", "/Keluarga"); err != nil || ok {
		t.Fatalf("must not allow deleting share root /Keluarga")
	}
	if _, ok, err := m.CanUserDeletePath("budi", "/Arsip/dokumen.txt"); err != nil || ok {
		t.Fatalf("must not allow deleting inside Read-Only /Arsip")
	}
	if _, ok, err := m.CanUserDeletePath("budi", "/Keluarga/catatan.txt"); err != nil || !ok {
		t.Fatalf("expected deleting inside Read/Write /Keluarga allowed, ok=%v err=%v", ok, err)
	}
}
