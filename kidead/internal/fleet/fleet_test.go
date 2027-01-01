// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"context"
	"encoding/json"
	"kidead/internal/system"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func sampleLocalMetrics() system.SystemMetrics {
	return system.SystemMetrics{
		Hostname:      "hub-utama",
		KernelVersion: "Linux 6.12.0",
		Arch:          "amd64",
		CPUPercent:    18.5,
		MemPercent:    42.0,
		HealthScore:   95,
		UptimeSeconds: 3600,
		Disks:         []system.DiskInfo{{MountPoint: "/", UsedPercent: 31.2}},
	}
}

func TestEnrollHeartbeatOfflineAndRecover(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)
	mgr.SetTimeouts(5*time.Second, 15*time.Second)

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return now }

	var events []StateChangeEvent
	mgr.SetStateChangeHandler(func(ev StateChangeEvent) {
		events = append(events, ev)
	})

	// Reject wrong hub token.
	if _, err := mgr.EnrollAgent("kidea_hub_wrong", EnrollRequest{Name: "srv-1"}, "10.0.0.2:1234"); err == nil {
		t.Fatal("expected invalid hub token to be rejected")
	}

	// Pre-register a node, then enroll matching hostname.
	pre := mgr.AddNode("srv-kantor-1", "Kantor Cabang A", "Production", "10.0.0.11", "Jakarta")
	enr1, err := mgr.EnrollAgent(mgr.HubToken(), EnrollRequest{
		Name:         "srv-kantor-1",
		OS:           "Debian 13",
		Arch:         "amd64",
		AgentVersion: "0.5.0-beta.1",
	}, "10.0.0.11:51000")
	if err != nil {
		t.Fatalf("enroll pre-registered node failed: %v", err)
	}
	if enr1.NodeID != pre.ID {
		t.Fatalf("expected enroll to reuse pre-registered id %s, got %s", pre.ID, enr1.NodeID)
	}

	// Verify plaintext per-node token is NEVER persisted to fleet.json.
	rawFleet, err := os.ReadFile(filepath.Join(dir, "fleet.json"))
	if err != nil {
		t.Fatalf("read fleet.json: %v", err)
	}
	if strings.Contains(string(rawFleet), enr1.AgentToken) {
		t.Fatal("plaintext agent token leaked into fleet.json")
	}

	// Auto-register a second node without pre-registering.
	enr2, err := mgr.EnrollAgent(mgr.HubToken(), EnrollRequest{
		Name:         "srv-cabang-2",
		ClientOrg:    "Cabang B",
		OS:           "Ubuntu 24.04",
		Arch:         "arm64",
		AgentVersion: "shell-1.0",
	}, "10.0.0.12:51001")
	if err != nil {
		t.Fatalf("auto-enroll node 2 failed: %v", err)
	}
	if enr2.NodeID == enr1.NodeID {
		t.Fatal("expected distinct node IDs")
	}

	// Send normal heartbeat for node 1 and high-CPU warning heartbeat for node 2.
	cpu1, mem1, disk1, cont1, lat1 := 24.3, 51.2, 40.0, 4, 8
	hb1, err := mgr.RecordHeartbeat(enr1.AgentToken, HeartbeatRequest{
		NodeID:      enr1.NodeID,
		CPUPercent:  &cpu1,
		MemPercent:  &mem1,
		DiskPercent: &disk1,
		Containers:  &cont1,
		LatencyMs:   &lat1,
	}, "10.0.0.11:51002")
	if err != nil || !hb1.OK || hb1.Status != "online" {
		t.Fatalf("unexpected hb1: %+v err=%v", hb1, err)
	}

	cpu2, mem2, disk2 := 92.4, 65.0, 48.0
	hb2, err := mgr.RecordHeartbeat(enr2.AgentToken, HeartbeatRequest{
		NodeID:      enr2.NodeID,
		CPUPercent:  &cpu2,
		MemPercent:  &mem2,
		DiskPercent: &disk2,
	}, "10.0.0.12:51003")
	if err != nil || hb2.Status != "warning" {
		t.Fatalf("expected warning status for high CPU, got %+v err=%v", hb2, err)
	}

	// Advance clock by 20s (> 15s offlineAfter): node 1 keeps heartbeating, node 2 goes offline.
	now = now.Add(10 * time.Second)
	if _, err := mgr.RecordHeartbeat(enr1.AgentToken, HeartbeatRequest{NodeID: enr1.NodeID, CPUPercent: &cpu1}, "10.0.0.11:51004"); err != nil {
		t.Fatalf("keepalive hb1 failed: %v", err)
	}
	now = now.Add(10 * time.Second) // 20s since node 2's last heartbeat, 10s since node 1's
	swept := mgr.SweepOffline(now)
	if len(swept) != 1 || swept[0].NodeID != enr2.NodeID || swept[0].NewStatus != "offline" {
		t.Fatalf("expected only node 2 to sweep offline, got %+v", swept)
	}
	// Second sweep must not duplicate offline event.
	if dup := mgr.SweepOffline(now.Add(5 * time.Second)); len(dup) != 0 {
		t.Fatalf("expected no duplicate offline sweep events, got %+v", dup)
	}

	nodes := mgr.ListNodes(sampleLocalMetrics(), 2)
	sum := SummarizeNodes(nodes)
	if sum.Total != 3 || sum.Online != 2 || sum.Offline != 1 {
		t.Fatalf("unexpected summary after node 2 outage: %+v (nodes=%+v)", sum, nodes)
	}

	// Node 2 recovers with healthy CPU.
	now = now.Add(5 * time.Second)
	cpu2Normal := 22.0
	hb2Rec, err := mgr.RecordHeartbeat(enr2.AgentToken, HeartbeatRequest{
		NodeID:     enr2.NodeID,
		CPUPercent: &cpu2Normal,
		MemPercent: &mem2,
	}, "10.0.0.12:51009")
	if err != nil || !hb2Rec.Recovered || hb2Rec.Status != "online" {
		t.Fatalf("expected node 2 recovery, got %+v err=%v", hb2Rec, err)
	}

	// Verify persistence reloads hashed tokens properly.
	reloaded := NewManager(dir)
	reloaded.SetTimeouts(5*time.Second, 15*time.Second)
	reloaded.nowFn = func() time.Time { return now }
	if _, err := reloaded.RecordHeartbeat(enr1.AgentToken, HeartbeatRequest{NodeID: enr1.NodeID}, "10.0.0.11:51010"); err != nil {
		t.Fatalf("expected persisted per-node token to keep working after reload: %v", err)
	}
}

func TestRotateTokenAndRemoveNodeRevocation(t *testing.T) {
	mgr := NewManager(t.TempDir())
	oldHubTok := mgr.HubToken()

	enr, err := mgr.EnrollAgent(oldHubTok, EnrollRequest{Name: "node-persist"}, "10.0.0.5:1111")
	if err != nil {
		t.Fatalf("enroll failed: %v", err)
	}

	newHubTok := mgr.RotateToken()
	if newHubTok == oldHubTok {
		t.Fatal("rotated token must differ")
	}
	if _, err := mgr.EnrollAgent(oldHubTok, EnrollRequest{Name: "node-stale"}, "10.0.0.6:1111"); err == nil {
		t.Fatal("old hub token should be rejected after rotation")
	}
	if _, err := mgr.RecordHeartbeat(enr.AgentToken, HeartbeatRequest{NodeID: enr.NodeID}, "10.0.0.5:1112"); err != nil {
		t.Fatalf("existing enrolled node must continue heartbeating after hub token rotation: %v", err)
	}

	// Removing node immediately revokes its agent token.
	if err := mgr.RemoveNode(enr.NodeID); err != nil {
		t.Fatalf("remove node failed: %v", err)
	}
	if _, err := mgr.RecordHeartbeat(enr.AgentToken, HeartbeatRequest{NodeID: enr.NodeID}, "10.0.0.5:1113"); err == nil {
		t.Fatal("expected heartbeat from removed node to fail with unauthorized")
	}
}

// TestTwoLiveNodesOnlineOfflineRecover proves two real live Fleet agents reporting online,
// one going offline when stopped, and automatically recovering online when restarted.
func TestTwoLiveNodesOnlineOfflineRecover(t *testing.T) {
	hubDir := t.TempDir()
	mgr := NewManager(hubDir)
	mgr.SetTimeouts(120*time.Millisecond, 420*time.Millisecond)

	var (
		evMu   sync.Mutex
		events []StateChangeEvent
	)
	mgr.SetStateChangeHandler(func(ev StateChangeEvent) {
		evMu.Lock()
		events = append(events, ev)
		evMu.Unlock()
	})

	monitorCtx, monitorCancel := context.WithCancel(context.Background())
	defer monitorCancel()
	mgr.StartMonitor(monitorCtx, 80*time.Millisecond)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/fleet/agent/enroll", func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var req EnrollRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		resp, err := mgr.EnrollAgent(tok, req, r.RemoteAddr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/api/fleet/agent/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var req HeartbeatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		resp, err := mgr.RecordHeartbeat(tok, req, r.RemoteAddr)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(resp)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	makeMetrics := func(host string, cpu, mem, disk float64) func() system.SystemMetrics {
		return func() system.SystemMetrics {
			return system.SystemMetrics{
				Hostname:      host,
				KernelVersion: "Linux 6.12.0-test",
				Arch:          "amd64",
				CPUPercent:    cpu,
				MemPercent:    mem,
				HealthScore:   96,
				UptimeSeconds: 1200,
				Disks:         []system.DiskInfo{{MountPoint: "/", UsedPercent: disk}},
			}
		}
	}

	alphaState := filepath.Join(t.TempDir(), "alpha.json")
	betaState := filepath.Join(t.TempDir(), "beta.json")

	alpha, err := NewAgent(AgentConfig{
		HubURL:       srv.URL,
		EnrollToken:  mgr.HubToken(),
		NodeName:     "node-alpha",
		ClientOrg:    "Kantor Pusat",
		Region:       "Jakarta",
		Interval:     120 * time.Millisecond,
		StateFile:    alphaState,
		MetricsFn:    makeMetrics("node-alpha", 15.0, 32.0, 28.0),
		ContainersFn: func() int { return 3 },
	})
	if err != nil {
		t.Fatalf("new alpha agent: %v", err)
	}
	beta, err := NewAgent(AgentConfig{
		HubURL:       srv.URL,
		EnrollToken:  mgr.HubToken(),
		NodeName:     "node-beta",
		ClientOrg:    "Cabang Surabaya",
		Region:       "Surabaya",
		Interval:     120 * time.Millisecond,
		StateFile:    betaState,
		MetricsFn:    makeMetrics("node-beta", 27.5, 44.0, 35.0),
		ContainersFn: func() int { return 2 },
	})
	if err != nil {
		t.Fatalf("new beta agent: %v", err)
	}

	alphaCtx, alphaCancel := context.WithCancel(context.Background())
	defer alphaCancel()
	go func() { _ = alpha.Run(alphaCtx) }()

	betaCtx, betaCancel := context.WithCancel(context.Background())
	go func() { _ = beta.Run(betaCtx) }()

	waitFor := func(desc string, timeout time.Duration, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for: %s (nodes=%+v)", desc, mgr.ListNodes(sampleLocalMetrics(), 1))
	}

	findNode := func(name string) (ServerNode, bool) {
		for _, n := range mgr.ListNodes(sampleLocalMetrics(), 1) {
			if n.Name == name {
				return n, true
			}
		}
		return ServerNode{}, false
	}

	// Phase 1: both real nodes online with telemetry.
	waitFor("both node-alpha and node-beta online with metrics", 3*time.Second, func() bool {
		a, okA := findNode("node-alpha")
		b, okB := findNode("node-beta")
		return okA && okB &&
			a.Status == "online" && a.CPUPercent != nil && *a.CPUPercent == 15.0 &&
			b.Status == "online" && b.CPUPercent != nil && *b.CPUPercent == 27.5
	})

	// Phase 2: stop node-beta -> must transition to offline (including background monitor event) while node-alpha stays online.
	betaCancel()
	waitFor("node-beta transitions to offline and emits offline event while node-alpha remains online", 3*time.Second, func() bool {
		a, okA := findNode("node-alpha")
		b, okB := findNode("node-beta")
		evMu.Lock()
		emittedOffline := false
		for _, ev := range events {
			if ev.NodeName == "node-beta" && ev.NewStatus == "offline" {
				emittedOffline = true
				break
			}
		}
		evMu.Unlock()
		return okA && okB && a.Status == "online" && b.Status == "offline" && !b.AgentConnected && emittedOffline
	})

	// Phase 3: restart node-beta using ONLY persisted state file (no enrollment token needed!) -> recovers online.
	betaRestarted, err := NewAgent(AgentConfig{
		HubURL:       srv.URL,
		NodeName:     "node-beta",
		Interval:     120 * time.Millisecond,
		StateFile:    betaState,
		MetricsFn:    makeMetrics("node-beta", 19.0, 41.0, 35.0),
		ContainersFn: func() int { return 2 },
	})
	if err != nil {
		t.Fatalf("restart beta agent: %v", err)
	}
	betaCtx2, betaCancel2 := context.WithCancel(context.Background())
	defer betaCancel2()
	go func() { _ = betaRestarted.Run(betaCtx2) }()

	waitFor("node-beta recovers to online with updated metrics", 3*time.Second, func() bool {
		b, okB := findNode("node-beta")
		return okB && b.Status == "online" && b.AgentConnected && b.CPUPercent != nil && *b.CPUPercent == 19.0
	})

	evMu.Lock()
	sawOffline := false
	sawRecovered := false
	for _, ev := range events {
		if ev.NodeName == "node-beta" && ev.NewStatus == "offline" {
			sawOffline = true
		}
		if ev.NodeName == "node-beta" && ev.Recovered && ev.NewStatus == "online" {
			sawRecovered = true
		}
	}
	evMu.Unlock()

	if !sawOffline || !sawRecovered {
		t.Fatalf("expected offline and recovered events for node-beta; sawOffline=%v sawRecovered=%v events=%+v", sawOffline, sawRecovered, events)
	}
}
