// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const rollbackDirName = ".rollback"

type rollbackManifest struct {
	AppID          string `json:"appId"`
	PreviousImage  string `json:"previousImage"`
	CandidateImage string `json:"candidateImage"`
	CapturedAt     string `json:"capturedAt"`
	HasEnv         bool   `json:"hasEnv"`
	HasAppData     bool   `json:"hasAppData"`
	AppDataBytes   int64  `json:"appDataBytes,omitempty"`
	AppDataSHA256  string `json:"appDataSha256,omitempty"`
}

func sha256File(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func (s *Store) rollbackDir(appID string) string {
	return filepath.Join(s.dataDir, appID, rollbackDirName)
}

func (s *Store) readRollbackManifest(appID string) *rollbackManifest {
	raw, err := os.ReadFile(filepath.Join(s.rollbackDir(appID), "manifest.json"))
	if err != nil {
		return nil
	}
	var rm rollbackManifest
	if err := json.Unmarshal(raw, &rm); err != nil || rm.AppID == "" || rm.PreviousImage == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(s.rollbackDir(appID), "docker-compose.yml")); err != nil {
		return nil
	}
	return &rm
}

// ApplyCandidateImagesToCompose updates service image references from catalogYAML or explicitTargetImage
// while preserving user-customized ports, volumes, environment, and restart policies.
func ApplyCandidateImagesToCompose(installedYAML, catalogYAML, explicitTargetImage string) ([]byte, string, bool, error) {
	explicit := strings.TrimSpace(explicitTargetImage)
	if explicit != "" && strings.ContainsAny(explicit, " \t\r\n") {
		return nil, "", false, errors.New("referensi image kandidat tidak valid")
	}

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(installedYAML), &doc); err != nil {
		return nil, "", false, fmt.Errorf("compose terpasang tidak valid: %w", err)
	}
	services, ok := asStringMap(doc["services"])
	if !ok || len(services) == 0 {
		return nil, "", false, errors.New("compose terpasang tidak memiliki services")
	}

	catServices := map[string]any{}
	if strings.TrimSpace(catalogYAML) != "" {
		var catDoc map[string]any
		if err := yaml.Unmarshal([]byte(catalogYAML), &catDoc); err == nil {
			if m, ok := asStringMap(catDoc["services"]); ok {
				catServices = m
			}
		}
	}

	svcNames := make([]string, 0, len(services))
	for k := range services {
		svcNames = append(svcNames, k)
	}
	sort.Strings(svcNames)

	ext := extractExtension(doc)
	mainName := strings.TrimSpace(asString(ext["main"]))
	if mainName == "" || services[mainName] == nil {
		mainName = svcNames[0]
	}

	changed := false
	for _, name := range svcNames {
		svcMap, ok := asStringMap(services[name])
		if !ok {
			continue
		}
		curImg := strings.TrimSpace(asString(svcMap["image"]))
		if catSvc, ok := asStringMap(catServices[name]); ok {
			candImg := strings.TrimSpace(asString(catSvc["image"]))
			if candImg != "" && candImg != curImg {
				svcMap["image"] = candImg
				services[name] = svcMap
				changed = true
			}
		}
	}
	if explicit != "" {
		if mainSvc, ok := asStringMap(services[mainName]); ok {
			curImg := strings.TrimSpace(asString(mainSvc["image"]))
			if explicit != curImg {
				mainSvc["image"] = explicit
				services[mainName] = mainSvc
				changed = true
			}
		}
	}

	primaryImg := ""
	if mainSvc, ok := asStringMap(services[mainName]); ok {
		primaryImg = strings.TrimSpace(asString(mainSvc["image"]))
	}
	if !changed {
		return []byte(installedYAML), primaryImg, false, nil
	}
	doc["services"] = services
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, "", false, err
	}
	return out, primaryImg, true, nil
}

func archiveDirectoryTarGz(srcDir, dstPath string) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(out, 256<<10)
	gw, err := gzip.NewWriterLevel(bw, gzip.BestSpeed)
	if err != nil {
		_ = out.Close()
		return err
	}
	tw := tar.NewWriter(gw)
	copyBuf := make([]byte, 256<<10)

	walkErr := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil || rel == "." {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		if d.IsDir() {
			hdr := &tar.Header{
				Name:     slashRel + "/",
				Mode:     int64(info.Mode().Perm()),
				ModTime:  info.ModTime(),
				Typeflag: tar.TypeDir,
			}
			return tw.WriteHeader(hdr)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		hdr := &tar.Header{
			Name:     slashRel,
			Mode:     int64(info.Mode().Perm()),
			Size:     info.Size(),
			ModTime:  info.ModTime(),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyBuffer(tw, f, copyBuf)
		_ = f.Close()
		return copyErr
	})

	closeTar := tw.Close()
	closeGzip := gw.Close()
	flushBuf := bw.Flush()
	closeOut := out.Close()
	if walkErr != nil {
		return walkErr
	}
	if closeTar != nil {
		return closeTar
	}
	if closeGzip != nil {
		return closeGzip
	}
	if flushBuf != nil {
		return flushBuf
	}
	return closeOut
}

func extractDirectoryTarGz(srcPath, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	cleanRoot := filepath.Clean(dstDir) + string(os.PathSeparator)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := strings.ReplaceAll(hdr.Name, "\\", "/")
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return fmt.Errorf("jalur arsip rollback tidak aman: %q", hdr.Name)
		}
		cleaned := path.Clean(name)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") {
			return fmt.Errorf("jalur arsip rollback tidak aman: %q", hdr.Name)
		}
		target := filepath.Join(dstDir, filepath.FromSlash(cleaned))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanRoot) && filepath.Clean(target) != filepath.Clean(dstDir) {
			return fmt.Errorf("jalur arsip rollback keluar dari tujuan: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode).Perm()|0o700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode).Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("tipe entri arsip rollback tidak diizinkan: %q (%v)", hdr.Name, hdr.Typeflag)
		}
	}
	return nil
}

func (s *Store) captureRollbackSnapshot(app AppItem, candidateImage string) error {
	stackDir := filepath.Join(s.dataDir, app.ID)
	rbDir := s.rollbackDir(app.ID)
	tmpDir := rbDir + ".tmp"
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	composeBytes := []byte(app.ComposeYAML)
	if existing, err := os.ReadFile(filepath.Join(stackDir, "docker-compose.yml")); err == nil && len(existing) > 0 {
		composeBytes = existing
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "docker-compose.yml"), composeBytes, 0o600); err != nil {
		return err
	}

	hasEnv := false
	if envBytes, err := os.ReadFile(filepath.Join(stackDir, ".env")); err == nil {
		if err := os.WriteFile(filepath.Join(tmpDir, ".env"), envBytes, 0o600); err != nil {
			return err
		}
		hasEnv = true
	}

	hasAppData := false
	var appDataBytes int64
	var appDataSHA string
	if appDataPath, err := SafeAppDataPath(s.appDataDir, app.ID); err == nil {
		if info, stErr := os.Stat(appDataPath); stErr == nil && info.IsDir() {
			tarPath := filepath.Join(tmpDir, "appdata.tar.gz")
			if err := archiveDirectoryTarGz(appDataPath, tarPath); err != nil {
				return fmt.Errorf("gagal mengarsipkan AppData sebelum update: %w", err)
			}
			sum, sz, err := sha256File(tarPath)
			if err != nil {
				return fmt.Errorf("gagal menghitung SHA-256 arsip AppData rollback: %w", err)
			}
			hasAppData = true
			appDataBytes = sz
			appDataSHA = sum
		}
	}

	rm := rollbackManifest{
		AppID:          app.ID,
		PreviousImage:  app.Image,
		CandidateImage: candidateImage,
		CapturedAt:     time.Now().Format(time.RFC3339),
		HasEnv:         hasEnv,
		HasAppData:     hasAppData,
		AppDataBytes:   appDataBytes,
		AppDataSHA256:  appDataSHA,
	}
	metaBytes, err := json.MarshalIndent(rm, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "manifest.json"), metaBytes, 0o600); err != nil {
		return err
	}

	oldDir := rbDir + ".old"
	_ = os.RemoveAll(oldDir)
	hadOld := false
	if _, err := os.Stat(rbDir); err == nil {
		if err := os.Rename(rbDir, oldDir); err != nil {
			return err
		}
		hadOld = true
	}
	if err := os.Rename(tmpDir, rbDir); err != nil {
		if hadOld {
			_ = os.Rename(oldDir, rbDir)
		}
		return err
	}
	cleanupTmp = false
	if hadOld {
		_ = os.RemoveAll(oldDir)
	}
	return nil
}

func (s *Store) restoreRollbackSnapshot(appID string) (*rollbackManifest, []byte, error) {
	rm := s.readRollbackManifest(appID)
	if rm == nil {
		return nil, nil, fmt.Errorf("snapshot rollback tidak ditemukan untuk %s", appID)
	}
	rbDir := s.rollbackDir(appID)
	stackDir := filepath.Join(s.dataDir, appID)
	if err := os.MkdirAll(stackDir, 0o755); err != nil {
		return nil, nil, err
	}

	composeBytes, err := os.ReadFile(filepath.Join(rbDir, "docker-compose.yml"))
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(stackDir, "docker-compose.yml"), composeBytes, 0o644); err != nil {
		return nil, nil, err
	}

	envDst := filepath.Join(stackDir, ".env")
	if rm.HasEnv {
		envBytes, err := os.ReadFile(filepath.Join(rbDir, ".env"))
		if err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(envDst, envBytes, 0o600); err != nil {
			return nil, nil, err
		}
	} else {
		_ = os.Remove(envDst)
	}

	if rm.HasAppData {
		appDataPath, err := SafeAppDataPath(s.appDataDir, appID)
		if err != nil {
			return nil, nil, err
		}
		tarPath := filepath.Join(rbDir, "appdata.tar.gz")
		if rm.AppDataSHA256 != "" {
			actualSHA, _, err := sha256File(tarPath)
			if err != nil {
				return nil, nil, fmt.Errorf("gagal memverifikasi arsip AppData rollback: %w", err)
			}
			if !strings.EqualFold(actualSHA, rm.AppDataSHA256) {
				return nil, nil, fmt.Errorf("checksum SHA-256 arsip AppData rollback tidak cocok (diharapkan %s, ditemukan %s) — pemulihan dibatalkan demi keamanan data", rm.AppDataSHA256[:12], actualSHA[:12])
			}
		}
		staging := filepath.Join(s.appDataDir, "."+appID+".rollback-tmp")
		_ = os.RemoveAll(staging)
		if err := extractDirectoryTarGz(tarPath, staging); err != nil {
			_ = os.RemoveAll(staging)
			return nil, nil, fmt.Errorf("gagal mengekstrak arsip AppData rollback: %w", err)
		}
		backupOld := filepath.Join(s.appDataDir, "."+appID+".rollback-old")
		_ = os.RemoveAll(backupOld)
		hadOld := false
		if _, err := os.Stat(appDataPath); err == nil {
			if err := os.Rename(appDataPath, backupOld); err != nil {
				_ = os.RemoveAll(staging)
				return nil, nil, fmt.Errorf("gagal memindahkan AppData saat ini untuk rollback: %w", err)
			}
			hadOld = true
		}
		if err := os.Rename(staging, appDataPath); err != nil {
			if hadOld {
				_ = os.Rename(backupOld, appDataPath)
			}
			_ = os.RemoveAll(staging)
			return nil, nil, fmt.Errorf("gagal memulihkan AppData rollback: %w", err)
		}
		if hadOld {
			_ = os.RemoveAll(backupOld)
		}
	}

	return rm, composeBytes, nil
}

func probeAppHealth(ctx context.Context, app AppItem) (HealthCheckResult, error) {
	nowStr := time.Now().Format("15:04:05")
	if app.Port <= 0 {
		return HealthCheckResult{
			AppID:     app.ID,
			Healthy:   true,
			Protocol:  "none",
			Target:    "internal",
			CheckedAt: nowStr,
			Message:   "Aplikasi tidak mempublikasikan port jaringan eksternal.",
		}, nil
	}
	start := time.Now()
	if strings.EqualFold(app.Scheme, "tcp") {
		target := fmt.Sprintf("127.0.0.1:%d", app.Port)
		d := net.Dialer{Timeout: 2 * time.Second}
		conn, err := d.DialContext(ctx, "tcp", target)
		lat := int(time.Since(start).Milliseconds())
		if err != nil {
			return HealthCheckResult{
				AppID:     app.ID,
				Healthy:   false,
				Protocol:  "tcp",
				Target:    target,
				LatencyMs: lat,
				CheckedAt: nowStr,
				Message:   fmt.Sprintf("Port TCP %d belum merespons: %v", app.Port, err),
			}, err
		}
		_ = conn.Close()
		return HealthCheckResult{
			AppID:     app.ID,
			Healthy:   true,
			Protocol:  "tcp",
			Target:    target,
			LatencyMs: lat,
			CheckedAt: nowStr,
			Message:   fmt.Sprintf("Layanan TCP pada port %d merespons normal (%d ms)", app.Port, lat),
		}, nil
	}
	scheme := "http"
	if strings.EqualFold(app.Scheme, "https") {
		scheme = "https"
	}
	indexPath := strings.TrimSpace(app.IndexPath)
	if indexPath == "" {
		indexPath = "/"
	}
	if !strings.HasPrefix(indexPath, "/") {
		indexPath = "/" + indexPath
	}
	target := fmt.Sprintf("%s://127.0.0.1:%d%s", scheme, app.Port, indexPath)
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return HealthCheckResult{AppID: app.ID, Healthy: false, Protocol: scheme, Target: target, CheckedAt: nowStr, Message: err.Error()}, err
	}
	resp, err := client.Do(req)
	lat := int(time.Since(start).Milliseconds())
	if err != nil {
		return HealthCheckResult{
			AppID:     app.ID,
			Healthy:   false,
			Protocol:  scheme,
			Target:    target,
			LatencyMs: lat,
			CheckedAt: nowStr,
			Message:   fmt.Sprintf("Endpoint %s belum merespons: %v", target, err),
		}, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 500 {
		err := fmt.Errorf("layanan merespons HTTP %d", resp.StatusCode)
		return HealthCheckResult{
			AppID:      app.ID,
			Healthy:    false,
			Protocol:   scheme,
			Target:     target,
			StatusCode: resp.StatusCode,
			LatencyMs:  lat,
			CheckedAt:  nowStr,
			Message:    fmt.Sprintf("Layanan mengembalikan galat HTTP %d (%d ms)", resp.StatusCode, lat),
		}, err
	}
	return HealthCheckResult{
		AppID:      app.ID,
		Healthy:    true,
		Protocol:   scheme,
		Target:     target,
		StatusCode: resp.StatusCode,
		LatencyMs:  lat,
		CheckedAt:  nowStr,
		Message:    fmt.Sprintf("Layanan sehat — HTTP %d (%d ms)", resp.StatusCode, lat),
	}, nil
}

func defaultAppHealthCheck(ctx context.Context, app AppItem) error {
	_, err := probeAppHealth(ctx, app)
	return err
}

// CheckAppHealth performs an on-demand HTTP/TCP health probe for an installed app.
func (s *Store) CheckAppHealth(ctx context.Context, id string) (HealthCheckResult, error) {
	cleanID := strings.TrimSpace(id)
	s.mu.RLock()
	app, ok := s.findOrPromoteAppLocked(cleanID)
	s.mu.RUnlock()
	if !ok {
		return HealthCheckResult{}, fmt.Errorf("app not found: %s", cleanID)
	}
	if !app.Installed {
		return HealthCheckResult{}, fmt.Errorf("app %s is not installed", cleanID)
	}
	res, _ := probeAppHealth(ctx, *app)
	return res, nil
}

func (s *Store) waitAppHealthy(ctx context.Context, app AppItem) error {
	s.mu.RLock()
	fn := s.healthCheck
	timeout := s.healthTimeout
	interval := s.healthInterval
	s.mu.RUnlock()
	if fn == nil {
		fn = defaultAppHealthCheck
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	hctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var lastErr error
	for {
		if err := fn(hctx, app); err == nil {
			return nil
		} else {
			lastErr = err
		}
		select {
		case <-hctx.Done():
			if lastErr != nil {
				return lastErr
			}
			return hctx.Err()
		case <-time.After(interval):
		}
	}
}

func (s *Store) StartUpdateJob(id string) (string, error) {
	return s.StartUpdateJobWithOptions(UpdateRequest{ID: id})
}

func (s *Store) StartUpdateJobWithOptions(req UpdateRequest) (string, error) {
	if !s.dockerActive {
		return "", fmt.Errorf("Docker Engine / Compose unavailable")
	}
	id := strings.TrimSpace(req.ID)
	s.mu.RLock()
	app, ok := s.findOrPromoteAppLocked(id)
	catApp := s.catalog.lookup(id)
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("app not found: %s", id)
	}
	if !app.Installed {
		return "", fmt.Errorf("app %s is not installed", id)
	}

	catalogYAML := ""
	if catApp != nil && !app.Custom {
		if err := catApp.requireHostArch(s.hostArch); err != nil {
			return "", err
		}
		catalogYAML = catApp.ComposeYAML
	} else if err := app.requireHostArch(s.hostArch); err != nil {
		return "", err
	}
	candidateYAML, candidateImage, _, err := ApplyCandidateImagesToCompose(app.ComposeYAML, catalogYAML, req.TargetImage)
	if err != nil {
		return "", err
	}
	if candidateImage == "" {
		candidateImage = app.Image
	}

	snap := s.jobs.StartJob(app.ID, "update")
	s.jobs.Publish(snap.JobID, AppJobEvent{
		Phase:        "snapshot",
		Percent:      8,
		ResolvedPort: app.Port,
		Message:      fmt.Sprintf("Membuat cadangan rollback untuk %s sebelum memperbarui ke %s...", app.Name, candidateImage),
	})

	prevApp := *app
	envVars := ResolveSystemEnv(prevApp.ID, s.appDataDir)

	go func() {
		stackDir := filepath.Join(s.dataDir, prevApp.ID)
		envPath, err := writeStackEnvFile(stackDir, envVars)
		if err != nil {
			s.failUpdateJob(snap.JobID, &prevApp, err.Error())
			return
		}
		composePath := filepath.Join(stackDir, "docker-compose.yml")
		if _, err := os.Stat(composePath); err != nil {
			_ = os.WriteFile(composePath, []byte(prevApp.ComposeYAML), 0o644)
		}

		// Pause running app briefly for consistent snapshot of AppData/DB files.
		wasRunning := prevApp.Status == "running"
		if wasRunning {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), defaultLifecycleTimeout)
			_ = s.runComposeStream(stopCtx, prevApp.ID, composePath, envPath, nil, "stop")
			stopCancel()
		}

		if err := s.captureRollbackSnapshot(prevApp, candidateImage); err != nil {
			if wasRunning {
				upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
				_ = s.runComposeStream(upCtx, prevApp.ID, composePath, envPath, nil, "up", "-d", "--remove-orphans")
				upCancel()
			}
			s.failUpdateJob(snap.JobID, &prevApp, fmt.Sprintf("gagal membuat snapshot rollback: %v", err))
			return
		}

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "apply-candidate",
			Percent:      18,
			ResolvedPort: prevApp.Port,
			Message:      fmt.Sprintf("Menerapkan digest kandidat %s...", candidateImage),
		})
		if err := os.WriteFile(composePath, candidateYAML, 0o644); err != nil {
			s.autoRollbackUpdate(snap.JobID, prevApp, composePath, envPath, fmt.Sprintf("gagal menulis docker-compose.yml kandidat: %v", err))
			return
		}

		pullCtx, pullCancel := context.WithTimeout(context.Background(), pullTimeout(candidateImage))
		defer pullCancel()
		pct := 25
		if err := s.runComposeStream(pullCtx, prevApp.ID, composePath, envPath, func(line string) {
			if pct < 70 {
				pct += 4
			}
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:        "pull",
				Percent:      pct,
				ResolvedPort: prevApp.Port,
				Message:      fmt.Sprintf("Mengunduh pembaruan %s...", prevApp.Name),
				Line:         line,
			})
		}, "pull"); err != nil {
			s.autoRollbackUpdate(snap.JobID, prevApp, composePath, envPath, fmt.Sprintf("gagal pull pembaruan: %v", err))
			return
		}

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "up",
			Percent:      78,
			ResolvedPort: prevApp.Port,
			Message:      fmt.Sprintf("Membuat ulang kontainer %s...", prevApp.Name),
		})
		upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
		defer upCancel()
		if err := s.runComposeStream(upCtx, prevApp.ID, composePath, envPath, func(line string) {
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:        "up",
				Percent:      84,
				ResolvedPort: prevApp.Port,
				Message:      fmt.Sprintf("Menjalankan ulang %s...", prevApp.Name),
				Line:         line,
			})
		}, "up", "-d", "--remove-orphans"); err != nil {
			s.autoRollbackUpdate(snap.JobID, prevApp, composePath, envPath, fmt.Sprintf("gagal recreate kontainer: %v", err))
			return
		}

		updatedApp := prevApp
		updatedApp.Image = candidateImage
		updatedApp.ComposeYAML = string(candidateYAML)
		if candidateImage != prevApp.Image {
			updatedApp.Review = nil
		}

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "healthcheck",
			Percent:      90,
			ResolvedPort: prevApp.Port,
			Message:      fmt.Sprintf("Memverifikasi kesehatan layanan %s...", prevApp.Name),
		})
		if err := s.waitAppHealthy(context.Background(), updatedApp); err != nil {
			s.autoRollbackUpdate(snap.JobID, prevApp, composePath, envPath, fmt.Sprintf("pemeriksaan kesehatan pasca-update gagal: %v", err))
			return
		}

		now := time.Now().Format("15:04:05")
		updatedApp.Status = "running"
		updatedApp.UpdatedAt = now
		updatedApp.RecentLogs = append(updatedApp.RecentLogs, fmt.Sprintf("[%s] Updated to %s & passed healthcheck", now, candidateImage))
		if len(updatedApp.RecentLogs) > 30 {
			updatedApp.RecentLogs = updatedApp.RecentLogs[len(updatedApp.RecentLogs)-30:]
		}
		s.mu.Lock()
		s.state[updatedApp.ID] = updatedApp
		s.saveStateLocked()
		s.mu.Unlock()
		s.invalidateDockerStates()
		s.logFn("INFO", "app-store", fmt.Sprintf("Updated container %s to %s (healthcheck passed)", updatedApp.Name, candidateImage))

		cp := updatedApp
		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "done",
			Percent:      100,
			ResolvedPort: updatedApp.Port,
			Message:      fmt.Sprintf("%s berhasil diperbarui dan lulus uji kesehatan", updatedApp.Name),
			Status:       "done",
			App:          &cp,
		})
	}()

	return snap.JobID, nil
}

func (s *Store) autoRollbackUpdate(jobID string, prevApp AppItem, composePath, envPath, cause string) {
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:        "rollback",
		Percent:      95,
		ResolvedPort: prevApp.Port,
		Message:      fmt.Sprintf("Pembaruan gagal; memulihkan %s ke versi %s...", prevApp.Name, prevApp.Image),
	})

	stopCtx, stopCancel := context.WithTimeout(context.Background(), defaultLifecycleTimeout)
	_ = s.runComposeStream(stopCtx, prevApp.ID, composePath, envPath, nil, "stop")
	stopCancel()

	_, restoredYAML, rbErr := s.restoreRollbackSnapshot(prevApp.ID)
	if rbErr != nil {
		s.failUpdateJob(jobID, &prevApp, fmt.Sprintf("%s (rollback otomatis gagal: %v)", cause, rbErr))
		return
	}
	upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
	upErr := s.runComposeStream(upCtx, prevApp.ID, composePath, envPath, nil, "up", "-d", "--remove-orphans")
	upCancel()
	if upErr != nil {
		s.failUpdateJob(jobID, &prevApp, fmt.Sprintf("%s (gagal menyalakan ulang versi lama: %v)", cause, upErr))
		return
	}

	now := time.Now().Format("15:04:05")
	prevApp.ComposeYAML = string(restoredYAML)
	prevApp.UpdatedAt = now
	if hErr := s.waitAppHealthy(context.Background(), prevApp); hErr == nil {
		prevApp.Status = "running"
	} else {
		prevApp.Status = "error"
	}
	prevApp.RecentLogs = append(prevApp.RecentLogs, fmt.Sprintf("[%s] AUTO-ROLLBACK to %s: %s", now, prevApp.Image, cause))
	if len(prevApp.RecentLogs) > 30 {
		prevApp.RecentLogs = prevApp.RecentLogs[len(prevApp.RecentLogs)-30:]
	}
	s.mu.Lock()
	s.state[prevApp.ID] = prevApp
	s.saveStateLocked()
	s.mu.Unlock()
	s.invalidateDockerStates()
	_ = os.RemoveAll(s.rollbackDir(prevApp.ID))

	msg := fmt.Sprintf("%s — versi sebelumnya (%s) dan data telah dipulihkan otomatis.", cause, prevApp.Image)
	s.logFn("WARN", "app-store", fmt.Sprintf("Auto-rolled back %s: %s", prevApp.Name, msg))
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:   "error",
		Percent: 100,
		Message: msg,
		Error:   msg,
		Status:  "error",
	})
}

func (s *Store) StartRollbackJob(id string) (string, error) {
	if !s.dockerActive {
		return "", fmt.Errorf("Docker Engine / Compose unavailable")
	}
	cleanID := strings.TrimSpace(id)
	s.mu.RLock()
	app, ok := s.findOrPromoteAppLocked(cleanID)
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("app not found: %s", cleanID)
	}
	if !app.Installed {
		return "", fmt.Errorf("app %s is not installed", cleanID)
	}
	rm := s.readRollbackManifest(app.ID)
	if rm == nil {
		return "", fmt.Errorf("snapshot rollback tidak tersedia untuk %s", app.ID)
	}

	snap := s.jobs.StartJob(app.ID, "rollback")
	s.jobs.Publish(snap.JobID, AppJobEvent{
		Phase:        "down",
		Percent:      15,
		ResolvedPort: app.Port,
		Message:      fmt.Sprintf("Menghentikan %s untuk memulihkan versi %s...", app.Name, rm.PreviousImage),
	})

	appCopy := *app
	envVars := ResolveSystemEnv(appCopy.ID, s.appDataDir)

	go func() {
		stackDir := filepath.Join(s.dataDir, appCopy.ID)
		envPath := filepath.Join(stackDir, ".env")
		composePath := filepath.Join(stackDir, "docker-compose.yml")

		stopCtx, stopCancel := context.WithTimeout(context.Background(), defaultLifecycleTimeout)
		_ = s.runComposeStream(stopCtx, appCopy.ID, composePath, envPath, nil, "stop")
		stopCancel()

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "rollback",
			Percent:      45,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("Memulihkan konfigurasi dan data %s...", appCopy.Name),
		})
		restoredMeta, restoredYAML, err := s.restoreRollbackSnapshot(appCopy.ID)
		if err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, fmt.Sprintf("gagal memulihkan snapshot rollback: %v", err))
			return
		}
		if _, err := os.Stat(envPath); err != nil {
			envPath, _ = writeStackEnvFile(stackDir, envVars)
		}

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "up",
			Percent:      75,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("Menjalankan ulang %s (%s)...", appCopy.Name, restoredMeta.PreviousImage),
		})
		upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
		defer upCancel()
		if err := s.runComposeStream(upCtx, appCopy.ID, composePath, envPath, func(line string) {
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:        "up",
				Percent:      82,
				ResolvedPort: appCopy.Port,
				Message:      fmt.Sprintf("Menyalakan ulang %s...", appCopy.Name),
				Line:         line,
			})
		}, "up", "-d", "--remove-orphans"); err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, fmt.Sprintf("gagal menjalankan versi rollback: %v", err))
			return
		}

		appCopy.Image = restoredMeta.PreviousImage
		appCopy.ComposeYAML = string(restoredYAML)

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "healthcheck",
			Percent:      90,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("Memverifikasi kesehatan %s setelah rollback...", appCopy.Name),
		})
		if err := s.waitAppHealthy(context.Background(), appCopy); err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, fmt.Sprintf("layanan belum sehat setelah rollback: %v", err))
			return
		}

		now := time.Now().Format("15:04:05")
		appCopy.Status = "running"
		appCopy.UpdatedAt = now
		appCopy.RecentLogs = append(appCopy.RecentLogs, fmt.Sprintf("[%s] Rolled back to %s and restored AppData", now, restoredMeta.PreviousImage))
		if len(appCopy.RecentLogs) > 30 {
			appCopy.RecentLogs = appCopy.RecentLogs[len(appCopy.RecentLogs)-30:]
		}
		s.mu.Lock()
		s.state[appCopy.ID] = appCopy
		s.saveStateLocked()
		s.mu.Unlock()
		s.invalidateDockerStates()
		_ = os.RemoveAll(s.rollbackDir(appCopy.ID))
		s.logFn("INFO", "app-store", fmt.Sprintf("Rolled back %s to %s", appCopy.Name, restoredMeta.PreviousImage))

		cp := appCopy
		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "done",
			Percent:      100,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("%s berhasil dipulihkan ke %s", appCopy.Name, restoredMeta.PreviousImage),
			Status:       "done",
			App:          &cp,
		})
	}()

	return snap.JobID, nil
}

func (s *Store) failUpdateJob(jobID string, app *AppItem, errMsg string) {
	now := time.Now().Format("15:04:05")
	s.mu.Lock()
	app.Status = "error"
	app.UpdatedAt = now
	app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR update: %s", now, errMsg))
	s.state[app.ID] = *app
	s.saveStateLocked()
	s.mu.Unlock()
	s.invalidateDockerStates()
	s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to update %s: %s", app.Name, errMsg))
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:   "error",
		Percent: 100,
		Message: errMsg,
		Error:   errMsg,
		Status:  "error",
	})
}
