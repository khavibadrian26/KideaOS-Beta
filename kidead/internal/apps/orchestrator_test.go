// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSafeAppDataPath_Guards(t *testing.T) {
	root := filepath.Join(t.TempDir(), "appdata")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	okPath, err := SafeAppDataPath(root, "uptime-kuma")
	if err != nil {
		t.Fatalf("expected valid path, got %v", err)
	}
	if okPath != filepath.Join(root, "uptime-kuma") {
		t.Fatalf("unexpected resolved path: %s", okPath)
	}

	invalidIDs := []string{"", ".", "..", "../etc", "a/b", `a\b`, "Uppercase", "bad id"}
	for _, bad := range invalidIDs {
		if _, err := SafeAppDataPath(root, bad); err == nil {
			t.Fatalf("expected error for invalid app id %q", bad)
		}
	}
}

func TestPullTimeout_FlexibleDefaultAndOverride(t *testing.T) {
	t.Setenv("KIDEA_DOCKER_PULL_TIMEOUT", "")
	if got := pullTimeout(); got != 30*time.Minute {
		t.Fatalf("expected default pullTimeout 30m, got %v", got)
	}
	t.Setenv("KIDEA_DOCKER_PULL_TIMEOUT", "45m")
	if got := pullTimeout("ollama/ollama:0.40.22"); got != 45*time.Minute {
		t.Fatalf("large image must respect configured timeout, got %v", got)
	}
	if got := pullTimeout(); got != 45*time.Minute {
		t.Fatalf("expected env pullTimeout 45m, got %v", got)
	}
}

func TestResolveSystemEnv_And_WriteEnvFile(t *testing.T) {
	t.Setenv("KIDEA_PUID", "1024")
	t.Setenv("KIDEA_PGID", "1024")
	t.Setenv("TZ", "Asia/Jakarta")

	root := filepath.Join(t.TempDir(), "appdata")
	env := ResolveSystemEnv("immich", root)
	if env["PUID"] != "1024" || env["PGID"] != "1024" || env["TZ"] != "Asia/Jakarta" || env["AppID"] != "immich" {
		t.Fatalf("unexpected ResolveSystemEnv: %+v", env)
	}
	if !strings.HasSuffix(env["APP_DATA_DIR"], "/immich") {
		t.Fatalf("expected APP_DATA_DIR to end in /immich, got %q", env["APP_DATA_DIR"])
	}

	stackDir := filepath.Join(t.TempDir(), "stack")
	envPath, err := writeStackEnvFile(stackDir, env)
	if err != nil {
		t.Fatalf("writeStackEnvFile failed: %v", err)
	}
	raw, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "PUID=1024\n") || !strings.Contains(string(raw), "TZ=Asia/Jakarta\n") {
		t.Fatalf("unexpected .env content:\n%s", string(raw))
	}
}

func TestJobManager_ReplayAndLiveSubscribers(t *testing.T) {
	jm := NewJobManager()
	snap := jm.StartJob("jellyfin", "install")
	jm.Publish(snap.JobID, AppJobEvent{Phase: "pull", Percent: 30, Message: "Pulling..."})

	history, ch, done, unsub, ok := jm.Subscribe(snap.JobID)
	if !ok || done || len(history) != 1 {
		t.Fatalf("unexpected subscribe state: ok=%v done=%v history=%d", ok, done, len(history))
	}
	defer unsub()

	jm.Publish(snap.JobID, AppJobEvent{Phase: "done", Percent: 100, Status: "done", ResolvedPort: 8096, Message: "Ready"})

	ev, open := <-ch
	if !open || ev.Status != "done" || ev.ResolvedPort != 8096 {
		t.Fatalf("expected terminal event over live channel, got open=%v ev=%+v", open, ev)
	}
	// Late subscriber receives full history and done=true immediately
	hist2, _, done2, _, ok2 := jm.Subscribe(snap.JobID)
	if !ok2 || !done2 || len(hist2) != 2 {
		t.Fatalf("expected late replay with done=true and 2 events, got ok=%v done=%v len=%d", ok2, done2, len(hist2))
	}
}

func TestValidateCustomApp_PreValidationZeroSideEffects(t *testing.T) {
	tmp := t.TempDir()
	s := NewStore(tmp, false, func(string, string, string) {})

	badCases := []struct {
		name string
		req  CustomAppRequest
	}{
		{name: "empty", req: CustomAppRequest{}},
		{name: "bad-yaml", req: CustomAppRequest{ID: "badapp", ComposeYAML: "services:\n  [broken"}},
		{name: "missing-services", req: CustomAppRequest{ID: "nosvc", ComposeYAML: "version: '3'\n"}},
		{name: "missing-image", req: CustomAppRequest{ID: "noimg", ComposeYAML: "services:\n  web:\n    ports:\n      - '8100:80'\n"}},
		{name: "id-traversal", req: CustomAppRequest{ID: "../escape", Image: "nginx:alpine"}},
		{name: "vol-traversal", req: CustomAppRequest{
			ID: "badvol",
			ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n    volumes:\n      - ../../etc:/host\n",
		}},
	}
	for _, tc := range badCases {
		if _, _, err := s.ValidateCustomApp(tc.req); !errors.Is(err, ErrInvalidCustomApp) {
			t.Fatalf("%s: expected ErrInvalidCustomApp, got %v", tc.name, err)
		}
	}

	// Ensure NO stack directory was created for rejected IDs
	for _, id := range []string{"badapp", "nosvc", "noimg", "badvol"} {
		if _, err := os.Stat(filepath.Join(s.dataDir, id)); !os.IsNotExist(err) {
			t.Fatalf("unexpected directory created during invalid pre-validation for %s", id)
		}
	}

	// Simulate already-installed app -> ErrAlreadyInstalled
	s.mu.Lock()
	s.state["existing-app"] = AppItem{ID: "existing-app", Name: "Existing", Installed: true, Status: "running", Custom: true}
	s.mu.Unlock()
	if _, _, err := s.ValidateCustomApp(CustomAppRequest{
		ID:    "existing-app",
		Image: "nginx:alpine",
	}); !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("expected ErrAlreadyInstalled, got %v", err)
	}

	// Valid form request builds valid x-kidea Compose YAML
	item, rawYAML, err := s.ValidateCustomApp(CustomAppRequest{
		ID:    "my-dash",
		Name:  "My Dashboard",
		Image: "nginx:alpine",
		Ports: []PortSpec{{HostPort: 8181, ContainerPort: "80", Protocol: "tcp"}},
	})
	if err != nil {
		t.Fatalf("valid form CustomApp failed: %v", err)
	}
	if !item.Custom || item.TrustTier != "custom" || item.Port != 8181 || !strings.Contains(string(rawYAML), "x-kidea:") {
		t.Fatalf("unexpected validated custom app: item=%+v yaml=\n%s", item, string(rawYAML))
	}
}

func TestSafeByDefaultUninstall_PreservesAndPurgesStrictly(t *testing.T) {
	tmp := t.TempDir()
	s := NewStore(tmp, false, func(string, string, string) {})

	appDir := filepath.Join(s.appDataDir, "demo-app")
	siblingDir := filepath.Join(s.appDataDir, "other-app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(siblingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(appDir, "data.db")
	keepSibling := filepath.Join(siblingDir, "keep.txt")
	_ = os.WriteFile(marker, []byte("keep-me"), 0o644)
	_ = os.WriteFile(keepSibling, []byte("untouched"), 0o644)

	s.mu.Lock()
	s.state["demo-app"] = AppItem{
		ID: "demo-app", Name: "Demo App", Installed: true, Status: "running", Custom: true,
	}
	s.mu.Unlock()

	// Default deleteData=false MUST keep marker file on disk
	if _, err := s.uninstallInternal("demo-app", false, true); err != nil {
		t.Fatalf("uninstall deleteData=false failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected AppData marker preserved when deleteData=false: %v", err)
	}

	// Re-mark installed, then uninstall with deleteData=true MUST remove ONLY demo-app
	s.mu.Lock()
	s.state["demo-app"] = AppItem{
		ID: "demo-app", Name: "Demo App", Installed: true, Status: "running", Custom: true,
	}
	s.mu.Unlock()
	if _, err := s.uninstallInternal("demo-app", true, true); err != nil {
		t.Fatalf("uninstall deleteData=true failed: %v", err)
	}
	if _, err := os.Stat(appDir); !os.IsNotExist(err) {
		t.Fatalf("expected %s deleted when deleteData=true", appDir)
	}
	if _, err := os.Stat(keepSibling); err != nil {
		t.Fatalf("sibling AppData must remain untouched: %v", err)
	}
}
