// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPortConflicts_And_SuggestNextPort(t *testing.T) {
	// Real ephemeral TCP listener simulating an active host service blocking a port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busyHostPort := ln.Addr().(*net.TCPAddr).Port

	installed := []AppItem{
		{ID: "jellyfin", Name: "Jellyfin", Installed: true, Status: "running", Port: 8096},
	}

	ports := []PortSpec{
		{HostPort: 8088, ContainerPort: "80", Protocol: "tcp"},
		{HostPort: 8096, ContainerPort: "8096", Protocol: "tcp"},
		{HostPort: busyHostPort, ContainerPort: "9000", Protocol: "tcp"},
	}

	conflicts := CheckPortConflicts(ports, installed, "new-app", nil, func(port int, proto string) bool {
		return port == busyHostPort || port == 8089
	})
	if len(conflicts) != 3 {
		t.Fatalf("expected 3 conflicts, got %+v", conflicts)
	}
	if conflicts[0].Port != 8088 || conflicts[0].SuggestedPort != 8090 {
		// 8089 mocked busy -> suggested skips cleanly to 8090
		t.Fatalf("unexpected first conflict suggestion: %+v", conflicts[0])
	}
	if conflicts[1].Port != 8096 || !strings.Contains(conflicts[1].ConflictWith, "Jellyfin") {
		t.Fatalf("expected conflict with Jellyfin, got %+v", conflicts[1])
	}
	if conflicts[2].SuggestedPort == 0 || conflicts[2].SuggestedPort == busyHostPort {
		t.Fatalf("expected valid alternate port for busy host port, got %+v", conflicts[2])
	}

	// Self-ignore: editing installed app's own port must NOT flag conflict with itself
	selfConflicts := CheckPortConflicts(
		[]PortSpec{{HostPort: 8096, ContainerPort: "8096", Protocol: "tcp"}},
		installed,
		"jellyfin",
		nil,
		func(port int, proto string) bool { return false },
	)
	if len(selfConflicts) != 0 {
		t.Fatalf("expected 0 self conflicts, got %+v", selfConflicts)
	}
}

func TestRewriteComposePortsAndVolumes(t *testing.T) {
	raw := []byte(`
name: my-app
services:
  web:
    image: nginx:alpine
    ports:
      - "8088:80/tcp"
    volumes:
      - /DATA/AppData/$AppID/html:/usr/share/nginx/html
      - $APP_DATA_DIR/conf:/etc/nginx/conf.d:ro
    environment:
      TZ: UTC
x-kidea:
  main: web
  port_map: "8088"
`)
	appDataRoot := filepath.Join(t.TempDir(), "appdata")
	updated, resolvedPort, dirs, err := RewriteComposePortsAndVolumes(
		raw,
		"my-app",
		appDataRoot,
		map[int]int{8088: 8099},
		nil,
		nil,
		map[string]string{"TZ": "Asia/Jakarta", "PUID": "1000"},
	)
	if err != nil {
		t.Fatalf("RewriteComposePortsAndVolumes error: %v", err)
	}
	if resolvedPort != 8099 {
		t.Fatalf("expected resolvedPort 8099, got %d", resolvedPort)
	}
	yamlText := string(updated)
	if !strings.Contains(yamlText, "8099:80/tcp") {
		t.Fatalf("expected rewritten host port in YAML:\n%s", yamlText)
	}
	expectedPrefix := filepath.ToSlash(filepath.Join(appDataRoot, "my-app"))
	if !strings.Contains(yamlText, expectedPrefix+"/html:/usr/share/nginx/html") {
		t.Fatalf("expected normalized AppData html path %q in YAML:\n%s", expectedPrefix, yamlText)
	}
	if !strings.Contains(yamlText, expectedPrefix+"/conf:/etc/nginx/conf.d:ro") {
		t.Fatalf("expected normalized AppData conf path %q in YAML:\n%s", expectedPrefix, yamlText)
	}
	if len(dirs) < 3 {
		t.Fatalf("expected app root + 2 subdirs in dirsToCreate, got %v", dirs)
	}

	// Verify traversal in VolumeOverride is rejected cleanly
	if _, _, _, err := RewriteComposePortsAndVolumes(
		raw,
		"my-app",
		appDataRoot,
		nil,
		nil,
		[]VolumeOverride{{ContainerPath: "/etc/nginx/conf.d", HostPath: "../../etc/shadow"}},
		nil,
	); err == nil {
		t.Fatalf("expected traversal volume override error")
	}
}
