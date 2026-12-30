// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ActionAppDockerStatus = "app.docker.status"
	ActionAppComposeExec  = "app.compose.exec"

	ComposeOpPull    = "pull"
	ComposeOpUp      = "up"
	ComposeOpStart   = "start"
	ComposeOpStop    = "stop"
	ComposeOpRestart = "restart"
	ComposeOpDown    = "down"
	ComposeOpLogs    = "logs"

	MaxComposeYAMLBytes = 512 * 1024
	MaxComposeLogTail   = 500
)

var helperAppIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

var deniedComposeCaps = map[string]bool{
	"ALL":             true,
	"SYS_ADMIN":       true,
	"SYS_PTRACE":      true,
	"SYS_MODULE":      true,
	"DAC_OVERRIDE":    true,
	"DAC_READ_SEARCH": true,
	"SYS_RAWIO":       true,
	"SYS_CHROOT":      true,
}

var sensitiveHostPrefixes = []string{
	"/etc",
	"/proc",
	"/sys",
	"/dev",
	"/boot",
	"/root",
	"/var/lib/kidea",
	"/var/run",
	"/run",
}

// DockerContainerInfo summarizes one container reported by docker ps.
type DockerContainerInfo struct {
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Ports   string `json:"ports,omitempty"`
	Project string `json:"project,omitempty"`
}

// AppDockerStatusData is returned by app.docker.status.
type AppDockerStatusData struct {
	DockerAvailable  bool                  `json:"dockerAvailable"`
	ComposeAvailable bool                  `json:"composeAvailable"`
	Containers       []DockerContainerInfo `json:"containers,omitempty"`
	Detail           string                `json:"detail,omitempty"`
}

// AppComposeExecParams holds allowlisted parameters for app.compose.exec.
type AppComposeExecParams struct {
	AppID         string `json:"appId"`
	Operation     string `json:"operation"`
	RemoveOrphans bool   `json:"removeOrphans,omitempty"`
	RemoveVolumes bool   `json:"removeVolumes,omitempty"`
	TailLines     int    `json:"tailLines,omitempty"`
}

// AppComposeExecResult is returned by app.compose.exec.
type AppComposeExecResult struct {
	AppID     string `json:"appId"`
	Operation string `json:"operation"`
	ExitCode  int    `json:"exitCode"`
	Output    string `json:"output,omitempty"`
}

// ValidateAppID ensures app IDs cannot escape /var/lib/kidea/apps or inject flags.
func ValidateAppID(id string) error {
	if !helperAppIDRe.MatchString(id) || strings.Contains(id, "..") {
		return fmt.Errorf("appId tidak valid: %q", id)
	}
	return nil
}

// ValidateAppComposeExecParams checks allowlisted operations and bounded parameters.
func ValidateAppComposeExecParams(p AppComposeExecParams) error {
	if err := ValidateAppID(p.AppID); err != nil {
		return err
	}
	switch p.Operation {
	case ComposeOpPull, ComposeOpUp, ComposeOpStart, ComposeOpStop, ComposeOpRestart, ComposeOpDown, ComposeOpLogs:
	default:
		return fmt.Errorf("operasi compose tidak diizinkan: %q", p.Operation)
	}
	if p.TailLines < 0 || p.TailLines > MaxComposeLogTail {
		return fmt.Errorf("tailLines harus di antara 0 dan %d", MaxComposeLogTail)
	}
	if p.RemoveVolumes && p.Operation != ComposeOpDown {
		return errors.New("removeVolumes hanya diizinkan untuk operasi down")
	}
	if p.RemoveOrphans && p.Operation != ComposeOpUp && p.Operation != ComposeOpDown {
		return errors.New("removeOrphans hanya diizinkan untuk operasi up atau down")
	}
	return nil
}

type composeVolumeEntry struct {
	source string
}

func (v *composeVolumeEntry) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var raw string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		trimmed := strings.TrimSpace(raw)
		if parts := strings.Split(trimmed, ":"); len(parts) >= 2 {
			v.source = strings.TrimSpace(parts[0])
		}
		return nil
	case yaml.MappingNode:
		var m struct {
			Type   string `yaml:"type"`
			Source string `yaml:"source"`
		}
		if err := value.Decode(&m); err != nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(m.Type), "bind") || strings.HasPrefix(strings.TrimSpace(m.Source), "/") || strings.HasPrefix(strings.TrimSpace(m.Source), ".") {
			v.source = strings.TrimSpace(m.Source)
		}
		return nil
	default:
		return errors.New("format volume compose tidak valid")
	}
}

func validateComposeBindSource(svcName, source string) error {
	if source == "" {
		return nil
	}
	// Named volumes do not start with '/', '.', or '~'.
	if !strings.HasPrefix(source, "/") && !strings.HasPrefix(source, ".") && !strings.HasPrefix(source, "~") {
		return nil
	}
	if strings.ContainsRune(source, '\x00') || strings.Contains(source, "..") {
		return fmt.Errorf("service %s: volume traversal ditolak (%q)", svcName, source)
	}
	if !strings.HasPrefix(source, "/") {
		return fmt.Errorf("service %s: bind mount relatif ditolak (%q)", svcName, source)
	}
	clean := path.Clean(source)
	lower := strings.ToLower(clean)
	if strings.Contains(lower, "docker.sock") {
		return fmt.Errorf("service %s: mount docker.sock dilarang", svcName)
	}
	if clean == "/" {
		return fmt.Errorf("service %s: bind mount ke root host '/' dilarang", svcName)
	}
	for _, prefix := range sensitiveHostPrefixes {
		if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			return fmt.Errorf("service %s: bind mount ke jalur sensitif host %s dilarang", svcName, prefix)
		}
	}
	return nil
}

// ValidateComposePolicy rejects Compose configurations capable of escalating to host root
// before kidea-helper executes docker compose on behalf of kidead.
func ValidateComposePolicy(yamlContent string) error {
	if len(yamlContent) == 0 {
		return errors.New("berkas docker-compose.yml kosong")
	}
	if len(yamlContent) > MaxComposeYAMLBytes {
		return fmt.Errorf("ukuran docker-compose.yml melebihi batas %d byte", MaxComposeYAMLBytes)
	}
	var doc struct {
		Services map[string]struct {
			Privileged  bool                 `yaml:"privileged"`
			NetworkMode string               `yaml:"network_mode"`
			PID         string               `yaml:"pid"`
			IPC         string               `yaml:"ipc"`
			UTS         string               `yaml:"uts"`
			UsernsMode  string               `yaml:"userns_mode"`
			CapAdd      []string             `yaml:"cap_add"`
			Devices     []any                `yaml:"devices"`
			Volumes     []composeVolumeEntry `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(yamlContent), &doc); err != nil {
		return fmt.Errorf("gagal membaca docker-compose.yml: %w", err)
	}
	if len(doc.Services) == 0 {
		return errors.New("docker-compose.yml harus memiliki minimal satu service")
	}
	for name, svc := range doc.Services {
		if svc.Privileged {
			return fmt.Errorf("service %s: mode privileged dilarang", name)
		}
		netMode := strings.ToLower(strings.TrimSpace(svc.NetworkMode))
		if netMode == "host" || strings.HasPrefix(netMode, "container:") {
			return fmt.Errorf("service %s: network_mode %q dilarang", name, svc.NetworkMode)
		}
		for field, val := range map[string]string{
			"pid":         svc.PID,
			"ipc":         svc.IPC,
			"uts":         svc.UTS,
			"userns_mode": svc.UsernsMode,
		} {
			if strings.EqualFold(strings.TrimSpace(val), "host") {
				return fmt.Errorf("service %s: %s=host dilarang", name, field)
			}
		}
		for _, capName := range svc.CapAdd {
			normalized := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(capName)), "CAP_")
			if deniedComposeCaps[normalized] {
				return fmt.Errorf("service %s: cap_add %q dilarang", name, capName)
			}
		}
		if len(svc.Devices) > 0 {
			return fmt.Errorf("service %s: pemetaan devices host langsung dilarang", name)
		}
		for _, vol := range svc.Volumes {
			if err := validateComposeBindSource(name, vol.source); err != nil {
				return err
			}
		}
	}
	return nil
}
