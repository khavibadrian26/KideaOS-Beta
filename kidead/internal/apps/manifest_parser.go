// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type RepoAssetContext struct {
	Owner          string
	Repo           string
	Branch         string
	ManifestRelDir string
}

const (
	primaryExtKey = "x-kidea"
	// Silent internal fallback key for upstream compose manifests without exposing third-party naming.
	legacyExtKey = "x-casaos"
)

func ParseManifestYAML(rawYAML []byte, fallbackID, hostArch, appDataDir string, assetCtx *RepoAssetContext) (AppItem, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(rawYAML, &doc); err != nil {
		return AppItem{}, fmt.Errorf("invalid compose YAML: %w", err)
	}
	if len(doc) == 0 {
		return AppItem{}, fmt.Errorf("compose manifest is empty")
	}

	services, ok := asStringMap(doc["services"])
	if !ok || len(services) == 0 {
		return AppItem{}, fmt.Errorf("compose manifest missing services definition")
	}

	rootExt := extractExtension(doc)

	serviceNames := make([]string, 0, len(services))
	for name := range services {
		serviceNames = append(serviceNames, name)
	}
	sort.Strings(serviceNames)

	mainServiceName := strings.TrimSpace(asString(rootExt["main"]))
	if mainServiceName == "" || services[mainServiceName] == nil {
		mainServiceName = serviceNames[0]
	}
	mainSvc, _ := asStringMap(services[mainServiceName])

	rawID := strings.TrimSpace(fallbackID)
	if rawID == "" {
		rawID = strings.TrimSpace(asString(doc["name"]))
	}
	if rawID == "" {
		rawID = mainServiceName
	}
	id := SanitizeAppID(rawID)
	if id == "" {
		return AppItem{}, fmt.Errorf("unable to derive valid app id from manifest")
	}

	title := firstNonEmpty(
		pickLocaleString(rootExt["title"]),
		strings.TrimSpace(asString(doc["name"])),
		titleCaseFromID(id),
	)
	tagline := pickLocaleString(rootExt["tagline"])
	desc := firstNonEmpty(pickLocaleString(rootExt["description"]), tagline)
	if tagline == "" {
		tagline = truncateLine(desc, 120)
	}
	if desc == "" {
		desc = "Aplikasi kontainer Compose siap pakai untuk server KideaOS."
	}
	if tagline == "" {
		tagline = desc
	}

	category := firstNonEmpty(strings.TrimSpace(asString(rootExt["category"])), "Utilities")
	developer := firstNonEmpty(strings.TrimSpace(asString(rootExt["developer"])), strings.TrimSpace(asString(rootExt["author"])))
	author := firstNonEmpty(strings.TrimSpace(asString(rootExt["author"])), developer)
	scheme := strings.ToLower(strings.TrimSpace(asString(rootExt["scheme"])))
	if scheme != "http" && scheme != "https" {
		scheme = "http"
	}

	indexPath := strings.TrimSpace(asString(rootExt["index"]))
	if indexPath != "" && !strings.HasPrefix(indexPath, "/") {
		indexPath = "/" + indexPath
	}

	tipsBefore := extractBeforeInstallTip(rootExt["tips"])
	beginnerTip := firstNonEmpty(tipsBefore, pickLocaleString(rootExt["beginner_tip"]))

	archs := NormalizeArchList(asStringSlice(rootExt["architectures"]))
	archCompat := IsArchCompatible(archs, hostArch)

	iconURL := resolveAssetURL(asString(rootExt["icon"]), assetCtx)
	thumbURL := resolveAssetURL(asString(rootExt["thumbnail"]), assetCtx)
	rawScreens := asStringSlice(rootExt["screenshot_link"])
	if len(rawScreens) == 0 {
		rawScreens = asStringSlice(rootExt["screenshots"])
	}
	screenshots := make([]string, 0, len(rawScreens))
	for _, s := range rawScreens {
		if resolved := resolveAssetURL(s, assetCtx); resolved != "" {
			screenshots = append(screenshots, resolved)
		}
	}

	// Order services with main service first so primary ports/image lead cleanly.
	orderedServices := make([]string, 0, len(serviceNames))
	orderedServices = append(orderedServices, mainServiceName)
	for _, name := range serviceNames {
		if name != mainServiceName {
			orderedServices = append(orderedServices, name)
		}
	}

	var portMappings []PortSpec
	var volumeMappings []VolumeSpec
	var envVars []EnvVarSpec
	seenPorts := make(map[string]bool)
	seenVols := make(map[string]bool)
	seenEnvs := make(map[string]bool)

	for _, svcName := range orderedServices {
		svcMap, ok := asStringMap(services[svcName])
		if !ok {
			continue
		}
		svcExt := extractExtension(svcMap)
		portDescMap := buildContainerDescMap(svcExt["ports"])
		volDescMap := buildContainerDescMap(svcExt["volumes"])
		envDescMap := buildContainerDescMap(svcExt["envs"])

		for _, pm := range parseServicePorts(svcMap["ports"]) {
			if descText := portDescMap[pm.ContainerPort]; descText != "" && pm.Description == "" {
				pm.Description = descText
			}
			key := fmt.Sprintf("%d:%s/%s", pm.HostPort, pm.ContainerPort, pm.Protocol)
			if !seenPorts[key] {
				seenPorts[key] = true
				portMappings = append(portMappings, pm)
			}
		}

		for _, vm := range parseServiceVolumes(svcMap["volumes"]) {
			if descText := volDescMap[vm.ContainerPath]; descText != "" && vm.Description == "" {
				vm.Description = descText
			}
			key := vm.HostPath + "->" + vm.ContainerPath
			if !seenVols[key] {
				seenVols[key] = true
				volumeMappings = append(volumeMappings, vm)
			}
		}

		for _, ev := range parseServiceEnv(svcMap["environment"], envDescMap) {
			if !seenEnvs[ev.Key] {
				seenEnvs[ev.Key] = true
				envVars = append(envVars, ev)
			}
		}
		// Include extension-only env docs if any key was omitted from compose environment
		for _, ev := range parseExtOnlyEnvs(svcExt["envs"]) {
			if !seenEnvs[ev.Key] {
				seenEnvs[ev.Key] = true
				envVars = append(envVars, ev)
			}
		}
	}

	portMap := asInt(rootExt["port_map"])
	if portMap <= 0 {
		for _, pm := range portMappings {
			if pm.HostPort > 0 {
				portMap = pm.HostPort
				break
			}
		}
	}

	ramEst := asInt(rootExt["ram_estimate_mb"])
	if ramEst <= 0 {
		ramEst = 128
	}

	featured := asBool(rootExt["featured"])
	image := strings.TrimSpace(asString(mainSvc["image"]))
	iconKey, accent := GuessIconAndAccent(id, category)

	appDataPath := ""
	if strings.TrimSpace(appDataDir) != "" {
		appDataPath = filepath.Join(appDataDir, id)
	}

	return AppItem{
		ID:                id,
		Name:              title,
		Category:          category,
		Tagline:           tagline,
		Description:       desc,
		BeginnerTip:       beginnerTip,
		Icon:              iconKey,
		Accent:            accent,
		Image:             image,
		Port:              portMap,
		RamEstimateMB:     ramEst,
		Installed:         false,
		Status:            "available",
		ComposeYAML:       string(rawYAML),
		RecentLogs:        []string{},
		UpdatedAt:         time.Now().Format("15:04:05"),
		StoreID:           OfficialStoreID,
		TrustTier:         "official",
		Featured:          featured,
		Developer:         developer,
		Author:            author,
		IconURL:           iconURL,
		ThumbnailURL:      thumbURL,
		Screenshots:       screenshots,
		Scheme:            scheme,
		IndexPath:         indexPath,
		Architectures:     archs,
		ArchCompatible:    archCompat,
		TipsBeforeInstall: tipsBefore,
		AppDataPath:       appDataPath,
		PortMappings:      portMappings,
		VolumeMappings:    volumeMappings,
		EnvVars:           envVars,
	}, nil
}

// EnrichAppMetadata fills missing structured fields from ComposeYAML without overwriting runtime state.
func EnrichAppMetadata(app *AppItem, hostArch, appDataDir string) {
	if app == nil {
		return
	}
	if app.StoreID == "" && !app.Custom {
		app.StoreID = OfficialStoreID
	}
	if app.TrustTier == "" {
		if app.Custom {
			app.TrustTier = "custom"
		} else {
			app.TrustTier = "official"
		}
	}
	if app.Scheme == "" {
		app.Scheme = "http"
	}
	if strings.TrimSpace(app.ComposeYAML) != "" {
		if parsed, err := ParseManifestYAML([]byte(app.ComposeYAML), app.ID, hostArch, appDataDir, nil); err == nil {
			if len(app.PortMappings) == 0 {
				app.PortMappings = parsed.PortMappings
			}
			if len(app.VolumeMappings) == 0 {
				app.VolumeMappings = parsed.VolumeMappings
			}
			if len(app.EnvVars) == 0 {
				app.EnvVars = parsed.EnvVars
			}
			if len(app.Architectures) == 0 {
				app.Architectures = parsed.Architectures
			}
			if app.Image == "" {
				app.Image = parsed.Image
			}
			if app.Port == 0 {
				app.Port = parsed.Port
			}
			if app.TipsBeforeInstall == "" {
				app.TipsBeforeInstall = parsed.TipsBeforeInstall
			}
			if app.IndexPath == "" && parsed.IndexPath != "" {
				app.IndexPath = parsed.IndexPath
			}
		}
	}
	app.Architectures = NormalizeArchList(app.Architectures)
	app.ArchCompatible = IsArchCompatible(app.Architectures, hostArch)
	if appDataDir != "" && app.ID != "" {
		app.AppDataPath = filepath.Join(appDataDir, app.ID)
	}
	if app.Icon == "" || app.Accent == "" {
		k, a := GuessIconAndAccent(app.ID, app.Category)
		if app.Icon == "" {
			app.Icon = k
		}
		if app.Accent == "" {
			app.Accent = a
		}
	}
}

func extractExtension(m map[string]any) map[string]any {
	if ext, ok := asStringMap(m[primaryExtKey]); ok {
		return ext
	}
	if ext, ok := asStringMap(m[legacyExtKey]); ok {
		return ext
	}
	return nil
}

func extractBeforeInstallTip(v any) string {
	tipMap, ok := asStringMap(v)
	if !ok {
		return pickLocaleString(v)
	}
	if raw, exists := tipMap["before_install"]; exists {
		return pickLocaleString(raw)
	}
	if raw, exists := tipMap["custom"]; exists {
		return pickLocaleString(raw)
	}
	return ""
}

func pickLocaleString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	m, ok := asStringMap(v)
	if !ok || len(m) == 0 {
		return ""
	}
	preferred := []string{"id_id", "id_ID", "id", "en_us", "en_US", "en_gb", "en_GB", "en"}
	for _, k := range preferred {
		if val := strings.TrimSpace(asString(m[k])); val != "" {
			return val
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if val := strings.TrimSpace(asString(m[k])); val != "" {
			return val
		}
	}
	return ""
}

func resolveAssetURL(raw string, ctx *RepoAssetContext) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	low := strings.ToLower(val)
	if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
		return val
	}
	if strings.Contains(val, ":") {
		// Reject javascript:, data:, etc.
		return ""
	}
	if ctx == nil || ctx.Owner == "" || ctx.Repo == "" {
		return ""
	}
	branch := strings.TrimSpace(ctx.Branch)
	if branch == "" {
		branch = "main"
	}
	cleaned := strings.TrimLeft(val, "./")
	var repoRel string
	if strings.HasPrefix(strings.ToLower(cleaned), "apps/") {
		repoRel = path.Clean(cleaned)
	} else if ctx.ManifestRelDir != "" {
		repoRel = path.Clean(path.Join(ctx.ManifestRelDir, cleaned))
	} else {
		repoRel = path.Clean(cleaned)
	}
	repoRel = strings.TrimLeft(repoRel, "/")
	if repoRel == "" || repoRel == "." || strings.HasPrefix(repoRel, "..") {
		return ""
	}
	return fmt.Sprintf("https://cdn.jsdelivr.net/gh/%s/%s@%s/%s", ctx.Owner, ctx.Repo, branch, repoRel)
}

func buildContainerDescMap(v any) map[string]string {
	out := make(map[string]string)
	items, ok := v.([]any)
	if !ok {
		return out
	}
	for _, item := range items {
		m, ok := asStringMap(item)
		if !ok {
			continue
		}
		key := strings.TrimSpace(asString(m["container"]))
		if key == "" {
			key = strings.TrimSpace(asString(m["target"]))
		}
		if key == "" {
			continue
		}
		if desc := pickLocaleString(m["description"]); desc != "" {
			out[key] = desc
		}
	}
	return out
}

func parseServicePorts(v any) []PortSpec {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []PortSpec
	for _, item := range items {
		switch x := item.(type) {
		case string:
			raw := strings.TrimSpace(x)
			if raw == "" {
				continue
			}
			spec, proto, hasProto := strings.Cut(raw, "/")
			if !hasProto || proto == "" {
				proto = "tcp"
			}
			proto = strings.ToLower(strings.TrimSpace(proto))
			parts := strings.Split(spec, ":")
			var hostStr, contStr string
			switch len(parts) {
			case 1:
				contStr = parts[0]
			case 2:
				hostStr, contStr = parts[0], parts[1]
			default:
				hostStr, contStr = parts[len(parts)-2], parts[len(parts)-1]
			}
			contStr = strings.TrimSpace(contStr)
			if contStr == "" {
				continue
			}
			out = append(out, PortSpec{
				HostPort:      parsePortInt(hostStr),
				ContainerPort: contStr,
				Protocol:      proto,
				Raw:           raw,
			})
		default:
			if m, ok := asStringMap(item); ok {
				contStr := strings.TrimSpace(asString(m["target"]))
				if contStr == "" {
					continue
				}
				proto := strings.ToLower(firstNonEmpty(asString(m["protocol"]), "tcp"))
				hp := asInt(m["published"])
				out = append(out, PortSpec{
					HostPort:      hp,
					ContainerPort: contStr,
					Protocol:      proto,
					Raw:           fmt.Sprintf("%d:%s/%s", hp, contStr, proto),
				})
			}
		}
	}
	return out
}

func parseServiceVolumes(v any) []VolumeSpec {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []VolumeSpec
	for _, item := range items {
		switch x := item.(type) {
		case string:
			raw := strings.TrimSpace(x)
			if raw == "" {
				continue
			}
			parts := strings.Split(raw, ":")
			if len(parts) == 1 {
				out = append(out, VolumeSpec{
					HostPath:      parts[0],
					ContainerPath: parts[0],
					Mode:          "rw",
					Raw:           raw,
				})
				continue
			}
			last := parts[len(parts)-1]
			lowLast := strings.ToLower(last)
			mode := "rw"
			endIdx := len(parts)
			if len(parts) >= 3 && (lowLast == "ro" || lowLast == "rw" || lowLast == "z" || lowLast == "cached" || lowLast == "delegated") {
				if lowLast == "ro" {
					mode = "ro"
				}
				endIdx = len(parts) - 1
			}
			if endIdx < 2 {
				continue
			}
			contPath := strings.TrimSpace(parts[endIdx-1])
			hostPath := strings.TrimSpace(strings.Join(parts[:endIdx-1], ":"))
			if contPath == "" {
				continue
			}
			out = append(out, VolumeSpec{
				HostPath:      hostPath,
				ContainerPath: contPath,
				Mode:          mode,
				Raw:           raw,
			})
		default:
			if m, ok := asStringMap(item); ok {
				hostPath := strings.TrimSpace(asString(m["source"]))
				contPath := strings.TrimSpace(asString(m["target"]))
				if contPath == "" {
					continue
				}
				mode := "rw"
				if asBool(m["read_only"]) {
					mode = "ro"
				}
				raw := contPath
				if hostPath != "" {
					raw = hostPath + ":" + contPath
					if mode == "ro" {
						raw += ":ro"
					}
				}
				out = append(out, VolumeSpec{
					HostPath:      hostPath,
					ContainerPath: contPath,
					Mode:          mode,
					Raw:           raw,
				})
			}
		}
	}
	return out
}

func parseServiceEnv(v any, descMap map[string]string) []EnvVarSpec {
	var out []EnvVarSpec
	switch env := v.(type) {
	case []any:
		for _, item := range env {
			s := strings.TrimSpace(asString(item))
			if s == "" {
				continue
			}
			k, val, _ := strings.Cut(s, "=")
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			out = append(out, EnvVarSpec{
				Key:          k,
				DefaultValue: strings.TrimSpace(val),
				Description:  descMap[k],
			})
		}
	default:
		if m, ok := asStringMap(v); ok {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				out = append(out, EnvVarSpec{
					Key:          k,
					DefaultValue: strings.TrimSpace(asString(m[k])),
					Description:  descMap[k],
				})
			}
		}
	}
	return out
}

func parseExtOnlyEnvs(v any) []EnvVarSpec {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []EnvVarSpec
	for _, item := range items {
		m, ok := asStringMap(item)
		if !ok {
			continue
		}
		k := strings.TrimSpace(asString(m["container"]))
		if k == "" {
			continue
		}
		out = append(out, EnvVarSpec{
			Key:         k,
			Description: pickLocaleString(m["description"]),
		})
	}
	return out
}

func parsePortInt(s string) int {
	clean := strings.TrimSpace(s)
	if clean == "" {
		return 0
	}
	if first, _, ok := strings.Cut(clean, "-"); ok {
		clean = first
	}
	n, err := strconv.Atoi(clean)
	if err != nil || n < 0 || n > 65535 {
		return 0
	}
	return n
}

func GuessIconAndAccent(id, category string) (string, string) {
	lowID := strings.ToLower(id)
	lowCat := strings.ToLower(category)

	switch {
	case strings.Contains(lowID, "nextcloud"):
		return "cloud", "#0082C9"
	case strings.Contains(lowID, "jellyfin"), strings.Contains(lowID, "plex"), strings.Contains(lowID, "immich"):
		return "film", "#3B82F6"
	case strings.Contains(lowID, "nginx"), strings.Contains(lowID, "traefik"), strings.Contains(lowID, "caddy"):
		return "globe", "#10B981"
	case strings.Contains(lowID, "postgres"), strings.Contains(lowID, "mariadb"), strings.Contains(lowID, "mysql"):
		return "database", "#336791"
	case strings.Contains(lowID, "uptime"):
		return "activity", "#22C55E"
	case strings.Contains(lowID, "ollama"):
		return "brain", "#F59E0B"
	case strings.Contains(lowID, "vaultwarden"), strings.Contains(lowID, "bitwarden"):
		return "shield", "#175DDC"
	case strings.Contains(lowID, "n8n"):
		return "workflow", "#FF6D5A"
	case strings.Contains(lowID, "gitea"), strings.Contains(lowID, "forgejo"):
		return "git", "#609926"
	case strings.Contains(lowID, "wg-easy"), strings.Contains(lowID, "wireguard"), strings.Contains(lowID, "pihole"), strings.Contains(lowID, "adguard"):
		return "lock", "#EF4444"
	}

	switch {
	case strings.Contains(lowCat, "media"), strings.Contains(lowCat, "photo"), strings.Contains(lowCat, "stream"):
		return "film", "#3B82F6"
	case strings.Contains(lowCat, "network"), strings.Contains(lowCat, "dns"):
		return "globe", "#10B981"
	case strings.Contains(lowCat, "database"):
		return "database", "#336791"
	case strings.Contains(lowCat, "security"), strings.Contains(lowCat, "backup"):
		return "shield", "#175DDC"
	case strings.Contains(lowCat, "ai"), strings.Contains(lowCat, "automation"):
		return "brain", "#F59E0B"
	case strings.Contains(lowCat, "cloud"), strings.Contains(lowCat, "storage"), strings.Contains(lowCat, "file"):
		return "cloud", "#0082C9"
	case strings.Contains(lowCat, "developer"), strings.Contains(lowCat, "git"):
		return "git", "#609926"
	case strings.Contains(lowCat, "observ"), strings.Contains(lowCat, "monitor"):
		return "activity", "#22C55E"
	default:
		return "package", "#3B9EFF"
	}
}

func asStringMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	if m, ok := v.(map[any]any); ok {
		out := make(map[string]any, len(m))
		for k, val := range m {
			ks := strings.TrimSpace(fmt.Sprintf("%v", k))
			if ks != "" {
				out[ks] = val
			}
		}
		return out, true
	}
	return nil, false
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err == nil {
			return n
		}
		return 0
	default:
		return 0
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(strings.TrimSpace(x), "true")
	default:
		return false
	}
}

func asStringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := strings.TrimSpace(asString(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(x) == "" {
			return nil
		}
		return []string{strings.TrimSpace(x)}
	default:
		return nil
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func titleCaseFromID(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func truncateLine(s string, max int) string {
	trimmed := strings.TrimSpace(s)
	if idx := strings.IndexAny(trimmed, "\r\n"); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	runes := []rune(trimmed)
	if len(runes) <= max {
		return trimmed
	}
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}
