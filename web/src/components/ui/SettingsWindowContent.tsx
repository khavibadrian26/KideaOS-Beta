// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { Bell, HardDrive, Lock, Moon, Network, Palette, Sun } from 'lucide-react';
import { api, formatBytes } from '../../api';
import type { ServerSettings, StorageOverview, SystemMetrics } from '../../types';
import type { WallpaperState } from '../../utils/wallpaperStore';
import { AppearanceControls } from './PersonalizationPanel';
import { NotificationsSettingsPanel } from './NotificationsSettingsPanel';
import { RemoteAccessPanel } from './RemoteAccessPanel';

interface SettingsWindowContentProps {
  settings: ServerSettings;
  metrics: SystemMetrics;
  onUpdateSettings: (next: ServerSettings) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
  wallpaperState: WallpaperState;
  adaptiveToneLabel?: string;
  onSelectPresetWallpaper: (id: string) => void;
  onDimChange: (dim: number) => void;
  onLiveChange?: (live: boolean) => void;
  onPickCustomPhoto: (file: File) => void;
  onResetWallpaper: () => void;
  onOpenFullStorage: () => void;
  onOpenFullNetwork: () => void;
}

export const SettingsWindowContent: React.FC<SettingsWindowContentProps> = ({
  settings,
  metrics,
  onUpdateSettings,
  onToast,
  wallpaperState,
  adaptiveToneLabel,
  onSelectPresetWallpaper,
  onDimChange,
  onLiveChange,
  onPickCustomPhoto,
  onResetWallpaper,
  onOpenFullStorage,
  onOpenFullNetwork,
}) => {
  const [tab, setTab] = useState<'tampilan' | 'penyimpanan' | 'jaringan' | 'notifikasi'>('tampilan');
  const [draft, setDraft] = useState<ServerSettings>(settings);
  const [saving, setSaving] = useState(false);
  const [overview, setOverview] = useState<StorageOverview | null>(null);

  useEffect(() => {
    setDraft(settings);
  }, [settings]);

  useEffect(() => {
    if (tab === 'penyimpanan' && !overview) {
      api.getStorageOverview().then(setOverview).catch(() => {});
    }
  }, [tab, overview]);

  const handleSavePrefs = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const updated = await api.updateSettings(draft);
      onUpdateSettings(updated);
      onToast('success', 'Preferensi KIDEA Control disimpan.');
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal menyimpan pengaturan.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex flex-col h-full min-h-0">
      {/* Sub-tabs */}
      <div className="px-4 py-2.5 border-b border-[var(--border-subtle)] flex flex-wrap gap-2">
        {[
          { id: 'tampilan' as const, label: 'Tampilan', icon: Palette },
          { id: 'penyimpanan' as const, label: 'Penyimpanan', icon: HardDrive },
          { id: 'jaringan' as const, label: 'Jaringan', icon: Network },
          { id: 'notifikasi' as const, label: 'Notifikasi', icon: Bell },
        ].map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`inline-flex items-center gap-2 px-3 min-h-[44px] md:min-h-0 md:h-8 rounded-lg text-xs font-medium border transition-colors ${
                active
                  ? 'kidea-tab-active'
                  : 'border-transparent text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              <Icon className="w-4 h-4" strokeWidth={1.5} />
              <span>{item.label}</span>
            </button>
          );
        })}
      </div>

      {/* Scrollable Body */}
      <div className="flex-1 overflow-y-auto p-4 space-y-5">
        {tab === 'tampilan' && (
          <>
            <section className="space-y-3">
              <h3 className="kidea-widget-title text-[var(--text-primary)]">
                Wallpaper & Kontras
              </h3>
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

            <form
              onSubmit={handleSavePrefs}
              className="pt-4 border-t border-[var(--border-subtle)] space-y-4"
            >
              <h3 className="kidea-widget-title text-[var(--text-primary)]">
                Identitas & Tema Antarmuka
              </h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs text-[var(--text-secondary)] mb-1">
                    Nama Server
                  </label>
                  <input
                    value={draft.serverName}
                    onChange={(e) => setDraft({ ...draft, serverName: e.target.value })}
                    className="kidea-input w-full px-3 py-2 text-xs"
                  />
                </div>
                <div>
                  <label className="block text-xs text-[var(--text-secondary)] mb-1">
                    Mode Warna
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    <button
                      type="button"
                      onClick={() => setDraft({ ...draft, theme: 'dark' })}
                      className={`flex items-center justify-center gap-1.5 min-h-[38px] rounded-lg border text-xs font-medium ${
                        draft.theme === 'dark'
                          ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                          : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                      }`}
                    >
                      <Moon className="w-4 h-4" strokeWidth={1.5} />
                      Gelap
                    </button>
                    <button
                      type="button"
                      onClick={() => setDraft({ ...draft, theme: 'light' })}
                      className={`flex items-center justify-center gap-1.5 min-h-[38px] rounded-lg border text-xs font-medium ${
                        draft.theme === 'light'
                          ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                          : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                      }`}
                    >
                      <Sun className="w-4 h-4" strokeWidth={1.5} />
                      Terang
                    </button>
                  </div>
                </div>
              </div>

              <label className="flex items-center justify-between gap-3 text-xs cursor-pointer">
                <span className="text-[var(--text-primary)]">Tabel ringkas (Compact density)</span>
                <input
                  type="checkbox"
                  checked={draft.compactTables}
                  onChange={(e) => setDraft({ ...draft, compactTables: e.target.checked })}
                />
              </label>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={saving}
                  className="kidea-btn-primary px-4 py-2 text-xs font-medium"
                >
                  {saving ? 'Menyimpan...' : 'Simpan Preferensi'}
                </button>
              </div>
            </form>
          </>
        )}

        {tab === 'penyimpanan' && (
          <div className="space-y-4">
            <div className="flex items-center justify-between gap-2">
              <h3 className="kidea-widget-title text-[var(--text-primary)]">
                Volume & Pool Penyimpanan
              </h3>
              <button
                type="button"
                onClick={onOpenFullStorage}
                className="text-xs font-medium text-[var(--accent)] hover:underline"
              >
                Kelola NAS & Shares →
              </button>
            </div>

            {metrics.disks.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">
                Data disk belum tersedia di host ini.
              </p>
            ) : (
              <div className="space-y-2.5">
                {metrics.disks.map((d) => (
                  <div
                    key={d.mountPoint}
                    className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-2"
                  >
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <span className="font-medium text-[var(--text-primary)]">
                        {d.device} ({d.mountPoint})
                      </span>
                      <span className="kidea-caption">{d.filesystem} · {d.health}</span>
                    </div>
                    <div className="kidea-bar">
                      <div
                        className="h-full rounded-full"
                        style={{
                          width: `${Math.min(100, d.usedPercent)}%`,
                          backgroundColor:
                            d.usedPercent > 90 ? 'var(--status-danger)' : 'var(--accent)',
                        }}
                      />
                    </div>
                    <div className="flex justify-between text-xs tabular-nums text-[var(--text-secondary)]">
                      <span>
                        Terpakai {formatBytes(d.usedBytes)} dari {formatBytes(d.totalBytes)}
                      </span>
                      <span>{d.usedPercent.toFixed(1)}%</span>
                    </div>
                  </div>
                ))}
              </div>
            )}

            {overview && overview.pools.length > 0 && (
              <div className="space-y-2">
                <div className="text-xs font-medium text-[var(--text-secondary)]">Storage Pool</div>
                {overview.pools.map((p) => (
                  <div
                    key={p.id}
                    className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 flex items-center justify-between text-xs"
                  >
                    <div>
                      <div className="font-medium text-[var(--text-primary)]">{p.name}</div>
                      <div className="kidea-caption">
                        {p.raidLevel} · {p.filesystem} · {p.diskCount} disk
                      </div>
                    </div>
                    <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] font-medium">
                      {p.status}
                    </span>
                  </div>
                ))}
              </div>
            )}

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 flex items-center justify-between gap-3">
              <div>
                <div className="text-xs font-medium text-[var(--text-primary)] flex items-center gap-1.5">
                  <Lock className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>Format Disk / Inisialisasi RAID</span>
                </div>
                <p className="kidea-caption mt-0.5">
                  Backend belum tersedia pada runtime ini; aksi destruktif tingkat blok dinonaktifkan.
                </p>
              </div>
              <button
                type="button"
                disabled
                className="kidea-btn-secondary px-3 py-1.5 text-xs opacity-45 cursor-not-allowed shrink-0"
              >
                Tidak tersedia
              </button>
            </div>
          </div>
        )}

        {tab === 'jaringan' && (
          <div className="space-y-4">
            <div className="flex items-center justify-between gap-2">
              <h3 className="kidea-widget-title text-[var(--text-primary)]">
                Akses HP, Jarak Jauh & Jaringan ({metrics.hostname})
              </h3>
              <button
                type="button"
                onClick={onOpenFullNetwork}
                className="text-xs font-medium text-[var(--accent)] hover:underline"
              >
                Detail Jaringan →
              </button>
            </div>

            <RemoteAccessPanel compact onToast={onToast} />

            {!metrics.netInterfaces || metrics.netInterfaces.length === 0 ? (
              <p className="text-xs text-[var(--text-secondary)]">
                Tidak ada antarmuka jaringan IPv4 yang dilaporkan host.
              </p>
            ) : (
              <div className="space-y-2">
                {metrics.netInterfaces.map((iface) => (
                  <div
                    key={`${iface.name}-${iface.ipv4}`}
                    className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex items-center justify-between gap-3 text-xs"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-[var(--text-primary)] truncate">
                        {iface.name}
                      </div>
                      <div className="kidea-caption font-mono tabular-nums">
                        IPv4: {iface.ipv4} {iface.mac ? `· MAC ${iface.mac}` : ''}
                      </div>
                    </div>
                    <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] font-medium shrink-0">
                      {iface.status || 'aktif'}
                    </span>
                  </div>
                ))}
              </div>
            )}

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 space-y-2.5">
              <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
                <Lock className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                <span>Konfigurasi IP Statis & DNS Host</span>
              </div>
              <p className="kidea-caption">
                Backend pengubahan konfigurasi antarmuka jaringan OS belum tersedia. Nilai di bawah hanya baca.
              </p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 opacity-60">
                <input
                  disabled
                  value={metrics.netInterfaces?.[0]?.ipv4 ?? 'Tidak tersedia'}
                  aria-label="Alamat IPv4 utama"
                  className="kidea-input px-3 py-1.5 text-xs font-mono cursor-not-allowed"
                />
                <input
                  disabled
                  value="DNS dikelola oleh sistem host"
                  aria-label="Pengelola DNS"
                  className="kidea-input px-3 py-1.5 text-xs cursor-not-allowed"
                />
              </div>
            </div>
          </div>
        )}

        {tab === 'notifikasi' && (
          <NotificationsSettingsPanel onToast={onToast} />
        )}
      </div>
    </div>
  );
};
