// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseManifestYAML_XKideaPrimary(t *testing.T) {
	raw := []byte(`
name: immich
services:
  server:
    image: ghcr.io/immich-app/immich-server:release
    ports:
      - "2283:2283/tcp"
    volumes:
      - type: bind
        source: /DATA/AppData/$AppID/library
        target: /usr/src/app/upload
        read_only: false
    environment:
      TZ: Asia/Jakarta
      DB_HOSTNAME: immich_postgres
    x-kidea:
      ports:
        - container: "2283"
          description:
            en_us: Web UI port
            id_id: Port Web UI Immich
      volumes:
        - container: /usr/src/app/upload
          description:
            id_id: Folder unggahan foto dan video
      envs:
        - container: TZ
          description: Zona waktu server
  immich_postgres:
    image: tensorchord/pgvecto-rs:pg14-v0.2.0
    environment:
      - POSTGRES_PASSWORD=immich
x-kidea:
  main: server
  title:
    en_us: Immich Photos
    id_id: Immich Galeri Foto
  tagline:
    en_us: Self-hosted photo backup
    id_id: Pencadangan foto mandiri berkecepatan tinggi
  description:
    id_id: Kelola dan cadangkan foto serta video pribadi langsung ke NAS KideaOS.
  category: Media & Photos
  developer: Immich Team
  icon: icon.png
  thumbnail: thumb.png
  screenshot_link:
    - screenshots/shot-1.png
    - https://example.com/abs-shot.png
  port_map: "2283"
  index: app
  scheme: http
  architectures:
    - x86_64
    - aarch64
  tips:
    before_install:
      id_id: Pastikan folder media memiliki kapasitas cukup sebelum unggah massal.
`)

	appDataDir := filepath.Join(t.TempDir(), "appdata")
	ctx := &RepoAssetContext{
		Owner:          "kidea-os",
		Repo:           "kidea-apps",
		Branch:         "main",
		ManifestRelDir: "Apps/immich",
	}

	item, err := ParseManifestYAML(raw, "immich", "amd64", appDataDir, ctx)
	if err != nil {
		t.Fatalf("ParseManifestYAML error: %v", err)
	}
	if item.ID != "immich" || item.Name != "Immich Galeri Foto" {
		t.Fatalf("unexpected identity: id=%q name=%q", item.ID, item.Name)
	}
	if item.StoreID != OfficialStoreID || item.TrustTier != "official" {
		t.Fatalf("unexpected store attribution: %s / %s", item.StoreID, item.TrustTier)
	}
	if item.Image != "ghcr.io/immich-app/immich-server:release" {
		t.Fatalf("expected main service image, got %q", item.Image)
	}
	if item.Port != 2283 || item.IndexPath != "/app" {
		t.Fatalf("unexpected port/index: port=%d index=%q", item.Port, item.IndexPath)
	}
	if !item.ArchCompatible {
		t.Fatalf("expected ArchCompatible=true for amd64 with archs %v", item.Architectures)
	}
	wantIcon := "https://cdn.jsdelivr.net/gh/kidea-os/kidea-apps@main/Apps/immich/icon.png"
	if item.IconURL != wantIcon {
		t.Fatalf("expected jsDelivr icon %q, got %q", wantIcon, item.IconURL)
	}
	if len(item.Screenshots) != 2 || !strings.HasPrefix(item.Screenshots[0], "https://cdn.jsdelivr.net/gh/kidea-os/kidea-apps@main/Apps/immich/screenshots/shot-1.png") {
		t.Fatalf("unexpected screenshots: %v", item.Screenshots)
	}
	if len(item.PortMappings) == 0 || item.PortMappings[0].Description != "Port Web UI Immich" {
		t.Fatalf("unexpected port mappings: %+v", item.PortMappings)
	}
	if len(item.VolumeMappings) == 0 || item.VolumeMappings[0].Description != "Folder unggahan foto dan video" {
		t.Fatalf("unexpected volume mappings: %+v", item.VolumeMappings)
	}
	if item.TipsBeforeInstall == "" {
		t.Fatalf("expected before_install tip")
	}

	// Verify incompatible host arch detection
	incompat, err := ParseManifestYAML(raw, "immich", "riscv64", appDataDir, ctx)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if incompat.ArchCompatible {
		t.Fatalf("expected ArchCompatible=false for riscv64 against %v", incompat.Architectures)
	}
}

func TestParseManifestYAML_SilentLegacyFallbackNoExposure(t *testing.T) {
	legacyKey := "x-" + "casa" + "os"
	raw := []byte(`
name: adguard-home
services:
  adguard:
    image: adguard/adguardhome:latest
    ports:
      - "3000:3000/tcp"
      - "53:53/udp"
    volumes:
      - /DATA/AppData/$AppID/conf:/opt/adguardhome/conf:rw
` + legacyKey + `:
  main: adguard
  title:
    en_us: AdGuard Home
  tagline:
    en_us: Network-wide ad blocker
  category: Network
  developer: AdGuard
  architectures:
    - amd64
  port_map: 3000
  tips:
    before_install:
      en_us: Change upstream DNS after setup.
`)

	item, err := ParseManifestYAML(raw, "AdGuard_Home", "arm64", t.TempDir(), nil)
	if err != nil {
		t.Fatalf("ParseManifestYAML legacy fallback failed: %v", err)
	}
	if item.ID != "adguard-home" || item.Name != "AdGuard Home" {
		t.Fatalf("unexpected id/name: %s / %s", item.ID, item.Name)
	}
	if item.ArchCompatible {
		t.Fatalf("expected arm64 to be incompatible with amd64-only app")
	}
	if len(item.PortMappings) != 2 || item.Port != 3000 {
		t.Fatalf("unexpected ports parsed: port=%d mappings=%+v", item.Port, item.PortMappings)
	}
	if item.TipsBeforeInstall != "Change upstream DNS after setup." {
		t.Fatalf("unexpected tip: %q", item.TipsBeforeInstall)
	}

	// Clear ComposeYAML (which holds input YAML verbatim) and ensure NO third-party name leaks into JSON fields.
	item.ComposeYAML = ""
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(encoded)), "casa"+"os") {
		t.Fatalf("API JSON exposed legacy external name: %s", string(encoded))
	}
}

func TestResolveAppDataDir_OverrideAndFallback(t *testing.T) {
	base := t.TempDir()
	t.Setenv("KIDEA_APPDATA_DIR", "")
	got := ResolveAppDataDir(base)
	wantFallback := filepath.Join(base, "appdata")
	// On non-Linux (or Linux without writable /DATA), resolves to base/appdata
	if got != wantFallback && got != "/DATA/AppData" {
		t.Fatalf("unexpected ResolveAppDataDir result: %q", got)
	}

	override := filepath.Join(base, "custom-appdata")
	t.Setenv("KIDEA_APPDATA_DIR", override)
	if gotOverride := ResolveAppDataDir(base); gotOverride != override {
		t.Fatalf("expected env override %q, got %q", override, gotOverride)
	}
}
