// SPDX-License-Identifier: Apache-2.0

package notify

import "time"

type RulesConfig struct {
	DiskThresholdPct  int  `json:"diskThresholdPct"`
	CPUTempThresholdC int  `json:"cpuTempThresholdC"`
	AlertDiskFull     bool `json:"alertDiskFull"`
	AlertCPUTemp      bool `json:"alertCPUTemp"`
	AlertSMARTFail    bool `json:"alertSMARTFail"`
	AlertBackupFail   bool `json:"alertBackupFail"`
	AlertFleetOffline bool `json:"alertFleetOffline"`
}

type TelegramConfig struct {
	Enabled  bool   `json:"enabled"`
	BotToken string `json:"botToken,omitempty"`
	ChatID   string `json:"chatId"`
}

type NtfyConfig struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"serverUrl"`
	Topic     string `json:"topic"`
	Token     string `json:"token,omitempty"`
}

type WebhookConfig struct {
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	BearerToken string `json:"bearerToken,omitempty"`
}

type SMTPConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
}

type StoredConfig struct {
	Enabled         bool           `json:"enabled"`
	CooldownMinutes int            `json:"cooldownMinutes"`
	Rules           RulesConfig    `json:"rules"`
	Telegram        TelegramConfig `json:"telegram"`
	Ntfy            NtfyConfig     `json:"ntfy"`
	Webhook         WebhookConfig  `json:"webhook"`
	SMTP            SMTPConfig     `json:"smtp"`
}

type TelegramPublicConfig struct {
	Enabled     bool   `json:"enabled"`
	ChatID      string `json:"chatId"`
	HasBotToken bool   `json:"hasBotToken"`
}

type NtfyPublicConfig struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"serverUrl"`
	Topic     string `json:"topic"`
	HasToken  bool   `json:"hasToken"`
}

type WebhookPublicConfig struct {
	Enabled        bool   `json:"enabled"`
	URL            string `json:"url"`
	HasBearerToken bool   `json:"hasBearerToken"`
}

type SMTPPublicConfig struct {
	Enabled     bool   `json:"enabled"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	From        string `json:"from"`
	To          string `json:"to"`
	HasPassword bool   `json:"hasPassword"`
}

type DeliveryRecord struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Channel   string `json:"channel"`
	Severity  string `json:"severity"`
	Title     string `json:"title"`
	Delivered bool   `json:"delivered"`
	Error     string `json:"error,omitempty"`
}

type PublicConfig struct {
	Enabled         bool                 `json:"enabled"`
	CooldownMinutes int                  `json:"cooldownMinutes"`
	Rules           RulesConfig          `json:"rules"`
	Telegram        TelegramPublicConfig `json:"telegram"`
	Ntfy            NtfyPublicConfig     `json:"ntfy"`
	Webhook         WebhookPublicConfig  `json:"webhook"`
	SMTP            SMTPPublicConfig     `json:"smtp"`
	History         []DeliveryRecord     `json:"history"`
}

type UpdateConfigRequest struct {
	Enabled         bool        `json:"enabled"`
	CooldownMinutes int         `json:"cooldownMinutes"`
	Rules           RulesConfig `json:"rules"`
	Telegram        struct {
		Enabled       bool   `json:"enabled"`
		BotToken      string `json:"botToken,omitempty"`
		ClearBotToken bool   `json:"clearBotToken,omitempty"`
		ChatID        string `json:"chatId"`
	} `json:"telegram"`
	Ntfy struct {
		Enabled    bool   `json:"enabled"`
		ServerURL  string `json:"serverUrl"`
		Topic      string `json:"topic"`
		Token      string `json:"token,omitempty"`
		ClearToken bool   `json:"clearToken,omitempty"`
	} `json:"ntfy"`
	Webhook struct {
		Enabled          bool   `json:"enabled"`
		URL              string `json:"url"`
		BearerToken      string `json:"bearerToken,omitempty"`
		ClearBearerToken bool   `json:"clearBearerToken,omitempty"`
	} `json:"webhook"`
	SMTP struct {
		Enabled       bool   `json:"enabled"`
		Host          string `json:"host"`
		Port          int    `json:"port"`
		Username      string `json:"username"`
		Password      string `json:"password,omitempty"`
		ClearPassword bool   `json:"clearPassword,omitempty"`
		From          string `json:"from"`
		To            string `json:"to"`
	} `json:"smtp"`
}

type AlertEvent struct {
	Key       string
	Severity  string // "info" | "warning" | "critical"
	Title     string
	Message   string
	Source    string
	Timestamp time.Time
}

type DeliveryResult struct {
	Channel string `json:"channel"`
	Sent    bool   `json:"sent"`
	Error   string `json:"error,omitempty"`
}

type persistedFile struct {
	Config  StoredConfig     `json:"config"`
	History []DeliveryRecord `json:"history"`
}
