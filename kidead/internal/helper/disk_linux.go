// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"bytes"
	"context"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func resolveAbsBinary(configured string, fallbacks ...string) (string, error) {
	candidates := make([]string, 0, 1+len(fallbacks))
	if strings.TrimSpace(configured) != "" {
		candidates = append(candidates, configured)
	} else {
		candidates = append(candidates, fallbacks...)
	}
	for _, p := range candidates {
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("path binary harus absolut: %q", p)
		}
		info, err := os.Stat(p)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("utilitas sistem tidak tersedia (%s)", strings.Join(candidates, ", "))
}

func resolveKideaServiceIDs() (int, int) {
	if u, err := user.Lookup("kidea-svc"); err == nil {
		uid, errU := strconv.Atoi(u.Uid)
		gid, errG := strconv.Atoi(u.Gid)
		if errU == nil && errG == nil {
			return uid, gid
		}
	}
	return os.Getuid(), os.Getgid()
}

func (e *LinuxExecutor) DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error) {
	if err := helperproto.ValidateBlockDeviceName(params.Device); err != nil {
		return helperproto.DiskSMARTData{}, err
	}
	bin, err := resolveAbsBinary(e.SmartctlPath, "/usr/sbin/smartctl", "/usr/bin/smartctl")
	if err != nil {
		return helperproto.DiskSMARTData{
			Device:    params.Device,
			Available: false,
			Status:    "unavailable",
			Detail:    "Paket smartmontools (smartctl) belum terpasang di sistem.",
		}, nil
	}

	devPath := "/dev/" + params.Device
	if _, statErr := os.Stat(devPath); statErr != nil {
		return helperproto.DiskSMARTData{
			Device:    params.Device,
			Available: false,
			Status:    "unavailable",
			Detail:    fmt.Sprintf("Perangkat blok %s tidak ditemukan.", devPath),
		}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "--json=c", "-i", "-A", "-H", devPath)
	cmd.Env = cleanEnv()
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	// smartctl sets non-zero bitmask flags even when returning valid diagnostic JSON.
	if stdout.Len() > 0 {
		parsed := ParseSmartctlJSON(params.Device, stdout.Bytes())
		if parsed.Available || parsed.Detail != "" {
			return parsed, nil
		}
	}
	detail := strings.TrimSpace(stderr.String())
	if detail == "" && runErr != nil {
		detail = runErr.Error()
	}
	return helperproto.DiskSMARTData{
		Device:    params.Device,
		Available: false,
		Status:    "unavailable",
		Detail:    detail,
	}, nil
}

// The helper runs in a private mount namespace under ProtectSystem=strict.
// Ask the service manager to create the mount where the daemon can see it.
func usbMountTool(configured, fallback string) (string, bool, error) {
	if _, err := os.Stat("/run/systemd/system"); err == nil && configured == "" {
		bin, err := resolveAbsBinary("", "/usr/bin/systemd-mount", "/bin/systemd-mount")
		return bin, true, err
	}
	bin, err := resolveAbsBinary(configured, "/usr/bin/"+fallback, "/bin/"+fallback)
	return bin, false, err
}

func prepareUSBBackupFolder(candidate ValidatedUSBMount) error {
	var expected, actual unix.Stat_t
	if err := unix.Stat(candidate.DevicePath, &expected); err != nil {
		return err
	}
	root, err := os.OpenRoot(candidate.MountPoint)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := unix.Fstat(int(dir.Fd()), &actual); err != nil || actual.Dev != expected.Rdev {
		return fmt.Errorf("volume belum terlihat pada titik pasang")
	}
	const folder = "kidea-backups"
	if err := root.Mkdir(folder, 0o700); err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	// Only a newly created directory may change owner. Preserve existing USB data.
	created, err := root.Open(folder)
	if err != nil {
		return err
	}
	defer created.Close()
	return created.Chown(resolveKideaServiceIDs())
}

func (e *LinuxExecutor) USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error) {
	lsblkBin, err := resolveAbsBinary(e.LsblkPath, "/usr/bin/lsblk", "/bin/lsblk")
	if err != nil {
		return helperproto.USBMountResult{}, err
	}
	mountBin, managed, err := usbMountTool(e.MountPath, "mount")
	if err != nil {
		return helperproto.USBMountResult{}, err
	}

	lsblkCmd := exec.CommandContext(ctx, lsblkBin, "--json", "--tree", "--bytes", "-o", "NAME,TYPE,TRAN,RM,HOTPLUG,FSTYPE,MOUNTPOINTS,PKNAME,LABEL")
	lsblkCmd.Env = cleanEnv()
	lsblkRaw, err := lsblkCmd.Output()
	if err != nil {
		return helperproto.USBMountResult{}, fmt.Errorf("gagal membaca daftar perangkat lsblk: %w", err)
	}

	candidate, err := ValidateUSBMountCandidate(lsblkRaw, params.Device, params.Label)
	if err != nil {
		return helperproto.USBMountResult{}, err
	}
	if candidate.AlreadyMounted {
		return helperproto.USBMountResult{
			Device:     candidate.Device,
			MountPoint: candidate.MountPoint,
			Filesystem: candidate.Filesystem,
			Mounted:    true,
			Detail:     "Drive USB sudah terpasang dan siap dipakai.",
		}, nil
	}

	if err := os.MkdirAll(helperproto.DefaultUSBMountRoot, 0o755); err != nil {
		return helperproto.USBMountResult{}, fmt.Errorf("gagal membuat direktori root USB: %w", err)
	}
	if st, err := os.Lstat(candidate.MountPoint); err == nil {
		if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
			return helperproto.USBMountResult{}, fmt.Errorf("target mountPoint tidak valid atau berupa symlink: %s", candidate.MountPoint)
		}
	} else if err := os.MkdirAll(candidate.MountPoint, 0o775); err != nil {
		return helperproto.USBMountResult{}, fmt.Errorf("gagal membuat folder mount USB: %w", err)
	}

	opts := "nosuid,nodev,noexec"
	switch candidate.Filesystem {
	case "vfat", "exfat", "ntfs", "ntfs3":
		uid, gid := resolveKideaServiceIDs()
		opts = fmt.Sprintf("nosuid,nodev,noexec,uid=%d,gid=%d,umask=0007", uid, gid)
	}

	args := []string{"-t", candidate.Filesystem, "-o", opts, candidate.DevicePath, candidate.MountPoint}
	if managed {
		args = append([]string{"--no-ask-password", "--collect", "--automount=no", "--fsck=no"}, args...)
	}
	mountCmd := exec.CommandContext(ctx, mountBin, args...)
	mountCmd.Env = cleanEnv()
	if out, err := mountCmd.CombinedOutput(); err != nil {
		_ = os.Remove(candidate.MountPoint)
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return helperproto.USBMountResult{}, fmt.Errorf("gagal memasang %s: %w (%s)", candidate.DevicePath, err, msg)
		}
		return helperproto.USBMountResult{}, fmt.Errorf("gagal memasang %s: %w", candidate.DevicePath, err)
	}

	detail := fmt.Sprintf("Drive USB %s (%s) terpasang di %s.", candidate.Device, candidate.Filesystem, candidate.MountPoint)
	switch candidate.Filesystem {
	case "ext4", "xfs", "btrfs":
		if err := prepareUSBBackupFolder(candidate); err != nil {
			detail += " Folder cadangan belum siap untuk penulisan: " + err.Error()
		}
	}
	return helperproto.USBMountResult{
		Device:     candidate.Device,
		MountPoint: candidate.MountPoint,
		Filesystem: candidate.Filesystem,
		Mounted:    true,
		Detail:     detail,
	}, nil
}

func (e *LinuxExecutor) USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error) {
	if err := helperproto.ValidateUSBMountPoint(params.MountPoint); err != nil {
		return helperproto.USBUnmountResult{}, err
	}
	umountBin, managed, err := usbMountTool(e.UmountPath, "umount")
	if err != nil {
		return helperproto.USBUnmountResult{}, err
	}
	st, err := os.Lstat(params.MountPoint)
	if err != nil {
		if os.IsNotExist(err) {
			return helperproto.USBUnmountResult{}, fmt.Errorf("titik pasang tidak ditemukan: %s", params.MountPoint)
		}
		return helperproto.USBUnmountResult{}, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return helperproto.USBUnmountResult{}, fmt.Errorf("titik pasang tidak valid: %s", params.MountPoint)
	}

	args := []string{params.MountPoint}
	if managed {
		args = []string{"--no-ask-password", "--umount", params.MountPoint}
	}
	cmd := exec.CommandContext(ctx, umountBin, args...)
	cmd.Env = cleanEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return helperproto.USBUnmountResult{}, fmt.Errorf("gagal melepas USB %s: %w (%s)", params.MountPoint, err, msg)
		}
		return helperproto.USBUnmountResult{}, fmt.Errorf("gagal melepas USB %s: %w", params.MountPoint, err)
	}

	_ = os.Remove(params.MountPoint)
	return helperproto.USBUnmountResult{
		MountPoint: params.MountPoint,
		Unmounted:  true,
		Detail:     fmt.Sprintf("Drive USB di %s berhasil dilepas dengan aman.", params.MountPoint),
	}, nil
}
