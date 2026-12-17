// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"encoding/json"
	"io"
	"kidead/internal/system"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNotify_ChannelsSecretRedactionAndCooldown(t *testing.T) {
	var mu sync.Mutex
	var telegramHits, ntfyHits, webhookHits int
	var lastAuthWebhook, lastNtfyTitle string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/bot"):
			telegramHits++
		case strings.HasPrefix(r.URL.Path, "/kidea-topic"):
			ntfyHits++
			lastNtfyTitle = r.Header.Get("Title")
		case r.URL.Path == "/hook":
			webhookHits++
			lastAuthWebhook = r.Header.Get("Authorization")
			var parsed map[string]any
			if err := json.Unmarshal(body, &parsed); err != nil || parsed["product"] != "KideaOS" {
				t.Errorf("invalid webhook JSON payload: %s", string(body))
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), nil)
	mgr.telegramAPIBase = srv.URL

	curTime := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return curTime }

	var req UpdateConfigRequest
	req.Enabled = true
	req.CooldownMinutes = 30
	req.Rules = RulesConfig{
		DiskThresholdPct:  85,
		CPUTempThresholdC: 80,
		AlertDiskFull:     true,
		AlertCPUTemp:      true,
		AlertSMARTFail:    true,
		AlertBackupFail:   true,
	}
	req.Telegram.Enabled = true
	req.Telegram.BotToken = "123456:SECRET_TG_TOKEN"
	req.Telegram.ChatID = "-100999"

	req.Ntfy.Enabled = true
	req.Ntfy.ServerURL = srv.URL
	req.Ntfy.Topic = "kidea-topic"
	req.Ntfy.Token = "tk_ntfy_secret"

	req.Webhook.Enabled = true
	req.Webhook.URL = srv.URL + "/hook"
	req.Webhook.BearerToken = "wh_bearer_secret"

	pub, err := mgr.UpdateConfig(req)
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	rawPub, _ := json.Marshal(pub)
	for _, secret := range []string{"SECRET_TG_TOKEN", "tk_ntfy_secret", "wh_bearer_secret"} {
		if strings.Contains(string(rawPub), secret) {
			t.Fatalf("secret %s leaked in PublicConfig JSON: %s", secret, string(rawPub))
		}
	}
	if !pub.Telegram.HasBotToken || !pub.Ntfy.HasToken || !pub.Webhook.HasBearerToken {
		t.Fatalf("expected Has* flags true: %+v", pub)
	}

	// Partial update leaving token blank must preserve existing secret
	req.Webhook.BearerToken = ""
	if _, err := mgr.UpdateConfig(req); err != nil {
		t.Fatalf("partial UpdateConfig failed: %v", err)
	}

	// EvaluateMetrics below threshold -> no alerts
	mgr.EvaluateMetrics(context.Background(), system.SystemMetrics{
		Disks: []system.DiskInfo{{Device: "/dev/sda2", MountPoint: "/", TotalBytes: 1000, UsedPercent: 60}},
	})
	if webhookHits != 0 || telegramHits != 0 || ntfyHits != 0 {
		t.Fatalf("expected zero alerts below threshold")
	}

	// Above threshold -> fires all 3 enabled channels once
	mgr.EvaluateMetrics(context.Background(), system.SystemMetrics{
		Disks: []system.DiskInfo{{Device: "/dev/sda2", MountPoint: "/", TotalBytes: 1000, UsedPercent: 91}},
	})
	if telegramHits != 1 || ntfyHits != 1 || webhookHits != 1 {
		t.Fatalf("expected 1 hit per channel, got tg=%d ntfy=%d hook=%d", telegramHits, ntfyHits, webhookHits)
	}
	if lastAuthWebhook != "Bearer wh_bearer_secret" || lastNtfyTitle == "" {
		t.Fatalf("unexpected headers auth=%q title=%q", lastAuthWebhook, lastNtfyTitle)
	}

	// Second evaluation 5 minutes later -> suppressed by 30m cooldown
	curTime = curTime.Add(5 * time.Minute)
	mgr.EvaluateMetrics(context.Background(), system.SystemMetrics{
		Disks: []system.DiskInfo{{Device: "/dev/sda2", MountPoint: "/", TotalBytes: 1000, UsedPercent: 92}},
	})
	if webhookHits != 1 {
		t.Fatalf("expected cooldown to suppress duplicate alert, got %d hits", webhookHits)
	}

	// After 31 minutes -> delivers again
	curTime = curTime.Add(31 * time.Minute)
	mgr.EvaluateMetrics(context.Background(), system.SystemMetrics{
		Disks: []system.DiskInfo{{Device: "/dev/sda2", MountPoint: "/", TotalBytes: 1000, UsedPercent: 93}},
	})
	if webhookHits != 2 {
		t.Fatalf("expected delivery after cooldown expiry, got %d hits", webhookHits)
	}
}
