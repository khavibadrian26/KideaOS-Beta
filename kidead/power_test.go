// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"kidead/internal/auth"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeHelperClient struct {
	mu           sync.Mutex
	calls        []string
	pingErr      error
	rebootErr    error
	shutdownErr  error
	restartErr   error
	smbStatus    helperproto.SMBStatusData
	smbStatusErr error
	smbSyncErr   error
	smbUserErr   error
	lastSynced   []helperproto.SMBShareSpec
	smbUsersSet  map[string]string
}

func (f *fakeHelperClient) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeHelperClient) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeHelperClient) Available(ctx context.Context) bool {
	return f.pingErr == nil
}

func (f *fakeHelperClient) Ping(ctx context.Context) (helperproto.PingData, error) {
	f.record("ping")
	if f.pingErr != nil {
		return helperproto.PingData{}, f.pingErr
	}
	return helperproto.PingData{Version: "0.3.0", Commit: "test", ServerTime: "2026-12-15T00:00:00Z"}, nil
}

func (f *fakeHelperClient) PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error) {
	f.record("privileged")
	return helperproto.PrivilegedInfoData{Version: "0.3.0", Commit: "test"}, nil
}

func (f *fakeHelperClient) Reboot(ctx context.Context) (helperproto.PowerResult, error) {
	f.record("reboot")
	if f.rebootErr != nil {
		return helperproto.PowerResult{}, f.rebootErr
	}
	return helperproto.PowerResult{Action: "reboot", Scheduled: true, DelaySeconds: 2}, nil
}

func (f *fakeHelperClient) Shutdown(ctx context.Context) (helperproto.PowerResult, error) {
	f.record("shutdown")
	if f.shutdownErr != nil {
		return helperproto.PowerResult{}, f.shutdownErr
	}
	return helperproto.PowerResult{Action: "shutdown", Scheduled: true, DelaySeconds: 2}, nil
}

func (f *fakeHelperClient) RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error) {
	f.record("restart-service:" + unit)
	if f.restartErr != nil {
		return helperproto.ServiceRestartResult{}, f.restartErr
	}
	return helperproto.ServiceRestartResult{Unit: unit, Restarted: true, Scheduled: unit == helperproto.UnitKidead}, nil
}

func (f *fakeHelperClient) SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error) {
	f.record("smb.status")
	if f.smbStatusErr != nil {
		return helperproto.SMBStatusData{}, f.smbStatusErr
	}
	return f.smbStatus, nil
}

func (f *fakeHelperClient) SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error) {
	f.record("smb.sync")
	if f.smbSyncErr != nil {
		return helperproto.SMBSyncResult{}, f.smbSyncErr
	}
	f.mu.Lock()
	f.lastSynced = append([]helperproto.SMBShareSpec(nil), params.Shares...)
	applied := make([]string, 0, len(params.Shares))
	for _, s := range params.Shares {
		if s.Enabled {
			applied = append(applied, s.Name)
		}
	}
	f.mu.Unlock()
	return helperproto.SMBSyncResult{AppliedShares: applied, Reloaded: true}, nil
}

func (f *fakeHelperClient) SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error) {
	f.record("smb.user.set:" + params.Username)
	if f.smbUserErr != nil {
		return helperproto.SMBUserResult{}, f.smbUserErr
	}
	f.mu.Lock()
	if f.smbUsersSet == nil {
		f.smbUsersSet = make(map[string]string)
	}
	f.smbUsersSet[params.Username] = params.Password
	f.mu.Unlock()
	return helperproto.SMBUserResult{Username: params.Username}, nil
}

func (f *fakeHelperClient) SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error) {
	f.record("smb.user.remove:" + params.Username)
	if f.smbUserErr != nil {
		return helperproto.SMBUserResult{}, f.smbUserErr
	}
	f.mu.Lock()
	delete(f.smbUsersSet, params.Username)
	f.mu.Unlock()
	return helperproto.SMBUserResult{Username: params.Username, Removed: true}, nil
}

func (f *fakeHelperClient) DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error) {
	f.record("disk.smart:" + params.Device)
	return helperproto.DiskSMARTData{Device: params.Device, Available: false, Status: "unavailable"}, nil
}

func (f *fakeHelperClient) USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error) {
	f.record("disk.usb.mount:" + params.Device)
	return helperproto.USBMountResult{Device: params.Device, MountPoint: "/mnt/kidea-usb/" + params.Device, Filesystem: "exfat", Mounted: true}, nil
}

func (f *fakeHelperClient) USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error) {
	f.record("disk.usb.unmount:" + params.MountPoint)
	return helperproto.USBUnmountResult{MountPoint: params.MountPoint, Unmounted: true}, nil
}

func (f *fakeHelperClient) TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error) {
	f.record("remote.tailscale.status")
	return helperproto.TailscaleStatusData{Installed: false, BackendState: "NotInstalled"}, nil
}

func (f *fakeHelperClient) TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error) {
	f.record("remote.tailscale.up")
	return helperproto.TailscaleActionResult{Connected: true, BackendState: "Running", SelfIP: "100.64.0.12"}, nil
}

func (f *fakeHelperClient) TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error) {
	f.record("remote.tailscale.down")
	return helperproto.TailscaleActionResult{Connected: false, BackendState: "Stopped"}, nil
}

func (f *fakeHelperClient) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	f.record("app.docker.status")
	return helperproto.AppDockerStatusData{DockerAvailable: false, ComposeAvailable: false}, nil
}

func (f *fakeHelperClient) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	f.record("app.compose.exec")
	return helperproto.AppComposeExecResult{AppID: params.AppID, Operation: params.Operation, ExitCode: 0}, nil
}

func (f *fakeHelperClient) SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error) {
	f.record("system.update.status")
	return helperproto.SystemUpdateStatusData{State: "idle"}, nil
}

func (f *fakeHelperClient) SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error) {
	f.record("system.update.apply")
	return helperproto.SystemUpdateActionResult{Action: "upgrade", TargetVersion: params.TargetVersion, Scheduled: true, DelaySeconds: 1}, nil
}

func (f *fakeHelperClient) SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error) {
	f.record("system.update.rollback")
	return helperproto.SystemUpdateActionResult{Action: "rollback", TargetVersion: "0.5.0-beta.1", Scheduled: true, DelaySeconds: 1}, nil
}

func (f *fakeHelperClient) NFSStatus(ctx context.Context) (helperproto.NFSStatusData, error) {
	f.record("nfs.status")
	return helperproto.NFSStatusData{Installed: true, Running: true, ExportCount: 0, Detail: "aktif (fake)"}, nil
}

func (f *fakeHelperClient) NFSSync(ctx context.Context, params helperproto.NFSSyncParams) (helperproto.NFSSyncResult, error) {
	f.record("nfs.sync")
	return helperproto.NFSSyncResult{AppliedCount: len(params.Exports), Reloaded: true, Detail: "ok (fake)"}, nil
}

func (f *fakeHelperClient) PoolCreate(ctx context.Context, params helperproto.PoolCreateParams) (helperproto.PoolActionResult, error) {
	f.record("storage.pool.create:" + params.Name)
	return helperproto.PoolActionResult{Name: params.Name, ArrayDevice: "/dev/md/" + params.Name, MountPath: helperproto.DefaultPoolMountRoot + "/" + params.Name, RaidLevel: params.RaidLevel, Filesystem: params.Filesystem, Detail: "ok (fake)"}, nil
}

func (f *fakeHelperClient) PoolReplaceDisk(ctx context.Context, params helperproto.PoolReplaceDiskParams) (helperproto.PoolActionResult, error) {
	f.record("storage.pool.replace:" + params.ArrayDevice)
	return helperproto.PoolActionResult{ArrayDevice: params.ArrayDevice, Detail: "ok (fake)"}, nil
}

func setupPowerTestAuth(t *testing.T) (*auth.Manager, string, string) {
	t.Helper()
	mgr, err := auth.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	mgr.ConfigureRateLimit(3, 5*time.Minute, 0)

	if err := mgr.Activate(mgr.SetupCode(), "admin1", "AdminPass9"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.CreateUser("viewer1", "Viewer", "viewer", "ViewerPass9"); err != nil {
		t.Fatal(err)
	}
	adminTok, _, err := mgr.Login("admin1", "AdminPass9")
	if err != nil {
		t.Fatal(err)
	}
	viewerTok, _, err := mgr.Login("viewer1", "ViewerPass9")
	if err != nil {
		t.Fatal(err)
	}
	return mgr, adminTok, viewerTok
}

func doPowerReq(handler http.HandlerFunc, method, token, body string) *httptest.ResponseRecorder {
	var rBody *bytes.Reader
	if body != "" {
		rBody = bytes.NewReader([]byte(body))
	} else {
		rBody = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "/api/system/power", rBody)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "kidea_session", Value: token})
	}
	rr := httptest.NewRecorder()
	handler(rr, req)
	return rr
}

func TestPowerEndpointAuthAndReauth(t *testing.T) {
	mgr, adminTok, viewerTok := setupPowerTestAuth(t)
	fake := &fakeHelperClient{}
	var logs []string
	h := newPowerHandler(mgr, fake, func(level, source, message string) {
		logs = append(logs, fmt.Sprintf("[%s] %s: %s", level, source, message))
	})

	// 1. Unauthenticated must fail 401.
	if rr := doPowerReq(h, http.MethodPost, "", `{"action":"reboot","password":"AdminPass9"}`); rr.Code != 401 {
		t.Fatalf("expected 401 unauthenticated, got %d", rr.Code)
	}

	// 2. Viewer (non-admin) must fail 403 on GET & POST.
	if rr := doPowerReq(h, http.MethodGet, viewerTok, ""); rr.Code != 403 {
		t.Fatalf("expected 403 viewer GET, got %d", rr.Code)
	}
	if rr := doPowerReq(h, http.MethodPost, viewerTok, `{"action":"reboot","password":"ViewerPass9"}`); rr.Code != 403 {
		t.Fatalf("expected 403 viewer POST, got %d", rr.Code)
	}

	// 3. Schema validation rejects unknown field, bad unit, bad action.
	for _, bad := range []string{
		`{"action":"reboot","password":"AdminPass9","extra":true}`,
		`{"action":"shell","password":"AdminPass9"}`,
		`{"action":"restart-service","unit":"kidead;id","password":"AdminPass9"}`,
		`{"action":"reboot","unit":"kidead","password":"AdminPass9"}`,
	} {
		if rr := doPowerReq(h, http.MethodPost, adminTok, bad); rr.Code != 400 {
			t.Fatalf("expected 400 for %s, got %d (%s)", bad, rr.Code, rr.Body.String())
		}
	}

	// 4. Correct admin GET reports available=true.
	if rr := doPowerReq(h, http.MethodGet, adminTok, ""); rr.Code != 200 || !strings.Contains(rr.Body.String(), `"available":true`) {
		t.Fatalf("expected available=true GET, got %d %s", rr.Code, rr.Body.String())
	}

	// 5. Wrong password returns 401 and triggers rate limit after 3 tries without invoking helper.
	for i := 0; i < 3; i++ {
		rr := doPowerReq(h, http.MethodPost, adminTok, `{"action":"reboot","password":"WrongSecretPassword!"}`)
		if rr.Code != 401 {
			t.Fatalf("attempt %d expected 401, got %d", i+1, rr.Code)
		}
	}
	if rr := doPowerReq(h, http.MethodPost, adminTok, `{"action":"reboot","password":"AdminPass9"}`); rr.Code != 429 {
		t.Fatalf("expected 429 rate limited on 4th attempt, got %d (%s)", rr.Code, rr.Body.String())
	}
	for _, c := range fake.Calls() {
		if c != "ping" {
			t.Fatalf("helper action must not execute when re-auth fails or rate-limited, got %v", fake.Calls())
		}
	}
	for _, entry := range logs {
		if strings.Contains(entry, "WrongSecretPassword") || strings.Contains(entry, "AdminPass9") {
			t.Fatalf("audit/op log must never contain password text: %s", entry)
		}
	}
}

func TestPowerEndpointSuccessAndUnavailable(t *testing.T) {
	mgr, adminTok, _ := setupPowerTestAuth(t)
	fake := &fakeHelperClient{}
	h := newPowerHandler(mgr, fake, nil)

	cases := []struct {
		body     string
		wantCall string
	}{
		{`{"action":"reboot","password":"AdminPass9"}`, "reboot"},
		{`{"action":"shutdown","password":"AdminPass9"}`, "shutdown"},
		{`{"action":"restart-service","password":"AdminPass9"}`, "restart-service:kidead"},
		{`{"action":"restart-service","unit":"smbd","password":"AdminPass9"}`, "restart-service:smbd"},
	}

	for _, tc := range cases {
		rr := doPowerReq(h, http.MethodPost, adminTok, tc.body)
		if rr.Code != 200 {
			t.Fatalf("body %s expected 200, got %d (%s)", tc.body, rr.Code, rr.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out["ok"] != true {
			t.Fatalf("unexpected response: %s", rr.Body.String())
		}
	}

	calls := fake.Calls()
	if len(calls) != len(cases) {
		t.Fatalf("expected %d helper calls, got %v", len(cases), calls)
	}
	for i, tc := range cases {
		if calls[i] != tc.wantCall {
			t.Fatalf("call %d = %s, want %s", i, calls[i], tc.wantCall)
		}
	}

	// When helper is unavailable, GET reports available=false and POST returns 503.
	down := &fakeHelperClient{
		pingErr:   helperclient.ErrUnavailable,
		rebootErr: helperclient.ErrUnavailable,
	}
	hDown := newPowerHandler(mgr, down, nil)
	if rr := doPowerReq(hDown, http.MethodGet, adminTok, ""); rr.Code != 200 || !strings.Contains(rr.Body.String(), `"available":false`) {
		t.Fatalf("expected available=false, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := doPowerReq(hDown, http.MethodPost, adminTok, `{"action":"reboot","password":"AdminPass9"}`); rr.Code != 503 || !strings.Contains(rr.Body.String(), helperUnavailableMessage) {
		t.Fatalf("expected 503 helper unavailable message, got %d %s", rr.Code, rr.Body.String())
	}
}
