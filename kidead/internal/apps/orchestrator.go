// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultPullTimeout      = 30 * time.Minute
	defaultUpTimeout        = 5 * time.Minute
	defaultLifecycleTimeout = 60 * time.Second
)

var (
	ErrAlreadyInstalled = errors.New("app is already installed")
	ErrInvalidCustomApp = errors.New("invalid custom app specification")
	ErrPortConflict     = errors.New("port conflict detected")
	ansiCSIRe           = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
)

func pullTimeout(images ...string) time.Duration {
	if raw := strings.TrimSpace(os.Getenv("KIDEA_DOCKER_PULL_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= time.Minute {
			return d
		}
	}
	// The amd64 Ollama image exceeds 3 GB, even before downloading a model.
	if len(images) > 0 && strings.HasPrefix(images[0], "ollama/ollama:") {
		return 2 * time.Hour
	}
	return defaultPullTimeout
}

func SafeAppDataPath(appDataDir, appID string) (string, error) {
	if strings.TrimSpace(appDataDir) == "" {
		return "", fmt.Errorf("appDataDir is not configured")
	}
	cleanID := SanitizeAppID(appID)
	if cleanID == "" || cleanID != appID || strings.ContainsAny(appID, `/\`) || strings.Contains(appID, "..") {
		return "", fmt.Errorf("invalid app id for AppData path: %q", appID)
	}
	absRoot, err := filepath.Abs(appDataDir)
	if err != nil {
		return "", err
	}
	absTarget := filepath.Join(absRoot, cleanID)
	if absTarget == absRoot || filepath.Dir(absTarget) != absRoot {
		return "", fmt.Errorf("unsafe AppData path resolved outside root")
	}
	if st, err := os.Lstat(absTarget); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing symlink AppData path: %s", absTarget)
		}
		evalRoot, errRoot := filepath.EvalSymlinks(absRoot)
		evalParent, errParent := filepath.EvalSymlinks(filepath.Dir(absTarget))
		if errRoot == nil && errParent == nil && evalParent != evalRoot {
			return "", fmt.Errorf("unsafe AppData parent symlink resolved outside root")
		}
	}
	return absTarget, nil
}

func ResolveSystemEnv(appID, appDataDir string) map[string]string {
	puid := strings.TrimSpace(os.Getenv("KIDEA_PUID"))
	if puid == "" {
		if runtime.GOOS == "linux" && os.Getuid() > 0 {
			puid = strconv.Itoa(os.Getuid())
		} else {
			puid = "1000"
		}
	}
	pgid := strings.TrimSpace(os.Getenv("KIDEA_PGID"))
	if pgid == "" {
		if runtime.GOOS == "linux" && os.Getgid() > 0 {
			pgid = strconv.Itoa(os.Getgid())
		} else {
			pgid = "1000"
		}
	}
	tz := strings.TrimSpace(os.Getenv("TZ"))
	if tz == "" && runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/etc/timezone"); err == nil {
			tz = strings.TrimSpace(string(raw))
		}
	}
	if tz == "" {
		tz = "Asia/Jakarta"
	}

	appDir := filepath.ToSlash(filepath.Join(appDataDir, appID))
	return map[string]string{
		"PUID":         puid,
		"PGID":         pgid,
		"TZ":           tz,
		"APP_DATA_DIR": appDir,
		"AppID":        appID,
		"HOST_IP":      detectHostIPv4(),
	}
}

func detectHostIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
			continue
		}
		if v4 := ipNet.IP.To4(); v4 != nil {
			return v4.String()
		}
	}
	return "127.0.0.1"
}

func ensurePersistedHexSecret(env map[string]string, existingEnvText, key string, numBytes int) error {
	delete(env, key)
	for _, line := range strings.Split(existingEnvText, "\n") {
		line = strings.TrimRight(line, "\r")
		if value, ok := strings.CutPrefix(line, key+"="); ok && value != "" {
			env[key] = value
			return nil
		}
	}
	secret := make([]byte, numBytes)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	env[key] = hex.EncodeToString(secret)
	return nil
}

func writeStackEnvFile(stackDir string, env map[string]string) (string, error) {
	if err := os.MkdirAll(stackDir, 0o755); err != nil {
		return "", err
	}
	envPath := filepath.Join(stackDir, ".env")
	// Keep initial database and application secrets out of the catalog and API responses.
	// Compose reads this file on install, update and subsequent starts.
	appID := filepath.Base(stackDir)
	needPostgres := appID == "postgres"
	need64 := !needPostgres && needsSecret(appID)
	need32 := needsSecret32(appID)
	if needPostgres || need64 || need32 {
		old, err := os.ReadFile(envPath)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		existing := string(old)
		if needPostgres {
			if err := ensurePersistedHexSecret(env, existing, "KIDEA_POSTGRES_PASSWORD", 32); err != nil {
				return "", err
			}
		}
		if need64 {
			if err := ensurePersistedHexSecret(env, existing, "KIDEA_SECRET", 32); err != nil {
				return "", err
			}
		}
		if need32 {
			if err := ensurePersistedHexSecret(env, existing, "KIDEA_SECRET_32", 16); err != nil {
				return "", err
			}
		}
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		if strings.TrimSpace(k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var b strings.Builder
	for _, k := range keys {
		val := strings.ReplaceAll(strings.ReplaceAll(env[k], "\r", ""), "\n", " ")
		if strings.ContainsAny(val, " \t#\"'") {
			val = strconv.Quote(val)
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(val)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(envPath, []byte(b.String()), 0o600); err != nil {
		return "", err
	}
	return envPath, nil
}

func splitCRorLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func stripANSI(s string) string {
	return strings.TrimSpace(ansiCSIRe.ReplaceAllString(s, ""))
}

func (s *Store) runComposeStream(
	ctx context.Context,
	projectName, composePath, envPath string,
	onLine func(string),
	args ...string,
) error {
	if h, ok := s.useHelperDocker(); ok {
		appID := projectName
		if appID == "" {
			appID = filepath.Base(filepath.Dir(composePath))
		}
		params, err := parseComposeArgsToHelperParams(appID, args)
		if err != nil {
			return err
		}
		res, err := h.AppComposeExec(ctx, params)
		var tail []string
		for _, rawLine := range strings.Split(strings.ReplaceAll(res.Output, "\r", "\n"), "\n") {
			line := stripANSI(rawLine)
			if line == "" {
				continue
			}
			tail = append(tail, line)
			if len(tail) > 20 {
				tail = tail[len(tail)-20:]
			}
			if onLine != nil {
				onLine(line)
			}
		}
		if err != nil {
			return err
		}
		if res.ExitCode != 0 {
			summary := strings.Join(tail, " | ")
			if summary != "" {
				return fmt.Errorf("compose %s gagal (exit %d): %s", params.Operation, res.ExitCode, summary)
			}
			return fmt.Errorf("compose %s gagal (exit %d)", params.Operation, res.ExitCode)
		}
		return nil
	}

	if len(s.composeBin) == 0 {
		return fmt.Errorf("docker compose binary not found")
	}
	fullArgs := append([]string{}, s.composeBin[1:]...)
	if projectName != "" {
		fullArgs = append(fullArgs, "--project-name", projectName)
	}
	if envPath != "" {
		if _, err := os.Stat(envPath); err == nil {
			fullArgs = append(fullArgs, "--env-file", envPath)
		}
	}
	fullArgs = append(fullArgs, "-f", composePath)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, s.composeBin[0], fullArgs...)
	cmd.WaitDelay = 3 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var tailMu sync.Mutex
	var tail []string
	var wg sync.WaitGroup
	readPipe := func(r io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 16*1024), 256*1024)
		sc.Split(splitCRorLF)
		for sc.Scan() {
			line := stripANSI(sc.Text())
			if line == "" {
				continue
			}
			tailMu.Lock()
			tail = append(tail, line)
			if len(tail) > 20 {
				tail = tail[len(tail)-20:]
			}
			tailMu.Unlock()
			if onLine != nil {
				onLine(line)
			}
		}
	}

	wg.Add(2)
	go readPipe(stdout)
	go readPipe(stderr)
	wg.Wait()

	if err := cmd.Wait(); err != nil {
		tailMu.Lock()
		summary := strings.Join(tail, " | ")
		tailMu.Unlock()
		if summary != "" {
			return fmt.Errorf("%w: %s", err, summary)
		}
		return err
	}
	return nil
}

func (s *Store) Preflight(ctx context.Context, req PreflightRequest) (*PreflightResult, error) {
	s.mu.RLock()
	var target *AppItem
	if strings.TrimSpace(req.ID) != "" {
		if app, ok := s.findOrPromoteAppLocked(req.ID); ok {
			target = app
		}
	}
	allApps := s.mergedAppsLocked()
	s.mu.RUnlock()

	rawYAML := strings.TrimSpace(req.ComposeYAML)
	if rawYAML == "" {
		if target == nil {
			return nil, fmt.Errorf("app not found: %s", req.ID)
		}
		rawYAML = target.ComposeYAML
	}

	parsed, err := ParseManifestYAML([]byte(rawYAML), req.ID, s.hostArch, s.appDataDir, nil)
	if err != nil {
		return nil, err
	}
	if target != nil {
		if len(target.Architectures) > 0 {
			parsed.Architectures = target.Architectures
			parsed.ArchCompatible = IsArchCompatible(parsed.Architectures, s.hostArch)
		}
	}

	var dockerPorts map[string]string
	if s.dockerActive {
		dockerPorts = s.publishedHostPorts(ctx)
	}
	conflicts := CheckPortConflicts(parsed.PortMappings, allApps, parsed.ID, dockerPorts, s.portProbe)

	vols := make([]VolumeSpec, len(parsed.VolumeMappings))
	for i, v := range parsed.VolumeMappings {
		normHost, _ := NormalizeHostVolumePath(v.HostPath, parsed.ID, s.appDataDir)
		v.HostPath = normHost
		vols[i] = v
	}

	return &PreflightResult{
		AppID:           parsed.ID,
		HostArch:        s.hostArch,
		ArchCompatible:  parsed.ArchCompatible,
		DockerAvailable: s.dockerActive,
		AppDataPath:     filepath.Join(s.appDataDir, parsed.ID),
		Ports:           parsed.PortMappings,
		Conflicts:       conflicts,
		Volumes:         vols,
		DefaultEnv:      ResolveSystemEnv(parsed.ID, s.appDataDir),
		EnvVars:         parsed.EnvVars,
	}, nil
}

func (s *Store) StartInstallJob(req InstallRequest) (string, int, error) {
	if !s.dockerActive {
		return "", 0, fmt.Errorf("Docker Engine / Compose unavailable")
	}

	s.mu.Lock()
	app, ok := s.findOrPromoteAppLocked(req.ID)
	if !ok {
		s.mu.Unlock()
		return "", 0, fmt.Errorf("app not found: %s", req.ID)
	}
	allApps := s.mergedAppsLocked()
	rawYAML := strings.TrimSpace(req.ComposeYAML)
	if rawYAML == "" {
		rawYAML = app.ComposeYAML
	}
	s.mu.Unlock()

	if !app.ArchCompatible && len(app.Architectures) > 0 {
		return "", 0, fmt.Errorf("arsitektur %s tidak didukung oleh %s", s.hostArch, app.ID)
	}
	if rawYAML == "" {
		return "", 0, fmt.Errorf("missing docker-compose.yml for app %s", app.ID)
	}

	// Pre-rewrite overrides to determine final host ports BEFORE scanning host conflicts
	preYAML, _, _, err := RewriteComposePortsAndVolumes(
		[]byte(rawYAML), app.ID, s.appDataDir, nil, req.PortOverrides, req.VolumeOverrides, req.Env,
	)
	if err != nil {
		return "", 0, err
	}
	parsed, err := ParseManifestYAML(preYAML, app.ID, s.hostArch, s.appDataDir, nil)
	if err != nil {
		return "", 0, err
	}

	dockerPorts := s.publishedHostPorts(context.Background())
	conflicts := CheckPortConflicts(parsed.PortMappings, allApps, app.ID, dockerPorts, s.portProbe)
	portRemap := make(map[int]int)
	if len(conflicts) > 0 {
		if !req.AutoResolvePorts {
			first := conflicts[0]
			return "", 0, fmt.Errorf("%w: port %d/%s is in use by %s (suggested :%d)",
				ErrPortConflict, first.Port, first.Protocol, first.ConflictWith, first.SuggestedPort)
		}
		for _, c := range conflicts {
			if c.SuggestedPort > 0 {
				portRemap[c.Port] = c.SuggestedPort
			}
		}
	}

	finalYAML, resolvedPort, dirsToCreate, err := RewriteComposePortsAndVolumes(
		preYAML, app.ID, s.appDataDir, portRemap, nil, nil, nil,
	)
	if err != nil {
		return "", 0, err
	}
	if resolvedPort == 0 {
		resolvedPort = parsed.Port
	}

	app.ComposeYAML = string(finalYAML)
	app.PortMappings, app.VolumeMappings, app.EnvVars = nil, nil, nil
	if len(req.PortOverrides) > 0 || len(portRemap) > 0 || strings.TrimSpace(req.ComposeYAML) != "" || len(req.VolumeOverrides) > 0 || len(req.Env) > 0 {
		app.ComposeModified = true
	}
	if resolvedPort > 0 {
		app.Port = resolvedPort
	}
	if parsed.Image != "" {
		if app.Image != parsed.Image {
			app.Review = nil
		}
		app.Image = parsed.Image
	}
	EnrichAppMetadata(app, s.hostArch, s.appDataDir)

	snap := s.jobs.StartJob(app.ID, "install")
	s.jobs.Publish(snap.JobID, AppJobEvent{
		Phase:        "preflight",
		Percent:      5,
		ResolvedPort: resolvedPort,
		Message:      fmt.Sprintf("Menyiapkan konfigurasi %s (port :%d)", app.Name, resolvedPort),
		Status:       "running",
	})

	appCopy := *app
	envVars := ResolveSystemEnv(appCopy.ID, s.appDataDir)
	for k, v := range req.Env {
		if strings.TrimSpace(k) != "" {
			envVars[strings.TrimSpace(k)] = v
		}
	}

	go s.executeInstallJob(snap.JobID, appCopy, finalYAML, dirsToCreate, envVars, resolvedPort)
	return snap.JobID, resolvedPort, nil
}

func (s *Store) executeInstallJob(
	jobID string,
	app AppItem,
	composeYAML []byte,
	dirsToCreate []string,
	envVars map[string]string,
	resolvedPort int,
) {
	now := func() string { return time.Now().Format("15:04:05") }

	s.jobs.Publish(jobID, AppJobEvent{
		Phase:        "prepare-dirs",
		Percent:      12,
		ResolvedPort: resolvedPort,
		Message:      fmt.Sprintf("Membuat direktori AppData di %s", filepath.Join(s.appDataDir, app.ID)),
	})

	for _, dir := range dirsToCreate {
		// n8n runs as the node user. Only initialize a new, managed directory.
		if app.ID == "n8n" && runtime.GOOS == "linux" && os.Geteuid() == 0 && dir == filepath.Join(s.appDataDir, "n8n") {
			if err := os.Mkdir(dir, 0o750); err == nil {
				if err := os.Chown(dir, 1000, 1000); err != nil {
					s.failInstallJob(jobID, &app, err.Error())
					return
				}
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			s.failInstallJob(jobID, &app, fmt.Sprintf("gagal membuat folder AppData %s: %v", dir, err))
			return
		}
	}

	stackDir := filepath.Join(s.dataDir, app.ID)
	if app.ID == "postgres" && bytes.Contains(composeYAML, []byte("${KIDEA_POSTGRES_PASSWORD:")) {
		legacy := filepath.Join(s.appDataDir, "postgres", "data", "PG_VERSION")
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			s.failInstallJob(jobID, &app, "Periksa dan migrasikan data PostgreSQL lama sebelum memasang PostgreSQL 19.")
			return
		}
	}
	envPath, err := writeStackEnvFile(stackDir, envVars)
	if err != nil {
		s.failInstallJob(jobID, &app, fmt.Sprintf("gagal menulis .env stack: %v", err))
		return
	}
	composePath := filepath.Join(stackDir, "docker-compose.yml")
	if err := os.WriteFile(composePath, composeYAML, 0o644); err != nil {
		s.failInstallJob(jobID, &app, fmt.Sprintf("gagal menulis docker-compose.yml: %v", err))
		return
	}

	// Phase: pull (flexible timeout default 30m)
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:        "pull",
		Percent:      20,
		ResolvedPort: resolvedPort,
		Message:      fmt.Sprintf("Mengunduh image kontainer %s...", app.Image),
	})

	pullPct := 22
	pullCtx, pullCancel := context.WithTimeout(context.Background(), pullTimeout(app.Image))
	defer pullCancel()
	if err := s.runComposeStream(pullCtx, app.ID, composePath, envPath, func(line string) {
		low := strings.ToLower(line)
		switch {
		case strings.Contains(low, "pulling"):
			if pullPct < 35 {
				pullPct += 3
			}
		case strings.Contains(low, "downloading"):
			if pullPct < 58 {
				pullPct += 2
			}
		case strings.Contains(low, "extracting"):
			if pullPct < 74 {
				pullPct += 2
			}
		case strings.Contains(low, "pull complete"), strings.Contains(low, "already exists"), strings.Contains(low, "pulled"):
			if pullPct < 78 {
				pullPct += 3
			}
		}
		s.jobs.Publish(jobID, AppJobEvent{
			Phase:        "pull",
			Percent:      pullPct,
			ResolvedPort: resolvedPort,
			Message:      fmt.Sprintf("Mengunduh image %s...", app.Name),
			Line:         line,
		})
	}, "pull"); err != nil {
		s.failInstallJob(jobID, &app, fmt.Sprintf("gagal pull image: %v", err))
		return
	}

	// Phase: up -d
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:        "up",
		Percent:      82,
		ResolvedPort: resolvedPort,
		Message:      fmt.Sprintf("Menjalankan kontainer %s...", app.Name),
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
	defer upCancel()
	if err := s.runComposeStream(upCtx, app.ID, composePath, envPath, func(line string) {
		s.jobs.Publish(jobID, AppJobEvent{
			Phase:        "up",
			Percent:      90,
			ResolvedPort: resolvedPort,
			Message:      fmt.Sprintf("Menyalakan layanan %s...", app.Name),
			Line:         line,
		})
	}, "up", "-d", "--remove-orphans"); err != nil {
		s.failInstallJob(jobID, &app, fmt.Sprintf("gagal menjalankan kontainer: %v", err))
		return
	}

	app.Installed = true
	app.Status = "running"
	app.Port = resolvedPort
	app.UpdatedAt = now()
	app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Installed and started via Docker Compose on port :%d", app.UpdatedAt, resolvedPort))
	if len(app.RecentLogs) > 30 {
		app.RecentLogs = app.RecentLogs[len(app.RecentLogs)-30:]
	}

	s.mu.Lock()
	s.state[app.ID] = app
	s.saveStateLocked()
	s.mu.Unlock()
	s.invalidateDockerStates()

	s.logFn("INFO", "app-store", fmt.Sprintf("Installed and started %s on port :%d", app.Name, resolvedPort))
	cp := app
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:        "done",
		Percent:      100,
		ResolvedPort: resolvedPort,
		Message:      fmt.Sprintf("%s berhasil dipasang dan berjalan di port :%d", app.Name, resolvedPort),
		Status:       "done",
		App:          &cp,
	})
}

func (s *Store) failInstallJob(jobID string, app *AppItem, errMsg string) {
	now := time.Now().Format("15:04:05")
	s.mu.Lock()
	app.UpdatedAt = now
	app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR install: %s", now, errMsg))
	if app.Installed {
		app.Status = "error"
		s.state[app.ID] = *app
		s.saveStateLocked()
	}
	s.mu.Unlock()
	s.invalidateDockerStates()
	s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to install %s: %s", app.Name, errMsg))
	s.jobs.Publish(jobID, AppJobEvent{
		Phase:   "error",
		Percent: 100,
		Message: errMsg,
		Error:   errMsg,
		Status:  "error",
	})
}

func (s *Store) StartUpdateJob(id string) (string, error) {
	if !s.dockerActive {
		return "", fmt.Errorf("Docker Engine / Compose unavailable")
	}
	s.mu.RLock()
	app, ok := s.findOrPromoteAppLocked(id)
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("app not found: %s", id)
	}
	if !app.Installed {
		return "", fmt.Errorf("app %s is not installed", id)
	}

	snap := s.jobs.StartJob(app.ID, "update")
	s.jobs.Publish(snap.JobID, AppJobEvent{
		Phase:        "pull",
		Percent:      15,
		ResolvedPort: app.Port,
		Message:      fmt.Sprintf("Memeriksa pembaruan image %s...", app.Name),
	})

	appCopy := *app
	envVars := ResolveSystemEnv(appCopy.ID, s.appDataDir)

	go func() {
		stackDir := filepath.Join(s.dataDir, appCopy.ID)
		envPath, err := writeStackEnvFile(stackDir, envVars)
		if err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, err.Error())
			return
		}
		composePath := filepath.Join(stackDir, "docker-compose.yml")
		if _, err := os.Stat(composePath); err != nil {
			_ = os.WriteFile(composePath, []byte(appCopy.ComposeYAML), 0o644)
		}

		pullCtx, pullCancel := context.WithTimeout(context.Background(), pullTimeout(appCopy.Image))
		defer pullCancel()
		pct := 25
		if err := s.runComposeStream(pullCtx, appCopy.ID, composePath, envPath, func(line string) {
			if pct < 75 {
				pct += 4
			}
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:        "pull",
				Percent:      pct,
				ResolvedPort: appCopy.Port,
				Message:      fmt.Sprintf("Mengunduh pembaruan %s...", appCopy.Name),
				Line:         line,
			})
		}, "pull"); err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, fmt.Sprintf("gagal pull pembaruan: %v", err))
			return
		}

		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "up",
			Percent:      82,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("Membuat ulang kontainer %s...", appCopy.Name),
		})

		upCtx, upCancel := context.WithTimeout(context.Background(), defaultUpTimeout)
		defer upCancel()
		if err := s.runComposeStream(upCtx, appCopy.ID, composePath, envPath, func(line string) {
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:        "up",
				Percent:      92,
				ResolvedPort: appCopy.Port,
				Message:      fmt.Sprintf("Menjalankan ulang %s...", appCopy.Name),
				Line:         line,
			})
		}, "up", "-d", "--remove-orphans"); err != nil {
			s.failUpdateJob(snap.JobID, &appCopy, fmt.Sprintf("gagal recreate kontainer: %v", err))
			return
		}

		now := time.Now().Format("15:04:05")
		appCopy.Status = "running"
		appCopy.UpdatedAt = now
		appCopy.RecentLogs = append(appCopy.RecentLogs, fmt.Sprintf("[%s] Updated image & recreated container", now))
		if len(appCopy.RecentLogs) > 30 {
			appCopy.RecentLogs = appCopy.RecentLogs[len(appCopy.RecentLogs)-30:]
		}
		s.mu.Lock()
		s.state[appCopy.ID] = appCopy
		s.saveStateLocked()
		s.mu.Unlock()
		s.invalidateDockerStates()
		s.logFn("INFO", "app-store", fmt.Sprintf("Updated container %s", appCopy.Name))

		cp := appCopy
		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:        "done",
			Percent:      100,
			ResolvedPort: appCopy.Port,
			Message:      fmt.Sprintf("%s berhasil diperbarui", appCopy.Name),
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

func (s *Store) Uninstall(id string, deleteData bool) (*AppItem, error) {
	if !s.dockerActive {
		return nil, fmt.Errorf("Docker Engine / Compose unavailable")
	}
	return s.uninstallInternal(id, deleteData, false)
}

func (s *Store) uninstallInternal(id string, deleteData bool, skipDocker bool) (*AppItem, error) {
	var safeDataTarget string
	if deleteData {
		target, err := SafeAppDataPath(s.appDataDir, id)
		if err != nil {
			return nil, err
		}
		safeDataTarget = target
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	app, ok := s.findOrPromoteAppLocked(id)
	if !ok {
		return nil, fmt.Errorf("app not found: %s", id)
	}
	now := time.Now().Format("15:04:05")

	stackDir := filepath.Join(s.dataDir, app.ID)
	composePath := filepath.Join(stackDir, "docker-compose.yml")
	if !skipDocker && s.dockerActive {
		if _, err := os.Stat(composePath); err != nil {
			_ = os.MkdirAll(stackDir, 0o755)
			_ = os.WriteFile(composePath, []byte(app.ComposeYAML), 0o644)
		}
		downArgs := []string{"down", "--remove-orphans"}
		if deleteData {
			downArgs = append(downArgs, "-v")
		}
		if out, err := s.runCompose(composePath, defaultLifecycleTimeout, downArgs...); err != nil {
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] WARN compose down: %v %s", now, err, out))
			s.state[app.ID] = *app
			s.saveStateLocked()
			return nil, fmt.Errorf("compose down: %w", err)
		}
	}

	if deleteData && safeDataTarget != "" {
		if err := os.RemoveAll(safeDataTarget); err != nil {
			return nil, fmt.Errorf("failed deleting AppData %s: %w", safeDataTarget, err)
		}
		_ = os.RemoveAll(stackDir)
	}

	wasCustom := app.Custom
	app.Installed = false
	app.Status = "available"
	app.UpdatedAt = now
	app.RecentLogs = []string{}

	if wasCustom || deleteData {
		delete(s.state, app.ID)
	} else if app.ComposeModified {
		s.state[app.ID] = *app
	} else {
		delete(s.state, app.ID)
	}
	s.saveStateLocked()
	s.invalidateDockerStates()

	if deleteData {
		s.logFn("WARN", "app-store", fmt.Sprintf("Uninstalled %s and purged AppData at %s", app.Name, safeDataTarget))
	} else {
		s.logFn("WARN", "app-store", fmt.Sprintf("Uninstalled %s from server (AppData preserved)", app.Name))
	}
	cp := *app
	return &cp, nil
}

func (s *Store) StartUninstallJob(req UninstallRequest) (string, error) {
	if !s.dockerActive {
		return "", fmt.Errorf("Docker Engine / Compose unavailable")
	}
	s.mu.RLock()
	app, ok := s.findOrPromoteAppLocked(req.ID)
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("app not found: %s", req.ID)
	}

	snap := s.jobs.StartJob(app.ID, "uninstall")
	s.jobs.Publish(snap.JobID, AppJobEvent{
		Phase:   "down",
		Percent: 25,
		Message: fmt.Sprintf("Menghentikan dan menghapus kontainer %s...", app.Name),
	})

	go func() {
		res, err := s.Uninstall(req.ID, req.DeleteData)
		if err != nil {
			s.jobs.Publish(snap.JobID, AppJobEvent{
				Phase:   "error",
				Percent: 100,
				Message: err.Error(),
				Error:   err.Error(),
				Status:  "error",
			})
			return
		}
		msg := fmt.Sprintf("%s berhasil di-uninstall (data AppData dipertahankan)", res.Name)
		if req.DeleteData {
			msg = fmt.Sprintf("%s dan data AppData berhasil dihapus", res.Name)
		}
		s.jobs.Publish(snap.JobID, AppJobEvent{
			Phase:   "done",
			Percent: 100,
			Message: msg,
			Status:  "done",
			App:     res,
		})
	}()

	return snap.JobID, nil
}

// ValidateCustomApp performs pure validation of ID, YAML syntax, services/image, and paths
// WITHOUT creating any directory, stack file, or SSE job on failure.
func (s *Store) ValidateCustomApp(req CustomAppRequest) (AppItem, []byte, error) {
	rawID := strings.TrimSpace(req.ID)
	if rawID != "" {
		if strings.ContainsAny(rawID, `/\`) || HasPathTraversal(rawID) {
			return AppItem{}, nil, fmt.Errorf("%w: app id contains invalid path characters", ErrInvalidCustomApp)
		}
	}

	rawYAML := strings.TrimSpace(req.ComposeYAML)
	if rawYAML == "" {
		built, err := buildCustomComposeYAML(req, s.appDataDir)
		if err != nil {
			return AppItem{}, nil, err
		}
		rawYAML = built
	}

	// Quick pre-parse of top-level name when ID wasn't passed explicitly
	fallbackID := rawID
	if fallbackID == "" {
		fallbackID = strings.TrimSpace(req.Name)
	}

	item, err := ParseManifestYAML([]byte(rawYAML), fallbackID, s.hostArch, s.appDataDir, nil)
	if err != nil {
		return AppItem{}, nil, fmt.Errorf("%w: %v", ErrInvalidCustomApp, err)
	}
	if strings.TrimSpace(item.Image) == "" {
		return AppItem{}, nil, fmt.Errorf("%w: main service missing container image", ErrInvalidCustomApp)
	}
	for _, vm := range item.VolumeMappings {
		if HasPathTraversal(vm.HostPath) {
			return AppItem{}, nil, fmt.Errorf("%w: invalid volume path traversal %q", ErrInvalidCustomApp, vm.HostPath)
		}
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		item.Name = name
	}
	if cat := strings.TrimSpace(req.Category); cat != "" {
		item.Category = cat
	}
	if tag := strings.TrimSpace(req.Tagline); tag != "" {
		item.Tagline = tag
	}
	if desc := strings.TrimSpace(req.Description); desc != "" {
		item.Description = desc
	}

	item.Custom = true
	item.TrustTier = "custom"
	item.StoreID = "custom"
	item.ComposeModified = true

	s.mu.RLock()
	for _, existing := range s.mergedAppsLocked() {
		if existing.ID == item.ID && existing.Installed {
			s.mu.RUnlock()
			return AppItem{}, nil, fmt.Errorf("%w: app id %q is already installed", ErrAlreadyInstalled, item.ID)
		}
	}
	s.mu.RUnlock()

	return item, []byte(rawYAML), nil
}

func (s *Store) DeployCustomApp(req CustomAppRequest) (string, AppItem, int, error) {
	item, rawYAML, err := s.ValidateCustomApp(req)
	if err != nil {
		return "", AppItem{}, 0, err
	}
	if !s.dockerActive {
		return "", AppItem{}, 0, fmt.Errorf("Docker Engine / Compose unavailable")
	}

	s.mu.Lock()
	s.state[item.ID] = item
	s.mu.Unlock()

	jobID, resolvedPort, err := s.StartInstallJob(InstallRequest{
		ID:               item.ID,
		ComposeYAML:      string(rawYAML),
		AutoResolvePorts: req.AutoResolvePorts,
		Env:              req.Env,
	})
	if err != nil {
		s.mu.Lock()
		delete(s.state, item.ID)
		s.mu.Unlock()
		return "", AppItem{}, 0, err
	}
	item.Port = resolvedPort
	return jobID, item, resolvedPort, nil
}

func buildCustomComposeYAML(req CustomAppRequest, appDataDir string) (string, error) {
	image := strings.TrimSpace(req.Image)
	if image == "" {
		return "", fmt.Errorf("%w: container image is required", ErrInvalidCustomApp)
	}
	id := SanitizeAppID(firstNonEmpty(req.ID, req.Name))
	if id == "" {
		return "", fmt.Errorf("%w: app id or name is required", ErrInvalidCustomApp)
	}
	for _, v := range req.Volumes {
		if HasPathTraversal(v.HostPath) {
			return "", fmt.Errorf("%w: invalid volume path traversal %q", ErrInvalidCustomApp, v.HostPath)
		}
	}

	restart := strings.TrimSpace(req.RestartPolicy)
	if restart == "" {
		restart = "unless-stopped"
	}

	svc := map[string]any{
		"image":   image,
		"restart": restart,
	}
	if nm := strings.TrimSpace(req.NetworkMode); nm != "" {
		svc["network_mode"] = nm
	}
	var ports []string
	var primaryPort int
	for _, p := range req.Ports {
		if p.HostPort <= 0 && strings.TrimSpace(p.ContainerPort) == "" {
			continue
		}
		proto := strings.ToLower(firstNonEmpty(p.Protocol, "tcp"))
		cPort := firstNonEmpty(p.ContainerPort, strconv.Itoa(p.HostPort))
		if p.HostPort > 0 {
			if primaryPort == 0 {
				primaryPort = p.HostPort
			}
			ports = append(ports, fmt.Sprintf("%d:%s/%s", p.HostPort, cPort, proto))
		} else {
			ports = append(ports, cPort)
		}
	}
	if len(ports) > 0 {
		svc["ports"] = ports
	}

	var vols []string
	for _, v := range req.Volumes {
		cPath := strings.TrimSpace(v.ContainerPath)
		if cPath == "" {
			continue
		}
		hPath := strings.TrimSpace(v.HostPath)
		if hPath == "" {
			hPath = filepath.ToSlash(filepath.Join(appDataDir, id, strings.TrimLeft(cPath, "/")))
		}
		mode := strings.ToLower(strings.TrimSpace(v.Mode))
		if mode == "ro" {
			vols = append(vols, hPath+":"+cPath+":ro")
		} else {
			vols = append(vols, hPath+":"+cPath)
		}
	}
	if len(vols) > 0 {
		svc["volumes"] = vols
	}

	if len(req.Env) > 0 {
		svc["environment"] = req.Env
	}

	ext := map[string]any{
		"main":     id,
		"title":    firstNonEmpty(req.Name, titleCaseFromID(id)),
		"category": firstNonEmpty(req.Category, "Custom"),
		"tagline":  firstNonEmpty(req.Tagline, "Aplikasi kontainer kustom"),
		"scheme":   firstNonEmpty(req.Scheme, "http"),
		"index":    firstNonEmpty(req.IndexPath, "/"),
	}
	if primaryPort > 0 {
		ext["port_map"] = strconv.Itoa(primaryPort)
	}

	doc := map[string]any{
		"name": id,
		"services": map[string]any{
			id: svc,
		},
		primaryExtKey: ext,
	}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Store) StreamLogs(ctx context.Context, id string, onLine func(string)) error {
	s.mu.RLock()
	target, ok := s.findOrPromoteAppLocked(id)
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("app not found: %s", id)
	}
	composePath := filepath.Join(s.dataDir, target.ID, "docker-compose.yml")
	envPath := filepath.Join(s.dataDir, target.ID, ".env")
	if s.dockerActive {
		if _, err := os.Stat(composePath); err == nil {
			return s.runComposeStream(ctx, target.ID, composePath, envPath, onLine, "logs", "-f", "--no-color", "--tail", "100")
		}
	}
	for _, l := range target.RecentLogs {
		if onLine != nil {
			onLine(l)
		}
	}
	return nil
}
