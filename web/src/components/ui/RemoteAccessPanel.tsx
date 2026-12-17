// SPDX-License-Identifier: Apache-2.0

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Camera,
  Check,
  Cloud,
  Copy,
  Download,
  ExternalLink,
  Globe,
  RefreshCw,
  Shield,
  Smartphone,
  Wifi,
} from 'lucide-react';
import { api } from '../../api';
import type { NavPage, RemoteConfig, RemoteStatusResponse } from '../../types';
import { usePwaInstall } from '../../utils/pwa';

interface RemoteAccessPanelProps {
  compact?: boolean;
  readOnly?: boolean;
  onToast?: (level: 'success' | 'error' | 'info', text: string) => void;
  onNavigate?: (page: NavPage) => void;
}

export const RemoteAccessPanel: React.FC<RemoteAccessPanelProps> = ({
  compact = false,
  readOnly = false,
  onToast,
  onNavigate,
}) => {
  const [status, setStatus] = useState<RemoteStatusResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [selectedUrl, setSelectedUrl] = useState('');
  const [copiedUrl, setCopiedUrl] = useState<string | null>(null);
  const [showPwaGuide, setShowPwaGuide] = useState(false);

  const [publicUrlDraft, setPublicUrlDraft] = useState('');
  const [preferredDraft, setPreferredDraft] = useState<RemoteConfig['preferredMethod']>('auto');
  const [proxyEnabledDraft, setProxyEnabledDraft] = useState(true);
  const [savingConfig, setSavingConfig] = useState(false);

  const [showTsKeyForm, setShowTsKeyForm] = useState(false);
  const [tsAuthKey, setTsAuthKey] = useState('');
  const [tsHostname, setTsHostname] = useState('');
  const [tsBusy, setTsBusy] = useState(false);

  const pwa = usePwaInstall();

  const loadStatus = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.getRemoteStatus();
      setStatus(res);
      setPublicUrlDraft(res.config.publicUrl ?? '');
      setPreferredDraft(res.config.preferredMethod ?? 'auto');
      setProxyEnabledDraft(res.config.proxyEnabled ?? true);
      setSelectedUrl((prev) => {
        if (prev) return prev;
        return res.recommendedMobileUrl || res.lanUrls?.[0]?.url || (typeof window !== 'undefined' ? window.location.origin : '');
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memuat status akses jarak jauh.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  const urlCandidates = useMemo(() => {
    if (!status) return [] as { label: string; url: string }[];
    const items: { label: string; url: string }[] = [];
    const seen = new Set<string>();
    const add = (label: string, url?: string) => {
      const clean = (url || '').trim();
      if (!clean || seen.has(clean)) return;
      seen.add(clean);
      items.push({ label, url: clean });
    };
    const scheme = status.useHttps ? 'https' : 'http';
    if (status.config.publicUrl) {
      add('Domain Publik HTTPS', status.config.publicUrl);
    }
    if (status.tailscale.running && status.tailscale.dnsName) {
      add('Tailscale DNS', `${scheme}://${status.tailscale.dnsName}:${status.localPort}`);
    }
    if (status.tailscale.running && status.tailscale.selfIp) {
      add('Tailscale IP', `${scheme}://${status.tailscale.selfIp}:${status.localPort}`);
    }
    for (const u of status.lanUrls ?? []) {
      add(u.label, u.url);
    }
    if (typeof window !== 'undefined' && window.location.origin) {
      add('Alamat Saat Ini', window.location.origin);
    }
    return items;
  }, [status]);

  useEffect(() => {
    if (urlCandidates.length === 0) return;
    if (!selectedUrl || !urlCandidates.some((c) => c.url === selectedUrl)) {
      setSelectedUrl(status?.recommendedMobileUrl || urlCandidates[0].url);
    }
  }, [urlCandidates, selectedUrl, status?.recommendedMobileUrl]);

  const handleCopy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedUrl(text);
      onToast?.('success', 'Alamat disalin ke clipboard.');
      window.setTimeout(() => setCopiedUrl((cur) => (cur === text ? null : cur)), 2000);
    } catch {
      onToast?.('error', 'Clipboard tidak diizinkan oleh browser.');
    }
  };

  const handleInstallPwa = async () => {
    if (pwa.canPrompt) {
      const outcome = await pwa.triggerInstall();
      if (outcome === 'accepted') {
        onToast?.('success', 'KideaOS berhasil dipasang sebagai aplikasi.');
        return;
      }
      if (outcome === 'dismissed') {
        onToast?.('info', 'Pemasangan aplikasi dibatalkan.');
        return;
      }
    }
    setShowPwaGuide((v) => !v);
  };

  const handleSaveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingConfig(true);
    try {
      await api.saveRemoteConfig({
        publicUrl: publicUrlDraft.trim(),
        preferredMethod: preferredDraft,
        proxyEnabled: proxyEnabledDraft,
      });
      onToast?.('success', 'Pengaturan akses jarak jauh disimpan.');
      await loadStatus();
    } catch (err) {
      onToast?.('error', err instanceof Error ? err.message : 'Gagal menyimpan pengaturan.');
    } finally {
      setSavingConfig(false);
    }
  };

  const handleTailscale = async (action: 'up' | 'down') => {
    setTsBusy(true);
    try {
      const res = await api.tailscaleAction({
        action,
        ...(action === 'up' && tsAuthKey.trim() ? { authKey: tsAuthKey.trim() } : {}),
        ...(action === 'up' && tsHostname.trim() ? { hostname: tsHostname.trim() } : {}),
      });
      setTsAuthKey('');
      if (res.authUrl) {
        onToast?.('info', 'Klik tautan login Tailscale untuk menyelesaikan sambungan.');
      } else {
        onToast?.('success', res.detail || 'Status Tailscale diperbarui.');
      }
      await loadStatus();
    } catch (err) {
      onToast?.('error', err instanceof Error ? err.message : 'Operasi Tailscale gagal.');
    } finally {
      setTsBusy(false);
    }
  };

  if (loading && !status) {
    return (
      <div className="kidea-panel p-4 text-xs text-[var(--text-secondary)]">
        Memuat status akses jarak jauh & QR perangkat seluler...
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="kidea-panel p-4 flex flex-wrap items-center justify-between gap-3 text-xs">
        <span className="text-[var(--status-danger)]">{error}</span>
        <button type="button" onClick={loadStatus} className="kidea-btn-secondary px-3 py-1.5 text-xs">
          Muat Ulang
        </button>
      </div>
    );
  }

  if (!status) return null;

  const cctvApps = (status.proxyApps ?? []).filter((a) => a.isCctv);
  const ts = status.tailscale;
  const cf = status.cloudflare;

  return (
    <div className="space-y-4">
      {/* 1. Akses HP (PWA & QR) */}
      <section className="kidea-panel p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="kidea-widget-title flex items-center gap-2 text-[var(--text-primary)]">
              <Smartphone className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.6} />
              <span>Akses dari HP & Aplikasi PWA</span>
            </h2>
            <p className="text-xs text-[var(--text-secondary)] mt-0.5">
              Pindai kode QR dari kamera HP untuk membuka file, backup, atau pantau CCTV dari mana saja.
            </p>
          </div>
          <button
            type="button"
            onClick={loadStatus}
            disabled={loading}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1.5 text-xs"
            title="Segarkan status jaringan dan tunnel"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} strokeWidth={1.6} />
            <span>Segarkan</span>
          </button>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-[1fr_auto] gap-4 items-start">
          <div className="space-y-3 min-w-0">
            {urlCandidates.length > 0 && (
              <div className="flex flex-wrap gap-1.5" role="group" aria-label="Pilih alamat untuk kode QR">
                {urlCandidates.map((cand) => {
                  const active = selectedUrl === cand.url;
                  return (
                    <button
                      key={cand.url}
                      type="button"
                      onClick={() => setSelectedUrl(cand.url)}
                      className={`px-2.5 min-h-[34px] rounded-lg border text-xs font-medium transition-colors ${
                        active
                          ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                          : 'bg-[var(--bg-inset)] border-[var(--border-subtle)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                      }`}
                    >
                      {cand.label}
                    </button>
                  );
                })}
              </div>
            )}

            <div className="flex flex-wrap items-center gap-2">
              <input
                type="text"
                readOnly
                value={selectedUrl}
                aria-label="URL Akses KideaOS untuk HP"
                className="kidea-input flex-1 min-w-[200px] px-3 py-2 text-xs font-mono"
              />
              <button
                type="button"
                onClick={() => handleCopy(selectedUrl)}
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[36px] text-xs font-medium"
              >
                {copiedUrl === selectedUrl ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-[var(--status-success)]" />
                    <span>Tersalin</span>
                  </>
                ) : (
                  <>
                    <Copy className="w-3.5 h-3.5" />
                    <span>Salin Alamat</span>
                  </>
                )}
              </button>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {pwa.isInstalled ? (
                <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--status-success-bg)] text-[var(--status-success)]">
                  <Check className="w-3.5 h-3.5" />
                  Aplikasi PWA sudah terpasang
                </span>
              ) : (
                <button
                  type="button"
                  onClick={handleInstallPwa}
                  className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 min-h-[38px] text-xs font-medium"
                >
                  <Download className="w-3.5 h-3.5" />
                  <span>{pwa.canPrompt ? 'Pasang Aplikasi di Perangkat Ini' : 'Cara Pasang di HP (PWA)'}</span>
                </button>
              )}
            </div>

            {showPwaGuide && !pwa.isInstalled && (
              <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 text-xs text-[var(--text-secondary)] space-y-1.5">
                {pwa.isIos ? (
                  <p>
                    <strong className="text-[var(--text-primary)]">iPhone / iPad (Safari):</strong> buka URL di atas via Safari, ketuk tombol{' '}
                    <strong>Bagikan (Share)</strong>, lalu pilih <strong>Tambahkan ke Layar Utama (Add to Home Screen)</strong>.
                  </p>
                ) : (
                  <p>
                    <strong className="text-[var(--text-primary)]">Android (Chrome / Edge):</strong> buka menu browser{' '}
                    <strong>⋮</strong> lalu ketuk <strong>Pasang aplikasi / Tambahkan ke layar utama</strong>.
                  </p>
                )}
                {!pwa.isSecureContext && (
                  <p className="text-[11px] text-[var(--status-warning)]">
                    Catatan: tombol instalasi otomatis hanya muncul di browser bila dibuka lewat HTTPS (misalnya via Cloudflare Tunnel atau domain Tailscale HTTPS).
                  </p>
                )}
              </div>
            )}

            {cctvApps.length > 0 && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 space-y-2">
                <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
                  <Camera className="w-3.5 h-3.5 text-[var(--accent)]" />
                  <span>Pantau CCTV dari HP (Terproteksi Login)</span>
                </div>
                <div className="flex flex-wrap gap-2">
                  {cctvApps.map((app) => (
                    <button
                      key={app.id}
                      type="button"
                      disabled={readOnly || !status.config.proxyEnabled}
                      onClick={() => window.open(app.proxyPath, '_blank', 'noopener,noreferrer')}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-50"
                      title={readOnly ? 'Memerlukan akun admin' : `Buka ${app.name} melalui reverse proxy`}
                    >
                      <span>{app.name}</span>
                      <ExternalLink className="w-3 h-3" />
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          {selectedUrl && (
            <div className="flex flex-col items-center gap-1.5 mx-auto md:mx-0">
              <div className="bg-white p-2.5 rounded-xl border border-black/10 shadow-sm">
                <img
                  src={api.remoteQrUrl(selectedUrl)}
                  alt={`QR Code untuk ${selectedUrl}`}
                  className="w-36 h-36 object-contain"
                />
              </div>
              <span className="kidea-caption text-center max-w-[160px] truncate">
                Pindai dengan kamera HP
              </span>
            </div>
          )}
        </div>
      </section>

      {/* 2. Anti-CGNAT Remote Access (Tailscale + Cloudflare Tunnel) */}
      <div className={`grid grid-cols-1 ${compact ? '' : 'lg:grid-cols-2'} gap-4`}>
        {/* Tailscale Card */}
        <section className="kidea-panel p-4 space-y-3">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h3 className="text-xs font-medium text-[var(--text-primary)] flex items-center gap-1.5">
                <Wifi className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.6} />
                <span>Tailscale Mesh VPN (Anti-CGNAT)</span>
              </h3>
              <p className="kidea-caption mt-0.5">
                Akses pribadi jarak jauh tanpa port forwarding router maupun IP publik.
              </p>
            </div>
            <span
              className={`px-2 py-0.5 rounded text-[11px] font-medium shrink-0 ${
                ts.running
                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  : ts.backendState === 'NeedsLogin'
                    ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                    : 'bg-[var(--bg-inset)] text-[var(--text-secondary)]'
              }`}
            >
              {ts.running
                ? 'Terhubung'
                : ts.backendState === 'NeedsLogin'
                  ? 'Butuh Login'
                  : ts.installed
                    ? 'Terhenti'
                    : 'Belum Terpasang'}
            </span>
          </div>

          <p className="text-xs text-[var(--text-secondary)]">
            {ts.detail || (ts.installed ? `Status: ${ts.backendState}` : 'Tailscale belum terpasang di server ini.')}
          </p>

          {(ts.selfIp || ts.dnsName) && (
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-2.5 space-y-1 text-xs font-mono">
              {ts.selfIp && (
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[var(--text-secondary)]">Tailnet IP:</span>
                  <span className="text-[var(--text-primary)]">{ts.selfIp}</span>
                </div>
              )}
              {ts.dnsName && (
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[var(--text-secondary)]">MagicDNS:</span>
                  <span className="text-[var(--accent)] truncate">{ts.dnsName}</span>
                </div>
              )}
            </div>
          )}

          {ts.authUrl && (
            <a
              href={ts.authUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--accent)] hover:underline"
            >
              <span>Buka Tautan Login Tailscale</span>
              <ExternalLink className="w-3.5 h-3.5" />
            </a>
          )}

          {!readOnly && ts.installed && status.helperAvailable && (
            <div className="space-y-2.5 pt-1">
              {ts.running ? (
                <button
                  type="button"
                  disabled={tsBusy}
                  onClick={() => handleTailscale('down')}
                  className="kidea-btn-secondary px-3 py-1.5 text-xs font-medium"
                >
                  {tsBusy ? 'Memutus...' : 'Putuskan Tailscale'}
                </button>
              ) : (
                <>
                  {showTsKeyForm && (
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      <input
                        type="password"
                        value={tsAuthKey}
                        onChange={(e) => setTsAuthKey(e.target.value)}
                        placeholder="Auth Key opsional (tskey-auth-...)"
                        className="kidea-input px-2.5 py-1.5 text-xs font-mono"
                      />
                      <input
                        type="text"
                        value={tsHostname}
                        onChange={(e) => setTsHostname(e.target.value)}
                        placeholder="Nama perangkat opsional"
                        className="kidea-input px-2.5 py-1.5 text-xs"
                      />
                    </div>
                  )}
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={tsBusy}
                      onClick={() => handleTailscale('up')}
                      className="kidea-btn-primary px-3 py-1.5 text-xs font-medium"
                    >
                      {tsBusy ? 'Menyambungkan...' : 'Sambungkan Tailscale'}
                    </button>
                    <button
                      type="button"
                      onClick={() => setShowTsKeyForm((v) => !v)}
                      className="text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] underline"
                    >
                      {showTsKeyForm ? 'Sembunyikan Auth Key' : 'Pakai Auth Key'}
                    </button>
                  </div>
                </>
              )}
            </div>
          )}

          {!ts.installed && (
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-2.5 text-[11px] text-[var(--text-secondary)] space-y-1">
              <p>
                {status.helperAvailable
                  ? 'Untuk mengaktifkan Tailscale di host Debian/Ubuntu KideaOS, pasang paket resmi lalu segarkan panel ini:'
                  : 'Mode ini berjalan tanpa kidea-helper Linux. Pada perangkat NAS KideaOS, pasang paket Tailscale untuk kontrol 1-klik.'}
              </p>
              <code className="block font-mono text-[11px] text-[var(--text-primary)] select-all">
                curl -fsSL https://tailscale.com/install.sh | sh
              </code>
            </div>
          )}
        </section>

        {/* Cloudflare Tunnel & Public Domain Config */}
        <section className="kidea-panel p-4 space-y-3">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h3 className="text-xs font-medium text-[var(--text-primary)] flex items-center gap-1.5">
                <Cloud className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.6} />
                <span>Cloudflare Tunnel & Domain HTTPS</span>
              </h3>
              <p className="kidea-caption mt-0.5">
                Akses aman pakai domain sendiri lewat HTTPS tanpa membuka port IP rumah.
              </p>
            </div>
            <span
              className={`px-2 py-0.5 rounded text-[11px] font-medium shrink-0 ${
                cf.containerRunning || cf.hostBinaryInstalled
                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  : 'bg-[var(--bg-inset)] text-[var(--text-secondary)]'
              }`}
            >
              {cf.containerRunning
                ? 'Kontainer Aktif'
                : cf.hostBinaryInstalled
                  ? 'Siap di Host'
                  : cf.containerInstalled
                    ? 'Terpasang'
                    : 'Belum Terpasang'}
            </span>
          </div>

          <p className="text-xs text-[var(--text-secondary)]">{cf.detail}</p>

          {!cf.containerInstalled && !cf.hostBinaryInstalled && onNavigate && !readOnly && (
            <button
              type="button"
              onClick={() => onNavigate('applications')}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium"
            >
              <Globe className="w-3.5 h-3.5" />
              <span>Cari &ldquo;Cloudflare Tunnel&rdquo; di App Store</span>
            </button>
          )}

          {!readOnly && (
            <form onSubmit={handleSaveConfig} className="space-y-2.5 pt-1 border-t border-[var(--border-subtle)]">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                    URL Publik HTTPS (opsional)
                  </label>
                  <input
                    type="url"
                    value={publicUrlDraft}
                    onChange={(e) => setPublicUrlDraft(e.target.value)}
                    placeholder="https://nas.domainanda.com"
                    className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                    Prioritas Utama QR HP
                  </label>
                  <select
                    value={preferredDraft}
                    onChange={(e) => setPreferredDraft(e.target.value as RemoteConfig['preferredMethod'])}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs"
                  >
                    <option value="auto">Otomatis (Publik / Tailscale / LAN)</option>
                    <option value="lan">Jaringan Lokal (LAN Wi-Fi)</option>
                    <option value="tailscale">Tailscale VPN</option>
                    <option value="public">URL Publik HTTPS</option>
                  </select>
                </div>
              </div>

              <label className="flex items-center justify-between gap-2 text-xs cursor-pointer">
                <span className="text-[var(--text-primary)]">
                  Aktifkan Reverse Proxy Aplikasi Lokal (<code>/app-proxy/</code>)
                </span>
                <input
                  type="checkbox"
                  checked={proxyEnabledDraft}
                  onChange={(e) => setProxyEnabledDraft(e.target.checked)}
                />
              </label>

              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={savingConfig}
                  className="kidea-btn-primary px-3.5 py-1.5 text-xs font-medium"
                >
                  {savingConfig ? 'Menyimpan...' : 'Simpan Pengaturan'}
                </button>
              </div>
            </form>
          )}
        </section>
      </div>

      {/* 3. Built-in Reverse Proxy Apps */}
      {(!compact || (status.proxyApps?.length ?? 0) > 0) && (
        <section className="kidea-panel overflow-hidden">
          <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-xs font-medium text-[var(--text-primary)] flex items-center gap-1.5">
                <Shield className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.6} />
                <span>Reverse Proxy Aplikasi Terpasang</span>
              </h3>
              <p className="kidea-caption mt-0.5">
                Aplikasi lokal (<code className="font-mono">127.0.0.1</code>) tetap terlindungi di balik login KideaOS dan dapat dibuka dari HP atau luar rumah.
              </p>
            </div>
            <span
              className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                status.config.proxyEnabled
                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  : 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
              }`}
            >
              {status.config.proxyEnabled ? 'Proxy Aktif' : 'Proxy Nonaktif'}
            </span>
          </div>

          {readOnly && (
            <div className="px-4 py-2 bg-[var(--bg-inset)] border-b border-[var(--border-subtle)] text-[11px] text-[var(--text-secondary)]">
              Pembukaan jalur reverse proxy aplikasi memerlukan akun Pemilik/Admin.
            </div>
          )}

          {(status.proxyApps?.length ?? 0) === 0 ? (
            <div className="p-4 text-xs text-[var(--text-secondary)]">
              Belum ada aplikasi web aktif yang berjalan. Aplikasi HTTP yang dipasang akan otomatis muncul di sini.
            </div>
          ) : (
            <div className="divide-y divide-[var(--border-subtle)]">
              {status.proxyApps.map((app) => (
                <div
                  key={app.id}
                  className="px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs hover:bg-[var(--bg-hover)]"
                >
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-medium text-[var(--text-primary)]">{app.name}</span>
                      <span className="px-1.5 py-0.5 rounded text-[10px] font-mono bg-[var(--bg-inset)] text-[var(--text-secondary)]">
                        {app.localOnly ? `Lokal 127.0.0.1:${app.port}` : `Port :${app.port}`}
                      </span>
                      {app.isCctv && (
                        <span className="px-1.5 py-0.5 rounded text-[10px] font-medium bg-[var(--accent-subtle)] text-[var(--accent)]">
                          CCTV
                        </span>
                      )}
                    </div>
                    <div className="kidea-caption font-mono truncate">{app.proxyPath}</div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      onClick={() =>
                        handleCopy(
                          typeof window !== 'undefined' ? window.location.origin + app.proxyPath : app.proxyPath
                        )
                      }
                      className="kidea-btn-secondary px-2.5 py-1 text-xs inline-flex items-center gap-1"
                    >
                      <Copy className="w-3 h-3" />
                      <span>Salin</span>
                    </button>
                    <button
                      type="button"
                      disabled={readOnly || !status.config.proxyEnabled}
                      onClick={() => window.open(app.proxyPath, '_blank', 'noopener,noreferrer')}
                      className="kidea-btn-primary px-2.5 py-1 text-xs inline-flex items-center gap-1 disabled:opacity-45"
                    >
                      <span>Buka</span>
                      <ExternalLink className="w-3 h-3" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      )}
    </div>
  );
};
