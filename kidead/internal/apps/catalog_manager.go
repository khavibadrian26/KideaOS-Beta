// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxArchiveBytes = 64 << 20 // 64 MiB hard cap on downloaded catalog ZIP
	defaultCacheTTL = 6 * time.Hour
)

type catalogConfig struct {
	DataDir    string
	AppDataDir string
	HostArch   string
	RepoURL    string
	Branch     string
	CacheTTL   time.Duration
	HTTPClient *http.Client
	AutoSync   bool
	Bundled    []AppItem
	LogFn      func(level, source, msg string)
}

type CatalogManager struct {
	mu           sync.RWMutex
	syncMu       sync.Mutex
	dataDir      string
	appDataDir   string
	hostArch     string
	repoURL      string
	branch       string
	cacheTTL     time.Duration
	cachePath    string
	httpClient   *http.Client
	logFn        func(level, source, msg string)
	apps         []AppItem
	bundled      []AppItem
	categories   []string
	etag         string
	lastSyncedAt time.Time
	lastError    string
	mode         string // "remote" or "bundled"
	cacheHit     bool
}

func NewCatalogManager(dataDir, appDataDir, hostArch string, bundled []AppItem, logFn func(level, source, msg string)) *CatalogManager {
	ttl := defaultCacheTTL
	if rawTTL := strings.TrimSpace(os.Getenv("KIDEA_STORE_CACHE_TTL")); rawTTL != "" {
		if parsed, err := time.ParseDuration(rawTTL); err == nil && parsed > 0 {
			ttl = parsed
		}
	}
	return newCatalogManagerWithConfig(catalogConfig{
		DataDir:    dataDir,
		AppDataDir: appDataDir,
		HostArch:   hostArch,
		RepoURL:    strings.TrimSpace(os.Getenv("KIDEA_STORE_REPO_URL")),
		Branch:     strings.TrimSpace(os.Getenv("KIDEA_STORE_BRANCH")),
		CacheTTL:   ttl,
		AutoSync:   true,
		Bundled:    bundled,
		LogFn:      logFn,
	})
}

func newCatalogManagerWithConfig(cfg catalogConfig) *CatalogManager {
	if cfg.HostArch == "" {
		cfg.HostArch = HostArch()
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = defaultCacheTTL
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 45 * time.Second}
	}
	if cfg.LogFn == nil {
		cfg.LogFn = func(string, string, string) {}
	}

	repoURL := strings.TrimSpace(cfg.RepoURL)
	branch := strings.TrimSpace(cfg.Branch)
	_, _, parsedBranch, _ := parseRepoTarget(repoURL, branch)
	if branch == "" {
		branch = parsedBranch
	}

	bundledCopy := cloneApps(cfg.Bundled)
	for i := range bundledCopy {
		if bundledCopy[i].AppDataPath == "" {
			EnrichAppMetadata(&bundledCopy[i], cfg.HostArch, cfg.AppDataDir)
		}
		bundledCopy[i].ArchCompatible = IsArchCompatible(bundledCopy[i].Architectures, cfg.HostArch)
	}

	cachePath := filepath.Join(cfg.DataDir, "apps", "catalog_cache", OfficialStoreID+".json")
	cm := &CatalogManager{
		dataDir:    cfg.DataDir,
		appDataDir: cfg.AppDataDir,
		hostArch:   cfg.HostArch,
		repoURL:    repoURL,
		branch:     branch,
		cacheTTL:   cfg.CacheTTL,
		cachePath:  cachePath,
		httpClient: cfg.HTTPClient,
		logFn:      cfg.LogFn,
		bundled:    bundledCopy,
		apps:       cloneApps(bundledCopy),
		categories: collectCategories(bundledCopy),
		mode:       "bundled",
	}

	needsSync := repoURL != ""
	if cached, ok := cm.loadCache(); ok && len(cached.Apps) > 0 {
		// A previous cache must never shadow a newly bundled catalog.
		if repoURL != "" && strings.EqualFold(strings.TrimSuffix(cached.RepoURL, ".git"), strings.TrimSuffix(repoURL, ".git")) {
			appsCopy := cloneApps(cached.Apps)
			for i := range appsCopy {
				EnrichAppMetadata(&appsCopy[i], cm.hostArch, cm.appDataDir)
			}
			cm.apps = appsCopy
			cm.categories = mergeCategoryOrder(cached.Categories, appsCopy)
			cm.etag = cached.ETag
			cm.cacheHit = true
			if cached.SyncedAt != "" {
				if ts, err := time.Parse(time.RFC3339, cached.SyncedAt); err == nil {
					cm.lastSyncedAt = ts
					if time.Since(ts) < cm.cacheTTL {
						needsSync = false
					}
				}
			}
			if cached.RepoURL != "" {
				cm.mode = "remote"
			}
		}
	}

	if needsSync && cfg.AutoSync {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			_, _ = cm.Sync(ctx, false)
		}()
	}

	return cm
}

func (cm *CatalogManager) Apps() []AppItem {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cloneApps(cm.apps)
}

func (cm *CatalogManager) lookup(id string) *AppItem {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	for i := range cm.apps {
		if cm.apps[i].ID == id {
			app := cloneApp(cm.apps[i])
			return &app
		}
	}
	return nil
}

func (cm *CatalogManager) Status() StoreStatus {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	lastSynced := ""
	if !cm.lastSyncedAt.IsZero() {
		lastSynced = cm.lastSyncedAt.UTC().Format(time.RFC3339)
	}
	count := 0
	present := make(map[string]bool)
	for i := range cm.apps {
		if cm.apps[i].ArchCompatible {
			count++
			present[cm.apps[i].Category] = true
		}
	}
	categories := make([]string, 0, len(present))
	for _, category := range cm.categories {
		if present[category] {
			categories = append(categories, category)
		}
	}
	return StoreStatus{
		ID:           OfficialStoreID,
		Name:         OfficialStoreName,
		Configured:   cm.repoURL != "",
		RepoURL:      cm.repoURL,
		Branch:       cm.branch,
		Mode:         cm.mode,
		AppCount:     count,
		Categories:   categories,
		HostArch:     cm.hostArch,
		AppDataDir:   cm.appDataDir,
		ETag:         cm.etag,
		LastSyncedAt: lastSynced,
		LastError:    cm.lastError,
		CacheHit:     cm.cacheHit,
	}
}

func (cm *CatalogManager) Sync(ctx context.Context, force bool) (StoreStatus, error) {
	cm.syncMu.Lock()
	defer cm.syncMu.Unlock()

	cm.mu.RLock()
	repoURL := cm.repoURL
	branch := cm.branch
	prevETag := cm.etag
	cm.mu.RUnlock()

	if repoURL == "" {
		cm.mu.Lock()
		cm.lastError = ""
		cm.mu.Unlock()
		return cm.Status(), nil
	}

	zipURL, owner, repo, effBranch, err := resolveArchiveDownloadURL(repoURL, branch)
	if err != nil {
		cm.recordError(err.Error())
		return cm.Status(), err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, zipURL, nil)
	if err != nil {
		cm.recordError("invalid official store archive request")
		return cm.Status(), err
	}
	req.Header.Set("User-Agent", "KideaOS-AppStore/0.3")
	if !force && prevETag != "" {
		req.Header.Set("If-None-Match", prevETag)
	}

	resp, err := cm.httpClient.Do(req)
	if err != nil {
		msg := fmt.Sprintf("unable to reach Kidea Official Store repository: %v", err)
		cm.recordError(msg)
		cm.logFn("WARN", "app-store", msg)
		return cm.Status(), fmt.Errorf("%s", msg)
	}
	defer resp.Body.Close()

	now := time.Now().UTC()
	if resp.StatusCode == http.StatusNotModified {
		cm.mu.Lock()
		cm.lastSyncedAt = now
		cm.lastError = ""
		cm.cacheHit = true
		cm.mode = "remote"
		cached := CachedCatalog{
			StoreID:    OfficialStoreID,
			RepoURL:    cm.repoURL,
			Branch:     effBranch,
			ETag:       cm.etag,
			SyncedAt:   now.Format(time.RFC3339),
			Categories: append([]string(nil), cm.categories...),
			Apps:       cloneApps(cm.apps),
		}
		cm.mu.Unlock()
		_ = cm.saveCache(cached)
		return cm.Status(), nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("Kidea Official Store archive returned HTTP %d", resp.StatusCode)
		cm.recordError(msg)
		cm.logFn("WARN", "app-store", msg)
		return cm.Status(), fmt.Errorf("%s", msg)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxArchiveBytes+1))
	if err != nil {
		msg := fmt.Sprintf("failed reading Kidea Official Store archive: %v", err)
		cm.recordError(msg)
		return cm.Status(), fmt.Errorf("%s", msg)
	}
	if len(raw) > maxArchiveBytes {
		msg := fmt.Sprintf("Kidea Official Store archive exceeds %d MiB limit", maxArchiveBytes>>20)
		cm.recordError(msg)
		return cm.Status(), fmt.Errorf("%s", msg)
	}

	parsedApps, categories, featuredIDs, err := parseCatalogArchive(raw, owner, repo, effBranch, cm.hostArch, cm.appDataDir)
	if err != nil {
		cm.recordError(err.Error())
		cm.logFn("WARN", "app-store", err.Error())
		return cm.Status(), err
	}

	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	cm.mu.Lock()
	cm.apps = parsedApps
	cm.categories = mergeCategoryOrder(categories, parsedApps)
	cm.etag = etag
	cm.lastSyncedAt = now
	cm.lastError = ""
	cm.mode = "remote"
	cm.cacheHit = false
	cm.mu.Unlock()

	_ = cm.saveCache(CachedCatalog{
		StoreID:     OfficialStoreID,
		RepoURL:     repoURL,
		Branch:      effBranch,
		ETag:        etag,
		SyncedAt:    now.Format(time.RFC3339),
		Categories:  cm.categories,
		FeaturedIDs: featuredIDs,
		Apps:        parsedApps,
	})

	cm.logFn("INFO", "app-store", fmt.Sprintf("Synced Kidea Official Store (%d apps)", len(parsedApps)))
	return cm.Status(), nil
}

func (cm *CatalogManager) recordError(msg string) {
	cm.mu.Lock()
	cm.lastError = msg
	cm.mu.Unlock()
}

func (cm *CatalogManager) loadCache() (CachedCatalog, bool) {
	raw, err := os.ReadFile(cm.cachePath)
	if err != nil {
		return CachedCatalog{}, false
	}
	var cached CachedCatalog
	if err := json.Unmarshal(raw, &cached); err != nil {
		return CachedCatalog{}, false
	}
	return cached, true
}

func (cm *CatalogManager) saveCache(cached CachedCatalog) error {
	dir := filepath.Dir(cm.cachePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cached, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := cm.cachePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, cm.cachePath)
}

func parseRepoTarget(rawURL, branchOverride string) (owner, repo, branch string, isDirectZip bool) {
	branch = strings.TrimSpace(branchOverride)
	if branch == "" {
		branch = "main"
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", branch, false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", branch, false
	}
	if strings.HasSuffix(strings.ToLower(u.Path), ".zip") && !strings.Contains(u.Path, "/archive/") {
		return "", "", branch, true
	}
	if strings.EqualFold(u.Host, "github.com") {
		segs := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(segs) >= 2 {
			owner = segs[0]
			repo = strings.TrimSuffix(segs[1], ".git")
			if len(segs) >= 4 && segs[2] == "tree" && branchOverride == "" {
				branch = strings.Join(segs[3:], "/")
			}
			if len(segs) >= 5 && segs[2] == "archive" && segs[3] == "refs" && segs[4] == "heads" && len(segs) >= 6 && branchOverride == "" {
				b := strings.TrimSuffix(strings.Join(segs[5:], "/"), ".zip")
				if b != "" {
					branch = b
				}
			}
		}
	}
	return owner, repo, branch, false
}

func resolveArchiveDownloadURL(repoURL, branchOverride string) (downloadURL, owner, repo, branch string, err error) {
	owner, repo, branch, isDirectZip := parseRepoTarget(repoURL, branchOverride)
	if isDirectZip {
		return repoURL, "", "", branch, nil
	}
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(repoURL)), ".zip") {
		return repoURL, owner, repo, branch, nil
	}
	if owner == "" || repo == "" {
		return "", "", "", "", fmt.Errorf("invalid KIDEA_STORE_REPO_URL format: expected GitHub repository or .zip URL")
	}
	dl := fmt.Sprintf("https://github.com/%s/%s/archive/refs/heads/%s.zip",
		url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(branch))
	return dl, owner, repo, branch, nil
}

func parseCatalogArchive(rawZip []byte, owner, repo, branch, hostArch, appDataDir string) ([]AppItem, []string, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("invalid catalog zip archive: %w", err)
	}

	type manifestEntry struct {
		appDir string
		relDir string
		prio   int // 2 = docker-compose.yml, 1 = compose.yml
		raw    []byte
	}

	manifests := make(map[string]manifestEntry)
	featuredSet := make(map[string]bool)
	var featuredIDs []string
	var categories []string

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := stripArchiveRoot(f.Name)
		if rel == "" || strings.Contains(rel, "..") {
			continue
		}
		lowRel := strings.ToLower(rel)

		switch lowRel {
		case "recommend-list.json", "featured.json":
			if data, err := readZipEntry(f, 2<<20); err == nil {
				for _, id := range parseIDListJSON(data) {
					norm := SanitizeAppID(id)
					if norm != "" && !featuredSet[norm] {
						featuredSet[norm] = true
						featuredIDs = append(featuredIDs, norm)
					}
				}
			}
			continue
		case "category-list.json", "categories.json":
			if data, err := readZipEntry(f, 2<<20); err == nil {
				categories = append(categories, parseCategoryListJSON(data)...)
			}
			continue
		}

		parts := strings.Split(rel, "/")
		if len(parts) == 3 && strings.EqualFold(parts[0], "apps") {
			appDir := parts[1]
			fileLower := strings.ToLower(parts[2])
			prio := 0
			switch fileLower {
			case "docker-compose.yml", "docker-compose.yaml":
				prio = 2
			case "compose.yml", "compose.yaml":
				prio = 1
			}
			if prio == 0 {
				continue
			}
			key := SanitizeAppID(appDir)
			if key == "" {
				continue
			}
			if existing, ok := manifests[key]; ok && existing.prio > prio {
				continue
			}
			data, err := readZipEntry(f, 2<<20)
			if err != nil {
				continue
			}
			manifests[key] = manifestEntry{
				appDir: appDir,
				relDir: path.Dir(rel),
				prio:   prio,
				raw:    data,
			}
		}
	}

	if len(manifests) == 0 {
		return nil, nil, nil, fmt.Errorf("no valid app compose manifests found in catalog archive")
	}

	items := make([]AppItem, 0, len(manifests))
	for _, entry := range manifests {
		ctx := &RepoAssetContext{
			Owner:          owner,
			Repo:           repo,
			Branch:         branch,
			ManifestRelDir: entry.relDir,
		}
		item, err := ParseManifestYAML(entry.raw, entry.appDir, hostArch, appDataDir, ctx)
		if err != nil {
			continue
		}
		if featuredSet[item.ID] || featuredSet[SanitizeAppID(entry.appDir)] {
			item.Featured = true
		}
		items = append(items, item)
	}

	if len(items) == 0 {
		return nil, nil, nil, fmt.Errorf("catalog archive contained manifests but none passed validation")
	}

	sortCatalogApps(items)
	categories = mergeCategoryOrder(categories, items)
	return items, categories, featuredIDs, nil
}

func stripArchiveRoot(name string) string {
	clean := path.Clean(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	clean = strings.TrimLeft(clean, "/")
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
		return ""
	}
	parts := strings.Split(clean, "/")
	if len(parts) <= 1 {
		return clean
	}
	firstLow := strings.ToLower(parts[0])
	if firstLow == "apps" {
		return clean
	}
	// GitHub branch archives always wrap entries inside "<repo>-<branch>/..."
	return strings.Join(parts[1:], "/")
}

func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("zip entry too large: %s", f.Name)
	}
	return data, nil
}

func parseIDListJSON(raw []byte) []string {
	var strList []string
	if json.Unmarshal(raw, &strList) == nil && len(strList) > 0 {
		return strList
	}
	var objList []map[string]any
	if json.Unmarshal(raw, &objList) == nil && len(objList) > 0 {
		var out []string
		for _, obj := range objList {
			if id := firstNonEmpty(asString(obj["appid"]), asString(obj["id"]), asString(obj["name"])); id != "" {
				out = append(out, id)
			}
		}
		return out
	}
	return nil
}

func parseCategoryListJSON(raw []byte) []string {
	var strList []string
	if json.Unmarshal(raw, &strList) == nil && len(strList) > 0 {
		return strList
	}
	var objList []map[string]any
	if json.Unmarshal(raw, &objList) == nil && len(objList) > 0 {
		var out []string
		for _, obj := range objList {
			if name := firstNonEmpty(asString(obj["name"]), asString(obj["category"]), asString(obj["id"])); name != "" {
				out = append(out, name)
			}
		}
		return out
	}
	return nil
}

func sortCatalogApps(items []AppItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Featured != items[j].Featured {
			return items[i].Featured
		}
		ni := strings.ToLower(items[i].Name)
		nj := strings.ToLower(items[j].Name)
		if ni != nj {
			return ni < nj
		}
		return items[i].ID < items[j].ID
	})
}

func collectCategories(items []AppItem) []string {
	return mergeCategoryOrder(nil, items)
}

func mergeCategoryOrder(preferred []string, items []AppItem) []string {
	seen := make(map[string]bool)
	present := make(map[string]bool, len(items))
	for _, a := range items {
		if a.Category != "" {
			present[a.Category] = true
		}
	}
	var out []string
	for _, c := range preferred {
		c = strings.TrimSpace(c)
		if c != "" && !seen[c] && (len(items) == 0 || present[c]) {
			seen[c] = true
			out = append(out, c)
		}
	}
	var rest []string
	for c := range present {
		if !seen[c] {
			seen[c] = true
			rest = append(rest, c)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

func cloneApps(src []AppItem) []AppItem {
	if len(src) == 0 {
		return nil
	}
	out := make([]AppItem, len(src))
	for i, a := range src {
		out[i] = cloneApp(a)
	}
	return out
}

func cloneApp(a AppItem) AppItem {
	a.RecentLogs = append([]string(nil), a.RecentLogs...)
	a.Screenshots = append([]string(nil), a.Screenshots...)
	a.Architectures = append([]string(nil), a.Architectures...)
	a.PortMappings = append([]PortSpec(nil), a.PortMappings...)
	a.VolumeMappings = append([]VolumeSpec(nil), a.VolumeMappings...)
	a.EnvVars = append([]EnvVarSpec(nil), a.EnvVars...)
	return a
}
