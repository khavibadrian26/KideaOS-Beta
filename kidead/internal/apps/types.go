// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	OfficialStoreID   = "kidea-official"
	OfficialStoreName = "Kidea Official Store"
)

type PortSpec struct {
	HostPort      int    `json:"hostPort"`
	ContainerPort string `json:"containerPort"`
	Protocol      string `json:"protocol"`
	Description   string `json:"description,omitempty"`
	Raw           string `json:"raw,omitempty"`
}

type VolumeSpec struct {
	HostPath      string `json:"hostPath"`
	ContainerPath string `json:"containerPath"`
	Mode          string `json:"mode"`
	Description   string `json:"description,omitempty"`
	Raw           string `json:"raw,omitempty"`
}

type EnvVarSpec struct {
	Key          string `json:"key"`
	DefaultValue string `json:"defaultValue"`
	Description  string `json:"description,omitempty"`
}

type ImageReview struct {
	ScannedAt string `json:"scannedAt"`
	High      int    `json:"high"`
	Critical  int    `json:"critical"`
	Targets   int    `json:"targets"`
}

type AppItem struct {
	Review        *ImageReview `json:"review,omitempty"`
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Category      string       `json:"category"`
	Tagline       string       `json:"tagline"`
	Description   string       `json:"description"`
	BeginnerTip   string       `json:"beginnerTip"`
	Icon          string       `json:"icon"`
	Accent        string       `json:"accent"`
	Image         string       `json:"image"`
	Port          int          `json:"port"`
	RamEstimateMB int          `json:"ramEstimateMB"`
	Installed     bool         `json:"installed"`
	Status        string       `json:"status"` // available, running, stopped, error, unavailable, unknown
	ComposeYAML   string       `json:"composeYaml"`
	RecentLogs    []string     `json:"recentLogs"`
	UpdatedAt     string       `json:"updatedAt"`

	// Additive Kidea Official Store & Orchestrator metadata
	StoreID             string       `json:"storeId,omitempty"`
	TrustTier           string       `json:"trustTier,omitempty"` // "official" | "custom"
	CoreTier            bool         `json:"coreTier,omitempty"`
	TemplateOrigin      string       `json:"templateOrigin,omitempty"`   // "kidea-curated" | "builtin" | "custom"
	ServiceReadiness    string       `json:"serviceReadiness,omitempty"` // "verified-smoke" | "unverified"
	UserFlowStatus      string       `json:"userFlowStatus,omitempty"`   // "verified" | "pending-e2e"
	Custom              bool         `json:"custom,omitempty"`
	ComposeModified   bool         `json:"composeModified,omitempty"`
	Featured          bool         `json:"featured,omitempty"`
	Developer         string       `json:"developer,omitempty"`
	Author            string       `json:"author,omitempty"`
	IconURL           string       `json:"iconUrl,omitempty"`
	ThumbnailURL      string       `json:"thumbnailUrl,omitempty"`
	Screenshots       []string     `json:"screenshots,omitempty"`
	Scheme            string       `json:"scheme,omitempty"`
	IndexPath         string       `json:"indexPath,omitempty"`
	Architectures     []string     `json:"architectures,omitempty"`
	ArchCompatible    bool         `json:"archCompatible"`
	TipsBeforeInstall string       `json:"tipsBeforeInstall,omitempty"`
	AppDataPath       string       `json:"appDataPath,omitempty"`
	PortMappings        []PortSpec   `json:"portMappings,omitempty"`
	VolumeMappings      []VolumeSpec `json:"volumeMappings,omitempty"`
	EnvVars             []EnvVarSpec `json:"envVars,omitempty"`
	InstalledImage      string       `json:"installedImage,omitempty"`
	CandidateImage      string       `json:"candidateImage,omitempty"`
	UpdateAvailable     bool         `json:"updateAvailable,omitempty"`
	RollbackAvailable     bool         `json:"rollbackAvailable,omitempty"`
	RollbackTargetImage   string       `json:"rollbackTargetImage,omitempty"`
	RollbackCapturedAt    string       `json:"rollbackCapturedAt,omitempty"`
	RollbackAppDataBytes  int64        `json:"rollbackAppDataBytes,omitempty"`
	RollbackAppDataSHA256 string       `json:"rollbackAppDataSha256,omitempty"`
}

type HealthCheckResult struct {
	AppID      string `json:"appId"`
	Healthy    bool   `json:"healthy"`
	Protocol   string `json:"protocol"`
	Target     string `json:"target"`
	StatusCode int    `json:"statusCode,omitempty"`
	LatencyMs  int    `json:"latencyMs"`
	CheckedAt  string `json:"checkedAt"`
	Message    string `json:"message"`
}

type StoreStatus struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Configured   bool     `json:"configured"`
	RepoURL      string   `json:"repoUrl,omitempty"`
	Branch       string   `json:"branch,omitempty"`
	Mode         string   `json:"mode"` // "remote" or "bundled"
	AppCount     int      `json:"appCount"`
	Categories   []string `json:"categories"`
	HostArch     string   `json:"hostArch"`
	AppDataDir   string   `json:"appDataDir"`
	ETag         string   `json:"etag,omitempty"`
	LastSyncedAt string   `json:"lastSyncedAt,omitempty"`
	LastError    string   `json:"lastError,omitempty"`
	CacheHit     bool     `json:"cacheHit"`
}

type CachedCatalog struct {
	StoreID     string    `json:"storeId"`
	RepoURL     string    `json:"repoUrl,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	ETag        string    `json:"etag,omitempty"`
	SyncedAt    string    `json:"syncedAt,omitempty"`
	Categories  []string  `json:"categories,omitempty"`
	FeaturedIDs []string  `json:"featuredIds,omitempty"`
	Apps        []AppItem `json:"apps"`
}

type PortConflict struct {
	Port          int    `json:"port"`
	Protocol      string `json:"protocol"`
	ConflictWith  string `json:"conflictWith"`
	SuggestedPort int    `json:"suggestedPort"`
}

type PortOverride struct {
	ContainerPort string `json:"containerPort"`
	HostPort      int    `json:"hostPort"`
	Protocol      string `json:"protocol,omitempty"`
}

type VolumeOverride struct {
	ContainerPath string `json:"containerPath"`
	HostPath      string `json:"hostPath"`
	Mode          string `json:"mode,omitempty"`
}

type PreflightRequest struct {
	ID          string `json:"id"`
	ComposeYAML string `json:"composeYaml,omitempty"`
}

type PreflightResult struct {
	AppID           string            `json:"appId"`
	HostArch        string            `json:"hostArch"`
	ArchCompatible  bool              `json:"archCompatible"`
	DockerAvailable bool              `json:"dockerAvailable"`
	AppDataPath     string            `json:"appDataPath"`
	Ports           []PortSpec        `json:"ports"`
	Conflicts       []PortConflict    `json:"conflicts"`
	Volumes         []VolumeSpec      `json:"volumes"`
	DefaultEnv      map[string]string `json:"defaultEnv"`
	EnvVars         []EnvVarSpec      `json:"envVars,omitempty"`
}

type InstallRequest struct {
	ID               string            `json:"id"`
	ComposeYAML      string            `json:"composeYaml,omitempty"`
	AutoResolvePorts bool              `json:"autoResolvePorts"`
	PortOverrides    []PortOverride    `json:"portOverrides,omitempty"`
	VolumeOverrides  []VolumeOverride  `json:"volumeOverrides,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
}

type UninstallRequest struct {
	ID         string `json:"id"`
	DeleteData bool   `json:"deleteData"`
}

type UpdateRequest struct {
	ID          string `json:"id"`
	TargetImage string `json:"targetImage,omitempty"`
}

type CustomAppRequest struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Category         string            `json:"category,omitempty"`
	Tagline          string            `json:"tagline,omitempty"`
	Description      string            `json:"description,omitempty"`
	IndexPath        string            `json:"indexPath,omitempty"`
	Scheme           string            `json:"scheme,omitempty"`
	Image            string            `json:"image,omitempty"`
	RestartPolicy    string            `json:"restartPolicy,omitempty"`
	NetworkMode      string            `json:"networkMode,omitempty"`
	Ports            []PortSpec        `json:"ports,omitempty"`
	Volumes          []VolumeSpec      `json:"volumes,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	ComposeYAML      string            `json:"composeYaml,omitempty"`
	AutoResolvePorts bool              `json:"autoResolvePorts"`
}

type AppJobEvent struct {
	JobID        string   `json:"jobId"`
	AppID        string   `json:"appId"`
	Action       string   `json:"action"`
	Phase        string   `json:"phase"`
	Percent      int      `json:"percent"`
	Message      string   `json:"message"`
	Line         string   `json:"line,omitempty"`
	Status       string   `json:"status"` // "running" | "done" | "error"
	ResolvedPort int      `json:"resolvedPort,omitempty"`
	Error        string   `json:"error,omitempty"`
	App          *AppItem `json:"app,omitempty"`
	Timestamp    string   `json:"timestamp"`
}

type AppJobSnapshot struct {
	JobID        string `json:"jobId"`
	AppID        string `json:"appId"`
	Action       string `json:"action"`
	Status       string `json:"status"`
	Phase        string `json:"phase"`
	Percent      int    `json:"percent"`
	ResolvedPort int    `json:"resolvedPort,omitempty"`
	Error        string `json:"error,omitempty"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt,omitempty"`
}

func HostArch() string {
	return NormalizeArch(runtime.GOARCH)
}

func NormalizeArch(arch string) string {
	v := strings.ToLower(strings.TrimSpace(arch))
	switch v {
	case "amd64", "x86_64", "x64", "linux/amd64":
		return "amd64"
	case "arm64", "aarch64", "armv8", "armv8l", "linux/arm64", "linux/arm64/v8":
		return "arm64"
	case "arm", "armhf", "armv7", "armv7l", "linux/arm/v7":
		return "arm"
	case "386", "i386", "i686", "x86", "linux/386":
		return "386"
	case "all", "any":
		return v
	default:
		if strings.HasPrefix(v, "armv8") {
			return "arm64"
		}
		if strings.HasPrefix(v, "armv7") || strings.HasPrefix(v, "armv6") {
			return "arm"
		}
		return v
	}
}

func NormalizeArchList(archs []string) []string {
	if len(archs) == 0 {
		return []string{"amd64", "arm64"}
	}
	seen := make(map[string]bool, len(archs))
	out := make([]string, 0, len(archs))
	for _, raw := range archs {
		norm := NormalizeArch(raw)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	if len(out) == 0 {
		return []string{"amd64", "arm64"}
	}
	return out
}

func IsArchCompatible(supported []string, hostArch string) bool {
	if hostArch == "" {
		hostArch = HostArch()
	}
	host := NormalizeArch(hostArch)
	list := NormalizeArchList(supported)
	for _, item := range list {
		if item == "all" || item == "any" || item == host {
			return true
		}
	}
	return false
}

func (app AppItem) requireHostArch(hostArch string) error {
	if !IsArchCompatible(app.Architectures, hostArch) {
		return fmt.Errorf("arsitektur %s tidak didukung oleh %s", hostArch, app.ID)
	}
	return nil
}

func ResolveAppDataDir(dataDir string) string {
	if override := strings.TrimSpace(os.Getenv("KIDEA_APPDATA_DIR")); override != "" {
		return filepath.Clean(override)
	}
	if runtime.GOOS == "linux" {
		const linuxDefault = "/DATA/AppData"
		if st, err := os.Stat("/DATA"); err == nil && st.IsDir() {
			if os.MkdirAll(linuxDefault, 0o755) == nil {
				if f, err := os.CreateTemp(linuxDefault, ".kidea-probe-*"); err == nil {
					name := f.Name()
					_ = f.Close()
					_ = os.Remove(name)
					return linuxDefault
				}
			}
		}
	}
	if strings.TrimSpace(dataDir) == "" {
		return "appdata"
	}
	return filepath.Join(filepath.Clean(dataDir), "appdata")
}

func SanitizeAppID(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(v))
	prevDash := false
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == '-', r == '_', r == ' ', r == '.':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 63 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 63 {
		out = strings.TrimRight(out[:63], "-")
	}
	return out
}
