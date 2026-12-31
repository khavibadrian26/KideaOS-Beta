// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"fmt"
	"kidead/internal/buildinfo"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const defaultSystemctlPath = "/usr/bin/systemctl"

// LinuxExecutor executes fixed allowlisted actions with cleaned environment and no shell.
type LinuxExecutor struct {
	SystemctlPath    string
	PowerDelay       time.Duration
	ServiceSelfDelay time.Duration
	NASRoot          string
	SMBConfPath      string
	SMBSharesPath    string
	SMBUsersMapPath  string
	SmbdPath         string
	SMBPasswdPath    string
	PDBEditPath      string
	TestparmPath     string
	UseraddPath      string
	UserdelPath      string
	SmartctlPath     string
	LsblkPath        string
	MountPath        string
	UmountPath       string
	TailscalePath    string
	AppsDir          string
	DockerPath       string
	DisableDocker    bool

	mu             sync.Mutex
	powerScheduled bool
	updater        *UpdateCoordinator
}

func NewLinuxExecutor() *LinuxExecutor {
	return NewLinuxExecutorWithNASRoot(DefaultNASRoot)
}

func NewLinuxExecutorWithNASRoot(nasRoot string) *LinuxExecutor {
	return NewLinuxExecutorWithOptions(nasRoot, DefaultAppsDir, false)
}

func NewLinuxExecutorWithOptions(nasRoot, appsDir string, disableDocker bool) *LinuxExecutor {
	if strings.TrimSpace(nasRoot) == "" {
		nasRoot = DefaultNASRoot
	}
	if strings.TrimSpace(appsDir) == "" {
		appsDir = DefaultAppsDir
	}
	return &LinuxExecutor{
		SystemctlPath:    defaultSystemctlPath,
		PowerDelay:       2 * time.Second,
		ServiceSelfDelay: 1 * time.Second,
		NASRoot:          nasRoot,
		SMBConfPath:      DefaultSMBConfPath,
		SMBSharesPath:    DefaultSMBSharesPath,
		SMBUsersMapPath:  DefaultSMBUsersMapPath,
		SmbdPath:         defaultSmbdPath,
		SMBPasswdPath:    defaultSMBPasswdPath,
		PDBEditPath:      defaultPDBEditPath,
		TestparmPath:     defaultTestparmPath,
		UseraddPath:      defaultUseraddPath,
		UserdelPath:      defaultUserdelPath,
		AppsDir:          appsDir,
		DisableDocker:    disableDocker,
	}
}

func (e *LinuxExecutor) systemctl() (string, error) {
	p := e.SystemctlPath
	if p == "" {
		p = defaultSystemctlPath
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("path systemctl harus absolut: %q", p)
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("binary systemctl tidak tersedia di %s: %w", p, err)
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("binary systemctl tidak dapat dieksekusi: %s", p)
	}
	return p, nil
}

func cleanEnv() []string {
	return []string{
		"PATH=/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
	}
}

func (e *LinuxExecutor) runSystemctl(ctx context.Context, args ...string) (string, error) {
	bin, err := e.systemctl()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = cleanEnv()
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg != "" {
			return msg, fmt.Errorf("systemctl %s gagal: %w (%s)", strings.Join(args, " "), err, msg)
		}
		return msg, fmt.Errorf("systemctl %s gagal: %w", strings.Join(args, " "), err)
	}
	return msg, nil
}

func (e *LinuxExecutor) Ping(ctx context.Context) (helperproto.PingData, error) {
	return helperproto.PingData{
		Version:    buildinfo.Version,
		Commit:     buildinfo.Commit,
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func readLinuxUptimeSeconds() uint64 {
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) > 0 {
			if secs, err := strconv.ParseFloat(fields[0], 64); err == nil && secs >= 0 {
				return uint64(secs)
			}
		}
	}
	var si unix.Sysinfo_t
	if err := unix.Sysinfo(&si); err == nil && si.Uptime >= 0 {
		return uint64(si.Uptime)
	}
	return 0
}

func (e *LinuxExecutor) PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error) {
	euid := os.Geteuid()
	return helperproto.PrivilegedInfoData{
		Version:       buildinfo.Version,
		Commit:        buildinfo.Commit,
		UptimeSeconds: readLinuxUptimeSeconds(),
		RunningAsRoot: euid == 0,
		EffectiveUID:  euid,
	}, nil
}

func (e *LinuxExecutor) schedulePower(action, subcmd string) (helperproto.PowerResult, error) {
	bin, err := e.systemctl()
	if err != nil {
		return helperproto.PowerResult{}, err
	}
	delay := e.PowerDelay
	if delay <= 0 {
		delay = 2 * time.Second
	}

	e.mu.Lock()
	if e.powerScheduled {
		e.mu.Unlock()
		return helperproto.PowerResult{}, fmt.Errorf("aksi daya sistem sudah sedang dijadwalkan")
	}
	e.powerScheduled = true
	e.mu.Unlock()

	go func() {
		time.Sleep(delay)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, subcmd)
		cmd.Env = cleanEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			e.mu.Lock()
			e.powerScheduled = false
			e.mu.Unlock()
			fmt.Fprintf(os.Stderr, "kidea-helper: gagal menjalankan %s %s: %v (%s)\n", bin, subcmd, err, strings.TrimSpace(string(out)))
		}
	}()

	return helperproto.PowerResult{
		Action:       action,
		Scheduled:    true,
		DelaySeconds: int(delay.Seconds()),
	}, nil
}

func (e *LinuxExecutor) Reboot(ctx context.Context) (helperproto.PowerResult, error) {
	return e.schedulePower("reboot", "reboot")
}

func (e *LinuxExecutor) Shutdown(ctx context.Context) (helperproto.PowerResult, error) {
	return e.schedulePower("shutdown", "poweroff")
}

func (e *LinuxExecutor) RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error) {
	unitName, err := ResolveSystemdUnit(unit)
	if err != nil {
		return helperproto.ServiceRestartResult{}, err
	}

	loadState, err := e.runSystemctl(ctx, "show", "-p", "LoadState", "--value", unitName)
	if err != nil {
		return helperproto.ServiceRestartResult{}, err
	}
	if loadState == "" || loadState == "not-found" || loadState == "masked" {
		return helperproto.ServiceRestartResult{}, fmt.Errorf("layanan %s (%s) tidak terpasang di sistem (%s)", unit, unitName, loadState)
	}

	// kidead serves the HTTP response back to the browser; delay self-restart briefly.
	if unit == helperproto.UnitKidead {
		bin, err := e.systemctl()
		if err != nil {
			return helperproto.ServiceRestartResult{}, err
		}
		delay := e.ServiceSelfDelay
		if delay <= 0 {
			delay = 1 * time.Second
		}
		go func() {
			time.Sleep(delay)
			rctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(rctx, bin, "restart", unitName)
			cmd.Env = cleanEnv()
			if out, rerr := cmd.CombinedOutput(); rerr != nil {
				fmt.Fprintf(os.Stderr, "kidea-helper: gagal restart %s: %v (%s)\n", unitName, rerr, strings.TrimSpace(string(out)))
			}
		}()
		return helperproto.ServiceRestartResult{
			Unit:      unit,
			Restarted: true,
			Scheduled: true,
		}, nil
	}

	if _, err := e.runSystemctl(ctx, "restart", unitName); err != nil {
		return helperproto.ServiceRestartResult{}, err
	}
	return helperproto.ServiceRestartResult{
		Unit:      unit,
		Restarted: true,
		Scheduled: false,
	}, nil
}
