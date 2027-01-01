// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (e *LinuxExecutor) nfsExportsPath() string {
	return DefaultNFSExportsFile
}

func (e *LinuxExecutor) NFSStatus(ctx context.Context) (helperproto.NFSStatusData, error) {
	exportfsBin, err := exec.LookPath("exportfs")
	if err != nil {
		return helperproto.NFSStatusData{
			Installed: false,
			Running:   false,
			Detail:    "nfs-kernel-server / exportfs belum terpasang di host ini",
		}, nil
	}

	running := false
	for _, unit := range []string{"nfs-server.service", "nfs-kernel-server.service"} {
		if err := exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", unit).Run(); err == nil {
			running = true
			break
		}
	}

	var active []string
	out, outErr := exec.CommandContext(ctx, exportfsBin, "-s").Output()
	if outErr == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) > 0 {
				active = append(active, fields[0])
			}
		}
	}

	detail := "NFS server terpasang tetapi layanan nfs-server belum aktif"
	if running {
		detail = fmt.Sprintf("NFS server aktif dengan %d ekspor terdaftar", len(active))
	}
	return helperproto.NFSStatusData{
		Installed:     true,
		Running:       running,
		ExportCount:   len(active),
		ActiveExports: active,
		Detail:        detail,
	}, nil
}

func (e *LinuxExecutor) NFSSync(ctx context.Context, params helperproto.NFSSyncParams) (helperproto.NFSSyncResult, error) {
	if err := helperproto.ValidateNFSSyncParams(&params); err != nil {
		return helperproto.NFSSyncResult{}, err
	}
	exportfsBin, err := exec.LookPath("exportfs")
	if err != nil {
		return helperproto.NFSSyncResult{}, errors.New("nfs-kernel-server belum terpasang di host Linux ini (pasang paket nfs-kernel-server)")
	}

	rendered, applied, err := RenderNFSExports(e.nasRoot(), params.Exports)
	if err != nil {
		return helperproto.NFSSyncResult{}, err
	}

	// Ensure export target directories exist beneath nasRoot.
	for _, ex := range params.Exports {
		if !ex.Enabled || len(ex.AllowedClients) == 0 {
			continue
		}
		targetPath, err := ResolveSafeNASSubpath(e.nasRoot(), ex.Path)
		if err != nil {
			return helperproto.NFSSyncResult{}, err
		}
		if err := os.MkdirAll(targetPath, 0o755); err != nil {
			return helperproto.NFSSyncResult{}, fmt.Errorf("gagal menyiapkan direktori ekspor NFS %s: %w", ex.Path, err)
		}
	}

	exportsFile := e.nfsExportsPath()
	if err := os.MkdirAll(filepath.Dir(exportsFile), 0o755); err != nil {
		return helperproto.NFSSyncResult{}, fmt.Errorf("gagal membuat %s: %w", filepath.Dir(exportsFile), err)
	}
	tmp := exportsFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(rendered), 0o644); err != nil {
		return helperproto.NFSSyncResult{}, fmt.Errorf("gagal menulis konfigurasi NFS sementara: %w", err)
	}
	if err := os.Rename(tmp, exportsFile); err != nil {
		_ = os.Remove(tmp)
		return helperproto.NFSSyncResult{}, fmt.Errorf("gagal menerapkan konfigurasi NFS: %w", err)
	}

	cmdOut, err := exec.CommandContext(ctx, exportfsBin, "-ra").CombinedOutput()
	if err != nil {
		return helperproto.NFSSyncResult{}, fmt.Errorf("exportfs -ra gagal: %s (%w)", strings.TrimSpace(string(cmdOut)), err)
	}

	return helperproto.NFSSyncResult{
		AppliedCount:  len(applied),
		ActiveExports: applied,
		Reloaded:      true,
		Detail:        fmt.Sprintf("%d ekspor NFS diterapkan dan dimuat ulang via exportfs -ra", len(applied)),
	}, nil
}

// verifyDevicesSafeForPool ensures none of the target devices is mounted or holds the OS root/boot filesystem.
func verifyDevicesSafeForPool(ctx context.Context, devices []string) error {
	raw, err := exec.CommandContext(ctx, "lsblk", "--json", "--paths", "--output", "NAME,MOUNTPOINTS,FSTYPE,PKNAME").Output()
	if err != nil {
		return fmt.Errorf("gagal memeriksa topologi disk via lsblk: %w", err)
	}
	type blkNode struct {
		Name        string    `json:"name"`
		Mountpoints []string  `json:"mountpoints"`
		FSType      string    `json:"fstype"`
		Children    []blkNode `json:"children"`
	}
	var parsed struct {
		Blockdevices []blkNode `json:"blockdevices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("gagal membaca output lsblk: %w", err)
	}

	var hasMount func(blkNode) (string, bool)
	hasMount = func(n blkNode) (string, bool) {
		for _, mp := range n.Mountpoints {
			if strings.TrimSpace(mp) != "" {
				return mp, true
			}
		}
		for _, ch := range n.Children {
			if mp, ok := hasMount(ch); ok {
				return mp, true
			}
		}
		return "", false
	}

	byName := make(map[string]blkNode)
	for _, d := range parsed.Blockdevices {
		byName[d.Name] = d
	}
	for _, dev := range devices {
		node, ok := byName[dev]
		if !ok {
			return fmt.Errorf("disk fisik %s tidak ditemukan di host", dev)
		}
		if mp, mounted := hasMount(node); mounted {
			return fmt.Errorf("disk %s sedang dipakai/ter-mount di %q — tidak diizinkan untuk pembuatan pool", dev, mp)
		}
	}
	return nil
}

func (e *LinuxExecutor) PoolCreate(ctx context.Context, params helperproto.PoolCreateParams) (helperproto.PoolActionResult, error) {
	if err := helperproto.ValidatePoolCreateParams(params); err != nil {
		return helperproto.PoolActionResult{}, err
	}
	mdadmBin, err := exec.LookPath("mdadm")
	if err != nil {
		return helperproto.PoolActionResult{}, errors.New("mdadm belum terpasang di host ini (pasang paket mdadm untuk membuat RAID multi-disk)")
	}
	fs := strings.ToLower(strings.TrimSpace(params.Filesystem))
	mkfsBinName := "mkfs.ext4"
	if fs == "btrfs" {
		mkfsBinName = "mkfs.btrfs"
	}
	mkfsBin, err := exec.LookPath(mkfsBinName)
	if err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("%s tidak ditemukan di host ini", mkfsBinName)
	}

	if err := verifyDevicesSafeForPool(ctx, params.Devices); err != nil {
		return helperproto.PoolActionResult{}, err
	}

	poolName := strings.TrimSpace(params.Name)
	arrayDev := "/dev/md/" + poolName
	level := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(params.RaidLevel)), "raid")

	args := []string{
		"--create", arrayDev,
		"--run",
		"--force",
		"--level=" + level,
		fmt.Sprintf("--raid-devices=%d", len(params.Devices)),
	}
	args = append(args, params.Devices...)
	if out, err := exec.CommandContext(ctx, mdadmBin, args...).CombinedOutput(); err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("mdadm --create gagal: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	mkfsArgs := []string{"-F", "-L", poolName, arrayDev}
	if fs == "btrfs" {
		mkfsArgs = []string{"-f", "-L", poolName, arrayDev}
	}
	if out, err := exec.CommandContext(ctx, mkfsBin, mkfsArgs...).CombinedOutput(); err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("%s gagal: %s (%w)", mkfsBinName, strings.TrimSpace(string(out)), err)
	}

	mountPath := filepath.Join(helperproto.DefaultPoolMountRoot, poolName)
	if err := os.MkdirAll(mountPath, 0o755); err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("gagal membuat titik mount %s: %w", mountPath, err)
	}
	if out, err := exec.CommandContext(ctx, "mount", arrayDev, mountPath).CombinedOutput(); err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("gagal mount pool ke %s: %s (%w)", mountPath, strings.TrimSpace(string(out)), err)
	}

	return helperproto.PoolActionResult{
		Name:        poolName,
		ArrayDevice: arrayDev,
		MountPath:   mountPath,
		RaidLevel:   strings.ToUpper(params.RaidLevel),
		Filesystem:  fs,
		Detail:      fmt.Sprintf("Storage pool %s (%s/%s, %d disk) berhasil dibuat dan ter-mount di %s", poolName, strings.ToUpper(params.RaidLevel), fs, len(params.Devices), mountPath),
	}, nil
}

func (e *LinuxExecutor) PoolReplaceDisk(ctx context.Context, params helperproto.PoolReplaceDiskParams) (helperproto.PoolActionResult, error) {
	if err := helperproto.ValidatePoolReplaceDiskParams(params); err != nil {
		return helperproto.PoolActionResult{}, err
	}
	mdadmBin, err := exec.LookPath("mdadm")
	if err != nil {
		return helperproto.PoolActionResult{}, errors.New("mdadm belum terpasang di host ini")
	}
	if err := verifyDevicesSafeForPool(ctx, []string{params.AddDevice}); err != nil {
		return helperproto.PoolActionResult{}, err
	}

	arrayDev := strings.TrimSpace(params.ArrayDevice)
	if rem := strings.TrimSpace(params.RemoveDevice); rem != "" {
		_ = exec.CommandContext(ctx, mdadmBin, arrayDev, "--fail", rem).Run()
		_ = exec.CommandContext(ctx, mdadmBin, arrayDev, "--remove", rem).Run()
	}
	if out, err := exec.CommandContext(ctx, mdadmBin, arrayDev, "--add", strings.TrimSpace(params.AddDevice)).CombinedOutput(); err != nil {
		return helperproto.PoolActionResult{}, fmt.Errorf("mdadm --add gagal: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	return helperproto.PoolActionResult{
		ArrayDevice: arrayDev,
		Detail:      fmt.Sprintf("Disk %s berhasil ditambahkan ke array %s — proses rebuild dimulai otomatis", params.AddDevice, arrayDev),
	}, nil
}
