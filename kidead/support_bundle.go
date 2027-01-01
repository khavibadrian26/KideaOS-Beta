// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/ai"
	"kidead/internal/apps"
	"kidead/internal/auth"
	"kidead/internal/buildinfo"
	"kidead/internal/fleet"
	"kidead/internal/helperclient"
	"kidead/internal/storage"
	"kidead/internal/system"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var (
	scrubHubTokenRe      = regexp.MustCompile(`kidea_hub_[A-Za-z0-9_-]+`)
	scrubNodeTokenRe     = regexp.MustCompile(`kidea_node_[A-Za-z0-9_-]+`)
	scrubTailscaleKeyRe  = regexp.MustCompile(`tskey-[A-Za-z0-9_-]+`)
	scrubBearerRe        = regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._~+/-]+=*`)
	scrubCLITokenRe      = regexp.MustCompile(`(?i)(--token(?:=|\s+)|-Token\s+(?:\\?["'])?)([^\s"'\\]+)`)
	scrubSecretKVRe      = regexp.MustCompile(`(?i)((?:(?:\\?["'])?(?:password|passphrase|api_?key|bot_?token|bearer_?token|auth_?key|secret)(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?))([^"'\s,;}\\]+)`)
	scrubURLCredentialRe = regexp.MustCompile(`(?i)(https?://[^/\s:@]+:)([^/\s@\\"]+)(@)`)
	safeFilenameRe       = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

// ScrubDiagnosticText redacts tokens, keys, passwords, and bearer credentials from diagnostic payloads.
func ScrubDiagnosticText(s string) string {
	if s == "" {
		return s
	}
	out := scrubHubTokenRe.ReplaceAllString(s, "kidea_hub_[REDACTED]")
	out = scrubNodeTokenRe.ReplaceAllString(out, "kidea_node_[REDACTED]")
	out = scrubTailscaleKeyRe.ReplaceAllString(out, "tskey-[REDACTED]")
	out = scrubBearerRe.ReplaceAllString(out, "${1}[REDACTED]")
	out = scrubCLITokenRe.ReplaceAllString(out, "${1}[REDACTED]")
	out = scrubSecretKVRe.ReplaceAllString(out, "${1}[REDACTED]")
	out = scrubURLCredentialRe.ReplaceAllString(out, "${1}[REDACTED]${3}")
	return out
}

type supportBundleAppSummary struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Category          string `json:"category,omitempty"`
	StoreID           string `json:"storeId,omitempty"`
	Installed         bool   `json:"installed"`
	Status            string `json:"status"`
	Port              int    `json:"port,omitempty"`
	Scheme            string `json:"scheme,omitempty"`
	Image             string `json:"image,omitempty"`
	InstalledImage    string `json:"installedImage,omitempty"`
	UpdateAvailable   bool   `json:"updateAvailable,omitempty"`
	RollbackAvailable bool   `json:"rollbackAvailable,omitempty"`
	UpdatedAt         string `json:"updatedAt,omitempty"`
}

func sanitizeBundleHostname(host string) string {
	cleaned := strings.Trim(safeFilenameRe.ReplaceAllString(strings.TrimSpace(host), "-"), "-.")
	if cleaned == "" {
		return "kidea"
	}
	if len(cleaned) > 40 {
		cleaned = cleaned[:40]
	}
	return cleaned
}

func buildSupportBundleTarGz(entries map[string]any, now time.Time) ([]byte, error) {
	names := []string{
		"manifest.json",
		"system-metrics.json",
		"diagnosis.json",
		"storage-summary.json",
		"apps-summary.json",
		"fleet-summary.json",
		"recent-logs.json",
		"update-status.json",
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	for _, name := range names {
		val, ok := entries[name]
		if !ok {
			continue
		}
		raw, err := json.MarshalIndent(val, "", "  ")
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, fmt.Errorf("marshal %s: %w", name, err)
		}
		scrubbed := []byte(ScrubDiagnosticText(string(raw)) + "\n")
		hdr := &tar.Header{
			Name:    "kidea-support/" + name,
			Mode:    0o644,
			Size:    int64(len(scrubbed)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, err
		}
		if _, err := tw.Write(scrubbed); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return nil, err
		}
	}

	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func newSupportBundleHandler(
	authMgr *auth.Manager,
	collector *system.Collector,
	nasMgr *storage.Manager,
	appStore *apps.Store,
	fleetMgr *fleet.Manager,
	aiDoctor *ai.Doctor,
	helperClient helperclient.Client,
	addLog func(level, source, msg string),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "GET required")
			return
		}
		user := authMgr.CurrentUserFromRequest(r)
		if user == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if user.Role != "admin" {
			writeErr(w, http.StatusForbidden, "administrator required")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		now := time.Now().UTC()
		metrics := collector.GetMetrics()
		recentLogs := collector.GetLogs()
		allApps := appStore.List()
		runningApps := countRunning(allApps)
		fleetNodes := fleetMgr.ListNodes(metrics, runningApps)
		diagnosis := aiDoctor.Diagnose(metrics, allApps, fleetNodes, recentLogs)

		appsSummary := make([]supportBundleAppSummary, 0, len(allApps))
		for _, a := range allApps {
			if !a.Installed {
				continue
			}
			appsSummary = append(appsSummary, supportBundleAppSummary{
				ID:                a.ID,
				Name:              a.Name,
				Category:          a.Category,
				StoreID:           a.StoreID,
				Installed:         a.Installed,
				Status:            a.Status,
				Port:              a.Port,
				Scheme:            a.Scheme,
				Image:             a.Image,
				InstalledImage:    a.InstalledImage,
				UpdateAvailable:   a.UpdateAvailable,
				RollbackAvailable: a.RollbackAvailable,
				UpdatedAt:         a.UpdatedAt,
			})
		}

		hbInterval, offlineAfter := fleetMgr.Timeouts()
		fleetSummary := map[string]any{
			"summary":              fleet.SummarizeNodes(fleetNodes),
			"nodes":                fleetNodes,
			"events":               fleetMgr.ListEvents(),
			"heartbeatIntervalSec": int(hbInterval.Seconds()),
			"offlineAfterSec":      int(offlineAfter.Seconds()),
		}

		storageSummary := map[string]any{
			"rootDir":      nasMgr.RootDir(),
			"nasVolume":    nasMgr.VolumeFor("/"),
			"disks":        metrics.Disks,
			"pools":        nasMgr.GetPools(),
			"shares":       nasMgr.GetShares(),
			"smbStatus":    querySMBStatus(ctx, helperClient),
			"nfsStatus":    queryNFSStatus(ctx, helperClient),
			"capabilities": collector.Capabilities(),
		}

		updateSummary := map[string]any{
			"version":         buildinfo.Version,
			"commit":          buildinfo.Commit,
			"buildTime":       buildinfo.BuildTime,
			"helperAvailable": false,
		}
		if helperClient != nil {
			if st, err := helperClient.SystemUpdateStatus(ctx); err == nil {
				updateSummary["helperAvailable"] = true
				updateSummary["helperStatus"] = st
			} else if !errors.Is(err, helperclient.ErrUnavailable) {
				updateSummary["helperAvailable"] = true
				updateSummary["error"] = err.Error()
			}
		}

		fileList := []string{
			"kidea-support/manifest.json",
			"kidea-support/system-metrics.json",
			"kidea-support/diagnosis.json",
			"kidea-support/storage-summary.json",
			"kidea-support/apps-summary.json",
			"kidea-support/fleet-summary.json",
			"kidea-support/recent-logs.json",
			"kidea-support/update-status.json",
		}
		manifest := map[string]any{
			"generatedAt": now.Format(time.RFC3339),
			"product":     metrics.Product,
			"version":     buildinfo.Version,
			"commit":      buildinfo.Commit,
			"buildTime":   buildinfo.BuildTime,
			"hostname":    metrics.Hostname,
			"os":          runtime.GOOS,
			"arch":        runtime.GOARCH,
			"kernel":      metrics.KernelVersion,
			"scrubbed":    true,
			"files":       fileList,
		}

		archiveBytes, err := buildSupportBundleTarGz(map[string]any{
			"manifest.json":        manifest,
			"system-metrics.json":  metrics,
			"diagnosis.json":       diagnosis,
			"storage-summary.json": storageSummary,
			"apps-summary.json":    appsSummary,
			"fleet-summary.json":   fleetSummary,
			"recent-logs.json":     recentLogs,
			"update-status.json":   updateSummary,
		}, now)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal menyusun paket diagnostik: "+err.Error())
			return
		}

		if addLog != nil {
			addLog("INFO", "diagnostics", "Paket diagnostik dukungan diunduh oleh "+user.Username)
		}

		filename := fmt.Sprintf("kidea-support-%s-%s.tar.gz", sanitizeBundleHostname(metrics.Hostname), now.Format("20060102-150405"))
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archiveBytes)
	}
}
