// SPDX-License-Identifier: Apache-2.0

package storage

import "testing"

func TestAddShareWithUsersAndUpdateShareUsers(t *testing.T) {
	m := NewManager(t.TempDir())
	s := m.AddShareWithUsers("Keluarga", "/Keluarga", "SMB", "Read/Write", "Folder bersama", []string{"admin", "budi", "admin", " "})
	if len(s.AllowedUsers) != 2 || s.AllowedUsers[0] != "admin" || s.AllowedUsers[1] != "budi" {
		t.Fatalf("unexpected allowedUsers: %+v", s.AllowedUsers)
	}

	updated, err := m.UpdateShareUsers(s.ID, []string{"budi"})
	if err != nil {
		t.Fatalf("UpdateShareUsers failed: %v", err)
	}
	if len(updated.AllowedUsers) != 1 || updated.AllowedUsers[0] != "budi" {
		t.Fatalf("unexpected updated users: %+v", updated.AllowedUsers)
	}

	// Reload from disk to verify persistence in shares.json.
	reloaded := NewManager(m.dataDir)
	var found *ShareConfig
	for _, item := range reloaded.GetShares() {
		if item.ID == s.ID {
			cp := item
			found = &cp
			break
		}
	}
	if found == nil || len(found.AllowedUsers) != 1 || found.AllowedUsers[0] != "budi" {
		t.Fatalf("expected persisted allowedUsers on reload, got %+v", found)
	}
}
