// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/buildinfo"
	"kidead/internal/system"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type AgentConfig struct {
	HubURL       string
	EnrollToken  string
	NodeID       string
	NodeName     string
	ClientOrg    string
	Role         string
	Region       string
	Interval     time.Duration
	StateFile    string
	InsecureTLS  bool
	CACertPath   string
	AgentVersion string
	MetricsFn    func() system.SystemMetrics
	ContainersFn func() int
	LogFn        func(format string, args ...any)
}

type agentState struct {
	HubURL     string `json:"hubUrl"`
	NodeID     string `json:"nodeId"`
	AgentToken string `json:"agentToken"`
	NodeName   string `json:"nodeName"`
}

type Agent struct {
	cfg        AgentConfig
	client     *http.Client
	state      agentState
	lastLatMs  int
	collector  *system.Collector
	ownsSource bool
}

func NewAgent(cfg AgentConfig) (*Agent, error) {
	cfg.HubURL = strings.TrimRight(strings.TrimSpace(cfg.HubURL), "/")
	if cfg.HubURL == "" {
		return nil, errors.New("fleet agent: --hub URL wajib diisi")
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultHeartbeatInterval
	}
	if strings.TrimSpace(cfg.NodeName) == "" {
		if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
			cfg.NodeName = strings.TrimSpace(h)
		} else {
			cfg.NodeName = "kidea-node"
		}
	}
	if strings.TrimSpace(cfg.AgentVersion) == "" {
		cfg.AgentVersion = buildinfo.Version
	}
	if cfg.LogFn == nil {
		cfg.LogFn = func(string, ...any) {}
	}

	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.InsecureTLS, //nolint:gosec // explicit opt-in for self-signed LAN KideaOS certs
	}
	if strings.TrimSpace(cfg.CACertPath) != "" {
		pemData, err := os.ReadFile(cfg.CACertPath)
		if err != nil {
			return nil, fmt.Errorf("fleet agent: gagal membaca CA cert: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemData) {
			return nil, errors.New("fleet agent: berkas CA cert bukan PEM valid")
		}
		tlsCfg.RootCAs = pool
		tlsCfg.InsecureSkipVerify = false
	}

	client := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: tlsCfg,
			DialContext: (&net.Dialer{
				Timeout:   8 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
		},
	}

	a := &Agent{
		cfg:    cfg,
		client: client,
	}
	if cfg.MetricsFn == nil {
		a.collector = system.NewCollector()
		a.ownsSource = true
	}
	a.loadState()
	return a, nil
}

func (a *Agent) loadState() {
	if strings.TrimSpace(a.cfg.StateFile) == "" {
		return
	}
	raw, err := os.ReadFile(a.cfg.StateFile)
	if err != nil {
		return
	}
	var st agentState
	if json.Unmarshal(raw, &st) == nil && st.HubURL == a.cfg.HubURL && st.AgentToken != "" && st.NodeID != "" {
		a.state = st
	}
}

func (a *Agent) saveState() {
	if strings.TrimSpace(a.cfg.StateFile) == "" {
		return
	}
	data, err := json.MarshalIndent(a.state, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(a.cfg.StateFile), 0o700)
	tmp := a.cfg.StateFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, a.cfg.StateFile)
	}
}

func (a *Agent) collectMetrics() system.SystemMetrics {
	if a.cfg.MetricsFn != nil {
		return a.cfg.MetricsFn()
	}
	return a.collector.GetMetrics()
}

func (a *Agent) collectContainers() int {
	if a.cfg.ContainersFn != nil {
		return a.cfg.ContainersFn()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "ps", "-q").Output()
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func detectLocalLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
				continue
			}
			if ip4 := ipNet.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}
	return ""
}

func (a *Agent) Enroll(ctx context.Context) (EnrollResponse, error) {
	if strings.TrimSpace(a.cfg.EnrollToken) == "" {
		return EnrollResponse{}, errors.New("fleet agent: token enrollment hub kosong")
	}
	m := a.collectMetrics()
	osLabel := m.KernelVersion
	if strings.TrimSpace(osLabel) == "" {
		osLabel = fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
	}
	arch := m.Arch
	if strings.TrimSpace(arch) == "" {
		arch = runtime.GOARCH
	}
	reqBody := EnrollRequest{
		NodeID:       a.cfg.NodeID,
		Name:         a.cfg.NodeName,
		ClientOrg:    a.cfg.ClientOrg,
		Role:         a.cfg.Role,
		IPAddress:    detectLocalLANIP(),
		Region:       a.cfg.Region,
		OS:           osLabel,
		Arch:         arch,
		AgentVersion: a.cfg.AgentVersion,
	}
	payload, _ := json.Marshal(reqBody)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.HubURL+"/api/fleet/agent/enroll", bytes.NewReader(payload))
	if err != nil {
		return EnrollResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(a.cfg.EnrollToken))

	start := time.Now()
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return EnrollResponse{}, err
	}
	defer resp.Body.Close()
	a.lastLatMs = int(time.Since(start).Milliseconds())

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return EnrollResponse{}, fmt.Errorf("enroll ditolak (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out EnrollResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return EnrollResponse{}, err
	}
	a.state = agentState{
		HubURL:     a.cfg.HubURL,
		NodeID:     out.NodeID,
		AgentToken: out.AgentToken,
		NodeName:   out.Name,
	}
	a.saveState()
	return out, nil
}

func (a *Agent) SendHeartbeat(ctx context.Context) (HeartbeatResponse, int, error) {
	if a.state.AgentToken == "" {
		return HeartbeatResponse{}, 0, errors.New("fleet agent belum terdaftar")
	}
	m := a.collectMetrics()
	diskPct := primaryDiskPercent(m.Disks)
	cpu := round1(m.CPUPercent)
	mem := round1(m.MemPercent)
	containers := a.collectContainers()
	uptime := m.UptimeSeconds
	health := m.HealthScore
	lat := a.lastLatMs
	osLabel := m.KernelVersion
	if strings.TrimSpace(osLabel) == "" {
		osLabel = fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
	}
	arch := m.Arch
	if strings.TrimSpace(arch) == "" {
		arch = runtime.GOARCH
	}

	hb := HeartbeatRequest{
		NodeID:       a.state.NodeID,
		Name:         a.cfg.NodeName,
		IPAddress:    detectLocalLANIP(),
		OS:           osLabel,
		Arch:         arch,
		AgentVersion: a.cfg.AgentVersion,
		CPUPercent:   &cpu,
		MemPercent:   &mem,
		DiskPercent:  &diskPct,
		Containers:   &containers,
		LatencyMs:    &lat,
		UptimeSec:    &uptime,
		HealthScore:  &health,
	}
	payload, _ := json.Marshal(hb)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.HubURL+"/api/fleet/agent/heartbeat", bytes.NewReader(payload))
	if err != nil {
		return HeartbeatResponse{}, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.state.AgentToken)

	start := time.Now()
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return HeartbeatResponse{}, 0, err
	}
	defer resp.Body.Close()
	a.lastLatMs = int(time.Since(start).Milliseconds())

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return HeartbeatResponse{}, resp.StatusCode, fmt.Errorf("heartbeat ditolak (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out HeartbeatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return HeartbeatResponse{}, resp.StatusCode, err
	}
	return out, resp.StatusCode, nil
}

func (a *Agent) NodeID() string {
	return a.state.NodeID
}

// Run loops until ctx is canceled, enrolling if needed and sending periodic live heartbeats.
// If the Hub adjusts nextHeartbeatSec (e.g. admin updates fleet settings), the agent adapts live.
func (a *Agent) Run(ctx context.Context) error {
	curInterval := a.cfg.Interval
	ticker := time.NewTicker(curInterval)
	defer ticker.Stop()

	maybeAdaptInterval := func(nextSec int) {
		if nextSec < MinHeartbeatIntervalSec || nextSec > MaxHeartbeatIntervalSec {
			return
		}
		if curInterval < time.Second {
			// Sub-second intervals are used in fast tests; do not override with whole-second Hub hint.
			return
		}
		desired := time.Duration(nextSec) * time.Second
		if desired != curInterval {
			curInterval = desired
			ticker.Reset(curInterval)
			a.cfg.LogFn("[fleet-agent] interval heartbeat disesuaikan oleh Hub menjadi %ds", nextSec)
		}
	}

	step := func() {
		if a.state.AgentToken == "" {
			res, err := a.Enroll(ctx)
			if err != nil {
				a.cfg.LogFn("[fleet-agent] enroll gagal: %v", err)
				return
			}
			a.cfg.LogFn("[fleet-agent] terdaftar di hub sebagai %s (%s)", res.Name, res.NodeID)
			maybeAdaptInterval(res.HeartbeatIntervalSec)
		}
		res, status, err := a.SendHeartbeat(ctx)
		if err != nil {
			a.cfg.LogFn("[fleet-agent] heartbeat gagal: %v", err)
			if status == http.StatusUnauthorized && strings.TrimSpace(a.cfg.EnrollToken) != "" {
				a.state.AgentToken = ""
				if enr, e2 := a.Enroll(ctx); e2 == nil {
					a.cfg.LogFn("[fleet-agent] pendaftaran ulang berhasil sebagai %s (%s)", enr.Name, enr.NodeID)
					maybeAdaptInterval(enr.HeartbeatIntervalSec)
					_, _, _ = a.SendHeartbeat(ctx)
				}
			}
			return
		}
		maybeAdaptInterval(res.NextHeartbeatSec)
		if res.Recovered {
			a.cfg.LogFn("[fleet-agent] koneksi ke hub pulih (%s)", res.NodeID)
		}
	}

	step()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			step()
		}
	}
}
