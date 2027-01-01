// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/storage"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// AppBackupControl coordinates consistent backups of installed app data directories.
type AppBackupControl interface {
	AppDataDir() string
	PauseForBackup(ctx context.Context, appID string) (wasRunning bool, err error)
	ResumeAfterBackup(ctx context.Context, appID string) error
}

// SystemBackupHooks connects optional daemon-level state export/restore and app lifecycle hooks without circular imports.
type SystemBackupHooks struct {
	ExportAuthDB     func(ctx context.Context, destPath string) error
	RestoreAuthDB    func(srcPath string) error
	ReloadShares     func() error
	ReloadSettings   func() error
	ReloadExtraState func() error
	SyncSMB          func(ctx context.Context) (synced bool, usersNeedReset []string, warning string)
	SyncNFS          func(ctx context.Context) (synced bool, warning string)
	ReloadStartApps  func(ctx context.Context, appIDs []string) (started []string, warning string)
	AppControl       AppBackupControl
	KideaVersion     string
}

// Manager manages scheduled backup policies, snapshots, encryption, and verified restores.
type Manager struct {
	mu          sync.Mutex
	dataDir     string
	stateFile   string
	tmpDir      string
	nasRoot     string
	jobs        map[string]persistedJob
	snapshots   []BackupSnapshot
	logFn       func(level, source, msg string)
	onFailureFn func(job BackupJob, err error)
	sysHooks    SystemBackupHooks
}

func NewManager(dataDir, nasRoot string, logFn func(level, source, msg string)) *Manager {
	if logFn == nil {
		logFn = func(string, string, string) {}
	}
	bDir := filepath.Join(dataDir, "backups")
	tmpDir := filepath.Join(bDir, "tmp")
	_ = os.MkdirAll(bDir, 0o700)
	_ = os.MkdirAll(tmpDir, 0o700)

	m := &Manager{
		dataDir:   filepath.Clean(dataDir),
		stateFile: filepath.Join(bDir, "state.json"),
		tmpDir:    tmpDir,
		nasRoot:   filepath.Clean(nasRoot),
		jobs:      make(map[string]persistedJob),
		logFn:     logFn,
	}
	m.load()
	return m
}

func (m *Manager) SetFailureCallback(fn func(job BackupJob, err error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onFailureFn = fn
}

func (m *Manager) SetSystemHooks(hooks SystemBackupHooks) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sysHooks = hooks
}

func (m *Manager) systemHooks() SystemBackupHooks {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sysHooks
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.stateFile)
	if err != nil {
		return
	}
	var st persistedState
	if json.Unmarshal(raw, &st) != nil {
		m.logFn("ERROR", "backup", "Status backup tidak dapat dibaca")
		return
	}
	for _, j := range st.Jobs {
		if j.ID != "" {
			j.HasPassphrase = j.Passphrase != ""
			if j.LastStatus == "running" {
				j.LastStatus = "error"
				j.LastError = "Backup terputus saat layanan dimulai ulang. Jalankan kembali tugas ini."
			}
			m.jobs[j.ID] = j
		}
	}
	m.snapshots = st.Snapshots
	for i := range m.snapshots {
		snap := &m.snapshots[i]
		if snap.restoreBlockedReason() != "" {
			snap.VerifiedRestoreAt = ""
			snap.VerifiedRestorePath = ""
			snap.VerifiedRestoreScope = ""
		}
	}
}

func (m *Manager) saveLocked() error {
	jobs := make([]persistedJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		j.HasPassphrase = j.Passphrase != ""
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].Name < jobs[j].Name
	})

	sort.SliceStable(m.snapshots, func(i, j int) bool {
		left, _ := time.Parse(time.RFC3339Nano, m.snapshots[i].CreatedAt)
		right, _ := time.Parse(time.RFC3339Nano, m.snapshots[j].CreatedAt)
		return left.After(right)
	})
	raw, err := json.MarshalIndent(persistedState{
		Jobs:      jobs,
		Snapshots: m.snapshots,
	}, "", "  ")
	if err != nil {
		return err
	}
	return stageBackupFile(m.stateFile, func(out *os.File) error {
		_, err := out.Write(raw)
		return err
	})
}

func randomID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().Format("20060102150405"), hex.EncodeToString(b[:]))
}

func (m *Manager) Status(ctx context.Context) map[string]any {
	tools := DetectTools(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()

	jobs := make([]BackupJob, 0, len(m.jobs))
	for _, pj := range m.jobs {
		pub := pj.BackupJob
		pub.HasPassphrase = pj.Passphrase != ""
		jobs = append(jobs, pub)
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].Name < jobs[j].Name
	})
	snaps := append([]BackupSnapshot{}, m.snapshots...)
	for i := range snaps {
		snaps[i].RestoreBlockedReason = snaps[i].restoreBlockedReason()
	}
	return map[string]any{
		"tools":     tools,
		"jobs":      jobs,
		"snapshots": snaps,
	}
}

func (m *Manager) ListJobs() []BackupJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]BackupJob, 0, len(m.jobs))
	for _, pj := range m.jobs {
		pub := pj.BackupJob
		pub.HasPassphrase = pj.Passphrase != ""
		out = append(out, pub)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func normalizeNASFolder(raw string) (string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if cleaned == "" {
		return "", errors.New("folder sumber tidak boleh kosong")
	}
	if HasPathTraversal(cleaned) {
		return "", fmt.Errorf("jalur folder tidak valid: %q", raw)
	}
	cleaned = "/" + strings.TrimPrefix(cleaned, "/")
	if cleaned == "/" {
		return "", errors.New("pilih subfolder spesifik (mis. /Documents atau /Media), bukan root '/'")
	}
	return cleaned, nil
}

func (m *Manager) resolveSourceHostDirs(folders []string) ([]namedDir, error) {
	if len(folders) == 0 {
		folders = []string{"/Documents"}
	}
	absRoot, err := filepath.Abs(m.nasRoot)
	if err != nil {
		return nil, err
	}
	evalRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		evalRoot = absRoot
	}

	seen := make(map[string]bool)
	labels := make(map[string]string)
	var out []namedDir
	for _, raw := range folders {
		norm, err := normalizeNASFolder(raw)
		if err != nil {
			return nil, err
		}
		if seen[norm] {
			continue
		}
		seen[norm] = true
		rel := strings.TrimPrefix(norm, "/")
		hostPath := filepath.Join(absRoot, filepath.FromSlash(rel))
		if evalPath, evalErr := filepath.EvalSymlinks(hostPath); evalErr == nil {
			if evalPath != evalRoot && !strings.HasPrefix(evalPath, evalRoot+string(os.PathSeparator)) {
				return nil, fmt.Errorf("folder sumber %s mengarah keluar dari NAS", norm)
			}
		}
		label := strings.ReplaceAll(rel, "/", "_")
		if other := labels[label]; other != "" {
			return nil, fmt.Errorf("folder %s dan %s mempunyai nama arsip yang sama", other, norm)
		}
		labels[label] = norm
		out = append(out, namedDir{Label: label, HostPath: hostPath})
	}
	return out, nil
}

func isProtectedHostRoot(absTarget string) bool {
	cleaned := filepath.Clean(absTarget)
	switch cleaned {
	case "/", "/boot", "/boot/efi", "/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/proc", "/sys", "/dev", "/run":
		return true
	}
	return false
}

func (m *Manager) resolveTargetHostDir(engine, rawTarget string) (displayTarget string, hostDir string, isRemote bool, err error) {
	trimmed := strings.TrimSpace(rawTarget)
	if trimmed == "" {
		return "", "", false, errors.New("lokasi tujuan cadangan wajib diisi")
	}
	if strings.ContainsAny(trimmed, "\x00\r\n") || HasPathTraversal(trimmed) {
		return "", "", false, errors.New("jalur tujuan cadangan tidak valid")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", "", false, errors.New("jalur tujuan tidak boleh diawali '-'")
	}

	// Rclone remotes look like "remote:bucket/path" (note Windows drive letters are single char "C:")
	if engine == "rclone" && strings.Contains(trimmed, ":") && len(filepath.VolumeName(trimmed)) == 0 {
		return trimmed, trimmed, true, nil
	}

	slash := strings.ReplaceAll(trimmed, "\\", "/")
	absTemp := filepath.Clean(os.TempDir())
	absClean := filepath.Clean(trimmed)
	isHostMount := strings.HasPrefix(slash, "/mnt/") ||
		strings.HasPrefix(slash, "/media/") ||
		strings.HasPrefix(slash, "/run/media/") ||
		filepath.VolumeName(absClean) != "" ||
		strings.HasPrefix(absClean, absTemp)

	if isHostMount {
		if isProtectedHostRoot(absClean) {
			return "", "", false, fmt.Errorf("lokasi sistem %s dilarang sebagai tujuan backup", absClean)
		}
		return trimmed, absClean, false, nil
	}

	// Treat as NAS-relative subpath (e.g. /Backups/Cadangan-Harian)
	normRel := strings.TrimPrefix(slash, "/")
	if normRel == "" {
		return "", "", false, errors.New("tujuan backup tidak boleh root NAS '/'")
	}
	absRoot, err := filepath.Abs(m.nasRoot)
	if err != nil {
		return "", "", false, err
	}
	targetHost := filepath.Join(absRoot, filepath.FromSlash(normRel))
	if targetHost != absRoot && !strings.HasPrefix(targetHost, absRoot+string(os.PathSeparator)) {
		return "", "", false, errors.New("jalur tujuan backup berada di luar NAS")
	}
	return "/" + normRel, targetHost, false, nil
}

func (m *Manager) UpsertJob(req BackupJobRequest) (BackupJob, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return BackupJob{}, errors.New("nama tugas backup harus 1-80 karakter")
	}
	engine := strings.ToLower(strings.TrimSpace(req.Engine))
	if engine == "" {
		engine = "native"
	}
	switch engine {
	case "native", "restic", "rclone":
	default:
		return BackupJob{}, fmt.Errorf("engine backup tidak dikenal: %q", req.Engine)
	}
	schedule := strings.ToLower(strings.TrimSpace(req.Schedule))
	if schedule == "" {
		schedule = "manual"
	}
	switch schedule {
	case "manual", "daily", "weekly":
	default:
		return BackupJob{}, fmt.Errorf("jadwal tidak valid: %q (gunakan manual, daily, atau weekly)", req.Schedule)
	}
	if req.Hour < 0 || req.Hour > 23 {
		return BackupJob{}, errors.New("jam jadwal harus antara 0 dan 23")
	}
	if req.DayOfWeek < 0 || req.DayOfWeek > 6 {
		return BackupJob{}, errors.New("hari jadwal harus antara 0 (Minggu) dan 6 (Sabtu)")
	}
	keepLast := req.KeepLast
	if keepLast <= 0 {
		keepLast = 7
	}
	if keepLast > 90 {
		keepLast = 90
	}

	includeApps, err := normalizeIncludeApps(req.IncludeApps)
	if err != nil {
		return BackupJob{}, err
	}
	rawSources := req.SourceFolders
	if len(rawSources) == 0 && !req.IncludeSystemState && len(includeApps) == 0 {
		rawSources = []string{"/Documents"}
	}
	cleanSources := make([]string, 0, len(rawSources))
	seenSources := make(map[string]bool, len(rawSources))
	if len(rawSources) > 0 {
		if _, err := m.resolveSourceHostDirs(rawSources); err != nil {
			return BackupJob{}, err
		}
		for _, s := range rawSources {
			norm, err := normalizeNASFolder(s)
			if err != nil {
				return BackupJob{}, err
			}
			label := strings.ReplaceAll(strings.TrimPrefix(norm, "/"), "/", "_")
			if label == systemArchivePrefix || strings.HasPrefix(label, systemArchivePrefix+"_") {
				return BackupJob{}, fmt.Errorf("nama folder %s dicadangkan untuk arsip sistem", norm)
			}
			if seenSources[norm] {
				continue
			}
			seenSources[norm] = true
			cleanSources = append(cleanSources, norm)
		}
	}

	displayTarget, _, remote, err := m.resolveTargetHostDir(engine, req.TargetPath)
	if err != nil {
		return BackupJob{}, err
	}
	volumeUUID := strings.TrimSpace(req.TargetVolumeUUID)
	if req.RequireExternalDisk || volumeUUID != "" {
		if remote || !isMediaPath(displayTarget) {
			return BackupJob{}, errors.New("pilih folder pada volume eksternal yang terpasang")
		}
		if req.RequireExternalDisk && volumeUUID == "" {
			return BackupJob{}, errors.New("pilih media eksternal untuk mengikat tugas ke UUID volume")
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	id := strings.TrimSpace(req.ID)
	var prev persistedJob
	exists := false
	if id != "" {
		prev, exists = m.jobs[id]
	} else {
		id = randomID("job")
	}

	passphrase := ""
	if req.Encrypted || engine == "restic" {
		if req.ClearPassphrase {
			passphrase = ""
		} else if req.Passphrase != "" {
			if len(req.Passphrase) < 8 {
				return BackupJob{}, errors.New("kata sandi enkripsi minimal 8 karakter")
			}
			passphrase = req.Passphrase
		} else if exists {
			passphrase = prev.Passphrase
		}
		if passphrase == "" {
			return BackupJob{}, errors.New("kata sandi enkripsi wajib diisi saat enkripsi atau Restic diaktifkan")
		}
	}

	pj := persistedJob{
		BackupJob: BackupJob{
			ID:                  id,
			Name:                name,
			SourceFolders:       cleanSources,
			TargetPath:          displayTarget,
			RequireExternalDisk: req.RequireExternalDisk,
			TargetVolumeUUID:    volumeUUID,
			IncludeSystemState:  req.IncludeSystemState,
			IncludeApps:         includeApps,
			Engine:              engine,
			Schedule:            schedule,
			Hour:                req.Hour,
			DayOfWeek:           req.DayOfWeek,
			KeepLast:            keepLast,
			Encrypted:           req.Encrypted || engine == "restic",
			HasPassphrase:       passphrase != "",
			Enabled:             req.Enabled,
			LastRunAt:           prev.LastRunAt,
			LastStatus:          prev.LastStatus,
			LastError:           prev.LastError,
		},
		Passphrase: passphrase,
	}
	m.jobs[id] = pj
	if err := m.saveLocked(); err != nil {
		if exists {
			m.jobs[id] = prev
		} else {
			delete(m.jobs, id)
		}
		return BackupJob{}, fmt.Errorf("gagal menyimpan tugas backup: %w", err)
	}
	m.logFn("INFO", "backup", fmt.Sprintf("Saved backup job %s (%s -> %s, %s)", pj.Name, pj.Engine, pj.TargetPath, pj.Schedule))
	return pj.BackupJob, nil
}

func (m *Manager) DeleteJob(id string) error {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return fmt.Errorf("tugas backup tidak ditemukan: %s", id)
	}
	if job.LastStatus == "running" {
		return errors.New("tugas backup ini sedang berjalan")
	}
	delete(m.jobs, id)
	if err := m.saveLocked(); err != nil {
		m.jobs[id] = job
		return err
	}
	m.logFn("WARN", "backup", "Deleted backup job "+id)
	return nil
}

func (m *Manager) RunJob(ctx context.Context, jobID string) (BackupSnapshot, error) {
	m.mu.Lock()
	pj, ok := m.jobs[strings.TrimSpace(jobID)]
	if !ok {
		m.mu.Unlock()
		return BackupSnapshot{}, fmt.Errorf("tugas backup tidak ditemukan: %s", jobID)
	}
	if pj.LastStatus == "running" {
		m.mu.Unlock()
		return BackupSnapshot{}, errors.New("tugas backup ini sedang berjalan")
	}
	running := pj
	running.LastStatus = "running"
	running.LastError = ""
	m.jobs[pj.ID] = running
	if err := m.saveLocked(); err != nil {
		m.jobs[pj.ID] = pj
		m.mu.Unlock()
		return BackupSnapshot{}, fmt.Errorf("gagal menyimpan status backup: %w", err)
	}
	m.mu.Unlock()

	snap, runErr := m.executeJob(ctx, pj)

	m.mu.Lock()
	cur, exists := m.jobs[pj.ID]
	if exists {
		cur.LastRunAt = time.Now().Format(time.RFC3339)
		if runErr != nil {
			cur.LastStatus = "error"
			cur.LastError = runErr.Error()
		} else {
			cur.LastStatus = "success"
			cur.LastError = ""
		}
		m.jobs[pj.ID] = cur
	}
	if snap.ID != "" {
		m.snapshots = append([]BackupSnapshot{snap}, m.snapshots...)
	}
	if err := m.saveLocked(); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("gagal menyimpan hasil backup: %w", err))
		cur := m.jobs[pj.ID]
		cur.LastStatus = "error"
		cur.LastError = runErr.Error()
		m.jobs[pj.ID] = cur
	}
	cb := m.onFailureFn
	m.mu.Unlock()

	if runErr != nil {
		m.logFn("ERROR", "backup", fmt.Sprintf("Backup '%s' gagal: %v", pj.Name, runErr))
		if cb != nil {
			cb(pj.BackupJob, runErr)
		}
		return snap, runErr
	}
	m.pruneJobSnapshots(ctx, snap, pj.KeepLast, pj.Passphrase)
	m.logFn("INFO", "backup", fmt.Sprintf("Backup '%s' selesai (%d berkas, %d byte)", pj.Name, snap.FileCount, snap.SizeBytes))
	return snap, nil
}

func (m *Manager) executeJob(ctx context.Context, pj persistedJob) (snap BackupSnapshot, runErr error) {
	snap = BackupSnapshot{
		ID: randomID("snap"), JobID: pj.ID, JobName: pj.Name, CreatedAt: time.Now().Format(time.RFC3339Nano),
		Engine: pj.Engine, TargetPath: pj.TargetPath, Status: "completed", Encrypted: pj.Encrypted,
	}
	defer func() {
		if runErr != nil {
			snap.Status = "failed"
			snap.Error = runErr.Error()
		}
	}()

	hooks := m.systemHooks()
	hasSystemBundle := pj.IncludeSystemState || len(pj.IncludeApps) > 0
	var nasDirs []namedDir
	if len(pj.SourceFolders) > 0 || !hasSystemBundle {
		var err error
		nasDirs, err = m.resolveSourceHostDirs(pj.SourceFolders)
		if err != nil {
			return snap, err
		}
	}
	for _, source := range nasDirs {
		if source.Label == systemArchivePrefix || strings.HasPrefix(source.Label, systemArchivePrefix+"_") {
			return snap, fmt.Errorf("nama folder %s dicadangkan untuk arsip sistem", source.Label)
		}
		info, err := os.Lstat(source.HostPath)
		if err != nil {
			return snap, fmt.Errorf("folder sumber %s tidak dapat diakses: %w", source.Label, err)
		}
		if !info.IsDir() {
			return snap, fmt.Errorf("sumber backup %s harus berupa folder", source.Label)
		}
	}
	displayTarget, targetHost, isRemote, err := m.resolveTargetHostDir(pj.Engine, pj.TargetPath)
	if err != nil {
		return snap, err
	}
	snap.TargetPath = displayTarget
	snap.IncludesSystemState = pj.IncludeSystemState
	if len(pj.IncludeApps) > 0 {
		snap.IncludedApps = append([]string(nil), pj.IncludeApps...)
	}
	if !isRemote {
		if isMediaPath(displayTarget) || pj.RequireExternalDisk || pj.TargetVolumeUUID != "" {
			media, held, err := m.checkBackupMedia(ctx, targetHost, pj.BackupJob, nasDirs)
			if err != nil {
				return snap, err
			}
			defer held.Close()
			snap.SeparatePhysicalDisk = media.SeparateDisk
			snap.TargetVolumeUUID = media.UUID
		}
		if err := os.MkdirAll(targetHost, 0o755); err != nil {
			return snap, fmt.Errorf("tidak dapat membuat folder tujuan backup %s: %w", displayTarget, err)
		}
		snap.SeparateDevice, snap.DeviceVerifiable = true, true
		for _, source := range nasDirs {
			separate, known := SameFilesystemDevice(source.HostPath, targetHost)
			if known && !separate {
				snap.SeparateDevice, snap.DeviceVerifiable = false, true
				break
			}
			if !known {
				snap.SeparateDevice, snap.DeviceVerifiable = false, false
			}
		}
	}

	srcDirs := append([]namedDir(nil), nasDirs...)
	scope := &RecoveryScope{
		Folders:     append([]string(nil), pj.SourceFolders...),
		SystemState: pj.IncludeSystemState,
	}
	if len(pj.IncludeApps) > 0 {
		scope.Apps = append([]string(nil), pj.IncludeApps...)
		scope.AppConsistency = make(map[string]string, len(pj.IncludeApps))
	}
	if hasSystemBundle {
		if err := os.MkdirAll(m.tmpDir, 0o700); err != nil {
			return snap, fmt.Errorf("tidak dapat menyiapkan ruang staging state sistem: %w", err)
		}
		bundleStage, err := os.MkdirTemp(m.tmpDir, "system-bundle-")
		if err != nil {
			return snap, err
		}
		defer os.RemoveAll(bundleStage)

		if pj.IncludeSystemState {
			stateDir := filepath.Join(bundleStage, "state")
			if err := os.MkdirAll(stateDir, 0o700); err != nil {
				return snap, err
			}
			authDBSrc := filepath.Join(m.dataDir, "kidea.db")
			if hooks.ExportAuthDB != nil {
				if err := hooks.ExportAuthDB(ctx, filepath.Join(stateDir, "kidea.db")); err != nil {
					return snap, err
				}
			} else if _, err := os.Lstat(authDBSrc); err == nil {
				return snap, errors.New("hook ekspor SQLite kidea.db belum dikonfigurasi")
			}
			for _, cfg := range systemStateConfigFiles {
				src := filepath.Join(m.dataDir, cfg)
				if err := copyRegularFileIfExists(src, filepath.Join(stateDir, cfg)); err != nil {
					return snap, fmt.Errorf("gagal menyalin konfigurasi %s: %w", cfg, err)
				}
			}
			appsMetaSrc := filepath.Join(m.dataDir, "apps")
			if info, err := os.Lstat(appsMetaSrc); err == nil && info.IsDir() {
				if err := copyDirNoSymlinks(appsMetaSrc, filepath.Join(stateDir, "apps")); err != nil {
					return snap, fmt.Errorf("gagal menyalin konfigurasi aplikasi: %w", err)
				}
			}
			srcDirs = append(srcDirs, namedDir{Label: systemArchivePrefix + "/state", HostPath: stateDir})
		}

		if len(pj.IncludeApps) > 0 {
			if hooks.AppControl == nil {
				return snap, errors.New("hook kontrol aplikasi untuk backup AppData belum dikonfigurasi")
			}
			appDataDir := strings.TrimSpace(hooks.AppControl.AppDataDir())
			if appDataDir == "" {
				return snap, errors.New("direktori AppData belum dikonfigurasi")
			}
			absAppDataRoot, err := filepath.Abs(appDataDir)
			if err != nil {
				return snap, err
			}
			evalAppDataRoot, err := filepath.EvalSymlinks(absAppDataRoot)
			if err != nil {
				evalAppDataRoot = absAppDataRoot
			}
			for _, rawID := range pj.IncludeApps {
				appID := rawID
				if !validBackupAppID(appID) {
					return snap, fmt.Errorf("ID aplikasi backup tidak valid: %q", appID)
				}
				appDataPath := filepath.Join(absAppDataRoot, appID)
				info, err := os.Lstat(appDataPath)
				if err != nil {
					return snap, fmt.Errorf("data aplikasi %s tidak dapat diakses: %w", appID, err)
				}
				if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
					return snap, fmt.Errorf("jalur data aplikasi %s harus berupa direktori biasa", appID)
				}
				if evalPath, evalErr := filepath.EvalSymlinks(appDataPath); evalErr == nil {
					if evalPath != evalAppDataRoot && !strings.HasPrefix(evalPath, evalAppDataRoot+string(os.PathSeparator)) {
						return snap, fmt.Errorf("data aplikasi %s mengarah keluar dari AppData", appID)
					}
				}
				wasRunning, err := hooks.AppControl.PauseForBackup(ctx, appID)
				if err != nil {
					return snap, fmt.Errorf("gagal menyiapkan aplikasi %s untuk backup: %w", appID, err)
				}
				if wasRunning {
					scope.AppConsistency[appID] = "stopped"
					pausedID := appID
					defer func() {
						resumeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
						defer cancel()
						if rErr := hooks.AppControl.ResumeAfterBackup(resumeCtx, pausedID); rErr != nil {
							m.logFn("ERROR", "backup", fmt.Sprintf("Gagal menyalakan kembali aplikasi %s setelah backup: %v", pausedID, rErr))
						}
					}()
				} else {
					scope.AppConsistency[appID] = "inactive"
				}
				srcDirs = append(srcDirs, namedDir{Label: systemArchivePrefix + "/appdata/" + appID, HostPath: appDataPath})

				if !pj.IncludeSystemState {
					appMetaSrc := filepath.Join(m.dataDir, "apps", appID)
					if metaInfo, err := os.Lstat(appMetaSrc); err == nil && metaInfo.IsDir() {
						appMetaDst := filepath.Join(bundleStage, "state", "apps", appID)
						if err := copyDirNoSymlinks(appMetaSrc, appMetaDst); err != nil {
							return snap, fmt.Errorf("gagal menyalin konfigurasi aplikasi %s: %w", appID, err)
						}
						srcDirs = append(srcDirs, namedDir{Label: systemArchivePrefix + "/state/apps/" + appID, HostPath: appMetaDst})
					}
				}
			}
		}
	}

	switch pj.Engine {
	case "native", "rclone":
		excluded := targetHost
		if isRemote {
			excluded = ""
		}
		archiveName := fmt.Sprintf("kidea-%s-%s.tar.gz", sanitizeFileSlug(pj.Name), snap.ID)
		if pj.Encrypted {
			archiveName += ".kidea.enc"
		}
		target := filepath.Join(targetHost, archiveName)
		output := target
		if pj.Engine == "rclone" {
			if isRemote {
				target = rcloneArchivePath(targetHost, archiveName)
			}
			output = filepath.Join(m.tmpDir, archiveName)
			defer os.Remove(output)
		}

		digest := sha256.New()
		err = stageBackupFile(output, func(out *os.File) error {
			dest := io.MultiWriter(out, digest)
			pack := func(w io.Writer) error {
				var err error
				snap.FileCount, err = writeTarGzArchive(w, srcDirs, excluded)
				return err
			}
			if pj.Encrypted {
				return throughPipe(pack, func(r io.Reader) error {
					return encryptArchive(r, dest, pj.Passphrase)
				})
			}
			return pack(dest)
		})
		if err != nil {
			return snap, err
		}
		info, err := os.Stat(output)
		if err != nil {
			return snap, err
		}
		snap.SizeBytes = info.Size()
		snap.SHA256 = hex.EncodeToString(digest.Sum(nil))
		if pj.Engine == "rclone" {
			if out, err := runRcloneCommand(ctx, "copyto", "--immutable", output, target); err != nil {
				return snap, fmt.Errorf("rclone gagal mengirim arsip: %w (%s)", err, strings.TrimSpace(string(out)))
			}
		} else {
			hostname, _ := os.Hostname()
			if err := writeRecoveryManifest(output, snap, scope, hostname, hooks.KideaVersion); err != nil {
				return snap, errors.Join(err, os.Remove(output))
			}
		}
		snap.ArchivePath = target
		return snap, nil

	case "restic":
		absTarget, err := filepath.EvalSymlinks(targetHost)
		if err != nil {
			return snap, err
		}
		for _, source := range srcDirs {
			absSource, err := filepath.EvalSymlinks(source.HostPath)
			if err != nil {
				return snap, err
			}
			if absTarget == absSource || strings.HasPrefix(absTarget, absSource+string(filepath.Separator)) {
				return snap, errors.New("repositori Restic harus berada di luar folder sumber")
			}
		}
		if _, err := os.Stat(filepath.Join(targetHost, "config")); errors.Is(err, os.ErrNotExist) {
			if out, err := runResticCommand(ctx, pj.Passphrase, "init", "-r", targetHost); err != nil {
				return snap, fmt.Errorf("restic init gagal: %w (%s)", err, strings.TrimSpace(string(out)))
			}
		}
		tagHash := sha256.Sum256([]byte(pj.ID))
		tag := fmt.Sprintf("kidea-%x", tagHash)
		args := []string{"backup", "--json", "-r", targetHost, "--tag", tag, "--"}
		for _, source := range srcDirs {
			args = append(args, source.HostPath)
		}
		out, err := runResticCommand(ctx, pj.Passphrase, args...)
		if err != nil {
			return snap, fmt.Errorf("restic backup gagal: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		summary, err := readResticBackupSummary(out)
		if err != nil {
			return snap, err
		}
		snap.ArchivePath = targetHost
		snap.ResticSnapshotID = summary.SnapshotID
		snap.FileCount = summary.FileCount
		snap.SizeBytes = summary.SizeBytes
		return snap, nil
	}

	return snap, errors.New("engine tidak didukung")
}

func rcloneArchivePath(target, name string) string {
	if strings.HasSuffix(target, ":") {
		return target + name
	}
	return strings.TrimRight(target, "/") + "/" + name
}

func normalizeIncludeApps(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item)
		if id == "" {
			continue
		}
		if !validBackupAppID(id) {
			return nil, fmt.Errorf("ID aplikasi tidak valid untuk backup: %q", item)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

func copyRegularFileIfExists(src, dst string) error {
	info, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil
	}
	return copyRegularFile(src, dst, info.Mode().Perm())
}

func copyRegularFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if mode == 0 {
		mode = 0o600
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyDirNoSymlinks(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(cur string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasPrefix(strings.ToLower(d.Name()), storage.StagingPrefix) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(srcDir, cur)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		return copyRegularFile(cur, target, info.Mode().Perm())
	})
}

func sanitizeFileSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '_' {
			b.WriteByte('-')
		}
		if b.Len() >= 28 {
			break
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "backup"
	}
	return res
}

// Keep archive data in flight. Closing the read end wakes the producer on early failure.
func throughPipe(produce func(io.Writer) error, consume func(io.Reader) error) error {
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := produce(writer)
		writer.CloseWithError(err)
		done <- err
	}()
	err := consume(reader)
	reader.CloseWithError(err)
	writeErr := <-done
	if err != nil {
		return err
	}
	return writeErr
}

func stageBackupFile(finalPath string, write func(*os.File) error) error {
	out, err := os.CreateTemp(filepath.Dir(finalPath), storage.StagingPrefix+"backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	if err := write(out); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), finalPath)
}

func (m *Manager) pruneJobSnapshots(ctx context.Context, current BackupSnapshot, keepLast int, passphrase string) {
	if keepLast <= 0 || current.Engine == "rclone" {
		return
	}
	m.mu.Lock()
	var matching []BackupSnapshot
	for _, snap := range m.snapshots {
		if snap.JobID == current.JobID && snap.Engine == current.Engine && snap.TargetPath == current.TargetPath &&
			snap.TargetVolumeUUID == current.TargetVolumeUUID && snap.Status == "completed" {
			matching = append(matching, snap)
		}
	}
	m.mu.Unlock()
	if len(matching) <= keepLast {
		return
	}
	if isMediaPath(current.TargetPath) {
		_, held, err := m.checkBackupMedia(ctx, current.TargetPath, BackupJob{TargetVolumeUUID: current.TargetVolumeUUID}, nil)
		if err != nil {
			m.logFn("WARN", "backup", fmt.Sprintf("Retensi ditunda karena media tidak siap: %v", err))
			return
		}
		defer held.Close()
	}

	removed := make(map[string]bool)
	if current.Engine == "restic" {
		args := []string{"forget", "-r", current.ArchivePath, "--prune", "--"}
		for _, snap := range matching[keepLast:] {
			if snap.ArchivePath == current.ArchivePath && validResticSnapshotID(snap.ResticSnapshotID) {
				args = append(args, snap.ResticSnapshotID)
				removed[snap.ID] = true
			}
		}
		if len(removed) > 0 {
			if out, err := runResticCommand(ctx, passphrase, args...); err != nil {
				m.logFn("WARN", "backup", fmt.Sprintf("Retensi Restic gagal: %v (%s)", err, strings.TrimSpace(string(out))))
				return
			}
		}
	} else {
		inUse := make(map[string]bool)
		for _, snap := range matching[:keepLast] {
			inUse[snap.ArchivePath] = true
		}
		for _, snap := range matching[keepLast:] {
			if snap.ArchivePath != "" && !inUse[snap.ArchivePath] {
				if err := removeNativeArchive(snap.ArchivePath); err != nil {
					m.logFn("WARN", "backup", fmt.Sprintf("Retensi arsip gagal: %v", err))
					continue
				}
			}
			removed[snap.ID] = true
		}
	}
	if len(removed) == 0 {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	kept := make([]BackupSnapshot, 0, len(m.snapshots))
	for _, s := range m.snapshots {
		if !removed[s.ID] {
			kept = append(kept, s)
		}
	}
	m.snapshots = kept
	if err := m.saveLocked(); err != nil {
		m.logFn("ERROR", "backup", fmt.Sprintf("Status retensi tidak tersimpan: %v", err))
	}
}

func (m *Manager) DeleteSnapshot(snapshotID string) error {
	id := strings.TrimSpace(snapshotID)
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.snapshots {
		if s.ID == id {
			if s.Engine == "native" && s.ArchivePath != "" && isMediaPath(s.TargetPath) {
				_, held, err := m.checkBackupMedia(context.Background(), s.TargetPath, BackupJob{TargetVolumeUUID: s.TargetVolumeUUID}, nil)
				if err != nil {
					return fmt.Errorf("penghapusan ditunda karena media tidak siap: %w", err)
				}
				defer held.Close()
			}
			prev := append([]BackupSnapshot(nil), m.snapshots...)
			m.snapshots = append(m.snapshots[:i], m.snapshots[i+1:]...)
			if err := m.saveLocked(); err != nil {
				m.snapshots = prev
				return err
			}
			if s.Engine != "native" || s.ArchivePath == "" {
				return nil
			}
			for _, other := range m.snapshots {
				if s.ArchivePath == other.ArchivePath {
					return nil
				}
			}
			if err := removeNativeArchive(s.ArchivePath); err != nil {
				m.logFn("WARN", "backup", fmt.Sprintf("Catatan snapshot dihapus, arsip tetap tersimpan: %v", err))
			}
			return nil
		}
	}
	return fmt.Errorf("snapshot tidak ditemukan: %s", id)
}

func (s BackupSnapshot) restoreBlockedReason() string {
	if s.Status != "completed" {
		return "Backup gagal dan belum dapat dipulihkan."
	}
	switch s.Engine {
	case "restic":
		if !validResticSnapshotID(s.ResticSnapshotID) {
			return "Snapshot Restic lama belum memiliki ID yang pasti. Pilih versi yang benar langsung dari repositori Restic."
		}
	case "rclone":
		if s.SHA256 == "" {
			return "Salinan Rclone lama belum memiliki versi arsip. Periksa berkas langsung di lokasi tujuan backup."
		}
	case "native":
		if s.SHA256 == "" {
			return "Arsip belum memiliki checksum SHA-256 untuk verifikasi."
		}
	}
	if s.FileCount <= 0 {
		return "Backup ini tidak mencatat berkas yang dapat dipulihkan."
	}
	return ""
}

func (m *Manager) RestoreSnapshot(ctx context.Context, snapshotID, passphraseOverride string, sampleOnly bool) (RestoreResult, error) {
	id := strings.TrimSpace(snapshotID)
	m.mu.Lock()
	var targetIdx = -1
	var snap BackupSnapshot
	var jobPass string
	for i, s := range m.snapshots {
		if s.ID == id {
			targetIdx = i
			snap = s
			if pj, ok := m.jobs[s.JobID]; ok {
				jobPass = pj.Passphrase
			}
			break
		}
	}
	m.mu.Unlock()

	if targetIdx < 0 {
		return RestoreResult{}, fmt.Errorf("snapshot tidak ditemukan: %s", id)
	}
	if reason := snap.restoreBlockedReason(); reason != "" {
		return RestoreResult{}, errors.New(reason)
	}
	if sampleOnly && snap.Engine == "restic" {
		return RestoreResult{}, errors.New("pilih pemulihan penuh untuk snapshot Restic")
	}

	pass := passphraseOverride
	if pass == "" {
		pass = jobPass
	}

	stage, err := m.newRestoreStage()
	if err != nil {
		return RestoreResult{}, err
	}
	defer os.RemoveAll(stage)

	var filesRestored int
	var sampleFile string

	switch snap.Engine {
	case "native", "rclone":
		archivePath := snap.ArchivePath
		if snap.Engine == "rclone" {
			downloadDir, err := os.MkdirTemp(m.tmpDir, "rclone-")
			if err != nil {
				return RestoreResult{}, err
			}
			defer os.RemoveAll(downloadDir)
			archivePath = filepath.Join(downloadDir, "archive")
			if out, err := runRcloneCommand(ctx, "copyto", snap.ArchivePath, archivePath); err != nil {
				return RestoreResult{}, fmt.Errorf("rclone gagal mengambil arsip: %w (%s)", err, strings.TrimSpace(string(out)))
			}
		}
		archive, err := os.Open(archivePath)
		if err != nil {
			return RestoreResult{}, err
		}
		defer archive.Close()
		input := recoveryReader{ctx, archive}
		digest := sha256.New()
		if _, err := io.Copy(digest, input); err != nil {
			return RestoreResult{}, err
		}
		if !strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), snap.SHA256) {
			return RestoreResult{}, errors.New("verifikasi integritas SHA-256 gagal: arsip mungkin rusak atau dimodifikasi")
		}
		if _, err := archive.Seek(0, io.SeekStart); err != nil {
			return RestoreResult{}, err
		}
		filesRestored, sampleFile, err = restoreStream(input, stage, snap.Encrypted, pass, sampleOnly)
		if err != nil {
			return RestoreResult{}, err
		}

	case "restic":
		if pass == "" {
			return RestoreResult{}, errors.New("kata sandi Restic diperlukan untuk memulihkan snapshot")
		}
		if out, err := runResticCommand(ctx, pass, "restore", snap.ResticSnapshotID, "-r", snap.ArchivePath, "--target", stage, "--verify"); err != nil {
			return RestoreResult{}, fmt.Errorf("restic restore gagal: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		if err := filepath.WalkDir(stage, func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.Type().IsRegular() {
				filesRestored++
			}
			return err
		}); err != nil {
			return RestoreResult{}, err
		}

	default:
		return RestoreResult{}, errors.New("engine tidak mendukung pemulihan otomatis")
	}

	if filesRestored == 0 || (!sampleOnly && filesRestored != snap.FileCount) {
		return RestoreResult{}, fmt.Errorf("pemulihan menghasilkan %d berkas dari %d berkas yang tercatat", filesRestored, snap.FileCount)
	}
	if err := ctx.Err(); err != nil {
		return RestoreResult{}, err
	}
	relRestore, err := publishRestore(stage)
	if err != nil {
		return RestoreResult{}, err
	}

	verifiedAt := time.Now().Format(time.RFC3339)
	m.mu.Lock()
	for i := range m.snapshots {
		if m.snapshots[i].ID == id {
			prior := m.snapshots[i]
			m.snapshots[i].VerifiedRestoreAt = verifiedAt
			m.snapshots[i].VerifiedRestorePath = relRestore
			m.snapshots[i].VerifiedRestoreScope = "full"
			if sampleOnly {
				m.snapshots[i].VerifiedRestoreScope = "sample"
			}
			if err := m.saveLocked(); err != nil {
				m.snapshots[i] = prior
				m.logFn("WARN", "backup", fmt.Sprintf("Berkas dipulihkan ke %s tetapi status tidak tersimpan: %v", relRestore, err))
			}
			break
		}
	}
	m.mu.Unlock()

	m.logFn("INFO", "backup", fmt.Sprintf("Pemulihan terverifikasi snapshot %s ke %s (%d berkas)", id, relRestore, filesRestored))
	return RestoreResult{
		SnapshotID:    id,
		RestoredPath:  relRestore,
		FilesRestored: filesRestored,
		SampleFile:    sampleFile,
		VerifiedAt:    verifiedAt,
	}, nil
}

// isJobDue determines whether a scheduled job should run at time now without repeating in the same schedule slot.
func isJobDue(job BackupJob, now time.Time) bool {
	if !job.Enabled || job.LastStatus == "running" {
		return false
	}
	switch job.Schedule {
	case "daily":
		if now.Hour() != job.Hour {
			return false
		}
		if last, err := time.Parse(time.RFC3339, job.LastRunAt); err == nil {
			if last.Year() == now.Year() && last.YearDay() == now.YearDay() && last.Hour() == now.Hour() {
				return false
			}
		}
		return true
	case "weekly":
		if int(now.Weekday()) != job.DayOfWeek || now.Hour() != job.Hour {
			return false
		}
		if last, err := time.Parse(time.RFC3339, job.LastRunAt); err == nil {
			y1, w1 := last.ISOWeek()
			y2, w2 := now.ISOWeek()
			if y1 == y2 && w1 == w2 && last.Hour() == now.Hour() {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// Start runs a single lightweight 60s scheduler ticker to trigger due daily/weekly backup jobs.
func (m *Manager) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				for _, job := range m.ListJobs() {
					if isJobDue(job, now) {
						runCtx, cancel := context.WithTimeout(ctx, 2*time.Hour)
						_, _ = m.RunJob(runCtx, job.ID)
						cancel()
					}
				}
			}
		}
	}()
}
