// SPDX-License-Identifier: Apache-2.0

package remote

import (
	"context"
	"kidead/internal/apps"
	"net"
	"path/filepath"
	"testing"
)

func TestValidateAndPersistRemoteConfig(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, 8088, false, nil, nil)
	mgr.lookPathFn = func(string) (string, error) { return "", context.DeadlineExceeded }

	bad := []Config{
		{PublicURL: "javascript:alert(1)", PreferredMethod: "auto", ProxyEnabled: true},
		{PublicURL: "https://user:pass@nas.example.com", PreferredMethod: "auto", ProxyEnabled: true},
		{PublicURL: "https://nas.example.com/path with space", PreferredMethod: "auto", ProxyEnabled: true},
		{PublicURL: "ftp://nas.example.com", PreferredMethod: "auto", ProxyEnabled: true},
		{PublicURL: "", PreferredMethod: "wireguard", ProxyEnabled: true},
	}
	for _, tc := range bad {
		if _, err := ValidateConfig(tc); err == nil {
			t.Fatalf("expected invalid config error for %+v", tc)
		}
	}

	updated, err := mgr.UpdateConfig(Config{
		PublicURL:       "https://nas.keluarga.my.id/",
		PreferredMethod: "public",
		ProxyEnabled:    true,
	})
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if updated.PublicURL != "https://nas.keluarga.my.id" {
		t.Fatalf("expected trailing slash trimmed, got %q", updated.PublicURL)
	}

	// Reload from disk and verify persistence.
	reloaded := NewManager(dir, 8088, false, nil, nil)
	if got := reloaded.GetConfig(); got.PublicURL != "https://nas.keluarga.my.id" || got.PreferredMethod != "public" || !got.ProxyEnabled {
		t.Fatalf("unexpected reloaded config: %+v from %s", got, filepath.Join(dir, "remote.json"))
	}
}

func TestBuildProxyAppsAndQRAllowlist(t *testing.T) {
	appList := []apps.AppItem{
		{
			ID:           "go2rtc",
			Name:         "go2rtc",
			Category:     "CCTV",
			Scheme:       "http",
			Port:         1984,
			IndexPath:    "/",
			Installed:    true,
			Status:       "running",
			PortMappings: []apps.PortSpec{{Raw: "127.0.0.1:1984:1984/tcp"}},
		},
		{
			ID:        "nextcloud",
			Name:      "Nextcloud",
			Category:  "Cloud",
			Scheme:    "http",
			Port:      8081,
			IndexPath: "/apps/files",
			Installed: true,
			Status:    "running",
		},
		{
			ID:        "stopped-app",
			Name:      "Stopped",
			Scheme:    "http",
			Port:      9000,
			Installed: true,
			Status:    "stopped",
		},
		{
			ID:        "mosquitto",
			Name:      "Mosquitto",
			Scheme:    "tcp",
			Port:      1883,
			Installed: true,
			Status:    "running",
		},
		{
			ID:        "cloudflared",
			Name:      "Cloudflare Tunnel",
			Installed: true,
			Status:    "running",
		},
	}

	proxyApps := BuildProxyApps(appList)
	if len(proxyApps) != 2 {
		t.Fatalf("expected 2 proxyable HTTP running apps, got %+v", proxyApps)
	}
	if !proxyApps[0].IsCCTV || !proxyApps[0].LocalOnly || proxyApps[0].ProxyPath != "/app-proxy/go2rtc/" {
		t.Fatalf("unexpected go2rtc proxy link: %+v", proxyApps[0])
	}
	if proxyApps[1].ProxyPath != "/app-proxy/nextcloud/apps/files" {
		t.Fatalf("unexpected nextcloud proxy path: %+v", proxyApps[1])
	}

	mgr := NewManager(t.TempDir(), 8088, false, nil, nil)
	mgr.lookPathFn = func(string) (string, error) { return "", context.DeadlineExceeded }
	_, _ = mgr.UpdateConfig(Config{PublicURL: "https://nas.kidea.local", PreferredMethod: "auto", ProxyEnabled: true})

	st := mgr.Status(context.Background(), []net.IP{net.ParseIP("192.168.1.50")}, appList, "192.168.1.50:8088")
	if !st.Cloudflare.ContainerInstalled || !st.Cloudflare.ContainerRunning {
		t.Fatalf("expected cloudflared container detected, got %+v", st.Cloudflare)
	}
	if st.RecommendedMobileURL != "https://nas.kidea.local" {
		t.Fatalf("expected public URL recommended, got %q", st.RecommendedMobileURL)
	}

	allowed := AllowedQRURLs(st, "http", "192.168.1.50:8088")
	if !allowed["http://192.168.1.50:8088"] || !allowed["https://nas.kidea.local"] {
		t.Fatalf("expected server URLs in allowlist: %+v", allowed)
	}
	if allowed["https://evil.example.com"] {
		t.Fatalf("external URL must NOT appear in QR allowlist")
	}
}
