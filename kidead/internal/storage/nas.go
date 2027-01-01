// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type FileItem struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsDir       bool   `json:"isDir"`
	SizeBytes   int64  `json:"sizeBytes"`
	ModifiedAt  string `json:"modifiedAt"`
	Extension   string `json:"extension"`
	Permissions string `json:"permissions"`
}

type ShareConfig struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Path         string   `json:"path"`
	Protocol     string   `json:"protocol"` // SMB, NFS, SMB + NFS
	Access       string   `json:"access"`   // Read/Write, Read-Only
	Enabled      bool     `json:"enabled"`
	AllowedUsers []string `json:"allowedUsers,omitempty"`
	NFSClients   []string `json:"nfsClients,omitempty"`
	MountWin     string   `json:"mountWin"`
	MountMac     string   `json:"mountMac"`
	MountLinux   string   `json:"mountLinux"`
	Description  string   `json:"description"`
}

type PoolMember struct {
	Device string `json:"device"`
	State  string `json:"state"` // active, degraded, spare, faulty
	Slot   int    `json:"slot"`
}

type StoragePool struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	ArrayDevice    string       `json:"arrayDevice,omitempty"`
	RaidLevel      string       `json:"raidLevel"`
	Filesystem     string       `json:"filesystem"`
	Status         string       `json:"status"` // online, degraded, rebuilding, inactive
	DiskCount      int          `json:"diskCount"`
	MountPath      string       `json:"mountPath"`
	Members        []PoolMember `json:"members,omitempty"`
	TotalBytes     uint64       `json:"totalBytes,omitempty"`
	UsedBytes      uint64       `json:"usedBytes,omitempty"`
	FreeBytes      uint64       `json:"freeBytes,omitempty"`
	UsedPercent    float64      `json:"usedPercent,omitempty"`
	Degraded       bool         `json:"degraded,omitempty"`
	RebuildPercent *float64     `json:"rebuildPercent,omitempty"`
	Detail         string       `json:"detail,omitempty"`
}

type Manager struct {
	mu         sync.RWMutex
	spaceMu    sync.Mutex
	reserved   map[string]uint64
	probe      func(*os.File) (Volume, error)
	dataDir    string
	rootDir    string
	sharesFile string
	shares     []ShareConfig
	pools      []StoragePool
}

func NewManager(dataDir string) *Manager {
	nasRoot := filepath.Join(dataDir, "nas-storage")
	defaultFolders := []string{
		"Media",
		"Backups",
		"Documents",
		"Docker-Volumes",
		"Client-Archives",
	}
	for _, f := range defaultFolders {
		_ = os.MkdirAll(filepath.Join(nasRoot, f), 0o755)
	}

	readmePath := filepath.Join(nasRoot, "Documents", "Welcome-to-KIDEA-Storage.txt")
	if _, err := os.Stat(readmePath); os.IsNotExist(err) {
		_ = os.WriteFile(readmePath, []byte(
			"Welcome to KIDEA Server Storage & NAS.\n\n"+
				"This directory maps directly to host storage.\n"+
				"You can organize directories, edit configuration files, configure SMB/NFS shares,\n"+
				"and attach persistent volumes for containerized workloads.\n",
		), 0o644)
	}
	backupNote := filepath.Join(nasRoot, "Backups", "backup-policy.yaml")
	if _, err := os.Stat(backupNote); os.IsNotExist(err) {
		_ = os.WriteFile(backupNote, []byte(
			"schedule: \"0 2 * * *\"\nretention_days: 30\ncompression: zstd\ntarget: /nas/Backups\n",
		), 0o644)
	}

	m := &Manager{
		reserved:   make(map[string]uint64),
		probe:      probeVolume,
		dataDir:    dataDir,
		rootDir:    nasRoot,
		sharesFile: filepath.Join(dataDir, "shares.json"),
		shares: []ShareConfig{
			{
				ID:          "share-media",
				Name:        "Media",
				Path:        "/Media",
				Protocol:    "SMB",
				Access:      "Read/Write",
				Enabled:     true,
				MountWin:    `\\kidea.local\Media`,
				MountMac:    "smb://kidea.local/Media",
				MountLinux:  "sudo mount -t cifs //kidea.local/Media /mnt/media -o username=<user>",
				Description: "Media library & streaming assets",
			},
			{
				ID:          "share-backups",
				Name:        "Backups",
				Path:        "/Backups",
				Protocol:    "SMB",
				Access:      "Read/Write",
				Enabled:     true,
				MountWin:    `\\kidea.local\Backups`,
				MountMac:    "smb://kidea.local/Backups",
				MountLinux:  "sudo mount -t cifs //kidea.local/Backups /mnt/backups -o username=<user>",
				Description: "Automated snapshots & archive storage",
			},
			{
				ID:          "share-clients",
				Name:        "Client-Archives",
				Path:        "/Client-Archives",
				Protocol:    "SMB",
				Access:      "Read-Only",
				Enabled:     true,
				MountWin:    `\\kidea.local\Client-Archives`,
				MountMac:    "smb://kidea.local/Client-Archives",
				MountLinux:  "sudo mount -t cifs //kidea.local/Client-Archives /mnt/clients -o username=<user>",
				Description: "Project archives & team documentation",
			},
		},
		pools: []StoragePool{},
	}
	m.loadShares()
	return m
}

func (m *Manager) loadShares() {
	data, err := os.ReadFile(m.sharesFile)
	if err != nil {
		m.saveSharesLocked()
		return
	}
	var saved []ShareConfig
	if err := json.Unmarshal(data, &saved); err == nil {
		m.shares = saved
	}
}

// ReloadShares refreshes in-memory share definitions from shares.json after a full backup restore.
func (m *Manager) ReloadShares() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.sharesFile)
	if err != nil {
		return err
	}
	var saved []ShareConfig
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	m.shares = saved
	return nil
}

func (m *Manager) saveSharesLocked() {
	data, err := json.MarshalIndent(m.shares, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.sharesFile, data, 0o644)
	}
}

func (m *Manager) safePath(rel string) (string, string, error) {
	// Jalur API selalu memakai '/', termasuk saat daemon berjalan di Windows.
	if !utf8.ValidString(rel) || strings.ContainsAny(rel, "\\:") || strings.IndexFunc(rel, unicode.IsControl) >= 0 {
		return "", "", ErrInvalidPath
	}
	full, err := filepath.Abs(m.rootDir)
	if err != nil {
		return "", "", err
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" {
			continue
		}
		if part == "." || part == ".." || !filepath.IsLocal(part) || isStaging(part) ||
			(runtime.GOOS == "windows" && strings.TrimRight(part, " .") != part) {
			return "", "", ErrInvalidPath
		}
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if err != nil && !os.IsNotExist(err) {
			return "", "", err
		}
		if err == nil && !info.IsDir() && !info.Mode().IsRegular() {
			return "", "", ErrInvalidPath
		}
	}
	return full, path.Clean("/" + rel), nil
}

func (m *Manager) ListDir(relPath string) (string, []FileItem, error) {
	full, norm, err := m.safePath(relPath)
	if err != nil {
		return "", nil, err
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return norm, nil, err
	}
	items := make([]FileItem, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || isStaging(e.Name()) || (!info.IsDir() && !info.Mode().IsRegular()) {
			continue
		}
		itemRel := strings.TrimSuffix(norm, "/") + "/" + e.Name()
		ext := ""
		if !e.IsDir() {
			ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(e.Name())), ".")
		}
		items = append(items, FileItem{
			Name:        e.Name(),
			Path:        itemRel,
			IsDir:       e.IsDir(),
			SizeBytes:   info.Size(),
			ModifiedAt:  info.ModTime().Format("2006-01-02 15:04"),
			Extension:   ext,
			Permissions: info.Mode().String(),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	return norm, items, nil
}

func (m *Manager) CreateFolder(relPath string) error {
	full, _, err := m.safePath(relPath)
	if err != nil {
		return err
	}
	return os.MkdirAll(full, 0o755)
}

const MaxTextBytes = 128 << 10

var ErrNotText = errors.New("Editor hanya mendukung teks UTF-8 hingga 128 KiB. Gunakan tombol Unduh untuk mengambil berkas asli.")
var ErrForbidden = errors.New("akses ke folder ini tidak diizinkan untuk akun Anda")

func (m *Manager) WriteFile(relPath, content string) error {
	if len(content) > MaxTextBytes || strings.ContainsRune(content, 0) || !utf8.ValidString(content) {
		return ErrNotText
	}
	full, _, err := m.safePath(relPath)
	if err != nil {
		return err
	}
	// Jangan biarkan editor mengganti berkas biner atau berkas yang terlalu besar.
	_, err = m.ReadFile(relPath)
	if err == nil {
		return os.WriteFile(full, []byte(content), 0o600)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// Berkas bisa muncul sesudah pengecekan, misalnya dari unggahan bersamaan.
	f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (m *Manager) ReadFile(relPath string) (string, error) {
	f, info, err := m.OpenFile(relPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info.Size() > MaxTextBytes {
		return "", ErrNotText
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxTextBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxTextBytes || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", ErrNotText
	}
	return string(data), nil
}

func (m *Manager) DeletePath(relPath string) error {
	full, norm, err := m.safePath(relPath)
	if err != nil {
		return err
	}
	if norm == "/" || norm == "" {
		return fmt.Errorf("cannot delete NAS root")
	}
	return os.RemoveAll(full)
}

func (m *Manager) GetShares() []ShareConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ShareConfig, len(m.shares))
	copy(out, m.shares)
	return out
}

func (m *Manager) ToggleShare(id string) (*ShareConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.shares {
		if m.shares[i].ID == id {
			m.shares[i].Enabled = !m.shares[i].Enabled
			cp := m.shares[i]
			m.saveSharesLocked()
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("share not found")
}

func normalizeShareUsers(users []string) []string {
	if len(users) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(users))
	out := make([]string, 0, len(users))
	for _, u := range users {
		trimmed := strings.TrimSpace(u)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (m *Manager) AddShare(name, path, protocol, access, desc string) ShareConfig {
	return m.AddShareWithUsers(name, path, protocol, access, desc, nil)
}

func (m *Manager) AddShareWithUsers(name, path, protocol, access, desc string, allowedUsers []string) ShareConfig {
	return m.AddShareFull(name, path, protocol, access, desc, allowedUsers, nil)
}

func defaultNFSClients() []string {
	return []string{"192.168.0.0/16", "10.0.0.0/8", "172.16.0.0/12"}
}

func (m *Manager) AddShareFull(name, sharePath, protocol, access, desc string, allowedUsers, nfsClients []string) ShareConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = fmt.Sprintf("Share-%d", time.Now().Unix()%1000)
	}
	if !strings.HasPrefix(sharePath, "/") {
		sharePath = "/" + sharePath
	}
	_ = m.CreateFolder(sharePath)
	if protocol == "" {
		protocol = "SMB"
	}
	if access == "" {
		access = "Read/Write"
	}
	upperProto := strings.ToUpper(strings.TrimSpace(protocol))
	hasNFS := strings.Contains(upperProto, "NFS")
	var clients []string
	if hasNFS {
		clients = normalizeShareUsers(nfsClients)
		if len(clients) == 0 {
			clients = defaultNFSClients()
		}
	}
	mountLinux := fmt.Sprintf("sudo mount -t cifs //kidea.local/%s /mnt/%s -o username=<user>", cleanName, strings.ToLower(cleanName))
	if hasNFS {
		exportTarget := filepath.ToSlash(filepath.Join(m.rootDir, strings.TrimPrefix(sharePath, "/")))
		mountLinux = fmt.Sprintf("sudo mount -t nfs kidea.local:%s /mnt/%s", exportTarget, strings.ToLower(cleanName))
	}
	s := ShareConfig{
		ID:           fmt.Sprintf("share-%d", time.Now().UnixNano()),
		Name:         cleanName,
		Path:         sharePath,
		Protocol:     protocol,
		Access:       access,
		Enabled:      true,
		AllowedUsers: normalizeShareUsers(allowedUsers),
		NFSClients:   clients,
		MountWin:     fmt.Sprintf(`\\kidea.local\%s`, cleanName),
		MountMac:     fmt.Sprintf("smb://kidea.local/%s", cleanName),
		MountLinux:   mountLinux,
		Description:  desc,
	}
	m.shares = append(m.shares, s)
	m.saveSharesLocked()
	return s
}

func (m *Manager) UpdateShareNFSClients(id string, clients []string) (*ShareConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.shares {
		if m.shares[i].ID == id {
			m.shares[i].NFSClients = normalizeShareUsers(clients)
			cp := m.shares[i]
			m.saveSharesLocked()
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("share not found")
}

func (m *Manager) UpdateShareUsers(id string, allowedUsers []string) (*ShareConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.shares {
		if m.shares[i].ID == id {
			m.shares[i].AllowedUsers = normalizeShareUsers(allowedUsers)
			cp := m.shares[i]
			m.saveSharesLocked()
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("share not found")
}

func (m *Manager) DeleteShare(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.shares {
		if m.shares[i].ID == id {
			m.shares = append(m.shares[:i], m.shares[i+1:]...)
			m.saveSharesLocked()
			return nil
		}
	}
	return fmt.Errorf("share not found")
}

func (m *Manager) GetPools() []StoragePool {
	discovered := discoverHostPools()
	m.mu.RLock()
	manual := make([]StoragePool, len(m.pools))
	copy(manual, m.pools)
	m.mu.RUnlock()
	if len(discovered) == 0 {
		return manual
	}
	seen := make(map[string]bool, len(discovered))
	out := make([]StoragePool, 0, len(discovered)+len(manual))
	for _, p := range discovered {
		seen[p.ID] = true
		out = append(out, p)
	}
	for _, p := range manual {
		if !seen[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

func shareContainsUser(sh ShareConfig, username string) bool {
	target := strings.TrimSpace(username)
	if target == "" {
		return false
	}
	for _, u := range sh.AllowedUsers {
		if strings.EqualFold(strings.TrimSpace(u), target) {
			return true
		}
	}
	return false
}

func isShareReadOnly(sh ShareConfig) bool {
	return strings.EqualFold(strings.TrimSpace(sh.Access), "Read-Only")
}

// AccessibleSharesForUser returns enabled shares explicitly assigned to username.
func (m *Manager) AccessibleSharesForUser(username string) []ShareConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ShareConfig, 0)
	for _, sh := range m.shares {
		if sh.Enabled && shareContainsUser(sh, username) {
			out = append(out, sh)
		}
	}
	return out
}

// CheckUserPathAccess validates relPath and checks whether username may read or write within an assigned enabled share.
func (m *Manager) CheckUserPathAccess(username, relPath string, needWrite bool) (string, bool, error) {
	_, norm, err := m.safePath(relPath)
	if err != nil {
		return "", false, err
	}
	if norm == "/" || norm == "" {
		if needWrite {
			return "/", false, nil
		}
		return "/", true, nil
	}
	shares := m.AccessibleSharesForUser(username)
	allowedRead := false
	for _, sh := range shares {
		shPath := path.Clean("/" + sh.Path)
		if shPath == "/" || shPath == "." {
			continue
		}
		if norm == shPath || strings.HasPrefix(norm, shPath+"/") {
			if !needWrite {
				return norm, true, nil
			}
			allowedRead = true
			if !isShareReadOnly(sh) {
				return norm, true, nil
			}
		}
	}
	if allowedRead && needWrite {
		return norm, false, nil
	}
	return norm, false, nil
}

// CanUserDeletePath allows deleting entries strictly inside an assigned Read/Write share, never the share root itself.
func (m *Manager) CanUserDeletePath(username, relPath string) (string, bool, error) {
	_, norm, err := m.safePath(relPath)
	if err != nil {
		return "", false, err
	}
	if norm == "/" || norm == "" {
		return "/", false, nil
	}
	for _, sh := range m.AccessibleSharesForUser(username) {
		if isShareReadOnly(sh) {
			continue
		}
		shPath := path.Clean("/" + sh.Path)
		if shPath == "/" || shPath == "." {
			continue
		}
		if strings.HasPrefix(norm, shPath+"/") {
			return norm, true, nil
		}
	}
	return norm, false, nil
}

// ListDirForUser lists only assigned share folders at '/' and enforces share permissions inside subdirectories.
func (m *Manager) ListDirForUser(username, relPath string) (string, []FileItem, bool, error) {
	full, norm, err := m.safePath(relPath)
	if err != nil {
		return "", nil, true, err
	}
	if norm == "/" || norm == "" {
		shares := m.AccessibleSharesForUser(username)
		seen := make(map[string]bool)
		items := make([]FileItem, 0, len(shares))
		for _, sh := range shares {
			shPath := path.Clean("/" + sh.Path)
			if shPath == "/" || shPath == "." || seen[shPath] {
				continue
			}
			shFull, _, spErr := m.safePath(shPath)
			if spErr != nil {
				continue
			}
			info, stErr := os.Stat(shFull)
			if stErr != nil || !info.IsDir() {
				continue
			}
			seen[shPath] = true
			items = append(items, FileItem{
				Name:        path.Base(shPath),
				Path:        shPath,
				IsDir:       true,
				SizeBytes:   0,
				ModifiedAt:  info.ModTime().Format("2006-01-02 15:04"),
				Extension:   "",
				Permissions: info.Mode().String(),
			})
		}
		sort.Slice(items, func(i, j int) bool {
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
		return "/", items, true, nil
	}

	_ = full
	_, canRead, err := m.CheckUserPathAccess(username, norm, false)
	if err != nil {
		return norm, nil, true, err
	}
	if !canRead {
		return norm, nil, true, ErrForbidden
	}
	_, canWrite, err := m.CheckUserPathAccess(username, norm, true)
	if err != nil {
		return norm, nil, true, err
	}
	normOut, items, err := m.ListDir(norm)
	return normOut, items, !canWrite, err
}

func (m *Manager) RootDir() string {
	return m.rootDir
}
