// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { Server, Sliders, Sun, Moon, BookOpen, Palette, Bell, RefreshCw } from 'lucide-react';
import { api } from '../api';
import type { ServerSettings, SystemMetrics } from '../types';
import type { WallpaperState } from '../utils/wallpaperStore';
import { AppearanceControls } from './ui/PersonalizationPanel';
import { NotificationsSettingsPanel } from './ui/NotificationsSettingsPanel';
import { SystemUpdatePanel } from './ui/SystemUpdatePanel';
import { KideaLogo } from './ui/KideaLogo';

interface SettingsViewProps {
  settings: ServerSettings;
  metrics: SystemMetrics;
  onUpdate: (next: ServerSettings) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
  wallpaperState: WallpaperState;
  adaptiveToneLabel?: string;
  onSelectPresetWallpaper: (id: string) => void;
  onDimChange: (dim: number) => void;
  onLiveChange?: (live: boolean) => void;
  onPickCustomPhoto: (file: File) => void;
  onResetWallpaper: () => void;
}

const API_ENDPOINTS = [
  { method: 'GET', path: '/api/system/metrics', desc: 'Host CPU, memory, disk, interfaces, and health snapshot' },
  { method: 'GET', path: '/api/system/stream', desc: 'Server-Sent Events (SSE) real-time telemetry stream (2s)' },
  { method: 'GET/POST/DEL', path: '/api/storage/files', desc: 'NAS file browser directory listing, read, write, mkdir, delete' },
  { method: 'GET/POST/DEL', path: '/api/storage/shares', desc: 'Konfigurasi folder SMB dan izin pengguna' },
  { method: 'POST', path: '/api/storage/shares/sync', desc: 'Sync enabled SMB shares to Samba via kidea-helper' },
  { method: 'POST', path: '/api/storage/smb-users', desc: 'Manage isolated Samba user passwords via kidea-helper' },
  { method: 'GET', path: '/api/storage/smart', desc: 'Inspect drive S.M.A.R.T health telemetry via kidea-helper' },
  { method: 'POST', path: '/api/storage/usb/*', desc: 'Mount or safely unmount removable USB backup drives under /mnt/kidea-usb' },
  { method: 'GET/POST/DEL', path: '/api/backups/*', desc: 'Scheduled backup policies, snapshots (native AES-256/Restic/Rclone) & verified restore' },
  { method: 'GET/POST', path: '/api/notifications/*', desc: 'Proactive alert rules & Telegram/ntfy/Webhook/SMTP test delivery' },
  { method: 'GET/POST', path: '/api/remote/*', desc: 'Anti-CGNAT remote access status (LAN/Tailscale/Cloudflare), config & mobile QR PNG' },
  { method: 'ANY', path: '/app-proxy/*', desc: 'Authenticated reverse proxy for installed HTTP/HTTPS & loopback containers' },
  { method: 'GET/POST', path: '/api/setup/state', desc: 'Beginner onboarding wizard state persisted in SQLite' },
  { method: 'GET/POST', path: '/api/apps/*', desc: 'Container actions (install/start/stop/restart/uninstall), logs & Compose' },
  { method: 'GET/POST/DEL', path: '/api/fleet/nodes', desc: 'Multi-server Hub node registration & agent enrollment command' },
  { method: 'GET/POST', path: '/api/system/power', desc: 'Privileged helper availability status & admin re-authenticated reboot/shutdown/service restart' },
  { method: 'GET/POST', path: '/api/system/update/*', desc: 'OTA release check, offline .tar.gz verification, atomic upgrade & automatic/manual rollback via kidea-helper' },
  { method: 'GET/POST', path: '/api/auth/*', desc: 'Users CRUD, password management, login & session lock' },
];

export const SettingsView: React.FC<SettingsViewProps> = ({
  settings,
  metrics,
  onUpdate,
  onToast,
  wallpaperState,
  adaptiveToneLabel,
  onSelectPresetWallpaper,
  onDimChange,
  onLiveChange,
  onPickCustomPhoto,
  onResetWallpaper,
}) => {
  const [draft, setDraft] = useState<ServerSettings>(settings);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setDraft(settings);
  }, [settings]);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const updated = await api.updateSettings(draft);
      onUpdate(updated);
      onToast('success', 'Settings saved and applied.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div>
        <h1 className="text-xl font-medium text-[var(--text-primary)]">Settings</h1>
        <p className="text-xs text-[var(--text-secondary)]">
          Configure KIDEA Control appearance, server identity, table density, and inspect system metadata
        </p>
      </div>

      {/* Tampilan & Wallpaper */}
      <section aria-labelledby="tampilan-heading" className="kidea-panel p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2
              id="tampilan-heading"
              className="flex items-center gap-2 text-sm font-medium text-[var(--text-primary)]"
            >
              <Palette className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>Tampilan</span>
            </h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              Atur wallpaper latar, tingkat redup lapisan kaca, dan foto pribadi di perangkat ini.
            </p>
          </div>
        </div>

        <AppearanceControls
          state={wallpaperState}
          adaptiveToneLabel={adaptiveToneLabel}
          onSelectPreset={onSelectPresetWallpaper}
          onDimChange={onDimChange}
          onLiveChange={onLiveChange}
          onPickCustomPhoto={onPickCustomPhoto}
          onReset={onResetWallpaper}
        />
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <form onSubmit={handleSave} className="lg:col-span-2 kidea-panel p-5 space-y-5">
          <div className="flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
            <Sliders className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Interface & Identity Preferences
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-xs text-[var(--text-secondary)] mb-1">
                Server Display Name
              </label>
              <input
                value={draft.serverName}
                onChange={(e) => setDraft({ ...draft, serverName: e.target.value })}
                className="kidea-input w-full px-3 py-1.5 text-xs"
              />
            </div>

            <div>
              <label className="block text-xs text-[var(--text-secondary)] mb-1">
                Color Theme
              </label>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => setDraft({ ...draft, theme: 'dark' })}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-md border text-xs font-medium ${
                    draft.theme === 'dark'
                      ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                      : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                  }`}
                >
                  <Moon className="w-3.5 h-3.5" />
                  Dark Mode
                </button>
                <button
                  type="button"
                  onClick={() => setDraft({ ...draft, theme: 'light' })}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-md border text-xs font-medium ${
                    draft.theme === 'light'
                      ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                      : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                  }`}
                >
                  <Sun className="w-3.5 h-3.5" />
                  Light Mode
                </button>
              </div>
            </div>
          </div>

          <div className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)] text-xs">
            <label className="flex items-center justify-between gap-3 cursor-pointer">
              <div>
                <div className="font-medium text-[var(--text-primary)]">Compact Table Density</div>
                <div className="text-[11px] text-[var(--text-secondary)]">
                  Reduces cell padding across infrastructure tables for higher information density.
                </div>
              </div>
              <input
                type="checkbox"
                checked={draft.compactTables}
                onChange={(e) => setDraft({ ...draft, compactTables: e.target.checked })}
              />
            </label>

            <label className="flex items-center justify-between gap-3 cursor-pointer">
              <div>
                <div className="font-medium text-[var(--text-primary)]">Collapse Sidebar by Default</div>
                <div className="text-[11px] text-[var(--text-secondary)]">
                  Keep navigation compact in icon-rail mode on load.
                </div>
              </div>
              <input
                type="checkbox"
                checked={draft.sidebarCollapsed}
                onChange={(e) => setDraft({ ...draft, sidebarCollapsed: e.target.checked })}
              />
            </label>

            <label className="flex items-center justify-between gap-3 cursor-pointer">
              <div>
                <div className="font-medium text-[var(--text-primary)]">Operational Hints in Catalog</div>
                <div className="text-[11px] text-[var(--text-secondary)]">
                  Display configuration guidance notes on Application Catalog entries.
                </div>
              </div>
              <input
                type="checkbox"
                checked={draft.showOperationalHints}
                onChange={(e) => setDraft({ ...draft, showOperationalHints: e.target.checked })}
              />
            </label>
          </div>

          <div className="pt-2">
            <button
              type="submit"
              disabled={saving}
              className="kidea-btn-primary px-4 py-1.5 text-xs font-medium"
            >
              {saving ? 'Saving...' : 'Save Preferences'}
            </button>
          </div>
        </form>

        {/* System Metadata */}
        <div className="kidea-panel p-5 space-y-3 text-xs">
          <div className="flex items-center gap-2 font-medium text-[var(--text-primary)]">
            <Server className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            System Identity
          </div>
          <div className="divide-y divide-[var(--border-subtle)]">
            <div className="py-2 flex items-center justify-between">
              <span className="text-[var(--text-secondary)]">Brand</span>
              <KideaLogo variant="wordmark" className="h-4 w-auto" alt="KideaOS" />
            </div>
            <div className="py-2 flex justify-between">
              <span className="text-[var(--text-secondary)]">Product</span>
              <span className="font-mono text-[var(--text-primary)]">{metrics.product}</span>
            </div>
            <div className="py-2 flex justify-between">
              <span className="text-[var(--text-secondary)]">Version</span>
              <span className="font-mono text-[var(--text-primary)]">v{metrics.version}</span>
            </div>
            {metrics.buildCommit && (
              <div className="py-2 flex flex-wrap justify-between gap-1">
                <span className="text-[var(--text-secondary)]">Build server</span>
                <span className="font-mono break-all">{metrics.buildCommit}{metrics.buildTime && ' · ' + metrics.buildTime}</span>
              </div>
            )}
            <div className="py-2 flex justify-between">
              <span className="text-[var(--text-secondary)]">Hostname</span>
              <span className="font-mono text-[var(--text-primary)]">{metrics.hostname}</span>
            </div>
            <div className="py-2 flex justify-between">
              <span className="text-[var(--text-secondary)]">Architecture</span>
              <span className="font-mono text-[var(--text-primary)]">{metrics.os}/{metrics.arch}</span>
            </div>
            <div className="py-2 flex justify-between gap-2">
              <span className="text-[var(--text-secondary)] shrink-0">Kernel</span>
              <span className="font-mono text-[var(--text-primary)] text-right truncate">
                {metrics.kernelVersion}
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* System OTA Update & Rollback */}
      <section aria-labelledby="sysupdate-heading" className="kidea-panel p-5 space-y-4">
        <div>
          <h2
            id="sysupdate-heading"
            className="flex items-center gap-2 text-sm font-medium text-[var(--text-primary)]"
          >
            <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Pembaruan Sistem KideaOS (OTA) & Rollback</span>
          </h2>
          <p className="mt-1 text-xs text-[var(--text-secondary)]">
            Periksa rilis resmi atau unggah paket Linux <code>.tar.gz</code> terverifikasi SHA-256 dengan perlindungan auto-rollback otomatis via <code>kidea-helper</code>.
          </p>
        </div>
        <SystemUpdatePanel onToast={onToast} />
      </section>

      {/* Proactive Notifications */}
      <section aria-labelledby="notifikasi-heading" className="kidea-panel p-5 space-y-4">
        <div>
          <h2
            id="notifikasi-heading"
            className="flex items-center gap-2 text-sm font-medium text-[var(--text-primary)]"
          >
            <Bell className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Notifikasi Proaktif</span>
          </h2>
          <p className="mt-1 text-xs text-[var(--text-secondary)]">
            Atur peringatan Telegram, ntfy, Webhook, atau Email SMTP untuk memantau kesehatan NAS secara otomatis.
          </p>
        </div>
        <NotificationsSettingsPanel onToast={onToast} />
      </section>

      {/* API Reference Table */}
      <div className="kidea-panel overflow-hidden">
        <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
          <BookOpen className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          KIDEA Control REST & SSE API Reference
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-[var(--border-default)] bg-[var(--bg-inset)] text-xs font-medium text-[var(--text-secondary)]">
                <th className="py-2 px-4 w-32">Method</th>
                <th className="py-2 px-4 w-64">Endpoint</th>
                <th className="py-2 px-4">Description</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {API_ENDPOINTS.map((ep) => (
                <tr key={ep.path} className="hover:bg-[var(--bg-hover)]">
                  <td className="py-2 px-4 font-mono text-[11px] text-[var(--accent)]">{ep.method}</td>
                  <td className="py-2 px-4 font-mono text-[11px] text-[var(--text-primary)]">{ep.path}</td>
                  <td className="py-2 px-4 text-[var(--text-secondary)]">{ep.desc}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
