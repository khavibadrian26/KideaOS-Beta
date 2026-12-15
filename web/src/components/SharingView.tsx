// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  CheckCircle2,
  Copy,
  FolderOpen,
  Lock,
  RefreshCw,
  Share2,
  Users,
} from 'lucide-react';
import { api } from '../api';
import type { NavPage, ShareConfig, SystemMetrics } from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import {
  getRemoteAccessStatus,
  getSampleFileStatus,
  type BeginnerSetupState,
} from '../utils/setupStore';
import { LearnButton } from './ui/LearnButton';

interface SharingViewProps {
  metrics: SystemMetrics;
  setupState: BeginnerSetupState;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onNavigate: (page: NavPage) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const SharingView: React.FC<SharingViewProps> = ({
  metrics,
  setupState,
  onUpdateSetup,
  onNavigate,
  onToast,
}) => {
  const isPreview = isPreviewRuntime(metrics);
  const [shares, setShares] = useState<ShareConfig[]>([]);
  const [loading, setLoading] = useState(true);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const primaryIp =
    metrics.netInterfaces?.find((n) => n.ipv4)?.ipv4 ||
    (typeof window !== 'undefined' ? window.location.hostname : 'kidea.local') ||
    'kidea.local';

  const loadShares = async () => {
    setLoading(true);
    try {
      const ov = await api.getStorageOverview();
      setShares(ov.shares);
    } catch {
      setShares([]);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadShares();
  }, []);

  const copyAddress = (key: string, value: string, label: string) => {
    navigator.clipboard?.writeText(value);
    setCopiedId(key);
    onToast('info', `Alamat folder untuk ${label} disalin.`);
    window.setTimeout(() => setCopiedId(null), 1800);
  };

  const sampleStatus = getSampleFileStatus(setupState, isPreview);
  const remoteStatus = getRemoteAccessStatus(setupState, isPreview);

  return (
    <div className="max-w-[1160px] mx-auto px-3 sm:px-5 lg:px-6 pt-4 pb-12 space-y-4">
      {/* Header */}
      <div className="kidea-panel p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-0.5">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-lg sm:text-xl font-medium text-[var(--text-primary)]">
              Berbagi Folder
            </h1>
            <LearnButton topic="smb-share" />
          </div>
          <p className="text-xs text-[var(--text-secondary)]">
            Lihat folder berbagi yang aktif, siapa yang diizinkan, dan cara membukanya dari komputer lain.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => onNavigate('dashboard')}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <ArrowLeft className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Kembali ke Beranda</span>
          </button>
          <button
            type="button"
            onClick={() => onNavigate('my-files')}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <FolderOpen className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Buka File Saya</span>
          </button>
        </div>
      </div>

      {/* Honest Preview Mode Notice: DO NOT show fake usable network addresses */}
      {isPreview ? (
        <div
          role="status"
          className="kidea-panel border border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)] p-4 flex items-start gap-3 text-xs"
        >
          <AlertTriangle
            className="w-5 h-5 text-[var(--status-warning)] shrink-0 mt-0.5"
            strokeWidth={1.5}
          />
          <div className="space-y-1.5">
            <div className="text-sm font-medium text-[var(--text-primary)]">
              Mode demo: berbagi ke perangkat lain belum aktif
            </div>
            <p className="text-[var(--text-secondary)] leading-relaxed">
              Anda sedang membuka KIDEA Control di Windows Preview. Layanan berbagi folder jaringan Linux belum berjalan di mesin ini, sehingga alamat berbagi tidak ditampilkan agar tidak menyesatkan Anda. Anda tetap dapat menyiapkan nama folder dan daftar pengguna; saat dipasang di VM/perangkat Linux KideaOS, alamat folder siap pakai dan tombol salin akan aktif otomatis.
            </p>
          </div>
        </div>
      ) : null}

      {/* Honest 2-part verification status */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
        <div className="kidea-panel p-4 space-y-1">
          <div className="kidea-caption">1. Pembuatan File Contoh</div>
          <div
            className={`text-sm font-medium ${
              sampleStatus.created ? 'text-[var(--status-success)]' : 'text-[var(--text-primary)]'
            }`}
          >
            {sampleStatus.label}
          </div>
          <p className="kidea-caption">
            Menulis berkas di panel web hanya memeriksa penyimpanan di perangkat ini.
          </p>
        </div>

        <div className="kidea-panel p-4 flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-1 min-w-0">
            <div className="kidea-caption">2. Akses dari Perangkat Lain</div>
            <div
              className={`text-sm font-medium ${
                remoteStatus.confirmed
                  ? 'text-[var(--status-success)]'
                  : isPreview
                  ? 'text-[var(--status-warning)]'
                  : 'text-[var(--text-primary)]'
              }`}
            >
              {remoteStatus.label}
            </div>
            {setupState.remoteAccessConfirmedAt && !isPreview && (
              <div className="kidea-caption">
                Dikonfirmasi pengguna pada {setupState.remoteAccessConfirmedAt}
              </div>
            )}
          </div>

          {!isPreview && (
            <button
              type="button"
              onClick={() => {
                onUpdateSetup({
                  ...setupState,
                  remoteAccessConfirmedByUser: true,
                  remoteAccessConfirmedAt: new Date().toLocaleString('id-ID'),
                });
                onToast('success', 'Akses dari perangkat lain dicatat sebagai Dikonfirmasi pengguna.');
              }}
              className="kidea-btn-primary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs shrink-0"
            >
              {setupState.remoteAccessConfirmedByUser
                ? 'Perbarui Konfirmasi'
                : 'Saya sudah membuka dari perangkat lain'}
            </button>
          )}
        </div>
      </div>

      {/* Share List */}
      <div className="kidea-panel p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Share2 className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
            <h2 className="kidea-widget-title text-[var(--text-primary)]">
              Daftar Folder Berbagi
            </h2>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={loadShares}
              className="kidea-btn-secondary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs inline-flex items-center gap-1.5"
            >
              <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>Muat Ulang</span>
            </button>
            <button
              type="button"
              onClick={() => onNavigate('setup')}
              className="kidea-btn-primary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              {setupState.shareCreated ? 'Kelola via Panduan Setup' : 'Siapkan folder pertama'}
            </button>
          </div>
        </div>

        {loading ? (
          <div className="py-8 text-center text-xs text-[var(--text-secondary)]">
            Memeriksa konfigurasi folder berbagi...
          </div>
        ) : shares.length === 0 ? (
          <div className="py-8 text-center space-y-3 text-xs">
            <div className="text-sm font-medium text-[var(--text-primary)]">
              Belum ada folder berbagi yang aktif
            </div>
            <p className="text-[var(--text-secondary)]">
              Mulai Panduan Setup untuk membuat folder pertama dan memilih siapa yang boleh membukanya.
            </p>
            <button
              type="button"
              onClick={() => onNavigate('setup')}
              className="kidea-btn-primary px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              Siapkan folder pertama
            </button>
          </div>
        ) : (
          <div className="space-y-3">
            {shares.map((s) => {
              const folderLabel = s.name;
              const winAddr = `\\\\${primaryIp}\\${folderLabel}`;
              const macAddr = `smb://${primaryIp}/${folderLabel}`;
              const trulyActive = !isPreview && s.enabled;

              return (
                <div
                  key={s.id}
                  className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3 text-xs"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-medium text-[var(--text-primary)]">
                          {s.name}
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-medium ${
                            trulyActive
                              ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                              : 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                          }`}
                        >
                          {trulyActive ? (
                            <>
                              <CheckCircle2 className="w-3 h-3" strokeWidth={1.5} />
                              <span>Aktif di jaringan lokal</span>
                            </>
                          ) : isPreview ? (
                            <span>Mode demo (Belum aktif di jaringan)</span>
                          ) : (
                            <span>Nonaktif</span>
                          )}
                        </span>
                      </div>

                      <div className="flex flex-wrap items-center gap-3 text-[var(--text-secondary)]">
                        <span className="inline-flex items-center gap-1">
                          <Users className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                          <span>Boleh membuka: {s.access}</span>
                        </span>
                        <span className="inline-flex items-center gap-1">
                          <Lock className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                          <span>Guest nonaktif · Jaringan lokal saja</span>
                        </span>
                      </div>
                    </div>
                  </div>

                  {trulyActive ? (
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-2 border-t border-[var(--border-subtle)]">
                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-card)] p-3 space-y-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-medium text-[var(--text-primary)]">
                            Untuk Windows (File Explorer)
                          </span>
                          <button
                            type="button"
                            onClick={() => copyAddress(`win-${s.id}`, winAddr, 'Windows')}
                            className="kidea-btn-primary inline-flex items-center gap-1.5 px-2.5 min-h-[36px] md:min-h-0 md:h-7 text-[11px]"
                          >
                            {copiedId === `win-${s.id}` ? (
                              <Check className="w-3.5 h-3.5" strokeWidth={1.5} />
                            ) : (
                              <Copy className="w-3.5 h-3.5" strokeWidth={1.5} />
                            )}
                            <span>
                              {copiedId === `win-${s.id}` ? 'Tersalin' : 'Salin alamat folder'}
                            </span>
                          </button>
                        </div>
                        <code className="block font-mono text-[var(--accent)] break-all">
                          {winAddr}
                        </code>
                        <p className="text-[var(--text-secondary)]">
                          Buka <strong>File Explorer</strong>, klik bilah alamat di atas, tempel alamat tersebut, tekan Enter, lalu masuk dengan akun yang diizinkan.
                        </p>
                      </div>

                      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-card)] p-3 space-y-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-medium text-[var(--text-primary)]">
                            Untuk Mac (Finder)
                          </span>
                          <button
                            type="button"
                            onClick={() => copyAddress(`mac-${s.id}`, macAddr, 'Mac')}
                            className="kidea-btn-primary inline-flex items-center gap-1.5 px-2.5 min-h-[36px] md:min-h-0 md:h-7 text-[11px]"
                          >
                            {copiedId === `mac-${s.id}` ? (
                              <Check className="w-3.5 h-3.5" strokeWidth={1.5} />
                            ) : (
                              <Copy className="w-3.5 h-3.5" strokeWidth={1.5} />
                            )}
                            <span>
                              {copiedId === `mac-${s.id}` ? 'Tersalin' : 'Salin alamat folder'}
                            </span>
                          </button>
                        </div>
                        <code className="block font-mono text-[var(--accent)] break-all">
                          {macAddr}
                        </code>
                        <p className="text-[var(--text-secondary)]">
                          Buka <strong>Finder</strong> → pilih menu <strong>Go → Connect to Server</strong> (atau <kbd className="kidea-kbd">Cmd+K</kbd>), tempel alamat lalu klik Connect.
                        </p>
                      </div>
                    </div>
                  ) : (
                    <div className="pt-2 border-t border-[var(--border-subtle)] text-[var(--text-secondary)]">
                      {isPreview
                        ? 'Alamat jaringan dan tombol Salin alamat folder tidak aktif pada Mode demo Windows Preview karena layanan berbagi file lintas perangkat belum berjalan.'
                        : 'Berbagi untuk folder ini sedang dinonaktifkan.'}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};
