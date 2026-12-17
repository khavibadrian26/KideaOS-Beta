// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultTelegramAPIBase = "https://api.telegram.org"

var sharedHTTPClient = &http.Client{Timeout: 10 * time.Second}

func validateHTTPURL(raw string) (string, error) {
	uStr := strings.TrimSpace(raw)
	if uStr == "" {
		return "", errors.New("URL tidak boleh kosong")
	}
	if strings.ContainsAny(uStr, "\r\n\x00") {
		return "", errors.New("URL mengandung karakter kontrol tidak valid")
	}
	u, err := url.Parse(uStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("URL harus menggunakan skema http:// atau https:// yang valid: %q", raw)
	}
	return uStr, nil
}

func headerClean(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", ""))
}

func sendTelegram(ctx context.Context, apiBase string, cfg TelegramConfig, ev AlertEvent) error {
	if strings.TrimSpace(cfg.BotToken) == "" || strings.TrimSpace(cfg.ChatID) == "" {
		return errors.New("Bot Token dan Chat ID Telegram wajib diisi")
	}
	base := strings.TrimRight(apiBase, "/")
	if base == "" {
		base = defaultTelegramAPIBase
	}
	target := fmt.Sprintf("%s/bot%s/sendMessage", base, url.PathEscape(strings.TrimSpace(cfg.BotToken)))
	bodyMap := map[string]any{
		"chat_id": strings.TrimSpace(cfg.ChatID),
		"text":    fmt.Sprintf("[KideaOS · %s] %s\n\n%s", strings.ToUpper(ev.Severity), ev.Title, ev.Message),
	}
	payload, _ := json.Marshal(bodyMap)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msgBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Telegram API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msgBytes)))
	}
	return nil
}

func sendNtfy(ctx context.Context, cfg NtfyConfig, ev AlertEvent) error {
	serverURL, err := validateHTTPURL(cfg.ServerURL)
	if err != nil {
		return fmt.Errorf("URL ntfy tidak valid: %w", err)
	}
	topic := strings.Trim(strings.TrimSpace(cfg.Topic), "/")
	if topic == "" || strings.ContainsAny(topic, " \r\n/?#") {
		return errors.New("topik ntfy tidak valid")
	}
	target := strings.TrimRight(serverURL, "/") + "/" + url.PathEscape(topic)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(ev.Message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", headerClean(ev.Title))
	if ev.Severity == "critical" {
		req.Header.Set("Priority", "urgent")
	} else if ev.Severity == "warning" {
		req.Header.Set("Priority", "high")
	} else {
		req.Header.Set("Priority", "default")
	}
	if strings.TrimSpace(cfg.Token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.Token))
	}

	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msgBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("ntfy HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msgBytes)))
	}
	return nil
}

func sendWebhook(ctx context.Context, cfg WebhookConfig, ev AlertEvent) error {
	target, err := validateHTTPURL(cfg.URL)
	if err != nil {
		return fmt.Errorf("URL webhook tidak valid: %w", err)
	}
	formatted := fmt.Sprintf("**[%s] %s**\n%s", strings.ToUpper(ev.Severity), ev.Title, ev.Message)
	payload, _ := json.Marshal(map[string]any{
		"product":   "KideaOS",
		"severity":  ev.Severity,
		"title":     ev.Title,
		"message":   ev.Message,
		"source":    ev.Source,
		"timestamp": ev.Timestamp.UTC().Format(time.RFC3339),
		// Direct compatibility with Discord, Slack, Mattermost, and WA webhook bridges:
		"content": formatted,
		"text":    formatted,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(cfg.BearerToken) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.BearerToken))
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msgBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Webhook HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msgBytes)))
	}
	return nil
}

func sendSMTP(ctx context.Context, cfg SMTPConfig, ev AlertEvent) error {
	host := headerClean(cfg.Host)
	from := headerClean(cfg.From)
	to := headerClean(cfg.To)
	if host == "" || from == "" || to == "" {
		return errors.New("Host, alamat pengirim (From), dan tujuan (To) SMTP wajib diisi")
	}
	port := cfg.Port
	if port <= 0 || port > 65535 {
		port = 587
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	msg := strings.Join([]string{
		"From: " + from,
		"To: " + to,
		fmt.Sprintf("Subject: [KideaOS %s] %s", strings.ToUpper(ev.Severity), headerClean(ev.Title)),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		ev.Message,
	}, "\r\n")

	var auth smtp.Auth
	if strings.TrimSpace(cfg.Username) != "" && cfg.Password != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, host)
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if port == 465 {
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer client.Close()
		if auth != nil {
			if err := client.Auth(auth); err != nil {
				return err
			}
		}
		if err := client.Mail(from); err != nil {
			return err
		}
		if err := client.Rcpt(to); err != nil {
			return err
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(msg)); err != nil {
			_ = w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return client.Quit()
	}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
