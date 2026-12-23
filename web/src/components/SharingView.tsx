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
import type { NavPage, ShareConfig, SMBRuntimeStatus, StorageOverview, SystemMetrics, UserAccount } from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import {
  type SetupProgress,
  type BeginnerSetupState,
} from '../utils/setupStore';
import { LearnButton } from './ui/LearnButton';

interface SharingViewProps {
  username?: string;
  progress: SetupProgress;
  onOverview: (value: StorageOverview) => void;
  metrics: SystemMetrics;
  setupState: BeginnerSetupState;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onNavigate: (page: NavPage) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const SharingView: React.FC<SharingViewProps> = ({
  metrics,
  setupState, progress, onOverview, username,
  onUpdateSetup,
  onNavigate,
  onToast,
}) => {
  const isPreview = isPreviewRuntime(metrics);
  const [failed, setFailed] = useState(false);
  const [shares, setShares] = useState<ShareConfig[]>([]);
  const [smbStatus, setSmbStatus] = useState<SMBRuntimeStatus | undefined>(undefined);
  const [users, setUsers] = useState<UserAccount[]>([]);
  const [smbDrafts, setSmbDrafts] = useState<Record<string, string>>({});
  const [busyUser, setBusyUser] = useState<string | null>(null);
  const [busySync, setBusySync] = useState(false);
  const [savingShareUsersId, setSavingShareUsersId] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const primaryIp =
    metrics.netInterfaces?.find((n) => n.ipv4)?.ipv4 ||
    (typeof window !== 'undefined' ? window.location.hostname : 'kidea.local') ||
    'kidea.local';

  const smbLive = Boolean(
    !isPreview && smbStatus?.helperAvailable && smbStatus?.installed && smbStatus?.running
  );

  const loadShares = async () => {
    setLoading(true);
    setFailed(false);
    try {
      const [ov, uList] = await Promise.all([
        api.getStorageOverview(),
        api.listUsers().catch(() => [] as UserAccount[]),
      ]);
      setShares(ov.shares);
      onOverview(ov);
      setSmbStatus(ov.smbStatus);
      setUsers(uList);
    } catch {
      setFailed(true);
      setShares([]);
      setSmbStatus(undefined);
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

  const { sample: sampleStatus, remote: remoteStatus } = progress;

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

      {/* Honest Runtime SMB Status Notice: DO NOT show fake usable network addresses */}
      {metrics.capabilities && !metrics.capabilities.smbPort445 ? (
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
              SMB port 445 tidak tersedia pada mode host ini
            </div>
            <p className="text-[var(--text-secondary)] leading-relaxed">
              {metrics.capabilities.notice || 'Gunakan menu File Saya untuk mengunggah dan mengunduh berkas melalui browser.'}
            </p>
          </div>
        </div>
      ) : isPreview ? (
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
              Demo · Berbagi jaringan belum aktif
            </div>
            <p className="text-[var(--text-secondary)] leading-relaxed">
              Atur folder dan pengguna di sini. Alamat jaringan baru tersedia saat Samba aktif dan folder tersinkron di NAS.
            </p>
          </div>
        </div>
      ) : !smbLive && !loading ? (
        <div
          role="status"
          className="kidea-panel border border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)] p-4 flex flex-wrap items-start justify-between gap-3 text-xs"
        >
          <div className="flex items-start gap-3 min-w-0 flex-1">
            <AlertTriangle
              className="w-5 h-5 text-[var(--status-warning)] shrink-0 mt-0.5"
              strokeWidth={1.5}
            />
            <div className="space-y-1">
              <div className="text-sm font-medium text-[var(--text-primary)]">
                {!smbStatus?.helperAvailable
                  ? 'Helper SMB tidak terhubung — berbagi jaringan belum aktif'
                  : !smbStatus?.installed
                  ? 'Paket Samba (smbd) belum terpasang'
                  : 'Layanan Samba (smbd) sedang berhenti'}
              </div>
              <p className="text-[var(--text-secondary)] leading-relaxed">
                {smbStatus?.detail ||
                  'Konfigurasi folder tersimpan di KIDEA Control, tetapi Samba host belum melayani koneksi dari Windows Explorer atau Mac Finder.'}
              </p>
            </div>
          </div>
          {smbStatus?.helperAvailable && smbStatus?.installed && (
            <button
              type="button"
              disabled={busySync}
              onClick={async () => {
                setBusySync(true);
                try {
                  const res = await api.syncSMBShares();
                  setSmbStatus(res.smbStatus);
                  onToast('success', 'Konfigurasi SMB disinkronkan ke Samba.');
                  loadShares();
                } catch (err) {
                  onToast('error', err instanceof Error ? err.message : 'Gagal menyinkronkan Samba.');
                } finally {
                  setBusySync(false);
                }
              }}
              className="kidea-btn-primary px-3 min-h-[38px] text-xs"
            >
              {busySync ? 'Menyinkronkan...' : 'Sinkronkan & Aktifkan SMB'}
            </button>
          )}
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
                {setupState.remoteAccessConfirmedAt}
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
                  remoteConfirmedBy: username,
                  remoteAccessConfirmedAt: new Date().toLocaleString('id-ID'),
                });
                onToast('success', 'Konfirmasi akses dari perangkat lain dicatat.');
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
              {progress.configured ? 'Lihat Panduan Setup' : progress.action}
            </button>
          </div>
        </div>

        {loading ? (
          <div className="py-8 text-center text-xs text-[var(--text-secondary)]">
            Memeriksa konfigurasi folder berbagi...
          </div>
        ) : failed ? (
          <div role="alert">Data berbagi gagal dimuat. <button type="button" className="kidea-btn-secondary" onClick={loadShares}>Coba lagi</button></div>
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
              const allowed = s.allowedUsers ?? [];
              const rights = /^read\/write$/i.test(s.access) ? 'Baca dan edit'
                : /^read[ -]?only$/i.test(s.access) ? 'Hanya baca' : (s.access || 'Belum diketahui');
              const inSamba = (smbStatus?.activeShares ?? []).some(
                (activeName) => activeName.toLowerCase() === s.name.toLowerCase()
              );
              const isPublished = Boolean(smbLive && s.enabled && allowed.length > 0 && inSamba);
              const statusLabel = isPublished
                ? 'Aktif di jaringan lokal (SMB)'
                : isPreview
                ? 'Mode demo (Belum aktif di jaringan)'
                : !smbStatus?.helperAvailable
                ? 'Tersimpan lokal (Helper tidak aktif)'
                : !smbStatus?.installed
                ? 'Samba belum terpasang'
                : !smbStatus?.running
                ? 'Layanan SMB berhenti'
                : !s.enabled
                ? 'Nonaktif'
                : allowed.length === 0
                ? 'Pilih minimal 1 pengguna'
                : 'Belum tersinkronkan ke Samba';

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
                            isPublished
                              ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                              : 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                          }`}
                        >
                          {isPublished && (
                            <CheckCircle2 className="w-3 h-3" strokeWidth={1.5} />
                          )}
                          <span>{statusLabel}</span>
                        </span>
                      </div>

                      <div className="flex flex-wrap items-center gap-3 text-[var(--text-secondary)]">
                        <span className="inline-flex items-center gap-1">
                          <Users className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                          <span>
                            Pengguna diizinkan:{' '}
                            {allowed.length > 0 ? allowed.join(', ') : 'Belum dipilih'}
                          </span>
                        </span>
                        <span className="inline-flex items-center gap-1">
                          <Lock className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                          <span>Hak akses · {rights}</span>
                        </span>
                      </div>
                    </div>
                  </div>

                  {users.length > 0 && (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-[11px] text-[var(--text-muted)] mr-1">Izin pengguna:</span>
                      {users.map((u) => {
                        const checked = allowed.includes(u.username);
                        return (
                          <button
                            key={u.id}
                            type="button"
                            disabled={savingShareUsersId === s.id}
                            onClick={async () => {
                              const next = checked
                                ? allowed.filter((name) => name !== u.username)
                                : [...allowed, u.username];
                              setSavingShareUsersId(s.id);
                              try {
                                const res = await api.updateShareUsers(s.id, next);
                                if (res.smbError && smbStatus?.helperAvailable) {
                                  onToast('info', res.smbError);
                                } else {
                                  onToast('success', `Izin pengguna untuk ${s.name} diperbarui.`);
                                }
                                await loadShares();
                              } catch (err) {
                                onToast('error', err instanceof Error ? err.message : 'Gagal memperbarui izin.');
                              } finally {
                                setSavingShareUsersId(null);
                              }
                            }}
                            className={`px-2 py-1 rounded-lg border text-[11px] transition-colors ${
                              checked
                                ? 'border-[var(--accent)] bg-[var(--accent-subtle)] text-[var(--text-primary)] font-medium'
                                : 'border-[var(--border-subtle)] bg-[var(--bg-card)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                            }`}
                          >
                            {checked ? '✓ ' : '+ '}@{u.username}
                          </button>
                        );
                      })}
                    </div>
                  )}

                  {isPublished ? (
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
                        : !s.enabled
                        ? 'Berbagi untuk folder ini sedang dinonaktifkan.'
                        : allowed.length === 0
                        ? 'Pilih minimal satu pengguna di atas agar folder ini dibagikan lewat SMB dengan aman.'
                        : 'Alamat berbagi SMB disembunyikan hingga layanan Samba dan sinkronisasi folder aktif.'}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* SMB Password Management for Safe Local Network Sign-In */}
      <div className="kidea-panel p-4 sm:p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="kidea-widget-title text-[var(--text-primary)]">
              Kata Sandi Akses Folder (SMB)
            </h2>
            <p className="text-xs text-[var(--text-secondary)] mt-0.5">
              Atur kata sandi khusus berbagi folder (min. 8 karakter) agar pengguna dapat masuk dari Windows Explorer atau Finder Mac memakai username KIDEA-nya.
            </p>
          </div>
        </div>

        {!smbStatus?.helperAvailable || !smbStatus?.installed ? (
          <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] px-3.5 py-3 text-xs text-[var(--text-secondary)]">
            {smbStatus?.detail ||
              'Pengaturan kata sandi SMB membutuhkan kidea-helper dan paket Samba (smbd) aktif pada KIDEA OS.'}
          </div>
        ) : users.length === 0 ? (
          <div className="text-xs text-[var(--text-secondary)]">Belum ada akun pengguna KIDEA.</div>
        ) : (
          <div className="space-y-2.5">
            {users.map((u) => {
              const hasSmb = (smbStatus.smbUsers ?? []).includes(u.username);
              const draft = smbDrafts[u.username] ?? '';
              return (
                <div
                  key={u.id}
                  className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex flex-wrap items-center justify-between gap-3 text-xs"
                >
                  <div className="min-w-[180px]">
                    <div className="flex items-center gap-2">
                      <span className="font-medium text-[var(--text-primary)]">
                        {u.displayName} (@{u.username})
                      </span>
                      <span
                        className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                          hasSmb
                            ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                            : 'bg-[var(--bg-card)] text-[var(--text-secondary)]'
                        }`}
                      >
                        {hasSmb ? 'Sandi SMB aktif' : 'Belum diatur'}
                      </span>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <input
                      type="password"
                      value={draft}
                      onChange={(e) =>
                        setSmbDrafts((prev) => ({ ...prev, [u.username]: e.target.value }))
                      }
                      placeholder="Kata sandi SMB baru (min. 8 karakter)"
                      aria-label={`Kata sandi SMB untuk ${u.username}`}
                      className="kidea-input px-2.5 py-1.5 text-xs min-w-[210px]"
                    />
                    <button
                      type="button"
                      disabled={busyUser === u.username || draft.length < 8}
                      onClick={async () => {
                        setBusyUser(u.username);
                        try {
                          const res = await api.setSMBUser(u.username, draft);
                          setSmbStatus(res.smbStatus);
                          setSmbDrafts((prev) => ({ ...prev, [u.username]: '' }));
                          onToast('success', `Kata sandi SMB untuk @${u.username} berhasil disimpan.`);
                        } catch (err) {
                          onToast('error', err instanceof Error ? err.message : 'Gagal menyimpan sandi SMB.');
                        } finally {
                          setBusyUser(null);
                        }
                      }}
                      className="kidea-btn-primary px-3 min-h-[36px] text-xs disabled:opacity-45"
                    >
                      {hasSmb ? 'Ubah Sandi' : 'Aktifkan SMB'}
                    </button>
                    {hasSmb && (
                      <button
                        type="button"
                        disabled={busyUser === u.username}
                        onClick={async () => {
                          setBusyUser(u.username);
                          try {
                            const res = await api.removeSMBUser(u.username);
                            setSmbStatus(res.smbStatus);
                            onToast('info', `Akses SMB untuk @${u.username} dicabut.`);
                          } catch (err) {
                            onToast('error', err instanceof Error ? err.message : 'Gagal mencabut akses SMB.');
                          } finally {
                            setBusyUser(null);
                          }
                        }}
                        className="kidea-btn-secondary px-2.5 min-h-[36px] text-xs"
                      >
                        Cabut
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};
