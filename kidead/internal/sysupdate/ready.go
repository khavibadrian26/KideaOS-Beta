// SPDX-License-Identifier: Apache-2.0

package sysupdate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const ReadyMarkerFilename = "daemon-ready.json"

// DaemonReadyMarker is written atomically by kidead immediately after TCP/TLS
// socket bind succeeds so kidea-helper can verify post-upgrade health without
// needing outbound TCP sockets (preserving RestrictAddressFamilies=AF_UNIX AF_NETLINK).
type DaemonReadyMarker struct {
	Version         string `json:"version"`
	Commit          string `json:"commit"`
	PID             int    `json:"pid"`
	Scheme          string `json:"scheme"`
	Port            int    `json:"port"`
	ReadyAtUnixNano int64  `json:"readyAtUnixNano"`
	ReadyAt         string `json:"readyAt"`
}

func WriteDaemonReadyMarker(dataDir, version, commit, scheme string, port int) error {
	if dataDir == "" {
		return fmt.Errorf("dataDir kosong")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("gagal membuat direktori data: %w", err)
	}
	now := time.Now().UTC()
	marker := DaemonReadyMarker{
		Version:         version,
		Commit:          commit,
		PID:             os.Getpid(),
		Scheme:          scheme,
		Port:            port,
		ReadyAtUnixNano: now.UnixNano(),
		ReadyAt:         now.Format(time.RFC3339Nano),
	}
	raw, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	target := filepath.Join(dataDir, ReadyMarkerFilename)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("gagal menulis ready marker sementara: %w", err)
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("gagal memublikasikan ready marker: %w", err)
	}
	return nil
}

func ReadDaemonReadyMarker(path string) (DaemonReadyMarker, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return DaemonReadyMarker{}, err
	}
	var marker DaemonReadyMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		return DaemonReadyMarker{}, fmt.Errorf("daemon-ready.json tidak valid: %w", err)
	}
	return marker, nil
}
