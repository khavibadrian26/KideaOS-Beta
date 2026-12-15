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

// Executor runs validated allowlisted privileged actions.
// Tests and --dry-run supply safe non-destructive implementations.
type Executor interface {
	Ping(ctx context.Context) (helperproto.PingData, error)
	PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error)
	Reboot(ctx context.Context) (helperproto.PowerResult, error)
	Shutdown(ctx context.Context) (helperproto.PowerResult, error)
	RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error)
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
