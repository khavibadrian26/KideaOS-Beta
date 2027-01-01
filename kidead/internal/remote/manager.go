// SPDX-License-Identifier: Apache-2.0

package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/apps"
	"kidead/internal/helper"
	"kidead/internal/helperclient"
	"kidead/internal/helperproto"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config holds persisted non-secret remote access preferences in <dataDir>/remote.json.
type Config struct {
	PublicURL       string `json:"publicUrl"`
	PreferredMethod string `json:"preferredMethod"` // auto | lan | tailscale | public
	ProxyEnabled    bool   `json:"proxyEnabled"`
}

// AccessURL represents one candidate entrypoint URL for opening KideaOS from mobile or remote clients.
type AccessURL struct {
	Label       string `json:"label"`
	URL         string `json:"url"`
	Type        string `json:"type"` // lan | mdns | tailscale | public
	Recommended bool   `json:"recommended,omitempty"`
	HTTPS       bool   `json:"https"`
	Detail      string `json:"detail,omitempty"`
}

// CloudflareStatus summarizes host / container cloudflared availability without exposing tunnel tokens.
type CloudflareStatus struct {
	ContainerInstalled  bool   `json:"containerInstalled"`
	ContainerRunning    bool   `json:"containerRunning"`
	HostBinaryInstalled bool   `json:"hostBinaryInstalled"`
	PublicURL           string `json:"publicUrl,omitempty"`
	Detail              string `json:"detail"`
}

// ProxyAppLink describes an installed running HTTP app reachable safely via /app-proxy/<id>/.
type ProxyAppLink struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Scheme    string `json:"scheme"`
	Port      int    `json:"port"`
	LocalOnly bool   `json:"localOnly"`
	IsCCTV    bool   `json:"isCctv"`
	ProxyPath string `json:"proxyPath"`
}

// StatusResponse is returned by GET /api/remote/status.
type StatusResponse struct {
	Config               Config                          `json:"config"`
	HelperAvailable      bool                            `json:"helperAvailable"`
	Hostname             string                          `json:"hostname"`
	LocalPort            int                             `json:"localPort"`
	UseHTTPS             bool                            `json:"useHttps"`
	LANURLs              []AccessURL                     `json:"lanUrls"`
	Tailscale            helperproto.TailscaleStatusData `json:"tailscale"`
	Cloudflare           CloudflareStatus                `json:"cloudflare"`
	ProxyApps            []ProxyAppLink                  `json:"proxyApps"`
	RecommendedMobileURL string                          `json:"recommendedMobileUrl"`
}

// Manager manages remote access settings, Tailscale/Cloudflared status probes, and QR URL allowlists.
type Manager struct {
	mu           sync.RWMutex
	cfg          Config
	configPath   string
	localPort    int
	useHTTPS     bool
	helperClient helperclient.Client
	logFn        func(level, source, msg string)
	lookPathFn   func(file string) (string, error)
}

func defaultConfig() Config {
	return Config{
		PreferredMethod: "auto",
		ProxyEnabled:    true,
	}
}

// NewManager loads or initializes remote.json in dataDir.
func NewManager(
	dataDir string,
	localPort int,
	useHTTPS bool,
	helperClient helperclient.Client,
	logFn func(level, source, msg string),
) *Manager {
	if logFn == nil {
		logFn = func(string, string, string) {}
	}
	if localPort <= 0 {
		localPort = 8088
	}
	m := &Manager{
		cfg:          defaultConfig(),
		configPath:   filepath.Join(dataDir, "remote.json"),
		localPort:    localPort,
		useHTTPS:     useHTTPS,
		helperClient: helperClient,
		logFn:        logFn,
		lookPathFn:   exec.LookPath,
	}
	m.load()
	return m
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.configPath)
	if err != nil {
		return
	}
	var loaded Config
	if json.Unmarshal(raw, &loaded) != nil {
		return
	}
	if valid, verr := ValidateConfig(loaded); verr == nil {
		m.cfg = valid
	}
}

// Reload re-reads remote.json from disk (e.g. after full-server restore) under the write mutex.
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := os.ReadFile(m.configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var loaded Config
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return fmt.Errorf("remote.json tidak valid: %w", err)
	}
	valid, err := ValidateConfig(loaded)
	if err != nil {
		return fmt.Errorf("konfigurasi remote.json tidak valid: %w", err)
	}
	m.cfg = valid
	return nil
}

func (m *Manager) saveLocked() error {
	raw, err := json.MarshalIndent(m.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.configPath + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.configPath)
}

// ValidateConfig checks user-provided remote preferences before saving.
func ValidateConfig(in Config) (Config, error) {
	out := in
	out.PublicURL = strings.TrimSpace(out.PublicURL)
	if out.PublicURL != "" {
		if len(out.PublicURL) > 256 {
			return Config{}, errors.New("URL publik terlalu panjang (maks. 256 karakter)")
		}
		if strings.ContainsAny(out.PublicURL, " \t\r\n") {
			return Config{}, errors.New("URL publik tidak boleh mengandung spasi")
		}
		u, err := url.Parse(out.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return Config{}, errors.New("URL publik harus memakai skema https:// atau http:// dengan host yang valid")
		}
		if u.User != nil {
			return Config{}, errors.New("URL publik tidak boleh menyertakan kredensial pengguna")
		}
		out.PublicURL = strings.TrimRight(out.PublicURL, "/")
	}

	out.PreferredMethod = strings.ToLower(strings.TrimSpace(out.PreferredMethod))
	if out.PreferredMethod == "" {
		out.PreferredMethod = "auto"
	}
	switch out.PreferredMethod {
	case "auto", "lan", "tailscale", "public":
	default:
		return Config{}, errors.New("metode utama tidak valid: pilih auto, lan, tailscale, atau public")
	}
	return out, nil
}

// GetConfig returns a copy of current remote preferences.
func (m *Manager) GetConfig() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// ProxyEnabled reports whether the authenticated /app-proxy/<id>/ reverse proxy is active.
func (m *Manager) ProxyEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.ProxyEnabled
}

// UpdateConfig validates and atomically persists new remote preferences.
func (m *Manager) UpdateConfig(in Config) (Config, error) {
	valid, err := ValidateConfig(in)
	if err != nil {
		return Config{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = valid
	if err := m.saveLocked(); err != nil {
		return Config{}, fmt.Errorf("gagal menyimpan konfigurasi akses jarak jauh: %w", err)
	}
	return m.cfg, nil
}

// Status collects live LAN URLs, Tailscale status, Cloudflare Tunnel status, and proxyable apps.
func (m *Manager) Status(ctx context.Context, lanIPs []net.IP, appList []apps.AppItem, reqHost string) StatusResponse {
	cfg := m.GetConfig()
	hostname, _ := os.Hostname()
	if strings.TrimSpace(hostname) == "" {
		hostname = "kidea-nas"
	}
	localScheme := "http"
	if m.useHTTPS {
		localScheme = "https"
	}

	lanURLs := make([]AccessURL, 0, len(lanIPs)+1)
	for i, ip := range lanIPs {
		if ip == nil {
			continue
		}
		label := fmt.Sprintf("Jaringan Lokal (LAN #%d)", i+1)
		if i == 0 {
			label = "Jaringan Lokal (LAN)"
		}
		lanURLs = append(lanURLs, AccessURL{
			Label:  label,
			URL:    fmt.Sprintf("%s://%s:%d", localScheme, ip.String(), m.localPort),
			Type:   "lan",
			HTTPS:  m.useHTTPS,
			Detail: "Tercepat untuk HP/laptop di Wi-Fi atau jaringan lokal yang sama.",
		})
	}
	lanURLs = append(lanURLs, AccessURL{
		Label:  "Nama Lokal (.local)",
		URL:    fmt.Sprintf("%s://%s.local:%d", localScheme, hostname, m.localPort),
		Type:   "mdns",
		HTTPS:  m.useHTTPS,
		Detail: "Gunakan jika router mendukung mDNS/Bonjour.",
	})

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	helperAvail := m.helperClient != nil && m.helperClient.Available(probeCtx)
	var ts helperproto.TailscaleStatusData
	if helperAvail {
		st, err := m.helperClient.TailscaleStatus(probeCtx)
		if err == nil {
			ts = st
		} else {
			ts = helper.ProbeTailscaleLocal(probeCtx)
		}
	} else {
		ts = helper.ProbeTailscaleLocal(probeCtx)
	}

	cf := m.detectCloudflare(appList, cfg.PublicURL)
	proxyApps := BuildProxyApps(appList)

	tsURL := ""
	if ts.Running {
		if ts.DNSName != "" {
			tsURL = fmt.Sprintf("%s://%s:%d", localScheme, ts.DNSName, m.localPort)
		} else if ts.SelfIP != "" {
			tsURL = fmt.Sprintf("%s://%s:%d", localScheme, ts.SelfIP, m.localPort)
		}
	}
	firstLAN := ""
	if len(lanURLs) > 0 {
		firstLAN = lanURLs[0].URL
	}

	recommended := pickRecommendedURL(cfg.PreferredMethod, cfg.PublicURL, tsURL, firstLAN, localScheme, reqHost)
	for i := range lanURLs {
		if lanURLs[i].URL == recommended {
			lanURLs[i].Recommended = true
		}
	}

	return StatusResponse{
		Config:               cfg,
		HelperAvailable:      helperAvail,
		Hostname:             hostname,
		LocalPort:            m.localPort,
		UseHTTPS:             m.useHTTPS,
		LANURLs:              lanURLs,
		Tailscale:            ts,
		Cloudflare:           cf,
		ProxyApps:            proxyApps,
		RecommendedMobileURL: recommended,
	}
}

func pickRecommendedURL(preferred, publicURL, tsURL, firstLAN, localScheme, reqHost string) string {
	switch preferred {
	case "public":
		if publicURL != "" {
			return publicURL
		}
	case "tailscale":
		if tsURL != "" {
			return tsURL
		}
	case "lan":
		if firstLAN != "" {
			return firstLAN
		}
	}
	if publicURL != "" {
		return publicURL
	}
	if tsURL != "" {
		return tsURL
	}
	if firstLAN != "" {
		return firstLAN
	}
	if strings.TrimSpace(reqHost) != "" {
		return localScheme + "://" + strings.TrimSpace(reqHost)
	}
	return fmt.Sprintf("%s://localhost:8088", localScheme)
}

func (m *Manager) detectCloudflare(appList []apps.AppItem, publicURL string) CloudflareStatus {
	var st CloudflareStatus
	st.PublicURL = publicURL
	for _, a := range appList {
		if a.ID == "cloudflared" && a.Installed {
			st.ContainerInstalled = true
			st.ContainerRunning = a.Status == "running"
			break
		}
	}
	if m.lookPathFn != nil {
		if p, err := m.lookPathFn("cloudflared"); err == nil && p != "" {
			st.HostBinaryInstalled = true
		}
	}

	active := st.ContainerRunning || st.HostBinaryInstalled
	switch {
	case publicURL != "" && active:
		st.Detail = "Cloudflare Tunnel terdeteksi aktif dan URL publik HTTPS telah disiapkan."
	case publicURL != "":
		st.Detail = "URL publik HTTPS tersimpan; pastikan Cloudflare Tunnel aktif meneruskan trafik ke KideaOS."
	case st.ContainerRunning:
		st.Detail = "Kontainer Cloudflare Tunnel berjalan. Isi URL publik HTTPS Anda di bawah agar QR otomatis memakainya."
	case st.ContainerInstalled:
		st.Detail = "Cloudflare Tunnel sudah terpasang namun belum berjalan. Aktifkan dari menu Kontainer."
	case st.HostBinaryInstalled:
		st.Detail = "Biner cloudflared tersedia di sistem host."
	default:
		st.Detail = "Belum terpasang. Pasang 'Cloudflare Tunnel' di App Store untuk domain HTTPS pribadi tanpa buka port router."
	}
	return st
}

// BuildProxyApps filters running HTTP/HTTPS installed apps safe for /app-proxy/<id>/ forwarding.
func BuildProxyApps(appList []apps.AppItem) []ProxyAppLink {
	out := make([]ProxyAppLink, 0)
	for _, a := range appList {
		if !a.Installed || a.Status != "running" || a.Port <= 0 {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(a.Scheme))
		if scheme == "tcp" {
			continue
		}
		if scheme != "https" {
			scheme = "http"
		}
		localOnly := false
		for _, pm := range a.PortMappings {
			if strings.HasPrefix(strings.TrimSpace(pm.Raw), "127.0.0.1:") {
				localOnly = true
				break
			}
		}
		suffix := NormalizeProxyIndexPath(a.IndexPath)
		out = append(out, ProxyAppLink{
			ID:        a.ID,
			Name:      a.Name,
			Category:  a.Category,
			Scheme:    scheme,
			Port:      a.Port,
			LocalOnly: localOnly,
			IsCCTV:    isCCTVApp(a),
			ProxyPath: "/app-proxy/" + a.ID + suffix,
		})
	}
	return out
}

func isCCTVApp(a apps.AppItem) bool {
	if strings.EqualFold(strings.TrimSpace(a.Category), "CCTV") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(a.ID)) {
	case "go2rtc", "frigate", "shinobi", "zoneminder", "viseron", "motioneye":
		return true
	default:
		return false
	}
}

// NormalizeProxyIndexPath ensures a leading slash for /app-proxy/<id> suffixes.
func NormalizeProxyIndexPath(indexPath string) string {
	trimmed := strings.TrimSpace(indexPath)
	if trimmed == "" || trimmed == "/" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}
	return trimmed
}

// AllowedQRURLs builds the strict allowlist of KideaOS access URLs that can be rendered as QR PNGs.
func AllowedQRURLs(st StatusResponse, reqScheme, reqHost string) map[string]bool {
	allowed := make(map[string]bool)
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" {
			allowed[u] = true
		}
	}
	localScheme := "http"
	if st.UseHTTPS {
		localScheme = "https"
	}
	for _, item := range st.LANURLs {
		add(item.URL)
	}
	if st.Tailscale.SelfIP != "" {
		add(fmt.Sprintf("%s://%s:%d", localScheme, st.Tailscale.SelfIP, st.LocalPort))
	}
	if st.Tailscale.DNSName != "" {
		add(fmt.Sprintf("%s://%s:%d", localScheme, st.Tailscale.DNSName, st.LocalPort))
	}
	add(st.Config.PublicURL)
	add(st.RecommendedMobileURL)
	if strings.TrimSpace(reqHost) != "" && !strings.ContainsAny(reqHost, " /\\@") {
		if reqScheme != "https" {
			reqScheme = "http"
		}
		add(reqScheme + "://" + strings.TrimSpace(reqHost))
	}
	return allowed
}
