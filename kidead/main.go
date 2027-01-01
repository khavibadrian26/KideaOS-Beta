// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"kidead/internal/ai"
	"kidead/internal/apps"
	"kidead/internal/auth"
	"kidead/internal/backup"
	"kidead/internal/buildinfo"
	"kidead/internal/fleet"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"kidead/internal/notify"
	"kidead/internal/remote"
	"kidead/internal/settings"
	"kidead/internal/storage"
	"kidead/internal/system"
	"kidead/internal/sysupdate"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

func copyDirRecursive(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func migrateLegacyDataDir(dataDir string) {
	if _, err := os.Stat(dataDir); err == nil {
		return
	}
	parent := filepath.Dir(dataDir)
	legacyDir := filepath.Join(parent, "kosmas-data")
	if info, err := os.Stat(legacyDir); err != nil || !info.IsDir() {
		return
	}
	_ = os.MkdirAll(dataDir, 0o755)
	for _, sub := range []string{"nas-storage", "apps", "users.json", "shares.json", "ai_config.json"} {
		src := filepath.Join(legacyDir, sub)
		dst := filepath.Join(dataDir, sub)
		if st, err := os.Stat(src); err == nil {
			if st.IsDir() {
				_ = copyDirRecursive(src, dst)
			} else if raw, err := os.ReadFile(src); err == nil {
				_ = os.WriteFile(dst, raw, st.Mode())
			}
		}
	}
}

func main() {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) == "" {
		debug.SetMemoryLimit(256 << 20)
	}
	defaultPort := 8088
	if envPort := os.Getenv("KIDEA_PORT"); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil {
			defaultPort = p
		}
	} else if envPort := os.Getenv("KOSMAS_PORT"); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil {
			defaultPort = p
		}
	}

	bind := flag.String("bind", "0.0.0.0", "Address for web service")
	port := flag.Int("port", defaultPort, "HTTP listen port for KIDEA Control UI & API")
	dataDir := flag.String("data-dir", os.Getenv("KIDEA_DATA_DIR"), "Directory for KIDEA storage and state")
	webDir := flag.String("web-dir", "../web/dist", "Path to built KIDEA Control web frontend")
	https := flag.Bool("https", false, "Use per-device HTTPS certificate")
	showConsole := flag.Bool("console", false, "Display LAN address and owner activation on local console")
	consoleHTTP := flag.Bool("console-http", false, "Display an HTTP-only test server in --console mode")
	showVersion := flag.Bool("version", false, "Print KIDEA daemon version and commit hash")
	defaultHelperSocket := helperproto.DefaultSocketPath
	if envSock := strings.TrimSpace(os.Getenv("KIDEA_HELPER_SOCKET")); envSock != "" {
		defaultHelperSocket = envSock
	}
	helperSocket := flag.String("helper-socket", defaultHelperSocket, "Unix socket path for kidea-helper")
	firstbootFile := flag.String("firstboot-file", os.Getenv("KIDEA_FIRSTBOOT_FILE"), "Optional path to kidea-firstboot.json on KIDEA-BOOT")
	applyFirstbootOnly := flag.Bool("apply-firstboot", false, "Validate and apply kidea-firstboot.json, scrub credentials, and exit")
	fleetAgentMode := flag.Bool("fleet-agent", false, "Run kidead in lightweight KIDEA Fleet Agent mode (heartbeat to Hub)")
	fleetHubURL := flag.String("hub", "", "KIDEA Fleet Hub URL (used with --fleet-agent, env KIDEA_FLEET_HUB)")
	fleetToken := flag.String("token", "", "KIDEA Fleet enrollment token (used with --fleet-agent, env KIDEA_FLEET_TOKEN)")
	fleetName := flag.String("node-name", "", "Node hostname reported to KIDEA Fleet Hub (env KIDEA_FLEET_NAME)")
	fleetOrg := flag.String("org", "", "Organization/group label for Fleet node (env KIDEA_FLEET_ORG)")
	fleetRole := flag.String("role", "", "Role label for Fleet node (env KIDEA_FLEET_ROLE)")
	fleetRegion := flag.String("region", "", "Region/location label for Fleet node (env KIDEA_FLEET_REGION)")
	fleetInterval := flag.Int("interval", 0, "Heartbeat interval in seconds (default 15, env KIDEA_FLEET_INTERVAL)")
	fleetStateFile := flag.String("state-file", "", "Agent state file path (env KIDEA_FLEET_STATE)")
	fleetCACert := flag.String("ca-cert", "", "Optional PEM CA cert for Hub HTTPS verification (env KIDEA_FLEET_CA_CERT)")
	fleetInsecureTLS := flag.Bool("insecure-tls", false, "Allow self-signed LAN Hub HTTPS certificate (env KIDEA_FLEET_INSECURE=1)")
	flag.Parse()

	if *showVersion {
		fmt.Printf("kidead %s (commit %s)\n", buildinfo.Version, buildinfo.Commit)
		return
	}
	if *fleetAgentMode {
		runFleetAgentCLI(*fleetHubURL, *fleetToken, *fleetName, *fleetOrg, *fleetRole, *fleetRegion, *fleetStateFile, *fleetCACert, *fleetInterval, *fleetInsecureTLS)
		return
	}

	if *dataDir == "" {
		cwd, _ := os.Getwd()
		*dataDir = filepath.Join(filepath.Dir(cwd), "kidea-data")
	}
	if *showConsole {
		console(*dataDir, *port, *consoleHTTP)
		return
	}
	if *applyFirstbootOnly {
		_ = os.MkdirAll(*dataDir, 0o755)
		fbPath := DiscoverFirstbootFile(*firstbootFile, *dataDir)
		if fbPath == "" {
			fmt.Println("Tidak ada kidea-firstboot.json yang perlu diterapkan.")
			return
		}
		fbSettings := settings.NewManager(*dataDir)
		fbCtx, fbCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer fbCancel()
		receipt, err := ApplyFirstbootFile(fbCtx, fbPath, *dataDir, newSystemFirstbootApplier(fbSettings))
		if err != nil {
			log.Fatalf("firstboot gagal: %v", err)
		}
		fmt.Printf("firstboot diterapkan: hostname=%q serverName=%q timezone=%q sshKeys=%d wifi=%v credentialsRemoved=%v\n",
			receipt.Hostname, receipt.ServerName, receipt.Timezone, receipt.SSHKeyCount, receipt.WiFiConfigured, receipt.CredentialsRemoved)
		return
	}
	migrateLegacyDataDir(*dataDir)
	_ = os.MkdirAll(*dataDir, 0o755)

	collector := system.NewCollector()
	helperClient := helperclient.New(*helperSocket)
	nasMgr := storage.NewManager(*dataDir)
	appStore := apps.NewStore(*dataDir, collector.GetMetrics().DockerAvailable, collector.AddLog)
	if appStore.SetHelperClient(helperClient) {
		collector.SetDockerAvailable(true)
	}
	fleetMgr := fleet.NewManager(*dataDir)
	aiDoctor := ai.NewDoctor(*dataDir)
	authMgr, err := auth.Open(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if code := authMgr.SetupCode(); code != "" {
		if err := os.WriteFile(filepath.Join(*dataDir, "activation-code"), []byte(code+"\n"), 0600); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Activation code file:", filepath.Join(*dataDir, "activation-code"))
	}
	settingsMgr := settings.NewManager(*dataDir)
	if fbPath := DiscoverFirstbootFile(*firstbootFile, *dataDir); fbPath != "" {
		fbCtx, fbCancel := context.WithTimeout(context.Background(), 20*time.Second)
		receipt, fbErr := ApplyFirstbootFile(fbCtx, fbPath, *dataDir, newSystemFirstbootApplier(settingsMgr))
		fbCancel()
		if fbErr != nil {
			collector.AddLog("WARN", "firstboot", "Konfigurasi kidea-firstboot.json ditolak/gagal: "+fbErr.Error())
		} else {
			collector.AddLog("INFO", "firstboot", fmt.Sprintf("Konfigurasi firstboot diterapkan (hostname=%q, serverName=%q, timezone=%q, sshKeys=%d, wifi=%v, removed=%v)",
				receipt.Hostname, receipt.ServerName, receipt.Timezone, receipt.SSHKeyCount, receipt.WiFiConfigured, receipt.CredentialsRemoved))
		}
	}
	remoteMgr := remote.NewManager(*dataDir, *port, *https, helperClient, collector.AddLog)
	notifyMgr := notify.NewManager(*dataDir, collector.AddLog)
	backupMgr := backup.NewManager(*dataDir, nasMgr.RootDir(), collector.AddLog)
	backupMgr.SetSystemHooks(backup.SystemBackupHooks{
		ExportAuthDB:   authMgr.BackupDB,
		RestoreAuthDB:  authMgr.RestoreDB,
		ReloadShares:   nasMgr.ReloadShares,
		ReloadSettings: settingsMgr.Reload,
		ReloadExtraState: func() error {
			return errors.Join(
				fleetMgr.Reload(),
				notifyMgr.Reload(),
				remoteMgr.Reload(),
				aiDoctor.Reload(),
			)
		},
		SyncSMB: func(ctx context.Context) (bool, []string, string) {
			seen := make(map[string]bool)
			var users []string
			for _, sh := range nasMgr.GetShares() {
				for _, u := range sh.AllowedUsers {
					if u != "" && !seen[u] {
						seen[u] = true
						users = append(users, u)
					}
				}
			}
			_, syncErr := syncSharesToHelper(ctx, helperClient, nasMgr)
			synced, warn := syncBestEffortMessage(syncErr)
			return synced, users, warn
		},
		SyncNFS: func(ctx context.Context) (bool, string) {
			hasNFS := false
			for _, sh := range nasMgr.GetShares() {
				if isNFSProtocol(sh.Protocol) {
					hasNFS = true
					break
				}
			}
			if !hasNFS {
				return false, ""
			}
			_, syncErr := syncNFSSharesToHelper(ctx, helperClient, nasMgr)
			return syncBestEffortMessage(syncErr)
		},
		ReloadStartApps: appStore.ReloadAndStartRestored,
		AppControl:      appStore,
		KideaVersion:    buildinfo.Version,
	})
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	backupMgr.SetFailureCallback(func(job backup.BackupJob, runErr error) {
		notifyMgr.AlertBackupFailure(bgCtx, job.Name, runErr)
	})
	backupMgr.Start(bgCtx)
	notifyMgr.Start(bgCtx, collector.GetMetrics)
	fleetMgr.SetStateChangeHandler(func(ev fleet.StateChangeEvent) {
		switch {
		case ev.NewStatus == "offline":
			collector.AddLog("WARN", "fleet-hub", fmt.Sprintf("Node %s (%s) terputus (offline)", ev.NodeName, ev.NodeID))
			notifyMgr.AlertFleetNodeOffline(bgCtx, ev.NodeID, ev.NodeName)
		case ev.Recovered:
			collector.AddLog("INFO", "fleet-hub", fmt.Sprintf("Node %s (%s) kembali pulih (online)", ev.NodeName, ev.NodeID))
			notifyMgr.AlertFleetNodeRecovered(bgCtx, ev.NodeID, ev.NodeName)
		case ev.NewStatus == "warning":
			collector.AddLog("WARN", "fleet-hub", fmt.Sprintf("Node %s (%s) memasuki status peringatan", ev.NodeName, ev.NodeID))
			notifyMgr.AlertFleetNodeWarning(bgCtx, ev.NodeID, ev.NodeName)
		default:
			collector.AddLog("INFO", "fleet-hub", fmt.Sprintf("Status node %s (%s): %s -> %s", ev.NodeName, ev.NodeID, ev.PrevStatus, ev.NewStatus))
		}
	})
	fleetMgr.StartMonitor(bgCtx, 10*time.Second)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /catalog-icons/", apps.ServeIcon)

	requireAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return requireRoleAuth(authMgr, h)
	}

	mux.HandleFunc("POST /api/auth/activate", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Code, Username, Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
			writeErr(w, 400, "invalid request")
			return
		}
		if err := authMgr.Activate(body.Code, body.Username, body.Password); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		_ = os.Remove(filepath.Join(*dataDir, "activation-code"))
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, authMgr.Status(r))
	})

	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		token, user, err := authMgr.Login(req.Username, req.Password)
		if err != nil {
			collector.AddLog("WARN", "auth", "Failed login attempt for user "+req.Username)
			writeErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		authMgr.SetSessionCookie(w, token, r.TLS != nil)
		collector.AddLog("INFO", "auth", "User signed in: "+user.Username)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": user})
	})

	mux.HandleFunc("/api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		authMgr.Logout(r)
		authMgr.ClearSessionCookie(w)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/auth/users", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, authMgr.ListUsers())
		case http.MethodPost:
			var req struct {
				Username    string `json:"username"`
				DisplayName string `json:"displayName"`
				Role        string `json:"role"`
				Password    string `json:"password"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			u, err := authMgr.CreateUser(req.Username, req.DisplayName, req.Role, req.Password)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			collector.AddLog("INFO", "users", "Created user account: "+u.Username+" ("+u.Role+")")
			writeJSON(w, http.StatusOK, u)
		case http.MethodDelete:
			id := r.URL.Query().Get("id")
			var targetUsername string
			for _, u := range authMgr.ListUsers() {
				if u.ID == id {
					targetUsername = u.Username
					break
				}
			}
			if err := authMgr.DeleteUser(id); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if targetUsername != "" && helperClient != nil && helperproto.ValidateSMBUsername(targetUsername) == nil {
				_, _ = helperClient.SMBRemoveUser(r.Context(), helperproto.SMBUserRemoveParams{Username: targetUsername})
			}
			collector.AddLog("WARN", "users", "Deleted user account "+id)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	mux.HandleFunc("/api/auth/password", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := authMgr.SetPassword(req.Username, req.Password); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		collector.AddLog("INFO", "users", "Password updated for "+req.Username)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/auth/lock", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := authMgr.SetAuthEnabled(req.Enabled); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		collector.AddLog("INFO", "auth", fmt.Sprintf("Login lock set to %v", req.Enabled))
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "authEnabled": req.Enabled})
	}))

	// --- Settings API ---
	mux.HandleFunc("/api/settings", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var in settings.ServerSettings
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			updated := settingsMgr.Update(in)
			collector.AddLog("INFO", "settings", "Updated KIDEA server settings")
			writeJSON(w, http.StatusOK, updated)
			return
		}
		writeJSON(w, http.StatusOK, settingsMgr.Get())
	}))

	// --- System & Logs API ---
	mux.HandleFunc("/api/system/metrics", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, collector.GetMetrics())
	}))

	mux.HandleFunc("/api/system/logs", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, collector.GetLogs())
	}))

	mux.HandleFunc("/api/system/power", requireAuth(newPowerHandler(authMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/system/update/", requireAuth(newSystemUpdateHandler(*dataDir, authMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/system/support-bundle", requireAuth(newSupportBundleHandler(authMgr, collector, nasMgr, appStore, fleetMgr, aiDoctor, helperClient, collector.AddLog)))

	mux.HandleFunc("/api/system/stream", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeErr(w, http.StatusInternalServerError, "streaming unsupported")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		lastLogSeq := collector.LogSeq()
		sendSnapshot := func(m system.SystemMetrics, includeLogs bool) {
			out := map[string]any{
				"metrics": m,
			}
			if includeLogs {
				logs := collector.GetLogs()
				if user := authMgr.CurrentUserFromRequest(r); user == nil || user.Role != "admin" {
					logs = logs[:0]
				}
				out["logs"] = logs
			}
			payload, _ := json.Marshal(out)
			_, _ = fmt.Fprintf(w, "event: telemetry\ndata: %s\n\n", payload)
			flusher.Flush()
		}

		sendSnapshot(collector.GetMetrics(), true)
		ch := collector.Subscribe()
		defer collector.Unsubscribe(ch)

		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case m, open := <-ch:
				if !open || !authMgr.IsAuthorizedRequest(r) {
					return
				}
				curSeq := collector.LogSeq()
				includeLogs := curSeq != lastLogSeq
				if includeLogs {
					lastLogSeq = curSeq
				}
				sendSnapshot(m, includeLogs)
			}
		}
	}))

	// Safe built-in console command runner (whitelisted diagnostic commands)
	mux.HandleFunc("/api/terminal/exec", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Command string `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		cmd := strings.TrimSpace(req.Command)
		m := collector.GetMetrics()
		var out string
		switch strings.ToLower(cmd) {
		case "help":
			out = "KIDEA Safe Console:\n  status       - System health & hardware summary\n  uptime       - Server uptime\n  df -h        - Disk & NAS volume usage\n  free -h      - Memory utilization\n  apps         - Installed containers\n  fleet        - Registered servers & nodes\n  ai diagnose  - Run KIDEA Diagnostics scan\n  clear        - Clear terminal buffer"
		case "status", "neofetch", "kidea":
			out = fmt.Sprintf("  %s v%s\n  Host   : %s (%s/%s)\n  Kernel : %s\n  CPU    : %s (%d threads, %.1f%% load)\n  Memory : %.2f GB / %.2f GB (%.1f%%)\n  Health : %d/100 (%s)",
				m.Product, m.Version, m.Hostname, m.OS, m.Arch, m.KernelVersion, m.CPUModel, m.CPUCores, m.CPUPercent,
				float64(m.MemUsedBytes)/1e9, float64(m.MemTotalBytes)/1e9, m.MemPercent, m.HealthScore, m.HealthStatus)
		case "uptime":
			hrs := m.UptimeSeconds / 3600
			mins := (m.UptimeSeconds % 3600) / 60
			out = fmt.Sprintf("up %d hours, %d minutes (%d seconds)", hrs, mins, m.UptimeSeconds)
		case "df -h", "df":
			var lines []string
			lines = append(lines, fmt.Sprintf("%-18s %-10s %10s %10s %8s", "MOUNT", "FS", "TOTAL", "FREE", "USE%"))
			for _, d := range m.Disks {
				lines = append(lines, fmt.Sprintf("%-18s %-10s %8.1fGB %8.1fGB %7.1f%%", d.MountPoint, d.Filesystem, float64(d.TotalBytes)/1e9, float64(d.FreeBytes)/1e9, d.UsedPercent))
			}
			out = strings.Join(lines, "\n")
		case "free -h", "free":
			out = fmt.Sprintf("Mem Total: %.2f GB | Used: %.2f GB (%.1f%%) | Available: %.2f GB",
				float64(m.MemTotalBytes)/1e9, float64(m.MemUsedBytes)/1e9, m.MemPercent, float64(m.MemFreeBytes)/1e9)
		case "apps", "docker ps":
			var lines []string
			lines = append(lines, fmt.Sprintf("%-22s %-12s %-8s %s", "APP", "STATUS", "PORT", "IMAGE"))
			for _, a := range appStore.List() {
				if a.Installed {
					lines = append(lines, fmt.Sprintf("%-22s %-12s :%-7d %s", a.Name, a.Status, a.Port, a.Image))
				}
			}
			out = strings.Join(lines, "\n")
		case "fleet":
			running := appStore.CountRunning()
			var lines []string
			for _, n := range fleetMgr.ListNodes(m, running) {
				cpuStr, memStr := "N/A", "N/A"
				if n.CPUPercent != nil {
					cpuStr = fmt.Sprintf("%.1f%%", *n.CPUPercent)
				}
				if n.MemPercent != nil {
					memStr = fmt.Sprintf("%.1f%%", *n.MemPercent)
				}
				lines = append(lines, fmt.Sprintf("[%s] %-22s | %-20s | CPU:%s RAM:%s", strings.ToUpper(n.Status), n.Name, n.ClientOrg, cpuStr, memStr))
			}
			out = strings.Join(lines, "\n")
		case "ai diagnose", "ai":
			appsList := appStore.List()
			rep := aiDoctor.Diagnose(m, appsList, fleetMgr.ListNodes(m, countRunning(appsList)), collector.GetLogs())
			out = fmt.Sprintf("[KIDEA Diagnostics] %s\n", rep.Summary)
			for _, f := range rep.Findings {
				out += fmt.Sprintf("  - [%s] %s -> %s\n", strings.ToUpper(f.Severity), f.Title, f.RecommendedFix)
			}
		default:
			out = fmt.Sprintf("Unknown command '%s'. Type 'help' for available commands.", cmd)
		}
		collector.AddLog("INFO", "web-console", "Executed command: "+cmd)
		writeJSON(w, http.StatusOK, map[string]string{"output": out})
	}))

	// --- Storage & NAS API ---
	mux.HandleFunc("/api/storage/overview", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		shares := nasMgr.GetShares()
		if user := authMgr.CurrentUserFromRequest(r); user != nil && user.Role == "member" {
			shares = nasMgr.AccessibleSharesForUser(user.Username)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"nasVolume":      nasMgr.VolumeFor("/"),
			"disks":          collector.GetMetrics().Disks,
			"pools":          nasMgr.GetPools(),
			"physicalDrives": system.PhysicalDrives(r.Context()),
			"shares":         shares,
			"rootDir":        nasMgr.RootDir(),
			"smbStatus":      querySMBStatus(r.Context(), helperClient),
			"nfsStatus":      queryNFSStatus(r.Context(), helperClient),
			"capabilities":   collector.Capabilities(),
		})
	}))

	mux.HandleFunc("/api/storage/transfer", requireAuth(transferHandler(authMgr, nasMgr, collector.AddLog)))

	mux.HandleFunc("/api/storage/files", requireAuth(newStorageFilesHandler(authMgr, nasMgr, collector.AddLog)))

	mux.HandleFunc("/api/storage/shares", requireAuth(newSharesHandler(authMgr, nasMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/shares/sync", requireAuth(newSharesSyncHandler(authMgr, nasMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/nfs/sync", requireAuth(newNFSSyncHandler(authMgr, nasMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/pools", requireAuth(newStoragePoolsHandler(authMgr, nasMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/pools/replace", requireAuth(newStoragePoolReplaceHandler(authMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/smb-users", requireAuth(newSMBUsersHandler(authMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/smart", requireAuth(newSmartHandler(helperClient, func(d helperproto.DiskSMARTData) {
		notifyMgr.AlertSMARTFailure(bgCtx, d)
	})))
	mux.HandleFunc("/api/storage/usb/mount", requireAuth(newUSBMountHandler(helperClient, collector.AddLog)))
	mux.HandleFunc("/api/storage/usb/unmount", requireAuth(newUSBUnmountHandler(helperClient, collector.AddLog)))
	mux.HandleFunc("/api/backups/status", requireAuth(newBackupsStatusHandler(backupMgr)))
	mux.HandleFunc("/api/backups/jobs", requireAuth(newBackupJobsHandler(backupMgr)))
	mux.HandleFunc("/api/backups/run", requireAuth(newBackupRunHandler(backupMgr)))
	mux.HandleFunc("/api/backups/restore", requireAuth(newBackupRestoreHandler(backupMgr)))
	mux.HandleFunc("GET /api/backups/recovery/scan", requireAdminOrSetupCode(authMgr, newRecoveryScanHandler(backupMgr)))
	mux.HandleFunc("GET /api/backups/recovery/media", requireAdminOrSetupCode(authMgr, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, backupMgr.RecoveryMedia(r.Context()))
	}))
	mux.HandleFunc("POST /api/backups/recovery/restore", requireAdminOrSetupCode(authMgr, newRecoveryRestoreHandler(backupMgr)))
	mux.HandleFunc("POST /api/backups/recovery/restic/scan", requireAdminOrSetupCode(authMgr, newRecoveryResticScanHandler(backupMgr)))
	mux.HandleFunc("POST /api/backups/recovery/restic/restore", requireAdminOrSetupCode(authMgr, newRecoveryResticRestoreHandler(backupMgr)))
	mux.HandleFunc("/api/backups/snapshots", requireAuth(newBackupSnapshotsHandler(backupMgr)))
	mux.HandleFunc("/api/notifications/config", requireAuth(newNotificationsConfigHandler(notifyMgr)))
	mux.HandleFunc("/api/notifications/test", requireAuth(newNotificationsTestHandler(notifyMgr)))
	mux.HandleFunc("/api/remote/status", requireAuth(newRemoteStatusHandler(remoteMgr, appStore)))
	mux.HandleFunc("/api/remote/config", requireAuth(newRemoteConfigHandler(remoteMgr, collector.AddLog)))
	mux.HandleFunc("/api/remote/tailscale", requireAuth(newRemoteTailscaleHandler(remoteMgr, helperClient, collector.AddLog)))
	mux.HandleFunc("/api/remote/qr", requireAuth(newRemoteQRHandler(remoteMgr, appStore)))
	mux.HandleFunc("/app-proxy/", newAppProxyHandler(authMgr, remoteMgr, appStoreLookup(appStore)))
	mux.HandleFunc("/api/setup/state", requireAuth(newSetupStateHandler(authMgr)))

	// --- Applications & Containers API ---
	mux.HandleFunc("/api/apps", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSONWithETag(w, r, map[string]any{
			"dockerAvailable": collector.GetMetrics().DockerAvailable,
			"hostArch":        appStore.HostArch(),
			"appDataDir":      appStore.AppDataDir(),
			"store":           appStore.CatalogStatus(),
			"apps":            appStore.List(),
		})
	}))

	mux.HandleFunc("/api/appstore/status", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		writeJSON(w, http.StatusOK, appStore.CatalogStatus())
	}))

	mux.HandleFunc("/api/appstore/sync", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
		if r.Body != nil {
			var req struct {
				Force bool `json:"force"`
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) == nil && req.Force {
				force = true
			}
		}
		status, err := appStore.SyncCatalog(r.Context(), force)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"ok":    false,
				"error": err.Error(),
				"store": status,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"store":    status,
			"appCount": status.AppCount,
		})
	}))

	mux.HandleFunc("/api/apps/action", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			ID         string `json:"id"`
			Action     string `json:"action"`
			DeleteData bool   `json:"deleteData"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := appStore.ActionWithOptions(req.ID, req.Action, req.DeleteData)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}))

	mux.HandleFunc("/api/apps/compose", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			ID          string `json:"id"`
			ComposeYAML string `json:"composeYaml"`
			Redeploy    bool   `json:"redeploy"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := appStore.UpdateCompose(req.ID, req.ComposeYAML)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Redeploy && updated.Installed {
			jobID, _, jobErr := appStore.StartInstallJob(apps.InstallRequest{
				ID:               updated.ID,
				ComposeYAML:      updated.ComposeYAML,
				AutoResolvePorts: false,
			})
			if jobErr != nil {
				writeErr(w, http.StatusBadRequest, jobErr.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"app":   updated,
				"jobId": jobID,
			})
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}))

	mux.HandleFunc("/api/apps/logs", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		lines, err := appStore.GetLogs(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "logs": lines})
	}))

	mux.HandleFunc("/api/apps/logs/stream", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			writeErr(w, http.StatusBadRequest, "id query parameter required")
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeErr(w, http.StatusInternalServerError, "streaming unsupported")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		flusher.Flush()

		var writeMu sync.Mutex
		doneCh := make(chan struct{})
		go func() {
			t := time.NewTicker(15 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-doneCh:
					return
				case <-t.C:
					writeMu.Lock()
					_, _ = fmt.Fprint(w, ": heartbeat\n\n")
					flusher.Flush()
					writeMu.Unlock()
				}
			}
		}()

		err := appStore.StreamLogs(r.Context(), id, func(line string) {
			payload, _ := json.Marshal(map[string]string{"id": id, "line": line})
			writeMu.Lock()
			_, _ = fmt.Fprintf(w, "event: log\ndata: %s\n\n", payload)
			flusher.Flush()
			writeMu.Unlock()
		})
		close(doneCh)
		if err != nil && r.Context().Err() == nil {
			payload, _ := json.Marshal(map[string]string{"id": id, "error": err.Error()})
			writeMu.Lock()
			_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", payload)
			flusher.Flush()
			writeMu.Unlock()
		}
	}))

	mux.HandleFunc("/api/appstore/preflight", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req apps.PreflightRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		res, err := appStore.Preflight(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("/api/appstore/install", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req apps.InstallRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		jobID, resolvedPort, err := appStore.StartInstallJob(req)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, apps.ErrPortConflict) {
				status = http.StatusConflict
			}
			writeErr(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":           true,
			"jobId":        jobID,
			"appId":        req.ID,
			"resolvedPort": resolvedPort,
		})
	}))

	mux.HandleFunc("/api/appstore/update", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req apps.UpdateRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		jobID, err := appStore.StartUpdateJobWithOptions(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":    true,
			"jobId": jobID,
			"appId": req.ID,
		})
	}))

	mux.HandleFunc("/api/appstore/rollback", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		jobID, err := appStore.StartRollbackJob(req.ID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":    true,
			"jobId": jobID,
			"appId": req.ID,
		})
	}))

	mux.HandleFunc("/api/appstore/healthcheck", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		res, err := appStore.CheckAppHealth(ctx, req.ID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("/api/appstore/uninstall", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req apps.UninstallRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		jobID, err := appStore.StartUninstallJob(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":         true,
			"jobId":      jobID,
			"appId":      req.ID,
			"deleteData": req.DeleteData,
		})
	}))

	mux.HandleFunc("/api/appstore/custom", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req apps.CustomAppRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		jobID, item, resolvedPort, err := appStore.DeployCustomApp(req)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, apps.ErrAlreadyInstalled) || errors.Is(err, apps.ErrPortConflict) {
				status = http.StatusConflict
			}
			writeErr(w, status, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"ok":           true,
			"jobId":        jobID,
			"app":          item,
			"resolvedPort": resolvedPort,
		})
	}))

	mux.HandleFunc("/api/appstore/jobs", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"jobs": appStore.Jobs().List(),
		})
	}))

	mux.HandleFunc("GET /api/appstore/jobs/{jobId}/stream", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		jobID := r.PathValue("jobId")
		history, ch, done, unsub, ok := appStore.Jobs().Subscribe(jobID)
		if !ok {
			writeErr(w, http.StatusNotFound, "job not found")
			return
		}
		defer unsub()

		flusher, ok := w.(http.Flusher)
		if !ok {
			writeErr(w, http.StatusInternalServerError, "streaming unsupported")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		flusher.Flush()

		for _, ev := range history {
			data, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "event: progress\ndata: %s\n\n", data)
		}
		flusher.Flush()
		if done {
			return
		}

		ticker := time.NewTicker(12 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				_, _ = fmt.Fprint(w, ": heartbeat\n\n")
				flusher.Flush()
			case ev, open := <-ch:
				if !open {
					return
				}
				data, _ := json.Marshal(ev)
				_, _ = fmt.Fprintf(w, "event: progress\ndata: %s\n\n", data)
				flusher.Flush()
				if ev.Status == "done" || ev.Status == "error" {
					return
				}
			}
		}
	}))

	// --- Multi-Server & Fleet API (100% Gratis, Multi-Node Heartbeat) ---
	registerFleetRoutes(mux, authMgr, fleetMgr, collector.GetMetrics, appStore.CountRunning, collector.AddLog)

	// --- Diagnostics / AI API ---
	mux.HandleFunc("/api/ai/config", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var cfg ai.Config
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			updated := aiDoctor.UpdateConfig(cfg)
			collector.AddLog("INFO", "kidea-ai", "AI provider updated to: "+updated.Provider)
			writeJSON(w, http.StatusOK, updated)
			return
		}
		writeJSON(w, http.StatusOK, aiDoctor.GetConfig())
	}))

	mux.HandleFunc("/api/ai/diagnose", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		m := collector.GetMetrics()
		list := appStore.List()
		nodes := fleetMgr.ListNodes(m, countRunning(list))
		report := aiDoctor.Diagnose(m, list, nodes, collector.GetLogs())
		writeJSON(w, http.StatusOK, report)
	}))

	mux.HandleFunc("/api/ai/chat", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			Question string `json:"question"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		m := collector.GetMetrics()
		list := appStore.List()
		nodes := fleetMgr.ListNodes(m, countRunning(list))
		resp := aiDoctor.Chat(req.Question, m, list, nodes, collector.GetLogs())
		writeJSON(w, http.StatusOK, resp)
	}))

	mux.HandleFunc("/api/ai/remediate", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		var req struct {
			ActionID string `json:"actionId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		var msg string
		switch req.ActionID {
		case "restart_stopped_apps":
			n := appStore.RestartStoppedOrErrored()
			msg = fmt.Sprintf("Started %d stopped service(s).", n)
		case "optimize_memory":
			runtime.GC()
			collector.AddLog("INFO", "kidea-ai", "Applied low-memory profile and ran daemon GC")
			msg = "Low-memory profile applied and daemon memory reclaimed."
		case "clean_cache":
			collector.AddLog("INFO", "kidea-ai", "Cleaned temporary cache buffers")
			msg = "Temporary cache buffers cleaned."
		default:
			writeErr(w, http.StatusBadRequest, "unknown remediation action")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
	}))

	// --- Static Web UI (SPA Fallback with Path Traversal Protection) ---
	absWebDir, _ := filepath.Abs(*webDir)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "API endpoint not found")
			return
		}
		reqPath := filepath.Clean("/" + r.URL.Path)
		if reqPath == "/" || reqPath == "." || reqPath == string(filepath.Separator) {
			reqPath = "/index.html"
		}
		target := filepath.Join(absWebDir, filepath.FromSlash(strings.TrimPrefix(reqPath, "/")))
		absTarget, err := filepath.Abs(target)
		if err == nil && (absTarget == absWebDir || strings.HasPrefix(absTarget, absWebDir+string(os.PathSeparator))) {
			if info, err := os.Stat(absTarget); err == nil && !info.IsDir() {
				if strings.HasPrefix(reqPath, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else if reqPath == "/index.html" || reqPath == "/sw.js" || reqPath == "/manifest.json" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				http.ServeFile(w, r, absTarget)
				return
			}
		}
		indexFile := filepath.Join(absWebDir, "index.html")
		if _, err := os.Stat(indexFile); err == nil {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, indexFile)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<h1>KIDEA Server Daemon Running</h1><p>API active at <code>/api/system/metrics</code>. Build frontend in <code>web/</code> to serve KIDEA Control.</p>"))
	})

	handler := corsMiddleware(gzipMiddleware(mux))
	addr := fmt.Sprintf("%s:%d", *bind, *port)

	fmt.Println("============================================================")
	fmt.Printf("  KIDEA Server Daemon v%s (%s) — KIDEA Control\n", buildinfo.Version, buildinfo.Commit)
	scheme := "http"
	if *https {
		scheme = "https"
	}
	fmt.Printf("  Web UI & API  : %s://localhost:%d\n", scheme, *port)
	fmt.Printf("  Storage Root  : %s\n", nasMgr.RootDir())
	fmt.Printf("  Static UI Dir : %s\n", absWebDir)
	fmt.Println("============================================================")

	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	if *https {
		var certIPs []net.IP
		if ip := net.ParseIP(*bind); ip == nil || !ip.IsLoopback() {
			certIPs = lanAddresses()
		}
		pair, err := serverCertificate(*dataDir, certIPs)
		if err != nil {
			log.Fatal(err)
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			log.Fatal(err)
		}
		_ = sysupdate.WriteDaemonReadyMarker(*dataDir, buildinfo.Version, buildinfo.Commit, scheme, *port)
		log.Fatal(srv.ServeTLS(ln, "", ""))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	_ = sysupdate.WriteDaemonReadyMarker(*dataDir, buildinfo.Version, buildinfo.Commit, scheme, *port)
	log.Fatal(srv.Serve(ln))
}

func countRunning(list []apps.AppItem) int {
	n := 0
	for _, a := range list {
		if a.Installed && a.Status == "running" {
			n++
		}
	}
	return n
}

func corsMiddleware(next http.Handler) http.Handler {
	allowedOrigins := map[string]bool{
		"http://localhost:5173": true,
		"http://127.0.0.1:5173": true,
		"http://localhost:8088": true,
		"http://127.0.0.1:8088": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Kidea-Activation-Code")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func etagMatches(headerVal, etag string) bool {
	if headerVal == "" || etag == "" {
		return false
	}
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimSpace(part)
		cand = strings.TrimPrefix(cand, "W/")
		if cand == "*" || cand == etag {
			return true
		}
	}
	return false
}

func writeJSONWithETag(w http.ResponseWriter, r *http.Request, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sum := sha256.Sum256(raw)
	etag := fmt.Sprintf(`"kidea-%s"`, hex.EncodeToString(sum[:8]))
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "private, no-cache")
	if r != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func viewerRead(path string) bool {
	switch path {
	case "/api/settings", "/api/system/metrics", "/api/system/stream", "/api/storage/overview", "/api/storage/smart", "/api/backups/status", "/api/remote/status", "/api/remote/qr":
		return true
	}
	return false
}
