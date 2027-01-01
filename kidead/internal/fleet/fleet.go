// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/buildinfo"
	"kidead/internal/system"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultHeartbeatInterval = 15 * time.Second
	DefaultOfflineAfter      = 45 * time.Second
	MinHeartbeatIntervalSec  = 5
	MaxHeartbeatIntervalSec  = 300
	MaxOfflineAfterSec       = 1800
	maxFleetEvents           = 50
	defaultSaveDebounce      = 30 * time.Second
)

var (
	ErrUnauthorized   = errors.New("token agen atau hub tidak valid")
	ErrNodeNotFound   = errors.New("node tidak ditemukan atau tidak bisa menghapus hub lokal")
	ErrInvalidRequest = errors.New("permintaan fleet tidak valid")
)

type ServerNode struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	ClientOrg       string     `json:"clientOrg"`
	Role            string     `json:"role"` // Hub (Local), Production, Client Node, Staging
	IPAddress       string     `json:"ipAddress"`
	OS              string     `json:"os"`
	Arch            string     `json:"arch,omitempty"`
	AgentVersion    string     `json:"agentVersion,omitempty"`
	Status          string     `json:"status"` // online, warning, offline, pending
	CPUPercent      *float64   `json:"cpuPercent"`
	MemPercent      *float64   `json:"memPercent"`
	DiskPercent     *float64   `json:"diskPercent"`
	Containers      *int       `json:"containers"`
	LatencyMs       *int       `json:"latencyMs"`
	UptimeSec       *uint64    `json:"uptimeSec,omitempty"`
	HealthScore     *int       `json:"healthScore,omitempty"`
	IsLocal         bool       `json:"isLocal"`
	AgentConnected  bool       `json:"agentConnected"`
	LastSeen        string     `json:"lastSeen"`
	LastHeartbeatAt *time.Time `json:"lastHeartbeatAt,omitempty"`
	Region          string     `json:"region"`
	TokenHint       string     `json:"tokenHint,omitempty"`
}

type FleetSummary struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Warning int `json:"warning"`
	Offline int `json:"offline"`
	Pending int `json:"pending"`
}

type EnrollCommands struct {
	Linux   string `json:"linux"`
	MacOS   string `json:"macos"`
	Windows string `json:"windows"`
}

type FleetEvent struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	NodeID    string `json:"nodeId,omitempty"`
	NodeName  string `json:"nodeName,omitempty"`
	Type      string `json:"type"` // enrolled, online, warning, offline, recovered, revoked, rotated, updated, removed
	Message   string `json:"message"`
}

type PingResult struct {
	NodeID    string `json:"nodeId"`
	NodeName  string `json:"nodeName"`
	IPAddress string `json:"ipAddress"`
	Reachable bool   `json:"reachable"`
	Port      int    `json:"port,omitempty"`
	LatencyMs int    `json:"latencyMs"`
	Message   string `json:"message"`
}

type EnrollRequest struct {
	NodeID       string `json:"nodeId,omitempty"`
	Name         string `json:"name"`
	ClientOrg    string `json:"clientOrg,omitempty"`
	Role         string `json:"role,omitempty"`
	IPAddress    string `json:"ipAddress,omitempty"`
	Region       string `json:"region,omitempty"`
	OS           string `json:"os,omitempty"`
	Arch         string `json:"arch,omitempty"`
	AgentVersion string `json:"agentVersion,omitempty"`
}

type EnrollResponse struct {
	NodeID               string `json:"nodeId"`
	Name                 string `json:"name"`
	AgentToken           string `json:"agentToken"`
	HeartbeatIntervalSec int    `json:"heartbeatIntervalSec"`
	OfflineAfterSec      int    `json:"offlineAfterSec"`
	HubVersion           string `json:"hubVersion"`
}

type HeartbeatRequest struct {
	NodeID       string   `json:"nodeId,omitempty"`
	Name         string   `json:"name,omitempty"`
	IPAddress    string   `json:"ipAddress,omitempty"`
	OS           string   `json:"os,omitempty"`
	Arch         string   `json:"arch,omitempty"`
	AgentVersion string   `json:"agentVersion,omitempty"`
	CPUPercent   *float64 `json:"cpuPercent,omitempty"`
	MemPercent   *float64 `json:"memPercent,omitempty"`
	DiskPercent  *float64 `json:"diskPercent,omitempty"`
	Containers   *int     `json:"containers,omitempty"`
	LatencyMs    *int     `json:"latencyMs,omitempty"`
	UptimeSec    *uint64  `json:"uptimeSec,omitempty"`
	HealthScore  *int     `json:"healthScore,omitempty"`
}

type HeartbeatResponse struct {
	OK               bool   `json:"ok"`
	NodeID           string `json:"nodeId"`
	Status           string `json:"status"`
	Recovered        bool   `json:"recovered,omitempty"`
	NextHeartbeatSec int    `json:"nextHeartbeatSec"`
	ServerTime       string `json:"serverTime"`
}

type StateChangeEvent struct {
	NodeID     string
	NodeName   string
	PrevStatus string
	NewStatus  string
	Recovered  bool
	At         time.Time
}

type remoteRecord struct {
	Node           ServerNode `json:"node"`
	AgentTokenHash string     `json:"agentTokenHash,omitempty"`
}

type persistedFleet struct {
	Version              int            `json:"version,omitempty"`
	Token                string         `json:"token"`
	HeartbeatIntervalSec int            `json:"heartbeatIntervalSec,omitempty"`
	OfflineAfterSec      int            `json:"offlineAfterSec,omitempty"`
	Remotes              []ServerNode   `json:"remotes,omitempty"` // legacy v1 field
	Records              []remoteRecord `json:"records,omitempty"` // v2 field with hashed per-node tokens
	Events               []FleetEvent   `json:"events,omitempty"`
}

type Manager struct {
	mu                sync.RWMutex
	filePath          string
	records           []remoteRecord
	events            []FleetEvent
	token             string
	heartbeatInterval time.Duration
	offlineAfter      time.Duration
	saveDebounce      time.Duration
	lastSaved         time.Time
	nowFn             func() time.Time
	onStateChange     func(StateChangeEvent)
}

func generateRandomToken(prefix string) string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func tokenHint(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) <= 4 {
		return ""
	}
	return "••••" + s[len(s)-4:]
}

func constantTimeEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func NewManager(dataDir string) *Manager {
	m := &Manager{
		filePath:          filepath.Join(dataDir, "fleet.json"),
		token:             generateRandomToken("kidea_hub_"),
		records:           []remoteRecord{},
		events:            []FleetEvent{},
		heartbeatInterval: DefaultHeartbeatInterval,
		offlineAfter:      DefaultOfflineAfter,
		saveDebounce:      defaultSaveDebounce,
		nowFn:             time.Now,
	}
	m.load()
	return m
}

func (m *Manager) SetTimeouts(heartbeatInterval, offlineAfter time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if heartbeatInterval > 0 {
		m.heartbeatInterval = heartbeatInterval
	}
	if offlineAfter > 0 {
		m.offlineAfter = offlineAfter
	}
}

func (m *Manager) UpdateSettings(heartbeatSec, offlineAfterSec int) (int, int, error) {
	if heartbeatSec < MinHeartbeatIntervalSec || heartbeatSec > MaxHeartbeatIntervalSec {
		return 0, 0, fmt.Errorf("%w: interval heartbeat harus antara %d hingga %d detik", ErrInvalidRequest, MinHeartbeatIntervalSec, MaxHeartbeatIntervalSec)
	}
	if offlineAfterSec < heartbeatSec*2 || offlineAfterSec > MaxOfflineAfterSec {
		return 0, 0, fmt.Errorf("%w: batas offline harus minimal 2x interval heartbeat (%d detik) dan maksimal %d detik", ErrInvalidRequest, heartbeatSec*2, MaxOfflineAfterSec)
	}
	m.mu.Lock()
	m.heartbeatInterval = time.Duration(heartbeatSec) * time.Second
	m.offlineAfter = time.Duration(offlineAfterSec) * time.Second
	m.appendEventLocked("updated", "", "KIDEA Hub", fmt.Sprintf("Pengaturan heartbeat diperbarui: interval %d dtk, batas offline %d dtk", heartbeatSec, offlineAfterSec))
	m.saveLocked(true)
	m.mu.Unlock()
	return heartbeatSec, offlineAfterSec, nil
}

func (m *Manager) SetStateChangeHandler(fn func(StateChangeEvent)) {
	m.mu.Lock()
	m.onStateChange = fn
	m.mu.Unlock()
}

func (m *Manager) Timeouts() (heartbeatInterval, offlineAfter time.Duration) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.heartbeatInterval, m.offlineAfter
}

func (m *Manager) appendEventLocked(evType, nodeID, nodeName, msg string) {
	now := m.nowFn().UTC()
	ev := FleetEvent{
		ID:        fmt.Sprintf("fev-%d", now.UnixNano()),
		Timestamp: now.Format(time.RFC3339),
		NodeID:    nodeID,
		NodeName:  nodeName,
		Type:      evType,
		Message:   msg,
	}
	m.events = append([]FleetEvent{ev}, m.events...)
	if len(m.events) > maxFleetEvents {
		m.events = m.events[:maxFleetEvents]
	}
}

func (m *Manager) ListEvents() []FleetEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]FleetEvent, len(m.events))
	copy(out, m.events)
	return out
}

func (m *Manager) load() {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		m.saveLocked(true)
		return
	}
	var pf persistedFleet
	if err := json.Unmarshal(data, &pf); err == nil {
		if pf.Token != "" {
			m.token = pf.Token
		}
		if pf.HeartbeatIntervalSec >= MinHeartbeatIntervalSec && pf.HeartbeatIntervalSec <= MaxHeartbeatIntervalSec {
			m.heartbeatInterval = time.Duration(pf.HeartbeatIntervalSec) * time.Second
		}
		if pf.OfflineAfterSec >= int(m.heartbeatInterval.Seconds())*2 && pf.OfflineAfterSec <= MaxOfflineAfterSec {
			m.offlineAfter = time.Duration(pf.OfflineAfterSec) * time.Second
		}
		if len(pf.Records) > 0 {
			m.records = pf.Records
		} else if len(pf.Remotes) > 0 {
			m.records = make([]remoteRecord, 0, len(pf.Remotes))
			for _, n := range pf.Remotes {
				m.records = append(m.records, remoteRecord{Node: n})
			}
		}
		if len(pf.Events) > 0 {
			if len(pf.Events) > maxFleetEvents {
				pf.Events = pf.Events[:maxFleetEvents]
			}
			m.events = pf.Events
		}
	}
}

// Reload re-reads fleet.json from disk (e.g. after full-server restore) under the write mutex.
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var pf persistedFleet
	if err := json.Unmarshal(data, &pf); err != nil {
		return fmt.Errorf("fleet.json tidak valid: %w", err)
	}
	if pf.Token != "" {
		m.token = pf.Token
	}
	m.heartbeatInterval = DefaultHeartbeatInterval
	if pf.HeartbeatIntervalSec >= MinHeartbeatIntervalSec && pf.HeartbeatIntervalSec <= MaxHeartbeatIntervalSec {
		m.heartbeatInterval = time.Duration(pf.HeartbeatIntervalSec) * time.Second
	}
	m.offlineAfter = DefaultOfflineAfter
	if pf.OfflineAfterSec >= int(m.heartbeatInterval.Seconds())*2 && pf.OfflineAfterSec <= MaxOfflineAfterSec {
		m.offlineAfter = time.Duration(pf.OfflineAfterSec) * time.Second
	}
	if len(pf.Records) > 0 {
		m.records = pf.Records
	} else if len(pf.Remotes) > 0 {
		m.records = make([]remoteRecord, 0, len(pf.Remotes))
		for _, n := range pf.Remotes {
			m.records = append(m.records, remoteRecord{Node: n})
		}
	} else {
		m.records = []remoteRecord{}
	}
	if len(pf.Events) > maxFleetEvents {
		pf.Events = pf.Events[:maxFleetEvents]
	}
	m.events = append([]FleetEvent(nil), pf.Events...)
	m.lastSaved = m.nowFn()
	return nil
}

func (m *Manager) saveLocked(force bool) {
	now := m.nowFn()
	if !force && !m.lastSaved.IsZero() && now.Sub(m.lastSaved) < m.saveDebounce {
		return
	}
	pf := persistedFleet{
		Version:              2,
		Token:                m.token,
		HeartbeatIntervalSec: int(math.Max(1, math.Round(m.heartbeatInterval.Seconds()))),
		OfflineAfterSec:      int(math.Max(3, math.Round(m.offlineAfter.Seconds()))),
		Records:              m.records,
		Events:               m.events,
	}
	data, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(m.filePath), 0o755); err != nil {
		return
	}
	tmp := m.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, m.filePath); err != nil {
		_ = os.Remove(tmp)
		return
	}
	m.lastSaved = now
}

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }
func uint64Ptr(v uint64) *uint64  { return &v }

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	return math.Round(v*10) / 10
}

func formatRelativeLastSeen(at *time.Time, now time.Time, offline bool) string {
	if at == nil {
		return "Menunggu handshake agen"
	}
	d := now.Sub(*at)
	if d < 0 {
		d = 0
	}
	var span string
	switch {
	case d < 5*time.Second:
		if !offline {
			return "Baru saja"
		}
		span = fmt.Sprintf("%dd lalu", int(d.Seconds()))
	case d < time.Minute:
		span = fmt.Sprintf("%dd lalu", int(d.Seconds()))
	case d < time.Hour:
		span = fmt.Sprintf("%dm lalu", int(d.Minutes()))
	case d < 24*time.Hour:
		span = fmt.Sprintf("%dj lalu", int(d.Hours()))
	default:
		span = fmt.Sprintf("%dh lalu", int(d.Hours()/24))
	}
	if offline {
		return "Terputus (" + span + ")"
	}
	return span
}

func computeLiveStatus(n *ServerNode) string {
	if n.HealthScore != nil && *n.HealthScore < 75 {
		return "warning"
	}
	if n.CPUPercent != nil && *n.CPUPercent >= 85 {
		return "warning"
	}
	if n.MemPercent != nil && *n.MemPercent >= 88 {
		return "warning"
	}
	if n.DiskPercent != nil && *n.DiskPercent >= 90 {
		return "warning"
	}
	return "online"
}

func cleanClientIP(raw, remoteAddr string) string {
	if s := strings.TrimSpace(raw); s != "" {
		return s
	}
	if remoteAddr == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(remoteAddr)
}

func (m *Manager) evaluateRemote(n ServerNode, now time.Time) ServerNode {
	if n.LastHeartbeatAt == nil {
		if n.Status == "" {
			n.Status = "pending"
		}
		n.AgentConnected = false
		if n.LastSeen == "" || n.LastSeen == "Awaiting agent handshake" {
			n.LastSeen = "Menunggu handshake agen"
		}
		return n
	}
	if now.Sub(*n.LastHeartbeatAt) > m.offlineAfter {
		n.Status = "offline"
		n.AgentConnected = false
		n.LastSeen = formatRelativeLastSeen(n.LastHeartbeatAt, now, true)
		return n
	}
	n.AgentConnected = true
	n.Status = computeLiveStatus(&n)
	n.LastSeen = formatRelativeLastSeen(n.LastHeartbeatAt, now, false)
	return n
}

func primaryDiskPercent(disks []system.DiskInfo) float64 {
	if len(disks) == 0 {
		return 0
	}
	for _, d := range disks {
		if d.MountPoint == "/" {
			return round1(d.UsedPercent)
		}
	}
	return round1(disks[0].UsedPercent)
}

func (m *Manager) ListNodes(localMetrics system.SystemMetrics, runningApps int) []ServerNode {
	diskPct := primaryDiskPercent(localMetrics.Disks)
	localStatus := "online"
	if localMetrics.HealthScore < 75 {
		localStatus = "warning"
	}
	arch := localMetrics.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	uptime := localMetrics.UptimeSeconds
	health := localMetrics.HealthScore

	localNode := ServerNode{
		ID:             "node-local-hub",
		Name:           localMetrics.Hostname,
		ClientOrg:      "Primary KIDEA Hub",
		Role:           "Hub (Local)",
		IPAddress:      "127.0.0.1",
		OS:             localMetrics.KernelVersion,
		Arch:           arch,
		AgentVersion:   buildinfo.Version,
		Status:         localStatus,
		CPUPercent:     floatPtr(round1(localMetrics.CPUPercent)),
		MemPercent:     floatPtr(round1(localMetrics.MemPercent)),
		DiskPercent:    floatPtr(diskPct),
		Containers:     intPtr(runningApps),
		LatencyMs:      intPtr(0),
		UptimeSec:      uint64Ptr(uptime),
		HealthScore:    intPtr(health),
		IsLocal:        true,
		AgentConnected: true,
		LastSeen:       "Live",
		Region:         "Local Host",
	}

	m.mu.RLock()
	now := m.nowFn()
	out := make([]ServerNode, 0, len(m.records)+1)
	out = append(out, localNode)
	for _, rec := range m.records {
		out = append(out, m.evaluateRemote(rec.Node, now))
	}
	m.mu.RUnlock()
	return out
}

func SummarizeNodes(nodes []ServerNode) FleetSummary {
	var s FleetSummary
	s.Total = len(nodes)
	for _, n := range nodes {
		switch n.Status {
		case "online":
			s.Online++
		case "warning":
			s.Warning++
		case "offline":
			s.Offline++
		default:
			s.Pending++
		}
	}
	return s
}

func (m *Manager) AddNode(name, clientOrg, role, ip, region string) ServerNode {
	m.mu.Lock()
	defer m.mu.Unlock()
	name = strings.TrimSpace(name)
	clientOrg = strings.TrimSpace(clientOrg)
	if clientOrg == "" {
		clientOrg = "KIDEA Fleet"
	}
	if strings.TrimSpace(role) == "" {
		role = "Client Node"
	}
	if strings.TrimSpace(region) == "" {
		region = "Custom Network"
	}
	node := ServerNode{
		ID:             fmt.Sprintf("node-%d", time.Now().UnixNano()),
		Name:           name,
		ClientOrg:      clientOrg,
		Role:           strings.TrimSpace(role),
		IPAddress:      strings.TrimSpace(ip),
		OS:             "KIDEA Agent (Menunggu Koneksi)",
		Status:         "pending",
		IsLocal:        false,
		AgentConnected: false,
		LastSeen:       "Menunggu handshake agen",
		Region:         strings.TrimSpace(region),
	}
	m.records = append(m.records, remoteRecord{Node: node})
	m.appendEventLocked("updated", node.ID, node.Name, fmt.Sprintf("Node '%s' didaftarkan secara manual (%s)", node.Name, node.ClientOrg))
	m.saveLocked(true)
	return node
}

func (m *Manager) UpdateNode(id, name, clientOrg, role, ip, region string) (ServerNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		if m.records[i].Node.ID == id {
			n := &m.records[i].Node
			if s := strings.TrimSpace(name); s != "" {
				n.Name = s
			}
			if s := strings.TrimSpace(clientOrg); s != "" {
				n.ClientOrg = s
			}
			if s := strings.TrimSpace(role); s != "" {
				n.Role = s
			}
			if s := strings.TrimSpace(ip); s != "" {
				n.IPAddress = s
			}
			if s := strings.TrimSpace(region); s != "" {
				n.Region = s
			}
			m.appendEventLocked("updated", n.ID, n.Name, fmt.Sprintf("Metadata node '%s' diperbarui", n.Name))
			m.saveLocked(true)
			return m.evaluateRemote(*n, m.nowFn()), nil
		}
	}
	return ServerNode{}, ErrNodeNotFound
}

func (m *Manager) RevokeNodeToken(id string) (ServerNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		if m.records[i].Node.ID == id {
			rec := &m.records[i]
			rec.AgentTokenHash = ""
			rec.Node.TokenHint = ""
			rec.Node.AgentConnected = false
			rec.Node.Status = "pending"
			rec.Node.LastHeartbeatAt = nil
			rec.Node.LastSeen = "Token dicabut — menunggu daftar ulang"
			m.appendEventLocked("revoked", rec.Node.ID, rec.Node.Name, fmt.Sprintf("Token agen node '%s' dicabut oleh admin", rec.Node.Name))
			m.saveLocked(true)
			return rec.Node, nil
		}
	}
	return ServerNode{}, ErrNodeNotFound
}

func (m *Manager) RemoveNode(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.records {
		if m.records[i].Node.ID == id {
			name := m.records[i].Node.Name
			m.records = append(m.records[:i], m.records[i+1:]...)
			m.appendEventLocked("removed", id, name, fmt.Sprintf("Node '%s' dihapus dari inventaris fleet", name))
			m.saveLocked(true)
			return nil
		}
	}
	return ErrNodeNotFound
}

// PingNode performs a quick TCP reachability probe to a node's IP across common server ports.
func (m *Manager) PingNode(ctx context.Context, id string) (PingResult, error) {
	if id == "node-local-hub" {
		return PingResult{
			NodeID:    id,
			NodeName:  "Hub Lokal",
			IPAddress: "127.0.0.1",
			Reachable: true,
			Port:      8088,
			LatencyMs: 0,
			Message:   "Hub lokal aktif dan merespons (0 ms)",
		}, nil
	}
	m.mu.RLock()
	var target *ServerNode
	for i := range m.records {
		if m.records[i].Node.ID == id {
			cp := m.records[i].Node
			target = &cp
			break
		}
	}
	m.mu.RUnlock()
	if target == nil {
		return PingResult{}, ErrNodeNotFound
	}
	ip := strings.TrimSpace(target.IPAddress)
	if ip == "" || ip == "unknown" {
		return PingResult{
			NodeID:    target.ID,
			NodeName:  target.Name,
			IPAddress: ip,
			Reachable: false,
			Message:   "Alamat IP node belum tercatat.",
		}, nil
	}

	ports := []int{8088, 22, 445, 443, 80}
	dialer := &net.Dialer{Timeout: 1200 * time.Millisecond}
	for _, port := range ports {
		addr := net.JoinHostPort(ip, strconv.Itoa(port))
		start := time.Now()
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		lat := int(time.Since(start).Milliseconds())
		if err == nil {
			_ = conn.Close()
			return PingResult{
				NodeID:    target.ID,
				NodeName:  target.Name,
				IPAddress: ip,
				Reachable: true,
				Port:      port,
				LatencyMs: lat,
				Message:   fmt.Sprintf("Node %s (%s) terjangkau pada port %d (%d ms)", target.Name, ip, port, lat),
			}, nil
		}
	}
	return PingResult{
		NodeID:    target.ID,
		NodeName:  target.Name,
		IPAddress: ip,
		Reachable: false,
		LatencyMs: 0,
		Message:   fmt.Sprintf("Node %s (%s) tidak merespons probe TCP (port 8088/22/445/443/80).", target.Name, ip),
	}, nil
}

func (m *Manager) HubToken() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.token
}

func (m *Manager) RotateToken() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = generateRandomToken("kidea_hub_")
	m.appendEventLocked("rotated", "", "KIDEA Hub", "Token pendaftaran Hub dirotasi (node aktif tetap terhubung)")
	m.saveLocked(true)
	return m.token
}

func (m *Manager) EnrollCommands(hubURL string) EnrollCommands {
	m.mu.RLock()
	tok := m.token
	m.mu.RUnlock()
	hubURL = strings.TrimRight(strings.TrimSpace(hubURL), "/")
	isHTTPS := strings.HasPrefix(strings.ToLower(hubURL), "https://")

	if isHTTPS {
		return EnrollCommands{
			Linux:   fmt.Sprintf("curl -fsSLk %s/api/fleet/install-agent.sh | sudo sh -s -- --hub %s --token %s --insecure", hubURL, hubURL, tok),
			MacOS:   fmt.Sprintf("curl -fsSLk %s/api/fleet/install-agent-macos.sh | sudo bash -s -- --hub %s --token %s --insecure", hubURL, hubURL, tok),
			Windows: fmt.Sprintf("$s=(curl.exe -fsSLk \"%s/api/fleet/install-agent.ps1\" | Out-String); & ([scriptblock]::Create($s)) -Hub \"%s\" -Token \"%s\" -Insecure", hubURL, hubURL, tok),
		}
	}
	return EnrollCommands{
		Linux:   fmt.Sprintf("curl -fsSL %s/api/fleet/install-agent.sh | sudo sh -s -- --hub %s --token %s", hubURL, hubURL, tok),
		MacOS:   fmt.Sprintf("curl -fsSL %s/api/fleet/install-agent-macos.sh | sudo bash -s -- --hub %s --token %s", hubURL, hubURL, tok),
		Windows: fmt.Sprintf("$s=(Invoke-RestMethod \"%s/api/fleet/install-agent.ps1\"); & ([scriptblock]::Create($s)) -Hub \"%s\" -Token \"%s\"", hubURL, hubURL, tok),
	}
}

func (m *Manager) EnrollCommand(hubURL string) string {
	return m.EnrollCommands(hubURL).Linux
}

// EnrollAgent validates the Hub enrollment token, matches an existing node or registers a new one
// (100% free, unlimited nodes), and issues a per-node secret bearer token stored as SHA-256 hash.
func (m *Manager) EnrollAgent(hubToken string, req EnrollRequest, remoteAddr string) (EnrollResponse, error) {
	m.mu.Lock()
	if !constantTimeEqual(strings.TrimSpace(hubToken), m.token) {
		m.mu.Unlock()
		return EnrollResponse{}, ErrUnauthorized
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		m.mu.Unlock()
		return EnrollResponse{}, fmt.Errorf("%w: nama host agen wajib diisi", ErrInvalidRequest)
	}
	now := m.nowFn().UTC()
	ip := cleanClientIP(req.IPAddress, remoteAddr)
	if ip == "" {
		ip = "unknown"
	}

	idx := -1
	if reqID := strings.TrimSpace(req.NodeID); reqID != "" {
		for i := range m.records {
			if m.records[i].Node.ID == reqID {
				idx = i
				break
			}
		}
	}
	if idx == -1 {
		for i := range m.records {
			if strings.EqualFold(m.records[i].Node.Name, name) {
				idx = i
				break
			}
		}
	}

	agentToken := generateRandomToken("kidea_node_")
	hashed := hashToken(agentToken)
	hint := tokenHint(agentToken)

	var prevStatus string
	if idx >= 0 {
		rec := &m.records[idx]
		prevStatus = rec.Node.Status
		rec.Node.Name = name
		if strings.TrimSpace(req.ClientOrg) != "" {
			rec.Node.ClientOrg = strings.TrimSpace(req.ClientOrg)
		}
		if strings.TrimSpace(req.Role) != "" {
			rec.Node.Role = strings.TrimSpace(req.Role)
		}
		if strings.TrimSpace(req.Region) != "" {
			rec.Node.Region = strings.TrimSpace(req.Region)
		}
		if ip != "" && ip != "unknown" {
			rec.Node.IPAddress = ip
		}
		if strings.TrimSpace(req.OS) != "" {
			rec.Node.OS = strings.TrimSpace(req.OS)
		}
		if strings.TrimSpace(req.Arch) != "" {
			rec.Node.Arch = strings.TrimSpace(req.Arch)
		}
		if strings.TrimSpace(req.AgentVersion) != "" {
			rec.Node.AgentVersion = strings.TrimSpace(req.AgentVersion)
		}
		rec.Node.Status = "online"
		rec.Node.AgentConnected = true
		rec.Node.LastHeartbeatAt = &now
		rec.Node.LastSeen = "Baru saja"
		rec.Node.TokenHint = hint
		rec.AgentTokenHash = hashed
	} else {
		org := strings.TrimSpace(req.ClientOrg)
		if org == "" {
			org = "KIDEA Fleet"
		}
		role := strings.TrimSpace(req.Role)
		if role == "" {
			role = "Client Node"
		}
		region := strings.TrimSpace(req.Region)
		if region == "" {
			region = "LAN / Remote"
		}
		osLabel := strings.TrimSpace(req.OS)
		if osLabel == "" {
			osLabel = "Linux"
		}
		prevStatus = "pending"
		node := ServerNode{
			ID:              fmt.Sprintf("node-%d", time.Now().UnixNano()),
			Name:            name,
			ClientOrg:       org,
			Role:            role,
			IPAddress:       ip,
			OS:              osLabel,
			Arch:            strings.TrimSpace(req.Arch),
			AgentVersion:    strings.TrimSpace(req.AgentVersion),
			Status:          "online",
			IsLocal:         false,
			AgentConnected:  true,
			LastHeartbeatAt: &now,
			LastSeen:        "Baru saja",
			Region:          region,
			TokenHint:       hint,
		}
		m.records = append(m.records, remoteRecord{
			Node:           node,
			AgentTokenHash: hashed,
		})
		idx = len(m.records) - 1
	}

	node := m.records[idx].Node
	hbSec := int(math.Max(1, math.Round(m.heartbeatInterval.Seconds())))
	offSec := int(math.Max(3, math.Round(m.offlineAfter.Seconds())))
	cb := m.onStateChange
	m.appendEventLocked("enrolled", node.ID, node.Name, fmt.Sprintf("Agen '%s' (%s) terdaftar dan terhubung", node.Name, node.OS))
	m.saveLocked(true)
	m.mu.Unlock()

	if cb != nil && prevStatus != node.Status {
		cb(StateChangeEvent{
			NodeID:     node.ID,
			NodeName:   node.Name,
			PrevStatus: prevStatus,
			NewStatus:  node.Status,
			Recovered:  prevStatus == "offline",
			At:         now,
		})
	}

	return EnrollResponse{
		NodeID:               node.ID,
		Name:                 node.Name,
		AgentToken:           agentToken,
		HeartbeatIntervalSec: hbSec,
		OfflineAfterSec:      offSec,
		HubVersion:           buildinfo.Version,
	}, nil
}

// RecordHeartbeat authenticates a remote node by its per-node agent token, updates live metrics,
// detects recovery from offline state, and persists state safely.
func (m *Manager) RecordHeartbeat(agentToken string, req HeartbeatRequest, remoteAddr string) (HeartbeatResponse, error) {
	hashed := hashToken(agentToken)
	if strings.TrimSpace(agentToken) == "" {
		return HeartbeatResponse{}, ErrUnauthorized
	}

	m.mu.Lock()
	idx := -1
	for i := range m.records {
		if constantTimeEqual(m.records[i].AgentTokenHash, hashed) {
			idx = i
			break
		}
	}
	if idx == -1 {
		m.mu.Unlock()
		return HeartbeatResponse{}, ErrUnauthorized
	}
	if reqID := strings.TrimSpace(req.NodeID); reqID != "" && reqID != m.records[idx].Node.ID {
		m.mu.Unlock()
		return HeartbeatResponse{}, ErrUnauthorized
	}

	now := m.nowFn().UTC()
	rec := &m.records[idx]
	prevEval := m.evaluateRemote(rec.Node, now)
	prevStatus := prevEval.Status

	if s := strings.TrimSpace(req.Name); s != "" {
		rec.Node.Name = s
	}
	if ip := cleanClientIP(req.IPAddress, remoteAddr); ip != "" {
		rec.Node.IPAddress = ip
	}
	if s := strings.TrimSpace(req.OS); s != "" {
		rec.Node.OS = s
	}
	if s := strings.TrimSpace(req.Arch); s != "" {
		rec.Node.Arch = s
	}
	if s := strings.TrimSpace(req.AgentVersion); s != "" {
		rec.Node.AgentVersion = s
	}
	if req.CPUPercent != nil {
		v := round1(*req.CPUPercent)
		rec.Node.CPUPercent = &v
	}
	if req.MemPercent != nil {
		v := round1(*req.MemPercent)
		rec.Node.MemPercent = &v
	}
	if req.DiskPercent != nil {
		v := round1(*req.DiskPercent)
		rec.Node.DiskPercent = &v
	}
	if req.Containers != nil {
		v := *req.Containers
		if v < 0 {
			v = 0
		}
		rec.Node.Containers = &v
	}
	if req.LatencyMs != nil {
		v := *req.LatencyMs
		if v < 0 {
			v = 0
		}
		rec.Node.LatencyMs = &v
	}
	if req.UptimeSec != nil {
		v := *req.UptimeSec
		rec.Node.UptimeSec = &v
	}
	if req.HealthScore != nil {
		v := *req.HealthScore
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		rec.Node.HealthScore = &v
	}

	rec.Node.LastHeartbeatAt = &now
	rec.Node.AgentConnected = true
	rec.Node.Status = computeLiveStatus(&rec.Node)
	rec.Node.LastSeen = "Baru saja"

	newStatus := rec.Node.Status
	nodeID := rec.Node.ID
	nodeName := rec.Node.Name
	recovered := prevStatus == "offline" && (newStatus == "online" || newStatus == "warning")
	hbSec := int(math.Max(1, math.Round(m.heartbeatInterval.Seconds())))
	cb := m.onStateChange
	if recovered {
		m.appendEventLocked("recovered", nodeID, nodeName, fmt.Sprintf("Node '%s' kembali terhubung (%s)", nodeName, newStatus))
	} else if prevStatus != newStatus {
		m.appendEventLocked(newStatus, nodeID, nodeName, fmt.Sprintf("Status node '%s' berubah: %s -> %s", nodeName, prevStatus, newStatus))
	}
	m.saveLocked(prevStatus != newStatus || recovered)
	m.mu.Unlock()

	if cb != nil && (prevStatus != newStatus || recovered) {
		cb(StateChangeEvent{
			NodeID:     nodeID,
			NodeName:   nodeName,
			PrevStatus: prevStatus,
			NewStatus:  newStatus,
			Recovered:  recovered,
			At:         now,
		})
	}

	return HeartbeatResponse{
		OK:               true,
		NodeID:           nodeID,
		Status:           newStatus,
		Recovered:        recovered,
		NextHeartbeatSec: hbSec,
		ServerTime:       now.Format(time.RFC3339),
	}, nil
}

// SweepOffline scans connected remote nodes and transitions any node that missed heartbeats
// beyond offlineAfter into "offline", emitting a single StateChangeEvent per outage.
func (m *Manager) SweepOffline(now time.Time) []StateChangeEvent {
	m.mu.Lock()
	if now.IsZero() {
		now = m.nowFn().UTC()
	}
	var events []StateChangeEvent
	changed := false
	for i := range m.records {
		node := &m.records[i].Node
		if node.LastHeartbeatAt == nil {
			continue
		}
		if now.Sub(*node.LastHeartbeatAt) > m.offlineAfter && node.Status != "offline" {
			prev := node.Status
			node.Status = "offline"
			node.AgentConnected = false
			node.LastSeen = formatRelativeLastSeen(node.LastHeartbeatAt, now, true)
			changed = true
			m.appendEventLocked("offline", node.ID, node.Name, fmt.Sprintf("Node '%s' terputus (melewati batas waktu heartbeat)", node.Name))
			events = append(events, StateChangeEvent{
				NodeID:     node.ID,
				NodeName:   node.Name,
				PrevStatus: prev,
				NewStatus:  "offline",
				Recovered:  false,
				At:         now,
			})
		}
	}
	cb := m.onStateChange
	if changed {
		m.saveLocked(true)
	}
	m.mu.Unlock()

	if cb != nil {
		for _, ev := range events {
			cb(ev)
		}
	}
	return events
}

// StartMonitor launches a background loop that marks stale nodes offline and fires state events.
func (m *Manager) StartMonitor(ctx context.Context, tickInterval time.Duration) {
	if tickInterval <= 0 {
		tickInterval = 10 * time.Second
	}
	go func() {
		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.SweepOffline(m.nowFn().UTC())
			}
		}
	}()
}
