// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { Bell, CheckCircle2, Mail, Send, Webhook, XCircle } from 'lucide-react';
import { api } from '../../api';
import type { NotificationPublicConfig, NotificationUpdateRequest } from '../../types';

interface NotificationsSettingsPanelProps {
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

const emptyDraft: NotificationPublicConfig = {
  enabled: false,
  cooldownMinutes: 30,
  rules: {
    diskThresholdPct: 85,
    cpuTempThresholdC: 80,
    alertDiskFull: true,
    alertCPUTemp: true,
    alertSMARTFail: true,
    alertBackupFail: true,
    alertFleetOffline: true,
  },
  telegram: { enabled: false, chatId: '', hasBotToken: false },
  ntfy: { enabled: false, serverUrl: 'https://ntfy.sh', topic: '', hasToken: false },
  webhook: { enabled: false, url: '', hasBearerToken: false },
  smtp: { enabled: false, host: '', port: 587, username: '', from: '', to: '', hasPassword: false },
  history: [],
};

export const NotificationsSettingsPanel: React.FC<NotificationsSettingsPanelProps> = ({ onToast }) => {
  const [cfg, setCfg] = useState<NotificationPublicConfig>(emptyDraft);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const [botToken, setBotToken] = useState('');
  const [ntfyToken, setNtfyToken] = useState('');
  const [webhookToken, setWebhookToken] = useState('');
  const [smtpPassword, setSmtpPassword] = useState('');

  const loadConfig = async () => {
    setLoading(true);
    setErr(null);
    try {
      const data = await api.getNotificationsConfig();
      setCfg(data);
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Gagal memuat pengaturan notifikasi.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadConfig();
  }, []);

  const buildPayload = (): NotificationUpdateRequest => ({
    enabled: cfg.enabled,
    cooldownMinutes: cfg.cooldownMinutes,
    rules: cfg.rules,
    telegram: {
      enabled: cfg.telegram.enabled,
      chatId: cfg.telegram.chatId,
      botToken: botToken.trim() || undefined,
    },
    ntfy: {
      enabled: cfg.ntfy.enabled,
      serverUrl: cfg.ntfy.serverUrl,
      topic: cfg.ntfy.topic,
      token: ntfyToken.trim() || undefined,
    },
    webhook: {
      enabled: cfg.webhook.enabled,
      url: cfg.webhook.url,
      bearerToken: webhookToken.trim() || undefined,
    },
    smtp: {
      enabled: cfg.smtp.enabled,
      host: cfg.smtp.host,
      port: cfg.smtp.port,
      username: cfg.smtp.username,
      from: cfg.smtp.from,
      to: cfg.smtp.to,
      password: smtpPassword || undefined,
    },
  });

  const handleSave = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setSaving(true);
    try {
      const updated = await api.saveNotificationsConfig(buildPayload());
      setCfg(updated);
      setBotToken('');
      setNtfyToken('');
      setWebhookToken('');
      setSmtpPassword('');
      onToast('success', 'Pengaturan notifikasi proaktif disimpan.');
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Gagal menyimpan pengaturan notifikasi.');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async (channel: string) => {
    setTesting(channel);
    try {
      // Save any typed credentials first before triggering test
      const updated = await api.saveNotificationsConfig(buildPayload());
      setCfg(updated);
      setBotToken('');
      setNtfyToken('');
      setWebhookToken('');
      setSmtpPassword('');

      const res = await api.testNotification(channel);
      if (!res.results || res.results.length === 0) {
        onToast('info', 'Aktifkan setidaknya satu kanal terlebih dahulu untuk menguji.');
      } else {
        const failed = res.results.filter((r) => !r.sent);
        if (failed.length === 0) {
          onToast('success', `Tes notifikasi terkirim via ${res.results.map((r) => r.channel).join(', ')}.`);
        } else {
          onToast('error', `Gagal pada ${failed[0].channel}: ${failed[0].error || 'periksa konfigurasi'}`);
        }
      }
      await loadConfig();
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Tes notifikasi gagal.');
    } finally {
      setTesting(null);
    }
  };

  if (loading) {
    return <p className="text-xs text-[var(--text-secondary)] py-2">Memuat konfigurasi notifikasi...</p>;
  }

  if (err) {
    return (
      <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 text-xs text-[var(--text-secondary)]">
        {err}
      </div>
    );
  }

  return (
    <form onSubmit={handleSave} className="space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5">
        <div className="flex items-start gap-2.5 min-w-0">
          <Bell className="w-4 h-4 text-[var(--accent)] mt-0.5 shrink-0" strokeWidth={1.6} />
          <div>
            <div className="font-medium text-[var(--text-primary)]">Aktifkan Peringatan Proaktif</div>
            <p className="kidea-caption">
              Kirim peringatan otomatis ke perangkat Anda saat kapasitas disk kritis, suhu tinggi, S.M.A.R.T bermasalah, atau backup gagal.
            </p>
          </div>
        </div>
        <label className="inline-flex items-center gap-2 cursor-pointer shrink-0">
          <input
            type="checkbox"
            checked={cfg.enabled}
            onChange={(e) => setCfg({ ...cfg, enabled: e.target.checked })}
          />
          <span className="font-medium text-[var(--text-primary)]">{cfg.enabled ? 'Aktif' : 'Nonaktif'}</span>
        </label>
      </div>

      {/* Rules & Thresholds */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div>
          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Ambang Disk Penuh (%)</label>
          <input
            type="number"
            min={50}
            max={99}
            value={cfg.rules.diskThresholdPct}
            onChange={(e) =>
              setCfg({
                ...cfg,
                rules: { ...cfg.rules, diskThresholdPct: Number(e.target.value) || 85 },
              })
            }
            className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
          />
        </div>
        <div>
          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Ambang Suhu CPU (°C)</label>
          <input
            type="number"
            min={40}
            max={120}
            value={cfg.rules.cpuTempThresholdC}
            onChange={(e) =>
              setCfg({
                ...cfg,
                rules: { ...cfg.rules, cpuTempThresholdC: Number(e.target.value) || 80 },
              })
            }
            className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
          />
        </div>
        <div>
          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Jeda Ulang Alert (Menit)</label>
          <input
            type="number"
            min={1}
            max={1440}
            value={cfg.cooldownMinutes}
            onChange={(e) => setCfg({ ...cfg, cooldownMinutes: Number(e.target.value) || 30 })}
            className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
          />
        </div>
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
        {[
          { key: 'alertDiskFull' as const, label: 'Disk Hampir Penuh' },
          { key: 'alertCPUTemp' as const, label: 'Suhu CPU Tinggi' },
          { key: 'alertSMARTFail' as const, label: 'S.M.A.R.T Gagal' },
          { key: 'alertBackupFail' as const, label: 'Backup Gagal' },
          { key: 'alertFleetOffline' as const, label: 'Node Fleet Terputus / Pulih' },
        ].map((rule) => (
          <label
            key={rule.key}
            className="flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-inset)] px-2.5 py-2 cursor-pointer"
          >
            <input
              type="checkbox"
              checked={cfg.rules[rule.key]}
              onChange={(e) =>
                setCfg({ ...cfg, rules: { ...cfg.rules, [rule.key]: e.target.checked } })
              }
            />
            <span className="text-[11px] text-[var(--text-primary)]">{rule.label}</span>
          </label>
        ))}
      </div>

      {/* Channels */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        {/* Telegram */}
        <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2.5">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-1.5">
              <Send className="w-3.5 h-3.5 text-[var(--accent)]" /> Telegram Bot
            </span>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.telegram.enabled}
                onChange={(e) =>
                  setCfg({ ...cfg, telegram: { ...cfg.telegram, enabled: e.target.checked } })
                }
              />
              <span>Aktif</span>
            </label>
          </div>
          <input
            type="password"
            value={botToken}
            onChange={(e) => setBotToken(e.target.value)}
            placeholder={cfg.telegram.hasBotToken ? 'Bot Token tersimpan (kosongkan jika tetap)' : 'Bot Token (@BotFather)'}
            className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
          />
          <div className="flex gap-2">
            <input
              value={cfg.telegram.chatId}
              onChange={(e) =>
                setCfg({ ...cfg, telegram: { ...cfg.telegram, chatId: e.target.value } })
              }
              placeholder="Chat ID (mis. 123456789)"
              className="kidea-input flex-1 px-2.5 py-1.5 text-xs font-mono"
            />
            <button
              type="button"
              disabled={testing !== null}
              onClick={() => handleTest('telegram')}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] shrink-0"
            >
              {testing === 'telegram' ? 'Menguji...' : 'Tes'}
            </button>
          </div>
        </div>

        {/* ntfy */}
        <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2.5">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-1.5">
              <Bell className="w-3.5 h-3.5 text-[var(--accent)]" /> ntfy Push
            </span>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.ntfy.enabled}
                onChange={(e) => setCfg({ ...cfg, ntfy: { ...cfg.ntfy, enabled: e.target.checked } })}
              />
              <span>Aktif</span>
            </label>
          </div>
          <input
            value={cfg.ntfy.serverUrl}
            onChange={(e) => setCfg({ ...cfg, ntfy: { ...cfg.ntfy, serverUrl: e.target.value } })}
            placeholder="https://ntfy.sh"
            className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
          />
          <div className="flex gap-2">
            <input
              value={cfg.ntfy.topic}
              onChange={(e) => setCfg({ ...cfg, ntfy: { ...cfg.ntfy, topic: e.target.value } })}
              placeholder="Nama topik rahasia"
              className="kidea-input flex-1 px-2.5 py-1.5 text-xs font-mono"
            />
            <button
              type="button"
              disabled={testing !== null}
              onClick={() => handleTest('ntfy')}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] shrink-0"
            >
              {testing === 'ntfy' ? 'Menguji...' : 'Tes'}
            </button>
          </div>
          <input
            type="password"
            value={ntfyToken}
            onChange={(e) => setNtfyToken(e.target.value)}
            placeholder={cfg.ntfy.hasToken ? 'Token tersimpan (opsional)' : 'Bearer token (opsional)'}
            className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
          />
        </div>

        {/* Webhook */}
        <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2.5">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-1.5">
              <Webhook className="w-3.5 h-3.5 text-[var(--accent)]" /> Webhook (Discord / Slack / WA)
            </span>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.webhook.enabled}
                onChange={(e) =>
                  setCfg({ ...cfg, webhook: { ...cfg.webhook, enabled: e.target.checked } })
                }
              />
              <span>Aktif</span>
            </label>
          </div>
          <div className="flex gap-2">
            <input
              value={cfg.webhook.url}
              onChange={(e) => setCfg({ ...cfg, webhook: { ...cfg.webhook, url: e.target.value } })}
              placeholder="https://discord.com/api/webhooks/..."
              className="kidea-input flex-1 px-2.5 py-1.5 text-xs font-mono"
            />
            <button
              type="button"
              disabled={testing !== null}
              onClick={() => handleTest('webhook')}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] shrink-0"
            >
              {testing === 'webhook' ? 'Menguji...' : 'Tes'}
            </button>
          </div>
          <input
            type="password"
            value={webhookToken}
            onChange={(e) => setWebhookToken(e.target.value)}
            placeholder={cfg.webhook.hasBearerToken ? 'Bearer token tersimpan' : 'Bearer token (opsional)'}
            className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
          />
        </div>

        {/* Email SMTP */}
        <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-1.5">
              <Mail className="w-3.5 h-3.5 text-[var(--accent)]" /> Email SMTP
            </span>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={cfg.smtp.enabled}
                onChange={(e) => setCfg({ ...cfg, smtp: { ...cfg.smtp, enabled: e.target.checked } })}
              />
              <span>Aktif</span>
            </label>
          </div>
          <div className="grid grid-cols-3 gap-2">
            <input
              value={cfg.smtp.host}
              onChange={(e) => setCfg({ ...cfg, smtp: { ...cfg.smtp, host: e.target.value } })}
              placeholder="smtp.gmail.com"
              className="kidea-input col-span-2 px-2.5 py-1.5 text-xs font-mono"
            />
            <input
              type="number"
              value={cfg.smtp.port}
              onChange={(e) =>
                setCfg({ ...cfg, smtp: { ...cfg.smtp, port: Number(e.target.value) || 587 } })
              }
              placeholder="587"
              className="kidea-input px-2.5 py-1.5 text-xs font-mono"
            />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <input
              value={cfg.smtp.from}
              onChange={(e) => setCfg({ ...cfg, smtp: { ...cfg.smtp, from: e.target.value } })}
              placeholder="Pengirim (From)"
              className="kidea-input px-2.5 py-1.5 text-xs"
            />
            <input
              value={cfg.smtp.to}
              onChange={(e) => setCfg({ ...cfg, smtp: { ...cfg.smtp, to: e.target.value } })}
              placeholder="Penerima (To)"
              className="kidea-input px-2.5 py-1.5 text-xs"
            />
          </div>
          <div className="flex gap-2">
            <input
              value={cfg.smtp.username}
              onChange={(e) => setCfg({ ...cfg, smtp: { ...cfg.smtp, username: e.target.value } })}
              placeholder="Username SMTP"
              className="kidea-input flex-1 px-2.5 py-1.5 text-xs"
            />
            <input
              type="password"
              value={smtpPassword}
              onChange={(e) => setSmtpPassword(e.target.value)}
              placeholder={cfg.smtp.hasPassword ? 'Sandi tersimpan' : 'Sandi / App Password'}
              className="kidea-input flex-1 px-2.5 py-1.5 text-xs"
            />
            <button
              type="button"
              disabled={testing !== null}
              onClick={() => handleTest('smtp')}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] shrink-0"
            >
              {testing === 'smtp' ? 'Menguji...' : 'Tes'}
            </button>
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 pt-1">
        <button type="submit" disabled={saving} className="kidea-btn-primary px-4 py-2 text-xs font-medium">
          {saving ? 'Menyimpan...' : 'Simpan Pengaturan Notifikasi'}
        </button>
        <button
          type="button"
          disabled={testing !== null}
          onClick={() => handleTest('all')}
          className="kidea-btn-secondary px-3 py-2 text-xs"
        >
          {testing === 'all' ? 'Menguji semua...' : 'Kirim Tes ke Semua Kanal Aktif'}
        </button>
      </div>

      {cfg.history && cfg.history.length > 0 && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 space-y-2">
          <div className="font-medium text-[var(--text-primary)]">Riwayat Pengiriman Terakhir</div>
          <div className="space-y-1.5 max-h-40 overflow-y-auto">
            {cfg.history.slice(0, 8).map((item) => (
              <div
                key={item.id}
                className="flex flex-wrap items-center justify-between gap-2 text-[11px] py-1 border-b border-[var(--border-subtle)] last:border-b-0"
              >
                <span className="inline-flex items-center gap-1.5 min-w-0">
                  {item.delivered ? (
                    <CheckCircle2 className="w-3.5 h-3.5 text-[var(--status-success)] shrink-0" />
                  ) : (
                    <XCircle className="w-3.5 h-3.5 text-[var(--status-danger)] shrink-0" />
                  )}
                  <span className="font-mono uppercase text-[var(--accent)]">{item.channel}</span>
                  <span className="text-[var(--text-primary)] truncate">{item.title}</span>
                  {item.error && <span className="text-[var(--status-danger)] truncate">· {item.error}</span>}
                </span>
                <span className="kidea-caption font-mono shrink-0">{item.timestamp}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </form>
  );
};
