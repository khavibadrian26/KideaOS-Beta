// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import {
  AlertTriangle,
  Compass,
  Download,
  ExternalLink,
  Info,
  LayoutGrid,
  List,
  Plus,
  RefreshCw,
  Search,
  Trash2,
} from 'lucide-react';
import { buildAppLaunchUrl } from '../api';
import type {
  AppItem,
  AppJobEvent,
  InstallRequest,
  NavPage,
  StoreStatus,
  SystemMetrics,
} from '../types';
import { AppBrandIcon } from './ui/AppBrandIcon';
import { AppDetailDrawer } from './ui/AppDetailDrawer';
import { AppInstallProgress } from './ui/AppInstallProgress';
import { AppUninstallDialog } from './ui/AppUninstallDialog';
import { CustomAppModal } from './ui/CustomAppModal';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { EmptyState } from './ui/StateViews';

interface ApplicationsViewProps {
  apps: AppItem[];
  metrics: SystemMetrics;
  storeStatus: StoreStatus | null;
  hostArch: string;
  appDataDir: string;
  dockerAvailable: boolean;
  compact: boolean;
  activeJobs: Record<string, { event: AppJobEvent | null; lines: string[] }>;
  onStartInstallJob: (req: InstallRequest) => Promise<void>;
  onUpdateAppJob: (id: string) => Promise<void>;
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

export const ApplicationsView: React.FC<ApplicationsViewProps> = ({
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
  const [viewMode, setViewMode] = useState<'grid' | 'table'>('grid');
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState('Semua');
  const [selectedAppId, setSelectedAppId] = useState<string | null>(null);
  const [uninstallTarget, setUninstallTarget] = useState<AppItem | null>(null);
  const [customModalOpen, setCustomModalOpen] = useState(false);
  const [customJobAppId, setCustomJobAppId] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [featuredIdx, setFeaturedIdx] = useState(0);

  const selectedApp = useMemo(
    () => apps.find((a) => a.id === selectedAppId) ?? null,
    [apps, selectedAppId]
  );

  const featuredApps = useMemo(() => apps.filter((a) => a.featured), [apps]);
  const activeFeatured = featuredApps[featuredIdx % Math.max(1, featuredApps.length)] ?? null;

  const categories = useMemo(() => {
    const base = storeStatus?.categories?.length
      ? storeStatus.categories
      : Array.from(new Set(apps.map((a) => a.category).filter(Boolean)));
    const allCats = Array.from(new Set([...base, ...apps.map((a) => a.category).filter(Boolean)]));
    return ['Semua', 'Terpasang', ...allCats];
  }, [apps, storeStatus?.categories]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return apps.filter((app) => {
      const matchQ =
        !q ||
        app.name.toLowerCase().includes(q) ||
        app.tagline.toLowerCase().includes(q) ||
        app.description.toLowerCase().includes(q) ||
        app.image.toLowerCase().includes(q);
      if (!matchQ) return false;
      if (category === 'Semua') return true;
      if (category === 'Terpasang') return app.installed;
      return app.category === category;
    });
  }, [apps, query, category]);

  const runningJobs = useMemo(
    () =>
      Object.entries(activeJobs).filter(
        ([, st]) => st.event && st.event.status === 'running'
      ),
    [activeJobs]
  );

  const effectiveArch = hostArch || storeStatus?.hostArch || metrics.arch;

  const handleSync = async () => {
    setSyncing(true);
    try {
      await onSyncStore();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal menyinkronkan Kidea App Store.');
    } finally {
      setSyncing(false);
    }
  };

  const quickInstall = async (app: AppItem) => {
    if (app.archCompatible === false || app.review?.critical || app.review?.high || app.review?.targets === 0) {
      setSelectedAppId(app.id);
      return;
    }
    try {
      await onStartInstallJob({ id: app.id, autoResolvePorts: true });
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal memulai instalasi.');
    }
  };

  const columns = useMemo<ColumnDef<AppItem>[]>(
    () => [
      {
        id: 'name',
        header: 'Aplikasi',
        accessor: (a) => a.name,
        render: (a) => (
          <button
            type="button"
            onClick={() => setSelectedAppId(a.id)}
            className="flex items-center gap-2.5 text-left hover:opacity-85"
          >
            <AppBrandIcon appId={a.id} iconUrl={a.iconUrl} size="sm" />
            <div className="min-w-0">
              <div className="font-medium text-[var(--text-primary)] truncate">{a.name}</div>
              <div className="kidea-caption truncate">{a.tagline}</div>
            </div>
          </button>
        ),
      },
      {
        id: 'category',
        header: 'Kategori',
        accessor: (a) => a.category,
        render: (a) => <span className="text-[var(--text-secondary)]">{a.category}</span>,
      },
      {
        id: 'port',
        header: 'Port',
        accessor: (a) => a.port,
        render: (a) => (
          <span className="font-mono tabular-nums text-[var(--text-primary)]">
            {a.port > 0 ? `:${a.port}` : '-'}
          </span>
        ),
      },
      {
        id: 'ram',
        header: 'Est. RAM',
        accessor: (a) => a.ramEstimateMB,
        render: (a) => (
          <span className="font-mono tabular-nums text-[var(--text-secondary)]">
            {a.ramEstimateMB} MB
          </span>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        accessor: (a) => (a.installed ? a.status : 'tersedia'),
        render: (a) => (
          <div className="flex items-center gap-1.5">
            <span
              className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                a.installed
                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {a.installed ? (dockerAvailable ? a.status : `${a.status} · Simulasi`) : 'tersedia'}
            </span>
            {a.archCompatible === false && (
              <span className="px-1.5 py-0.5 rounded bg-[var(--status-warning-bg)] text-[var(--status-warning)] text-[11px]">
                CPU tidak cocok
              </span>
            )}
          </div>
        ),
      },
      {
        id: 'actions',
        header: 'Aksi',
        sortable: false,
        align: 'right',
        accessor: (a) => a.id,
        render: (a) => {
          const busy = busyAppId === a.id || activeJobs[a.id]?.event?.status === 'running';
          return (
            <div className="flex items-center justify-end gap-1.5">
              <button
                type="button"
                onClick={() => setSelectedAppId(a.id)}
                className="kidea-btn-secondary px-2 py-1 text-[11px]"
              >
                Detail
              </button>
              {!a.installed ? (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => quickInstall(a)}
                  className="kidea-btn-primary px-2.5 py-1 text-[11px] font-medium"
                >
                  {busy ? 'Memproses' : 'Pasang'}
                </button>
              ) : (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setUninstallTarget(a)}
                  className="p-1.5 rounded hover:bg-[var(--status-danger-bg)] text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
                  title="Uninstall"
                  aria-label={`Uninstall ${a.name}`}
                >
                  <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                </button>
              )}
            </div>
          );
        },
      },
    ],
    [activeJobs, busyAppId, dockerAvailable]
  );

  const featuredImage = activeFeatured?.thumbnailUrl || activeFeatured?.screenshots?.[0] || '';

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Kidea App Store</h1>
          <p className="text-xs text-[var(--text-secondary)] font-mono tabular-nums">
            {storeStatus?.name || 'Kidea Official Store'} · {apps.length} aplikasi · CPU {effectiveArch}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={syncing}
            onClick={handleSync}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[40px] md:min-h-0 md:h-8 text-xs disabled:opacity-50"
            title="Sinkronkan katalog Kidea Official Store"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${syncing ? 'animate-spin' : ''}`} strokeWidth={1.5} />
            <span>{syncing ? 'Menyinkronkan…' : 'Sinkronkan'}</span>
          </button>

          <button
            type="button"
            onClick={() => {
              setCustomJobAppId(null);
              setCustomModalOpen(true);
            }}
            className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[40px] md:min-h-0 md:h-8 text-xs"
          >
            <Plus className="w-3.5 h-3.5" strokeWidth={1.5} />
            <span>Aplikasi Kustom</span>
          </button>

          <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg">
            <button
              type="button"
              onClick={() => setViewMode('grid')}
              className={`p-1.5 rounded-md ${
                viewMode === 'grid'
                  ? 'kidea-tab-active'
                  : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
              }`}
              title="Tampilan grid"
              aria-label="Tampilan grid"
            >
              <LayoutGrid className="w-4 h-4" strokeWidth={1.5} />
            </button>
            <button
              type="button"
              onClick={() => setViewMode('table')}
              className={`p-1.5 rounded-md ${
                viewMode === 'table'
                  ? 'kidea-tab-active'
                  : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
              }`}
              title="Tampilan tabel"
              aria-label="Tampilan tabel"
            >
              <List className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </div>
      </div>

      {/* Onboarding hint banner */}
      {!setupCompleted && (
        <div className="kidea-panel border border-[var(--accent)]/35 bg-[var(--accent-subtle)] p-3.5 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div>
            <span className="font-medium text-[var(--text-primary)]">
              Prioritaskan Folder Berbagi & Pemulihan File Pertama —{' '}
            </span>
            <span className="text-[var(--text-secondary)]">
              Selesaikan uji buka folder & pemulihan file agar penyimpanan dasar siap sebelum memasang banyak layanan.
            </span>
          </div>
          <button
            type="button"
            onClick={() => onNavigate('setup')}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs shrink-0"
          >
            <Compass className="w-3.5 h-3.5" strokeWidth={1.5} />
            <span>Buka Panduan Setup</span>
          </button>
        </div>
      )}

      {/* Preview Runtime notice */}
      {!dockerAvailable && (
        <div
          role="status"
          className="kidea-panel border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 flex items-start gap-2.5 text-xs"
        >
          <Info className="w-4 h-4 text-[var(--text-muted)] shrink-0 mt-0.5" strokeWidth={1.5} />
          <div>
            <span className="font-medium text-[var(--text-primary)]">
              Preview Runtime aktif tanpa Docker Engine di host {metrics.hostname}.{' '}
            </span>
            <span className="text-[var(--text-secondary)]">
              Aplikasi terpasang diberi penanda Simulasi. Pemindaian port host dan pratinjau progres berjalan lokal, sementara kontainer Docker nyata aktif saat dijalankan di host Linux.
            </span>
          </div>
        </div>
      )}

      {/* Active SSE Job Progress Strip */}
      {runningJobs.length > 0 && (
        <div className="space-y-2">
          {runningJobs.map(([appId, st]) => (
            <div key={appId} onClick={() => setSelectedAppId(appId)} className="cursor-pointer">
              <AppInstallProgress event={st.event} lines={st.lines} compact />
            </div>
          ))}
        </div>
      )}

      {viewMode === 'table' ? (
        <DataTable
          data={apps}
          columns={columns}
          rowKey={(a) => a.id}
          compact={compact}
          searchPlaceholder="Cari aplikasi di Kidea App Store"
        />
      ) : (
        <>
          {/* Calm Featured Spotlight */}
          {!query.trim() && category === 'Semua' && activeFeatured && (
            <section
              aria-label="Aplikasi Unggulan"
              className="kidea-panel p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-5"
            >
              <div className="space-y-3 min-w-0 flex-1">
                <div className="flex items-center gap-2 text-xs text-[var(--text-muted)]">
                  <span>Unggulan Kidea Official Store</span>
                  {featuredApps.length > 1 && (
                    <div className="flex items-center gap-1 ml-1">
                      {featuredApps.map((fa, idx) => (
                        <button
                          key={fa.id}
                          type="button"
                          onClick={() => setFeaturedIdx(idx)}
                          className={`px-2 py-0.5 rounded text-[11px] transition-colors ${
                            fa.id === activeFeatured.id
                              ? 'kidea-tab-active'
                              : 'hover:bg-[var(--bg-hover)] text-[var(--text-muted)]'
                          }`}
                        >
                          {fa.name}
                        </button>
                      ))}
                    </div>
                  )}
                </div>

                <div className="flex items-start gap-3.5">
                  <AppBrandIcon appId={activeFeatured.id} iconUrl={activeFeatured.iconUrl} size="lg" />
                  <div className="min-w-0 space-y-1">
                    <h2 className="text-lg font-medium text-[var(--text-primary)] truncate">
                      {activeFeatured.name}
                    </h2>
                    <p className="text-xs text-[var(--text-secondary)] max-w-2xl leading-relaxed">
                      {activeFeatured.tagline || activeFeatured.description}
                    </p>
                    <div className="kidea-caption font-mono tabular-nums pt-0.5">
                      {activeFeatured.category}
                      {activeFeatured.port > 0 ? ` · :${activeFeatured.port}` : ''} · ~{activeFeatured.ramEstimateMB} MB RAM
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2 pt-1">
                  {activeFeatured.installed ? (
                    <button
                      type="button"
                      disabled={!dockerAvailable}
                      onClick={() =>
                        window.open(buildAppLaunchUrl(activeFeatured), '_blank', 'noopener,noreferrer')
                      }
                      className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs disabled:opacity-45 disabled:cursor-not-allowed"
                    >
                      <ExternalLink className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Buka Aplikasi</span>
                    </button>
                  ) : (
                    <button
                      type="button"
                      disabled={activeJobs[activeFeatured.id]?.event?.status === 'running'}
                      onClick={() => quickInstall(activeFeatured)}
                      className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs disabled:opacity-50"
                    >
                      <Download className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>
                        {activeJobs[activeFeatured.id]?.event?.status === 'running'
                          ? 'Memasang…'
                          : dockerAvailable
                          ? 'Pasang Sekali Klik'
                          : 'Pasang (Simulasi)'}
                      </span>
                    </button>
                  )}

                  <button
                    type="button"
                    onClick={() => setSelectedAppId(activeFeatured.id)}
                    className="kidea-btn-secondary px-3.5 py-1.5 text-xs"
                  >
                    Detail & Pengaturan
                  </button>
                </div>
              </div>

              {featuredImage && (
                <div className="w-full lg:w-72 aspect-video rounded-xl overflow-hidden border border-[var(--border-default)] bg-[var(--bg-inset)] shrink-0">
                  <img
                    src={featuredImage}
                    alt={activeFeatured.name}
                    className="w-full h-full object-cover"
                  />
                </div>
              )}
            </section>
          )}

          {/* Search & Category Filter */}
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-4">
            <div className="relative flex-1 max-w-sm">
              <Search
                className="w-4 h-4 text-[var(--text-muted)] absolute left-3 top-1/2 -translate-y-1/2"
                strokeWidth={1.5}
              />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Cari aplikasi"
                aria-label="Cari aplikasi"
                className="kidea-input w-full pl-9 pr-3 py-1.5 text-xs"
              />
            </div>
            <span className="kidea-caption tabular-nums">{filtered.length} dari {apps.length} aplikasi</span>
            </div>

            <div className="flex flex-wrap gap-2">
              {categories.map((cat) => (
                <button
                  type="button"
                  key={cat}
                  onClick={() => setCategory(cat)}
                  className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors border ${
                    category === cat
                      ? 'kidea-tab-active'
                      : 'bg-[var(--bg-surface)] border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
          </div>

          {/* App Cards Grid */}
          {filtered.length === 0 ? (
            <EmptyState
              icon={Search}
              title="Tidak ada aplikasi yang cocok"
              description="Ubah kata kunci pencarian atau pilih kategori lain."
            />
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
              {filtered.map((app) => {
                const jobEv = activeJobs[app.id]?.event;
                const isRunningJob = jobEv?.status === 'running';
                const busy = busyAppId === app.id || isRunningJob;
                const incompatibleArch = app.archCompatible === false;

                return (
                  <div
                    key={app.id}
                    className="kidea-panel p-4 flex flex-col justify-between gap-4 transition-colors hover:border-[var(--accent)]/40"
                  >
                    <button
                      type="button"
                      onClick={() => setSelectedAppId(app.id)}
                      className="text-left space-y-3 group"
                    >
                      <div className="flex items-start justify-between gap-3">
                        <div className="flex items-center gap-3 min-w-0">
                          <AppBrandIcon appId={app.id} iconUrl={app.iconUrl} size="md" />
                          <div className="min-w-0">
                            <h3 className="text-sm font-medium text-[var(--text-primary)] truncate group-hover:text-[var(--accent)] transition-colors">
                              {app.name}
                            </h3>
                            <div className="kidea-caption font-mono mt-0.5 tabular-nums truncate">
                              {app.category}
                              {app.image.includes('@sha256:') ? ' · ' + app.image.split('@')[0].split(':').pop() : ''}
                              {app.scheme === 'tcp' ? ' · TCP' : ''}
                            </div>
                          </div>
                        </div>

                        {/* Single quiet status indicator */}
                        <div className="shrink-0">
                          {incompatibleArch ? (
                            <span
                              title={`Membutuhkan arsitektur ${(app.architectures || []).join(', ')}`}
                              className="inline-flex items-center gap-1 text-[11px] font-medium px-2 py-0.5 rounded bg-[var(--status-warning-bg)] text-[var(--status-warning)]"
                            >
                              <AlertTriangle className="w-3 h-3" strokeWidth={1.5} />
                              <span>CPU</span>
                            </span>
                          ) : app.installed ? (
                            <span
                              className={`inline-flex items-center gap-1.5 text-[11px] font-medium px-2 py-0.5 rounded ${
                                app.status === 'running'
                                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                                  : app.status === 'error'
                                  ? 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                                  : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                              }`}
                            >
                              <span
                                className={`w-1.5 h-1.5 rounded-full ${
                                  app.status === 'running'
                                    ? 'bg-[var(--status-success)]'
                                    : app.status === 'error'
                                    ? 'bg-[var(--status-danger)]'
                                    : 'bg-[var(--text-muted)]'
                                }`}
                              />
                              <span>{app.status === 'running' ? 'Berjalan' : app.status}</span>
                            </span>
                          ) : app.custom ? (
                            <span className="text-[11px] font-medium px-2 py-0.5 rounded bg-[var(--bg-elevated)] text-[var(--text-muted)]">
                              Kustom
                            </span>
                          ) : null}
                        </div>
                      </div>

                      <p className="text-xs text-[var(--text-secondary)] leading-relaxed line-clamp-2">
                        {app.tagline || app.description}
                      </p>
                    </button>

                    <div className="flex items-center justify-between gap-2 pt-3 border-t border-[var(--border-subtle)]">
                      <button
                        type="button"
                        onClick={() => setSelectedAppId(app.id)}
                        className="text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      >
                        Detail
                      </button>

                      {isRunningJob ? (
                        <span className="text-xs font-mono tabular-nums text-[var(--accent)]">
                          {jobEv.percent}% · {jobEv.phase}
                        </span>
                      ) : !app.installed ? (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => quickInstall(app)}
                          className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-50"
                        >
                          <Download className="w-3.5 h-3.5" strokeWidth={1.5} />
                          <span>{app.review?.critical || app.review?.high || app.review?.targets === 0 ? 'Tinjau' : 'Pasang'}</span>
                        </button>
                      ) : (
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            disabled={!dockerAvailable}
                            onClick={() =>
                              app.scheme === 'tcp' ? setSelectedAppId(app.id) : window.open(buildAppLaunchUrl(app), '_blank', 'noopener,noreferrer')
                            }
                            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs disabled:opacity-45 disabled:cursor-not-allowed"
                            title={
                              dockerAvailable
                                ? `Buka ${buildAppLaunchUrl(app)}`
                                : 'Buka dinonaktifkan pada Preview Runtime'
                            }
                          >
                            <ExternalLink className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                            <span>{app.scheme === 'tcp' ? 'Koneksi' : 'Buka'}</span>
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => setUninstallTarget(app)}
                            className="p-1.5 rounded-lg hover:bg-[var(--status-danger-bg)] text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                            title="Uninstall aplikasi"
                            aria-label={`Uninstall ${app.name}`}
                          >
                            <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                          </button>
                        </div>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </>
      )}

      {/* App Detail Drawer (with Screenshot Gallery, Arch Warning, Customize Tab & SSE Progress) */}
      <AppDetailDrawer
        app={selectedApp}
        metrics={metrics}
        hostArch={effectiveArch}
        dockerAvailable={dockerAvailable}
        jobState={selectedApp ? activeJobs[selectedApp.id] : undefined}
        onClose={() => setSelectedAppId(null)}
        onStartInstall={onStartInstallJob}
        onUpdateApp={onUpdateAppJob}
        onRequestUninstall={(app) => setUninstallTarget(app)}
        onInspectApp={onInspectApp}
        onToast={onToast}
      />

      {/* Custom App Composer (Form + Compose YAML) */}
      <CustomAppModal
        open={customModalOpen}
        appDataDir={appDataDir}
        dockerAvailable={dockerAvailable}
        onClose={() => setCustomModalOpen(false)}
        activeJob={customJobAppId ? activeJobs[customJobAppId] : null}
        onDeployed={(jobId, app) => {
          setCustomJobAppId(app.id);
          onTrackJob(jobId, app.id);
          onRefreshApps();
        }}
      />

      {/* Safe-by-Default Uninstall Dialog */}
      <AppUninstallDialog
        app={uninstallTarget}
        busy={Boolean(uninstallTarget && (busyAppId === uninstallTarget.id || activeJobs[uninstallTarget.id]?.event?.status === 'running'))}
        onCancel={() => setUninstallTarget(null)}
        onConfirm={async (deleteData) => {
          if (!uninstallTarget) return;
          const target = uninstallTarget;
          setUninstallTarget(null);
          await onUninstallAppJob(target.id, deleteData);
        }}
      />
    </div>
  );
};
