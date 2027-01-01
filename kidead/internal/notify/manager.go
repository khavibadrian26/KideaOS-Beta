// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"kidead/internal/helperproto"
	"kidead/internal/system"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Manager evaluates host health thresholds and dispatches notifications with cooldown anti-spam.
type Manager struct {
	mu              sync.Mutex
	filePath        string
	cfg             StoredConfig
	history         []DeliveryRecord
	lastSent        map[string]time.Time
	logFn           func(level, source, msg string)
	telegramAPIBase string
	nowFn           func() time.Time
}

func defaultConfig() StoredConfig {
	return StoredConfig{
		Enabled:         false,
		CooldownMinutes: 30,
		Rules: RulesConfig{
			DiskThresholdPct:  85,
			CPUTempThresholdC: 80,
			AlertDiskFull:     true,
			AlertCPUTemp:      true,
			AlertSMARTFail:    true,
			AlertBackupFail:   true,
			AlertFleetOffline: true,
		},
		Ntfy: NtfyConfig{
			ServerURL: "https://ntfy.sh",
		},
		SMTP: SMTPConfig{
			Port: 587,
		},
	}
}

func NewManager(dataDir string, logFn func(level, source, msg string)) *Manager {
	if logFn == nil {
		logFn = func(string, string, string) {}
	}
	m := &Manager{
		filePath:        filepath.Join(dataDir, "notifications.json"),
		cfg:             defaultConfig(),
		lastSent:        make(map[string]time.Time),
		logFn:           logFn,
		telegramAPIBase: defaultTelegramAPIBase,
		nowFn:           time.Now,
	}
	m.load()
	return m
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		return
	}
	var pf persistedFile
	if json.Unmarshal(raw, &pf) != nil {
		return
	}
	cfg := pf.Config
	if cfg.CooldownMinutes <= 0 {
		cfg.CooldownMinutes = 30
	}
	if cfg.Rules.DiskThresholdPct <= 0 || cfg.Rules.DiskThresholdPct > 99 {
		cfg.Rules.DiskThresholdPct = 85
	}
	if cfg.Rules.CPUTempThresholdC <= 0 || cfg.Rules.CPUTempThresholdC > 120 {
		cfg.Rules.CPUTempThresholdC = 80
	}
	if cfg.Ntfy.ServerURL == "" {
		cfg.Ntfy.ServerURL = "https://ntfy.sh"
	}
	if cfg.SMTP.Port <= 0 {
		cfg.SMTP.Port = 587
	}
	m.cfg = cfg
	m.history = pf.History
}

// Reload re-reads notifications.json from disk (e.g. after full-server restore) under the write mutex.
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var pf persistedFile
	if err := json.Unmarshal(raw, &pf); err != nil {
		return fmt.Errorf("notifications.json tidak valid: %w", err)
	}
	cfg := pf.Config
	if cfg.CooldownMinutes <= 0 {
		cfg.CooldownMinutes = 30
	}
	if cfg.Rules.DiskThresholdPct <= 0 || cfg.Rules.DiskThresholdPct > 99 {
		cfg.Rules.DiskThresholdPct = 85
	}
	if cfg.Rules.CPUTempThresholdC <= 0 || cfg.Rules.CPUTempThresholdC > 120 {
		cfg.Rules.CPUTempThresholdC = 80
	}
	if cfg.Ntfy.ServerURL == "" {
		cfg.Ntfy.ServerURL = "https://ntfy.sh"
	}
	if cfg.SMTP.Port <= 0 {
		cfg.SMTP.Port = 587
	}
	m.cfg = cfg
	m.history = append([]DeliveryRecord(nil), pf.History...)
	m.lastSent = make(map[string]time.Time)
	return nil
}

func (m *Manager) saveLocked() {
	if len(m.history) > 50 {
		m.history = m.history[:50]
	}
	raw, err := json.MarshalIndent(persistedFile{
		Config:  m.cfg,
		History: m.history,
	}, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.filePath, raw, 0o600)
	}
}

func (m *Manager) GetPublicConfig() PublicConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return PublicConfig{
		Enabled:         m.cfg.Enabled,
		CooldownMinutes: m.cfg.CooldownMinutes,
		Rules:           m.cfg.Rules,
		Telegram: TelegramPublicConfig{
			Enabled:     m.cfg.Telegram.Enabled,
			ChatID:      m.cfg.Telegram.ChatID,
			HasBotToken: m.cfg.Telegram.BotToken != "",
		},
		Ntfy: NtfyPublicConfig{
			Enabled:   m.cfg.Ntfy.Enabled,
			ServerURL: m.cfg.Ntfy.ServerURL,
			Topic:     m.cfg.Ntfy.Topic,
			HasToken:  m.cfg.Ntfy.Token != "",
		},
		Webhook: WebhookPublicConfig{
			Enabled:        m.cfg.Webhook.Enabled,
			URL:            m.cfg.Webhook.URL,
			HasBearerToken: m.cfg.Webhook.BearerToken != "",
		},
		SMTP: SMTPPublicConfig{
			Enabled:     m.cfg.SMTP.Enabled,
			Host:        m.cfg.SMTP.Host,
			Port:        m.cfg.SMTP.Port,
			Username:    m.cfg.SMTP.Username,
			From:        m.cfg.SMTP.From,
			To:          m.cfg.SMTP.To,
			HasPassword: m.cfg.SMTP.Password != "",
		},
		History: append([]DeliveryRecord(nil), m.history...),
	}
}

func (m *Manager) UpdateConfig(req UpdateConfigRequest) (PublicConfig, error) {
	if req.Ntfy.Enabled && strings.TrimSpace(req.Ntfy.ServerURL) != "" {
		if _, err := validateHTTPURL(req.Ntfy.ServerURL); err != nil {
			return PublicConfig{}, err
		}
	}
	if req.Webhook.Enabled && strings.TrimSpace(req.Webhook.URL) != "" {
		if _, err := validateHTTPURL(req.Webhook.URL); err != nil {
			return PublicConfig{}, err
		}
	}

	m.mu.Lock()
	next := m.cfg
	next.Enabled = req.Enabled
	cd := req.CooldownMinutes
	if cd < 1 {
		cd = 30
	}
	if cd > 1440 {
		cd = 1440
	}
	next.CooldownMinutes = cd

	next.Rules = req.Rules
	if next.Rules.DiskThresholdPct < 50 || next.Rules.DiskThresholdPct > 99 {
		next.Rules.DiskThresholdPct = 85
	}
	if next.Rules.CPUTempThresholdC < 40 || next.Rules.CPUTempThresholdC > 120 {
		next.Rules.CPUTempThresholdC = 80
	}

	next.Telegram.Enabled = req.Telegram.Enabled
	next.Telegram.ChatID = strings.TrimSpace(req.Telegram.ChatID)
	if req.Telegram.ClearBotToken {
		next.Telegram.BotToken = ""
	} else if strings.TrimSpace(req.Telegram.BotToken) != "" {
		next.Telegram.BotToken = strings.TrimSpace(req.Telegram.BotToken)
	}

	next.Ntfy.Enabled = req.Ntfy.Enabled
	if strings.TrimSpace(req.Ntfy.ServerURL) != "" {
		next.Ntfy.ServerURL = strings.TrimSpace(req.Ntfy.ServerURL)
	}
	if next.Ntfy.ServerURL == "" {
		next.Ntfy.ServerURL = "https://ntfy.sh"
	}
	next.Ntfy.Topic = strings.TrimSpace(req.Ntfy.Topic)
	if req.Ntfy.ClearToken {
		next.Ntfy.Token = ""
	} else if strings.TrimSpace(req.Ntfy.Token) != "" {
		next.Ntfy.Token = strings.TrimSpace(req.Ntfy.Token)
	}

	next.Webhook.Enabled = req.Webhook.Enabled
	next.Webhook.URL = strings.TrimSpace(req.Webhook.URL)
	if req.Webhook.ClearBearerToken {
		next.Webhook.BearerToken = ""
	} else if strings.TrimSpace(req.Webhook.BearerToken) != "" {
		next.Webhook.BearerToken = strings.TrimSpace(req.Webhook.BearerToken)
	}

	next.SMTP.Enabled = req.SMTP.Enabled
	next.SMTP.Host = strings.TrimSpace(req.SMTP.Host)
	next.SMTP.Port = req.SMTP.Port
	if next.SMTP.Port <= 0 || next.SMTP.Port > 65535 {
		next.SMTP.Port = 587
	}
	next.SMTP.Username = strings.TrimSpace(req.SMTP.Username)
	next.SMTP.From = strings.TrimSpace(req.SMTP.From)
	next.SMTP.To = strings.TrimSpace(req.SMTP.To)
	if req.SMTP.ClearPassword {
		next.SMTP.Password = ""
	} else if req.SMTP.Password != "" {
		next.SMTP.Password = req.SMTP.Password
	}

	m.cfg = next
	m.saveLocked()
	m.mu.Unlock()

	m.logFn("INFO", "notify", "Konfigurasi notifikasi proaktif diperbarui")
	return m.GetPublicConfig(), nil
}

func (m *Manager) appendHistoryLocked(channel string, ev AlertEvent, err error) {
	rec := DeliveryRecord{
		ID:        fmt.Sprintf("%d-%s", m.nowFn().UnixNano(), channel),
		Timestamp: m.nowFn().Format(time.RFC3339),
		Channel:   channel,
		Severity:  ev.Severity,
		Title:     ev.Title,
		Delivered: err == nil,
	}
	if err != nil {
		rec.Error = err.Error()
	}
	m.history = append([]DeliveryRecord{rec}, m.history...)
	m.saveLocked()
}

func (m *Manager) dispatchToChannels(ctx context.Context, cfg StoredConfig, apiBase string, targetChannel string, ev AlertEvent) []DeliveryResult {
	var results []DeliveryResult

	run := func(ch string, fn func() error) {
		err := fn()
		res := DeliveryResult{Channel: ch, Sent: err == nil}
		if err != nil {
			res.Error = err.Error()
			m.logFn("WARN", "notify", fmt.Sprintf("Pengiriman notifikasi %s gagal: %v", ch, err))
		} else {
			m.logFn("INFO", "notify", fmt.Sprintf("Notifikasi %s terkirim: %s", ch, ev.Title))
		}
		m.mu.Lock()
		m.appendHistoryLocked(ch, ev, err)
		m.mu.Unlock()
		results = append(results, res)
	}

	wantAll := targetChannel == "" || targetChannel == "all"
	if (wantAll && cfg.Telegram.Enabled) || targetChannel == "telegram" {
		run("telegram", func() error { return sendTelegram(ctx, apiBase, cfg.Telegram, ev) })
	}
	if (wantAll && cfg.Ntfy.Enabled) || targetChannel == "ntfy" {
		run("ntfy", func() error { return sendNtfy(ctx, cfg.Ntfy, ev) })
	}
	if (wantAll && cfg.Webhook.Enabled) || targetChannel == "webhook" {
		run("webhook", func() error { return sendWebhook(ctx, cfg.Webhook, ev) })
	}
	if (wantAll && cfg.SMTP.Enabled) || targetChannel == "smtp" {
		run("smtp", func() error { return sendSMTP(ctx, cfg.SMTP, ev) })
	}
	return results
}

// Notify dispatches ev across enabled channels if notifications are enabled and key cooldown has elapsed.
func (m *Manager) Notify(ctx context.Context, ev AlertEvent) []DeliveryResult {
	m.mu.Lock()
	cfg := m.cfg
	apiBase := m.telegramAPIBase
	now := m.nowFn()
	if !cfg.Enabled {
		m.mu.Unlock()
		return nil
	}
	cooldown := time.Duration(cfg.CooldownMinutes) * time.Minute
	if ev.Key != "" {
		if prev, ok := m.lastSent[ev.Key]; ok && now.Sub(prev) < cooldown {
			m.mu.Unlock()
			return nil
		}
		m.lastSent[ev.Key] = now
	}
	m.mu.Unlock()

	if ev.Timestamp.IsZero() {
		ev.Timestamp = now
	}
	return m.dispatchToChannels(ctx, cfg, apiBase, "all", ev)
}

// TestChannel immediately triggers a diagnostic notification on a channel (ignoring global enable/cooldown).
func (m *Manager) TestChannel(ctx context.Context, channel string) []DeliveryResult {
	m.mu.Lock()
	cfg := m.cfg
	apiBase := m.telegramAPIBase
	now := m.nowFn()
	m.mu.Unlock()

	ev := AlertEvent{
		Key:       "test-" + channel,
		Severity:  "info",
		Title:     "Uji Notifikasi KideaOS",
		Message:   "Ini adalah pesan percobaan dari server KideaOS Anda. Kanal notifikasi berfungsi dengan baik.",
		Source:    "kidea-notify-test",
		Timestamp: now,
	}
	return m.dispatchToChannels(ctx, cfg, apiBase, strings.ToLower(strings.TrimSpace(channel)), ev)
}

// EvaluateMetrics inspects live host telemetry and fires cooldown-gated alerts for threshold breaches.
func (m *Manager) EvaluateMetrics(ctx context.Context, metrics system.SystemMetrics) {
	m.mu.Lock()
	enabled := m.cfg.Enabled
	rules := m.cfg.Rules
	m.mu.Unlock()
	if !enabled {
		return
	}

	if rules.AlertDiskFull {
		for _, d := range metrics.Disks {
			if d.TotalBytes > 0 && d.UsedPercent >= float64(rules.DiskThresholdPct) {
				m.Notify(ctx, AlertEvent{
					Key:      "disk-full:" + d.MountPoint,
					Severity: "warning",
					Title:    fmt.Sprintf("Ruang Disk %s Hampir Penuh (%.1f%%)", d.MountPoint, d.UsedPercent),
					Message:  fmt.Sprintf("Partisi %s (%s) terpakai %.1f%% (ambang batas %d%%). Segera bersihkan berkas atau tambah kapasitas.", d.MountPoint, d.Device, d.UsedPercent, rules.DiskThresholdPct),
					Source:   "telemetry",
				})
			}
		}
	}

	if rules.AlertCPUTemp && metrics.CPUTempC != nil && *metrics.CPUTempC >= float64(rules.CPUTempThresholdC) {
		m.Notify(ctx, AlertEvent{
			Key:      "cpu-temp-high",
			Severity: "critical",
			Title:    fmt.Sprintf("Suhu CPU Tinggi (%.1f°C)", *metrics.CPUTempC),
			Message:  fmt.Sprintf("Suhu CPU host %s mencapai %.1f°C (batas %d°C). Periksa aliran udara atau kipas pendingin.", metrics.Hostname, *metrics.CPUTempC, rules.CPUTempThresholdC),
			Source:   "telemetry",
		})
	}
}

func (m *Manager) AlertSMARTFailure(ctx context.Context, smart helperproto.DiskSMARTData) {
	m.mu.Lock()
	ok := m.cfg.Enabled && m.cfg.Rules.AlertSMARTFail
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Notify(ctx, AlertEvent{
		Key:      "smart-fail:" + smart.Device,
		Severity: "critical",
		Title:    fmt.Sprintf("Peringatan Keras S.M.A.R.T Disk /dev/%s", smart.Device),
		Message:  fmt.Sprintf("Disk %s (%s) melaporkan status %s: %s. Segera cadangkan data Anda.", smart.Device, smart.Model, smart.Status, smart.Detail),
		Source:   "smart",
	})
}

func (m *Manager) AlertBackupFailure(ctx context.Context, jobName string, err error) {
	m.mu.Lock()
	ok := m.cfg.Enabled && m.cfg.Rules.AlertBackupFail
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Notify(ctx, AlertEvent{
		Key:      "backup-fail:" + jobName,
		Severity: "critical",
		Title:    fmt.Sprintf("Tugas Backup Gagal: %s", jobName),
		Message:  fmt.Sprintf("Eksekusi backup '%s' mengalami kegagalan: %v", jobName, err),
		Source:   "backup",
	})
}

func (m *Manager) AlertFleetNodeOffline(ctx context.Context, nodeID, nodeName string) {
	m.mu.Lock()
	ok := m.cfg.Enabled && m.cfg.Rules.AlertFleetOffline
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Notify(ctx, AlertEvent{
		Key:      "fleet-offline:" + nodeID,
		Severity: "critical",
		Title:    fmt.Sprintf("Node Fleet Terputus: %s", nodeName),
		Message:  fmt.Sprintf("Node server '%s' (%s) berhenti mengirim heartbeat dan kini berstatus offline.", nodeName, nodeID),
		Source:   "fleet",
	})
}

func (m *Manager) AlertFleetNodeWarning(ctx context.Context, nodeID, nodeName string) {
	m.mu.Lock()
	ok := m.cfg.Enabled && m.cfg.Rules.AlertFleetOffline
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Notify(ctx, AlertEvent{
		Key:      "fleet-warning:" + nodeID,
		Severity: "warning",
		Title:    fmt.Sprintf("Beban Tinggi Node Fleet: %s", nodeName),
		Message:  fmt.Sprintf("Node server '%s' (%s) melaporkan beban CPU/RAM/Disk tinggi atau skor kesehatan menurun.", nodeName, nodeID),
		Source:   "fleet",
	})
}

func (m *Manager) AlertFleetNodeRecovered(ctx context.Context, nodeID, nodeName string) {
	m.mu.Lock()
	ok := m.cfg.Enabled && m.cfg.Rules.AlertFleetOffline
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Notify(ctx, AlertEvent{
		Key:      "fleet-recovered:" + nodeID,
		Severity: "info",
		Title:    fmt.Sprintf("Node Fleet Pulih: %s", nodeName),
		Message:  fmt.Sprintf("Node server '%s' (%s) kembali terhubung dan melaporkan heartbeat normal.", nodeName, nodeID),
		Source:   "fleet",
	})
}

// Start polls live telemetry every 60 seconds and triggers rule-based notifications.
func (m *Manager) Start(ctx context.Context, metricsFn func() system.SystemMetrics) {
	if metricsFn == nil {
		return
	}
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.EvaluateMetrics(ctx, metricsFn())
			}
		}
	}()
}
