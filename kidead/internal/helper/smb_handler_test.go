// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"encoding/json"
	"kidead/internal/helperproto"
	"strings"
	"testing"
)

func (f *fakeExecutor) SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error) {
	f.record(helperproto.ActionSMBStatus)
	return helperproto.SMBStatusData{
		Installed:    true,
		Running:      true,
		ShareCount:   1,
		ActiveShares: []string{"Keluarga"},
		SMBUsers:     []string{"admin"},
	}, nil
}

func (f *fakeExecutor) SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error) {
	f.record(helperproto.ActionSMBSync)
	applied := make([]string, 0, len(params.Shares))
	for _, s := range params.Shares {
		if s.Enabled {
			applied = append(applied, s.Name)
		}
	}
	return helperproto.SMBSyncResult{
		AppliedShares: applied,
		Reloaded:      true,
	}, nil
}

func (f *fakeExecutor) SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error) {
	f.record(helperproto.ActionSMBUserSet)
	return helperproto.SMBUserResult{Username: params.Username}, nil
}

func (f *fakeExecutor) SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error) {
	f.record(helperproto.ActionSMBUserRemove)
	return helperproto.SMBUserResult{Username: params.Username, Removed: true}, nil
}

func (f *fakeExecutor) DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error) {
	f.record(helperproto.ActionDiskSMART)
	healthy := true
	temp := 34
	return helperproto.DiskSMARTData{
		Device:       params.Device,
		Available:    true,
		Healthy:      &healthy,
		Status:       "healthy",
		TemperatureC: &temp,
		Model:        "FakeSMARTDisk",
	}, nil
}

func (f *fakeExecutor) USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error) {
	f.record(helperproto.ActionUSBMount)
	label := params.Label
	if label == "" {
		label = params.Device
	}
	return helperproto.USBMountResult{
		Device:     params.Device,
		MountPoint: helperproto.DefaultUSBMountRoot + "/" + label,
		Filesystem: "exfat",
		Mounted:    true,
	}, nil
}

func (f *fakeExecutor) USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error) {
	f.record(helperproto.ActionUSBUnmount)
	return helperproto.USBUnmountResult{
		MountPoint: params.MountPoint,
		Unmounted:  true,
	}, nil
}

func (f *fakeExecutor) TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error) {
	f.record(helperproto.ActionTailscaleStatus)
	return helperproto.TailscaleStatusData{
		Installed:    true,
		Running:      true,
		LoggedIn:     true,
		BackendState: "Running",
		SelfIP:       "100.64.0.12",
		SelfIPs:      []string{"100.64.0.12"},
		DNSName:      "kidea-nas.tail0001.ts.net",
		TailnetName:  "demo.ts.net",
	}, nil
}

func (f *fakeExecutor) TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error) {
	f.record(helperproto.ActionTailscaleUp)
	return helperproto.TailscaleActionResult{
		Connected:    true,
		BackendState: "Running",
		SelfIP:       "100.64.0.12",
		DNSName:      "kidea-nas.tail0001.ts.net",
		Detail:       "Terhubung (fakeExecutor)",
	}, nil
}

func (f *fakeExecutor) TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error) {
	f.record(helperproto.ActionTailscaleDown)
	return helperproto.TailscaleActionResult{
		Connected:    false,
		BackendState: "Stopped",
		Detail:       "Terputus (fakeExecutor)",
	}, nil
}

func (f *fakeExecutor) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	f.record(helperproto.ActionAppDockerStatus)
	return helperproto.AppDockerStatusData{
		DockerAvailable:  true,
		ComposeAvailable: true,
		Containers: []helperproto.DockerContainerInfo{
			{Name: "kidea-demo-web-1", Image: "nginx:1.27", State: "running", Status: "Up 2 minutes"},
		},
	}, nil
}

func (f *fakeExecutor) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	f.record(helperproto.ActionAppComposeExec)
	return helperproto.AppComposeExecResult{
		AppID:     params.AppID,
		Operation: params.Operation,
		ExitCode:  0,
		Output:    "ok (fakeExecutor)",
	}, nil
}

func (f *fakeExecutor) SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error) {
	f.record(helperproto.ActionSystemUpdateStatus)
	return helperproto.SystemUpdateStatusData{State: "idle"}, nil
}

func (f *fakeExecutor) SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error) {
	f.record(helperproto.ActionSystemUpdateApply)
	return helperproto.SystemUpdateActionResult{Action: "upgrade", TargetVersion: params.TargetVersion, Scheduled: true, DelaySeconds: 1}, nil
}

func (f *fakeExecutor) SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error) {
	f.record(helperproto.ActionSystemUpdateRollback)
	return helperproto.SystemUpdateActionResult{Action: "rollback", TargetVersion: "0.5.0-beta.1", Scheduled: true, DelaySeconds: 1}, nil
}

func (f *fakeExecutor) NFSStatus(ctx context.Context) (helperproto.NFSStatusData, error) {
	f.record(helperproto.ActionNFSStatus)
	return helperproto.NFSStatusData{Installed: true, Running: true, ExportCount: 1, Detail: "aktif (fakeExecutor)"}, nil
}

func (f *fakeExecutor) NFSSync(ctx context.Context, params helperproto.NFSSyncParams) (helperproto.NFSSyncResult, error) {
	f.record(helperproto.ActionNFSSync)
	return helperproto.NFSSyncResult{AppliedCount: len(params.Exports), Reloaded: true, Detail: "ok (fakeExecutor)"}, nil
}

func (f *fakeExecutor) PoolCreate(ctx context.Context, params helperproto.PoolCreateParams) (helperproto.PoolActionResult, error) {
	f.record(helperproto.ActionPoolCreate)
	return helperproto.PoolActionResult{Name: params.Name, ArrayDevice: "/dev/md/" + params.Name, MountPath: helperproto.DefaultPoolMountRoot + "/" + params.Name, RaidLevel: params.RaidLevel, Filesystem: params.Filesystem, Detail: "ok (fakeExecutor)"}, nil
}

func (f *fakeExecutor) PoolReplaceDisk(ctx context.Context, params helperproto.PoolReplaceDiskParams) (helperproto.PoolActionResult, error) {
	f.record(helperproto.ActionPoolReplaceDisk)
	return helperproto.PoolActionResult{ArrayDevice: params.ArrayDevice, Detail: "ok (fakeExecutor)"}, nil
}

func runHandlerRoundTrip(t *testing.T, exec Executor, dryRun bool, payload string) (helperproto.Response, []AuditEntry) {
	t.Helper()
	audit := &fakeAuditLogger{}
	h := NewHandler(HandlerConfig{
		AllowedUIDs: map[uint32]bool{1000: true},
		CredGetter:  fakeCredGetter{cred: PeerCred{UID: 1000, PID: 4242}},
		Executor:    exec,
		Audit:       audit,
		DryRun:      dryRun,
	})
	resp, ok := sendHalfCloseRequest(t, h, payload)
	if !ok {
		t.Fatalf("expected JSON response from handler for payload %s", payload)
	}
	return resp, audit.Snapshot()
}

func TestHandlerSMBActionsAndAuditRedaction(t *testing.T) {
	exec := &fakeExecutor{}

	resp, entries := runHandlerRoundTrip(t, exec, false, `{"action":"smb.status"}`)
	if !resp.OK {
		t.Fatalf("smb.status failed: %s", resp.Error)
	}
	var st helperproto.SMBStatusData
	if err := json.Unmarshal(resp.Data, &st); err != nil || !st.Installed || !st.Running {
		t.Fatalf("unexpected smb.status data: %s (%v)", string(resp.Data), err)
	}

	syncPayload := `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Keluarga","path":"/Keluarga","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`
	resp, _ = runHandlerRoundTrip(t, exec, false, syncPayload)
	if !resp.OK {
		t.Fatalf("smb.sync failed: %s", resp.Error)
	}

	secret := "SuperSecretSamba!99"
	setPayload := `{"action":"smb.user.set","params":{"username":"admin","password":"` + secret + `"}}`
	resp, entries = runHandlerRoundTrip(t, exec, false, setPayload)
	if !resp.OK {
		t.Fatalf("smb.user.set failed: %s", resp.Error)
	}
	if len(entries) != 1 || entries[0].ParamSummary != "username=admin" || strings.Contains(entries[0].ParamSummary+entries[0].Error, secret) {
		t.Fatalf("password leaked into audit log: %+v", entries)
	}

	resp, _ = runHandlerRoundTrip(t, exec, false, `{"action":"smb.user.remove","params":{"username":"admin"}}`)
	if !resp.OK {
		t.Fatalf("smb.user.remove failed: %s", resp.Error)
	}

	// DryRunExecutor validates RenderSMBConfig without touching /etc/samba.
	dry := &DryRunExecutor{}
	resp, _ = runHandlerRoundTrip(t, dry, true, syncPayload)
	if !resp.OK {
		t.Fatalf("dry-run smb.sync failed: %s", resp.Error)
	}
	if _, err := dry.SMBStatus(context.Background()); err != nil {
		t.Fatalf("dry-run SMBStatus failed: %v", err)
	}
	if _, err := dry.SMBRemoveUser(context.Background(), helperproto.SMBUserRemoveParams{Username: "admin"}); err != nil {
		t.Fatalf("dry-run SMBRemoveUser failed: %v", err)
	}
}
