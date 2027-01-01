// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/auth"
	"kidead/internal/fleet"
	"kidead/internal/system"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func extractBearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Kidea-Fleet-Token")); tok != "" {
		return tok
	}
	return ""
}

func requestHubURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func registerFleetRoutes(
	mux *http.ServeMux,
	authMgr *auth.Manager,
	fleetMgr *fleet.Manager,
	metricsFn func() system.SystemMetrics,
	runningAppsFn func() int,
	addLog func(level, source, msg string),
) {
	requireAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return requireRoleAuth(authMgr, h)
	}

	mux.HandleFunc("/api/fleet/nodes", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			m := metricsFn()
			nodes := fleetMgr.ListNodes(m, runningAppsFn())
			hbInt, offAfter := fleetMgr.Timeouts()
			enrollCmd := ""
			var enrollCmds *fleet.EnrollCommands
			if user := authMgr.CurrentUserFromRequest(r); user != nil && user.Role == "admin" {
				cmds := fleetMgr.EnrollCommands(requestHubURL(r))
				enrollCmd = cmds.Linux
				enrollCmds = &cmds
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"nodes":                nodes,
				"summary":              fleet.SummarizeNodes(nodes),
				"events":               fleetMgr.ListEvents(),
				"enrollCommand":        enrollCmd,
				"enrollCommands":       enrollCmds,
				"heartbeatIntervalSec": int(hbInt.Seconds()),
				"offlineAfterSec":      int(offAfter.Seconds()),
			})
		case http.MethodPost:
			var req struct {
				Name      string `json:"name"`
				ClientOrg string `json:"clientOrg"`
				Role      string `json:"role"`
				IPAddress string `json:"ipAddress"`
				Region    string `json:"region"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			if strings.TrimSpace(req.Name) == "" {
				writeErr(w, http.StatusBadRequest, "nama host wajib diisi")
				return
			}
			n := fleetMgr.AddNode(req.Name, req.ClientOrg, req.Role, req.IPAddress, req.Region)
			addLog("INFO", "fleet-hub", fmt.Sprintf("Registered server node %s (%s)", n.Name, n.ClientOrg))
			writeJSON(w, http.StatusOK, n)
		case http.MethodPatch:
			var req struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				ClientOrg string `json:"clientOrg"`
				Role      string `json:"role"`
				IPAddress string `json:"ipAddress"`
				Region    string `json:"region"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid json")
				return
			}
			if strings.TrimSpace(req.ID) == "" {
				writeErr(w, http.StatusBadRequest, "id node wajib diisi")
				return
			}
			updated, err := fleetMgr.UpdateNode(req.ID, req.Name, req.ClientOrg, req.Role, req.IPAddress, req.Region)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			addLog("INFO", "fleet-hub", fmt.Sprintf("Updated fleet node %s (%s)", updated.Name, updated.ID))
			writeJSON(w, http.StatusOK, updated)
		case http.MethodDelete:
			id := r.URL.Query().Get("id")
			if err := fleetMgr.RemoveNode(id); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			addLog("WARN", "fleet-hub", "Removed fleet node "+id)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	}))

	mux.HandleFunc("/api/fleet/nodes/revoke", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			var body struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body)
			id = strings.TrimSpace(body.ID)
		}
		node, err := fleetMgr.RevokeNodeToken(id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		addLog("WARN", "fleet-hub", fmt.Sprintf("Token agen node %s (%s) dicabut oleh admin", node.Name, node.ID))
		writeJSON(w, http.StatusOK, node)
	}))

	mux.HandleFunc("/api/fleet/nodes/ping", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			var body struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body)
			id = strings.TrimSpace(body.ID)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		res, err := fleetMgr.PingNode(ctx, id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("/api/fleet/settings", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			hb, off := fleetMgr.Timeouts()
			writeJSON(w, http.StatusOK, map[string]int{
				"heartbeatIntervalSec": int(hb.Seconds()),
				"offlineAfterSec":      int(off.Seconds()),
			})
			return
		}
		if r.Method != http.MethodPost && r.Method != http.MethodPatch {
			writeErr(w, http.StatusMethodNotAllowed, "POST or PATCH required")
			return
		}
		var req struct {
			HeartbeatIntervalSec int `json:"heartbeatIntervalSec"`
			OfflineAfterSec      int `json:"offlineAfterSec"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		hb, off, err := fleetMgr.UpdateSettings(req.HeartbeatIntervalSec, req.OfflineAfterSec)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		addLog("INFO", "fleet-hub", fmt.Sprintf("Pengaturan heartbeat diperbarui (interval=%ds, offline=%ds)", hb, off))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                   true,
			"heartbeatIntervalSec": hb,
			"offlineAfterSec":      off,
		})
	}))

	mux.HandleFunc("/api/fleet/events", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"events": fleetMgr.ListEvents(),
		})
	}))

	mux.HandleFunc("/api/fleet/token/rotate", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		fleetMgr.RotateToken()
		addLog("WARN", "fleet-hub", "Token pendaftaran KIDEA Fleet Hub telah dirotasi oleh admin")
		cmds := fleetMgr.EnrollCommands(requestHubURL(r))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"enrollCommand":  cmds.Linux,
			"enrollCommands": cmds,
		})
	}))

	mux.HandleFunc("/api/fleet/agent/enroll", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		tok := extractBearerToken(r)
		var req fleet.EnrollRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "payload enroll tidak valid")
			return
		}
		resp, err := fleetMgr.EnrollAgent(tok, req, r.RemoteAddr)
		if err != nil {
			if errors.Is(err, fleet.ErrUnauthorized) {
				writeErr(w, http.StatusUnauthorized, err.Error())
				return
			}
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		addLog("INFO", "fleet-hub", fmt.Sprintf("Agen fleet %s (%s) berhasil terdaftar", resp.Name, resp.NodeID))
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("/api/fleet/agent/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		tok := extractBearerToken(r)
		var req fleet.HeartbeatRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "payload heartbeat tidak valid")
			return
		}
		resp, err := fleetMgr.RecordHeartbeat(tok, req, r.RemoteAddr)
		if err != nil {
			if errors.Is(err, fleet.ErrUnauthorized) {
				writeErr(w, http.StatusUnauthorized, err.Error())
				return
			}
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("/api/fleet/install-agent.sh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(fleet.InstallAgentScript()))
	})

	mux.HandleFunc("/api/fleet/install-agent-macos.sh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(fleet.InstallAgentMacOSScript()))
	})

	mux.HandleFunc("/api/fleet/install-agent.ps1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(fleet.InstallAgentWindowsScript()))
	})
}

func envOrFlag(flagVal, envKey, fallback string) string {
	if s := strings.TrimSpace(flagVal); s != "" {
		return s
	}
	if s := strings.TrimSpace(os.Getenv(envKey)); s != "" {
		return s
	}
	return fallback
}

func runFleetAgentCLI(hubURL, token, nodeName, clientOrg, role, region, stateFile, caCert string, intervalSec int, insecure bool) {
	hubURL = envOrFlag(hubURL, "KIDEA_FLEET_HUB", "")
	token = envOrFlag(token, "KIDEA_FLEET_TOKEN", "")
	nodeName = envOrFlag(nodeName, "KIDEA_FLEET_NAME", "")
	clientOrg = envOrFlag(clientOrg, "KIDEA_FLEET_ORG", "KIDEA Fleet")
	role = envOrFlag(role, "KIDEA_FLEET_ROLE", "Client Node")
	region = envOrFlag(region, "KIDEA_FLEET_REGION", "LAN / Remote")
	stateFile = envOrFlag(stateFile, "KIDEA_FLEET_STATE", "/var/lib/kidea/fleet-agent.json")
	caCert = envOrFlag(caCert, "KIDEA_FLEET_CA_CERT", "")
	if intervalSec <= 0 {
		if raw := strings.TrimSpace(os.Getenv("KIDEA_FLEET_INTERVAL")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				intervalSec = n
			}
		}
	}
	if intervalSec <= 0 {
		intervalSec = int(fleet.DefaultHeartbeatInterval.Seconds())
	}
	if !insecure {
		envIns := strings.TrimSpace(os.Getenv("KIDEA_FLEET_INSECURE"))
		insecure = envIns == "1" || strings.EqualFold(envIns, "true")
	}

	agent, err := fleet.NewAgent(fleet.AgentConfig{
		HubURL:      hubURL,
		EnrollToken: token,
		NodeName:    nodeName,
		ClientOrg:   clientOrg,
		Role:        role,
		Region:      region,
		Interval:    time.Duration(intervalSec) * time.Second,
		StateFile:   stateFile,
		InsecureTLS: insecure,
		CACertPath:  caCert,
		LogFn:       log.Printf,
	})
	if err != nil {
		log.Fatalf("gagal memulai KIDEA Fleet Agent: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("[fleet-agent] menghubungkan ke KIDEA Hub %s (interval=%ds)", hubURL, intervalSec)
	if err := agent.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("KIDEA Fleet Agent berhenti karena galat: %v", err)
	}
	log.Printf("[fleet-agent] dihentikan dengan aman")
}
