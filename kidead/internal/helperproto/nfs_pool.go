// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
)

const (
	ActionNFSStatus       = "nfs.status"
	ActionNFSSync         = "nfs.sync"
	ActionPoolCreate      = "storage.pool.create"
	ActionPoolReplaceDisk = "storage.pool.replace"

	DefaultPoolMountRoot = "/mnt/kidea-pool"
)

var (
	rePoolName      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{1,31}$`)
	reWholeBlockDev = regexp.MustCompile(`^/dev/(sd[a-z]{1,2}|vd[a-z]{1,2}|nvme[0-9]+n[0-9]+)$`)
	reMDArrayDev    = regexp.MustCompile(`^/dev/md([0-9]{1,3}|/[a-zA-Z0-9_-]{1,32})$`)
	reNFSHostname   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,126}[a-zA-Z0-9])?$`)
)

// NFSExportSpec describes one validated NFS export managed by kidea-helper.
type NFSExportSpec struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Path           string   `json:"path"`
	Access         string   `json:"access"` // "Read/Write" | "Read-Only"
	AllowedClients []string `json:"allowedClients"`
	Enabled        bool     `json:"enabled"`
}

// NFSSyncParams holds parameters for nfs.sync.
type NFSSyncParams struct {
	Exports []NFSExportSpec `json:"exports"`
}

// NFSStatusData reports nfs-kernel-server / exportfs status on the host.
type NFSStatusData struct {
	Installed     bool     `json:"installed"`
	Running       bool     `json:"running"`
	ExportCount   int      `json:"exportCount"`
	ActiveExports []string `json:"activeExports,omitempty"`
	Detail        string   `json:"detail"`
}

// NFSSyncResult reports the outcome of nfs.sync.
type NFSSyncResult struct {
	AppliedCount  int      `json:"appliedCount"`
	ActiveExports []string `json:"activeExports,omitempty"`
	Reloaded      bool     `json:"reloaded"`
	Detail        string   `json:"detail"`
}

// PoolCreateParams holds parameters for storage.pool.create.
type PoolCreateParams struct {
	Name           string   `json:"name"`
	RaidLevel      string   `json:"raidLevel"`  // "raid0", "raid1", "raid5", "raid10"
	Filesystem     string   `json:"filesystem"` // "ext4", "btrfs"
	Devices        []string `json:"devices"`
	ConfirmDestroy bool     `json:"confirmDestroy"`
}

// PoolReplaceDiskParams holds parameters for storage.pool.replace.
type PoolReplaceDiskParams struct {
	ArrayDevice    string `json:"arrayDevice"`
	RemoveDevice   string `json:"removeDevice,omitempty"`
	AddDevice      string `json:"addDevice"`
	ConfirmDestroy bool   `json:"confirmDestroy"`
}

// PoolActionResult reports the outcome of storage pool creation or disk replacement.
type PoolActionResult struct {
	Name        string `json:"name,omitempty"`
	ArrayDevice string `json:"arrayDevice"`
	MountPath   string `json:"mountPath,omitempty"`
	RaidLevel   string `json:"raidLevel,omitempty"`
	Filesystem  string `json:"filesystem,omitempty"`
	Detail      string `json:"detail"`
}

// ValidateNFSClient strictly validates an IPv4/IPv6 address, CIDR subnet, or hostname.
// Wildcard "*" and arbitrary option characters are explicitly rejected.
func ValidateNFSClient(client string) error {
	c := strings.TrimSpace(client)
	if c == "" || len(c) > 128 {
		return errors.New("alamat klien NFS tidak boleh kosong")
	}
	if strings.ContainsAny(c, " \t\r\n(),;\"'`$*\\") {
		return fmt.Errorf("alamat klien NFS mengandung karakter terlarang: %q", client)
	}
	if strings.Contains(c, "/") {
		if _, _, err := net.ParseCIDR(c); err != nil {
			return fmt.Errorf("CIDR klien NFS tidak valid: %q", client)
		}
		return nil
	}
	if net.ParseIP(c) != nil {
		return nil
	}
	if reNFSHostname.MatchString(c) {
		return nil
	}
	return fmt.Errorf("alamat klien NFS tidak valid: %q", client)
}

// ValidateNFSSyncParams strictly validates all exports for nfs.sync.
func ValidateNFSSyncParams(p *NFSSyncParams) error {
	if p == nil {
		return errors.New("parameter nfs.sync wajib diisi")
	}
	if len(p.Exports) > 64 {
		return errors.New("jumlah ekspor NFS melebihi batas 64")
	}
	seenID := make(map[string]bool, len(p.Exports))
	seenPath := make(map[string]bool, len(p.Exports))
	for _, ex := range p.Exports {
		if err := ValidateSMBShareID(ex.ID); err != nil {
			return fmt.Errorf("ekspor NFS id tidak valid: %w", err)
		}
		if err := ValidateSMBShareName(ex.Name); err != nil {
			return fmt.Errorf("ekspor NFS nama tidak valid: %w", err)
		}
		if err := ValidateSMBSharePath(ex.Path); err != nil {
			return fmt.Errorf("ekspor NFS path tidak valid: %w", err)
		}
		if err := ValidateSMBShareAccess(ex.Access); err != nil {
			return fmt.Errorf("ekspor NFS access tidak valid: %w", err)
		}
		if seenID[ex.ID] {
			return fmt.Errorf("ID ekspor NFS duplikat: %q", ex.ID)
		}
		seenID[ex.ID] = true
		normPath := strings.ToLower(strings.TrimSpace(ex.Path))
		if seenPath[normPath] {
			return fmt.Errorf("path ekspor NFS duplikat: %q", ex.Path)
		}
		seenPath[normPath] = true
		if len(ex.AllowedClients) > 32 {
			return fmt.Errorf("jumlah klien NFS pada %q melebihi batas 32", ex.Name)
		}
		for _, cl := range ex.AllowedClients {
			if err := ValidateNFSClient(cl); err != nil {
				return fmt.Errorf("ekspor NFS %q: %w", ex.Name, err)
			}
		}
	}
	return nil
}

// ValidatePoolCreateParams enforces safe RAID geometry, strict whole-disk device paths, and explicit destroy confirmation.
func ValidatePoolCreateParams(p PoolCreateParams) error {
	if !p.ConfirmDestroy {
		return errors.New("konfirmasi penghapusan disk (confirmDestroy=true) wajib disetujui")
	}
	if !rePoolName.MatchString(strings.TrimSpace(p.Name)) {
		return fmt.Errorf("nama pool tidak valid (%q): gunakan 2-32 huruf, angka, '-' atau '_'", p.Name)
	}
	level := strings.ToLower(strings.TrimSpace(p.RaidLevel))
	minDisks := 2
	switch level {
	case "raid0", "raid1":
		minDisks = 2
	case "raid5":
		minDisks = 3
	case "raid10":
		minDisks = 4
	default:
		return fmt.Errorf("level RAID tidak didukung (%q): pilih raid0, raid1, raid5, atau raid10", p.RaidLevel)
	}
	fs := strings.ToLower(strings.TrimSpace(p.Filesystem))
	if fs != "ext4" && fs != "btrfs" {
		return fmt.Errorf("filesystem pool tidak didukung (%q): pilih ext4 atau btrfs", p.Filesystem)
	}
	if len(p.Devices) < minDisks || len(p.Devices) > 16 {
		return fmt.Errorf("%s memerlukan minimal %d disk fisik (maksimal 16), diterima %d", strings.ToUpper(level), minDisks, len(p.Devices))
	}
	if level == "raid10" && len(p.Devices)%2 != 0 {
		return errors.New("RAID10 memerlukan jumlah disk genap (minimal 4)")
	}
	seen := make(map[string]bool, len(p.Devices))
	for _, dev := range p.Devices {
		d := strings.TrimSpace(dev)
		if !reWholeBlockDev.MatchString(d) {
			return fmt.Errorf("perangkat blok disk tidak valid: %q (harus berupa disk utuh /dev/sdX, /dev/vdX, atau /dev/nvmeXnY)", dev)
		}
		if seen[d] {
			return fmt.Errorf("perangkat disk duplikat: %q", d)
		}
		seen[d] = true
	}
	return nil
}

// ValidatePoolReplaceDiskParams validates an array device and replacement disk path.
func ValidatePoolReplaceDiskParams(p PoolReplaceDiskParams) error {
	if !p.ConfirmDestroy {
		return errors.New("konfirmasi penggantian disk (confirmDestroy=true) wajib disetujui")
	}
	if !reMDArrayDev.MatchString(strings.TrimSpace(p.ArrayDevice)) {
		return fmt.Errorf("perangkat array RAID tidak valid: %q", p.ArrayDevice)
	}
	addDev := strings.TrimSpace(p.AddDevice)
	if !reWholeBlockDev.MatchString(addDev) {
		return fmt.Errorf("disk pengganti tidak valid: %q", p.AddDevice)
	}
	if rem := strings.TrimSpace(p.RemoveDevice); rem != "" {
		if !reWholeBlockDev.MatchString(rem) {
			return fmt.Errorf("disk yang dilepas tidak valid: %q", p.RemoveDevice)
		}
		if rem == addDev {
			return errors.New("disk pengganti harus berbeda dari disk yang dilepas")
		}
	}
	return nil
}
