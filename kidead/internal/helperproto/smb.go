// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"
)

const (
	ActionSMBStatus     = "smb.status"
	ActionSMBSync       = "smb.sync"
	ActionSMBUserSet    = "smb.user.set"
	ActionSMBUserRemove = "smb.user.remove"

	MaxSMBShares       = 32
	MaxSMBAllowedUsers = 32
	MaxSMBUsernameLen  = 22 // "kidea-smb-" (10) + 22 = 32 chars (Linux useradd limit)
	MinSMBPasswordLen  = 8
	MaxSMBPasswordLen  = 128
)

var reservedShareNames = map[string]struct{}{
	"global":   {},
	"homes":    {},
	"printers": {},
	"ipc$":     {},
	"print$":   {},
	"admin$":   {},
	"c$":       {},
	"d$":       {},
	"netlogon": {},
	"sysvol":   {},
}

var reservedSMBUsernames = map[string]struct{}{
	"root":            {},
	"daemon":          {},
	"bin":             {},
	"sys":             {},
	"sync":            {},
	"games":           {},
	"man":             {},
	"lp":              {},
	"mail":            {},
	"news":            {},
	"uucp":            {},
	"proxy":           {},
	"www-data":        {},
	"backup":          {},
	"list":            {},
	"irc":             {},
	"_apt":            {},
	"nobody":          {},
	"systemd-network": {},
	"systemd-resolve": {},
	"messagebus":      {},
	"sshd":            {},
	"avahi":           {},
	"kidea-svc":       {},
	"guest":           {},
}

// SMBShareSpec describes one SMB share managed by kidea-helper.
type SMBShareSpec struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Access       string   `json:"access"`
	Enabled      bool     `json:"enabled"`
	AllowedUsers []string `json:"allowedUsers"`
	Comment      string   `json:"comment,omitempty"`
}

// SMBSyncParams holds the full desired SMB share set for smb.sync.
type SMBSyncParams struct {
	Shares []SMBShareSpec `json:"shares"`
}

// SMBUserSetParams holds credentials for smb.user.set.
// Password is sent strictly over stdin to smbpasswd and never logged.
type SMBUserSetParams struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// SMBUserRemoveParams holds the username for smb.user.remove.
type SMBUserRemoveParams struct {
	Username string `json:"username"`
}

// SMBStatusData describes live Samba service and managed share state.
type SMBStatusData struct {
	Installed    bool     `json:"installed"`
	Running      bool     `json:"running"`
	SmbdBinary   string   `json:"smbdBinary,omitempty"`
	ShareCount   int      `json:"shareCount"`
	ActiveShares []string `json:"activeShares,omitempty"`
	SMBUsers     []string `json:"smbUsers,omitempty"`
	Detail       string   `json:"detail,omitempty"`
}

// SMBSyncResult describes the outcome of applying kidea-shares.conf.
type SMBSyncResult struct {
	AppliedShares []string `json:"appliedShares"`
	Reloaded      bool     `json:"reloaded"`
	Detail        string   `json:"detail,omitempty"`
}

// SMBUserResult describes the outcome of smb.user.set or smb.user.remove.
type SMBUserResult struct {
	Username string `json:"username"`
	Removed  bool   `json:"removed,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// ValidateSMBUsername verifies that a KIDEA username can safely map to kidea-smb-<user>.
func ValidateSMBUsername(username string) error {
	if len(username) < 2 || len(username) > MaxSMBUsernameLen {
		return fmt.Errorf("panjang nama pengguna SMB harus 2-%d karakter", MaxSMBUsernameLen)
	}
	if strings.Contains(username, "..") || strings.HasPrefix(username, "kidea-smb-") {
		return errors.New("nama pengguna SMB tidak diizinkan")
	}
	if _, bad := reservedSMBUsernames[strings.ToLower(username)]; bad {
		return fmt.Errorf("nama pengguna %q dicadangkan oleh sistem", username)
	}
	for i := 0; i < len(username); i++ {
		c := username[i]
		if i == 0 {
			if c < 'a' || c > 'z' {
				return errors.New("nama pengguna SMB harus diawali huruf kecil a-z")
			}
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			continue
		}
		return fmt.Errorf("karakter tidak valid pada nama pengguna SMB %q", username)
	}
	return nil
}

// ValidateSMBShareName enforces a safe SMB section header and Windows/macOS share name.
func ValidateSMBShareName(name string) error {
	if len(name) == 0 || len(name) > 64 {
		return errors.New("nama share SMB harus 1-64 karakter")
	}
	if strings.TrimSpace(name) != name {
		return errors.New("nama share SMB tidak boleh diawali atau diakhiri spasi")
	}
	if strings.Contains(name, "..") || name[0] == '.' || name[0] == '-' {
		return errors.New("nama share SMB tidak valid")
	}
	if _, reserved := reservedShareNames[strings.ToLower(name)]; reserved {
		return fmt.Errorf("nama share %q dicadangkan oleh Samba/Windows", name)
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == ' ' || r == '.' || r == '_' || r == '-' {
			continue
		}
		return fmt.Errorf("nama share mengandung karakter terlarang %q", r)
	}
	return nil
}

// ValidateSMBShareID checks a stable share identifier.
func ValidateSMBShareID(id string) error {
	if len(id) == 0 || len(id) > 64 {
		return errors.New("id share harus 1-64 karakter")
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return fmt.Errorf("id share mengandung karakter tidak valid %q", c)
	}
	return nil
}

// ValidateSMBSharePath validates a virtual NAS subpath without traversal or control characters.
func ValidateSMBSharePath(p string) error {
	if len(p) == 0 || len(p) > 512 {
		return errors.New("path share harus 1-512 karakter")
	}
	if strings.ContainsAny(p, `\;|$`+"`") {
		return errors.New("path share mengandung karakter terlarang")
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return errors.New("path share tidak boleh mengandung karakter kontrol")
		}
	}
	parts := strings.Split(p, "/")
	for _, seg := range parts {
		if seg == ".." || seg == "." {
			return errors.New("path share tidak boleh mengandung traversal '.' atau '..'")
		}
	}
	cleaned := path.Clean("/" + p)
	if cleaned == "/" || cleaned == "" {
		return errors.New("path share tidak boleh menunjuk ke root NAS '/'")
	}
	return nil
}

// ValidateSMBShareAccess checks allowed access strings.
func ValidateSMBShareAccess(access string) error {
	if access == "Read/Write" || access == "Read-Only" {
		return nil
	}
	return fmt.Errorf("access share harus 'Read/Write' atau 'Read-Only', bukan %q", access)
}

// ValidateSMBComment ensures single-line safe Samba comment values.
func ValidateSMBComment(comment string) error {
	if len(comment) > 128 {
		return errors.New("komentar share maksimal 128 karakter")
	}
	if strings.ContainsAny(comment, "[]\r\n") {
		return errors.New("komentar share mengandung karakter terlarang")
	}
	for _, r := range comment {
		if unicode.IsControl(r) {
			return errors.New("komentar share tidak boleh mengandung karakter kontrol")
		}
	}
	return nil
}

// ValidateSMBPassword checks password constraints before forwarding to smbpasswd stdin.
func ValidateSMBPassword(password string) error {
	if len(password) < MinSMBPasswordLen || len(password) > MaxSMBPasswordLen {
		return fmt.Errorf("kata sandi SMB harus %d-%d karakter", MinSMBPasswordLen, MaxSMBPasswordLen)
	}
	for _, r := range password {
		if r == 0 || r == '\r' || r == '\n' {
			return errors.New("kata sandi SMB tidak boleh mengandung NUL atau baris baru")
		}
	}
	return nil
}

// ValidateSMBSyncParams validates the complete desired share slice.
func ValidateSMBSyncParams(p *SMBSyncParams) error {
	if p == nil || p.Shares == nil {
		return errors.New("parameter 'shares' wajib berupa daftar untuk smb.sync")
	}
	if len(p.Shares) > MaxSMBShares {
		return fmt.Errorf("jumlah share melebihi batas maksimal %d", MaxSMBShares)
	}
	seenNames := make(map[string]struct{}, len(p.Shares))
	for i, s := range p.Shares {
		if err := ValidateSMBShareID(s.ID); err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		if err := ValidateSMBShareName(s.Name); err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		lowerName := strings.ToLower(s.Name)
		if _, dup := seenNames[lowerName]; dup {
			return fmt.Errorf("nama share SMB duplikat: %q", s.Name)
		}
		seenNames[lowerName] = struct{}{}
		if err := ValidateSMBSharePath(s.Path); err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		if err := ValidateSMBShareAccess(s.Access); err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		if err := ValidateSMBComment(s.Comment); err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		if len(s.AllowedUsers) > MaxSMBAllowedUsers {
			return fmt.Errorf("shares[%d]: jumlah allowedUsers melebihi batas %d", i, MaxSMBAllowedUsers)
		}
		for _, u := range s.AllowedUsers {
			if err := ValidateSMBUsername(u); err != nil {
				return fmt.Errorf("shares[%d].allowedUsers: %w", i, err)
			}
		}
		if s.Enabled && len(s.AllowedUsers) == 0 {
			return fmt.Errorf("shares[%d] (%q): share aktif wajib memiliki minimal satu pengguna yang diizinkan", i, s.Name)
		}
	}
	return nil
}

// ValidateSMBUserSetParams validates smb.user.set payload.
func ValidateSMBUserSetParams(p *SMBUserSetParams) error {
	if p == nil {
		return errors.New("parameter smb.user.set wajib diisi")
	}
	if err := ValidateSMBUsername(p.Username); err != nil {
		return err
	}
	return ValidateSMBPassword(p.Password)
}

// ValidateSMBUserRemoveParams validates smb.user.remove payload.
func ValidateSMBUserRemoveParams(p *SMBUserRemoveParams) error {
	if p == nil {
		return errors.New("parameter smb.user.remove wajib diisi")
	}
	return ValidateSMBUsername(p.Username)
}
