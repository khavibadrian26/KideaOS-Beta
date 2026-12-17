// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultSmbdPath      = "/usr/sbin/smbd"
	defaultSMBPasswdPath = "/usr/bin/smbpasswd"
	defaultPDBEditPath   = "/usr/bin/pdbedit"
	defaultTestparmPath  = "/usr/bin/testparm"
	defaultUseraddPath   = "/usr/sbin/useradd"
	defaultUserdelPath   = "/usr/sbin/userdel"
)

func (e *LinuxExecutor) nasRoot() string {
	if strings.TrimSpace(e.NASRoot) != "" {
		return e.NASRoot
	}
	return DefaultNASRoot
}

func (e *LinuxExecutor) smbConfPath() string {
	if strings.TrimSpace(e.SMBConfPath) != "" {
		return e.SMBConfPath
	}
	return DefaultSMBConfPath
}

func (e *LinuxExecutor) smbSharesPath() string {
	if strings.TrimSpace(e.SMBSharesPath) != "" {
		return e.SMBSharesPath
	}
	return DefaultSMBSharesPath
}

func (e *LinuxExecutor) smbUsersMapPath() string {
	if strings.TrimSpace(e.SMBUsersMapPath) != "" {
		return e.SMBUsersMapPath
	}
	return DefaultSMBUsersMapPath
}

func (e *LinuxExecutor) syncUsersMap(ctx context.Context, extraUsers []string) error {
	combined := append([]string(nil), e.listManagedSMBUsers(ctx)...)
	combined = append(combined, extraUsers...)
	rendered, err := RenderSMBUsersMap(combined)
	if err != nil {
		return err
	}
	return writeFileAtomic(e.smbUsersMapPath(), []byte(rendered), 0o644)
}

func checkExecBinary(configured, fallback string) (string, error) {
	p := strings.TrimSpace(configured)
	if p == "" {
		p = fallback
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("path binary harus absolut: %q", p)
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("binary tidak dapat dieksekusi: %s", p)
	}
	return p, nil
}

func runFixedCommand(ctx context.Context, bin string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = cleanEnv()
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func lookupKideaServiceUGID() (int, int, bool) {
	u, err := user.Lookup("kidea-svc")
	if err != nil {
		return 0, 0, false
	}
	uid, uerr := strconv.Atoi(u.Uid)
	gid, gerr := strconv.Atoi(u.Gid)
	if uerr != nil || gerr != nil {
		return 0, 0, false
	}
	return uid, gid, true
}

func (e *LinuxExecutor) listManagedSMBUsers(ctx context.Context) []string {
	pdbBin, err := checkExecBinary(e.PDBEditPath, defaultPDBEditPath)
	if err != nil {
		return nil
	}
	out, err := runFixedCommand(ctx, pdbBin, "", "-L")
	if err != nil || out == "" {
		return nil
	}
	var users []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		account := line[:idx]
		if !strings.HasPrefix(account, SMBSystemUserPrefix) {
			continue
		}
		shortName := strings.TrimPrefix(account, SMBSystemUserPrefix)
		if helperproto.ValidateSMBUsername(shortName) == nil {
			users = append(users, shortName)
		}
	}
	return users
}

func (e *LinuxExecutor) SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error) {
	smbdBin, err := checkExecBinary(e.SmbdPath, defaultSmbdPath)
	if err != nil {
		return helperproto.SMBStatusData{
			Installed: false,
			Running:   false,
			Detail:    "Paket Samba (smbd) belum terpasang di sistem",
		}, nil
	}

	status := helperproto.SMBStatusData{
		Installed:  true,
		SmbdBinary: smbdBin,
	}

	if activeOut, actErr := e.runSystemctl(ctx, "is-active", "smbd.service"); actErr == nil && strings.TrimSpace(activeOut) == "active" {
		status.Running = true
	}

	if rawShares, rerr := os.ReadFile(e.smbSharesPath()); rerr == nil {
		status.ActiveShares = ParseActiveSMBShares(string(rawShares))
		status.ShareCount = len(status.ActiveShares)
	}

	status.SMBUsers = e.listManagedSMBUsers(ctx)
	if !status.Running {
		status.Detail = "Samba terpasang tetapi layanan smbd sedang tidak aktif"
	} else {
		status.Detail = fmt.Sprintf("Layanan smbd aktif dengan %d folder berbagi", status.ShareCount)
	}
	return status, nil
}

func (e *LinuxExecutor) SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error) {
	if _, err := checkExecBinary(e.SmbdPath, defaultSmbdPath); err != nil {
		return helperproto.SMBSyncResult{}, errors.New("layanan Samba (smbd) belum terpasang di sistem")
	}
	testparmBin, err := checkExecBinary(e.TestparmPath, defaultTestparmPath)
	if err != nil {
		return helperproto.SMBSyncResult{}, errors.New("alat validasi Samba (testparm) tidak tersedia di sistem")
	}

	rendered, applied, err := RenderSMBConfig(e.nasRoot(), params.Shares)
	if err != nil {
		return helperproto.SMBSyncResult{}, err
	}

	// Ensure enabled share directories exist beneath nasRoot before testparm/reload.
	uid, gid, hasSvc := lookupKideaServiceUGID()
	for _, s := range params.Shares {
		if !s.Enabled {
			continue
		}
		targetPath, perr := ResolveSafeNASSubpath(e.nasRoot(), s.Path)
		if perr != nil {
			return helperproto.SMBSyncResult{}, perr
		}
		if _, statErr := os.Stat(targetPath); os.IsNotExist(statErr) {
			if mkErr := os.MkdirAll(targetPath, 0o770); mkErr != nil {
				return helperproto.SMBSyncResult{}, fmt.Errorf("gagal membuat direktori share %s: %w", targetPath, mkErr)
			}
			if hasSvc && os.Geteuid() == 0 {
				_ = os.Chown(targetPath, uid, gid)
			}
		}
	}

	mainConfPath := e.smbConfPath()
	sharesConfPath := e.smbSharesPath()
	usersMapPath := e.smbUsersMapPath()

	var shareUsers []string
	for _, s := range params.Shares {
		if s.Enabled {
			shareUsers = append(shareUsers, s.AllowedUsers...)
		}
	}
	if err := e.syncUsersMap(ctx, shareUsers); err != nil {
		return helperproto.SMBSyncResult{}, fmt.Errorf("gagal menulis %s: %w", usersMapPath, err)
	}

	prevMainBytes, err := os.ReadFile(mainConfPath)
	hadPrevMain := err == nil
	if err != nil && !os.IsNotExist(err) {
		return helperproto.SMBSyncResult{}, fmt.Errorf("gagal membaca %s: %w", mainConfPath, err)
	}
	prevSharesBytes, err := os.ReadFile(sharesConfPath)
	hadPrevShares := err == nil
	if err != nil && !os.IsNotExist(err) {
		return helperproto.SMBSyncResult{}, fmt.Errorf("gagal membaca %s: %w", sharesConfPath, err)
	}

	nextMain := MergeMainSMBConf(string(prevMainBytes), hadPrevMain, sharesConfPath, usersMapPath)
	if !hadPrevMain || nextMain != string(prevMainBytes) {
		if err := writeFileAtomic(mainConfPath, []byte(nextMain), 0o644); err != nil {
			return helperproto.SMBSyncResult{}, fmt.Errorf("gagal menulis %s: %w", mainConfPath, err)
		}
	}

	if err := writeFileAtomic(sharesConfPath, []byte(rendered), 0o644); err != nil {
		if hadPrevMain && nextMain != string(prevMainBytes) {
			_ = writeFileAtomic(mainConfPath, prevMainBytes, 0o644)
		}
		return helperproto.SMBSyncResult{}, fmt.Errorf("gagal menulis %s: %w", sharesConfPath, err)
	}

	if out, terr := runFixedCommand(ctx, testparmBin, "", "-s", mainConfPath); terr != nil {
		if hadPrevShares {
			_ = writeFileAtomic(sharesConfPath, prevSharesBytes, 0o644)
		} else {
			_ = os.Remove(sharesConfPath)
		}
		if hadPrevMain && nextMain != string(prevMainBytes) {
			_ = writeFileAtomic(mainConfPath, prevMainBytes, 0o644)
		}
		return helperproto.SMBSyncResult{}, fmt.Errorf("validasi konfigurasi Samba (testparm) gagal: %v (%s)", terr, out)
	}

	if _, rerr := e.runSystemctl(ctx, "reload-or-restart", "smbd.service"); rerr != nil {
		return helperproto.SMBSyncResult{}, fmt.Errorf("konfigurasi tersimpan tetapi gagal menerapkan ke smbd.service: %w", rerr)
	}

	return helperproto.SMBSyncResult{
		AppliedShares: applied,
		Reloaded:      true,
		Detail:        fmt.Sprintf("%d share SMB aktif diterapkan ke Samba", len(applied)),
	}, nil
}

func (e *LinuxExecutor) SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error) {
	if err := helperproto.ValidateSMBUserSetParams(&params); err != nil {
		return helperproto.SMBUserResult{}, err
	}
	sysUser, err := SMBSystemUser(params.Username)
	if err != nil {
		return helperproto.SMBUserResult{}, err
	}

	smbpasswdBin, err := checkExecBinary(e.SMBPasswdPath, defaultSMBPasswdPath)
	if err != nil {
		return helperproto.SMBUserResult{}, errors.New("binary smbpasswd tidak tersedia (paket Samba belum terpasang)")
	}
	useraddBin, err := checkExecBinary(e.UseraddPath, defaultUseraddPath)
	if err != nil {
		return helperproto.SMBUserResult{}, errors.New("binary useradd tidak tersedia di sistem")
	}

	if _, lookupErr := user.Lookup(sysUser); lookupErr != nil {
		if out, uerr := runFixedCommand(ctx, useraddBin, "", "--system", "--no-create-home", "--shell", "/usr/sbin/nologin", "--comment", "KIDEA-SMB", sysUser); uerr != nil {
			return helperproto.SMBUserResult{}, fmt.Errorf("gagal menyiapkan akun sistem SMB untuk %s: %v (%s)", params.Username, uerr, out)
		}
	}

	// Pass password strictly over stdin (-s), never CLI args or logs.
	stdinPayload := params.Password + "\n" + params.Password + "\n"
	if out, serr := runFixedCommand(ctx, smbpasswdBin, stdinPayload, "-a", "-s", sysUser); serr != nil {
		sanitizedOut := strings.ReplaceAll(out, params.Password, "[REDACTED]")
		return helperproto.SMBUserResult{}, fmt.Errorf("gagal mengatur kata sandi SMB untuk %s: %v (%s)", params.Username, serr, sanitizedOut)
	}
	if out, eerr := runFixedCommand(ctx, smbpasswdBin, "", "-e", sysUser); eerr != nil {
		return helperproto.SMBUserResult{}, fmt.Errorf("gagal mengaktifkan akun SMB untuk %s: %v (%s)", params.Username, eerr, out)
	}
	if err := e.syncUsersMap(ctx, []string{params.Username}); err != nil {
		return helperproto.SMBUserResult{}, fmt.Errorf("akun SMB diaktifkan tetapi gagal memperbarui peta pengguna Samba: %w", err)
	}

	return helperproto.SMBUserResult{
		Username: params.Username,
		Detail:   fmt.Sprintf("Akses SMB diaktifkan untuk pengguna %s (%s)", params.Username, sysUser),
	}, nil
}

func (e *LinuxExecutor) SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error) {
	if err := helperproto.ValidateSMBUserRemoveParams(&params); err != nil {
		return helperproto.SMBUserResult{}, err
	}
	sysUser, err := SMBSystemUser(params.Username)
	if err != nil {
		return helperproto.SMBUserResult{}, err
	}
	if !strings.HasPrefix(sysUser, SMBSystemUserPrefix) {
		return helperproto.SMBUserResult{}, errors.New("penghapusan diizinkan hanya untuk akun terkelola KIDEA SMB")
	}

	if smbpasswdBin, berr := checkExecBinary(e.SMBPasswdPath, defaultSMBPasswdPath); berr == nil {
		_, _ = runFixedCommand(ctx, smbpasswdBin, "", "-x", sysUser)
	}
	if _, lookupErr := user.Lookup(sysUser); lookupErr == nil {
		if userdelBin, derr := checkExecBinary(e.UserdelPath, defaultUserdelPath); derr == nil {
			if out, uerr := runFixedCommand(ctx, userdelBin, "", sysUser); uerr != nil {
				return helperproto.SMBUserResult{}, fmt.Errorf("gagal menghapus akun sistem SMB %s: %v (%s)", params.Username, uerr, out)
			}
		}
	}
	if _, err := checkExecBinary(e.SmbdPath, defaultSmbdPath); err == nil {
		if merr := e.syncUsersMap(ctx, nil); merr != nil {
			return helperproto.SMBUserResult{}, fmt.Errorf("akun SMB dihapus tetapi gagal memperbarui peta pengguna Samba: %w", merr)
		}
	}

	return helperproto.SMBUserResult{
		Username: params.Username,
		Removed:  true,
		Detail:   fmt.Sprintf("Akses SMB dicabut untuk pengguna %s", params.Username),
	}, nil
}
