// SPDX-License-Identifier: Apache-2.0

package system

import "time"

type DiskInfo struct {
	Device      string  `json:"device"`
	MountPoint  string  `json:"mountPoint"`
	Filesystem  string  `json:"filesystem"`
	TotalBytes  uint64  `json:"totalBytes"`
	UsedBytes   uint64  `json:"usedBytes"`
	FreeBytes   uint64  `json:"freeBytes"`
	UsedPercent float64 `json:"usedPercent"`
	Health      string  `json:"health"`
	Temperature *int    `json:"temperature,omitempty"`
}

type NetInterface struct {
	Name    string `json:"name"`
	IPv4    string `json:"ipv4"`
	MAC     string `json:"mac"`
	Status  string `json:"status"`
	RxBytes uint64 `json:"rxBytes"`
	TxBytes uint64 `json:"txBytes"`
}

type HistoryPoint struct {
	Time       string  `json:"time"`
	CPUPercent float64 `json:"cpuPercent"`
	MemPercent float64 `json:"memPercent"`
	NetRxKBps  float64 `json:"netRxKBps"`
	NetTxKBps  float64 `json:"netTxKBps"`
}

type LogEntry struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Source    string `json:"source"`
	Message   string `json:"message"`
}

type SystemMetrics struct {
	Hostname        string         `json:"hostname"`
	OS              string         `json:"os"`
	Arch            string         `json:"arch"`
	KernelVersion   string         `json:"kernelVersion"`
	CPUModel        string         `json:"cpuModel"`
	CPUCores        int            `json:"cpuCores"`
	CPUPercent      float64        `json:"cpuPercent"`
	CPUTempC        *float64       `json:"cpuTempC,omitempty"`
	MemTotalBytes   uint64         `json:"memTotalBytes"`
	MemUsedBytes    uint64         `json:"memUsedBytes"`
	MemFreeBytes    uint64         `json:"memFreeBytes"`
	MemPercent      float64        `json:"memPercent"`
	UptimeSeconds   uint64         `json:"uptimeSeconds"`
	Disks           []DiskInfo     `json:"disks"`
	NetRxKBps       float64        `json:"netRxKBps"`
	NetTxKBps       float64        `json:"netTxKBps"`
	NetSupported    bool           `json:"netSupported"`
	NetInterfaces   []NetInterface `json:"netInterfaces,omitempty"`
	DockerAvailable bool           `json:"dockerAvailable"`
	HealthScore     int            `json:"healthScore"`
	HealthStatus    string         `json:"healthStatus"`
	Version         string         `json:"version"`
	BuildCommit     string         `json:"buildCommit,omitempty"`
	BuildTime       string         `json:"buildTime,omitempty"`
	Product         string         `json:"product"`
	Timestamp       time.Time      `json:"timestamp"`
	History         []HistoryPoint `json:"history"`
}
