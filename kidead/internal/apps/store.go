// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"kidead/internal/helperproto"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const dockerStatesCacheTTL = 4 * time.Second

// DockerHelper delegates Docker/Compose execution to kidea-helper over Unix socket RPC.
type DockerHelper interface {
	AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error)
	AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error)
}

type Store struct {
	mu                sync.RWMutex
	state             map[string]AppItem
	dataDir           string
	appDataDir        string
	hostArch          string
	dockerActive      bool
	composeBin        []string
	helperMu          sync.RWMutex
	helper            DockerHelper
	helperDockerReady bool
	catalog           *CatalogManager
	jobs              *JobManager
	portProbe         PortProbeFunc
	healthCheck       func(ctx context.Context, app AppItem) error
	healthTimeout     time.Duration
	healthInterval    time.Duration
	logFn             func(level, source, msg string)
	dockerStatesMu    sync.Mutex
	dockerStates      map[string]string
	dockerStatesAt    time.Time
}

func detectComposeCmd() []string {
	if exec.Command("docker", "compose", "version").Run() == nil {
		return []string{"docker", "compose"}
	}
	if _, err := exec.LookPath("docker-compose"); err == nil {
		return []string{"docker-compose"}
	}
	return nil
}

func NewStore(dataDir string, dockerActive bool, logFn func(level, source, msg string)) *Store {
	if logFn == nil {
		logFn = func(string, string, string) {}
	}
	var composeBin []string
	if dockerActive {
		composeBin = detectComposeCmd()
		if len(composeBin) == 0 {
			dockerActive = false
		}
	}
	hostArch := HostArch()
	appDataDir := ResolveAppDataDir(dataDir)
	appsDir := filepath.Join(dataDir, "apps")
	_ = os.MkdirAll(appsDir, 0o755)
	_ = os.MkdirAll(appDataDir, 0o755)

	s := &Store{
		state:        make(map[string]AppItem),
		dataDir:      appsDir,
		appDataDir:   appDataDir,
		hostArch:     hostArch,
		dockerActive: dockerActive,
		composeBin:   composeBin,
		catalog:      NewCatalogManager(dataDir, appDataDir, hostArch, defaultCatalog(hostArch, appDataDir), logFn),
		jobs:           NewJobManager(),
		portProbe:      defaultHostPortProbe,
		healthCheck:    defaultAppHealthCheck,
		healthTimeout:  30 * time.Second,
		healthInterval: 500 * time.Millisecond,
		logFn:          logFn,
	}
	s.loadState()
	return s
}

func (s *Store) HostArch() string {
	return s.hostArch
}

// SetHelperClient wires kidea-helper for isolated Docker/Compose execution.
// Returns true when helper reports Docker Engine and Compose v2 are available.
func (s *Store) SetHelperClient(h DockerHelper) bool {
	s.helperMu.Lock()
	s.helper = h
	s.helperDockerReady = false
	s.helperMu.Unlock()
	if h == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := h.AppDockerStatus(ctx)
	if err != nil || !st.DockerAvailable || !st.ComposeAvailable {
		return false
	}
	s.helperMu.Lock()
	s.helperDockerReady = true
	s.helperMu.Unlock()
	s.mu.Lock()
	s.dockerActive = true
	s.mu.Unlock()
	s.invalidateDockerStates()
	s.logFn("INFO", "app-store", "Docker App Store routed through isolated kidea-helper")
	return true
}

func (s *Store) useHelperDocker() (DockerHelper, bool) {
	s.helperMu.RLock()
	h, ok := s.helper, s.helper != nil && s.helperDockerReady
	s.helperMu.RUnlock()
	return h, ok
}

func (s *Store) publishedHostPorts(ctx context.Context) map[string]string {
	if h, ok := s.useHelperDocker(); ok {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		st, err := h.AppDockerStatus(cctx)
		if err != nil {
			return map[string]string{}
		}
		return DockerPublishedHostPortsFromContainers(st.Containers)
	}
	return DockerPublishedHostPorts(ctx)
}

func parseComposeArgsToHelperParams(appID string, args []string) (helperproto.AppComposeExecParams, error) {
	if len(args) == 0 {
		return helperproto.AppComposeExecParams{}, fmt.Errorf("argumen operasi compose kosong")
	}
	p := helperproto.AppComposeExecParams{AppID: appID}
	op := strings.TrimSpace(args[0])
	switch op {
	case helperproto.ComposeOpPull, helperproto.ComposeOpStart, helperproto.ComposeOpStop, helperproto.ComposeOpRestart:
		p.Operation = op
	case helperproto.ComposeOpUp:
		p.Operation = helperproto.ComposeOpUp
		for _, a := range args[1:] {
			if a == "--remove-orphans" {
				p.RemoveOrphans = true
			}
		}
	case helperproto.ComposeOpDown:
		p.Operation = helperproto.ComposeOpDown
		for _, a := range args[1:] {
			switch a {
			case "-v", "--volumes":
				p.RemoveVolumes = true
			case "--remove-orphans":
				p.RemoveOrphans = true
			}
		}
	case helperproto.ComposeOpLogs:
		p.Operation = helperproto.ComposeOpLogs
		for i := 1; i < len(args); i++ {
			if args[i] == "--tail" && i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
					if n > helperproto.MaxComposeLogTail {
						n = helperproto.MaxComposeLogTail
					}
					p.TailLines = n
				}
				i++
			}
		}
	default:
		return helperproto.AppComposeExecParams{}, fmt.Errorf("operasi compose tidak diizinkan melalui helper: %q", op)
	}
	if err := helperproto.ValidateAppComposeExecParams(p); err != nil {
		return helperproto.AppComposeExecParams{}, err
	}
	return p, nil
}

func (s *Store) AppDataDir() string {
	return s.appDataDir
}

func (s *Store) CatalogStatus() StoreStatus {
	return s.catalog.Status()
}

func (s *Store) SyncCatalog(ctx context.Context, force bool) (StoreStatus, error) {
	return s.catalog.Sync(ctx, force)
}

func (s *Store) Jobs() *JobManager {
	return s.jobs
}

func defaultCatalog(hostArch, appDataDir string) []AppItem {
	now := time.Now().Format("15:04:05")
	items := []AppItem{
		{
			ID:                "nextcloud",
			Name:              "Nextcloud Hub",
			Category:          "Storage & Collaboration",
			Tagline:           "Self-hosted cloud storage, calendar, and team collaboration",
			Description:       "Simpan dokumen, foto, kalender, dan kolaborasi tim secara mandiri dengan enkripsi penuh.",
			BeginnerTip:       "Gunakan volume /DATA/AppData/nextcloud untuk persistensi data Nextcloud.",
			TipsBeforeInstall: "Buat akun admin saat pertama kali membuka antarmuka web Nextcloud.",
			Icon:              "cloud",
			Accent:            "#0082C9",
			Image:             "nextcloud:35.0.4-apache",
			Port:              8081,
			RamEstimateMB:     320,
			Installed:         false,
			Status:            "available",
			UpdatedAt:         now,
			StoreID:           OfficialStoreID,
			TrustTier:         "official",
			Featured:          true,
			Developer:         "Nextcloud GmbH",
			Author:            "KideaOS",
			Scheme:            "http",
			IndexPath:         "/",
			Architectures:     []string{"amd64", "arm64"},
			ComposeYAML:       "services:\n  nextcloud:\n    image: nextcloud:35.0.4-apache\n    ports:\n      - \"8081:80\"\n    volumes:\n      - /DATA/AppData/nextcloud/html:/var/www/html\n    restart: unless-stopped\n",
			RecentLogs:        []string{},
		},
		{
			ID:                "jellyfin",
			Name:              "Jellyfin Media",
			Category:          "Media & Streaming",
			Tagline:           "Open-source media server for video and audio streaming",
			Description:       "Streaming film, serial, dan musik dari storage NAS ke perangkat jaringan tanpa langganan.",
			BeginnerTip:       "Mount direktori /nas/Media secara read-only untuk keamanan pustaka media.",
			TipsBeforeInstall: "Tambahkan pustaka media dari menu Dashboard -> Libraries setelah selesai dipasang.",
			Icon:              "film",
			Accent:            "#3B82F6",
			Image:             "jellyfin/jellyfin:12.4",
			Port:              8096,
			RamEstimateMB:     280,
			Installed:         false,
			Status:            "available",
			UpdatedAt:         now,
			StoreID:           OfficialStoreID,
			TrustTier:         "official",
			Featured:          true,
			Developer:         "Jellyfin Project",
			Author:            "KideaOS",
			Scheme:            "http",
			IndexPath:         "/",
			Architectures:     []string{"amd64", "arm64"},
			ComposeYAML:       "services:\n  jellyfin:\n    image: jellyfin/jellyfin:12.4\n    ports:\n      - \"8096:8096\"\n    volumes:\n      - /DATA/AppData/jellyfin/config:/config\n      - /nas/Media:/media:ro\n    restart: unless-stopped\n",
			RecentLogs:        []string{},
		},
		{
			ID:            "nginx-proxy",
			Name:          "Nginx Proxy Manager",
			Category:      "Networking",
			Tagline:       "Reverse proxy & automated Let's Encrypt TLS termination",
			Description:   "Arahkan domain ke layanan internal server dan kelola sertifikat SSL Let's Encrypt.",
			BeginnerTip:   "Memetakan port 80 dan 443 untuk reverse proxy ke seluruh container internal.",
			Icon:          "globe",
			Accent:        "#10B981",
			Image:         "jc21/nginx-proxy-manager:2.17.1",
			Port:          81,
			RamEstimateMB: 110,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "Jamie Curnow",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  npm:\n    image: jc21/nginx-proxy-manager:2.17.1\n    ports:\n      - \"81:81\"\n      - \"80:80\"\n      - \"443:443\"\n    volumes:\n      - /DATA/AppData/nginx-proxy/data:/data\n      - /DATA/AppData/nginx-proxy/letsencrypt:/etc/letsencrypt\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:            "postgres",
			Name:          "PostgreSQL 19",
			Category:      "Databases",
			Tagline:       "Production-grade relational SQL database engine",
			Description:   "Database relasional standar industri untuk aplikasi backend, ERP, dan layanan internal.",
			BeginnerTip:   "Kata sandi awal ada di apps/postgres/.env pada direktori data server. Migrasikan database versi lama sebelum memasang versi 19.",
			Icon:          "database",
			Accent:        "#336791",
			Image:         "postgres:19.0-alpine",
			Port:          5432,
			RamEstimateMB: 160,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "PostgreSQL Global",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  postgres:\n    image: postgres:19.0-alpine\n    environment:\n      POSTGRES_PASSWORD: ${KIDEA_POSTGRES_PASSWORD:?missing Kidea password}\n    ports:\n      - \"5432:5432\"\n    volumes:\n      - /DATA/AppData/postgres/data:/var/lib/postgresql\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:                "uptime-kuma",
			Name:              "Uptime Kuma",
			Category:          "Observability",
			Tagline:           "Self-hosted endpoint, TCP, and HTTP availability monitor",
			Description:       "Pantau ketersediaan HTTP, TCP, DNS, dan sertifikat TLS layanan internal maupun publik.",
			BeginnerTip:       "Integrasikan notifikasi webhook untuk alert waktu henti secara real-time.",
			TipsBeforeInstall: "Data monitor tersimpan persisten di /DATA/AppData/uptime-kuma/data.",
			Icon:              "activity",
			Accent:            "#22C55E",
			Image:             "louislam/uptime-kuma:2.5.13",
			Port:              3001,
			RamEstimateMB:     95,
			Installed:         false,
			Status:            "available",
			UpdatedAt:         now,
			StoreID:           OfficialStoreID,
			TrustTier:         "official",
			Featured:          true,
			Developer:         "Louis Lam",
			Author:            "KideaOS",
			Scheme:            "http",
			IndexPath:         "/",
			Architectures:     []string{"amd64", "arm64"},
			ComposeYAML:       "services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:2.5.13\n    ports:\n      - \"3001:3001\"\n    volumes:\n      - /DATA/AppData/uptime-kuma/data:/app/data\n    restart: unless-stopped\n",
			RecentLogs:        []string{},
		},
		{
			ID:            "ollama",
			Name:          "Ollama Local LLM",
			Category:      "AI & Automation",
			Tagline:       "Local LLM inference runtime integrated with KIDEA Diagnostics",
			Description:   "Jalankan model AI lokal (Llama 3, Gemma, Qwen) secara privat tanpa mengirim data keluar.",
			BeginnerTip:   "Membutuhkan alokasi RAM minimal 2–4 GB untuk model ukuran kecil.",
			Icon:          "brain",
			Accent:        "#F59E0B",
			Image:         "ollama/ollama:0.40.22",
			Port:          11434,
			RamEstimateMB: 1800,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "Ollama",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  ollama:\n    image: ollama/ollama:0.40.22\n    ports:\n      - \"11434:11434\"\n    volumes:\n      - /DATA/AppData/ollama:/root/.ollama\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:            "vaultwarden",
			Name:          "Vaultwarden",
			Category:      "Security",
			Tagline:       "Lightweight Bitwarden-compatible credential vault",
			Description:   "Pengelola kredensial dan secret tim berkinerja tinggi dengan jejak memori minimal.",
			BeginnerTip:   "Sangat disarankan berjalan di balik Nginx Proxy Manager dengan HTTPS aktif.",
			Icon:          "shield",
			Accent:        "#175DDC",
			Image:         "vaultwarden/server:1.37.5",
			Port:          8222,
			RamEstimateMB: 35,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "Daniel Garcia",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  vaultwarden:\n    image: vaultwarden/server:1.37.5\n    ports:\n      - \"8222:80\"\n    volumes:\n      - /DATA/AppData/vaultwarden/data:/data\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:            "n8n",
			Name:          "n8n Automation",
			Category:      "AI & Automation",
			Tagline:       "Visual workflow automation, webhooks, and API orchestration",
			Description:   "Otomatisasi alur kerja infrastruktur, webhook alert, dan integrasi layanan eksternal.",
			BeginnerTip:   "Cocok untuk menghubungkan alert sistem ke Telegram, Slack, atau email.",
			Icon:          "workflow",
			Accent:        "#FF6D5A",
			Image:         "n8nio/n8n:3.5.8",
			Port:          5678,
			RamEstimateMB: 240,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "n8n.io",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  n8n:\n    image: n8nio/n8n:3.5.8\n    ports:\n      - \"5678:5678\"\n    volumes:\n      - /DATA/AppData/n8n:/home/node/.n8n\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:            "gitea",
			Name:          "Gitea Git Server",
			Category:      "Developer",
			Tagline:       "Lightweight private Git hosting & CI/CD runner",
			Description:   "Hosting repositori Git, code review, dan Actions CI/CD di infrastruktur internal.",
			BeginnerTip:   "Gunakan port 3000 untuk web UI dan konfigurasikan SSH key untuk tim.",
			Icon:          "git",
			Accent:        "#609926",
			Image:         "gitea/gitea:28.4.0",
			Port:          3000,
			RamEstimateMB: 140,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "Gitea",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  gitea:\n    image: gitea/gitea:28.4.0\n    ports:\n      - \"3000:3000\"\n    volumes:\n      - /DATA/AppData/gitea:/data\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
		{
			ID:            "wg-easy",
			Name:          "WireGuard VPN",
			Category:      "Networking",
			Tagline:       "Encrypted WireGuard mesh & remote management VPN",
			Description:   "Akses jaringan server dan NAS secara terenkripsi dari luar kantor.",
			BeginnerTip:   "Profil IPv4 untuk WSL2. Gunakan HTTPS untuk akses panel jarak jauh dan UDP 51820 untuk koneksi VPN.",
			Icon:          "lock",
			Accent:        "#EF4444",
			Image:         "ghcr.io/wg-easy/wg-easy:15.5.0",
			Port:          51821,
			RamEstimateMB: 45,
			Installed:     false,
			Status:        "available",
			UpdatedAt:     now,
			StoreID:       OfficialStoreID,
			TrustTier:     "official",
			Developer:     "wg-easy",
			Author:        "KideaOS",
			Scheme:        "http",
			IndexPath:     "/",
			Architectures: []string{"amd64", "arm64"},
			ComposeYAML:   "services:\n  wg-easy:\n    image: ghcr.io/wg-easy/wg-easy:15.5.0\n    ports:\n      - \"51821:51821/tcp\"\n      - \"51820:51820/udp\"\n    environment:\n      DISABLE_IPV6: \"true\"\n    cap_add:\n      - NET_ADMIN\n    sysctls:\n      net.ipv4.ip_forward: \"1\"\n      net.ipv4.conf.all.src_valid_mark: \"1\"\n    volumes:\n      - /DATA/AppData/wg-easy:/etc/wireguard\n    restart: unless-stopped\n",
			RecentLogs:    []string{},
		},
	}
	for i := range items {
		items[i].IconURL = local.Icons[items[i].ID]
		if items[i].ID == "postgres" {
			items[i].Scheme = "tcp"
		}
	}
	items = append(items, cloneApps(local.Apps)...)
	for i := range items {
		EnrichAppMetadata(&items[i], hostArch, appDataDir)
		applyVerificationMetadata(&items[i])
	}
	return items
}

func (s *Store) stateFile() string {
	return filepath.Join(s.dataDir, "apps_state.json")
}

func (s *Store) loadState() {
	data, err := os.ReadFile(s.stateFile())
	if err != nil {
		return
	}
	var saved []AppItem
	if err := json.Unmarshal(data, &saved); err == nil && len(saved) > 0 {
		for _, item := range saved {
			if item.ID == "" {
				continue
			}
			// Only keep state rows that represent installed apps, custom apps, or modified Compose files.
			// Untouched catalog rows will pick up fresh metadata from CatalogManager.
			if item.Installed || item.Custom || item.ComposeModified {
				EnrichAppMetadata(&item, s.hostArch, s.appDataDir)
				s.state[item.ID] = item
			}
		}
	}
}

func (s *Store) saveStateLocked() {
	toSave := make([]AppItem, 0, len(s.state))
	for _, item := range s.state {
		if item.Installed || item.Custom || item.ComposeModified || len(item.RecentLogs) > 0 {
			toSave = append(toSave, item)
		}
	}
	data, err := json.MarshalIndent(toSave, "", "  ")
	if err == nil {
		_ = os.WriteFile(s.stateFile(), data, 0o644)
	}
}

func (s *Store) mergedAppsLocked() []AppItem {
	catApps := s.catalog.Apps()
	seen := make(map[string]bool, len(catApps))
	out := make([]AppItem, 0, len(catApps)+len(s.state))

	for _, cat := range catApps {
		seen[cat.ID] = true
		if st, ok := s.state[cat.ID]; ok {
			merged := cat
			if st.Custom {
				merged = st
			}
			merged.Installed = st.Installed
			merged.Status = st.Status
			merged.RecentLogs = append([]string(nil), st.RecentLogs...)
			if st.UpdatedAt != "" {
				merged.UpdatedAt = st.UpdatedAt
			}
			if st.ComposeModified || st.Installed {
				if st.Image != cat.Image {
					merged.Review = nil
				}
				merged.Image = st.Image
				merged.ComposeYAML = st.ComposeYAML
				merged.ComposeModified = st.ComposeModified
				merged.PortMappings = nil
				merged.VolumeMappings = nil
				merged.EnvVars = nil
				if st.Port > 0 {
					merged.Port = st.Port
				}
				EnrichAppMetadata(&merged, s.hostArch, s.appDataDir)
			}
			if st.Installed {
				merged.InstalledImage = st.Image
				if !st.Custom && cat.Image != "" {
					merged.CandidateImage = cat.Image
					merged.UpdateAvailable = st.Image != cat.Image
				}
				if rm := s.readRollbackManifest(st.ID); rm != nil {
					merged.RollbackAvailable = true
					merged.RollbackTargetImage = rm.PreviousImage
					merged.RollbackCapturedAt = rm.CapturedAt
					merged.RollbackAppDataBytes = rm.AppDataBytes
					merged.RollbackAppDataSHA256 = rm.AppDataSHA256
				}
			}
			applyVerificationMetadata(&merged)
			out = append(out, merged)
		} else {
			applyVerificationMetadata(&cat)
			out = append(out, cat)
		}
	}

	for id, st := range s.state {
		if seen[id] {
			continue
		}
			if st.Installed || st.Custom || st.ComposeModified {
				EnrichAppMetadata(&st, s.hostArch, s.appDataDir)
				applyVerificationMetadata(&st)
				if st.Installed {
				st.InstalledImage = st.Image
				if rm := s.readRollbackManifest(st.ID); rm != nil {
					st.RollbackAvailable = true
					st.RollbackTargetImage = rm.PreviousImage
					st.RollbackCapturedAt = rm.CapturedAt
					st.RollbackAppDataBytes = rm.AppDataBytes
					st.RollbackAppDataSHA256 = rm.AppDataSHA256
				}
			}
			out = append(out, st)
		}
	}
	return out
}

func (s *Store) findOrPromoteAppLocked(id string) (*AppItem, bool) {
	if st, ok := s.state[id]; ok {
		// A catalog sync can change supported architectures after state was saved.
		if !st.Custom {
			if cat := s.catalog.lookup(id); cat != nil {
				st.Architectures = cat.Architectures
				st.ArchCompatible = cat.ArchCompatible
			}
		}
		return &st, true
	}
	cat := s.catalog.lookup(id)
	return cat, cat != nil
}

func (s *Store) invalidateDockerStates() {
	s.dockerStatesMu.Lock()
	s.dockerStates = nil
	s.dockerStatesAt = time.Time{}
	s.dockerStatesMu.Unlock()
}

func (s *Store) getDockerStates() map[string]string {
	s.dockerStatesMu.Lock()
	defer s.dockerStatesMu.Unlock()

	if s.dockerStates != nil && time.Since(s.dockerStatesAt) < dockerStatesCacheTTL {
		cp := make(map[string]string, len(s.dockerStates))
		for k, v := range s.dockerStates {
			cp[k] = v
		}
		return cp
	}

	if h, ok := s.useHelperDocker(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		st, err := h.AppDockerStatus(ctx)
		cancel()
		if err != nil || !st.DockerAvailable {
			return map[string]string{}
		}
		parsed := make(map[string]string)
		for _, c := range st.Containers {
			key := strings.TrimSpace(c.Project)
			if key == "" {
				key = strings.TrimSpace(c.Name)
			}
			if key == "" {
				continue
			}
			if c.State != "running" {
				parsed[key] = "stopped"
			} else if parsed[key] == "" {
				parsed[key] = "running"
			}
		}
		s.dockerStates = parsed
		s.dockerStatesAt = time.Now()
		cp := make(map[string]string, len(parsed))
		for k, v := range parsed {
			cp[k] = v
		}
		return cp
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	data, err := exec.CommandContext(ctx, "docker", "ps", "-a", "--format", `{{.Label "com.docker.compose.project"}} {{.State}}`).Output()
	cancel()
	if err != nil {
		return map[string]string{}
	}

	parsed := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if f[1] != "running" {
			parsed[f[0]] = "stopped"
		} else if parsed[f[0]] == "" {
			parsed[f[0]] = "running"
		}
	}
	s.dockerStates = parsed
	s.dockerStatesAt = time.Now()

	cp := make(map[string]string, len(parsed))
	for k, v := range parsed {
		cp[k] = v
	}
	return cp
}

func (s *Store) CountRunning() int {
	s.mu.RLock()
	installedIDs := make([]string, 0, len(s.state))
	for id, app := range s.state {
		if app.Installed {
			installedIDs = append(installedIDs, id)
		}
	}
	dockerActive := s.dockerActive
	s.mu.RUnlock()

	if len(installedIDs) == 0 || !dockerActive {
		return 0
	}
	states := s.getDockerStates()
	n := 0
	for _, id := range installedIDs {
		if states[id] == "running" {
			n++
		}
	}
	return n
}

func (s *Store) List() []AppItem {
	s.mu.RLock()
	out := s.mergedAppsLocked()
	s.mu.RUnlock()

	out = slices.DeleteFunc(out, func(app AppItem) bool {
		return !app.ArchCompatible && !app.Installed
	})
	var states map[string]string
	for i, app := range out {
		if !app.Installed {
			continue
		}
		if !s.dockerActive {
			out[i].Status = "unavailable"
			continue
		}
		if states == nil {
			states = s.getDockerStates()
		}
		out[i].Status = states[app.ID]
		if out[i].Status == "" {
			out[i].Status = "unknown"
		}
	}
	return out
}

func (s *Store) runCompose(composePath string, timeout time.Duration, args ...string) (string, error) {
	stackDir := filepath.Dir(composePath)
	projectName := filepath.Base(stackDir)

	if h, ok := s.useHelperDocker(); ok {
		params, err := parseComposeArgsToHelperParams(projectName, args)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		res, err := h.AppComposeExec(ctx, params)
		out := strings.TrimSpace(res.Output)
		if err != nil {
			return out, err
		}
		if res.ExitCode != 0 {
			return out, fmt.Errorf("compose %s gagal (exit %d): %s", params.Operation, res.ExitCode, out)
		}
		return out, nil
	}

	if len(s.composeBin) == 0 {
		return "", fmt.Errorf("docker compose binary not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	envPath := filepath.Join(stackDir, ".env")

	fullArgs := append([]string{}, s.composeBin[1:]...)
	if projectName != "" && projectName != "." {
		fullArgs = append(fullArgs, "--project-name", projectName)
	}
	if _, err := os.Stat(envPath); err == nil {
		fullArgs = append(fullArgs, "--env-file", envPath)
	}
	fullArgs = append(fullArgs, "-f", composePath)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, s.composeBin[0], fullArgs...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (s *Store) UpdateCompose(id, yamlStr string) (*AppItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	app, ok := s.findOrPromoteAppLocked(id)
	if !ok {
		return nil, fmt.Errorf("app not found: %s", id)
	}
	app.ComposeYAML = yamlStr
	app.ComposeModified = true
	app.UpdatedAt = time.Now().Format("15:04:05")
	if parsed, err := ParseManifestYAML([]byte(yamlStr), app.ID, s.hostArch, s.appDataDir, nil); err == nil {
		if parsed.Port > 0 {
			app.Port = parsed.Port
		}
		if parsed.Image != "" {
			app.Image = parsed.Image
		}
		app.PortMappings = parsed.PortMappings
		app.VolumeMappings = parsed.VolumeMappings
		app.EnvVars = parsed.EnvVars
	}
	EnrichAppMetadata(app, s.hostArch, s.appDataDir)
	s.state[app.ID] = *app

	appDir := filepath.Join(s.dataDir, app.ID)
	_ = os.MkdirAll(appDir, 0o755)
	_ = os.WriteFile(filepath.Join(appDir, "docker-compose.yml"), []byte(yamlStr), 0o644)
	s.saveStateLocked()
	s.logFn("INFO", "app-store", fmt.Sprintf("Updated docker-compose.yml for %s", app.Name))
	cp := *app
	return &cp, nil
}

func (s *Store) GetLogs(id string) ([]string, error) {
	s.mu.RLock()
	target, ok := s.findOrPromoteAppLocked(id)
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("app not found: %s", id)
	}
	composePath := filepath.Join(s.dataDir, target.ID, "docker-compose.yml")
	if s.dockerActive {
		if _, err := os.Stat(composePath); err == nil {
			if out, err := s.runCompose(composePath, 10*time.Second, "logs", "--no-color", "--tail", "50"); err == nil && out != "" {
				return strings.Split(out, "\n"), nil
			}
		}
	}
	return target.RecentLogs, nil
}

func (s *Store) Action(id, action string) (*AppItem, error) {
	return s.ActionWithOptions(id, action, false)
}

func (s *Store) ActionWithOptions(id, action string, deleteData bool) (*AppItem, error) {
	if !s.dockerActive {
		return nil, fmt.Errorf("Docker Engine / Compose unavailable")
	}
	if action == "uninstall" {
		return s.Uninstall(id, deleteData)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	app, ok := s.findOrPromoteAppLocked(id)
	if !ok {
		return nil, fmt.Errorf("app not found: %s", id)
	}
	if action == "install" || action == "update" || (!app.Installed && (action == "start" || action == "restart")) {
		if err := app.requireHostArch(s.hostArch); err != nil {
			return nil, err
		}
	}
	now := time.Now().Format("15:04:05")

	appDir := filepath.Join(s.dataDir, app.ID)
	_ = os.MkdirAll(appDir, 0o755)
	composePath := filepath.Join(appDir, "docker-compose.yml")
	_ = os.WriteFile(composePath, []byte(app.ComposeYAML), 0o644)

	switch action {
	case "install":
		app.Installed = true
		app.UpdatedAt = now
		envPath, _ := writeStackEnvFile(appDir, ResolveSystemEnv(app.ID, s.appDataDir))
		pullCtx, pullCancel := context.WithTimeout(context.Background(), pullTimeout(app.Image))
		_ = s.runComposeStream(pullCtx, app.ID, composePath, envPath, nil, "pull")
		pullCancel()
		out, err := s.runCompose(composePath, defaultUpTimeout, "up", "-d", "--remove-orphans")
		if err != nil {
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR compose up: %v %s", now, err, out))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to install %s: %v", app.Name, err))
		} else {
			app.Status = "running"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Container started via Docker Compose", now))
			s.logFn("INFO", "app-store", fmt.Sprintf("Installed and started %s on port :%d", app.Name, app.Port))
		}

	case "update":
		app.UpdatedAt = now
		envPath, _ := writeStackEnvFile(appDir, ResolveSystemEnv(app.ID, s.appDataDir))
		pullCtx, pullCancel := context.WithTimeout(context.Background(), pullTimeout(app.Image))
		if err := s.runComposeStream(pullCtx, app.ID, composePath, envPath, nil, "pull"); err != nil {
			pullCancel()
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR pull: %v", now, err))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to pull update for %s: %v", app.Name, err))
			break
		}
		pullCancel()
		out, err := s.runCompose(composePath, defaultUpTimeout, "up", "-d", "--remove-orphans")
		if err != nil {
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR update up: %v %s", now, err, out))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to update %s: %v", app.Name, err))
		} else {
			app.Status = "running"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Updated image & recreated container", now))
			s.logFn("INFO", "app-store", fmt.Sprintf("Updated container %s", app.Name))
		}

	case "start":
		app.UpdatedAt = now
		out, err := s.runCompose(composePath, defaultUpTimeout, "up", "-d")
		if err != nil {
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR start: %v %s", now, err, out))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to start %s: %v", app.Name, err))
		} else {
			app.Status = "running"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Container started and listening on :%d", now, app.Port))
			s.logFn("INFO", "app-store", fmt.Sprintf("Started container %s", app.Name))
		}

	case "stop":
		app.UpdatedAt = now
		out, err := s.runCompose(composePath, defaultLifecycleTimeout, "stop")
		if err != nil {
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR stop: %v %s", now, err, out))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to stop %s: %v", app.Name, err))
		} else {
			app.Status = "stopped"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Container stopped gracefully", now))
			s.logFn("INFO", "app-store", fmt.Sprintf("Stopped container %s", app.Name))
		}

	case "restart":
		app.UpdatedAt = now
		out, err := s.runCompose(composePath, defaultLifecycleTimeout, "restart")
		if err != nil {
			app.Status = "error"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] ERROR restart: %v %s", now, err, out))
			s.logFn("ERROR", "app-store", fmt.Sprintf("Failed to restart %s: %v", app.Name, err))
		} else {
			app.Status = "running"
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Container restarted cleanly", now))
			s.logFn("INFO", "app-store", fmt.Sprintf("Restarted container %s", app.Name))
		}

	default:
		return nil, fmt.Errorf("unknown action: %s", action)
	}

	if len(app.RecentLogs) > 30 {
		app.RecentLogs = app.RecentLogs[len(app.RecentLogs)-30:]
	}
	if !app.Installed && !app.Custom && !app.ComposeModified {
		delete(s.state, app.ID)
	} else {
		s.state[app.ID] = *app
	}
	s.saveStateLocked()
	s.invalidateDockerStates()
	cp := *app
	return &cp, nil
}

// PauseForBackup stops a running installed app before archiving its AppData directory.
func (s *Store) PauseForBackup(ctx context.Context, appID string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	cleanID := SanitizeAppID(appID)
	if cleanID == "" || cleanID != appID {
		return false, fmt.Errorf("invalid app id for backup: %q", appID)
	}
	s.mu.RLock()
	app, ok := s.state[cleanID]
	dockerActive := s.dockerActive
	s.mu.RUnlock()
	if !ok || !app.Installed {
		return false, fmt.Errorf("aplikasi tidak ditemukan atau belum terpasang: %s", cleanID)
	}
	if !dockerActive || app.Status != "running" {
		return false, nil
	}
	res, err := s.Action(cleanID, "stop")
	if err != nil {
		return false, err
	}
	if res != nil && res.Status == "error" {
		return false, fmt.Errorf("gagal menghentikan aplikasi %s sebelum backup", cleanID)
	}
	return true, nil
}

// ResumeAfterBackup restarts an app previously paused for a consistent backup.
func (s *Store) ResumeAfterBackup(ctx context.Context, appID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleanID := SanitizeAppID(appID)
	if cleanID == "" || cleanID != appID {
		return fmt.Errorf("invalid app id for resume: %q", appID)
	}
	s.mu.RLock()
	dockerActive := s.dockerActive
	s.mu.RUnlock()
	if !dockerActive {
		return nil
	}
	res, err := s.Action(cleanID, "start")
	if err != nil {
		return err
	}
	if res != nil && res.Status == "error" {
		return fmt.Errorf("gagal menjalankan kembali aplikasi %s setelah backup", cleanID)
	}
	return nil
}

// ReloadAndStartRestored reloads apps_state.json after a backup restore and starts restored apps if Docker is active.
func (s *Store) ReloadAndStartRestored(ctx context.Context, appIDs []string) ([]string, string) {
	s.mu.Lock()
	s.state = make(map[string]AppItem)
	s.loadState()
	dockerActive := s.dockerActive
	s.invalidateDockerStates()
	s.mu.Unlock()

	if !dockerActive {
		return nil, "Docker tidak aktif; konfigurasi dan AppData dipulihkan tanpa menyalakan kontainer."
	}
	var started []string
	var warnings []string
	for _, rawID := range appIDs {
		if ctx.Err() != nil {
			warnings = append(warnings, "Pemulihan dibatalkan sebelum semua aplikasi dijalankan.")
			break
		}
		cleanID := SanitizeAppID(rawID)
		if cleanID == "" || cleanID != rawID {
			continue
		}
		res, err := s.Action(cleanID, "start")
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Aplikasi %s belum berjalan: %v", cleanID, err))
			continue
		}
		if res != nil && res.Status == "error" {
			warnings = append(warnings, fmt.Sprintf("Aplikasi %s gagal dimulai ulang setelah pemulihan.", cleanID))
			continue
		}
		started = append(started, cleanID)
	}
	return started, strings.Join(warnings, " ")
}

func (s *Store) RestartStoppedOrErrored() int {
	if !s.dockerActive {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	now := time.Now().Format("15:04:05")
	for id, app := range s.state {
		if app.Installed && app.Status != "running" {
			composePath := filepath.Join(s.dataDir, app.ID, "docker-compose.yml")
			if _, err := os.Stat(composePath); err != nil {
				continue
			}
			if out, err := s.runCompose(composePath, 20*time.Second, "up", "-d"); err != nil {
				app.Status = "error"
				app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Auto-recovery failed: %v %s", now, err, out))
				s.state[id] = app
				continue
			}
			app.Status = "running"
			app.UpdatedAt = now
			app.RecentLogs = append(app.RecentLogs, fmt.Sprintf("[%s] Auto-recovered by KIDEA Diagnostics", now))
			s.state[id] = app
			count++
		}
	}
	if count > 0 {
		s.saveStateLocked()
		s.invalidateDockerStates()
		s.logFn("INFO", "kidea-ai", fmt.Sprintf("Diagnostics recovered %d stopped/failed service(s)", count))
	}
	return count
}
