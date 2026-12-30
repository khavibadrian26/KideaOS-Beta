// SPDX-License-Identifier: Apache-2.0

//go:build linux

package helper

import (
	"context"
	"kidead/internal/helperproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeDockerScript(t *testing.T, logFile string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "docker")
	script := `#!/bin/sh
if [ -n "` + logFile + `" ]; then
  printf '%s\n' "$*" >> "` + logFile + `"
fi
if [ "$1" = "compose" ] && [ "$2" = "version" ]; then
  echo "Docker Compose version v2.29.0"
  exit 0
fi
if [ "$1" = "ps" ]; then
  printf 'demo-web-1\tnginx:1.27\trunning\tUp 2 hours\t0.0.0.0:8080->80/tcp, [::]:8080->80/tcp\tdemo-web\n'
  exit 0
fi
echo "FAKE_OK $*"
exit 0
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestLinuxExecutorAppDockerAndPolicy(t *testing.T) {
	appsDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "docker.log")
	fakeDocker := writeFakeDockerScript(t, logFile)

	execImpl := NewLinuxExecutorWithOptions(t.TempDir(), appsDir, false)
	execImpl.DockerPath = fakeDocker

	// Status parses Project & Ports and detects Compose.
	st, err := execImpl.AppDockerStatus(context.Background())
	if err != nil {
		t.Fatalf("AppDockerStatus err: %v", err)
	}
	if !st.DockerAvailable || !st.ComposeAvailable {
		t.Fatalf("expected docker & compose available, got %+v", st)
	}
	if len(st.Containers) != 1 || st.Containers[0].Project != "demo-web" || !strings.Contains(st.Containers[0].Ports, "8080->80/tcp") {
		t.Fatalf("unexpected container info: %+v", st.Containers)
	}

	// Safe compose stack with .env passes --project-name <appID> and --env-file.
	safeDir := filepath.Join(appsDir, "demo-web")
	if err := os.MkdirAll(safeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	safeYAML := "services:\n  web:\n    image: nginx:1.27\n    ports:\n      - \"8080:80\"\n"
	if err := os.WriteFile(filepath.Join(safeDir, "docker-compose.yml"), []byte(safeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(safeDir, ".env"), []byte("FOO=bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := execImpl.AppComposeExec(context.Background(), helperproto.AppComposeExecParams{
		AppID:         "demo-web",
		Operation:     helperproto.ComposeOpUp,
		RemoveOrphans: true,
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("expected safe compose up OK, res=%+v err=%v", res, err)
	}
	logRaw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logRaw)
	if !strings.Contains(logText, "--project-name demo-web ") {
		t.Fatalf("expected --project-name demo-web without kidea- prefix, got log:\n%s", logText)
	}
	if strings.Contains(logText, "--project-name kidea-demo-web") {
		t.Fatalf("must not use kidea- prefix in --project-name, got log:\n%s", logText)
	}
	if !strings.Contains(logText, "--env-file "+filepath.Join(safeDir, ".env")) {
		t.Fatalf("expected --env-file passed, got log:\n%s", logText)
	}

	// Dangerous stacks must be rejected before invoking docker.
	for name, badYAML := range map[string]string{
		"priv-app": "services:\n  a:\n    image: busybox\n    privileged: true\n",
		"sock-app": "services:\n  a:\n    image: busybox\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n",
	} {
		dir := filepath.Join(appsDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(badYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(logFile)
		if _, err := execImpl.AppComposeExec(context.Background(), helperproto.AppComposeExecParams{
			AppID:     name,
			Operation: helperproto.ComposeOpUp,
		}); err == nil {
			t.Fatalf("expected policy rejection for %s", name)
		}
		after, _ := os.ReadFile(logFile)
		if string(before) != string(after) {
			t.Fatalf("docker binary must NOT be executed for rejected app %s", name)
		}
	}

	// DisableDocker must disable status and reject compose execution.
	disabled := NewLinuxExecutorWithOptions(t.TempDir(), appsDir, true)
	disabled.DockerPath = fakeDocker
	dst, err := disabled.AppDockerStatus(context.Background())
	if err != nil || dst.DockerAvailable || dst.ComposeAvailable {
		t.Fatalf("expected disabled docker status, got st=%+v err=%v", dst, err)
	}
	if _, err := disabled.AppComposeExec(context.Background(), helperproto.AppComposeExecParams{
		AppID:     "demo-web",
		Operation: helperproto.ComposeOpStart,
	}); err == nil {
		t.Fatal("expected error from AppComposeExec when DisableDocker=true")
	}
}
