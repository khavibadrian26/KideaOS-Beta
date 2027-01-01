// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTenCoreAppsInvariants(t *testing.T) {
	idx := readVerificationIndex()
	if len(idx.CoreAppIDs) != 10 {
		t.Fatalf("expected exactly 10 core apps, got %d (%v)", len(idx.CoreAppIDs), idx.CoreAppIDs)
	}
	store := NewStore(t.TempDir(), false, nil)
	byID := make(map[string]AppItem)
	for _, a := range store.List() {
		byID[a.ID] = a
	}

	for _, id := range idx.CoreAppIDs {
		app, ok := byID[id]
		if !ok {
			t.Fatalf("core app %q missing from catalog", id)
		}
		if !app.CoreTier {
			t.Fatalf("core app %q not marked coreTier=true", id)
		}
		if app.ServiceReadiness != "verified-smoke" {
			t.Fatalf("core app %q expected serviceReadiness=verified-smoke, got %q", id, app.ServiceReadiness)
		}
		if app.Review != nil && app.Review.Critical > 0 {
			t.Fatalf("core app %q has %d critical findings; core tier requires 0", id, app.Review.Critical)
		}
		if !IsArchCompatible(app.Architectures, "amd64") || !IsArchCompatible(app.Architectures, "arm64") {
			t.Fatalf("core app %q must support both amd64 and arm64, got %v", id, app.Architectures)
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(app.ComposeYAML), &doc); err != nil {
			t.Fatalf("core app %q invalid compose yaml: %v", id, err)
		}
		services, ok := asStringMap(doc["services"])
		if !ok || len(services) == 0 {
			t.Fatalf("core app %q has no services in compose yaml", id)
		}
		for svcName, rawSvc := range services {
			svc, _ := asStringMap(rawSvc)
			img := strings.TrimSpace(asString(svc["image"]))
			if !strings.Contains(img, "@sha256:") {
				t.Fatalf("core app %q service %q must be digest-pinned (@sha256:), got %q", id, svcName, img)
			}
		}
	}
}

func TestRollbackSnapshotSHA256RejectsTamperedArchive(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, true, nil)
	app := AppItem{
		ID:          "memos",
		Name:        "Memos",
		Image:       "neosmemo/memos:stable@sha256:1111111111111111111111111111111111111111111111111111111111111111",
		Installed:   true,
		Status:      "running",
		ComposeYAML: "services:\n  memos:\n    image: neosmemo/memos:stable@sha256:1111111111111111111111111111111111111111111111111111111111111111\n",
	}
	appDataDir, err := SafeAppDataPath(store.appDataDir, app.ID)
	if err != nil {
		t.Fatalf("SafeAppDataPath: %v", err)
	}
	if err := os.MkdirAll(appDataDir, 0o755); err != nil {
		t.Fatalf("mkdir appdata: %v", err)
	}
	origFile := filepath.Join(appDataDir, "notes.db")
	if err := os.WriteFile(origFile, []byte("original-user-db-v1"), 0o600); err != nil {
		t.Fatalf("write orig db: %v", err)
	}

	if err := store.captureRollbackSnapshot(app, "neosmemo/memos:stable@sha256:2222222222222222222222222222222222222222222222222222222222222222"); err != nil {
		t.Fatalf("captureRollbackSnapshot: %v", err)
	}
	rm := store.readRollbackManifest(app.ID)
	if rm == nil || !rm.HasAppData || rm.AppDataSHA256 == "" || rm.AppDataBytes <= 0 {
		t.Fatalf("expected rollback manifest with SHA-256 & byte size, got %+v", rm)
	}

	// Tamper with rollback archive and ensure restore refuses without overwriting live AppData.
	if err := os.WriteFile(origFile, []byte("live-user-db-v2"), 0o600); err != nil {
		t.Fatalf("write live db: %v", err)
	}
	tarPath := filepath.Join(store.rollbackDir(app.ID), "appdata.tar.gz")
	if err := os.WriteFile(tarPath, []byte("corrupted-archive"), 0o600); err != nil {
		t.Fatalf("tamper archive: %v", err)
	}
	if _, _, err := store.restoreRollbackSnapshot(app.ID); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 mismatch error on tampered rollback archive, got %v", err)
	}
	gotLive, _ := os.ReadFile(origFile)
	if string(gotLive) != "live-user-db-v2" {
		t.Fatalf("live AppData was unexpectedly modified on rejected rollback: %q", string(gotLive))
	}
}

func TestCheckAppHealthHTTPAndTCP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	_, portStr, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(portStr)

	store := NewStore(t.TempDir(), false, nil)
	store.mu.Lock()
	store.state["memos"] = AppItem{
		ID:        "memos",
		Name:      "Memos",
		Installed: true,
		Status:    "running",
		Port:      port,
		Scheme:    "http",
		IndexPath: "/",
	}
	store.mu.Unlock()

	res, err := store.CheckAppHealth(context.Background(), "memos")
	if err != nil || !res.Healthy || res.StatusCode != http.StatusOK {
		t.Fatalf("expected healthy HTTP 200 probe, got %+v err=%v", res, err)
	}

	// TCP mode
	store.mu.Lock()
	a := store.state["memos"]
	a.Scheme = "tcp"
	store.state["memos"] = a
	store.mu.Unlock()

	tcpRes, err := store.CheckAppHealth(context.Background(), "memos")
	if err != nil || !tcpRes.Healthy || tcpRes.Protocol != "tcp" {
		t.Fatalf("expected healthy TCP probe, got %+v err=%v", tcpRes, err)
	}
}
