// SPDX-License-Identifier: Apache-2.0

package backup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Manager manages scheduled backup policies, snapshots, encryption, and verified restores.
type Manager struct {
	mu          sync.Mutex
	stateFile   string
	tmpDir      string
	nasRoot     string
	jobs        map[string]persistedJob
	snapshots   []BackupSnapshot
	logFn       func(level, source, msg string)
	onFailureFn func(job BackupJob, err error)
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

func (m *Manager) load() {
	raw, err := os.ReadFile(m.stateFile)
	if err != nil {
		return
	}
	var st persistedState
	if json.Unmarshal(raw, &st) != nil {
		return
	}
	for _, j := range st.Jobs {
		if j.ID != "" {
			j.HasPassphrase = j.Passphrase != ""
			m.jobs[j.ID] = j
		}
	}
	m.snapshots = st.Snapshots
}

func (m *Manager) saveLocked() {
	jobs := make([]persistedJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		j.HasPassphrase = j.Passphrase != ""
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].Name < jobs[j].Name
	})

	sort.Slice(m.snapshots, func(i, j int) bool {
		return m.snapshots[i].CreatedAt > m.snapshots[j].CreatedAt
	})
	if len(m.snapshots) > 200 {
		m.snapshots = m.snapshots[:200]
	}

	raw, err := json.MarshalIndent(persistedState{
		Jobs:      jobs,
		Snapshots: m.snapshots,
	}, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.stateFile, raw, 0o600)
	}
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
	snaps := append([]BackupSnapshot(nil), m.snapshots...)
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

	if _, err := m.resolveSourceHostDirs(req.SourceFolders); err != nil {
		return BackupJob{}, err
	}
	cleanSources := make([]string, 0, len(req.SourceFolders))
	for _, s := range req.SourceFolders {
		norm, err := normalizeNASFolder(s)
		if err != nil {
			return BackupJob{}, err
		}
		cleanSources = append(cleanSources, norm)
	}
	if len(cleanSources) == 0 {
		cleanSources = []string{"/Documents"}
	}

	displayTarget, _, _, err := m.resolveTargetHostDir(engine, req.TargetPath)
	if err != nil {
		return BackupJob{}, err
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
			ID:            id,
			Name:          name,
			SourceFolders: cleanSources,
			TargetPath:    displayTarget,
			Engine:        engine,
			Schedule:      schedule,
			Hour:          req.Hour,
			DayOfWeek:     req.DayOfWeek,
			KeepLast:      keepLast,
			Encrypted:     req.Encrypted || engine == "restic",
			HasPassphrase: passphrase != "",
			Enabled:       req.Enabled,
			LastRunAt:     prev.LastRunAt,
			LastStatus:    prev.LastStatus,
			LastError:     prev.LastError,
		},
		Passphrase: passphrase,
	}
	m.jobs[id] = pj
	m.saveLocked()
	m.logFn("INFO", "backup", fmt.Sprintf("Saved backup job %s (%s -> %s, %s)", pj.Name, pj.Engine, pj.TargetPath, pj.Schedule))
	return pj.BackupJob, nil
}

func (m *Manager) DeleteJob(id string) error {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.jobs[id]; !ok {
		return fmt.Errorf("tugas backup tidak ditemukan: %s", id)
	}
	delete(m.jobs, id)
	m.saveLocked()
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
	pj.LastStatus = "running"
	pj.LastError = ""
	m.jobs[pj.ID] = pj
	m.saveLocked()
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
		if runErr == nil {
			m.pruneJobSnapshotsLocked(pj.ID, pj.KeepLast)
		}
	}
	m.saveLocked()
	cb := m.onFailureFn
	m.mu.Unlock()

	if runErr != nil {
		m.logFn("ERROR", "backup", fmt.Sprintf("Backup '%s' gagal: %v", pj.Name, runErr))
		if cb != nil {
			cb(pj.BackupJob, runErr)
		}
		return snap, runErr
	}
	m.logFn("INFO", "backup", fmt.Sprintf("Backup '%s' selesai (%d berkas, %d byte)", pj.Name, snap.FileCount, snap.SizeBytes))
	return snap, nil
}

func (m *Manager) executeJob(ctx context.Context, pj persistedJob) (BackupSnapshot, error) {
	srcDirs, err := m.resolveSourceHostDirs(pj.SourceFolders)
	if err != nil {
		return BackupSnapshot{}, err
	}
	displayTarget, targetHost, isRemote, err := m.resolveTargetHostDir(pj.Engine, pj.TargetPath)
	if err != nil {
		return BackupSnapshot{}, err
	}

	snapID := randomID("snap")
	nowISO := time.Now().Format(time.RFC3339)
	sepDev, devVerifiable := false, false
	if !isRemote {
		sepDev, devVerifiable = SameFilesystemDevice(m.nasRoot, targetHost)
	}

	switch pj.Engine {
	case "native":
		if err := os.MkdirAll(targetHost, 0o755); err != nil {
			return BackupSnapshot{}, fmt.Errorf("tidak dapat membuat folder tujuan backup %s: %w", displayTarget, err)
		}
		stamp := time.Now().Format("20060102-150405")
		tmpTar := filepath.Join(m.tmpDir, snapID+".tar.gz")
		defer func() { _ = os.Remove(tmpTar) }()

		fileCount, err := createTarGzArchive(tmpTar, srcDirs, targetHost)
		if err != nil {
			return BackupSnapshot{
				ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
				Engine: pj.Engine, TargetPath: displayTarget, Status: "failed", Error: err.Error(),
			}, err
		}

		ext := ".tar.gz"
		readySrc := tmpTar
		if pj.Encrypted {
			ext = ".tar.gz.kidea.enc"
			tmpEnc := filepath.Join(m.tmpDir, snapID+ext)
			defer func() { _ = os.Remove(tmpEnc) }()
			if err := EncryptFile(tmpTar, tmpEnc, pj.Passphrase); err != nil {
				return BackupSnapshot{
					ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
					Engine: pj.Engine, TargetPath: displayTarget, Status: "failed", Error: err.Error(),
				}, err
			}
			readySrc = tmpEnc
		}

		finalName := fmt.Sprintf("kidea-%s-%s%s", sanitizeFileSlug(pj.Name), stamp, ext)
		finalPath := filepath.Join(targetHost, finalName)
		stagePath := finalPath + ".tmp"
		if err := copyFileAtomic(readySrc, stagePath, finalPath); err != nil {
			_ = os.Remove(stagePath)
			return BackupSnapshot{
				ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
				Engine: pj.Engine, TargetPath: displayTarget, Status: "failed", Error: err.Error(),
			}, err
		}

		sum, size, err := fileSHA256AndSize(finalPath)
		if err != nil {
			return BackupSnapshot{}, err
		}
		return BackupSnapshot{
			ID:               snapID,
			JobID:            pj.ID,
			JobName:          pj.Name,
			CreatedAt:        nowISO,
			Engine:           pj.Engine,
			ArchivePath:      finalPath,
			FileCount:        fileCount,
			SizeBytes:        size,
			SHA256:           sum,
			Encrypted:        pj.Encrypted,
			SeparateDevice:   sepDev,
			DeviceVerifiable: devVerifiable,
			TargetPath:       displayTarget,
			Status:           "completed",
		}, nil

	case "restic":
		if err := os.MkdirAll(targetHost, 0o755); err != nil {
			return BackupSnapshot{}, err
		}
		if _, err := runResticCommand(ctx, pj.Passphrase, "snapshots", "-r", targetHost); err != nil {
			if initOut, initErr := runResticCommand(ctx, pj.Passphrase, "init", "-r", targetHost); initErr != nil {
				return BackupSnapshot{
					ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
					Engine: "restic", TargetPath: displayTarget, Status: "failed",
					Error: fmt.Sprintf("restic init gagal: %v (%s)", initErr, strings.TrimSpace(string(initOut))),
				}, initErr
			}
		}
		args := []string{"backup", "--json", "-r", targetHost}
		for _, sd := range srcDirs {
			if _, err := os.Stat(sd.HostPath); err == nil {
				args = append(args, sd.HostPath)
			}
		}
		out, err := runResticCommand(ctx, pj.Passphrase, args...)
		if err != nil {
			return BackupSnapshot{
				ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
				Engine: "restic", TargetPath: displayTarget, Status: "failed",
				Error: fmt.Sprintf("restic backup gagal: %v (%s)", err, strings.TrimSpace(string(out))),
			}, err
		}
		_, _ = runResticCommand(ctx, pj.Passphrase, "forget", "-r", targetHost, "--keep-last", strconv.Itoa(pj.KeepLast), "--prune")
		return BackupSnapshot{
			ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
			Engine: "restic", ArchivePath: targetHost, Encrypted: true,
			SeparateDevice: sepDev, DeviceVerifiable: devVerifiable, TargetPath: displayTarget, Status: "completed",
		}, nil

	case "rclone":
		if !isRemote {
			if err := os.MkdirAll(targetHost, 0o755); err != nil {
				return BackupSnapshot{}, err
			}
		}
		for _, sd := range srcDirs {
			if _, err := os.Stat(sd.HostPath); err != nil {
				continue
			}
			destSub := targetHost
			if isRemote {
				destSub = strings.TrimRight(targetHost, "/") + "/" + sd.Label
			} else {
				destSub = filepath.Join(targetHost, sd.Label)
			}
			if out, err := runRcloneCommand(ctx, "copy", sd.HostPath, destSub); err != nil {
				return BackupSnapshot{
					ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
					Engine: "rclone", TargetPath: displayTarget, Status: "failed",
					Error: fmt.Sprintf("rclone gagal: %v (%s)", err, strings.TrimSpace(string(out))),
				}, err
			}
		}
		return BackupSnapshot{
			ID: snapID, JobID: pj.ID, JobName: pj.Name, CreatedAt: nowISO,
			Engine: "rclone", ArchivePath: targetHost, Encrypted: false,
			SeparateDevice: sepDev, DeviceVerifiable: devVerifiable, TargetPath: displayTarget, Status: "completed",
		}, nil
	}

	return BackupSnapshot{}, errors.New("engine tidak didukung")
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

func copyFileAtomic(src, stagePath, finalPath string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 128*1024)
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return werr
			}
		}
		if rerr != nil {
			if rerr.Error() == "EOF" {
				break
			}
			_ = out.Close()
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(stagePath, finalPath)
}

func (m *Manager) pruneJobSnapshotsLocked(jobID string, keepLast int) {
	if keepLast <= 0 {
		return
	}
	var matchingIdx []int
	for i, s := range m.snapshots {
		if s.JobID == jobID && s.Status == "completed" {
			matchingIdx = append(matchingIdx, i)
		}
	}
	if len(matchingIdx) <= keepLast {
		return
	}
	dropSet := make(map[int]bool)
	for _, idx := range matchingIdx[keepLast:] {
		s := m.snapshots[idx]
		if s.Engine == "native" && s.ArchivePath != "" {
			_ = os.Remove(s.ArchivePath)
		}
		dropSet[idx] = true
	}
	kept := make([]BackupSnapshot, 0, len(m.snapshots)-len(dropSet))
	for i, s := range m.snapshots {
		if !dropSet[i] {
			kept = append(kept, s)
		}
	}
	m.snapshots = kept
}

func (m *Manager) DeleteSnapshot(snapshotID string) error {
	id := strings.TrimSpace(snapshotID)
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.snapshots {
		if s.ID == id {
			if s.Engine == "native" && s.ArchivePath != "" {
				_ = os.Remove(s.ArchivePath)
			}
			m.snapshots = append(m.snapshots[:i], m.snapshots[i+1:]...)
			m.saveLocked()
			return nil
		}
	}
	return fmt.Errorf("snapshot tidak ditemukan: %s", id)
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
	if snap.Status != "completed" {
		return RestoreResult{}, errors.New("snapshot gagal tidak dapat dipulihkan")
	}

	stamp := time.Now().Format("20060102-150405")
	relRestore := "/Backups/Pulih-" + stamp
	absRestore := filepath.Join(m.nasRoot, filepath.FromSlash(strings.TrimPrefix(relRestore, "/")))

	pass := passphraseOverride
	if pass == "" {
		pass = jobPass
	}

	var filesRestored int
	var sampleFile string

	switch snap.Engine {
	case "native":
		if _, err := os.Stat(snap.ArchivePath); err != nil {
			return RestoreResult{}, fmt.Errorf("berkas arsip backup tidak ditemukan: %w", err)
		}
		if snap.SHA256 != "" {
			actualSum, _, err := fileSHA256AndSize(snap.ArchivePath)
			if err != nil {
				return RestoreResult{}, err
			}
			if !strings.EqualFold(actualSum, snap.SHA256) {
				return RestoreResult{}, errors.New("verifikasi integritas SHA-256 gagal: arsip mungkin rusak atau dimodifikasi")
			}
		}

		tarGzPath := snap.ArchivePath
		if snap.Encrypted {
			if pass == "" {
				return RestoreResult{}, errors.New("kata sandi enkripsi diperlukan untuk memulihkan snapshot ini")
			}
			decPath := filepath.Join(m.tmpDir, "restore-"+id+".tar.gz")
			defer func() { _ = os.Remove(decPath) }()
			if err := DecryptFile(snap.ArchivePath, decPath, pass); err != nil {
				return RestoreResult{}, err
			}
			tarGzPath = decPath
		}

		var err error
		filesRestored, sampleFile, err = extractTarGzSafely(tarGzPath, absRestore, sampleOnly)
		if err != nil {
			return RestoreResult{}, err
		}

	case "restic":
		if pass == "" {
			return RestoreResult{}, errors.New("kata sandi Restic diperlukan untuk memulihkan snapshot")
		}
		if err := os.MkdirAll(absRestore, 0o755); err != nil {
			return RestoreResult{}, err
		}
		if out, err := runResticCommand(ctx, pass, "restore", "latest", "-r", snap.ArchivePath, "--target", absRestore); err != nil {
			return RestoreResult{}, fmt.Errorf("restic restore gagal: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		filesRestored = 1

	case "rclone":
		if err := os.MkdirAll(absRestore, 0o755); err != nil {
			return RestoreResult{}, err
		}
		if out, err := runRcloneCommand(ctx, "copy", snap.ArchivePath, absRestore); err != nil {
			return RestoreResult{}, fmt.Errorf("rclone restore gagal: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		filesRestored = 1

	default:
		return RestoreResult{}, errors.New("engine tidak mendukung pemulihan otomatis")
	}

	verifiedAt := time.Now().Format(time.RFC3339)
	m.mu.Lock()
	for i := range m.snapshots {
		if m.snapshots[i].ID == id {
			m.snapshots[i].VerifiedRestoreAt = verifiedAt
			m.snapshots[i].VerifiedRestorePath = relRestore
			break
		}
	}
	m.saveLocked()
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
