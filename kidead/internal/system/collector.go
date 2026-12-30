// SPDX-License-Identifier: Apache-2.0

package system

import (
	"context"
	"fmt"
	"kidead/internal/buildinfo"
	"math"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Collector struct {
	mu           sync.RWMutex
	current      SystemMetrics
	history      []HistoryPoint
	logs         []LogEntry
	logSeq       uint64
	cpuModel     string
	kernel       string
	hostname     string
	dockerOK     bool
	capabilities HostCapabilities
	prevNetRx    uint64
	prevNetTx    uint64
	prevNetTime  time.Time
	hasPrevNet   bool
	cachedDisks  []DiskInfo
	cachedIfaces []NetInterface
	diskTick     int
	subsMu       sync.Mutex
	subs         map[chan SystemMetrics]struct{}
	wakeCh       chan struct{}
}

func NewCollector() *Collector {
	host, _ := os.Hostname()
	if host == "" {
		host = "kidea-node-01"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dockerErr := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}").Run()
	dockerOK := dockerErr == nil
	c := &Collector{
		cpuModel:     readCPUModel(),
		kernel:       readKernelVersion(),
		hostname:     host,
		dockerOK:     dockerOK,
		capabilities: ProbeHostCapabilities(dockerOK),
		history:      make([]HistoryPoint, 0, 32),
		logs:         make([]LogEntry, 0, 120),
		subs:         make(map[chan SystemMetrics]struct{}),
		wakeCh:       make(chan struct{}, 1),
	}

	c.AddLog("INFO", "kidead", fmt.Sprintf("KIDEA Server %s (%s) initialized on %s (%s/%s)", buildinfo.Version, buildinfo.Commit, host, runtime.GOOS, runtime.GOARCH))
	c.AddLog("INFO", "storage-nas", "Storage telemetry initialized")
	if c.dockerOK {
		c.AddLog("INFO", "docker-engine", "Docker Engine detected — live container management active")
	} else {
		c.AddLog("WARN", "docker-engine", "Docker Engine not detected on host — container operations unavailable")
	}
	c.AddLog("INFO", "kidea-ai", "KIDEA Diagnostics Engine ready (Built-in + Gemini/OpenAI + Ollama)")

	c.sample()
	go c.loop()
	return c
}

func (c *Collector) Subscribe() chan SystemMetrics {
	ch := make(chan SystemMetrics, 4)
	c.subsMu.Lock()
	c.subs[ch] = struct{}{}
	first := len(c.subs) == 1
	c.subsMu.Unlock()
	if first && c.wakeCh != nil {
		select {
		case c.wakeCh <- struct{}{}:
		default:
		}
	}
	return ch
}

func (c *Collector) Unsubscribe(ch chan SystemMetrics) {
	c.subsMu.Lock()
	delete(c.subs, ch)
	close(ch)
	c.subsMu.Unlock()
}

func (c *Collector) hasSubscribers() bool {
	c.subsMu.Lock()
	n := len(c.subs)
	c.subsMu.Unlock()
	return n > 0
}

func (c *Collector) broadcast(m SystemMetrics) {
	c.subsMu.Lock()
	defer c.subsMu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- m:
		default:
		}
	}
}

func (c *Collector) loop() {
	interval := func() time.Duration {
		if c.hasSubscribers() {
			return 3 * time.Second
		}
		return 15 * time.Second
	}
	timer := time.NewTimer(interval())
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			c.sample()
			timer.Reset(interval())
		case <-c.wakeCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			c.sample()
			timer.Reset(interval())
		}
	}
}

func collectNetInterfaces(perIface map[string][2]uint64) []NetInterface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []NetInterface
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		ipv4 := ""
		if err == nil {
			for _, a := range addrs {
				if ipNet, ok := a.(*net.IPNet); ok {
					if v4 := ipNet.IP.To4(); v4 != nil {
						ipv4 = v4.String()
						break
					}
				}
			}
		}
		if ipv4 == "" && (iface.Flags&net.FlagUp == 0) {
			continue
		}
		status := "down"
		if iface.Flags&net.FlagUp != 0 {
			status = "up"
		}
		mac := strings.ToLower(iface.HardwareAddr.String())
		var rx, tx uint64
		if perIface != nil {
			if st, ok := perIface[iface.Name]; ok {
				rx, tx = st[0], st[1]
			} else if mac != "" {
				if st, ok := perIface[mac]; ok {
					rx, tx = st[0], st[1]
				}
			}
		}
		out = append(out, NetInterface{
			Name:    iface.Name,
			IPv4:    ipv4,
			MAC:     mac,
			Status:  status,
			RxBytes: rx,
			TxBytes: tx,
		})
	}
	return out
}

func (c *Collector) sample() {
	cpuPct := math.Round(readCPUPercent()*10) / 10
	memTotal, memUsed, memFree, memPct := readMemory()
	memPct = math.Round(memPct*10) / 10
	uptime := readUptimeSeconds()
	cpuTemp := readCPUTemp()

	now := time.Now()
	rxTotal, txTotal, perIface, netSupported := readNetworkStats()

	refreshSlow := c.diskTick%3 == 0 || len(c.cachedDisks) == 0
	c.diskTick++
	var disks []DiskInfo
	var netIfaces []NetInterface
	if refreshSlow {
		disks = readDisks()
		netIfaces = collectNetInterfaces(perIface)
		c.cachedDisks = disks
		c.cachedIfaces = netIfaces
	} else {
		disks = c.cachedDisks
		netIfaces = c.cachedIfaces
	}
	var rxKBps, txKBps float64
	if netSupported {
		if c.hasPrevNet {
			dt := now.Sub(c.prevNetTime).Seconds()
			if dt > 0 {
				if rxTotal >= c.prevNetRx {
					rxKBps = math.Round((float64(rxTotal-c.prevNetRx)/1024.0/dt)*10) / 10
				}
				if txTotal >= c.prevNetTx {
					txKBps = math.Round((float64(txTotal-c.prevNetTx)/1024.0/dt)*10) / 10
				}
			}
		}
		c.prevNetRx = rxTotal
		c.prevNetTx = txTotal
		c.prevNetTime = now
		c.hasPrevNet = true
	}

	score := 100
	if cpuPct > 85 {
		score -= 22
	} else if cpuPct > 65 {
		score -= 10
	}
	if memPct > 90 {
		score -= 25
	} else if memPct > 80 {
		score -= 12
	} else if memPct > 70 {
		score -= 5
	}
	for _, d := range disks {
		if d.UsedPercent > 90 {
			score -= 20
		} else if d.UsedPercent > 80 {
			score -= 8
		}
	}
	if score < 15 {
		score = 15
	}

	status := "Optimal"
	if score < 60 {
		status = "Critical"
	} else if score < 82 {
		status = "Attention Needed"
	}

	pt := HistoryPoint{
		Time:       now.Format("15:04:05"),
		CPUPercent: cpuPct,
		MemPercent: memPct,
		NetRxKBps:  rxKBps,
		NetTxKBps:  txKBps,
	}

	c.mu.Lock()
	c.history = append(c.history, pt)
	if len(c.history) > 25 {
		c.history = c.history[len(c.history)-25:]
	}

	histCopy := make([]HistoryPoint, len(c.history))
	copy(histCopy, c.history)

	c.current = SystemMetrics{
		Hostname:        c.hostname,
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		KernelVersion:   c.kernel,
		CPUModel:        c.cpuModel,
		CPUCores:        runtime.NumCPU(),
		CPUPercent:      cpuPct,
		CPUTempC:        cpuTemp,
		MemTotalBytes:   memTotal,
		MemUsedBytes:    memUsed,
		MemFreeBytes:    memFree,
		MemPercent:      memPct,
		UptimeSeconds:   uptime,
		Disks:           disks,
		NetRxKBps:       rxKBps,
		NetTxKBps:       txKBps,
		NetSupported:    netSupported,
		NetInterfaces:   netIfaces,
		DockerAvailable: c.dockerOK,
		Capabilities:    c.capabilities,
		HealthScore:     score,
		HealthStatus:    status,
		Version:         buildinfo.Version,
		BuildCommit:     buildinfo.Commit,
		BuildTime:       buildinfo.BuildTime,
		Product:         "KIDEA Server",
		Timestamp:       now,
		History:         histCopy,
	}

	if memPct > 85 && (len(c.logs) == 0 || c.logs[len(c.logs)-1].Source != "mem-guard") {
		c.appendLogLocked("WARN", "mem-guard", fmt.Sprintf("High memory pressure detected: %.1f%% RAM in use", memPct))
	}
	snapshot := c.current
	c.mu.Unlock()

	c.broadcast(snapshot)
}

func (c *Collector) AddLog(level, source, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.appendLogLocked(level, source, message)
}

func (c *Collector) appendLogLocked(level, source, message string) {
	entry := LogEntry{
		ID:        fmt.Sprintf("log-%d", time.Now().UnixNano()),
		Timestamp: time.Now().Format("15:04:05"),
		Level:     level,
		Source:    source,
		Message:   message,
	}
	c.logSeq++
	c.logs = append(c.logs, entry)
	if len(c.logs) > 120 {
		c.logs = c.logs[len(c.logs)-120:]
	}
}

func (c *Collector) SetDockerAvailable(ok bool) {
	c.mu.Lock()
	changedToTrue := ok && !c.dockerOK
	c.dockerOK = ok
	c.capabilities.DockerApps = ok
	c.current.DockerAvailable = ok
	c.current.Capabilities = c.capabilities
	if changedToTrue {
		c.appendLogLocked("INFO", "docker-engine", "Docker Engine active via kidea-helper (isolated — kidea-svc without docker group)")
	}
	c.mu.Unlock()
}

func (c *Collector) Capabilities() HostCapabilities {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.capabilities
}

func (c *Collector) LogSeq() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.logSeq
}

func (c *Collector) GetMetrics() SystemMetrics {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.current
}

func (c *Collector) GetLogs() []LogEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]LogEntry, len(c.logs))
	copy(out, c.logs)
	return out
}
