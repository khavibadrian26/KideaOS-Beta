// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"encoding/json"
	"kidead/internal/helperproto"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestBundledCatalogImagesAndLaunchPorts(t *testing.T) {
	root := t.TempDir()
	stable := regexp.MustCompile(`:v?[0-9]+(\.[0-9]+)+(-[a-z0-9]+)?(@sha256:[0-9a-f]{64})?$`)
	catalog := defaultCatalog("amd64", root)
	if len(catalog) < 111 {
		t.Fatal("expected over 100 additions")
	}
	seen := map[string]bool{}
	usedPorts := map[int]string{}
	for _, app := range catalog {
		if prev, dup := usedPorts[app.Port]; dup {
			t.Fatalf("duplicate launch port %d shared by %s and %s", app.Port, prev, app.ID)
		}
		usedPorts[app.Port] = app.ID
		t.Run(app.ID, func(t *testing.T) {
			if seen[app.ID] {
				t.Fatal("duplicate ID")
			}
			seen[app.ID] = true
			if app.IconURL == "" {
				t.Fatal("missing icon")
			}
			rec := httptest.NewRecorder()
			ServeIcon(rec, httptest.NewRequest(http.MethodGet, app.IconURL, nil))
			if rec.Code != 200 || rec.Body.Len() == 0 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/") {
				t.Fatal("invalid icon")
			}
			if !stable.MatchString(app.Image) {
				t.Fatalf("expected pinned image, got %s", app.Image)
			}
			raw, port, _, err := RewriteComposePortsAndVolumes([]byte(app.ComposeYAML), app.ID, root, nil, nil, nil, nil)
			if err != nil || port != app.Port {
				t.Fatalf("launch port %d, expected %d: %v", port, app.Port, err)
			}
			if strings.Contains(app.Image, "@sha256:") {
				if !strings.Contains(string(raw), "127.0.0.1:") || !strings.Contains(string(raw), "no-new-privileges:true") {
					t.Fatal("isolation lost")
				}
				for _, s := range []string{"docker.sock", "privileged:", "network_mode:", "cap_add:", "devices:"} {
					if strings.Contains(string(raw), s) {
						t.Fatal("unexpected host access", s)
					}
				}
			}
			parsed, err := ParseManifestYAML(raw, app.ID, "amd64", root, nil)
			if err != nil || parsed.Image != app.Image {
				t.Fatalf("catalog and Compose image mismatch: %s, %v", app.Image, err)
			}
		})
	}
}

func TestCoreTenAppsPolicyAndSeparatedLabels(t *testing.T) {
	catalog := defaultCatalog("amd64", t.TempDir())
	var core []AppItem
	for _, app := range catalog {
		if app.TemplateOrigin == "" || app.ServiceReadiness == "" || app.UserFlowStatus == "" {
			t.Fatalf("app %s missing separated verification labels: origin=%q readiness=%q flow=%q",
				app.ID, app.TemplateOrigin, app.ServiceReadiness, app.UserFlowStatus)
		}
		if app.CoreTier {
			core = append(core, app)
		}
	}
	if len(core) != 10 {
		t.Fatalf("expected exactly 10 core apps, got %d", len(core))
	}
	for _, app := range core {
		t.Run(app.ID, func(t *testing.T) {
			if app.TemplateOrigin != "kidea-curated" {
				t.Fatalf("expected kidea-curated origin, got %q", app.TemplateOrigin)
			}
			if app.ServiceReadiness != "verified-smoke" {
				t.Fatalf("expected verified-smoke readiness, got %q", app.ServiceReadiness)
			}
			if app.UserFlowStatus != "pending-e2e" {
				t.Fatalf("expected honest pending-e2e userFlowStatus until physical tests pass, got %q", app.UserFlowStatus)
			}
			if app.Review == nil || app.Review.Critical != 0 {
				t.Fatalf("expected 0 CRITICAL vulnerabilities for core app %s, got %+v", app.ID, app.Review)
			}
			if !strings.Contains(app.Image, "@sha256:") {
				t.Fatalf("core app %s must use digest-pinned image, got %s", app.ID, app.Image)
			}
			if !IsArchCompatible(app.Architectures, "amd64") || !IsArchCompatible(app.Architectures, "arm64") {
				t.Fatalf("core app %s must support amd64 and arm64, got %v", app.ID, app.Architectures)
			}
			if err := helperproto.ValidateComposePolicy(app.ComposeYAML); err != nil {
				t.Fatalf("core app %s failed helper ValidateComposePolicy: %v", app.ID, err)
			}
		})
	}
}

func TestServeIconZipETagAndTraversalRejection(t *testing.T) {
	catalog := defaultCatalog("amd64", t.TempDir())
	if len(catalog) == 0 || catalog[0].IconURL == "" {
		t.Fatal("expected catalog app with icon URL")
	}
	iconURL := catalog[0].IconURL

	rec := httptest.NewRecorder()
	ServeIcon(rec, httptest.NewRequest(http.MethodGet, iconURL, nil))
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("expected 200 icon response, got %d (%d bytes)", rec.Code, rec.Body.Len())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("expected ETag and sandbox CSP header, got etag=%q csp=%q", etag, rec.Header().Get("Content-Security-Policy"))
	}

	req304 := httptest.NewRequest(http.MethodGet, iconURL, nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	ServeIcon(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 without body on matching ETag, got %d (%d bytes)", rec304.Code, rec304.Body.Len())
	}

	for _, bad := range []string{"/catalog-icons/../catalog.json", "/catalog-icons/catalog.json", "/catalog-icons/verification_index.json"} {
		recBad := httptest.NewRecorder()
		ServeIcon(recBad, httptest.NewRequest(http.MethodGet, bad, nil))
		if recBad.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", bad, recBad.Code)
		}
	}
}

func TestPostgresPasswordPersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "postgres")
	write := func(dir string) string {
		t.Helper()
		path, err := writeStackEnvFile(dir, map[string]string{})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !strings.HasPrefix(string(data), "KIDEA_POSTGRES_PASSWORD=") || len(data) < 45 {
			t.Fatal("missing generated credential")
		}
		return string(data)
	}
	if first := write(dir); first != write(dir) || first == write(filepath.Join(t.TempDir(), "postgres")) {
		t.Fatal("password must persist per install and differ between installations")
	}
}

func TestSecret32Persistence(t *testing.T) {
	env1 := map[string]string{"KIDEA_SECRET_32": "caller-supplied-must-be-ignored"}
	if err := ensurePersistedHexSecret(env1, "", "KIDEA_SECRET_32", 16); err != nil {
		t.Fatal(err)
	}
	val1 := env1["KIDEA_SECRET_32"]
	if len(val1) != 32 {
		t.Fatalf("expected 32-char hex secret, got %d (%q)", len(val1), val1)
	}
	envReused := map[string]string{}
	if err := ensurePersistedHexSecret(envReused, "KIDEA_SECRET_32="+val1+"\n", "KIDEA_SECRET_32", 16); err != nil {
		t.Fatal(err)
	}
	if envReused["KIDEA_SECRET_32"] != val1 {
		t.Fatalf("expected existing 32-char secret to persist: got %q want %q", envReused["KIDEA_SECRET_32"], val1)
	}
	env2 := map[string]string{}
	if err := ensurePersistedHexSecret(env2, "", "KIDEA_SECRET_32", 16); err != nil {
		t.Fatal(err)
	}
	if len(env2["KIDEA_SECRET_32"]) != 32 || env2["KIDEA_SECRET_32"] == val1 {
		t.Fatalf("expected distinct 32-char secret per installation")
	}

	for _, app := range local.Apps {
		if needsSecret32(app.ID) {
			stackDir := filepath.Join(t.TempDir(), app.ID)
			path1, err := writeStackEnvFile(stackDir, map[string]string{})
			if err != nil {
				t.Fatalf("writeStackEnvFile(%s): %v", app.ID, err)
			}
			raw1, err := os.ReadFile(path1)
			if err != nil {
				t.Fatal(err)
			}
			var got string
			for _, line := range strings.Split(string(raw1), "\n") {
				if v, ok := strings.CutPrefix(strings.TrimSpace(line), "KIDEA_SECRET_32="); ok {
					got = v
				}
			}
			if len(got) != 32 {
				t.Fatalf("%s: expected 32-char KIDEA_SECRET_32 in .env, got %q", app.ID, string(raw1))
			}
			path2, err := writeStackEnvFile(stackDir, map[string]string{})
			if err != nil {
				t.Fatal(err)
			}
			raw2, _ := os.ReadFile(path2)
			if string(raw1) != string(raw2) {
				t.Fatalf("%s: .env changed on second write", app.ID)
			}
		}
	}
}

func TestNoDocker(t *testing.T) {
	s := NewStore(t.TempDir(), false, func(string, string, string) {})
	for _, app := range s.List() {
		if app.Installed || app.Status == "running" {
			t.Fatal("seeded installation", app.ID)
		}
	}
	if _, err := s.Action("jellyfin", "install"); err == nil {
		t.Fatal("simulated install")
	}
	if s.RestartStoppedOrErrored() != 0 {
		t.Fatal("simulated restart")
	}
}

func TestStoreCatalogByHostArch(t *testing.T) {
	for _, host := range []string{"amd64", "arm64"} {
		t.Run(host, func(t *testing.T) {
			root := t.TempDir()
			const compose = "services:\n  web:\n    image: example/web:1\n"
			catalog := []AppItem{
				{ID: "amd64", Architectures: []string{"x86_64"}, ComposeYAML: compose},
				{ID: "arm64", Architectures: []string{"aarch64"}, ComposeYAML: compose},
				{ID: "both", Architectures: []string{"amd64", "arm64"}, ComposeYAML: compose},
			}
			s := &Store{hostArch: host, dataDir: root, appDataDir: root, state: map[string]AppItem{},
				catalog: newCatalogManagerWithConfig(catalogConfig{DataDir: root, AppDataDir: root, HostArch: host, Bundled: catalog})}
			other := "arm64"
			if host == other {
				other = "amd64"
			}
			// Stale saved metadata must not offer an incompatible catalog entry for install.
			s.state[other] = AppItem{ID: other, ComposeYAML: compose, ComposeModified: true, Architectures: []string{host}, ArchCompatible: true}
			rows := s.List()
			if len(rows) != 2 || rows[0].ID != host || rows[1].ID != "both" || s.CatalogStatus().AppCount != 2 {
				t.Fatalf("unexpected catalog on %s: %+v", host, rows)
			}
			pf, err := s.Preflight(context.Background(), PreflightRequest{ID: other})
			if err != nil || pf.ArchCompatible || pf.HostArch != host {
				t.Fatalf("wrong preflight on %s: %+v (%v)", host, pf, err)
			}
			s.dockerActive = true
			if _, _, err := s.StartInstallJob(InstallRequest{ID: other}); err == nil || !strings.Contains(err.Error(), host) {
				t.Fatalf("install job should reject incompatible app: %v", err)
			}
			if _, err := s.Action(other, "install"); err == nil || !strings.Contains(err.Error(), host) {
				t.Fatalf("legacy install should reject incompatible app: %v", err)
			}
			app := s.state[other]
			app.Installed = true
			s.state[other] = app
			if _, err := s.StartUpdateJob(other); err == nil || !strings.Contains(err.Error(), host) {
				t.Fatalf("update should reject incompatible catalog candidate: %v", err)
			}
			s.dockerActive = false
			for _, app := range s.List() {
				if app.ID == other && app.Installed && !app.ArchCompatible {
					return
				}
			}
			t.Fatalf("installed incompatible app missing from management view on %s", host)
		})
	}
}

func TestStore_SingleOfficialStoreAndComposePersistence(t *testing.T) {
	t.Setenv("KIDEA_STORE_REPO_URL", "")
	tmp := t.TempDir()
	s := NewStore(tmp, false, func(string, string, string) {})

	st := s.CatalogStatus()
	if st.ID != OfficialStoreID || st.Name != OfficialStoreName {
		t.Fatalf("unexpected official store metadata: %+v", st)
	}
	if st.HostArch == "" || st.AppDataDir == "" {
		t.Fatalf("expected non-empty hostArch and appDataDir: %+v", st)
	}

	customYAML := "services:\n  jellyfin:\n    image: jellyfin/jellyfin:latest\n    ports:\n      - \"8196:8096\"\n    restart: unless-stopped\n"
	updated, err := s.UpdateCompose("jellyfin", customYAML)
	if err != nil {
		t.Fatalf("UpdateCompose error: %v", err)
	}
	if updated.Port != 8196 || !updated.ComposeModified {
		t.Fatalf("expected updated port 8196 and ComposeModified=true, got port=%d modified=%v", updated.Port, updated.ComposeModified)
	}

	// Re-open Store against remote test catalog; customized jellyfin port must survive sync
	zipBytes := buildTestCatalogZip(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBytes)
	}))
	defer srv.Close()

	t.Setenv("KIDEA_STORE_REPO_URL", srv.URL+"/catalog.zip")
	s2 := NewStore(tmp, false, func(string, string, string) {})
	if _, err := s2.SyncCatalog(context.Background(), true); err != nil {
		t.Fatalf("SyncCatalog failed: %v", err)
	}

	list := s2.List()
	var foundPihole, foundModifiedJellyfin bool
	for _, a := range list {
		if a.ID == "pihole" {
			foundPihole = true
		}
		if a.ID == "jellyfin" && a.Port == 8196 && a.ComposeModified {
			foundModifiedJellyfin = true
		}
	}
	if !foundPihole {
		t.Fatalf("expected synced pihole app in Store.List()")
	}
	if !foundModifiedJellyfin {
		t.Fatalf("expected customized jellyfin state to persist across catalog sync")
	}

	payload, _ := json.Marshal(list)
	if strings.Contains(strings.ToLower(string(payload)), "casa"+"os") {
		t.Fatalf("Store.List() payload leaked prohibited brand string")
	}
}
