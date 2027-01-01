// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"kidead/internal/ai"
	"kidead/internal/apps"
	"kidead/internal/auth"
	"kidead/internal/fleet"
	"kidead/internal/storage"
	"kidead/internal/system"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupportBundleAdminOnlyAndScrubsAllSecrets(t *testing.T) {
	dir := t.TempDir()
	authMgr, err := auth.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer authMgr.Close()

	if err := authMgr.Activate(authMgr.SetupCode(), "admin", "AdminKuat123!"); err != nil {
		t.Fatal(err)
	}
	if _, err := authMgr.CreateUser("staf", "Staf", "viewer", "StafKuat123!"); err != nil {
		t.Fatal(err)
	}

	adminTok, _, err := authMgr.Login("admin", "AdminKuat123!")
	if err != nil {
		t.Fatal(err)
	}
	viewerTok, _, err := authMgr.Login("staf", "StafKuat123!")
	if err != nil {
		t.Fatal(err)
	}

	collector := system.NewCollector()
	nasMgr := storage.NewManager(dir)
	appStore := apps.NewStore(dir, false, collector.AddLog)
	fleetMgr := fleet.NewManager(dir)
	aiDoctor := ai.NewDoctor(dir)

	hubToken := fleetMgr.HubToken()
	injectedSecrets := []string{
		hubToken,
		"kidea_hub_deadbeef1234567890",
		"kidea_node_cafebabe9876543210",
		"tskey-auth-kSecretTailscaleKey999",
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9_secretBearer",
		"CliSuperSecretToken42",
		"WinAgentSecretToken77",
		"RahasiaSandiSuper99!",
		"sk-live-secret-api-key-555",
		"123456789:AAFakeTelegramBotTokenSecret",
	}

	collector.AddLog("WARN", "test-scrub", "hub="+hubToken+" alt=kidea_hub_deadbeef1234567890 node=kidea_node_cafebabe9876543210")
	collector.AddLog("WARN", "test-scrub", "ts=tskey-auth-kSecretTailscaleKey999 Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9_secretBearer")
	collector.AddLog("WARN", "test-scrub", `cmd --token CliSuperSecretToken42 -Token "WinAgentSecretToken77" password=RahasiaSandiSuper99! api_key="sk-live-secret-api-key-555" bot_token=123456789:AAFakeTelegramBotTokenSecret`)

	handler := newSupportBundleHandler(authMgr, collector, nasMgr, appStore, fleetMgr, aiDoctor, nil, collector.AddLog)

	// 1. Unauthenticated -> 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/system/support-bundle", nil)
	recUnauth := httptest.NewRecorder()
	handler.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated request, got %d", recUnauth.Code)
	}

	// 2. Non-admin -> 403
	reqViewer := httptest.NewRequest(http.MethodGet, "/api/system/support-bundle", nil)
	reqViewer.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerTok})
	recViewer := httptest.NewRecorder()
	handler.ServeHTTP(recViewer, reqViewer)
	if recViewer.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer request, got %d", recViewer.Code)
	}

	// 3. Admin -> 200 valid .tar.gz with 8 scrubbed JSON files
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/system/support-bundle", nil)
	reqAdmin.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminTok})
	recAdmin := httptest.NewRecorder()
	handler.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin request, got %d: %s", recAdmin.Code, recAdmin.Body.String())
	}
	if ct := recAdmin.Header().Get("Content-Type"); ct != "application/gzip" {
		t.Fatalf("expected application/gzip Content-Type, got %q", ct)
	}

	gz, err := gzip.NewReader(bytes.NewReader(recAdmin.Body.Bytes()))
	if err != nil {
		t.Fatalf("invalid gzip payload: %v", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	seen := make(map[string]string)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar read error: %v", err)
		}
		raw, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("tar entry read %s: %v", hdr.Name, err)
		}
		var parsed any
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("entry %s is not valid JSON: %v\n%s", hdr.Name, err, string(raw))
		}
		seen[hdr.Name] = string(raw)
	}

	expectedFiles := []string{
		"kidea-support/manifest.json",
		"kidea-support/system-metrics.json",
		"kidea-support/diagnosis.json",
		"kidea-support/storage-summary.json",
		"kidea-support/apps-summary.json",
		"kidea-support/fleet-summary.json",
		"kidea-support/recent-logs.json",
		"kidea-support/update-status.json",
	}
	for _, want := range expectedFiles {
		if _, ok := seen[want]; !ok {
			t.Fatalf("missing expected bundle entry %s (got keys: %v)", want, seen)
		}
	}

	for name, content := range seen {
		for _, secret := range injectedSecrets {
			if secret != "" && strings.Contains(content, secret) {
				t.Fatalf("SECRET LEAKED in %s: found %q", name, secret)
			}
		}
	}
	if !strings.Contains(seen["kidea-support/recent-logs.json"], "[REDACTED]") {
		t.Fatalf("expected scrubbed [REDACTED] markers in recent-logs.json: %s", seen["kidea-support/recent-logs.json"])
	}
}
