// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"fmt"
	"kidead/internal/buildinfo"
	"kidead/internal/helperproto"
	"os"
	"time"
)

// DefaultAppsDir is where kidead stores validated Compose stacks managed by kidea-helper.
const DefaultAppsDir = "/var/lib/kidea/apps"

// Executor runs validated allowlisted privileged actions.
// Tests and --dry-run supply safe non-destructive implementations.
type Executor interface {
	Ping(ctx context.Context) (helperproto.PingData, error)
	PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error)
	Reboot(ctx context.Context) (helperproto.PowerResult, error)
	Shutdown(ctx context.Context) (helperproto.PowerResult, error)
	RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error)
	SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error)
	SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error)
	SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error)
	SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error)
	DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error)
	USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error)
	USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error)
	TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error)
	TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error)
	TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error)
	AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error)
	AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error)
	SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error)
	SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error)
	SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error)
}

// ResolveSystemdUnit maps allowlisted short names to exact systemd unit names.
func ResolveSystemdUnit(unit string) (string, error) {
	switch unit {
	case helperproto.UnitKidead:
		return "kidead.service", nil
	case helperproto.UnitSmbd:
		return "smbd.service", nil
	default:
		return "", fmt.Errorf("unit tidak diizinkan: %q", unit)
	}
}

// DryRunExecutor simulates privileged actions without touching the host system.
type DryRunExecutor struct {
	Now func() time.Time
}

func (d *DryRunExecutor) currentTime() time.Time {
	if d != nil && d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *DryRunExecutor) Ping(ctx context.Context) (helperproto.PingData, error) {
	return helperproto.PingData{
		Version:    buildinfo.Version,
		Commit:     buildinfo.Commit,
		ServerTime: d.currentTime().UTC().Format(time.RFC3339),
	}, nil
}

func (d *DryRunExecutor) PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error) {
	euid := os.Geteuid()
	return helperproto.PrivilegedInfoData{
		Version:       buildinfo.Version,
		Commit:        buildinfo.Commit,
		UptimeSeconds: 0,
		RunningAsRoot: euid == 0,
		EffectiveUID:  euid,
	}, nil
}

func (d *DryRunExecutor) Reboot(ctx context.Context) (helperproto.PowerResult, error) {
	return helperproto.PowerResult{
		Action:       "reboot",
		Scheduled:    false,
		DelaySeconds: 2,
	}, nil
}

func (d *DryRunExecutor) Shutdown(ctx context.Context) (helperproto.PowerResult, error) {
	return helperproto.PowerResult{
		Action:       "shutdown",
		Scheduled:    false,
		DelaySeconds: 2,
	}, nil
}

func (d *DryRunExecutor) RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error) {
	if _, err := ResolveSystemdUnit(unit); err != nil {
		return helperproto.ServiceRestartResult{}, err
	}
	return helperproto.ServiceRestartResult{
		Unit:      unit,
		Restarted: false,
		Scheduled: false,
	}, nil
}

func (d *DryRunExecutor) SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error) {
	return helperproto.SMBStatusData{
		Installed: false,
		Running:   false,
		Detail:    "Mode dry-run helper (Samba host tidak diubah)",
	}, nil
}

func (d *DryRunExecutor) SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error) {
	_, applied, err := RenderSMBConfig(DefaultNASRoot, params.Shares)
	if err != nil {
		return helperproto.SMBSyncResult{}, err
	}
	return helperproto.SMBSyncResult{
		AppliedShares: applied,
		Reloaded:      false,
		Detail:        "dry-run: konfigurasi SMB tervalidasi tanpa menulis ke /etc/samba",
	}, nil
}

func (d *DryRunExecutor) SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error) {
	if err := helperproto.ValidateSMBUserSetParams(&params); err != nil {
		return helperproto.SMBUserResult{}, err
	}
	return helperproto.SMBUserResult{
		Username: params.Username,
		Detail:   "dry-run: akun SMB tidak ditulis ke sistem host",
	}, nil
}

func (d *DryRunExecutor) SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error) {
	if err := helperproto.ValidateSMBUserRemoveParams(&params); err != nil {
		return helperproto.SMBUserResult{}, err
	}
	return helperproto.SMBUserResult{
		Username: params.Username,
		Removed:  true,
		Detail:   "dry-run: penghapusan akun SMB disimulasikan",
	}, nil
}

func (d *DryRunExecutor) DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error) {
	if err := helperproto.ValidateBlockDeviceName(params.Device); err != nil {
		return helperproto.DiskSMARTData{}, err
	}
	return helperproto.DiskSMARTData{
		Device:    params.Device,
		Available: false,
		Status:    "unavailable",
		Detail:    "dry-run: pembacaan S.M.A.R.T tidak dijalankan terhadap disk fisik",
	}, nil
}

func (d *DryRunExecutor) USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error) {
	if err := helperproto.ValidateBlockDeviceName(params.Device); err != nil {
		return helperproto.USBMountResult{}, err
	}
	if err := helperproto.ValidateUSBLabel(params.Label); err != nil {
		return helperproto.USBMountResult{}, err
	}
	folder := params.Label
	if folder == "" {
		folder = params.Device
	}
	return helperproto.USBMountResult{
		Device:     params.Device,
		MountPoint: helperproto.DefaultUSBMountRoot + "/" + folder,
		Filesystem: "dry-run",
		Mounted:    false,
		Detail:     "dry-run: pemasangan USB disimulasikan tanpa menyentuh mount host",
	}, nil
}

func (d *DryRunExecutor) USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error) {
	if err := helperproto.ValidateUSBMountPoint(params.MountPoint); err != nil {
		return helperproto.USBUnmountResult{}, err
	}
	return helperproto.USBUnmountResult{
		MountPoint: params.MountPoint,
		Unmounted:  false,
		Detail:     "dry-run: pelepasan USB disimulasikan",
	}, nil
}

func (d *DryRunExecutor) TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error) {
	return helperproto.TailscaleStatusData{
		Installed:    false,
		BackendState: "NotInstalled",
		Detail:       "dry-run: pemeriksaan status Tailscale disimulasikan",
	}, nil
}

func (d *DryRunExecutor) TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error) {
	if err := helperproto.ValidateTailscaleUpParams(&params); err != nil {
		return helperproto.TailscaleActionResult{}, err
	}
	return helperproto.TailscaleActionResult{
		Connected:    false,
		BackendState: "DryRun",
		Detail:       "dry-run: penyambungan Tailscale disimulasikan tanpa mengubah host",
	}, nil
}

func (d *DryRunExecutor) TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error) {
	return helperproto.TailscaleActionResult{
		Connected:    false,
		BackendState: "Stopped",
		Detail:       "dry-run: pemutusan Tailscale disimulasikan",
	}, nil
}

func (d *DryRunExecutor) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	return helperproto.AppDockerStatusData{
		DockerAvailable:  false,
		ComposeAvailable: false,
		Detail:           "dry-run: pemeriksaan status Docker disimulasikan",
	}, nil
}

func (d *DryRunExecutor) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	if err := helperproto.ValidateAppComposeExecParams(params); err != nil {
		return helperproto.AppComposeExecResult{}, err
	}
	return helperproto.AppComposeExecResult{
		AppID:     params.AppID,
		Operation: params.Operation,
		ExitCode:  0,
		Output:    fmt.Sprintf("dry-run: operasi compose %s untuk %s disimulasikan", params.Operation, params.AppID),
	}, nil
}

func (d *DryRunExecutor) SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error) {
	return helperproto.SystemUpdateStatusData{
		RollbackAvailable:    false,
		ActiveReleaseVersion: buildinfo.Version,
		ActiveReleaseCommit:  buildinfo.Commit,
		State:                "idle",
		LastMessage:          "dry-run: pemeriksaan pembaruan sistem disimulasikan",
	}, nil
}

func (d *DryRunExecutor) SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error) {
	if err := helperproto.ValidateSystemUpdateApplyParams(params); err != nil {
		return helperproto.SystemUpdateActionResult{}, err
	}
	return helperproto.SystemUpdateActionResult{
		Action:          "upgrade",
		TargetVersion:   params.TargetVersion,
		PreviousVersion: buildinfo.Version,
		Scheduled:       false,
		DelaySeconds:    1,
		Detail:          fmt.Sprintf("dry-run: pemasangan paket %s (v%s) disimulasikan tanpa mengubah host", params.ArchiveName, params.TargetVersion),
	}, nil
}

func (d *DryRunExecutor) SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error) {
	return helperproto.SystemUpdateActionResult{
		Action:          "rollback",
		TargetVersion:   buildinfo.Version,
		PreviousVersion: buildinfo.Version,
		Scheduled:       false,
		DelaySeconds:    1,
		Detail:          "dry-run: rollback sistem disimulasikan tanpa mengubah host",
	}, nil
}
