// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/auth"
	"kidead/internal/buildinfo"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/sysupdate"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type stagedBundleInfo struct {
	ArchiveName string                   `json:"archiveName"`
	Manifest    sysupdate.BundleManifest `json:"manifest"`
	StagedAt    string                   `json:"stagedAt"`
}

type systemUpdateService struct {
	dataDir           string
	updatesDir        string
	arch              string
	releasesAPIURL    string
	httpClient        *http.Client
	allowLoopbackHTTP bool

	authMgr      *auth.Manager
	helperClient helperclient.Client
	addLog       func(level, source, message string)

	mu                sync.RWMutex
	lastCheckedAt     string
	includePrerelease bool
	updateAvailable   bool
	candidate         *sysupdate.ReleaseCandidate
	staged            *stagedBundleInfo
}

func newSystemUpdateService(
	dataDir string,
	authMgr *auth.Manager,
	client helperclient.Client,
	addLog func(level, source, message string),
) *systemUpdateService {
	if addLog == nil {
		addLog = func(string, string, string) {}
	}
	return &systemUpdateService{
		dataDir:           dataDir,
		updatesDir:        filepath.Join(dataDir, "system-updates"),
		arch:              runtime.GOARCH,
		releasesAPIURL:    sysupdate.ReleasesAPIURL(),
		httpClient:        &http.Client{Timeout: 30 * time.Second},
		authMgr:           authMgr,
		helperClient:      client,
		addLog:            addLog,
		includePrerelease: sysupdate.HasPrerelease(buildinfo.Version),
	}
}

func newSystemUpdateHandler(
	dataDir string,
	authMgr *auth.Manager,
	client helperclient.Client,
	addLog func(level, source, message string),
) http.HandlerFunc {
	svc := newSystemUpdateService(dataDir, authMgr, client, addLog)
	return svc.ServeHTTP
}

func (s *systemUpdateService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := s.authMgr.CurrentUserFromRequest(r)
	if user == nil {
		writeErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if user.Role != "admin" {
		writeErr(w, http.StatusForbidden, "administrator required")
		return
	}

	sub := strings.TrimPrefix(r.URL.Path, "/api/system/update")
	switch sub {
	case "", "/", "/status":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		s.handleStatus(w, r)
	case "/check":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		s.handleCheck(w, r)
	case "/upload":
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			writeErr(w, http.StatusMethodNotAllowed, "POST or PUT required")
			return
		}
		s.handleUpload(w, r)
	case "/apply":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		s.handleApply(w, r, user)
	case "/rollback":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		s.handleRollback(w, r, user)
	default:
		writeErr(w, http.StatusNotFound, "endpoint pembaruan sistem tidak ditemukan")
	}
}

func (s *systemUpdateService) buildStatusPayload(ctx context.Context) map[string]any {
	helperAvailable := false
	helperReason := ""
	helperStatus := helperproto.SystemUpdateStatusData{
		ActiveReleaseVersion: buildinfo.Version,
		ActiveReleaseCommit:  buildinfo.Commit,
		State:                "idle",
	}

	if s.helperClient == nil {
		helperReason = helperUnavailableMessage
	} else {
		hctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		st, err := s.helperClient.SystemUpdateStatus(hctx)
		cancel()
		if err != nil {
			helperReason = helperUnavailableMessage
		} else {
			helperAvailable = true
			helperStatus = st
		}
	}

	s.mu.RLock()
	lastChecked := s.lastCheckedAt
	includePre := s.includePrerelease
	avail := s.updateAvailable
	cand := s.candidate
	staged := s.staged
	s.mu.RUnlock()

	return map[string]any{
		"currentVersion":       buildinfo.Version,
		"currentCommit":        buildinfo.Commit,
		"buildTime":            buildinfo.BuildTime,
		"os":                   runtime.GOOS,
		"arch":                 s.arch,
		"helperAvailable":      helperAvailable,
		"helperReason":         helperReason,
		"rollbackAvailable":    helperStatus.RollbackAvailable,
		"rollbackVersion":      helperStatus.RollbackVersion,
		"rollbackCommit":       helperStatus.RollbackCommit,
		"rollbackCapturedAt":   helperStatus.RollbackCapturedAt,
		"activeReleaseVersion": helperStatus.ActiveReleaseVersion,
		"activeReleaseCommit":  helperStatus.ActiveReleaseCommit,
		"state":                helperStatus.State,
		"lastAction":           helperStatus.LastAction,
		"lastResult":           helperStatus.LastResult,
		"lastMessage":          helperStatus.LastMessage,
		"lastUpdatedAt":        helperStatus.LastUpdatedAt,
		"includePrerelease":    includePre,
		"lastCheckedAt":        lastChecked,
		"updateAvailable":      avail,
		"candidate":            cand,
		"stagedBundle":         staged,
	}
}

func (s *systemUpdateService) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.buildStatusPayload(r.Context()))
}

func (s *systemUpdateService) handleCheck(w http.ResponseWriter, r *http.Request) {
	includePre := sysupdate.HasPrerelease(buildinfo.Version)
	if r.Body != nil {
		var body struct {
			IncludePrerelease *bool `json:"includePrerelease"`
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
		if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
			return
		}
		if body.IncludePrerelease != nil {
			includePre = *body.IncludePrerelease
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	cand, avail, err := sysupdate.CheckLatestRelease(
		ctx,
		s.httpClient,
		s.releasesAPIURL,
		buildinfo.Version,
		buildinfo.Commit,
		s.arch,
		includePre,
	)
	if err != nil {
		s.addLog("WARN", "sysupdate", "Pemeriksaan rilis OTA gagal: "+err.Error())
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}

	s.mu.Lock()
	s.lastCheckedAt = time.Now().UTC().Format(time.RFC3339)
	s.includePrerelease = includePre
	s.updateAvailable = avail
	s.candidate = cand
	s.mu.Unlock()

	if cand != nil {
		s.addLog("INFO", "sysupdate", fmt.Sprintf("Pemeriksaan rilis selesai: terbaru v%s (tersedia=%v)", cand.Version, avail))
	}
	writeJSON(w, http.StatusOK, s.buildStatusPayload(r.Context()))
}

func (s *systemUpdateService) handleUpload(w http.ResponseWriter, r *http.Request) {
	expectedSHA := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sha256")))
	if expectedSHA != "" && !sysupdate.IsValidSHA256Hex(expectedSHA) {
		writeErr(w, http.StatusBadRequest, "parameter query sha256 tidak valid (harus 64-hex)")
		return
	}
	if err := os.MkdirAll(s.updatesDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal membuat direktori staging: "+err.Error())
		return
	}
	_ = os.Chmod(s.updatesDir, 0o755)

	tmpPath := filepath.Join(s.updatesDir, fmt.Sprintf(".upload-%d.tar.gz.part", time.Now().UnixNano()))
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal membuat berkas unggahan sementara: "+err.Error())
		return
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, sysupdate.MaxArchiveBytes+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		writeErr(w, http.StatusBadRequest, "gagal menerima berkas paket pembaruan")
		return
	}
	if n == 0 || n > sysupdate.MaxArchiveBytes {
		_ = os.Remove(tmpPath)
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("ukuran paket harus antara 1 byte dan %d MiB", sysupdate.MaxArchiveBytes/(1024*1024)))
		return
	}
	gotSHA := hex.EncodeToString(h.Sum(nil))
	if expectedSHA != "" && gotSHA != expectedSHA {
		_ = os.Remove(tmpPath)
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("SHA-256 berkas unggahan tidak cocok (diharapkan %s, diterima %s)", expectedSHA, gotSHA))
		return
	}

	manifest, err := sysupdate.InspectAndVerifyBundle(tmpPath, gotSHA, s.arch)
	if err != nil {
		_ = os.Remove(tmpPath)
		writeErr(w, http.StatusBadRequest, "paket pembaruan ditolak: "+err.Error())
		return
	}
	finalName := fmt.Sprintf("kidea-os-linux-%s-%s.tar.gz", s.arch, gotSHA[:12])
	finalPath := filepath.Join(s.updatesDir, finalName)
	_ = os.Chmod(tmpPath, 0o644)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		writeErr(w, http.StatusInternalServerError, "gagal menyimpan paket terverifikasi: "+err.Error())
		return
	}

	staged := &stagedBundleInfo{
		ArchiveName: finalName,
		Manifest:    manifest,
		StagedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	s.mu.Lock()
	s.staged = staged
	s.mu.Unlock()

	s.addLog("INFO", "sysupdate", fmt.Sprintf("Paket pembaruan offline v%s (%s) terverifikasi SHA-256 dan siap dipasang", manifest.Version, finalName))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"stagedBundle": staged,
		"status":       s.buildStatusPayload(r.Context()),
	})
}

func (s *systemUpdateService) verifyAdminPassword(w http.ResponseWriter, user *auth.PublicUser, password, actionLabel string) bool {
	if strings.TrimSpace(password) == "" {
		writeErr(w, http.StatusBadRequest, "password admin wajib diisi untuk konfirmasi")
		return false
	}
	if err := s.authMgr.VerifyPassword(user.Username, password); err != nil {
		if errors.Is(err, auth.ErrRateLimited) {
			s.addLog("WARN", "sysupdate", fmt.Sprintf("Rate limit re-autentikasi %s tercapai untuk %s", actionLabel, user.Username))
			writeErr(w, http.StatusTooManyRequests, err.Error())
			return false
		}
		s.addLog("WARN", "sysupdate", fmt.Sprintf("Password admin salah saat %s oleh %s", actionLabel, user.Username))
		writeErr(w, http.StatusUnauthorized, "Password admin salah.")
		return false
	}
	return true
}

func (s *systemUpdateService) handleApply(w http.ResponseWriter, r *http.Request, user *auth.PublicUser) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	var req struct {
		Password          string `json:"password"`
		UseStaged         bool   `json:"useStaged,omitempty"`
		IncludePrerelease *bool  `json:"includePrerelease,omitempty"`
	}
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
		return
	}
	if !s.verifyAdminPassword(w, user, req.Password, "pembaruan sistem") {
		return
	}
	if s.helperClient == nil {
		writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
		return
	}

	var archiveName, expectedSHA, targetVersion string
	if req.UseStaged {
		s.mu.RLock()
		st := s.staged
		s.mu.RUnlock()
		if st == nil {
			writeErr(w, http.StatusBadRequest, "belum ada paket .tar.gz offline yang diunggah dan diverifikasi")
			return
		}
		archiveName = st.ArchiveName
		expectedSHA = st.Manifest.OuterSHA256
		targetVersion = st.Manifest.Version
	} else {
		s.mu.RLock()
		cand := s.candidate
		includePre := s.includePrerelease
		s.mu.RUnlock()
		if req.IncludePrerelease != nil {
			includePre = *req.IncludePrerelease
		}
		if cand == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
			found, avail, err := sysupdate.CheckLatestRelease(
				ctx, s.httpClient, s.releasesAPIURL, buildinfo.Version, buildinfo.Commit, s.arch, includePre,
			)
			cancel()
			if err != nil {
				writeErr(w, http.StatusBadGateway, err.Error())
				return
			}
			cand = found
			s.mu.Lock()
			s.lastCheckedAt = time.Now().UTC().Format(time.RFC3339)
			s.includePrerelease = includePre
			s.updateAvailable = avail
			s.candidate = cand
			s.mu.Unlock()
		}
		if cand == nil {
			writeErr(w, http.StatusNotFound, "belum ada kandidat rilis yang cocok untuk arsitektur ini")
			return
		}
		dlCtx, dlCancel := context.WithTimeout(r.Context(), 5*time.Minute)
		name, manifest, err := sysupdate.DownloadAndStageRelease(
			dlCtx,
			&http.Client{Timeout: 5 * time.Minute},
			*cand,
			s.updatesDir,
			s.allowLoopbackHTTP,
		)
		dlCancel()
		if err != nil {
			s.addLog("ERROR", "sysupdate", "Gagal mengunduh/memverifikasi paket OTA: "+err.Error())
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		archiveName = name
		expectedSHA = manifest.OuterSHA256
		targetVersion = manifest.Version
	}

	hctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	res, err := s.helperClient.SystemUpdateApply(hctx, helperproto.SystemUpdateApplyParams{
		ArchiveName:    archiveName,
		ExpectedSHA256: expectedSHA,
		TargetVersion:  targetVersion,
	})
	if err != nil {
		s.addLog("ERROR", "sysupdate", fmt.Sprintf("Pemasangan pembaruan v%s gagal: %v", targetVersion, err))
		if errors.Is(err, helperclient.ErrUnavailable) {
			writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	s.addLog("INFO", "sysupdate", fmt.Sprintf("Admin %s menjadwalkan pembaruan sistem ke v%s (%s)", user.Username, res.TargetVersion, archiveName))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": res,
	})
}

func (s *systemUpdateService) handleRollback(w http.ResponseWriter, r *http.Request, user *auth.PublicUser) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	var req struct {
		Password string `json:"password"`
	}
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "permintaan JSON tidak valid")
		return
	}
	if !s.verifyAdminPassword(w, user, req.Password, "rollback sistem") {
		return
	}
	if s.helperClient == nil {
		writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
		return
	}

	hctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	res, err := s.helperClient.SystemUpdateRollback(hctx)
	if err != nil {
		s.addLog("ERROR", "sysupdate", "Rollback sistem gagal: "+err.Error())
		if errors.Is(err, helperclient.ErrUnavailable) {
			writeErr(w, http.StatusServiceUnavailable, helperUnavailableMessage)
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	s.addLog("INFO", "sysupdate", fmt.Sprintf("Admin %s menjadwalkan rollback sistem ke v%s", user.Username, res.TargetVersion))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": res,
	})
}
