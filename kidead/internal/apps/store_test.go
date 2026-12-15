// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"encoding/json"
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
	for _, app := range catalog {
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
