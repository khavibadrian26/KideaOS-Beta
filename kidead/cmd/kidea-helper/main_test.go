// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"kidead/internal/buildinfo"
	"strings"
	"testing"
)

func TestParseAllowedUIDsExplicit(t *testing.T) {
	got, err := ParseAllowedUIDs("0, 999,1000", nil, false, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !got[0] || !got[999] || !got[1000] || len(got) != 3 {
		t.Fatalf("unexpected map: %+v", got)
	}
}

func TestParseAllowedUIDsInvalid(t *testing.T) {
	for _, bad := range []string{"abc", "-1", "0,", "1000,foo"} {
		if _, err := ParseAllowedUIDs(bad, nil, false, 1000); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestParseAllowedUIDsDefaults(t *testing.T) {
	got, err := ParseAllowedUIDs("", func(name string) (uint32, error) {
		if name == "kidea-svc" {
			return 997, nil
		}
		return 0, errors.New("not found")
	}, false, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !got[0] || !got[997] || len(got) != 2 {
		t.Fatalf("unexpected default allowed UIDs: %+v", got)
	}

	if _, err := ParseAllowedUIDs("", func(string) (uint32, error) { return 0, errors.New("missing") }, false, 1000); err == nil {
		t.Fatal("expected error in production mode when kidea-svc is missing")
	}

	dry, err := ParseAllowedUIDs("", func(string) (uint32, error) { return 0, errors.New("missing") }, true, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !dry[0] || !dry[1000] {
		t.Fatalf("expected dry-run fallback UID 1000, got %+v", dry)
	}
}

func TestVersionBanner(t *testing.T) {
	banner := versionBanner()
	if !strings.Contains(banner, buildinfo.Version) || !strings.Contains(banner, buildinfo.Commit) {
		t.Fatalf("unexpected version banner: %s", banner)
	}
}
