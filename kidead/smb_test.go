// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/storage"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestQuerySMBStatusHonest(t *testing.T) {
	ctx := context.Background()

	stNil := querySMBStatus(ctx, nil)
	if stNil.HelperAvailable || stNil.Installed || stNil.Running {
		t.Fatalf("expected unavailable status for nil helper client, got %+v", stNil)
	}

	fakeUnavailable := &fakeHelperClient{smbStatusErr: helperclient.ErrUnavailable}
	stUnavail := querySMBStatus(ctx, fakeUnavailable)
	if stUnavail.HelperAvailable || stUnavail.Running {
		t.Fatalf("expected helperAvailable=false when ErrUnavailable, got %+v", stUnavail)
	}

	fakeLive := &fakeHelperClient{
		smbStatus: helperproto.SMBStatusData{
			Installed:    true,
			Running:      true,
			ShareCount:   1,
			ActiveShares: []string{"Keluarga"},
			SMBUsers:     []string{"admin"},
			Detail:       "Layanan smbd aktif dengan 1 folder berbagi",
		},
	}
	stLive := querySMBStatus(ctx, fakeLive)
	if !stLive.HelperAvailable || !stLive.Installed || !stLive.Running || stLive.ShareCount != 1 {
		t.Fatalf("unexpected live SMBStatus: %+v", stLive)
	}
}

func TestSMBUsersHandlerSecurityAndRedaction(t *testing.T) {
	mgr, adminCookie, viewerCookie := setupPowerTestAuth(t)
	defer mgr.Close()

	var mu sync.Mutex
	var recordedLogs []string
	addLog := func(level, src, msg string) {
		mu.Lock()
		defer mu.Unlock()
		recordedLogs = append(recordedLogs, level+":"+src+":"+msg)
	}

	fake := &fakeHelperClient{
		smbStatus: helperproto.SMBStatusData{Installed: true, Running: true, SMBUsers: []string{"admin"}},
	}
	h := newSMBUsersHandler(mgr, fake, addLog)

	// Unauthenticated -> 401
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/storage/smb-users", strings.NewReader(`{"action":"set","username":"admin","password":"SecretSMBPassword!1"}`))
	h(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", rec.Code)
	}

	// Viewer -> 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/smb-users", strings.NewReader(`{"action":"set","username":"admin1","password":"SecretSMBPassword!1"}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerCookie})
	h(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %d", rec.Code)
	}

	// Missing KIDEA user -> 404
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/smb-users", strings.NewReader(`{"action":"set","username":"ghostuser","password":"SecretSMBPassword!1"}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	h(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown user, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Valid admin SMB user password update -> 200 and password NEVER appears in logs
	secret := "VerySecretSmbPass#2026"
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/smb-users", strings.NewReader(`{"action":"set","username":"admin1","password":"`+secret+`"}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	h(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid smb user set, got %d: %s", rec.Code, rec.Body.String())
	}
	if fake.smbUsersSet["admin1"] != secret {
		t.Fatalf("expected helperClient SMBSetUser called with admin1 password")
	}
	mu.Lock()
	joined := strings.Join(recordedLogs, "\n")
	mu.Unlock()
	if strings.Contains(joined, secret) {
		t.Fatalf("password leaked into operational log: %s", joined)
	}

	// Valid admin remove -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/smb-users", strings.NewReader(`{"action":"remove","username":"admin1"}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	h(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on smb user remove, got %d", rec.Code)
	}
}

func TestSharesAndSetupStateHandlers(t *testing.T) {
	mgr, adminCookie, viewerCookie := setupPowerTestAuth(t)
	defer mgr.Close()

	nasMgr := storage.NewManager(t.TempDir())
	fake := &fakeHelperClient{
		smbStatus: helperproto.SMBStatusData{Installed: true, Running: true},
	}

	sharesH := newSharesHandler(mgr, nasMgr, fake, func(_, _, _ string) {})
	syncH := newSharesSyncHandler(mgr, nasMgr, fake, func(_, _, _ string) {})
	setupH := newSetupStateHandler(mgr)

	// Adding an SMB share without allowedUsers defaults to authenticated admin user and syncs only allowed shares.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/storage/shares", strings.NewReader(`{"name":"Keluarga","path":"/Keluarga","protocol":"SMB","access":"Read/Write"}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	sharesH(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 adding share, got %d: %s", rec.Code, rec.Body.String())
	}
	var added struct {
		storage.ShareConfig
		SMBSynced bool `json:"smbSynced"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil {
		t.Fatal(err)
	}
	if !added.SMBSynced || len(added.AllowedUsers) != 1 || added.AllowedUsers[0] != "admin1" {
		t.Fatalf("unexpected share sync/default users: %+v", added)
	}

	// Verify disabled legacy shares without allowedUsers do not become enabled in sync payload.
	foundKeluargaEnabled := false
	for _, spec := range fake.lastSynced {
		if spec.Name == "Keluarga" && spec.Enabled && len(spec.AllowedUsers) == 1 && spec.AllowedUsers[0] == "admin1" {
			foundKeluargaEnabled = true
		}
		if spec.Name == "Media" && spec.Enabled {
			t.Fatalf("legacy share Media without allowedUsers must not be enabled in SMB sync")
		}
	}
	if !foundKeluargaEnabled {
		t.Fatalf("expected Keluarga share enabled in SMBSync payload: %+v", fake.lastSynced)
	}

	// Update share users.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/shares", strings.NewReader(`{"action":"update-users","id":"`+added.ID+`","allowedUsers":["viewer1","admin1"]}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	sharesH(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update-users failed: %d %s", rec.Code, rec.Body.String())
	}

	// Explicit manual sync endpoint.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/storage/shares/sync", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	syncH(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("shares/sync failed: %d %s", rec.Code, rec.Body.String())
	}

	// Setup state rejects viewer.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/setup/state", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: viewerCookie})
	setupH(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on setup state, got %d", rec.Code)
	}

	// Admin saves and reads back setup state.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup/state", strings.NewReader(`{"currentStep":3,"shareFolderName":"Keluarga","shareCreated":true}`))
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	setupH(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 saving setup state, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/setup/state", nil)
	req.AddCookie(&http.Cookie{Name: "kidea_session", Value: adminCookie})
	setupH(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"shareFolderName":"Keluarga"`) {
		t.Fatalf("expected persisted setup state, got %d: %s", rec.Code, rec.Body.String())
	}
}
