// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"kidead/internal/helperproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSafeNASSubpath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nas-storage")
	if err := os.MkdirAll(filepath.Join(root, "Media"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveSafeNASSubpath(root, "/Media")
	if err != nil {
		t.Fatalf("expected valid subpath, got %v", err)
	}
	want := filepath.Join(root, "Media")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	for _, bad := range []string{"", "/", "/../etc", "Media/../../etc", `Media\..\etc`} {
		if _, err := ResolveSafeNASSubpath(root, bad); err == nil {
			t.Fatalf("expected error for bad path %q", bad)
		}
	}
}

func TestRenderSMBConfigSecurityDefaults(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nas-storage")
	shares := []helperproto.SMBShareSpec{
		{
			ID:           "s1",
			Name:         "Keluarga",
			Path:         "/Keluarga",
			Access:       "Read/Write",
			Enabled:      true,
			AllowedUsers: []string{"budi", "admin", "budi"},
			Comment:      "Foto keluarga",
		},
		{
			ID:           "s2",
			Name:         "Arsip",
			Path:         "/Arsip",
			Access:       "Read-Only",
			Enabled:      true,
			AllowedUsers: []string{"admin"},
		},
		{
			ID:           "s3",
			Name:         "Nonaktif",
			Path:         "/Nonaktif",
			Access:       "Read/Write",
			Enabled:      false,
			AllowedUsers: nil,
		},
	}

	conf, applied, err := RenderSMBConfig(root, shares)
	if err != nil {
		t.Fatalf("RenderSMBConfig failed: %v", err)
	}
	if len(applied) != 2 || applied[0] != "Keluarga" || applied[1] != "Arsip" {
		t.Fatalf("unexpected applied shares: %v", applied)
	}
	if strings.Contains(conf, "[Nonaktif]") {
		t.Fatalf("disabled share must not appear in rendered config:\n%s", conf)
	}

	for _, mustContain := range []string{
		"[Keluarga]",
		"guest ok = no",
		"force user = kidea-svc",
		"force group = kidea-svc",
		"valid users = kidea-smb-admin kidea-smb-budi",
		"follow symlinks = no",
		"wide links = no",
		"read only = no",
		"[Arsip]",
		"read only = yes",
	} {
		if !strings.Contains(conf, mustContain) {
			t.Fatalf("expected %q in config:\n%s", mustContain, conf)
		}
	}
}

func TestMergeMainSMBConfAndParseShares(t *testing.T) {
	fresh := MergeMainSMBConf("", false, "/etc/samba/kidea-shares.conf", "/etc/samba/kidea-users.map")
	for _, must := range []string{
		"map to guest = never",
		"disable netbios = yes",
		"username map = /etc/samba/kidea-users.map",
		"include = /etc/samba/kidea-shares.conf",
	} {
		if !strings.Contains(fresh, must) {
			t.Fatalf("expected %q in fresh smb.conf:\n%s", must, fresh)
		}
	}

	// Idempotent when both directives are already present.
	again := MergeMainSMBConf(fresh, true, "/etc/samba/kidea-shares.conf", "/etc/samba/kidea-users.map")
	if again != fresh {
		t.Fatalf("expected idempotent merge:\ngot:\n%s\nwant:\n%s", again, fresh)
	}

	// Existing smb.conf with [global] and another section inserts missing directives inside [global].
	existing := "[global]\n   workgroup = MYNAS\n\n[homes]\n   browseable = no\n"
	merged := MergeMainSMBConf(existing, true, "/etc/samba/kidea-shares.conf", "/etc/samba/kidea-users.map")
	idxMap := strings.Index(merged, "username map = /etc/samba/kidea-users.map")
	idxInclude := strings.Index(merged, "include = /etc/samba/kidea-shares.conf")
	idxHomes := strings.Index(merged, "[homes]")
	if idxMap < 0 || idxInclude < 0 || idxMap > idxHomes || idxInclude > idxHomes {
		t.Fatalf("expected username map and include inside [global] before [homes]:\n%s", merged)
	}

	usersMap, err := RenderSMBUsersMap([]string{"budi", "admin", "budi"})
	if err != nil {
		t.Fatalf("RenderSMBUsersMap failed: %v", err)
	}
	if !strings.Contains(usersMap, "kidea-smb-admin = admin\n") || !strings.Contains(usersMap, "kidea-smb-budi = budi\n") {
		t.Fatalf("unexpected users map:\n%s", usersMap)
	}

	parsed := ParseActiveSMBShares("# comment\n[Keluarga]\npath=/x\n; [Ignored]\n[Arsip]\n")
	if len(parsed) != 2 || parsed[0] != "Keluarga" || parsed[1] != "Arsip" {
		t.Fatalf("unexpected parsed shares: %v", parsed)
	}
}
