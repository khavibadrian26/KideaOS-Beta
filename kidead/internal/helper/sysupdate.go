// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"kidead/internal/buildinfo"
	"kidead/internal/helperproto"
	"kidead/internal/sysupdate"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBinDir         = "/usr/local/bin"
	DefaultOptKideaDir    = "/opt/kidea"
	DefaultEtcReleasePath = "/etc/kidea-release"
	DefaultUpdatesDir     = "/var/lib/kidea/system-updates"
	DefaultReadyFilePath  = "/var/lib/kidea/daemon-ready.json"
)

// InstallLayout describes the filesystem paths managed during OTA upgrade and rollback.
// User data directories (/var/lib/kidea/kidea.db, nas-storage, apps, /DATA/AppData) are
// intentionally excluded so upgrades and rollbacks never touch user accounts, shares, or app data.
type InstallLayout struct {
	BinDir         string
	OptKideaDir    string
	EtcReleasePath string
	UpdatesDir     string
	ReadyFilePath  string
	ExpectedArch   string
	CutoverDelay   time.Duration
}

func DefaultInstallLayout(appsDir string) InstallLayout {
	dataDir := "/var/lib/kidea"
	if strings.TrimSpace(appsDir) != "" {
		parent := filepath.Dir(filepath.Clean(appsDir))
		if parent != "" && parent != "." && parent != string(os.PathSeparator) {
			dataDir = parent
		}
	}
	return InstallLayout{
		BinDir:         DefaultBinDir,
		OptKideaDir:    DefaultOptKideaDir,
		EtcReleasePath: DefaultEtcReleasePath,
		UpdatesDir:     filepath.Join(dataDir, "system-updates"),
		ReadyFilePath:  filepath.Join(dataDir, sysupdate.ReadyMarkerFilename),
		ExpectedArch:   runtime.GOARCH,
		CutoverDelay:   1 * time.Second,
	}
}

// ServiceController abstracts systemd service restart and readiness verification
// so UpdateCoordinator can be fully tested on Windows and Linux without root/systemd.
type ServiceController interface {
	RestartKidead(ctx context.Context) error
	WaitKideadHealthy(ctx context.Context, cutoverUnixNano int64, expectedVersion string) error
	ScheduleHelperRestart()
}

type rollbackMetadata struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	BuiltAt    string `json:"builtAt,omitempty"`
	CapturedAt string `json:"capturedAt"`
}

type persistedUpdateStatus struct {
	State         string `json:"state"`
	LastAction    string `json:"lastAction,omitempty"`
	LastResult    string `json:"lastResult,omitempty"`
	LastMessage   string `json:"lastMessage,omitempty"`
	LastUpdatedAt string `json:"lastUpdatedAt,omitempty"`
}

// UpdateCoordinator executes verified atomic upgrades, manual rollbacks, and
// watchdog-driven automatic rollbacks while keeping all user data intact.
type UpdateCoordinator struct {
	Layout InstallLayout
	Svc    ServiceController

	mu         sync.Mutex
	inProgress bool
}

func NewUpdateCoordinator(layout InstallLayout, svc ServiceController) *UpdateCoordinator {
	if layout.ExpectedArch == "" {
		layout.ExpectedArch = runtime.GOARCH
	}
	if layout.CutoverDelay <= 0 {
		layout.CutoverDelay = 1 * time.Second
	}
	return &UpdateCoordinator{
		Layout: layout,
		Svc:    svc,
	}
}

func (u *UpdateCoordinator) rollbackDir() string {
	return filepath.Join(u.Layout.OptKideaDir, "rollback")
}

func (u *UpdateCoordinator) statusFilePath() string {
	return filepath.Join(u.Layout.OptKideaDir, "update-status.json")
}

func (u *UpdateCoordinator) webDir() string {
	return filepath.Join(u.Layout.OptKideaDir, "web")
}

func readEtcRelease(path string) (version, commit, builtAt string) {
	f, err := os.Open(path)
	if err != nil {
		return buildinfo.Version, buildinfo.Commit, buildinfo.BuildTime
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			k = strings.TrimSpace(k)
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			switch k {
			case "VERSION":
				if v != "" && v != "unknown" {
					version = v
				}
			case "BUILD_COMMIT", "COMMIT":
				if commit == "" && v != "" {
					commit = v
				}
			case "BUILD_TIME", "BUILT_AT":
				if builtAt == "" && v != "" {
					builtAt = v
				}
			}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "KIDEA OS "); ok {
			v := strings.TrimSpace(rest)
			if version == "" && v != "" && v != "unknown" {
				version = v
			}
		} else if rest, ok := strings.CutPrefix(line, "Commit "); ok {
			v := strings.TrimSpace(rest)
			if commit == "" && v != "" {
				commit = v
			}
		} else if rest, ok := strings.CutPrefix(line, "BuildTime "); ok {
			v := strings.TrimSpace(rest)
			if builtAt == "" && v != "" {
				builtAt = v
			}
		}
	}
	if version == "" {
		version = buildinfo.Version
	}
	if commit == "" {
		commit = buildinfo.Commit
	}
	return version, commit, builtAt
}

func writeEtcReleaseAtomic(path, version, commit, builtAt string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf("KIDEA OS %s\nVERSION=%s\nBUILD_COMMIT=%s\nCOMMIT=%s\nBUILD_TIME=%s\nBUILT_AT=%s\n", version, version, commit, commit, builtAt, builtAt)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (u *UpdateCoordinator) readPersistedStatus() persistedUpdateStatus {
	raw, err := os.ReadFile(u.statusFilePath())
	if err != nil {
		return persistedUpdateStatus{State: "idle"}
	}
	var st persistedUpdateStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return persistedUpdateStatus{State: "idle"}
	}
	if st.State == "" {
		st.State = "idle"
	}
	return st
}

func (u *UpdateCoordinator) writePersistedStatus(st persistedUpdateStatus) {
	st.LastUpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = os.MkdirAll(u.Layout.OptKideaDir, 0o755)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	tmp := u.statusFilePath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err == nil {
		_ = os.Rename(tmp, u.statusFilePath())
	}
}

func (u *UpdateCoordinator) inspectRollbackSlot() (rollbackMetadata, bool) {
	rbDir := u.rollbackDir()
	raw, err := os.ReadFile(filepath.Join(rbDir, "metadata.json"))
	if err != nil {
		return rollbackMetadata{}, false
	}
	var meta rollbackMetadata
	if err := json.Unmarshal(raw, &meta); err != nil || strings.TrimSpace(meta.Version) == "" {
		return rollbackMetadata{}, false
	}
	for _, req := range []string{
		filepath.Join(rbDir, "kidead"),
		filepath.Join(rbDir, "kidea-helper"),
		filepath.Join(rbDir, "web", "index.html"),
	} {
		info, err := os.Stat(req)
		if err != nil || info.IsDir() {
			return rollbackMetadata{}, false
		}
	}
	return meta, true
}

func (u *UpdateCoordinator) Status() helperproto.SystemUpdateStatusData {
	u.mu.Lock()
	busy := u.inProgress
	u.mu.Unlock()

	st := u.readPersistedStatus()
	if busy && st.State == "idle" {
		st.State = "applying"
	}
	activeVer, activeCommit, _ := readEtcRelease(u.Layout.EtcReleasePath)
	rbMeta, rbOK := u.inspectRollbackSlot()

	return helperproto.SystemUpdateStatusData{
		RollbackAvailable:    rbOK,
		RollbackVersion:      rbMeta.Version,
		RollbackCommit:       rbMeta.Commit,
		RollbackCapturedAt:   rbMeta.CapturedAt,
		ActiveReleaseVersion: activeVer,
		ActiveReleaseCommit:  activeCommit,
		State:                st.State,
		LastAction:           st.LastAction,
		LastResult:           st.LastResult,
		LastMessage:          st.LastMessage,
		LastUpdatedAt:        st.LastUpdatedAt,
	}
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".kidea-new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Chmod(tmp, mode)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func copyDirRecursive(srcDir, dstDir string) error {
	if err := os.RemoveAll(dstDir); err != nil {
		return err
	}
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink tidak diizinkan saat menyalin direktori sistem: %s", path)
		}
		return copyFileAtomic(path, target, info.Mode()&0o777)
	})
}

func swapDirAtomic(newDir, activeDir string) error {
	oldDir := activeDir + ".kidea-old"
	_ = os.RemoveAll(oldDir)
	hadActive := false
	if _, err := os.Stat(activeDir); err == nil {
		if err := os.Rename(activeDir, oldDir); err != nil {
			return fmt.Errorf("gagal memindahkan direktori aktif %s: %w", activeDir, err)
		}
		hadActive = true
	}
	if err := os.Rename(newDir, activeDir); err != nil {
		if hadActive {
			_ = os.Rename(oldDir, activeDir)
		}
		return fmt.Errorf("gagal memasang direktori baru %s: %w", activeDir, err)
	}
	_ = os.RemoveAll(oldDir)
	return nil
}

// snapshotLiveSlot captures the currently installed binaries, Web UI, and release metadata into destDir.
func (u *UpdateCoordinator) snapshotLiveSlot(destDir string) (rollbackMetadata, error) {
	if err := os.RemoveAll(destDir); err != nil {
		return rollbackMetadata{}, err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return rollbackMetadata{}, err
	}
	if err := copyFileAtomic(filepath.Join(u.Layout.BinDir, "kidead"), filepath.Join(destDir, "kidead"), 0o755); err != nil {
		return rollbackMetadata{}, fmt.Errorf("gagal menyalin biner kidead aktif: %w", err)
	}
	if err := copyFileAtomic(filepath.Join(u.Layout.BinDir, "kidea-helper"), filepath.Join(destDir, "kidea-helper"), 0o755); err != nil {
		return rollbackMetadata{}, fmt.Errorf("gagal menyalin biner kidea-helper aktif: %w", err)
	}
	if err := copyDirRecursive(u.webDir(), filepath.Join(destDir, "web")); err != nil {
		return rollbackMetadata{}, fmt.Errorf("gagal menyalin Web UI aktif: %w", err)
	}
	ver, commit, builtAt := readEtcRelease(u.Layout.EtcReleasePath)
	meta := rollbackMetadata{
		Version:    ver,
		Commit:     commit,
		BuiltAt:    builtAt,
		CapturedAt: time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return rollbackMetadata{}, err
	}
	if err := os.WriteFile(filepath.Join(destDir, "metadata.json"), append(raw, '\n'), 0o644); err != nil {
		return rollbackMetadata{}, err
	}
	return meta, nil
}

func (u *UpdateCoordinator) installFromSlotDir(slotDir string, version, commit, builtAt string) error {
	if err := copyFileAtomic(filepath.Join(slotDir, "kidead"), filepath.Join(u.Layout.BinDir, "kidead"), 0o755); err != nil {
		return fmt.Errorf("gagal memasang biner kidead baru: %w", err)
	}
	if err := copyFileAtomic(filepath.Join(slotDir, "kidea-helper"), filepath.Join(u.Layout.BinDir, "kidea-helper"), 0o755); err != nil {
		return fmt.Errorf("gagal memasang biner kidea-helper baru: %w", err)
	}
	webStaging := filepath.Join(u.Layout.OptKideaDir, fmt.Sprintf(".web-next-%d", time.Now().UnixNano()))
	if err := copyDirRecursive(filepath.Join(slotDir, "web"), webStaging); err != nil {
		return fmt.Errorf("gagal menyiapkan Web UI baru: %w", err)
	}
	if err := swapDirAtomic(webStaging, u.webDir()); err != nil {
		_ = os.RemoveAll(webStaging)
		return err
	}
	if err := writeEtcReleaseAtomic(u.Layout.EtcReleasePath, version, commit, builtAt); err != nil {
		return fmt.Errorf("gagal memperbarui %s: %w", u.Layout.EtcReleasePath, err)
	}
	return nil
}

// PrepareAndScheduleApply synchronously validates & extracts the staged release archive,
// captures the active installation into the rollback slot, and schedules atomic cutover +
// healthcheck + automatic rollback on failure.
func (u *UpdateCoordinator) PrepareAndScheduleApply(
	params helperproto.SystemUpdateApplyParams,
	syncForTest bool,
) (helperproto.SystemUpdateActionResult, error) {
	if err := helperproto.ValidateSystemUpdateApplyParams(params); err != nil {
		return helperproto.SystemUpdateActionResult{}, err
	}
	if u.Svc == nil {
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("pengendali layanan systemd tidak tersedia")
	}

	u.mu.Lock()
	if u.inProgress {
		u.mu.Unlock()
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("pembaruan atau rollback sistem lain sedang berlangsung")
	}
	u.inProgress = true
	u.mu.Unlock()

	releaseLock := true
	defer func() {
		if releaseLock {
			u.mu.Lock()
			u.inProgress = false
			u.mu.Unlock()
		}
	}()

	archivePath := filepath.Join(u.Layout.UpdatesDir, params.ArchiveName)
	stagingRoot := filepath.Join(u.Layout.OptKideaDir, fmt.Sprintf(".staging-%d", time.Now().UnixNano()))
	manifest, err := sysupdate.ExtractVerifiedBundle(archivePath, params.ExpectedSHA256, u.Layout.ExpectedArch, stagingRoot)
	if err != nil {
		_ = os.RemoveAll(stagingRoot)
		return helperproto.SystemUpdateActionResult{}, err
	}
	if manifest.Version != params.TargetVersion {
		_ = os.RemoveAll(stagingRoot)
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("versi arsip (%s) tidak cocok dengan targetVersion (%s)", manifest.Version, params.TargetVersion)
	}

	rbNext := filepath.Join(u.Layout.OptKideaDir, fmt.Sprintf(".rollback-next-%d", time.Now().UnixNano()))
	rbMeta, err := u.snapshotLiveSlot(rbNext)
	if err != nil {
		_ = os.RemoveAll(stagingRoot)
		_ = os.RemoveAll(rbNext)
		return helperproto.SystemUpdateActionResult{}, err
	}
	if err := swapDirAtomic(rbNext, u.rollbackDir()); err != nil {
		_ = os.RemoveAll(stagingRoot)
		_ = os.RemoveAll(rbNext)
		return helperproto.SystemUpdateActionResult{}, err
	}

	u.writePersistedStatus(persistedUpdateStatus{
		State:       "applying",
		LastAction:  "upgrade",
		LastResult:  "in-progress",
		LastMessage: fmt.Sprintf("Menerapkan pembaruan v%s (slot rollback: v%s)", manifest.Version, rbMeta.Version),
	})

	runCutover := func() {
		defer func() {
			_ = os.RemoveAll(stagingRoot)
			u.mu.Lock()
			u.inProgress = false
			u.mu.Unlock()
		}()

		if !syncForTest && u.Layout.CutoverDelay > 0 {
			time.Sleep(u.Layout.CutoverDelay)
		}

		cutoverNano := time.Now().UTC().UnixNano()
		extractedSlot := filepath.Join(stagingRoot, "kidea-os")
		installErr := u.installFromSlotDir(extractedSlot, manifest.Version, manifest.Commit, manifest.BuiltAt)
		if installErr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			installErr = u.Svc.RestartKidead(ctx)
			if installErr == nil {
				installErr = u.Svc.WaitKideadHealthy(ctx, cutoverNano, manifest.Version)
			}
			cancel()
		}

		if installErr != nil {
			// Automatic rollback from verified rollback slot!
			rbErr := u.installFromSlotDir(u.rollbackDir(), rbMeta.Version, rbMeta.Commit, rbMeta.BuiltAt)
			if rbErr == nil {
				rctx, rcancel := context.WithTimeout(context.Background(), 25*time.Second)
				rbErr = u.Svc.RestartKidead(rctx)
				rcancel()
			}
			if rbErr != nil {
				u.writePersistedStatus(persistedUpdateStatus{
					State:       "idle",
					LastAction:  "auto-rollback",
					LastResult:  "error",
					LastMessage: fmt.Sprintf("Pembaruan v%s gagal (%v) dan auto-rollback gagal (%v)", manifest.Version, installErr, rbErr),
				})
				return
			}
			u.writePersistedStatus(persistedUpdateStatus{
				State:       "idle",
				LastAction:  "auto-rollback",
				LastResult:  "auto-rolled-back",
				LastMessage: fmt.Sprintf("Versi v%s gagal pemeriksaan kesehatan (%v); sistem otomatis dikembalikan ke v%s", manifest.Version, installErr, rbMeta.Version),
			})
			return
		}

		u.writePersistedStatus(persistedUpdateStatus{
			State:       "idle",
			LastAction:  "upgrade",
			LastResult:  "ok",
			LastMessage: fmt.Sprintf("Pembaruan ke v%s (%s) berhasil dan sehat; slot rollback v%s siap", manifest.Version, manifest.Commit, rbMeta.Version),
		})
		u.Svc.ScheduleHelperRestart()
	}

	releaseLock = false
	if syncForTest {
		runCutover()
	} else {
		go runCutover()
	}

	return helperproto.SystemUpdateActionResult{
		Action:          "upgrade",
		TargetVersion:   manifest.Version,
		PreviousVersion: rbMeta.Version,
		Scheduled:       !syncForTest,
		DelaySeconds:    int(u.Layout.CutoverDelay.Seconds()),
		Detail:          fmt.Sprintf("Pembaruan ke v%s dijadwalkan dengan auto-rollback ke v%s bila gagal sehat", manifest.Version, rbMeta.Version),
	}, nil
}

// PrepareAndScheduleRollback swaps the active binaries/UI back to the saved rollback slot
// while capturing the current active slot so repeated upgrade/rollback cycles stay reversible.
func (u *UpdateCoordinator) PrepareAndScheduleRollback(syncForTest bool) (helperproto.SystemUpdateActionResult, error) {
	if u.Svc == nil {
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("pengendali layanan systemd tidak tersedia")
	}
	rbMeta, ok := u.inspectRollbackSlot()
	if !ok {
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("slot rollback belum tersedia")
	}
	if err := sysupdate.ValidateELFFile(filepath.Join(u.rollbackDir(), "kidead"), u.Layout.ExpectedArch, "rollback/kidead"); err != nil {
		return helperproto.SystemUpdateActionResult{}, err
	}
	if err := sysupdate.ValidateELFFile(filepath.Join(u.rollbackDir(), "kidea-helper"), u.Layout.ExpectedArch, "rollback/kidea-helper"); err != nil {
		return helperproto.SystemUpdateActionResult{}, err
	}

	u.mu.Lock()
	if u.inProgress {
		u.mu.Unlock()
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("pembaruan atau rollback sistem lain sedang berlangsung")
	}
	u.inProgress = true
	u.mu.Unlock()

	releaseLock := true
	defer func() {
		if releaseLock {
			u.mu.Lock()
			u.inProgress = false
			u.mu.Unlock()
		}
	}()

	// Stage a clean copy of the rollback slot + capture current active slot before swapping.
	restoreCopy := filepath.Join(u.Layout.OptKideaDir, fmt.Sprintf(".restore-src-%d", time.Now().UnixNano()))
	if err := copyDirRecursive(u.rollbackDir(), restoreCopy); err != nil {
		_ = os.RemoveAll(restoreCopy)
		return helperproto.SystemUpdateActionResult{}, fmt.Errorf("gagal menyiapkan salinan slot rollback: %w", err)
	}
	prevActiveCopy := filepath.Join(u.Layout.OptKideaDir, fmt.Sprintf(".prev-active-%d", time.Now().UnixNano()))
	prevMeta, err := u.snapshotLiveSlot(prevActiveCopy)
	if err != nil {
		_ = os.RemoveAll(restoreCopy)
		_ = os.RemoveAll(prevActiveCopy)
		return helperproto.SystemUpdateActionResult{}, err
	}

	u.writePersistedStatus(persistedUpdateStatus{
		State:       "rolling-back",
		LastAction:  "rollback",
		LastResult:  "in-progress",
		LastMessage: fmt.Sprintf("Mengembalikan sistem dari v%s ke v%s", prevMeta.Version, rbMeta.Version),
	})

	runRollback := func() {
		defer func() {
			_ = os.RemoveAll(restoreCopy)
			_ = os.RemoveAll(prevActiveCopy)
			u.mu.Lock()
			u.inProgress = false
			u.mu.Unlock()
		}()

		if !syncForTest && u.Layout.CutoverDelay > 0 {
			time.Sleep(u.Layout.CutoverDelay)
		}

		cutoverNano := time.Now().UTC().UnixNano()
		err := u.installFromSlotDir(restoreCopy, rbMeta.Version, rbMeta.Commit, rbMeta.BuiltAt)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = u.Svc.RestartKidead(ctx)
			if err == nil {
				err = u.Svc.WaitKideadHealthy(ctx, cutoverNano, rbMeta.Version)
			}
			cancel()
		}
		if err != nil {
			u.writePersistedStatus(persistedUpdateStatus{
				State:       "idle",
				LastAction:  "rollback",
				LastResult:  "error",
				LastMessage: fmt.Sprintf("Rollback ke v%s gagal: %v", rbMeta.Version, err),
			})
			return
		}

		// Swap previous active slot into rollback directory so rollback stays reversible.
		_ = swapDirAtomic(prevActiveCopy, u.rollbackDir())
		u.writePersistedStatus(persistedUpdateStatus{
			State:       "idle",
			LastAction:  "rollback",
			LastResult:  "ok",
			LastMessage: fmt.Sprintf("Sistem berhasil dikembalikan ke v%s (%s); data pengguna tetap utuh", rbMeta.Version, rbMeta.Commit),
		})
		u.Svc.ScheduleHelperRestart()
	}

	releaseLock = false
	if syncForTest {
		runRollback()
	} else {
		go runRollback()
	}

	return helperproto.SystemUpdateActionResult{
		Action:          "rollback",
		TargetVersion:   rbMeta.Version,
		PreviousVersion: prevMeta.Version,
		Scheduled:       !syncForTest,
		DelaySeconds:    int(u.Layout.CutoverDelay.Seconds()),
		Detail:          fmt.Sprintf("Rollback ke v%s dijadwalkan; akun, share, dan data aplikasi tetap dipertahankan", rbMeta.Version),
	}, nil
}
