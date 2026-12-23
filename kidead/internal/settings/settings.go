// SPDX-License-Identifier: Apache-2.0

package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type ServerSettings struct {
	ServerName           string `json:"serverName"`
	Theme                string `json:"theme"` // "dark" | "light"
	SidebarCollapsed     bool   `json:"sidebarCollapsed"`
	CompactTables        bool   `json:"compactTables"`
	ShowOperationalHints bool   `json:"showOperationalHints"`
}

type Manager struct {
	mu       sync.RWMutex
	filePath string
	current  ServerSettings
}

func NewManager(dataDir string) *Manager {
	m := &Manager{
		filePath: filepath.Join(dataDir, "settings.json"),
		current: ServerSettings{
			ServerName:           "KIDEA Server",
			Theme:                "dark",
			SidebarCollapsed:     false,
			CompactTables:        false,
			ShowOperationalHints: true,
		},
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
	var st ServerSettings
	if err := json.Unmarshal(data, &st); err == nil {
		if st.ServerName == "" || st.ServerName == "kOS Server" {
			st.ServerName = "KIDEA Server"
		}
		if st.Theme != "dark" && st.Theme != "light" {
			st.Theme = "dark"
		}
		m.current = st
	}
}

func (m *Manager) saveLocked() {
	data, err := json.MarshalIndent(m.current, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.filePath, data, 0o644)
	}
}

func (m *Manager) Get() ServerSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current
}

// Reload refreshes in-memory settings from settings.json after a backup restore.
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return err
	}
	var st ServerSettings
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	if st.ServerName == "" || st.ServerName == "kOS Server" {
		st.ServerName = "KIDEA Server"
	}
	if st.Theme != "dark" && st.Theme != "light" {
		st.Theme = "dark"
	}
	m.current = st
	return nil
}

func (m *Manager) Update(in ServerSettings) ServerSettings {
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.ServerName != "" {
		m.current.ServerName = in.ServerName
	}
	if in.Theme == "dark" || in.Theme == "light" {
		m.current.Theme = in.Theme
	}
	m.current.SidebarCollapsed = in.SidebarCollapsed
	m.current.CompactTables = in.CompactTables
	m.current.ShowOperationalHints = in.ShowOperationalHints
	m.saveLocked()
	return m.current
}
