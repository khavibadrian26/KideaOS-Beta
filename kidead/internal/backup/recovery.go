// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"kidead/internal/storage"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const manifestSuffix = ".recovery.json"
const restoreStagePrefix = storage.StagingPrefix + "restore-"
const systemArchivePrefix = "_kidea_system"

var systemStateConfigFiles = []string{
	"shares.json",
	"settings.json",
	"ai_config.json",
	"fleet.json",
	"notifications.json",
	"remote.json",
}

var backupAppIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func validBackupAppID(id string) bool {
	return backupAppIDRe.MatchString(id) && !strings.Contains(id, "..")
}

// RecoveryScope describes the NAS folders, server state, and app data captured in an archive.
type RecoveryScope struct {
	Folders        []string          `json:"folders,omitempty"`
	SystemState    bool              `json:"systemState,omitempty"`
	Apps           []string          `json:"apps,omitempty"`
	AppConsistency map[string]string `json:"appConsistency,omitempty"` // "stopped" | "inactive"
}

type recoveryManifest struct {
	Version        int            `json:"version"`
	FileCount      int            `json:"fileCount"`
	SizeBytes      int64          `json:"sizeBytes"`
	SHA256         string         `json:"sha256"`
	CreatedAt      string         `json:"createdAt,omitempty"`
	SourceHostname string         `json:"sourceHostname,omitempty"`
	KideaVersion   string         `json:"kideaVersion,omitempty"`
	Encrypted      bool           `json:"encrypted,omitempty"`
	Scope          *RecoveryScope `json:"scope,omitempty"`
}

func writeRecoveryManifest(path string, s BackupSnapshot, scope *RecoveryScope, hostname, kideaVersion string) error {
	meta := recoveryManifest{
		Version:        2,
		FileCount:      s.FileCount,
		SizeBytes:      s.SizeBytes,
		SHA256:         s.SHA256,
		CreatedAt:      s.CreatedAt,
		SourceHostname: hostname,
		KideaVersion:   kideaVersion,
		Encrypted:      s.Encrypted,
		Scope:          scope,
	}
	return stageBackupFile(path+manifestSuffix, func(out *os.File) error {
		return json.NewEncoder(out).Encode(meta)
	})
}

func removeNativeArchive(name string) error {
	for _, path := range []string{name, name + manifestSuffix} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (m *Manager) newRestoreStage() (string, error) {
	parent := filepath.Join(m.nasRoot, "Backups")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	info, err := os.Lstat(parent)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("folder Backups harus berupa direktori lokal pada NAS")
	}
	return os.MkdirTemp(parent, restoreStagePrefix)
}

func publishRestore(stage string) (string, error) {
	name := "Pulih-" + time.Now().Format("20060102-150405") + "-" + strings.TrimPrefix(filepath.Base(stage), restoreStagePrefix)
	if err := os.Rename(stage, filepath.Join(filepath.Dir(stage), name)); err != nil {
		return "", err
	}
	return "/Backups/" + name, nil
}

type RecoveryArchive struct {
	Name            string         `json:"name"`
	HasManifest     bool           `json:"hasManifest"`
	ManifestVersion int            `json:"manifestVersion,omitempty"`
	SHA256          string         `json:"sha256,omitempty"`
	SizeBytes       int64          `json:"sizeBytes"`
	FileCount       int            `json:"fileCount,omitempty"`
	Encrypted       bool           `json:"encrypted"`
	CreatedAt       string         `json:"createdAt,omitempty"`
	SourceHostname  string         `json:"sourceHostname,omitempty"`
	KideaVersion    string         `json:"kideaVersion,omitempty"`
	Scope           *RecoveryScope `json:"scope,omitempty"`
	ModifiedAt      string         `json:"modifiedAt"`
	Problem         string         `json:"problem,omitempty"`
}

type ArchiveRestoreRequest struct {
	Folder         string `json:"folder"`
	Name           string `json:"name"`
	Passphrase     string `json:"passphrase"`
	AllowLegacy    bool   `json:"allowLegacy"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
	ApplySystem    bool   `json:"applySystem,omitempty"`
}

type ArchiveRestoreResult struct {
	RestoredPath       string   `json:"restoredPath"`
	FilesRestored      int      `json:"filesRestored"`
	ManifestMatched    bool     `json:"manifestMatched"`
	AppliedSystemState bool     `json:"appliedSystemState,omitempty"`
	RestoredFolders    []string `json:"restoredFolders,omitempty"`
	RestoredApps       []string `json:"restoredApps,omitempty"`
	StartedApps        []string `json:"startedApps,omitempty"`
	SMBSynced          bool     `json:"smbSynced,omitempty"`
	NFSSynced          bool     `json:"nfsSynced,omitempty"`
	SMBUsersNeedReset  []string `json:"smbUsersNeedReset,omitempty"`
	Warnings           []string `json:"warnings,omitempty"`
}

// ResticSnapshotInfo describes a snapshot discovered directly from an external Restic repository.
type ResticSnapshotInfo struct {
	ID       string   `json:"id"`
	ShortID  string   `json:"shortId"`
	Time     string   `json:"time"`
	Hostname string   `json:"hostname,omitempty"`
	Paths    []string `json:"paths,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// NAS paths are virtual. Mounted Linux media are opened relative to their own root.
func (m *Manager) openRecoveryFolder(folder string) (*os.Root, error) {
	folder = strings.TrimSuffix(strings.TrimSpace(folder), "/")
	base := m.nasRoot
	rel, absolute := strings.CutPrefix(folder, "/")
	if !absolute {
		return nil, errors.New("masukkan jalur folder NAS atau media yang terpasang")
	}
	if runtime.GOOS == "linux" {
		for _, mount := range []string{"/mnt", "/media", "/run/media"} {
			if child, ok := strings.CutPrefix(folder, mount+"/"); ok {
				base, rel = mount, child
				break
			}
		}
	}
	if rel == "." || !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:\x00") {
		return nil, errors.New("jalur folder cadangan tidak valid")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenRoot(filepath.FromSlash(rel))
}

func nativeArchiveName(name string) bool {
	return fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\:") &&
		(strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tar.gz.kidea.enc"))
}

func (m *Manager) ListRecoveryArchives(folder string) ([]RecoveryArchive, error) {
	root, err := m.openRecoveryFolder(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	archives := []RecoveryArchive{}
	for _, e := range entries {
		if !nativeArchiveName(e.Name()) {
			continue
		}
		info, err := root.Lstat(e.Name())
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		item := RecoveryArchive{
			Name: e.Name(), SizeBytes: info.Size(), ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
			Encrypted: strings.HasSuffix(e.Name(), ".kidea.enc"),
		}
		meta, err := readRecoveryManifest(root, item.Name)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// Legacy archives require explicit confirmation before extraction.
		case err != nil:
			item.Problem = err.Error()
		default:
			item.HasManifest = true
			item.ManifestVersion = meta.Version
			item.SHA256 = meta.SHA256
			item.FileCount = meta.FileCount
			item.CreatedAt = meta.CreatedAt
			item.SourceHostname = meta.SourceHostname
			item.KideaVersion = meta.KideaVersion
			item.Scope = meta.Scope
			if item.SizeBytes != meta.SizeBytes {
				item.Problem = "Ukuran arsip berbeda dari manifest pemulihan."
			}
		}
		archives = append(archives, item)
	}
	sort.SliceStable(archives, func(i, j int) bool {
		return archives[i].ModifiedAt > archives[j].ModifiedAt
	})
	return archives, nil
}

func openRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("pilih berkas biasa pada media cadangan")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		file.Close()
		return nil, errors.New("berkas cadangan berubah saat dibuka")
	}
	return file, nil
}

func readRecoveryManifest(root *os.Root, name string) (*recoveryManifest, error) {
	f, err := openRegular(root, name+manifestSuffix)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const maxSize = 65536
	body, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	var meta recoveryManifest
	if len(body) > maxSize || json.Unmarshal(body, &meta) != nil || (meta.Version != 1 && meta.Version != 2) ||
		meta.FileCount <= 0 || meta.SizeBytes <= 0 || len(meta.SHA256) != sha256.Size*2 {
		return nil, errors.New("manifest pemulihan rusak atau versinya belum didukung")
	}
	if _, err := hex.DecodeString(meta.SHA256); err != nil {
		return nil, errors.New("checksum pada manifest pemulihan tidak valid")
	}
	if meta.Version == 2 && meta.Scope != nil {
		for _, folder := range meta.Scope.Folders {
			if HasPathTraversal(folder) || strings.ContainsAny(folder, "\\\x00") {
				return nil, errors.New("cakupan folder pada manifest pemulihan tidak valid")
			}
		}
		for _, appID := range meta.Scope.Apps {
			if !validBackupAppID(appID) {
				return nil, errors.New("daftar aplikasi pada manifest pemulihan tidak valid")
			}
		}
	}
	return &meta, nil
}

type recoveryReader struct {
	ctx context.Context
	r   io.Reader
}

func (r recoveryReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// Decryption must reach its authenticated end even when restoring just one file.
func restoreStream(input io.Reader, stage string, encrypted bool, passphrase string, sampleOnly bool) (int, string, error) {
	if !encrypted {
		return extractTarGz(input, stage, sampleOnly)
	}
	var count int
	var sample string
	err := throughPipe(func(w io.Writer) error {
		return decryptArchive(input, w, passphrase)
	}, func(r io.Reader) error {
		var err error
		count, sample, err = extractTarGz(r, stage, sampleOnly)
		if err == nil && sampleOnly {
			_, err = io.Copy(io.Discard, r)
		}
		return err
	})
	return count, sample, err
}

func (m *Manager) RestoreArchive(ctx context.Context, req ArchiveRestoreRequest) (ArchiveRestoreResult, error) {
	var result ArchiveRestoreResult
	if !nativeArchiveName(req.Name) {
		return result, errors.New("pilih arsip .tar.gz atau .tar.gz.kidea.enc")
	}
	root, err := m.openRecoveryFolder(req.Folder)
	if err != nil {
		return result, err
	}
	defer root.Close()
	meta, err := readRecoveryManifest(root, req.Name)
	if errors.Is(err, os.ErrNotExist) {
		if !req.AllowLegacy {
			return result, errors.New("manifest tidak ditemukan. Konfirmasikan pemulihan arsip lama")
		}
	} else if err != nil {
		return result, err
	}
	if req.ExpectedSHA256 != "" && (meta == nil || !strings.EqualFold(meta.SHA256, req.ExpectedSHA256)) {
		return result, errors.New("arsip berubah sejak dipilih. Pindai ulang folder cadangan")
	}
	f, err := openRegular(root, req.Name)
	if err != nil {
		return result, err
	}
	defer f.Close()
	if meta != nil {
		stat, err := f.Stat()
		if err != nil || stat.Size() != meta.SizeBytes {
			return result, errors.New("ukuran arsip berbeda dari manifest pemulihan")
		}
	}
	stage, err := m.newRestoreStage()
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	digest := sha256.New()
	var input io.Reader = recoveryReader{ctx, f}
	if meta != nil {
		input = io.TeeReader(input, digest)
	}
	count, _, err := restoreStream(input, stage, strings.HasSuffix(req.Name, ".kidea.enc"), req.Passphrase, false)
	if err != nil {
		return result, err
	}
	if count == 0 {
		return result, errors.New("arsip tidak berisi berkas yang dapat dipulihkan")
	}
	if meta != nil && (count != meta.FileCount || !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), meta.SHA256)) {
		return result, errors.New("jumlah berkas atau checksum arsip berbeda dari manifest")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if req.ApplySystem {
		if meta == nil || meta.Version != 2 || meta.Scope == nil {
			return result, errors.New("pemulihan sistem penuh memerlukan arsip manifest v2 yang terverifikasi")
		}
		applied, err := m.applyFullSystemRestore(ctx, stage, meta.Scope)
		if err != nil {
			return result, err
		}
		applied.RestoredPath = "/"
		applied.FilesRestored = count
		applied.ManifestMatched = true
		m.logFn("INFO", "backup", fmt.Sprintf("Pemulihan sistem penuh selesai (%d berkas, %d aplikasi)", count, len(applied.RestoredApps)))
		return applied, nil
	}
	path, err := publishRestore(stage)
	if err != nil {
		return result, err
	}
	m.logFn("INFO", "backup", fmt.Sprintf("Pemulihan arsip selesai di %s (%d berkas)", path, count))
	return ArchiveRestoreResult{RestoredPath: path, FilesRestored: count, ManifestMatched: meta != nil}, nil
}

func isWithinRoot(root, candidate string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absCand, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	return absCand != absRoot && strings.HasPrefix(absCand, absRoot+string(os.PathSeparator))
}

func (m *Manager) applyFullSystemRestore(ctx context.Context, stage string, scope *RecoveryScope) (ArchiveRestoreResult, error) {
	var result ArchiveRestoreResult
	hooks := m.systemHooks()

	// 1. Restore NAS folders.
	for _, folder := range scope.Folders {
		norm, err := normalizeNASFolder(folder)
		if err != nil {
			return result, err
		}
		rel := strings.TrimPrefix(norm, "/")
		label := strings.ReplaceAll(rel, "/", "_")
		if label == systemArchivePrefix || strings.HasPrefix(label, systemArchivePrefix+"_") {
			return result, fmt.Errorf("cakupan folder %s tidak valid", folder)
		}
		srcDir := filepath.Join(stage, label)
		if info, err := os.Lstat(srcDir); err == nil && info.IsDir() {
			dstDir := filepath.Join(m.nasRoot, filepath.FromSlash(rel))
			if !isWithinRoot(m.nasRoot, dstDir) {
				return result, fmt.Errorf("jalur pemulihan folder %s berada di luar NAS", norm)
			}
			if err := copyDirNoSymlinks(srcDir, dstDir); err != nil {
				return result, fmt.Errorf("gagal memulihkan folder %s: %w", norm, err)
			}
			result.RestoredFolders = append(result.RestoredFolders, norm)
		}
	}

	// 2. Restore server state (auth DB, shares, settings, app definitions).
	stateDir := filepath.Join(stage, systemArchivePrefix, "state")
	if scope.SystemState {
		if info, err := os.Lstat(stateDir); err == nil && info.IsDir() {
			dbSrc := filepath.Join(stateDir, "kidea.db")
			if dbInfo, err := os.Lstat(dbSrc); err == nil && dbInfo.Mode().IsRegular() {
				if hooks.RestoreAuthDB == nil {
					return result, errors.New("hook pemulihan SQLite kidea.db belum dikonfigurasi")
				}
				if err := hooks.RestoreAuthDB(dbSrc); err != nil {
					return result, err
				}
			}

			sharesSrc := filepath.Join(stateDir, "shares.json")
			if sInfo, err := os.Lstat(sharesSrc); err == nil && sInfo.Mode().IsRegular() {
				sharesDst := filepath.Join(m.dataDir, "shares.json")
				if err := os.MkdirAll(filepath.Dir(sharesDst), 0o700); err != nil {
					return result, err
				}
				if err := copyRegularFile(sharesSrc, sharesDst, 0o600); err != nil {
					return result, fmt.Errorf("gagal memulihkan shares.json: %w", err)
				}
				if hooks.ReloadShares != nil {
					if err := hooks.ReloadShares(); err != nil {
						return result, fmt.Errorf("gagal memuat ulang shares.json: %w", err)
					}
				}
			}

			settingsRestored := false
			extraStateRestored := false
			for _, cfg := range systemStateConfigFiles {
				if cfg == "shares.json" {
					continue
				}
				cfgSrc := filepath.Join(stateDir, cfg)
				if cInfo, err := os.Lstat(cfgSrc); err == nil && cInfo.Mode().IsRegular() {
					cfgDst := filepath.Join(m.dataDir, cfg)
					if err := copyRegularFile(cfgSrc, cfgDst, 0o600); err != nil {
						return result, fmt.Errorf("gagal memulihkan %s: %w", cfg, err)
					}
					if cfg == "settings.json" {
						settingsRestored = true
					} else {
						extraStateRestored = true
					}
				}
			}
			if settingsRestored && hooks.ReloadSettings != nil {
				if err := hooks.ReloadSettings(); err != nil {
					return result, fmt.Errorf("gagal memuat ulang settings.json: %w", err)
				}
			}
			if extraStateRestored && hooks.ReloadExtraState != nil {
				if err := hooks.ReloadExtraState(); err != nil {
					result.Warnings = append(result.Warnings, "gagal memuat ulang sebagian state tambahan: "+err.Error())
				}
			}

			appsMetaSrc := filepath.Join(stateDir, "apps")
			if aInfo, err := os.Lstat(appsMetaSrc); err == nil && aInfo.IsDir() {
				if err := copyDirNoSymlinks(appsMetaSrc, filepath.Join(m.dataDir, "apps")); err != nil {
					return result, fmt.Errorf("gagal memulihkan definisi aplikasi: %w", err)
				}
			}
			result.AppliedSystemState = true
		}
	}

	// 3. Restore app persistent data directories.
	if len(scope.Apps) > 0 {
		if hooks.AppControl == nil {
			return result, errors.New("hook kontrol aplikasi untuk pemulihan AppData belum dikonfigurasi")
		}
		appDataDir := strings.TrimSpace(hooks.AppControl.AppDataDir())
		if appDataDir == "" {
			return result, errors.New("direktori AppData belum dikonfigurasi")
		}
		absAppDataRoot, err := filepath.Abs(appDataDir)
		if err != nil {
			return result, err
		}
		evalAppDataRoot, err := filepath.EvalSymlinks(absAppDataRoot)
		if err != nil {
			evalAppDataRoot = absAppDataRoot
		}
		for _, appID := range scope.Apps {
			if !validBackupAppID(appID) {
				return result, fmt.Errorf("ID aplikasi tidak valid dalam arsip: %q", appID)
			}
			srcAppData := filepath.Join(stage, systemArchivePrefix, "appdata", appID)
			if info, err := os.Lstat(srcAppData); err == nil && info.IsDir() {
				dstAppData := filepath.Join(absAppDataRoot, appID)
				if !isWithinRoot(absAppDataRoot, dstAppData) {
					return result, fmt.Errorf("jalur AppData %s berada di luar root", appID)
				}
				if st, err := os.Lstat(dstAppData); err == nil && st.Mode()&os.ModeSymlink != 0 {
					return result, fmt.Errorf("menolak symlink pada tujuan AppData %s", appID)
				}
				if evalDst, err := filepath.EvalSymlinks(dstAppData); err == nil {
					if evalDst != evalAppDataRoot && !strings.HasPrefix(evalDst, evalAppDataRoot+string(os.PathSeparator)) {
						return result, fmt.Errorf("tujuan AppData %s mengarah keluar dari root", appID)
					}
				}
				if err := copyDirNoSymlinks(srcAppData, dstAppData); err != nil {
					return result, fmt.Errorf("gagal memulihkan AppData %s: %w", appID, err)
				}
				if !scope.SystemState {
					srcAppMeta := filepath.Join(stateDir, "apps", appID)
					if metaInfo, err := os.Lstat(srcAppMeta); err == nil && metaInfo.IsDir() {
						if err := copyDirNoSymlinks(srcAppMeta, filepath.Join(m.dataDir, "apps", appID)); err != nil {
							return result, fmt.Errorf("gagal memulihkan konfigurasi aplikasi %s: %w", appID, err)
						}
					}
				}
				result.RestoredApps = append(result.RestoredApps, appID)
			}
		}
	}

	// 4. Sync SMB and NFS shares (non-fatal if helper/Samba/NFS is unavailable).
	if hooks.SyncSMB != nil {
		synced, usersReset, warn := hooks.SyncSMB(ctx)
		result.SMBSynced = synced
		result.SMBUsersNeedReset = usersReset
		if warn != "" {
			result.Warnings = append(result.Warnings, warn)
		}
	}
	if hooks.SyncNFS != nil {
		synced, warn := hooks.SyncNFS(ctx)
		result.NFSSynced = synced
		if warn != "" {
			result.Warnings = append(result.Warnings, warn)
		}
	}

	// 5. Reload apps store & start restored apps when Docker is active.
	if hooks.ReloadStartApps != nil && (result.AppliedSystemState || len(result.RestoredApps) > 0) {
		started, warn := hooks.ReloadStartApps(ctx, result.RestoredApps)
		result.StartedApps = started
		if warn != "" {
			result.Warnings = append(result.Warnings, warn)
		}
	}

	return result, nil
}

func parseResticSnapshotsJSON(raw []byte) ([]ResticSnapshotInfo, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []ResticSnapshotInfo{}, nil
	}
	var items []struct {
		ID       string   `json:"id"`
		ShortID  string   `json:"short_id"`
		Time     string   `json:"time"`
		Hostname string   `json:"hostname"`
		Paths    []string `json:"paths"`
		Tags     []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("keluaran daftar snapshot Restic tidak valid: %w", err)
	}
	out := make([]ResticSnapshotInfo, 0, len(items))
	for _, it := range items {
		if !validResticSnapshotID(it.ID) {
			continue
		}
		shortID := it.ShortID
		if shortID == "" && len(it.ID) >= 8 {
			shortID = it.ID[:8]
		}
		out = append(out, ResticSnapshotInfo{
			ID:       it.ID,
			ShortID:  shortID,
			Time:     it.Time,
			Hostname: it.Hostname,
			Paths:    it.Paths,
			Tags:     it.Tags,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Time > out[j].Time
	})
	return out, nil
}

// ListResticRecoverySnapshots scans an external local Restic repository without needing local state.json.
func (m *Manager) ListResticRecoverySnapshots(ctx context.Context, folder, passphrase string) ([]ResticSnapshotInfo, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, errors.New("kata sandi repositori Restic wajib diisi")
	}
	_, hostDir, isRemote, err := m.resolveTargetHostDir("restic", folder)
	if err != nil {
		return nil, err
	}
	if isRemote {
		return nil, errors.New("pemindaian repositori Restic hanya mendukung jalur lokal atau media yang terpasang")
	}
	if _, err := os.Stat(filepath.Join(hostDir, "config")); err != nil {
		return nil, errors.New("folder ini bukan repositori Restic yang valid (berkas config tidak ditemukan)")
	}
	out, err := runResticCommand(ctx, passphrase, "snapshots", "--json", "-r", hostDir)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca repositori Restic: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return parseResticSnapshotsJSON(out)
}

// RestoreResticRecoverySnapshot restores a snapshot from an external local Restic repository to a new /Backups folder.
func (m *Manager) RestoreResticRecoverySnapshot(ctx context.Context, folder, snapshotID, passphrase string) (ArchiveRestoreResult, error) {
	var result ArchiveRestoreResult
	id := strings.TrimSpace(snapshotID)
	if !validResticSnapshotID(id) {
		return result, errors.New("ID snapshot Restic tidak valid")
	}
	if strings.TrimSpace(passphrase) == "" {
		return result, errors.New("kata sandi repositori Restic wajib diisi")
	}
	_, hostDir, isRemote, err := m.resolveTargetHostDir("restic", folder)
	if err != nil {
		return result, err
	}
	if isRemote {
		return result, errors.New("pemulihan repositori Restic hanya mendukung jalur lokal atau media yang terpasang")
	}
	stage, err := m.newRestoreStage()
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	if out, err := runResticCommand(ctx, passphrase, "restore", id, "-r", hostDir, "--target", stage, "--verify"); err != nil {
		return result, fmt.Errorf("restic restore gagal: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	count := 0
	if err := filepath.WalkDir(stage, func(path string, entry os.DirEntry, werr error) error {
		if werr == nil && entry.Type().IsRegular() {
			count++
		}
		return werr
	}); err != nil {
		return result, err
	}
	if count == 0 {
		return result, errors.New("snapshot Restic tidak berisi berkas yang dapat dipulihkan")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	restoredPath, err := publishRestore(stage)
	if err != nil {
		return result, err
	}
	m.logFn("INFO", "backup", fmt.Sprintf("Pemulihan snapshot Restic %s selesai di %s (%d berkas)", id, restoredPath, count))
	return ArchiveRestoreResult{RestoredPath: restoredPath, FilesRestored: count, ManifestMatched: true}, nil
}
