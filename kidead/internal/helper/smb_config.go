// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	DefaultNASRoot         = "/var/lib/kidea/nas-storage"
	DefaultSMBConfPath     = "/etc/samba/smb.conf"
	DefaultSMBSharesPath   = "/etc/samba/kidea-shares.conf"
	DefaultSMBUsersMapPath = "/etc/samba/kidea-users.map"
	SMBSystemUserPrefix    = "kidea-smb-"
)

// SMBSystemUser maps a validated KIDEA username to an isolated nologin SMB system user.
func SMBSystemUser(username string) (string, error) {
	if err := helperproto.ValidateSMBUsername(username); err != nil {
		return "", err
	}
	return SMBSystemUserPrefix + username, nil
}

// ResolveSafeNASSubpath resolves a virtual NAS share path strictly beneath nasRoot,
// rejecting path traversal, root '/', and symlink escapes.
func ResolveSafeNASSubpath(nasRoot, virtualPath string) (string, error) {
	if err := helperproto.ValidateSMBSharePath(virtualPath); err != nil {
		return "", err
	}
	rootTrim := strings.TrimSpace(nasRoot)
	if rootTrim == "" {
		rootTrim = DefaultNASRoot
	}
	absRoot, err := filepath.Abs(filepath.Clean(rootTrim))
	if err != nil {
		return "", fmt.Errorf("nasRoot tidak valid: %w", err)
	}

	cleaned := path.Clean("/" + virtualPath)
	relSlash := strings.TrimPrefix(cleaned, "/")
	if relSlash == "" || relSlash == "." {
		return "", errors.New("path share tidak boleh kosong atau '/'")
	}

	relNative := filepath.FromSlash(relSlash)
	absTarget, err := filepath.Abs(filepath.Join(absRoot, relNative))
	if err != nil {
		return "", fmt.Errorf("gagal menyelesaikan path share: %w", err)
	}

	relCheck, err := filepath.Rel(absRoot, absTarget)
	if err != nil || relCheck == "." || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", errors.New("path share keluar dari direktori NAS yang diizinkan")
	}

	// If nasRoot exists on disk, inspect existing segments to block symlink escapes.
	if info, err := os.Lstat(absRoot); err == nil {
		if !info.IsDir() {
			return "", errors.New("nasRoot bukan direktori")
		}
		evalRoot, err := filepath.EvalSymlinks(absRoot)
		if err != nil {
			return "", fmt.Errorf("gagal memverifikasi nasRoot: %w", err)
		}
		cur := absRoot
		for _, seg := range strings.Split(relSlash, "/") {
			if seg == "" {
				continue
			}
			cur = filepath.Join(cur, seg)
			segInfo, lerr := os.Lstat(cur)
			if os.IsNotExist(lerr) {
				break
			}
			if lerr != nil {
				return "", fmt.Errorf("gagal memeriksa direktori share %s: %w", cur, lerr)
			}
			if segInfo.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("symlink pada path share NAS (%s) tidak diizinkan", seg)
			}
			evalCur, eerr := filepath.EvalSymlinks(cur)
			if eerr != nil {
				return "", fmt.Errorf("gagal memeriksa target symlink %s: %w", cur, eerr)
			}
			relEval, rerr := filepath.Rel(evalRoot, evalCur)
			if rerr != nil || relEval == ".." || strings.HasPrefix(relEval, ".."+string(filepath.Separator)) {
				return "", errors.New("path share mengarah ke luar nasRoot")
			}
		}
	}

	return absTarget, nil
}

// RenderSMBConfig renders the hardened kidea-shares.conf content from validated shares.
func RenderSMBConfig(nasRoot string, shares []helperproto.SMBShareSpec) (string, []string, error) {
	if err := helperproto.ValidateSMBSyncParams(&helperproto.SMBSyncParams{Shares: shares}); err != nil {
		return "", nil, err
	}

	var sb strings.Builder
	sb.WriteString("# Managed by kidea-helper (KIDEA OS). Do not edit manually.\n")

	applied := make([]string, 0, len(shares))
	for _, s := range shares {
		if !s.Enabled {
			continue
		}
		targetPath, err := ResolveSafeNASSubpath(nasRoot, s.Path)
		if err != nil {
			return "", nil, fmt.Errorf("share %q: %w", s.Name, err)
		}

		userSet := make(map[string]struct{}, len(s.AllowedUsers))
		validUsers := make([]string, 0, len(s.AllowedUsers))
		for _, u := range s.AllowedUsers {
			sysUser, err := SMBSystemUser(u)
			if err != nil {
				return "", nil, fmt.Errorf("share %q: %w", s.Name, err)
			}
			if _, ok := userSet[sysUser]; ok {
				continue
			}
			userSet[sysUser] = struct{}{}
			validUsers = append(validUsers, sysUser)
		}
		sort.Strings(validUsers)

		readOnly := "no"
		if s.Access == "Read-Only" {
			readOnly = "yes"
		}
		comment := strings.TrimSpace(s.Comment)
		if comment == "" {
			comment = "KIDEA NAS Share"
		}

		sb.WriteString("\n[")
		sb.WriteString(s.Name)
		sb.WriteString("]\n")
		sb.WriteString("   comment = ")
		sb.WriteString(comment)
		sb.WriteString("\n")
		sb.WriteString("   path = ")
		sb.WriteString(targetPath)
		sb.WriteString("\n")
		sb.WriteString("   browseable = yes\n")
		sb.WriteString("   guest ok = no\n")
		sb.WriteString("   read only = ")
		sb.WriteString(readOnly)
		sb.WriteString("\n")
		sb.WriteString("   valid users = ")
		sb.WriteString(strings.Join(validUsers, " "))
		sb.WriteString("\n")
		sb.WriteString("   force user = kidea-svc\n")
		sb.WriteString("   force group = kidea-svc\n")
		sb.WriteString("   create mask = 0660\n")
		sb.WriteString("   directory mask = 0770\n")
		sb.WriteString("   follow symlinks = no\n")
		sb.WriteString("   wide links = no\n")

		applied = append(applied, s.Name)
	}

	return sb.String(), applied, nil
}

// ParseActiveSMBShares extracts Samba share section headers from kidea-shares.conf.
func ParseActiveSMBShares(content string) []string {
	var shares []string
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") && len(line) > 2 {
			name := strings.TrimSpace(line[1 : len(line)-1])
			if name != "" && !strings.EqualFold(name, "global") {
				shares = append(shares, name)
			}
		}
	}
	return shares
}

// RenderSMBUsersMap maps isolated kidea-smb-<user> accounts back to KIDEA usernames
// so users can sign in from Windows/macOS with their normal KIDEA username.
func RenderSMBUsersMap(usernames []string) (string, error) {
	seen := make(map[string]struct{}, len(usernames))
	clean := make([]string, 0, len(usernames))
	for _, u := range usernames {
		trimmed := strings.TrimSpace(u)
		if trimmed == "" {
			continue
		}
		if err := helperproto.ValidateSMBUsername(trimmed); err != nil {
			return "", err
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		clean = append(clean, trimmed)
	}
	sort.Strings(clean)

	var sb strings.Builder
	sb.WriteString("# Managed by kidea-helper (KIDEA OS). Do not edit manually.\n")
	for _, u := range clean {
		sb.WriteString(SMBSystemUserPrefix)
		sb.WriteString(u)
		sb.WriteString(" = ")
		sb.WriteString(u)
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}

// MergeMainSMBConf ensures smb.conf loads sharesIncludePath and usersMapPath safely
// inside [global] without duplicating directives.
func MergeMainSMBConf(existing string, hasExisting bool, sharesIncludePath, usersMapPath string) string {
	includeLine := "   include = " + sharesIncludePath
	usersMapLine := "   username map = " + usersMapPath
	if !hasExisting || strings.TrimSpace(existing) == "" {
		return strings.Join([]string{
			"# Managed base Samba configuration by kidea-helper (KIDEA OS)",
			"[global]",
			"   workgroup = WORKGROUP",
			"   server string = KIDEA NAS (%h)",
			"   server role = standalone server",
			"   map to guest = never",
			"   usershare max shares = 0",
			"   smb encrypt = desired",
			"   server min protocol = SMB2_10",
			"   disable netbios = yes",
			"   load printers = no",
			"   printing = bsd",
			"   printcap name = /dev/null",
			usersMapLine,
			includeLine,
			"",
		}, "\n")
	}

	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	includeNorm := strings.ToLower(strings.TrimSpace("include = " + sharesIncludePath))
	mapNorm := strings.ToLower(strings.TrimSpace("username map = " + usersMapPath))
	var hasInclude, hasUsersMap bool
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		normalized := strings.Join(strings.Fields(strings.ToLower(trimmed)), " ")
		if normalized == includeNorm {
			hasInclude = true
		}
		if normalized == mapNorm {
			hasUsersMap = true
		}
	}
	if hasInclude && hasUsersMap {
		return existing
	}

	var missing []string
	if !hasUsersMap {
		missing = append(missing, usersMapLine)
	}
	if !hasInclude {
		missing = append(missing, includeLine)
	}

	inGlobal := false
	insertIdx := -1
	for i, raw := range lines {
		t := strings.TrimSpace(raw)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			if inGlobal {
				insertIdx = i
				break
			}
			inGlobal = strings.EqualFold(t, "[global]")
		}
	}
	if inGlobal && insertIdx == -1 {
		insertIdx = len(lines)
	}

	if insertIdx >= 0 {
		out := make([]string, 0, len(lines)+len(missing))
		out = append(out, lines[:insertIdx]...)
		out = append(out, missing...)
		out = append(out, lines[insertIdx:]...)
		return strings.Join(out, "\n")
	}

	trimmedEnd := strings.TrimRight(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	return trimmedEnd + "\n\n[global]\n" + strings.Join(missing, "\n") + "\n"
}
