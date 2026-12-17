// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  Cpu,
  Download,
  ExternalLink,
  FileCode2,
  FolderOpen,
  HardDrive,
  Info,
  Network,
  RefreshCw,
  ScrollText,
  Sliders,
  Trash2,
  X,
} from 'lucide-react';
import { api, buildAppLaunchUrl } from '../../api';
import type {
  AppItem,
  AppJobEvent,
  InstallRequest,
  PreflightResult,
  SystemMetrics,
} from '../../types';
import { AppBrandIcon } from './AppBrandIcon';
import { AppInstallProgress } from './AppInstallProgress';

import { isPreviewRuntime } from '../../utils/runtimeMode';

interface AppDetailDrawerProps {
  online: boolean;
  app: AppItem | null;
  metrics: SystemMetrics;
  hostArch: string;
  dockerAvailable: boolean;
  jobState?: { event: AppJobEvent | null; lines: string[] };
  onClose: () => void;
  onStartInstall: (req: InstallRequest) => Promise<void>;
  onUpdateApp: (id: string) => Promise<void>;
  onRequestUninstall: (app: AppItem) => void;
  onInspectApp: (app: AppItem, tab: 'logs' | 'compose') => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const AppDetailDrawer: React.FC<AppDetailDrawerProps> = ({
  app,
  metrics,
  hostArch,
  dockerAvailable, online,
  jobState,
  onClose,
  onStartInstall,
  onUpdateApp,
  onRequestUninstall,
  onInspectApp,
  onToast,
}) => {
  const [tab, setTab] = useState<'overview' | 'customize'>('overview');
  const [activeShotIdx, setActiveShotIdx] = useState(0);
  const [preflight, setPreflight] = useState<PreflightResult | null>(null);
  const [loadingPreflight, setLoadingPreflight] = useState(false);
  const [autoResolvePorts, setAutoResolvePorts] = useState(true);
  const [portDrafts, setPortDrafts] = useState<Record<string, string>>({});
  const [volDrafts, setVolDrafts] = useState<Record<string, string>>({});
  const [envDrafts, setEnvDrafts] = useState<Record<string, string>>({});
  const [submitting, setSubmitting] = useState(false);
  const [acknowledged, setAcknowledged] = useState(false);

  useEffect(() => {
    setTab('overview');
    setAcknowledged(false);
    setActiveShotIdx(0);
    setPreflight(null);
    setPortDrafts({});
    setVolDrafts({});
    setEnvDrafts({});
  }, [app?.id]);

  useEffect(() => {
    if (!app) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [app, onClose]);

  useEffect(() => {
    if (!app) return;
    let cancelled = false;
    setLoadingPreflight(true);
    api
      .preflightApp(app.id)
      .then((res) => {
        if (cancelled) return;
        setPreflight(res);
        const pMap: Record<string, string> = {};
        for (const p of res.ports || []) {
          pMap[`${p.containerPort}/${p.protocol}`] = String(p.hostPort);
        }
        setPortDrafts(pMap);

        const vMap: Record<string, string> = {};
        for (const v of res.volumes || []) {
          vMap[v.containerPath] = v.hostPath;
        }
        setVolDrafts(vMap);

        const eMap: Record<string, string> = {};
        for (const ev of res.envVars || []) {
          eMap[ev.key] = ev.defaultValue || '';
        }
        setEnvDrafts(eMap);
      })
      .catch(() => {
        if (!cancelled) setPreflight(null);
      })
      .finally(() => {
        if (!cancelled) setLoadingPreflight(false);
      });
    return () => {
      cancelled = true;
    };
  }, [app?.id]);

  const effectiveArch = preflight?.hostArch || hostArch || metrics.arch;
  const archCompat = app ? app.archCompatible !== false : true;
  const shots = useMemo(() => {
    if (!app) return [];
    const list = app.screenshots?.length ? app.screenshots : [];
    return list;
  }, [app]);

  if (!app) return null;

  const jobRunning = jobState?.event?.status === 'running';
  const busy = submitting || Boolean(jobRunning);
  const review = app.review;
  const needsReview = !!review && (review.critical > 0 || !review.targets);
  const preview = isPreviewRuntime(metrics);
  const canOperate = online && (preview || dockerAvailable);
  const cannotInstall = !canOperate || busy || !archCompat || (needsReview && !acknowledged);
  const tipsText = app.tipsBeforeInstall || app.beginnerTip;
  const portsToShow = preflight?.ports || app.portMappings || [];
  const volsToShow = preflight?.volumes || app.volumeMappings || [];
  const envsToShow = preflight?.envVars || app.envVars || [];
  const conflicts = preflight?.conflicts || [];

  const handleInstall = async (withOverrides: boolean) => {
    setSubmitting(true);
    try {
      const payload: InstallRequest = {
        id: app.id,
        autoResolvePorts,
      };
      if (withOverrides && portsToShow.length > 0) {
        payload.portOverrides = portsToShow
          .map((p) => {
            const val = Number(portDrafts[`${p.containerPort}/${p.protocol}`]);
            if (!Number.isInteger(val) || val < 1 || val > 65535) return null;
            return {
              containerPort: p.containerPort,
              protocol: p.protocol,
              hostPort: val,
            };
          })
          .filter((x): x is NonNullable<typeof x> => Boolean(x));
      }
      if (withOverrides && volsToShow.length > 0) {
        payload.volumeOverrides = volsToShow
          .map((v) => {
            const hp = (volDrafts[v.containerPath] || '').trim();
            if (!hp) return null;
            return { containerPath: v.containerPath, hostPath: hp, mode: v.mode };
          })
          .filter((x): x is NonNullable<typeof x> => Boolean(x));
      }
      if (withOverrides && Object.keys(envDrafts).length > 0) {
        payload.env = Object.fromEntries(
          Object.entries(envDrafts).filter(([key, value]) =>
            envsToShow.find(e => e.key === key)?.defaultValue !== value)
        );
      }
      await onStartInstall(payload);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal memulai instalasi.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/55 flex justify-end"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-labelledby="app-detail-title"
    >
      <div
        className="kidea-glass-dialog w-full max-w-2xl h-full rounded-none sm:rounded-l-2xl border-y-0 border-r-0 flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="p-4 sm:p-5 border-b border-[var(--border-subtle)] flex items-start justify-between gap-3 shrink-0">
          <div className="flex items-center gap-3.5 min-w-0">
            <AppBrandIcon appId={app.id} iconUrl={app.iconUrl} size="lg" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 id="app-detail-title" className="text-base font-medium text-[var(--text-primary)] truncate">
                  {app.name}
                </h2>
                <span className="text-[11px] font-medium px-2 py-0.5 rounded bg-[var(--bg-elevated)] text-[var(--text-secondary)]">
                  {app.custom ? 'Kustom' : 'Resmi Kidea'}
                </span>
              </div>
              <p className="kidea-caption truncate mt-0.5">
                {app.category}
                {app.developer ? ` · ${app.developer}` : ''}
                {app.port > 0 ? ` · :${app.port}` : ''}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {app.installed && app.scheme === 'tcp' ? (
              <code className="text-xs">{buildAppLaunchUrl(app)}</code>
            ) : app.installed ? (
              <button
                type="button"
                disabled={!online || !dockerAvailable}
                onClick={() => window.open(buildAppLaunchUrl(app), '_blank', 'noopener,noreferrer')}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[40px] sm:min-h-0 sm:h-8 text-xs disabled:opacity-45 disabled:cursor-not-allowed"
                title={dockerAvailable ? `Buka ${buildAppLaunchUrl(app)}` : 'Docker tidak tersedia'}
              >
                <ExternalLink className="w-3.5 h-3.5" strokeWidth={1.5} />
                <span>Buka</span>
              </button>
            ) : (
              <button
                type="button"
                disabled={cannotInstall}
                onClick={() => handleInstall(tab === 'customize')}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 min-h-[40px] sm:min-h-0 sm:h-8 text-xs disabled:opacity-50"
              >
                <Download className="w-3.5 h-3.5" strokeWidth={1.5} />
                <span>{busy ? 'Memasang…' : preview ? 'Pasang (Simulasi)' : 'Pasang'}</span>
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              className="min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
              aria-label="Tutup detail aplikasi"
            >
              <X className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </div>

        {/* Navigation Tabs */}
        <div className="px-4 sm:px-5 pt-3 border-b border-[var(--border-subtle)] flex items-center justify-between gap-3 shrink-0">
          <div className="inline-flex gap-1 pb-2.5">
            <button
              type="button"
              onClick={() => setTab('overview')}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                tab === 'overview'
                  ? 'kidea-tab-active'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              Ringkasan
            </button>
            <button
              type="button"
              onClick={() => setTab('customize')}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                tab === 'customize'
                  ? 'kidea-tab-active'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              <Sliders className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>Kustomisasi</span>
              {conflicts.length > 0 && (
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--status-warning)]" aria-label="Konflik port" />
              )}
            </button>
          </div>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-4 sm:p-5 space-y-4">
          {review && (
            <section className="rounded-xl border border-[var(--border-default)] p-3.5 space-y-2 text-xs leading-relaxed">
              <div className="font-medium">Pemeriksaan image · Trivy · Linux amd64</div>
              <p className={review.critical || review.high || !review.targets ? 'text-[var(--status-warning)]' : 'text-[var(--text-secondary)]'}>
                {review.targets ? `${review.critical} kerentanan kritis dan ${review.high} tingkat tinggi terdeteksi.` : 'Tidak ada paket yang bisa dinilai.'}
                {' '}Pemindaian {review.scannedAt.slice(0, 10)}. Akses bawaan hanya dari komputer server.
              </p>
              {needsReview && !app.installed && (
                <label className="flex items-center gap-2 cursor-pointer">
                  <input type="checkbox" checked={acknowledged} onChange={e => setAcknowledged(e.target.checked)} />
                  Saya memahami risiko dan ingin melanjutkan.
                </label>
              )}
            </section>
          )}
          {/* Architecture incompatibility warning */}
          {!archCompat && (
            <div
              role="alert"
              className="rounded-xl border border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)] p-3.5 flex items-start gap-2.5 text-xs"
            >
              <AlertTriangle className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5" strokeWidth={1.5} />
              <div className="space-y-1">
                <div className="font-medium text-[var(--text-primary)]">
                  Arsitektur CPU server tidak cocok
                </div>
                <p className="text-[var(--text-secondary)] leading-relaxed">
                  Server ini berjalan di arsitektur <code className="font-mono">{effectiveArch}</code>, sedangkan{' '}
                  {app.name} hanya mendukung{' '}
                  <code className="font-mono">{(app.architectures || []).join(', ') || 'tidak diketahui'}</code>. Kontainer berisiko gagal berjalan atau error format eksekusi jika tetap dipasang.
                </p>
              </div>
            </div>
          )}

          {/* Active SSE job progress */}
          {jobState?.event && (
            <AppInstallProgress event={jobState.event} lines={jobState.lines} />
          )}

          {/* Preview runtime notice */}
          {(preview || !dockerAvailable || !online) && (
            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex items-start gap-2.5 text-xs">
              <Info className="w-4 h-4 text-[var(--text-muted)] shrink-0 mt-0.5" strokeWidth={1.5} />
              <p className="text-[var(--text-secondary)]">
                {!online ? 'Koneksi terputus.' : preview ? 'Demo · Instalasi dan progres hanya simulasi.' : 'Docker tidak tersedia pada host ini.'}
              </p>
            </div>
          )}

          {tab === 'overview' ? (
            <div className="space-y-4">
              {shots.length > 0 && (
                <div className="space-y-2">
                  <div className="rounded-xl overflow-hidden border border-[var(--border-default)] bg-[var(--bg-inset)] aspect-video flex items-center justify-center">
                    <img
                      src={shots[Math.min(activeShotIdx, shots.length - 1)]}
                      alt={`Tangkapan layar ${app.name}`}
                      className="w-full h-full object-cover"
                    />
                  </div>
                  {shots.length > 1 && (
                    <div className="flex gap-2 overflow-x-auto pb-1">
                      {shots.map((src, idx) => (
                        <button
                          key={src}
                          type="button"
                          onClick={() => setActiveShotIdx(idx)}
                          className={`w-20 h-12 rounded-lg overflow-hidden border shrink-0 transition-opacity ${
                            idx === activeShotIdx
                              ? 'border-[var(--accent)] opacity-100'
                              : 'border-[var(--border-default)] opacity-65 hover:opacity-100'
                          }`}
                        >
                          <img src={src} alt="" className="w-full h-full object-cover" />
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              )}

              <div className="space-y-2">
                <h3 className="text-xs font-medium text-[var(--text-muted)]">Deskripsi</h3>
                <p className="text-sm text-[var(--text-primary)] leading-relaxed">{app.description}</p>
              </div>

              {tipsText && (
                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-1 text-xs">
                  <div className="font-medium text-[var(--text-primary)]">Panduan sebelum pasang</div>
                  <p className="text-[var(--text-secondary)] leading-relaxed">{tipsText}</p>
                </div>
              )}

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
                  <div className="kidea-caption flex items-center gap-1.5">
                    <HardDrive className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>Image & Estimasi RAM</span>
                  </div>
                  <div className="font-mono text-[var(--text-primary)] break-all">{app.image?.split('@')[0] || '-'}</div>
                  {app.image?.includes('@sha256:') && <details><summary className="cursor-pointer">Digest SHA-256</summary><code className="break-all">{app.image.split('@sha256:')[1]}</code></details>}
                  <div className="kidea-caption font-mono tabular-nums">~{app.ramEstimateMB} MB RAM</div>
                </div>

                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
                  <div className="kidea-caption flex items-center gap-1.5">
                    <Cpu className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>Arsitektur CPU</span>
                  </div>
                  <div className="font-mono text-[var(--text-primary)]">
                    {(app.architectures || ['amd64', 'arm64']).join(', ')}
                  </div>
                  <div className={`text-[11px] font-medium ${archCompat ? 'text-[var(--status-success)]' : 'text-[var(--status-warning)]'}`}>
                    {archCompat ? `Cocok dengan server (${effectiveArch})` : `Tidak cocok dengan server (${effectiveArch})`}
                  </div>
                </div>

                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
                  <div className="kidea-caption flex items-center gap-1.5">
                    <Network className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{app.scheme === 'tcp' ? 'Koneksi TCP' : 'Akses Port Web'}</span>
                  </div>
                  <div className="font-mono tabular-nums text-[var(--text-primary)] truncate">
                    {app.port > 0 ? buildAppLaunchUrl(app) : 'Tanpa port web'}
                  </div>
                </div>

                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
                  <div className="kidea-caption flex items-center gap-1.5">
                    <FolderOpen className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{app.image.includes('@sha256:') ? 'Penyimpanan' : 'Folder Data Aplikasi'}</span>
                  </div>
                  <div className="font-mono text-[11px] text-[var(--text-primary)] break-all">
                    {app.image.includes('@sha256:') && !app.composeModified
                      ? (volsToShow.length ? `Volume Docker · ${app.id}` : 'Tanpa volume persisten')
                      : (preflight?.appDataPath || app.appDataPath || `/DATA/AppData/${app.id}`)}
                  </div>
                </div>
              </div>

              {app.installed && (
                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2.5">
                  <div className="text-xs font-medium text-[var(--text-primary)]">Kelola Aplikasi Terpasang</div>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      disabled={busy || !canOperate}
                      onClick={() => onUpdateApp(app.id)}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-50"
                    >
                      <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Perbarui Image</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => onInspectApp(app, 'logs')}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                    >
                      <ScrollText className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Lihat Log</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => onInspectApp(app, 'compose')}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                    >
                      <FileCode2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Edit Compose</span>
                    </button>
                    <button
                      type="button"
                      disabled={busy || !canOperate}
                      onClick={() => onRequestUninstall(app)}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs text-[var(--status-danger)]"
                    >
                      <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Uninstall</span>
                    </button>
                  </div>
                </div>
              )}
            </div>
          ) : (
            <div className="space-y-4 text-xs">
              {loadingPreflight ? (
                <div className="kidea-caption py-4">Memeriksa ketersediaan port dan direktori host…</div>
              ) : null}

              {conflicts.length > 0 && (
                <div
                  role="alert"
                  className="rounded-xl border border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)] p-3.5 space-y-2"
                >
                  <div className="flex items-center gap-2 font-medium text-[var(--status-warning)]">
                    <AlertTriangle className="w-4 h-4 shrink-0" strokeWidth={1.5} />
                    <span>Konflik port host terdeteksi</span>
                  </div>
                  {conflicts.map((c) => (
                    <div key={`${c.port}-${c.protocol}`} className="flex flex-wrap items-center justify-between gap-2 text-[var(--text-primary)]">
                      <span>
                        Port <code className="font-mono">:{c.port}/{c.protocol}</code> dipakai oleh {c.conflictWith}.
                      </span>
                      {c.suggestedPort > 0 && (
                        <button
                          type="button"
                          onClick={() => {
                            setPortDrafts((prev) => {
                              const next = { ...prev };
                              for (const pm of portsToShow) {
                                if (pm.hostPort === c.port && pm.protocol === c.protocol) {
                                  next[`${pm.containerPort}/${pm.protocol}`] = String(c.suggestedPort);
                                }
                              }
                              return next;
                            });
                          }}
                          className="kidea-btn-secondary px-2.5 py-1 text-[11px]"
                        >
                          Pakai saran :{c.suggestedPort}
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              )}

              <label className="flex items-center gap-2.5 rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 cursor-pointer">
                <input
                  type="checkbox"
                  checked={autoResolvePorts}
                  onChange={(e) => setAutoResolvePorts(e.target.checked)}
                  className="h-4 w-4 rounded accent-[var(--accent)]"
                />
                <span className="text-[var(--text-primary)]">
                  Otomatis alihkan port host ke port kosong terdekat jika terjadi bentrok
                </span>
              </label>

              {/* Ports */}
              <div className="space-y-2">
                <div className="font-medium text-[var(--text-primary)]">Pemetaan Port</div>
                {portsToShow.length === 0 ? (
                  <p className="kidea-caption">Tidak ada port host yang diekspos.</p>
                ) : (
                  <div className="space-y-2">
                    {portsToShow.map((p) => {
                      const k = `${p.containerPort}/${p.protocol}`;
                      return (
                        <div key={k} className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex flex-wrap items-center justify-between gap-3">
                          <div className="min-w-0">
                            <div className="font-mono text-[var(--text-primary)]">
                              Kontainer :{p.containerPort}/{p.protocol}
                            </div>
                            {p.description && <div className="kidea-caption">{p.description}</div>}
                          </div>
                          <div className="flex items-center gap-2">
                            <span className="kidea-caption">Host</span>
                            <input
                              type="number"
                              min={1}
                              max={65535}
                              value={portDrafts[k] ?? String(p.hostPort || '')}
                              onChange={(e) => setPortDrafts((prev) => ({ ...prev, [k]: e.target.value }))}
                              className="kidea-input w-28 px-2.5 py-1.5 font-mono text-xs tabular-nums"
                            />
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              {/* Volumes */}
              <div className="space-y-2">
                <div className="font-medium text-[var(--text-primary)]">Folder Penyimpanan & Persistensi</div>
                {volsToShow.length === 0 ? (
                  <p className="kidea-caption">Aplikasi tidak memetakan volume khusus.</p>
                ) : (
                  <div className="space-y-2">
                    {volsToShow.map((v) => (
                      <div key={v.containerPath} className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1.5">
                        <div className="flex items-center justify-between gap-2 font-mono text-[11px] text-[var(--text-secondary)]">
                          <span>Target: {v.containerPath}</span>
                          <span>{v.mode}</span>
                        </div>
                        <input
                          value={volDrafts[v.containerPath] ?? v.hostPath}
                          onChange={(e) => setVolDrafts((prev) => ({ ...prev, [v.containerPath]: e.target.value }))}
                          className="kidea-input w-full px-2.5 py-1.5 font-mono text-xs"
                        />
                        {v.description && <div className="kidea-caption">{v.description}</div>}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Env Vars */}
              {envsToShow.length > 0 && (
                <div className="space-y-2">
                  <div className="font-medium text-[var(--text-primary)]">Variabel Lingkungan</div>
                  <div className="space-y-2">
                    {envsToShow.map((ev) => (
                      <div key={ev.key} className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1.5">
                        <div className="font-mono text-[11px] text-[var(--text-primary)]">{ev.key}</div>
                        <input
                          value={envDrafts[ev.key] ?? ev.defaultValue}
                          onChange={(e) => setEnvDrafts((prev) => ({ ...prev, [ev.key]: e.target.value }))}
                          className="kidea-input w-full px-2.5 py-1.5 font-mono text-xs"
                        />
                        {ev.description && <div className="kidea-caption">{ev.description}</div>}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* System auto-injected env info */}
              {preflight?.defaultEnv && (
                <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 space-y-1.5">
                  <div className="font-medium text-[var(--text-secondary)]">Variabel Sistem Otomatis (.env)</div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-1 font-mono text-[11px] text-[var(--text-muted)]">
                    {Object.entries(preflight.defaultEnv).map(([k, v]) => (
                      <div key={k} className="truncate">
                        {k}={v}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {!app.installed && (
                <div className="pt-2 flex justify-end">
                  <button
                    type="button"
                      disabled={cannotInstall}
                    onClick={() => handleInstall(true)}
                    className="kidea-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs disabled:opacity-50"
                  >
                    <Download className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{busy ? 'Memasang…' : 'Terapkan Pengaturan & Pasang'}</span>
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
