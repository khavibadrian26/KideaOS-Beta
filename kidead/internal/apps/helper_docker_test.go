// SPDX-License-Identifier: Apache-2.0

package apps

import (
	"context"
	"errors"
	"kidead/internal/helperproto"
	"sync"
	"testing"
)

type mockDockerHelper struct {
	mu       sync.Mutex
	status   helperproto.AppDockerStatusData
	statusEr error
	execErr  error
	execRes  helperproto.AppComposeExecResult
	calls    []helperproto.AppComposeExecParams
}

func (m *mockDockerHelper) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status, m.statusEr
}

func (m *mockDockerHelper) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, params)
	if m.execErr != nil {
		return helperproto.AppComposeExecResult{AppID: params.AppID, Operation: params.Operation, ExitCode: 1}, m.execErr
	}
	res := m.execRes
	res.AppID = params.AppID
	res.Operation = params.Operation
	return res, nil
}

func TestStoreDelegatesDockerThroughHelperWithoutLocalDocker(t *testing.T) {
	dataDir := t.TempDir()
	// dockerActive=false simulates kidea-svc without docker group / composeBin == nil.
	store := NewStore(dataDir, false, nil)
	if store.dockerActive || len(store.composeBin) != 0 {
		t.Fatalf("expected store initialized without local docker, active=%v bin=%v", store.dockerActive, store.composeBin)
	}

	mock := &mockDockerHelper{
		status: helperproto.AppDockerStatusData{
			DockerAvailable:  true,
			ComposeAvailable: true,
			Containers: []helperproto.DockerContainerInfo{
				{
					Name:    "uptime-kuma-1",
					Project: "uptime-kuma",
					State:   "running",
					Ports:   "0.0.0.0:3001->3001/tcp, [::]:3001->3001/tcp",
				},
				{
					Name:    "gitea-1",
					Project: "gitea",
					State:   "exited",
				},
			},
		},
		execRes: helperproto.AppComposeExecResult{ExitCode: 0, Output: "ok line 1\nok line 2\n"},
	}

	if !store.SetHelperClient(mock) {
		t.Fatal("expected SetHelperClient to enable isolated helper docker mode")
	}

	// Install / Start / Stop / Restart / Logs / Uninstall all go through mock helper.
	if _, err := store.Action("uptime-kuma", "install"); err != nil {
		t.Fatalf("install via helper failed: %v", err)
	}
	if _, err := store.Action("uptime-kuma", "stop"); err != nil {
		t.Fatalf("stop via helper failed: %v", err)
	}
	if _, err := store.Action("uptime-kuma", "start"); err != nil {
		t.Fatalf("start via helper failed: %v", err)
	}
	if _, err := store.Action("uptime-kuma", "restart"); err != nil {
		t.Fatalf("restart via helper failed: %v", err)
	}
	logs, err := store.GetLogs("uptime-kuma")
	if err != nil || len(logs) != 2 || logs[0] != "ok line 1" {
		t.Fatalf("unexpected GetLogs via helper: logs=%v err=%v", logs, err)
	}

	// List() reflects container states returned by helper.
	items := store.List()
	foundKuma := false
	for _, it := range items {
		if it.ID == "uptime-kuma" {
			foundKuma = true
			if it.Status != "running" {
				t.Fatalf("expected uptime-kuma running from helper status, got %q", it.Status)
			}
		}
	}
	if !foundKuma {
		t.Fatal("uptime-kuma missing from List()")
	}

	// Preflight detects published host port conflict reported by helper.
	pre, err := store.Preflight(context.Background(), PreflightRequest{
		ID:          "other-app",
		ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - \"3001:80\"\n",
	})
	if err != nil {
		t.Fatalf("Preflight err: %v", err)
	}
	if len(pre.Conflicts) == 0 || pre.Conflicts[0].Port != 3001 {
		t.Fatalf("expected port 3001 conflict from helper status, got %+v", pre.Conflicts)
	}

	// Uninstall passes removeVolumes & removeOrphans properly.
	if _, err := store.ActionWithOptions("uptime-kuma", "uninstall", true); err != nil {
		t.Fatalf("uninstall via helper failed: %v", err)
	}

	mock.mu.Lock()
	calls := append([]helperproto.AppComposeExecParams(nil), mock.calls...)
	mock.mu.Unlock()

	wantOps := []string{"pull", "up", "stop", "up", "restart", "logs", "down"}
	if len(calls) != len(wantOps) {
		t.Fatalf("expected %d helper compose calls, got %d: %+v", len(wantOps), len(calls), calls)
	}
	for i, op := range wantOps {
		if calls[i].Operation != op || calls[i].AppID != "uptime-kuma" {
			t.Fatalf("call[%d] mismatch: got %+v want op=%s", i, calls[i], op)
		}
	}
	if !calls[1].RemoveOrphans {
		t.Fatalf("expected install up call RemoveOrphans=true, got %+v", calls[1])
	}
	if calls[5].TailLines != 50 {
		t.Fatalf("expected GetLogs TailLines=50, got %+v", calls[5])
	}
	if !calls[6].RemoveVolumes || !calls[6].RemoveOrphans {
		t.Fatalf("expected uninstall(deleteData=true) RemoveVolumes=true RemoveOrphans=true, got %+v", calls[6])
	}

	// Policy rejection error from helper must propagate and NOT fall back to local docker.
	mock.mu.Lock()
	mock.execErr = errors.New("kebijakan keamanan Compose ditolak: privileged dilarang")
	mock.mu.Unlock()
	if _, err := store.runCompose(dataDir+"/apps/uptime-kuma/docker-compose.yml", 0, "up", "-d"); err == nil {
		t.Fatal("expected policy error propagated from helper")
	}
}
