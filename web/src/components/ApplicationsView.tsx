// SPDX-License-Identifier: Apache-2.0

import React, { Suspense, lazy, memo, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  Cctv,
  CheckCircle2,
  Code2,
  ExternalLink,
  FolderOpen,
  HeartPulse,
  Layers,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Sparkles,
  Square,
  TerminalSquare,
  Trash2,
  X,
} from 'lucide-react';
import { api, buildAppLaunchUrl } from '../api';
import type {
  AppItem,
  AppJobEvent,
  InstallRequest,
  NavPage,
  PortOverride,
  PreflightResult,
  StoreStatus,
  SystemMetrics,
  VolumeOverride,
} from '../types';
import { getRuntimeLabel, getRuntimeMode, isPreviewRuntime } from '../utils/runtimeMode';
import { AppBrandIcon } from './ui/AppBrandIcon';
import { AppInstallProgress } from './ui/AppInstallProgress';
import './ApplicationsView.css';

const AppUninstallDialog = lazy(() =>
  import('./ui/AppUninstallDialog').then((m) => ({ default: m.AppUninstallDialog }))
);
const ConfirmDialog = lazy(() =>
  import('./ui/ConfirmDialog').then((m) => ({ default: m.ConfirmDialog }))
);
const CustomAppModal = lazy(() =>
  import('./ui/CustomAppModal').then((m) => ({ default: m.CustomAppModal }))
);

interface ApplicationsViewProps {
  online: boolean;
  catalogError: boolean;
  apps: AppItem[];
  metrics: SystemMetrics;
  storeStatus: StoreStatus | null;
  hostArch: string;
  appDataDir: string;
  dockerAvailable: boolean;
  compact: boolean;
  activeJobs: Record<string, { event: AppJobEvent | null; lines: string[] }>;
  onStartInstallJob: (req: InstallRequest) => Promise<void>;
  onUpdateAppJob: (id: string, targetImage?: string) => Promise<void>;
  onRollbackAppJob?: (id: string) => Promise<void>;
  onUninstallAppJob: (id: string, deleteData: boolean) => Promise<void>;
  onSyncStore: () => Promise<void>;
  onTrackJob: (jobId: string, appId: string) => void;
  onRefreshApps: () => Promise<void>;
  onInspectApp: (app: AppItem, tab: 'logs' | 'compose') => void;
  busyAppId: string | null;
  setupCompleted: boolean;
  onNavigate: (page: NavPage) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

type CategoryFilter = '__discover__' | '__core__' | '__installed__' | string;
type DetailTab = 'overview' | 'info' | 'customize';

function pickFeaturedApp(apps: AppItem[]): AppItem | null {
  if (apps.length === 0) return null;
  return (
    apps.find((a) => a.featured) ||
    apps.find((a) => a.id === 'immich') ||
    apps.find((a) => a.id === 'jellyfin') ||
    apps[0]
  );
}

function normalizeArchLabel(archs?: string[]): string {
  if (!archs || archs.length === 0) return 'amd64 / arm64';
  return archs.join(', ');
}

const ApplicationsViewImpl: React.FC<ApplicationsViewProps> = ({
  online,
  catalogError,
  apps,
  metrics,
  storeStatus,
  hostArch,
  appDataDir,
  dockerAvailable,
  compact,
  activeJobs,
  onStartInstallJob,
  onUpdateAppJob,
  onRollbackAppJob,
  onUninstallAppJob,
  onSyncStore,
  onTrackJob,
  onRefreshApps,
  onInspectApp,
  busyAppId,
  setupCompleted,
  onNavigate,
  onToast,
}) => {
  const [activeCategory, setActiveCategory] = useState<CategoryFilter>('__discover__');
  const [search, setSearch] = useState('');
  const [selectedAppId, setSelectedAppId] = useState<string | null>(null);
  const [detailTab, setDetailTab] = useState<DetailTab>('overview');
  const [activeShotIdx, setActiveShotIdx] = useState(0);
  const [syncing, setSyncing] = useState(false);

  const [customOpen, setCustomOpen] = useState(false);
  const [lastCustomAppId, setLastCustomAppId] = useState<string | null>(null);
  const [uninstallTarget, setUninstallTarget] = useState<AppItem | null>(null);
  const [rollbackTarget, setRollbackTarget] = useState<AppItem | null>(null);
  const [showCustomCandidate, setShowCustomCandidate] = useState(false);
  const [customCandidateImage, setCustomCandidateImage] = useState('');
  const [checkingHealth, setCheckingHealth] = useState(false);
  const [healthResult, setHealthResult] = useState<{
    appId: string;
    healthy: boolean;
    message: string;
    checkedAt: string;
  } | null>(null);

  // Detail preflight & customization state
  const [preflight, setPreflight] = useState<PreflightResult | null>(null);
  const [preflightLoading, setPreflightLoading] = useState(false);
  const [preflightError, setPreflightError] = useState<string | null>(null);
  const [autoResolvePorts, setAutoResolvePorts] = useState(true);
  const [portDrafts, setPortDrafts] = useState<PortOverride[]>([]);
  const [volDrafts, setVolDrafts] = useState<VolumeOverride[]>([]);
  const [envDrafts, setEnvDrafts] = useState<Record<string, string>>({});
  const [ackSecurityWarning, setAckSecurityWarning] = useState(false);
  const [actionBusyId, setActionBusyId] = useState<string | null>(null);

  const runtimeMode = getRuntimeMode(metrics, online);
  const runtimeLabel = getRuntimeLabel(runtimeMode);
  const preview = isPreviewRuntime(metrics);
  const resolvedHostArch = hostArch || storeStatus?.hostArch || metrics.arch || 'belum diketahui';
  const resolvedAppDataDir = appDataDir || storeStatus?.appDataDir || '/DATA/AppData';
  const canMutateDocker = online && dockerAvailable && !preview;

  const selectedApp = useMemo(
    () => (selectedAppId ? apps.find((a) => a.id === selectedAppId) ?? null : null),
    [apps, selectedAppId]
  );

  const catalogApps = useMemo(() => apps.filter((app) => app.archCompatible !== false), [apps]);
  const installedApps = useMemo(() => apps.filter((app) => app.installed), [apps]);

  // Build ordered category list
  const categories = useMemo(() => {
    const map = new Map<string, number>();
    for (const cat of storeStatus?.categories ?? []) {
      if (cat && !map.has(cat)) map.set(cat, 0);
    }
    for (const app of catalogApps) {
      if (app.category) {
        map.set(app.category, (map.get(app.category) ?? 0) + 1);
      }
    }
    return Array.from(map.entries())
      .filter(([, count]) => count > 0)
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], 'id'));
  }, [catalogApps, storeStatus?.categories]);

  const coreCount = useMemo(() => catalogApps.filter((a) => a.coreTier).length, [catalogApps]);

  const featuredApp = useMemo(() => pickFeaturedApp(catalogApps), [catalogApps]);

  const filteredApps = useMemo(() => {
    const q = search.trim().toLowerCase();
    const source = activeCategory === '__installed__' ? installedApps : catalogApps;
    return source.filter((app) => {
      if (activeCategory === '__core__' && !app.coreTier) return false;
      if (
        activeCategory !== '__discover__' &&
        activeCategory !== '__core__' &&
        activeCategory !== '__installed__' &&
        app.category !== activeCategory
      ) {
        return false;
      }
      if (!q) return true;
      return (
        app.name.toLowerCase().includes(q) ||
        app.tagline.toLowerCase().includes(q) ||
        app.category.toLowerCase().includes(q) ||
        app.id.toLowerCase().includes(q)
      );
    });
  }, [catalogApps, installedApps, activeCategory, search]);

  // Reset detail sub-state when switching apps & load preflight
  useEffect(() => {
    if (!selectedApp) {
      setPreflight(null);
      setPreflightError(null);
      setPreflightLoading(false);
      return;
    }

    let cancelled = false;
    setDetailTab('overview');
    setActiveShotIdx(0);
    setAutoResolvePorts(true);
    setAckSecurityWarning(false);
    setPreflightLoading(true);
    setPreflightError(null);

    api
      .preflightApp(selectedApp.id)
      .then((pf) => {
        if (cancelled) return;
        setPreflight(pf);
        setPortDrafts(
          (pf.ports ?? []).map((p) => {
            const conflict = (pf.conflicts ?? []).find(
              (c) =>
                c.port === p.hostPort &&
                c.protocol.toLowerCase() === (p.protocol || 'tcp').toLowerCase()
            );
            return {
              containerPort: p.containerPort,
              hostPort: conflict?.suggestedPort || p.hostPort,
              protocol: p.protocol || 'tcp',
            };
          })
        );
        setVolDrafts(
          (pf.volumes ?? []).map((v) => ({
            containerPath: v.containerPath,
            hostPath: v.hostPath,
            mode: v.mode,
          }))
        );
        const initialEnv: Record<string, string> = {};
        for (const ev of pf.envVars ?? selectedApp.envVars ?? []) {
          initialEnv[ev.key] = ev.defaultValue ?? '';
        }
        setEnvDrafts(initialEnv);
      })
      .catch((err) => {
        if (cancelled) return;
        setPreflight(null);
        setPreflightError(
          err instanceof Error ? err.message : 'Pratinjau konfigurasi belum tersedia.'
        );
        setPortDrafts(
          (selectedApp.portMappings ?? []).map((p) => ({
            containerPort: p.containerPort,
            hostPort: p.hostPort,
            protocol: p.protocol || 'tcp',
          }))
        );
        setVolDrafts(
          (selectedApp.volumeMappings ?? []).map((v) => ({
            containerPath: v.containerPath,
            hostPath: v.hostPath,
            mode: v.mode,
          }))
        );
      })
      .finally(() => {
        if (!cancelled) setPreflightLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [selectedApp?.id]);

  // Escape navigates back from Product Detail Page to Storefront before WindowManager closes window
  useEffect(() => {
    if (!selectedApp || customOpen || uninstallTarget) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (document.querySelector('[role="dialog"][aria-modal="true"]:not(.kidea-window)')) return;
      e.preventDefault();
      e.stopPropagation();
      setSelectedAppId(null);
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [selectedApp, customOpen, uninstallTarget]);

  const handleSyncClick = async () => {
    if (!online || syncing) return;
    setSyncing(true);
    try {
      await onSyncStore();
    } finally {
      setSyncing(false);
    }
  };

  const handleOpenApp = (app: AppItem) => {
    const url = buildAppLaunchUrl(app);
    if (app.scheme === 'tcp') {
      if (navigator.clipboard?.writeText) {
        navigator.clipboard.writeText(url).catch(() => {});
      }
      onToast('info', `Alamat TCP ${app.name}: ${url}`);
      return;
    }
    window.open(url, '_blank', 'noopener,noreferrer');
  };

  const handleToggleRunning = async (app: AppItem) => {
    if (!canMutateDocker) {
      onToast(
        'info',
        preview
          ? `${app.name} berjalan dalam mode Simulasi.`
          : 'Docker belum aktif di server untuk menjalankan kontainer.'
      );
      return;
    }
    const action = app.status === 'running' ? 'stop' : 'start';
    setActionBusyId(app.id);
    try {
      await api.appAction(app.id, action);
      await onRefreshApps();
      onToast(
        'success',
        action === 'start' ? `${app.name} berhasil dinyalakan.` : `${app.name} dihentikan.`
      );
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : `Gagal mengubah status ${app.name}.`);
    } finally {
      setActionBusyId(null);
    }
  };

  const handleInstall = async (app: AppItem, customized: boolean) => {
    if (!canMutateDocker) {
      onToast(
        'info',
        preview
          ? `Mode Simulasi aktif — pasang ${app.name} hanya tersedia di server Linux dengan Docker.`
          : 'Docker Engine belum tersedia di server.'
      );
      return;
    }
    if (app.archCompatible === false) {
      onToast('error', `${app.name} belum mendukung arsitektur CPU ${resolvedHostArch}.`);
      return;
    }
    const req: InstallRequest = {
      id: app.id,
      autoResolvePorts: customized ? autoResolvePorts : true,
      ...(customized
        ? {
            portOverrides: portDrafts,
            volumeOverrides: volDrafts,
            env: envDrafts,
          }
        : {}),
    };
    await onStartInstallJob(req);
  };

  const handleConfirmUninstall = async (deleteData: boolean) => {
    if (!uninstallTarget) return;
    const target = uninstallTarget;
    setUninstallTarget(null);
    await onUninstallAppJob(target.id, deleteData);
  };

  const renderPrimaryRowAction = (app: AppItem) => {
    const job = activeJobs[app.id];
    const jobRunning = job?.event?.status === 'running';
    const isBusy = busyAppId === app.id || actionBusyId === app.id || jobRunning;

    if (jobRunning && job.event) {
      return (
        <button
          type="button"
          className="appstore-pill appstore-pill-tint"
          onClick={(e) => {
            e.stopPropagation();
            setSelectedAppId(app.id);
          }}
        >
          <span className="tabular-nums">{Math.round(job.event.percent ?? 0)}%</span>
        </button>
      );
    }

    if (app.installed) {
      if (app.status === 'running') {
        return (
          <button
            type="button"
            className="appstore-pill appstore-pill-primary"
            onClick={(e) => {
              e.stopPropagation();
              if (preview) {
                setSelectedAppId(app.id);
                return;
              }
              handleOpenApp(app);
            }}
          >
            {preview ? 'Lihat' : 'Buka'}
          </button>
        );
      }
      return (
        <button
          type="button"
          className="appstore-pill appstore-pill-tint"
          disabled={isBusy || !canMutateDocker}
          onClick={(e) => {
            e.stopPropagation();
            handleToggleRunning(app);
          }}
        >
          {isBusy ? 'Memulai…' : 'Nyalakan'}
        </button>
      );
    }

    if (preview) {
      return (
        <button
          type="button"
          className="appstore-pill appstore-pill-neutral"
          onClick={(e) => {
            e.stopPropagation();
            setSelectedAppId(app.id);
          }}
        >
          Lihat
        </button>
      );
    }

    return (
      <button
        type="button"
        className="appstore-pill appstore-pill-tint"
        disabled={isBusy || !canMutateDocker || app.archCompatible === false}
        title={
          app.archCompatible === false
            ? `Tidak kompatibel dengan CPU ${resolvedHostArch}`
            : !dockerAvailable
              ? 'Docker Engine belum aktif'
              : `Pasang ${app.name}`
        }
        onClick={(e) => {
          e.stopPropagation();
          handleInstall(app, false);
        }}
      >
        {isBusy ? 'Memasang…' : 'Pasang'}
      </button>
    );
  };

  const activeCategoryTitle =
    activeCategory === '__discover__'
      ? 'Temukan Aplikasi'
      : activeCategory === '__core__'
        ? '10 Inti Terkurasi'
        : activeCategory === '__installed__'
          ? 'Aplikasi Terpasang'
          : activeCategory;

  const selectedJob = selectedApp ? activeJobs[selectedApp.id] ?? null : null;
  const selectedJobRunning = selectedJob?.event?.status === 'running';
  const selectedBusy = Boolean(
    selectedApp &&
      (busyAppId === selectedApp.id || actionBusyId === selectedApp.id || selectedJobRunning)
  );
  const needsSecurityAck = Boolean(
    selectedApp?.review &&
      (selectedApp.review.critical > 0 || selectedApp.review.high > 0) &&
      !selectedApp.installed
  );
  const selectedArchCompat = selectedApp ? selectedApp.archCompatible !== false : true;
  const screenshots = selectedApp?.screenshots ?? [];

  return (
    <div className="appstore-shell">
      {/* Left Sidebar (Apple App Store inspired categories + search) */}
      <aside className="appstore-sidebar" aria-label="Navigasi App Store">
        <div className="appstore-search">
          <Search className="appstore-search-icon" strokeWidth={1.6} aria-hidden="true" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Cari aplikasi…"
            aria-label="Cari aplikasi di App Store"
            className="appstore-search-input"
          />
          {search && (
            <button
              type="button"
              className="appstore-search-clear"
              onClick={() => setSearch('')}
              aria-label="Bersihkan pencarian"
            >
              <X className="w-3.5 h-3.5" strokeWidth={1.7} />
            </button>
          )}
        </div>

        <div className="appstore-nav-scroll">
          <nav className="appstore-nav-section" aria-label="Kategori App Store">
            <div className="appstore-nav-heading">Jelajahi</div>
            <button
              type="button"
              className="appstore-nav-btn"
              data-active={activeCategory === '__discover__' && !selectedApp}
              aria-current={activeCategory === '__discover__' && !selectedApp ? 'page' : undefined}
              onClick={() => {
                setActiveCategory('__discover__');
                setSelectedAppId(null);
              }}
            >
              <span className="appstore-nav-btn-left">
                <Sparkles className="w-4 h-4 shrink-0" strokeWidth={1.6} />
                <span>Temukan</span>
              </span>
              <span className="appstore-nav-count">{catalogApps.length}</span>
            </button>

            {coreCount > 0 && (
              <button
                type="button"
                className="appstore-nav-btn"
                data-active={activeCategory === '__core__' && !selectedApp}
                aria-current={activeCategory === '__core__' && !selectedApp ? 'page' : undefined}
                onClick={() => {
                  setActiveCategory('__core__');
                  setSelectedAppId(null);
                }}
              >
                <span className="appstore-nav-btn-left">
                  <ShieldCheck className="w-4 h-4 shrink-0" strokeWidth={1.6} />
                  <span>10 Inti Terkurasi</span>
                </span>
                <span className="appstore-nav-count">{coreCount}</span>
              </button>
            )}

            <button
              type="button"
              className="appstore-nav-btn"
              data-active={activeCategory === '__installed__' && !selectedApp}
              aria-current={activeCategory === '__installed__' && !selectedApp ? 'page' : undefined}
              onClick={() => {
                setActiveCategory('__installed__');
                setSelectedAppId(null);
              }}
            >
              <span className="appstore-nav-btn-left">
                <Layers className="w-4 h-4 shrink-0" strokeWidth={1.6} />
                <span>Terpasang</span>
              </span>
              <span className="appstore-nav-count">{installedApps.length}</span>
            </button>

            {categories.length > 0 && <div className="appstore-nav-heading mt-2">Kategori</div>}
            {categories.map(([cat, count]) => {
              const active = activeCategory === cat && !selectedApp;
              return (
                <button
                  key={cat}
                  type="button"
                  className="appstore-nav-btn"
                  data-active={active}
                  aria-current={active ? 'page' : undefined}
                  onClick={() => {
                    setActiveCategory(cat);
                    setSelectedAppId(null);
                  }}
                >
                  <span className="appstore-nav-btn-left">
                    {cat === 'CCTV' ? (
                      <Cctv className="w-3.5 h-3.5 shrink-0 text-[var(--accent)]" strokeWidth={1.7} />
                    ) : (
                      <FolderOpen className="w-3.5 h-3.5 shrink-0 opacity-75" strokeWidth={1.6} />
                    )}
                    <span>{cat}</span>
                  </span>
                  <span className="appstore-nav-count">{count}</span>
                </button>
              );
            })}
          </nav>
        </div>

        <div className="appstore-sidebar-foot">
          <div className="appstore-runtime-row">
            <span className="truncate font-medium">Kidea App Store</span>
            <span className="appstore-sim-tag">
              {preview ? 'Simulasi' : runtimeLabel} · {resolvedHostArch}
            </span>
          </div>

          <div className="appstore-foot-actions">
            <button
              type="button"
              className="appstore-pill appstore-pill-neutral text-xs"
              disabled={!online || syncing}
              onClick={handleSyncClick}
              title={
                storeStatus?.lastSyncedAt
                  ? `Terakhir sinkron: ${new Date(storeStatus.lastSyncedAt).toLocaleString('id-ID')}`
                  : 'Sinkronkan katalog Kidea App Store'
              }
            >
              <RefreshCw
                className={`w-3.5 h-3.5 ${syncing ? 'animate-spin' : ''}`}
                strokeWidth={1.6}
              />
              <span>{syncing ? 'Menyinkron…' : 'Sinkron'}</span>
            </button>

            <button
              type="button"
              className="appstore-pill appstore-pill-tint text-xs"
              onClick={() => setCustomOpen(true)}
              title="Pasang kontainer Compose mandiri"
            >
              <Plus className="w-3.5 h-3.5" strokeWidth={1.8} />
              <span>Kustom</span>
            </button>
          </div>
        </div>
      </aside>

      {/* Main Content Canvas: either Storefront OR In-Window Product Detail */}
      {selectedApp ? (
        <div className="appstore-detail-pane">
          <div className="appstore-detail-bar">
            <div className="flex items-center gap-2 min-w-0">
              <button
                type="button"
                className="appstore-pill appstore-pill-neutral"
                onClick={() => setSelectedAppId(null)}
              >
                <ArrowLeft className="w-3.5 h-3.5" strokeWidth={1.8} />
                <span>Kembali</span>
              </button>
              <span className="text-xs text-[var(--text-muted)] truncate hidden sm:inline">
                {selectedApp.category} / {selectedApp.name}
              </span>
            </div>

            {selectedApp.installed && (
              <div className="flex items-center gap-1.5 flex-wrap">
                <button
                  type="button"
                  className="appstore-pill appstore-pill-neutral"
                  onClick={() => onInspectApp(selectedApp, 'logs')}
                >
                  <TerminalSquare className="w-3.5 h-3.5" strokeWidth={1.6} />
                  <span>Log</span>
                </button>
                <button
                  type="button"
                  className="appstore-pill appstore-pill-neutral"
                  onClick={() => onInspectApp(selectedApp, 'compose')}
                >
                  <Code2 className="w-3.5 h-3.5" strokeWidth={1.6} />
                  <span>Compose</span>
                </button>
                <button
                  type="button"
                  className="appstore-pill appstore-pill-danger"
                  disabled={selectedBusy || !canMutateDocker}
                  onClick={() => setUninstallTarget(selectedApp)}
                >
                  <Trash2 className="w-3.5 h-3.5" strokeWidth={1.6} />
                  <span>Hapus</span>
                </button>
              </div>
            )}
          </div>

          <div className="appstore-detail-body">
            <div className="appstore-detail-inner">
            {/* Hero Header */}
            <div className="appstore-detail-hero">
              <div className="appstore-detail-hero-left">
                <AppBrandIcon
                  appId={selectedApp.id}
                  iconUrl={selectedApp.iconUrl}
                  size="xl"
                />

                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <h2 className="text-xl font-bold tracking-tight text-[var(--text-primary)] m-0">
                      {selectedApp.name}
                    </h2>
                    {preview && <span className="appstore-sim-tag">Simulasi</span>}
                    {selectedApp.custom && <span className="appstore-sim-tag">Kustom</span>}
                    {selectedApp.installed && (
                      <span
                        className="appstore-sim-tag"
                        style={{
                          color:
                            selectedApp.status === 'running'
                              ? 'var(--status-success)'
                              : 'var(--text-muted)',
                        }}
                      >
                        {selectedApp.status === 'running' ? 'Berjalan' : 'Berhenti'}
                      </span>
                    )}
                  </div>
                  <p className="text-sm text-[var(--text-secondary)] mt-1 mb-0">
                    {selectedApp.tagline}
                  </p>
                  <p className="text-xs text-[var(--text-muted)] mt-1 mb-0">
                    Pengembang: {selectedApp.developer || selectedApp.author || 'Kurasi Resmi Kidea'}
                  </p>
                </div>
              </div>

              {/* Primary CTA cluster */}
              <div className="appstore-detail-cta">
                {selectedApp.installed ? (
                  <>
                    {selectedApp.status === 'running' ? (
                      <>
                        <button
                          type="button"
                          className="appstore-pill appstore-pill-primary"
                          disabled={preview}
                          title={
                            preview
                              ? 'Aplikasi tidak dijalankan nyata pada Mode Simulasi'
                              : `Buka ${buildAppLaunchUrl(selectedApp)}`
                          }
                          onClick={() => handleOpenApp(selectedApp)}
                        >
                          <ExternalLink className="w-3.5 h-3.5" strokeWidth={1.7} />
                          <span>{preview ? 'Pratinjau Simulasi' : 'Buka Aplikasi'}</span>
                        </button>
                        <button
                          type="button"
                          className="appstore-pill appstore-pill-neutral"
                          disabled={selectedBusy || !canMutateDocker}
                          onClick={() => handleToggleRunning(selectedApp)}
                        >
                          <Square className="w-3.5 h-3.5" strokeWidth={1.6} />
                          <span>Hentikan</span>
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        className="appstore-pill appstore-pill-primary"
                        disabled={selectedBusy || !canMutateDocker}
                        onClick={() => handleToggleRunning(selectedApp)}
                      >
                        <Play className="w-3.5 h-3.5" strokeWidth={1.7} />
                        <span>Nyalakan</span>
                      </button>
                    )}

                    <button
                      type="button"
                      className="appstore-pill appstore-pill-neutral"
                      disabled={selectedBusy || !canMutateDocker || !selectedArchCompat}
                      onClick={() => onUpdateAppJob(selectedApp.id)}
                    >
                      <RefreshCw
                        className={`w-3.5 h-3.5 ${selectedJobRunning ? 'animate-spin' : ''}`}
                        strokeWidth={1.6}
                      />
                      <span>Perbarui</span>
                    </button>
                  </>
                ) : (
                  <button
                    type="button"
                    className="appstore-pill appstore-pill-primary"
                    disabled={
                      selectedBusy ||
                      !canMutateDocker ||
                      !selectedArchCompat ||
                      (needsSecurityAck && !ackSecurityWarning)
                    }
                    onClick={() => handleInstall(selectedApp, false)}
                  >
                    <span>
                      {selectedBusy
                        ? 'Memasang…'
                        : preview
                          ? 'Pasang (Simulasi)'
                          : 'Pasang Sekarang'}
                    </span>
                  </button>
                )}
              </div>
            </div>

            {/* Live Install / Update Progress */}
            {selectedJob && (
              <AppInstallProgress event={selectedJob.event} lines={selectedJob.lines} />
            )}

            {/* Controlled Version, Candidate Update & Rollback Panel */}
            {selectedApp.installed && (
              <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-3 text-xs">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1 min-w-0">
                    <div className="font-medium text-[var(--text-primary)]">
                      Versi & Pembaruan Terkendali
                    </div>
                    <div className="font-mono text-[11px] text-[var(--text-secondary)] break-all">
                      Terpasang: {selectedApp.installedImage || selectedApp.image}
                    </div>
                    {selectedApp.updateAvailable && selectedApp.candidateImage && (
                      <div className="font-mono text-[11px] text-[var(--accent)] break-all">
                        Kandidat baru: {selectedApp.candidateImage}
                      </div>
                    )}
                    {selectedApp.rollbackAvailable && selectedApp.rollbackTargetImage && (
                      <div className="text-[11px] text-[var(--text-muted)] break-all">
                        Cadangan rollback: <span className="font-mono">{selectedApp.rollbackTargetImage}</span>
                        {selectedApp.rollbackCapturedAt ? ` · ${selectedApp.rollbackCapturedAt}` : ''}
                        {selectedApp.rollbackAppDataBytes ? ` · ${(selectedApp.rollbackAppDataBytes / 1024).toFixed(1)} KB` : ''}
                        {selectedApp.rollbackAppDataSha256 ? ` · SHA-256 ${selectedApp.rollbackAppDataSha256.slice(0, 10)}` : ''}
                      </div>
                    )}
                    {healthResult && healthResult.appId === selectedApp.id && (
                      <div
                        className={`text-[11px] font-medium ${
                          healthResult.healthy ? 'text-[var(--status-success)]' : 'text-[var(--status-danger)]'
                        }`}
                      >
                        Uji kesehatan ({healthResult.checkedAt}): {healthResult.message}
                      </div>
                    )}
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={checkingHealth}
                      onClick={async () => {
                        setCheckingHealth(true);
                        try {
                          const res = await api.checkAppHealth(selectedApp.id);
                          setHealthResult({
                            appId: selectedApp.id,
                            healthy: res.healthy,
                            message: res.message,
                            checkedAt: res.checkedAt,
                          });
                          onToast(res.healthy ? 'success' : 'error', res.message);
                        } catch (err) {
                          onToast('error', err instanceof Error ? err.message : 'Gagal cek kesehatan layanan.');
                        } finally {
                          setCheckingHealth(false);
                        }
                      }}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
                    >
                      <HeartPulse className="w-3.5 h-3.5" strokeWidth={1.6} />
                      <span>{checkingHealth ? 'Memeriksa...' : 'Cek Kesehatan'}</span>
                    </button>
                    {selectedApp.updateAvailable && (
                      <button
                        type="button"
                        disabled={selectedBusy || !canMutateDocker || !selectedArchCompat}
                        onClick={() => onUpdateAppJob(selectedApp.id)}
                        className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
                      >
                        <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.6} />
                        <span>Terapkan Pembaruan</span>
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={selectedBusy || !canMutateDocker || !selectedArchCompat}
                      onClick={() => {
                        setShowCustomCandidate((v) => !v);
                        setCustomCandidateImage(selectedApp.candidateImage || selectedApp.installedImage || selectedApp.image);
                      }}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
                    >
                      <span>Digest Kandidat</span>
                    </button>
                    {selectedApp.rollbackAvailable && onRollbackAppJob && (
                      <button
                        type="button"
                        disabled={selectedBusy || !canMutateDocker}
                        onClick={() => setRollbackTarget(selectedApp)}
                        className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
                      >
                        <RotateCcw className="w-3.5 h-3.5" strokeWidth={1.6} />
                        <span>Pulihkan Versi Sebelumnya</span>
                      </button>
                    )}
                  </div>
                </div>

                {showCustomCandidate && (
                  <div className="pt-2.5 border-t border-[var(--border-subtle)] flex flex-wrap items-center gap-2">
                    <input
                      value={customCandidateImage}
                      onChange={(e) => setCustomCandidateImage(e.target.value)}
                      placeholder="contoh: repo/app:tag@sha256:..."
                      className="kidea-input flex-1 min-w-[220px] px-2.5 py-1.5 text-xs font-mono"
                    />
                    <button
                      type="button"
                      disabled={selectedBusy || !customCandidateImage.trim()}
                      onClick={async () => {
                        const target = customCandidateImage.trim();
                        if (!target) return;
                        setShowCustomCandidate(false);
                        try {
                          await onUpdateAppJob(selectedApp.id, target);
                          onToast('info', `Memulai pembaruan terkendali ${selectedApp.name} dengan cadangan rollback otomatis.`);
                        } catch (err) {
                          onToast('error', err instanceof Error ? err.message : 'Gagal memulai pembaruan kandidat.');
                        }
                      }}
                      className="kidea-btn-primary px-3 py-1.5 text-xs disabled:opacity-45"
                    >
                      Terapkan dengan Auto-Rollback
                    </button>
                  </div>
                )}
              </div>
            )}

            {/* Honest Status / Compatibility Banners */}
            {(!online || preview || !dockerAvailable) && (
              <div className="appstore-notice" data-tone={preview ? 'info' : 'warning'}>
                <div className="flex items-start gap-2.5">
                  <Sparkles className="w-4 h-4 shrink-0 mt-0.5 text-[var(--accent)]" />
                  <div>
                    <div className="font-semibold text-[var(--text-primary)]">
                      {!online
                        ? 'Koneksi ke server KideaOS terputus'
                        : preview
                          ? 'Mode Simulasi aktif'
                          : 'Docker Engine belum tersedia di server'}
                    </div>
                    <p className="m-0 mt-0.5 text-xs text-[var(--text-secondary)]">
                      {!online
                        ? 'Menunggu koneksi kembali sebelum dapat menjalankan pemasangan atau kontrol kontainer.'
                        : preview
                          ? 'Aplikasi contoh ditampilkan untuk pratinjau antarmuka. Pemasangan kontainer nyata hanya berjalan pada server Linux dengan Docker.'
                          : 'Aktifkan atau instal Docker Engine di server Linux untuk memasang aplikasi dari Kidea App Store.'}
                    </p>
                  </div>
                </div>
              </div>
            )}

            {!selectedArchCompat && (
              <div className="appstore-notice" data-tone="warning">
                <div className="flex items-start gap-2.5">
                  <AlertTriangle
                    className="w-4 h-4 shrink-0 mt-0.5 text-[var(--status-warning)]"
                    strokeWidth={1.7}
                  />
                  <div>
                    <div className="font-semibold text-[var(--text-primary)]">
                      Arsitektur CPU tidak cocok ({resolvedHostArch})
                    </div>
                    <p className="m-0 mt-0.5 text-xs text-[var(--text-secondary)]">
                      Aplikasi ini mendukung arsitektur {normalizeArchLabel(selectedApp.architectures)}
                      , sedangkan server Anda menggunakan {resolvedHostArch}. Pemasangan dinonaktifkan
                      agar kontainer tidak gagal saat start.
                    </p>
                  </div>
                </div>
              </div>
            )}

            {needsSecurityAck && selectedApp.review && (
              <div className="appstore-notice" data-tone="warning">
                <div className="space-y-2">
                  <div className="flex items-start gap-2">
                    <ShieldAlert
                      className="w-4 h-4 shrink-0 mt-0.5 text-[var(--status-warning)]"
                      strokeWidth={1.7}
                    />
                    <div className="text-xs">
                      <span className="font-semibold text-[var(--text-primary)]">
                        Catatan pemindaian image:
                      </span>{' '}
                      terdeteksi {selectedApp.review.critical} temuan kritis dan{' '}
                      {selectedApp.review.high} temuan tinggi pada pemindaian{' '}
                      {selectedApp.review.scannedAt}. Pastikan hanya mengekspos layanan di jaringan
                      lokal atau balik proxy tepercaya.
                    </div>
                  </div>
                  <label className="inline-flex items-center gap-2 text-xs text-[var(--text-primary)] cursor-pointer">
                    <input
                      type="checkbox"
                      checked={ackSecurityWarning}
                      onChange={(e) => setAckSecurityWarning(e.target.checked)}
                      className="rounded border-[var(--border-default)]"
                    />
                    <span>Saya memahami risiko ini dan tetap ingin memasang</span>
                  </label>
                </div>
              </div>
            )}

            {/* Apple App Store–style Metadata Strip */}
            <div className="appstore-meta-strip" role="list" aria-label="Informasi ringkas aplikasi">
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Kategori</span>
                <span className="appstore-meta-value">{selectedApp.category}</span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Port & Akses</span>
                <span className="appstore-meta-value font-mono tabular-nums">
                  {selectedApp.port > 0
                    ? `:${selectedApp.port} (${(selectedApp.scheme || 'http').toUpperCase()})`
                    : 'Host / Internal'}
                </span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Estimasi RAM</span>
                <span className="appstore-meta-value tabular-nums">
                  {selectedApp.ramEstimateMB > 0 ? `~${selectedApp.ramEstimateMB} MB` : 'Ringan'}
                </span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Arsitektur</span>
                <span className="appstore-meta-value">
                  {normalizeArchLabel(selectedApp.architectures)}
                </span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Asal templat</span>
                <span className="appstore-meta-value inline-flex items-center gap-1">
                  <ShieldCheck className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" />
                  <span>
                    {selectedApp.templateOrigin === 'custom' || selectedApp.custom
                      ? 'Compose kustom'
                      : selectedApp.templateOrigin === 'builtin'
                        ? 'Bawaan Kidea'
                        : 'Kurasi Kidea'}
                  </span>
                </span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Kesiapan layanan</span>
                <span className="appstore-meta-value">
                  {selectedApp.serviceReadiness === 'verified-smoke'
                    ? 'Uji respons lulus'
                    : 'Belum diuji otomatis'}
                </span>
              </div>
              <div className="appstore-meta-cell" role="listitem">
                <span className="appstore-meta-label">Alur pengguna</span>
                <span className="appstore-meta-value">
                  {selectedApp.userFlowStatus === 'verified'
                    ? 'Teruji penuh'
                    : 'Menunggu uji alur penuh'}
                </span>
              </div>
            </div>

            {/* Segmented Tab Bar inside Detail */}
            <div className="appstore-tabs" role="tablist" aria-label="Detail aplikasi">
              <button
                type="button"
                role="tab"
                className="appstore-tab"
                aria-selected={detailTab === 'overview'}
                onClick={() => setDetailTab('overview')}
              >
                Pratinjau & Deskripsi
              </button>
              <button
                type="button"
                role="tab"
                className="appstore-tab"
                aria-selected={detailTab === 'info'}
                onClick={() => setDetailTab('info')}
              >
                Informasi & Penyimpanan
              </button>
              <button
                type="button"
                role="tab"
                className="appstore-tab"
                aria-selected={detailTab === 'customize'}
                onClick={() => setDetailTab('customize')}
              >
                Kustomisasi Port & Env
              </button>
            </div>

            {detailTab === 'overview' && (
              <div className="space-y-5">
                {/* Preview / Screenshots Section */}
                <section className="space-y-3">
                  <h3 className="text-sm font-semibold text-[var(--text-primary)] m-0">
                    Pratinjau
                  </h3>
                  {screenshots.length > 0 ? (
                    <div className="space-y-2.5">
                      <div className="appstore-shot-frame">
                        <img
                          src={screenshots[Math.min(activeShotIdx, screenshots.length - 1)]}
                          alt={`Pratinjau ${selectedApp.name}`}
                          className="w-full max-h-[320px] object-contain mx-auto"
                        />
                      </div>
                      {screenshots.length > 1 && (
                        <div className="flex items-center gap-2 overflow-x-auto pb-1">
                          {screenshots.map((shot, idx) => (
                            <button
                              key={shot}
                              type="button"
                              onClick={() => setActiveShotIdx(idx)}
                              className={`rounded-xl overflow-hidden border shrink-0 transition-opacity ${
                                idx === activeShotIdx
                                  ? 'border-[var(--accent)] opacity-100'
                                  : 'border-[var(--border-subtle)] opacity-70 hover:opacity-100'
                              }`}
                            >
                              <img
                                src={shot}
                                alt=""
                                className="w-24 h-14 object-cover"
                                loading="lazy"
                              />
                            </button>
                          ))}
                        </div>
                      )}
                    </div>
                  ) : (
                    <div className="appstore-card-subtle grid grid-cols-1 sm:grid-cols-2 gap-4">
                      <div>
                        <div className="text-xs font-semibold text-[var(--text-primary)]">
                          Akses Layanan
                        </div>
                        <div className="mt-1 font-mono text-xs text-[var(--text-secondary)] break-all">
                          {buildAppLaunchUrl(selectedApp)}
                        </div>
                      </div>
                      <div>
                        <div className="text-xs font-semibold text-[var(--text-primary)]">
                          Folder Data Persisten
                        </div>
                        <div className="mt-1 font-mono text-xs text-[var(--text-secondary)] break-all">
                          {preflight?.appDataPath ||
                            selectedApp.appDataPath ||
                            `${resolvedAppDataDir}/${selectedApp.id}`}
                        </div>
                      </div>
                    </div>
                  )}
                </section>

                {/* Description */}
                <section className="space-y-2 max-w-[68ch]">
                  <h3 className="text-sm font-semibold text-[var(--text-primary)] m-0">
                    Tentang {selectedApp.name}
                  </h3>
                  <p className="text-sm leading-relaxed text-[var(--text-secondary)] m-0">
                    {selectedApp.description || selectedApp.tagline}
                  </p>
                </section>

                {(selectedApp.tipsBeforeInstall || selectedApp.beginnerTip) && (
                  <section className="appstore-card-subtle max-w-[68ch] space-y-1.5">
                    <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
                      <CheckCircle2 className="w-3.5 h-3.5 text-[var(--accent)]" />
                      <span>Panduan Pemula & Tips</span>
                    </div>
                    {selectedApp.tipsBeforeInstall && (
                      <p className="text-xs leading-relaxed text-[var(--text-secondary)] m-0 whitespace-pre-line">
                        {selectedApp.tipsBeforeInstall}
                      </p>
                    )}
                    {selectedApp.beginnerTip && (
                      <p className="text-xs leading-relaxed text-[var(--text-secondary)] m-0">
                        {selectedApp.beginnerTip}
                      </p>
                    )}
                  </section>
                )}
              </div>
            )}

            {detailTab === 'info' && (
              <div className="space-y-4">
                <div className="appstore-card-subtle space-y-3">
                  <h3 className="text-sm font-semibold text-[var(--text-primary)] m-0">
                    Spesifikasi Kontainer
                  </h3>
                  <dl className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs m-0">
                    <div>
                      <dt className="text-[var(--text-muted)]">Image Docker</dt>
                      <dd className="mt-0.5 font-mono text-[var(--text-primary)] break-all m-0">
                        {selectedApp.image}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--text-muted)]">Lokasi AppData</dt>
                      <dd className="mt-0.5 font-mono text-[var(--text-primary)] break-all m-0">
                        {preflight?.appDataPath ||
                          selectedApp.appDataPath ||
                          `${resolvedAppDataDir}/${selectedApp.id}`}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--text-muted)]">Pengembang</dt>
                      <dd className="mt-0.5 text-[var(--text-primary)] m-0">
                        {selectedApp.developer || selectedApp.author || 'Kidea Official'}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--text-muted)]">Diperbarui</dt>
                      <dd className="mt-0.5 text-[var(--text-primary)] m-0">
                        {selectedApp.updatedAt
                          ? new Date(selectedApp.updatedAt).toLocaleDateString('id-ID')
                          : 'Katalog resmi'}
                      </dd>
                    </div>
                  </dl>
                </div>

                {(preflight?.volumes?.length || selectedApp.volumeMappings?.length) ? (
                  <div className="appstore-card-subtle space-y-2.5">
                    <h3 className="text-sm font-semibold text-[var(--text-primary)] m-0">
                      Pemetaan Volume
                    </h3>
                    <div className="space-y-1.5 text-xs font-mono">
                      {(preflight?.volumes ?? selectedApp.volumeMappings ?? []).map((v) => (
                        <div
                          key={`${v.containerPath}-${v.hostPath}`}
                          className="flex flex-wrap items-center justify-between gap-2 py-1 border-b border-[var(--border-subtle)] last:border-b-0"
                        >
                          <span className="text-[var(--text-primary)] break-all">{v.hostPath}</span>
                          <span className="text-[var(--text-muted)] break-all">
                            {'->'} {v.containerPath} ({v.mode || 'rw'})
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                ) : null}
              </div>
            )}

            {detailTab === 'customize' && (
              <div className="space-y-4">
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <div>
                    <h3 className="text-sm font-semibold text-[var(--text-primary)] m-0 flex items-center gap-1.5">
                      <Sliders className="w-4 h-4 text-[var(--accent)]" />
                      <span>Kustomisasi Sebelum Pasang</span>
                    </h3>
                    <p className="text-xs text-[var(--text-muted)] m-0 mt-0.5">
                      Sesuaikan port host, jalur penyimpanan data, dan variabel lingkungan bila diperlukan.
                    </p>
                  </div>
                  {preflightLoading && (
                    <span className="text-xs text-[var(--text-muted)]">Memeriksa port…</span>
                  )}
                </div>

                {preflightError && (
                  <div className="appstore-notice" data-tone="warning">
                    <span className="text-xs">{preflightError}</span>
                  </div>
                )}

                {preflight && preflight.conflicts.length > 0 && (
                  <div className="appstore-notice" data-tone="warning">
                    <div className="text-xs space-y-1">
                      <div className="font-semibold text-[var(--text-primary)]">
                        Konflik port terdeteksi — saran penyesuaian otomatis siap diterapkan
                      </div>
                      {preflight.conflicts.map((c) => (
                        <div key={`${c.port}-${c.protocol}`}>
                          Port <span className="font-mono">{c.port}/{c.protocol}</span> dipakai oleh{' '}
                          <span className="font-medium">{c.conflictWith}</span> — disarankan{' '}
                          <span className="font-mono font-semibold">{c.suggestedPort}</span>.
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                <label className="flex items-center gap-2 text-xs text-[var(--text-primary)] cursor-pointer">
                  <input
                    type="checkbox"
                    checked={autoResolvePorts}
                    onChange={(e) => setAutoResolvePorts(e.target.checked)}
                    className="rounded border-[var(--border-default)]"
                  />
                  <span>Alihkan port otomatis jika bentrok dengan layanan lain</span>
                </label>

                {portDrafts.length > 0 && (
                  <div className="appstore-card-subtle space-y-2.5">
                    <div className="text-xs font-semibold text-[var(--text-primary)]">Port Host</div>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                      {portDrafts.map((p, idx) => (
                        <label
                          key={`${p.containerPort}-${idx}`}
                          className="flex items-center justify-between gap-2 text-xs"
                        >
                          <span className="font-mono text-[var(--text-secondary)]">
                            Kontainer {p.containerPort}/{p.protocol || 'tcp'}
                          </span>
                          <input
                            type="number"
                            min={1}
                            max={65535}
                            value={p.hostPort}
                            onChange={(e) => {
                              const nextVal = Number(e.target.value) || p.hostPort;
                              setPortDrafts((prev) =>
                                prev.map((item, i) =>
                                  i === idx ? { ...item, hostPort: nextVal } : item
                                )
                              );
                            }}
                            className="w-24 px-2.5 py-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-elevated)] font-mono text-xs text-[var(--text-primary)]"
                          />
                        </label>
                      ))}
                    </div>
                  </div>
                )}

                {volDrafts.length > 0 && (
                  <div className="appstore-card-subtle space-y-2.5">
                    <div className="text-xs font-semibold text-[var(--text-primary)]">
                      Volume Penyimpanan
                    </div>
                    <div className="space-y-2">
                      {volDrafts.map((v, idx) => (
                        <div key={`${v.containerPath}-${idx}`} className="space-y-1">
                          <div className="text-[11px] font-mono text-[var(--text-muted)]">
                            Tujuan di kontainer: {v.containerPath} ({v.mode || 'rw'})
                          </div>
                          <input
                            type="text"
                            value={v.hostPath}
                            onChange={(e) => {
                              const nextPath = e.target.value;
                              setVolDrafts((prev) =>
                                prev.map((item, i) =>
                                  i === idx ? { ...item, hostPath: nextPath } : item
                                )
                              );
                            }}
                            className="w-full px-3 py-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-elevated)] font-mono text-xs text-[var(--text-primary)]"
                          />
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {Object.keys(envDrafts).length > 0 && (
                  <div className="appstore-card-subtle space-y-2.5">
                    <div className="text-xs font-semibold text-[var(--text-primary)]">
                      Variabel Lingkungan
                    </div>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                      {Object.entries(envDrafts).map(([key, val]) => (
                        <label key={key} className="space-y-1 text-xs">
                          <span className="block font-mono text-[11px] text-[var(--text-muted)]">
                            {key}
                          </span>
                          <input
                            type="text"
                            value={val}
                            onChange={(e) =>
                              setEnvDrafts((prev) => ({ ...prev, [key]: e.target.value }))
                            }
                            className="w-full px-2.5 py-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-elevated)] font-mono text-xs text-[var(--text-primary)]"
                          />
                        </label>
                      ))}
                    </div>
                  </div>
                )}

                <div className="flex items-center justify-end gap-2 pt-1">
                  <button
                    type="button"
                    className="appstore-pill appstore-pill-primary"
                    disabled={
                      selectedBusy ||
                      !canMutateDocker ||
                      !selectedArchCompat ||
                      selectedApp.installed ||
                      (needsSecurityAck && !ackSecurityWarning)
                    }
                    onClick={() => handleInstall(selectedApp, true)}
                  >
                    <span>
                      {selectedApp.installed
                        ? 'Sudah Terpasang'
                        : preview
                          ? 'Simulasi — Pasang Nonaktif'
                          : 'Terapkan Pengaturan & Pasang'}
                    </span>
                  </button>
                </div>
              </div>
            )}
            </div>
          </div>
        </div>
      ) : (
        <div className="appstore-canvas">
          <div className="appstore-canvas-inner">
          <div className="appstore-head">
            <div>
              <h2 className="appstore-title">{activeCategoryTitle}</h2>
              <p className="appstore-subtitle">
                {activeCategory === '__installed__'
                  ? `${installedApps.length} aplikasi terpasang di server ini.`
                  : `${catalogApps.length} aplikasi dalam katalog untuk arsitektur server ${resolvedHostArch}.`}
              </p>
            </div>
            {storeStatus?.lastError && (
              <span className="appstore-sim-tag" title={storeStatus.lastError}>
                Cache offline aktif
              </span>
            )}
          </div>

          {!setupCompleted && compact && (
            <div className="appstore-notice" data-tone="info">
              <span>
                Pastikan folder bersama pertama Anda sudah siap sebelum memasang aplikasi besar.
              </span>
              <button
                type="button"
                className="appstore-pill appstore-pill-tint"
                onClick={() => onNavigate('setup')}
              >
                Lanjutkan Panduan
              </button>
            </div>
          )}

          {(preview || !dockerAvailable || catalogError) && (
            <div className="appstore-notice" data-tone={preview ? 'info' : 'warning'}>
              <span>
                {catalogError
                  ? 'Gagal menyinkronkan katalog jarak jauh; menampilkan daftar bawaan yang tersedia.'
                  : preview
                    ? 'Mode Simulasi aktif — katalog dan halaman detail aplikasi berfungsi untuk pratinjau, sementara pemasangan nyata memerlukan server Linux dengan Docker.'
                    : 'Docker Engine belum aktif di server ini. Periksa instalasi Docker di pengaturan server sebelum memasang kontainer.'}
              </span>
            </div>
          )}

          {/* Single Minimalist Featured Banner on Temukan when not searching */}
          {activeCategory === '__discover__' && !search.trim() && featuredApp && (
            <div
              className="appstore-hero"
              role="button"
              tabIndex={0}
              onClick={() => setSelectedAppId(featuredApp.id)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  setSelectedAppId(featuredApp.id);
                }
              }}
            >
              <div className="appstore-hero-media">
                <AppBrandIcon
                  appId={featuredApp.id}
                  iconUrl={featuredApp.iconUrl}
                  size="xl"
                />
                <div className="min-w-0">
                  <div className="appstore-hero-eyebrow">
                    <span>Unggulan Kidea</span>
                    <span>·</span>
                    <span>{featuredApp.category}</span>
                    {preview && <span className="appstore-sim-tag">Simulasi</span>}
                  </div>
                  <h3 className="appstore-hero-title">{featuredApp.name}</h3>
                  <p className="appstore-hero-desc">
                    {featuredApp.description || featuredApp.tagline}
                  </p>
                  <div className="appstore-hero-meta">
                    {featuredApp.ramEstimateMB > 0 && (
                      <span className="tabular-nums">~{featuredApp.ramEstimateMB} MB RAM</span>
                    )}
                    {featuredApp.port > 0 && (
                      <>
                        {featuredApp.ramEstimateMB > 0 && <span>·</span>}
                        <span className="font-mono tabular-nums">Port :{featuredApp.port}</span>
                      </>
                    )}
                  </div>
                </div>
              </div>

              <div className="appstore-hero-actions">{renderPrimaryRowAction(featuredApp)}</div>
            </div>
          )}

          {/* Proportional Glass App Grid */}
          <section className="space-y-3.5">
            <div className="appstore-section-head">
              <h3 className="appstore-section-title">
                {search.trim()
                  ? `Hasil pencarian "${search.trim()}" (${filteredApps.length})`
                  : activeCategory === '__installed__'
                    ? `Terpasang di server (${filteredApps.length})`
                    : `Daftar Aplikasi (${filteredApps.length})`}
              </h3>
            </div>

            {filteredApps.length === 0 ? (
              <div className="appstore-card-subtle text-center py-8 space-y-2">
                <p className="text-sm font-medium text-[var(--text-primary)] m-0">
                  {activeCategory === '__installed__'
                    ? 'Belum ada aplikasi yang terpasang.'
                    : 'Tidak ada aplikasi yang cocok dengan pencarian Anda.'}
                </p>
                <p className="text-xs text-[var(--text-muted)] m-0">
                  {activeCategory === '__installed__'
                    ? 'Buka tab Temukan untuk memilih dan memasang aplikasi pertama.'
                    : 'Coba kata kunci lain atau pilih kategori Temukan.'}
                </p>
              </div>
            ) : (
              <div className="appstore-grid">
                {filteredApps.map((app) => {
                  const statusColor =
                    app.status === 'running'
                      ? 'var(--status-success)'
                      : app.status === 'error'
                        ? 'var(--status-danger)'
                        : 'var(--text-muted)';

                  return (
                    <div
                      key={app.id}
                      role="button"
                      tabIndex={0}
                      className="appstore-card"
                      onClick={() => setSelectedAppId(app.id)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' || e.key === ' ') {
                          e.preventDefault();
                          setSelectedAppId(app.id);
                        }
                      }}
                    >
                      <div className="appstore-card-top">
                        <AppBrandIcon appId={app.id} iconUrl={app.iconUrl} size="lg" />
                        <div className="appstore-card-body">
                          <div className="appstore-card-title-row">
                            <span className="appstore-card-name">{app.name}</span>
                            {app.coreTier && (
                              <span className="px-1.5 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[10px] font-medium shrink-0">
                                Inti
                              </span>
                            )}
                            {app.installed && app.updateAvailable && (
                              <span className="px-1.5 py-0.5 rounded bg-[var(--status-warning-bg)] text-[var(--status-warning)] text-[10px] font-medium shrink-0">
                                Update
                              </span>
                            )}
                            {app.installed && (
                              <span
                                className="appstore-status-dot"
                                style={{ background: statusColor }}
                                title={app.status === 'running' ? 'Berjalan' : 'Berhenti'}
                              />
                            )}
                          </div>
                          <p className="appstore-card-tagline">{app.tagline}</p>
                          {app.archCompatible === false && (
                            <p className="appstore-card-tagline">Tidak kompatibel dengan {resolvedHostArch}</p>
                          )}
                        </div>
                      </div>

                      <div className="appstore-card-foot">
                        <div className="appstore-card-meta">
                          <span className="truncate">{app.category}</span>
                          {app.ramEstimateMB > 0 && (
                            <>
                              <span>·</span>
                              <span className="tabular-nums">~{app.ramEstimateMB} MB</span>
                            </>
                          )}
                          {preview && <span className="appstore-sim-tag">Simulasi</span>}
                        </div>

                        {renderPrimaryRowAction(app)}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
          </div>
        </div>
      )}

      {/* Lazy-loaded Custom Compose App Modal */}
      {customOpen && (
        <Suspense fallback={null}>
          <CustomAppModal
            open={customOpen}
            appDataDir={resolvedAppDataDir}
            dockerAvailable={dockerAvailable}
            onClose={() => setCustomOpen(false)}
            activeJob={lastCustomAppId ? activeJobs[lastCustomAppId] ?? null : null}
            onDeployed={(jobId, app) => {
              setLastCustomAppId(app.id);
              onTrackJob(jobId, app.id);
              setCustomOpen(false);
              setSelectedAppId(app.id);
              onToast('info', `Menyiapkan ${app.name}...`);
            }}
          />
        </Suspense>
      )}

      {/* Lazy-loaded Safe-by-default Uninstall Confirmation Dialog */}
      {uninstallTarget && (
        <Suspense fallback={null}>
          <AppUninstallDialog
            app={uninstallTarget}
            busy={Boolean(uninstallTarget && busyAppId === uninstallTarget.id)}
            onCancel={() => setUninstallTarget(null)}
            onConfirm={handleConfirmUninstall}
          />
        </Suspense>
      )}

      {rollbackTarget && onRollbackAppJob && (
        <Suspense fallback={null}>
          <ConfirmDialog
            open={Boolean(rollbackTarget)}
            title={`Pulihkan ${rollbackTarget.name} ke versi sebelumnya?`}
            description={`Image akan dikembalikan ke ${rollbackTarget.rollbackTargetImage || 'versi sebelumnya'} beserta cadangan data AppData yang diambil pada ${rollbackTarget.rollbackCapturedAt || 'sebelum pembaruan'}.`}
            confirmLabel="Pulihkan Sekarang"
            cancelLabel="Batal"
            onCancel={() => setRollbackTarget(null)}
            onConfirm={async () => {
              const target = rollbackTarget;
              setRollbackTarget(null);
              try {
                await onRollbackAppJob(target.id);
                onToast('info', `Memulai rollback ${target.name}...`);
              } catch (err) {
                onToast('error', err instanceof Error ? err.message : 'Gagal memulai rollback.');
              }
            }}
          />
        </Suspense>
      )}
    </div>
  );
};

export const ApplicationsView = memo(ApplicationsViewImpl);
