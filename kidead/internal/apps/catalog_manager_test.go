// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func buildTestCatalogZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := map[string]string{
		"kidea-apps-main/recommend-list.json": `["pihole"]`,
		"kidea-apps-main/category-list.json":  `["Media & Streaming", "Networking"]`,
		"kidea-apps-main/Apps/pihole/docker-compose.yml": `
name: pihole
services:
  pihole:
    image: pihole/pihole:latest
    ports:
      - "8053:80/tcp"
    volumes:
      - /DATA/AppData/pihole/etc:/etc/pihole
    environment:
      TZ: Asia/Jakarta
x-kidea:
  main: pihole
  title:
    id_id: Pi-hole DNS
  tagline:
    id_id: Pemblokir iklan dan pelacak berbasis DNS
  category: Networking
  architectures:
    - amd64
    - arm64
  port_map: "8053"
`,
		"kidea-apps-main/Apps/homeassistant/docker-compose.yml": `
name: homeassistant
services:
  homeassistant:
    image: lscr.io/linuxserver/homeassistant:latest
    ports:
      - "8123:8123"
x-kidea:
  main: homeassistant
  title:
    en_us: Home Assistant
  tagline:
    en_us: Open-source home automation
  category: Smart Home
  architectures:
    - arm64
  port_map: "8123"
`,
	}

	for name, body := range files {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCatalogManager_ZipSyncETagAndOfflineCache(t *testing.T) {
	zipBytes := buildTestCatalogZip(t)
	var failMode atomic.Bool
	var reqCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		if failMode.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("If-None-Match") == `"etag-kidea-1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-kidea-1"`)
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	appDataDir := filepath.Join(dataDir, "appdata")
	bundled := defaultCatalog("amd64", appDataDir)

	cm := newCatalogManagerWithConfig(catalogConfig{
		DataDir:    dataDir,
		AppDataDir: appDataDir,
		HostArch:   "amd64",
		RepoURL:    srv.URL + "/catalog.zip",
		Branch:     "main",
		CacheTTL:   time.Hour,
		AutoSync:   false,
		Bundled:    bundled,
	})

	// Initially falls back to bundled catalog before first sync
	if st := cm.Status(); st.ID != OfficialStoreID || st.Mode != "bundled" || st.AppCount != len(bundled) {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// First sync fetches remote archive and builds JSON cache
	st, err := cm.Sync(context.Background(), false)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if st.Mode != "remote" || st.AppCount != 1 || len(st.Categories) != 1 || st.Categories[0] != "Networking" || st.ETag != `"etag-kidea-1"` {
		t.Fatalf("unexpected status after sync: %+v", st)
	}

	apps := cm.Apps()
	if len(apps) != 2 || apps[0].ID != "pihole" || !apps[0].Featured {
		t.Fatalf("expected featured pihole sorted first, got %+v", apps)
	}
	// homeassistant in test zip is arm64-only while hostArch is amd64
	var ha AppItem
	for _, a := range apps {
		if a.ID == "homeassistant" {
			ha = a
		}
	}
	if ha.ID == "" || ha.ArchCompatible {
		t.Fatalf("expected homeassistant ArchCompatible=false on amd64, got %+v", ha)
	}

	// Cache file must exist on disk
	cacheRaw, err := os.ReadFile(cm.cachePath)
	if err != nil {
		t.Fatalf("expected cache file on disk: %v", err)
	}
	if strings.Contains(strings.ToLower(string(cacheRaw)), "casa"+"os") {
		t.Fatalf("cache leaked third-party store name")
	}

	// Second sync sends If-None-Match and receives 304 Not Modified
	st304, err := cm.Sync(context.Background(), false)
	if err != nil {
		t.Fatalf("304 Sync returned error: %v", err)
	}
	if !st304.CacheHit || st304.LastError != "" || st304.AppCount != 1 {
		t.Fatalf("unexpected 304 status: %+v", st304)
	}

	// Restore the same offline cache on ARM. Recompute support from architectures.
	failMode.Store(true)
	cm2 := newCatalogManagerWithConfig(catalogConfig{
		DataDir:    dataDir,
		AppDataDir: appDataDir,
		HostArch:   "arm64",
		RepoURL:    srv.URL + "/catalog.zip",
		Branch:     "main",
		CacheTTL:   time.Hour,
		AutoSync:   false,
		Bundled:    bundled,
	})
	if st2 := cm2.Status(); !st2.CacheHit || st2.Mode != "remote" || st2.AppCount != 2 {
		t.Fatalf("expected cache hit after restart, got %+v", st2)
	}
	if _, err := cm2.Sync(context.Background(), true); err == nil {
		t.Fatalf("expected sync error when remote 503")
	}
	if len(cm2.Apps()) != 2 || !cm2.lookup("homeassistant").ArchCompatible {
		t.Fatalf("cached apps must stay intact after failed sync")
	}

	statusJSON, _ := json.Marshal(cm2.Status())
	if strings.Contains(strings.ToLower(string(statusJSON)), "casa"+"os") {
		t.Fatalf("status JSON leaked external name: %s", string(statusJSON))
	}
}

func TestCatalogManager_OfflineBundledNoRepoConfigured(t *testing.T) {
	dataDir := t.TempDir()
	bundled := defaultCatalog("amd64", filepath.Join(dataDir, "appdata"))
	cm := newCatalogManagerWithConfig(catalogConfig{
		DataDir:    dataDir,
		AppDataDir: filepath.Join(dataDir, "appdata"),
		HostArch:   "amd64",
		AutoSync:   false,
		Bundled:    bundled,
	})
	st, err := cm.Sync(context.Background(), false)
	if err != nil {
		t.Fatalf("unexpected error when repoURL unset: %v", err)
	}
	if st.Configured || st.Mode != "bundled" || st.AppCount != len(bundled) {
		t.Fatalf("unexpected bundled status: %+v", st)
	}
}
