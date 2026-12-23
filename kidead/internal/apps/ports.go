// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"fmt"
	"kidead/internal/helperproto"
	"net"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type PortProbeFunc func(port int, proto string) bool

var reservedHostPorts = map[int]string{
	22:   "SSH Server",
	445:  "SMB File Sharing",
	8088: "KideaOS Web UI",
}

func defaultHostPortProbe(port int, proto string) bool {
	if port <= 0 || port > 65535 {
		return true
	}
	if strings.EqualFold(proto, "udp") {
		pc, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
		if err != nil {
			return true
		}
		_ = pc.Close()
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func parseDockerPortBindings(name, portsStr string, out map[string]string) {
	name = strings.TrimSpace(name)
	for _, segment := range strings.Split(portsStr, ",") {
		segment = strings.TrimSpace(segment)
		arrowIdx := strings.Index(segment, "->")
		if arrowIdx < 0 {
			continue
		}
		hostSide := strings.TrimSpace(segment[:arrowIdx])
		contSide := strings.TrimSpace(segment[arrowIdx+2:])
		proto := "tcp"
		if _, p, has := strings.Cut(contSide, "/"); has && p != "" {
			proto = strings.ToLower(strings.TrimSpace(p))
		}
		colonIdx := strings.LastIndex(hostSide, ":")
		if colonIdx >= 0 {
			hostSide = hostSide[colonIdx+1:]
		}
		pNum := parsePortInt(hostSide)
		if pNum > 0 {
			key := portKey(pNum, proto)
			if out[key] == "" {
				out[key] = name
			}
		}
	}
}

// DockerPublishedHostPortsFromContainers extracts published host port bindings from helper container status records.
func DockerPublishedHostPortsFromContainers(containers []helperproto.DockerContainerInfo) map[string]string {
	out := make(map[string]string)
	for _, c := range containers {
		parseDockerPortBindings(c.Name, c.Ports, out)
	}
	return out
}

// DockerPublishedHostPorts queries running/created Docker containers for host port bindings.
func DockerPublishedHostPorts(ctx context.Context) map[string]string {
	out := make(map[string]string)
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(cctx, "docker", "ps", "-a", "--format", "{{.Names}}\t{{.Ports}}").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, portsStr, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		parseDockerPortBindings(name, portsStr, out)
	}
	return out
}

func portKey(port int, proto string) string {
	p := strings.ToLower(strings.TrimSpace(proto))
	if p == "" {
		p = "tcp"
	}
	return fmt.Sprintf("%d/%s", port, p)
}

func CheckPortConflicts(
	ports []PortSpec,
	apps []AppItem,
	ignoreAppID string,
	dockerPorts map[string]string,
	probe PortProbeFunc,
) []PortConflict {
	if probe == nil {
		probe = defaultHostPortProbe
	}

	occupied := make(map[string]string)
	for rp, label := range reservedHostPorts {
		occupied[portKey(rp, "tcp")] = label
	}
	for _, app := range apps {
		if !app.Installed || app.ID == ignoreAppID {
			continue
		}
		if app.Port > 0 {
			occupied[portKey(app.Port, "tcp")] = fmt.Sprintf("%s (%s)", app.Name, app.Status)
		}
		for _, pm := range app.PortMappings {
			if pm.HostPort > 0 {
				occupied[portKey(pm.HostPort, pm.Protocol)] = fmt.Sprintf("%s (%s)", app.Name, app.Status)
			}
		}
	}
	for k, cname := range dockerPorts {
		if occupied[k] == "" {
			occupied[k] = "Container " + cname
		}
	}

	reservedSet := make(map[string]bool, len(occupied)+len(ports))
	for k := range occupied {
		reservedSet[k] = true
	}
	// A remap of the first port must not steal another port in the same stack.
	for _, mapping := range ports {
		if mapping.HostPort > 0 {
			reservedSet[portKey(mapping.HostPort, firstNonEmpty(mapping.Protocol, "tcp"))] = true
		}
	}

	var conflicts []PortConflict
	seen := make(map[string]bool)
	for _, spec := range ports {
		if spec.HostPort <= 0 {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(spec.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		key := portKey(spec.HostPort, proto)
		if seen[key] {
			continue
		}
		seen[key] = true

		reason := occupied[key]
		if reason == "" && probe(spec.HostPort, proto) {
			reason = fmt.Sprintf("Port %d/%s is actively bound on host", spec.HostPort, proto)
		}
		if reason != "" {
			suggested := FindNextAvailablePort(spec.HostPort, proto, reservedSet, probe)
			if suggested > 0 {
				reservedSet[portKey(suggested, proto)] = true
			}
			conflicts = append(conflicts, PortConflict{
				Port:          spec.HostPort,
				Protocol:      proto,
				ConflictWith:  reason,
				SuggestedPort: suggested,
			})
		} else {
			reservedSet[key] = true
		}
	}
	return conflicts
}

func FindNextAvailablePort(start int, proto string, occupied map[string]bool, probe PortProbeFunc) int {
	if probe == nil {
		probe = defaultHostPortProbe
	}
	candidate := start + 1
	if start > 0 && start < 1024 {
		candidate = 8000 + start
	}
	if candidate < 1025 {
		candidate = 1025
	}
	for p := candidate; p <= 65535; p++ {
		if occupied[portKey(p, proto)] {
			continue
		}
		if !probe(p, proto) {
			return p
		}
	}
	for p := 1025; p < candidate; p++ {
		if occupied[portKey(p, proto)] {
			continue
		}
		if !probe(p, proto) {
			return p
		}
	}
	return 0
}

func NormalizeHostVolumePath(hostPath, appID, appDataDir string) (resolved string, isAppData bool) {
	p := strings.TrimSpace(hostPath)
	if p == "" || appDataDir == "" {
		return p, false
	}
	appRoot := filepath.ToSlash(filepath.Join(appDataDir, appID))

	// Exact placeholder forms: $AppID, ${AppID}, $APP_DATA_DIR, ${APP_DATA_DIR}
	replaced := strings.ReplaceAll(p, "${AppID}", appID)
	replaced = strings.ReplaceAll(replaced, "$AppID", appID)
	replaced = strings.ReplaceAll(replaced, "${APP_DATA_DIR}", appRoot)
	replaced = strings.ReplaceAll(replaced, "$APP_DATA_DIR", appRoot)

	if replaced == appRoot || strings.HasPrefix(replaced, appRoot+"/") {
		return replaced, true
	}

	standardPrefix := "/DATA/AppData/" + appID
	if replaced == standardPrefix || strings.HasPrefix(replaced, standardPrefix+"/") {
		suffix := strings.TrimPrefix(replaced, standardPrefix)
		return appRoot + suffix, true
	}
	if replaced == "/DATA/AppData" {
		return appRoot, true
	}

	if strings.HasPrefix(replaced, "./") {
		suffix := strings.TrimPrefix(replaced, ".")
		return appRoot + suffix, true
	}

	return replaced, false
}

func HasPathTraversal(p string) bool {
	cleaned := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func RewriteComposePortsAndVolumes(
	rawYAML []byte,
	appID, appDataDir string,
	portRemap map[int]int,
	portOverrides []PortOverride,
	volOverrides []VolumeOverride,
	envOverrides map[string]string,
) ([]byte, int, []string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(rawYAML, &doc); err != nil {
		return nil, 0, nil, fmt.Errorf("invalid compose YAML: %w", err)
	}
	services, ok := asStringMap(doc["services"])
	if !ok || len(services) == 0 {
		return nil, 0, nil, fmt.Errorf("compose manifest missing services definition")
	}

	ext := extractExtension(doc)
	svcNames := make([]string, 0, len(services))
	for k := range services {
		svcNames = append(svcNames, k)
	}
	sort.Strings(svcNames)
	mainName := strings.TrimSpace(asString(ext["main"]))
	if mainName == "" || services[mainName] == nil {
		mainName = svcNames[0]
	}

	overrideByContPort := make(map[string]int, len(portOverrides))
	for _, ov := range portOverrides {
		c := strings.TrimSpace(ov.ContainerPort)
		if c == "" || ov.HostPort <= 0 {
			continue
		}
		if ov.Protocol != "" {
			overrideByContPort[c+"/"+strings.ToLower(ov.Protocol)] = ov.HostPort
		} else {
			overrideByContPort[c] = ov.HostPort
		}
	}

	volOverrideMap := make(map[string]VolumeOverride, len(volOverrides))
	for _, vo := range volOverrides {
		if strings.TrimSpace(vo.ContainerPath) == "" {
			continue
		}
		if HasPathTraversal(vo.HostPath) {
			return nil, 0, nil, fmt.Errorf("invalid volume host path traversal: %s", vo.HostPath)
		}
		volOverrideMap[strings.TrimSpace(vo.ContainerPath)] = vo
	}

	dirSet := make(map[string]bool)
	if appDataDir != "" && appID != "" {
		dirSet[filepath.Join(appDataDir, appID)] = true
	}

	var firstResolvedPort int

	for _, sName := range svcNames {
		svcMap, ok := asStringMap(services[sName])
		if !ok {
			continue
		}

		if rawPorts, hasPorts := svcMap["ports"]; hasPorts {
			if items, ok := rawPorts.([]any); ok {
				updatedPorts := make([]any, 0, len(items))
				for _, entry := range items {
					switch x := entry.(type) {
					case string:
						newStr, hp := rewritePortString(x, overrideByContPort, portRemap)
						if firstResolvedPort == 0 && hp > 0 && sName == mainName {
							firstResolvedPort = hp
						}
						updatedPorts = append(updatedPorts, newStr)
					default:
						if pm, ok := asStringMap(entry); ok {
							contStr := strings.TrimSpace(asString(pm["target"]))
							proto := strings.ToLower(firstNonEmpty(asString(pm["protocol"]), "tcp"))
							hp := asInt(pm["published"])
							if ov, ok := overrideByContPort[contStr+"/"+proto]; ok {
								hp = ov
							} else if ov, ok := overrideByContPort[contStr]; ok {
								hp = ov
							} else if rm, ok := portRemap[hp]; ok && rm > 0 {
								hp = rm
							}
							if hp > 0 {
								pm["published"] = hp
								if firstResolvedPort == 0 && sName == mainName {
									firstResolvedPort = hp
								}
							}
							updatedPorts = append(updatedPorts, pm)
						} else {
							updatedPorts = append(updatedPorts, entry)
						}
					}
				}
				svcMap["ports"] = updatedPorts
			}
		}

		if rawVols, hasVols := svcMap["volumes"]; hasVols {
			if items, ok := rawVols.([]any); ok {
				updatedVols := make([]any, 0, len(items))
				for _, entry := range items {
					switch x := entry.(type) {
					case string:
						newStr, createDir, err := rewriteVolumeString(x, appID, appDataDir, volOverrideMap)
						if err != nil {
							return nil, 0, nil, err
						}
						if createDir != "" {
							dirSet[createDir] = true
						}
						updatedVols = append(updatedVols, newStr)
					default:
						if vm, ok := asStringMap(entry); ok {
							contPath := strings.TrimSpace(asString(vm["target"]))
							srcPath := strings.TrimSpace(asString(vm["source"]))
							if vo, exists := volOverrideMap[contPath]; exists && strings.TrimSpace(vo.HostPath) != "" {
								srcPath = strings.TrimSpace(vo.HostPath)
								if strings.EqualFold(vo.Mode, "ro") {
									vm["read_only"] = true
								} else if strings.EqualFold(vo.Mode, "rw") {
									delete(vm, "read_only")
								}
							}
							normSrc, isAD := NormalizeHostVolumePath(srcPath, appID, appDataDir)
							if HasPathTraversal(normSrc) {
								return nil, 0, nil, fmt.Errorf("invalid volume host path traversal: %s", normSrc)
							}
							if normSrc != "" {
								vm["source"] = normSrc
								if isAD {
									dirSet[filepath.FromSlash(normSrc)] = true
								}
							}
							updatedVols = append(updatedVols, vm)
						} else {
							updatedVols = append(updatedVols, entry)
						}
					}
				}
				svcMap["volumes"] = updatedVols
			}
		}

		if sName == mainName && len(envOverrides) > 0 {
			svcMap["environment"] = mergeServiceEnv(svcMap["environment"], envOverrides)
		}

		services[sName] = svcMap
	}
	doc["services"] = services

	// Keep root extension port_map synchronized if present
	if firstResolvedPort > 0 {
		if extKey := primaryExtKey; doc[extKey] != nil {
			if m, ok := asStringMap(doc[extKey]); ok {
				m["port_map"] = strconv.Itoa(firstResolvedPort)
				doc[extKey] = m
			}
		} else if m, ok := asStringMap(doc[legacyExtKey]); ok {
			m["port_map"] = strconv.Itoa(firstResolvedPort)
			doc[legacyExtKey] = m
		}
	}

	outBytes, err := yaml.Marshal(doc)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("failed serializing updated compose YAML: %w", err)
	}

	dirs := make([]string, 0, len(dirSet))
	for d := range dirSet {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return outBytes, firstResolvedPort, dirs, nil
}

func rewritePortString(raw string, overrideByCont map[string]int, remap map[int]int) (string, int) {
	trimmed := strings.TrimSpace(raw)
	spec, proto, hasProto := strings.Cut(trimmed, "/")
	protoSuffix := ""
	protoNorm := "tcp"
	if hasProto && proto != "" {
		protoNorm = strings.ToLower(strings.TrimSpace(proto))
		protoSuffix = "/" + protoNorm
	}

	parts := strings.Split(spec, ":")
	var ipPrefix, hostStr, contStr string
	switch len(parts) {
	case 1:
		return raw, 0
	case 2:
		hostStr, contStr = parts[0], parts[1]
	default:
		ipPrefix = strings.Join(parts[:len(parts)-2], ":") + ":"
		hostStr, contStr = parts[len(parts)-2], parts[len(parts)-1]
	}

	contClean := strings.TrimSpace(contStr)
	curHost := parsePortInt(hostStr)
	nextHost := curHost
	if ov, ok := overrideByCont[contClean+"/"+protoNorm]; ok {
		nextHost = ov
	} else if ov, ok := overrideByCont[contClean]; ok {
		nextHost = ov
	} else if rm, ok := remap[curHost]; ok && rm > 0 {
		nextHost = rm
	}
	if nextHost <= 0 {
		return raw, curHost
	}
	return fmt.Sprintf("%s%d:%s%s", ipPrefix, nextHost, contClean, protoSuffix), nextHost
}

func rewriteVolumeString(raw, appID, appDataDir string, overrides map[string]VolumeOverride) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, ":")
	if len(parts) < 2 {
		return raw, "", nil
	}
	last := parts[len(parts)-1]
	lowLast := strings.ToLower(last)
	mode := ""
	endIdx := len(parts)
	if len(parts) >= 3 && (lowLast == "ro" || lowLast == "rw" || lowLast == "z" || lowLast == "cached" || lowLast == "delegated") {
		mode = lowLast
		endIdx = len(parts) - 1
	}
	contPath := strings.TrimSpace(parts[endIdx-1])
	hostPath := strings.TrimSpace(strings.Join(parts[:endIdx-1], ":"))

	if vo, ok := overrides[contPath]; ok {
		if strings.TrimSpace(vo.HostPath) != "" {
			hostPath = strings.TrimSpace(vo.HostPath)
		}
		if vo.Mode == "ro" || vo.Mode == "rw" {
			mode = vo.Mode
		}
	}

	normHost, isAppData := NormalizeHostVolumePath(hostPath, appID, appDataDir)
	if HasPathTraversal(normHost) {
		return "", "", fmt.Errorf("invalid volume host path traversal: %s", normHost)
	}
	createDir := ""
	if isAppData && normHost != "" {
		createDir = filepath.FromSlash(normHost)
	}

	out := normHost + ":" + contPath
	if mode != "" {
		out += ":" + mode
	}
	return out, createDir, nil
}

func mergeServiceEnv(existing any, overrides map[string]string) any {
	envMap := make(map[string]string)
	switch v := existing.(type) {
	case []any:
		for _, item := range v {
			line := strings.TrimSpace(asString(item))
			if line == "" {
				continue
			}
			k, val, _ := strings.Cut(line, "=")
			k = strings.TrimSpace(k)
			if k != "" {
				envMap[k] = val
			}
		}
	default:
		if m, ok := asStringMap(existing); ok {
			for k, val := range m {
				envMap[k] = asString(val)
			}
		}
	}
	for k, val := range overrides {
		k = strings.TrimSpace(k)
		if k != "" {
			envMap[k] = val
		}
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = envMap[k]
	}
	return out
}
