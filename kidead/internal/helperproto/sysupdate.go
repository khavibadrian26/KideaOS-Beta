// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"fmt"
	"strings"
)

const (
	ActionSystemUpdateStatus   = "system.update.status"
	ActionSystemUpdateApply    = "system.update.apply"
	ActionSystemUpdateRollback = "system.update.rollback"
)

// SystemUpdateApplyParams specifies a pre-staged, verified release archive inside UpdatesDir.
// Only a flat archive filename is accepted; path separators and traversal are strictly rejected.
type SystemUpdateApplyParams struct {
	ArchiveName    string `json:"archiveName"`
	ExpectedSHA256 string `json:"expectedSha256"`
	TargetVersion  string `json:"targetVersion"`
}

// SystemUpdateStatusData reports rollback slot availability and the outcome of the last OTA/rollback.
type SystemUpdateStatusData struct {
	RollbackAvailable    bool   `json:"rollbackAvailable"`
	RollbackVersion      string `json:"rollbackVersion,omitempty"`
	RollbackCommit       string `json:"rollbackCommit,omitempty"`
	RollbackCapturedAt   string `json:"rollbackCapturedAt,omitempty"`
	ActiveReleaseVersion string `json:"activeReleaseVersion,omitempty"`
	ActiveReleaseCommit  string `json:"activeReleaseCommit,omitempty"`
	State                string `json:"state"`
	LastAction           string `json:"lastAction,omitempty"`
	LastResult           string `json:"lastResult,omitempty"`
	LastMessage          string `json:"lastMessage,omitempty"`
	LastUpdatedAt        string `json:"lastUpdatedAt,omitempty"`
}

// SystemUpdateActionResult is returned immediately after synchronous pre-cutover validation & snapshot.
type SystemUpdateActionResult struct {
	Action          string `json:"action"`
	TargetVersion   string `json:"targetVersion"`
	PreviousVersion string `json:"previousVersion,omitempty"`
	Scheduled       bool   `json:"scheduled"`
	DelaySeconds    int    `json:"delaySeconds"`
	Detail          string `json:"detail"`
}

// ValidateArchiveName enforces a flat, safe `.tar.gz` filename without directories or traversal.
func ValidateArchiveName(name string) error {
	if len(name) < 8 || len(name) > 128 {
		return fmt.Errorf("archiveName harus 8–128 karakter")
	}
	if !strings.HasSuffix(name, ".tar.gz") {
		return fmt.Errorf("archiveName harus berakhiran .tar.gz")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("archiveName tidak boleh mengandung path atau '..'")
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if !ok {
			return fmt.Errorf("archiveName mengandung karakter tidak diizinkan: %q", name)
		}
	}
	return nil
}

// ValidateSHA256Hex enforces an exact 64-character lowercase hex SHA-256 string.
func ValidateSHA256Hex(sum string) error {
	if len(sum) != 64 {
		return fmt.Errorf("expectedSha256 harus 64 karakter hex")
	}
	for i := 0; i < len(sum); i++ {
		c := sum[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return fmt.Errorf("expectedSha256 harus huruf kecil heksadesimal")
		}
	}
	return nil
}

// ValidateVersionString enforces a clean semantic version string (e.g. 0.5.0-beta.1, 1.0.0).
func ValidateVersionString(ver string) error {
	if len(ver) == 0 || len(ver) > 48 {
		return fmt.Errorf("targetVersion harus 1–48 karakter")
	}
	if ver[0] < '0' || ver[0] > '9' {
		return fmt.Errorf("targetVersion harus diawali angka: %q", ver)
	}
	for i := 0; i < len(ver); i++ {
		c := ver[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_' || c == '+'
		if !ok {
			return fmt.Errorf("targetVersion mengandung karakter tidak aman: %q", ver)
		}
	}
	return nil
}

func ValidateSystemUpdateApplyParams(p SystemUpdateApplyParams) error {
	if err := ValidateArchiveName(p.ArchiveName); err != nil {
		return err
	}
	if err := ValidateSHA256Hex(p.ExpectedSHA256); err != nil {
		return err
	}
	if err := ValidateVersionString(p.TargetVersion); err != nil {
		return err
	}
	return nil
}
