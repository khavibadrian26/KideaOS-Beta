// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"kidead/internal/auth"
	"kidead/internal/fleet"
	"kidead/internal/system"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setupFleetHTTPTest(t *testing.T) (*http.ServeMux, *fleet.Manager, *http.Cookie, *http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	authMgr, err := auth.Open(dir)
	if err != nil {
		t.Fatalf("auth.Open: %v", err)
	}
	t.Cleanup(func() { _ = authMgr.Close() })
	if err := authMgr.Activate(authMgr.SetupCode(), "owner", "PasswordKuat123!"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if _, err := authMgr.CreateUser("viewer1", "Viewer Satu", "viewer", "ViewerPass123!"); err != nil {
		t.Fatalf("create viewer: %v", err)
	}

	adminTok, _, err := authMgr.Login("owner", "PasswordKuat123!")
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	viewerTok, _, err := authMgr.Login("viewer1", "ViewerPass123!")
	if err != nil {
		t.Fatalf("viewer login: %v", err)
	}
	adminCookie := &http.Cookie{Name: "kidea_session", Value: adminTok}
	viewerCookie := &http.Cookie{Name: "kidea_session", Value: viewerTok}

	fleetMgr := fleet.NewManager(dir)
	mux := http.NewServeMux()
	registerFleetRoutes(
		mux,
		authMgr,
		fleetMgr,
		func() system.SystemMetrics {
			return system.SystemMetrics{Hostname: "kidea-hub", KernelVersion: "Linux 6.12", Arch: "amd64", HealthScore: 95}
		},
		func() int { return 2 },
		func(string, string, string) {},
	)
	return mux, fleetMgr, adminCookie, viewerCookie
}

func TestFleetHTTPRoutesAndSecurity(t *testing.T) {
	mux, fleetMgr, adminCookie, viewerCookie := setupFleetHTTPTest(t)

	// 1. Unauthenticated /api/fleet/nodes -> 401
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/nodes", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}

	// 2. Viewer cannot access fleet management or rotate token -> 403
	reqViewer := httptest.NewRequest(http.MethodGet, "/api/fleet/nodes", nil)
	reqViewer.AddCookie(viewerCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqViewer)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on fleet nodes, got %d", rec.Code)
	}

	reqViewerRotate := httptest.NewRequest(http.MethodPost, "/api/fleet/token/rotate", nil)
	reqViewerRotate.AddCookie(viewerCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqViewerRotate)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on token rotate, got %d", rec.Code)
	}

	// 3. Admin GET /api/fleet/nodes -> 200 with enrollCommand & summary
	reqAdmin := httptest.NewRequest(http.MethodGet, "https://hub.local:8088/api/fleet/nodes", nil)
	reqAdmin.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqAdmin)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 admin fleet list, got %d: %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Nodes         []fleet.ServerNode `json:"nodes"`
		Summary       fleet.FleetSummary `json:"summary"`
		EnrollCommand string             `json:"enrollCommand"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v", err)
	}
	if len(listResp.Nodes) != 1 || listResp.Summary.Total != 1 || !strings.Contains(listResp.EnrollCommand, fleetMgr.HubToken()) {
		t.Fatalf("unexpected fleet list response: %+v", listResp)
	}

	// 4. Agent enroll with bad token -> 401
	enrollBody, _ := json.Marshal(fleet.EnrollRequest{Name: "nas-cabang-1", OS: "Debian 13", Arch: "arm64"})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/enroll", bytes.NewReader(enrollBody))
	reqBad.Header.Set("Authorization", "Bearer wrong-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqBad)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 bad enroll token, got %d", rec.Code)
	}

	// 5. Agent enroll with valid Hub token -> 200 + per-node token
	reqEnroll := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/enroll", bytes.NewReader(enrollBody))
	reqEnroll.Header.Set("Authorization", "Bearer "+fleetMgr.HubToken())
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqEnroll)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 enroll, got %d: %s", rec.Code, rec.Body.String())
	}
	var enr fleet.EnrollResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &enr); err != nil || enr.AgentToken == "" || enr.NodeID == "" {
		t.Fatalf("invalid enroll response: %+v err=%v", enr, err)
	}

	// 6. Agent heartbeat with per-node token -> 200
	cpu, mem, disk := 31.5, 48.2, 55.0
	hbBody, _ := json.Marshal(fleet.HeartbeatRequest{
		NodeID:      enr.NodeID,
		CPUPercent:  &cpu,
		MemPercent:  &mem,
		DiskPercent: &disk,
	})
	reqHB := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/heartbeat", bytes.NewReader(hbBody))
	reqHB.Header.Set("Authorization", "Bearer "+enr.AgentToken)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqHB)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 heartbeat, got %d: %s", rec.Code, rec.Body.String())
	}

	// 7. Admin rotates Hub token -> existing agent heartbeat still works
	reqRotate := httptest.NewRequest(http.MethodPost, "https://hub.local:8088/api/fleet/token/rotate", nil)
	reqRotate.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqRotate)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 rotate token, got %d: %s", rec.Code, rec.Body.String())
	}

	reqHB2 := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/heartbeat", bytes.NewReader(hbBody))
	reqHB2.Header.Set("Authorization", "Bearer "+enr.AgentToken)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqHB2)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected existing agent heartbeat to stay 200 after hub rotation, got %d", rec.Code)
	}

	// 8. Admin deletes node -> agent heartbeat now rejected with 401
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/fleet/nodes?id="+enr.NodeID, nil)
	reqDel.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqDel)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 delete node, got %d", rec.Code)
	}

	reqHB3 := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/heartbeat", bytes.NewReader(hbBody))
	reqHB3.Header.Set("Authorization", "Bearer "+enr.AgentToken)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqHB3)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after node deletion, got %d", rec.Code)
	}

	// 9. Update fleet settings (reject bad, accept valid 10s / 30s)
	reqBadSet := httptest.NewRequest(http.MethodPost, "/api/fleet/settings", strings.NewReader(`{"heartbeatIntervalSec":2,"offlineAfterSec":30}`))
	reqBadSet.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqBadSet)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid interval, got %d", rec.Code)
	}

	reqSet := httptest.NewRequest(http.MethodPost, "/api/fleet/settings", strings.NewReader(`{"heartbeatIntervalSec":10,"offlineAfterSec":30}`))
	reqSet.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqSet)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 valid fleet settings, got %d: %s", rec.Code, rec.Body.String())
	}

	// 10. Enroll second node -> edit metadata -> ping -> revoke token -> heartbeat rejected
	enr2Body, _ := json.Marshal(fleet.EnrollRequest{Name: "mac-studio-01", OS: "macOS 15", Arch: "arm64"})
	reqEnr2 := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/enroll", bytes.NewReader(enr2Body))
	reqEnr2.Header.Set("Authorization", "Bearer "+fleetMgr.HubToken())
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqEnr2)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 enroll #2, got %d: %s", rec.Code, rec.Body.String())
	}
	var enr2 fleet.EnrollResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &enr2)
	if enr2.HeartbeatIntervalSec != 10 || enr2.OfflineAfterSec != 30 {
		t.Fatalf("expected updated settings in enroll response, got %+v", enr2)
	}

	patchBody, _ := json.Marshal(map[string]string{
		"id": enr2.NodeID, "name": "mac-studio-utama", "clientOrg": "Studio Kreatif", "role": "Production", "ipAddress": "10.24.0.50", "region": "Bandung",
	})
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/fleet/nodes", bytes.NewReader(patchBody))
	reqPatch.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqPatch)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mac-studio-utama") {
		t.Fatalf("expected 200 patch node, got %d: %s", rec.Code, rec.Body.String())
	}

	reqPing := httptest.NewRequest(http.MethodPost, "/api/fleet/nodes/ping?id=node-local-hub", nil)
	reqPing.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqPing)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reachable":true`) {
		t.Fatalf("expected local hub ping reachable, got %d: %s", rec.Code, rec.Body.String())
	}

	reqRevoke := httptest.NewRequest(http.MethodPost, "/api/fleet/nodes/revoke?id="+enr2.NodeID, nil)
	reqRevoke.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqRevoke)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"pending"`) {
		t.Fatalf("expected 200 revoke node token, got %d: %s", rec.Code, rec.Body.String())
	}

	reqHBRevoked := httptest.NewRequest(http.MethodPost, "/api/fleet/agent/heartbeat", bytes.NewReader(hbBody))
	reqHBRevoked.Header.Set("Authorization", "Bearer "+enr2.AgentToken)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqHBRevoked)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoking node token, got %d", rec.Code)
	}

	reqEvents := httptest.NewRequest(http.MethodGet, "/api/fleet/events", nil)
	reqEvents.AddCookie(adminCookie)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqEvents)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"events"`) {
		t.Fatalf("expected 200 fleet events, got %d: %s", rec.Code, rec.Body.String())
	}

	// 11. Public installer endpoints serve real scripts for Linux, macOS, and Windows
	for _, tc := range []struct {
		path    string
		needles []string
	}{
		{"/api/fleet/install-agent.sh", []string{"#!/usr/bin/env bash", "/api/fleet/agent/enroll", "/api/fleet/agent/heartbeat", "kidea-fleet-agent.service", "--fleet-agent"}},
		{"/api/fleet/install-agent-macos.sh", []string{"#!/usr/bin/env bash", "com.kidea.fleet-agent", "launchctl", "vm_stat", "/api/fleet/agent/heartbeat"}},
		{"/api/fleet/install-agent.ps1", []string{"Register-ScheduledTask", "KideaFleetAgent", "Win32_Processor", "/api/fleet/agent/enroll", "/api/fleet/agent/heartbeat"}},
	} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", tc.path, rec.Code)
		}
		script := rec.Body.String()
		for _, needle := range tc.needles {
			if !strings.Contains(script, needle) {
				t.Fatalf("%s missing expected section %q", tc.path, needle)
			}
		}
	}
}
