// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"kidead/internal/system"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type ServerNode struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	ClientOrg      string   `json:"clientOrg"`
	Role           string   `json:"role"` // Hub (Local), Production, Client Node, Staging
	IPAddress      string   `json:"ipAddress"`
	OS             string   `json:"os"`
	Status         string   `json:"status"` // online, warning, offline, pending
	CPUPercent     *float64 `json:"cpuPercent"`
	MemPercent     *float64 `json:"memPercent"`
	DiskPercent    *float64 `json:"diskPercent"`
	Containers     *int     `json:"containers"`
	LatencyMs      *int     `json:"latencyMs"`
	IsLocal        bool     `json:"isLocal"`
	AgentConnected bool     `json:"agentConnected"`
	LastSeen       string   `json:"lastSeen"`
	Region         string   `json:"region"`
}

type persistedFleet struct {
	Token   string       `json:"token"`
	Remotes []ServerNode `json:"remotes"`
}

type Manager struct {
	mu       sync.RWMutex
	filePath string
	remotes  []ServerNode
	token    string
}

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "kidea_hub_" + hex.EncodeToString(b)
}

func NewManager(dataDir string) *Manager {
	m := &Manager{
		filePath: filepath.Join(dataDir, "fleet.json"),
		token:    generateToken(),
		remotes:  []ServerNode{},
	}
	m.load()
	return m
}

func (m *Manager) load() {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		m.saveLocked()
		return
	}
	var pf persistedFleet
	if err := json.Unmarshal(data, &pf); err == nil {
		if pf.Token != "" {
			m.token = pf.Token
		}
		if pf.Remotes != nil {
			m.remotes = pf.Remotes
		}
	}
}

func (m *Manager) saveLocked() {
	pf := persistedFleet{
		Token:   m.token,
		Remotes: m.remotes,
	}
	data, err := json.MarshalIndent(pf, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.filePath, data, 0o600)
	}
}

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }

func (m *Manager) ListNodes(localMetrics system.SystemMetrics, runningApps int) []ServerNode {
	diskPct := 0.0
	if len(localMetrics.Disks) > 0 {
		diskPct = math.Round(localMetrics.Disks[0].UsedPercent*10) / 10
	}
	localStatus := "online"
	if localMetrics.HealthScore < 75 {
		localStatus = "warning"
	}

	localNode := ServerNode{
		ID:             "node-local-hub",
		Name:           localMetrics.Hostname,
		ClientOrg:      "Primary KIDEA Hub",
		Role:           "Hub (Local)",
		IPAddress:      "127.0.0.1",
		OS:             localMetrics.KernelVersion,
		Status:         localStatus,
		CPUPercent:     floatPtr(localMetrics.CPUPercent),
		MemPercent:     floatPtr(localMetrics.MemPercent),
		DiskPercent:    floatPtr(diskPct),
		Containers:     intPtr(runningApps),
		LatencyMs:      intPtr(0),
		IsLocal:        true,
		AgentConnected: true,
		LastSeen:       "Live",
		Region:         "Local Host",
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ServerNode, 0, len(m.remotes)+1)
	out = append(out, localNode)
	out = append(out, m.remotes...)
	return out
}

func (m *Manager) AddNode(name, clientOrg, role, ip, region string) ServerNode {
	m.mu.Lock()
	defer m.mu.Unlock()
	if role == "" {
		role = "Client Node"
	}
	if region == "" {
		region = "Custom Network"
	}
	node := ServerNode{
		ID:             fmt.Sprintf("node-%d", time.Now().UnixNano()),
		Name:           name,
		ClientOrg:      clientOrg,
		Role:           role,
		IPAddress:      ip,
		OS:             "KIDEA Agent (Not Connected)",
		Status:         "pending",
		CPUPercent:     nil,
		MemPercent:     nil,
		DiskPercent:    nil,
		Containers:     nil,
		LatencyMs:      nil,
		IsLocal:        false,
		AgentConnected: false,
		LastSeen:       "Awaiting agent handshake",
		Region:         region,
	}
	m.remotes = append(m.remotes, node)
	m.saveLocked()
	return node
}

func (m *Manager) RemoveNode(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.remotes {
		if m.remotes[i].ID == id {
			m.remotes = append(m.remotes[:i], m.remotes[i+1:]...)
			m.saveLocked()
			return nil
		}
	}
	return fmt.Errorf("node not found or cannot delete local hub")
}

func (m *Manager) EnrollCommand(hubURL string) string {
	m.mu.RLock()
	tok := m.token
	m.mu.RUnlock()
	return fmt.Sprintf("curl -sSL %s/api/fleet/install-agent.sh | sudo sh -s -- --hub %s --token %s", hubURL, hubURL, tok)
}
