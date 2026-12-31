// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"fmt"
	"kidead/internal/helperproto"
	"kidead/internal/sysupdate"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type linuxServiceController struct {
	exec          *LinuxExecutor
	readyFilePath string
}

func (c *linuxServiceController) RestartKidead(ctx context.Context) error {
	_, err := c.exec.runSystemctl(ctx, "restart", "kidead.service")
	return err
}

func (c *linuxServiceController) readSystemdKideadState(ctx context.Context) (activeState, subState string, mainPID int, err error) {
	out, err := c.exec.runSystemctl(ctx, "show", "-p", "ActiveState", "-p", "SubState", "-p", "MainPID", "--value", "kidead.service")
	if err != nil {
		return "", "", 0, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return "", "", 0, fmt.Errorf("keluaran systemctl show tidak lengkap: %q", out)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(lines[2]))
	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), pid, nil
}

// WaitKideadHealthy verifies kidead.service is active/running AND wrote a fresh
// daemon-ready.json marker matching MainPID and expectedVersion after cutoverUnixNano.
// Uses only systemd D-Bus/AF_UNIX and filesystem reads so RestrictAddressFamilies=AF_UNIX AF_NETLINK stays intact.
func (c *linuxServiceController) WaitKideadHealthy(ctx context.Context, cutoverUnixNano int64, expectedVersion string) error {
	deadline := time.Now().Add(20 * time.Second)
	stableHits := 0
	var lastErr error

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return fmt.Errorf("pemeriksaan kesehatan kidead timeout: %w", ctx.Err())
		default:
		}

		active, sub, pid, err := c.readSystemdKideadState(ctx)
		if err != nil {
			lastErr = err
			stableHits = 0
		} else if active != "active" || sub != "running" || pid <= 0 {
			lastErr = fmt.Errorf("kidead.service belum aktif stabil (ActiveState=%s SubState=%s MainPID=%d)", active, sub, pid)
			stableHits = 0
		} else {
			marker, merr := sysupdate.ReadDaemonReadyMarker(c.readyFilePath)
			if merr != nil {
				lastErr = fmt.Errorf("daemon-ready.json belum terbaca: %w", merr)
				stableHits = 0
			} else if marker.ReadyAtUnixNano < cutoverUnixNano {
				lastErr = fmt.Errorf("daemon-ready.json masih dari sesi sebelum cutover")
				stableHits = 0
			} else if marker.PID != pid {
				lastErr = fmt.Errorf("PID daemon-ready.json (%d) tidak cocok dengan MainPID (%d)", marker.PID, pid)
				stableHits = 0
			} else if expectedVersion != "" && marker.Version != expectedVersion {
				lastErr = fmt.Errorf("versi daemon (%s) tidak cocok dengan target (%s)", marker.Version, expectedVersion)
				stableHits = 0
			} else {
				stableHits++
				if stableHits >= 2 {
					return nil
				}
			}
		}
		time.Sleep(1500 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("kidead.service gagal mencapai status sehat dalam 20 detik")
	}
	return lastErr
}

func (c *linuxServiceController) ScheduleHelperRestart() {
	bin, err := c.exec.systemctl()
	if err != nil {
		return
	}
	go func() {
		time.Sleep(1 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "restart", "kidea-helper.service")
		cmd.Env = cleanEnv()
		if out, rerr := cmd.CombinedOutput(); rerr != nil {
			fmt.Fprintf(os.Stderr, "kidea-helper: gagal self-restart pasca update: %v (%s)\n", rerr, strings.TrimSpace(string(out)))
		}
	}()
}

func (e *LinuxExecutor) updateCoordinator() *UpdateCoordinator {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.updater == nil {
		layout := DefaultInstallLayout(e.AppsDir)
		e.updater = NewUpdateCoordinator(layout, &linuxServiceController{
			exec:          e,
			readyFilePath: layout.ReadyFilePath,
		})
	}
	return e.updater
}

func (e *LinuxExecutor) SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error) {
	return e.updateCoordinator().Status(), nil
}

func (e *LinuxExecutor) SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error) {
	return e.updateCoordinator().PrepareAndScheduleApply(params, false)
}

func (e *LinuxExecutor) SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error) {
	return e.updateCoordinator().PrepareAndScheduleRollback(false)
}
