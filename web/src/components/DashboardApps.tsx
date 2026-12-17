// SPDX-License-Identifier: Apache-2.0

import { useRef, useState } from 'react';
import {
  ExternalLink,
  FileCode2,
  MoreHorizontal,
  Play,
  Plus,
  RefreshCw,
  RotateCw,
  ScrollText,
  Search,
  Square,
  Trash2,
  X,
} from 'lucide-react';
import { buildAppLaunchUrl } from '../api';
import type { AppItem, AppJobEvent, NavPage, UserAccount } from '../types';
import { AppBrandIcon } from './ui/AppBrandIcon';
import { AppUninstallDialog } from './ui/AppUninstallDialog';
import { ConfirmDialog } from './ui/ConfirmDialog';

export interface DashboardAppsProps {
  apps: AppItem[];
  currentUser?: UserAccount;
  dockerAvailable: boolean;
  preview?: boolean;
  catalogError?: boolean;
  busyAppId: string | null;
  activeJobs?: Record<string, { event: AppJobEvent | null; lines: string[] }>;
  onNavigate: (page: NavPage) => void;
  onInspectApp: (app: AppItem, tab: 'logs' | 'compose') => void;
  onAppAction: (id: string, action: string, deleteData?: boolean) => Promise<void>;
  onUpdateAppJob?: (id: string) => Promise<void>;
  onUninstallAppJob?: (id: string, deleteData: boolean) => Promise<void>;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

const statuses: Record<AppItem['status'], string> = {
  running: 'Berjalan',
  stopped: 'Berhenti',
  error: 'Galat',
  available: 'Tersedia',
  unavailable: 'Tidak tersedia',
  unknown: 'Tidak diketahui',
};

export function DashboardApps({
  apps,
  currentUser,
  dockerAvailable,
  preview, catalogError,
  busyAppId,
  activeJobs,
  onNavigate,
  onInspectApp,
  onAppAction,
  onUpdateAppJob,
  onUninstallAppJob,
  onToast,
}: DashboardAppsProps) {
  const [filterOpen, setFilterOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [active, setActive] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<{ app: AppItem; action: 'restart' | 'stop' } | null>(null);
  const [uninstallTarget, setUninstallTarget] = useState<AppItem | null>(null);
  const filterButton = useRef<HTMLButtonElement>(null);
  const installed = apps.filter((a) => a.installed);
  const running = installed.filter((a) => a.status === 'running').length;
  const visible = installed.filter((a) =>
    `${a.name} ${a.category} :${a.port}`.toLowerCase().includes(query.trim().toLowerCase())
  );
  const canManage = currentUser?.role !== 'viewer';

  const run = async (app: AppItem, action: 'start' | 'stop' | 'restart') => {
    setActive(null);
    try {
      await onAppAction(app.id, action);
      const result = { start: 'dijalankan', stop: 'dihentikan', restart: 'dimulai ulang' };
      onToast('success', `${preview ? 'Simulasi · ' : ''}${app.name} berhasil ${result[action]}.`);
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Status aplikasi gagal diperbarui.');
    }
  };

  function toggleFilter() {
    setQuery('');
    setActive(null);
    setFilterOpen(!filterOpen);
    if (filterOpen) filterButton.current?.focus();
  }

  return (
    <section className="overview-panel overview-apps" aria-labelledby="installed-heading">
      <div className="overview-head">
        <div>
          <h2 id="installed-heading">Aplikasi terpasang</h2>
          <p>
            {running} dari {installed.length} berjalan
            {preview ? ' · Simulasi' : !dockerAvailable && ' · Docker tidak tersedia'}
          </p>
        </div>
        <div className="flex gap-2 items-center">
          <button
            type="button"
            className="overview-icon"
            ref={filterButton}
            aria-label={filterOpen ? 'Tutup pencarian' : 'Cari aplikasi terpasang'}
            aria-expanded={filterOpen}
            onClick={toggleFilter}
          >
            {filterOpen ? <X size={17} /> : <Search size={17} />}
          </button>
          <button type="button" className="kidea-btn-primary" onClick={() => onNavigate('applications')}>
            <Plus size={16} /> App Store
          </button>
        </div>
      </div>

      {filterOpen && (
        <div className="overview-filter">
          <input
            type="search"
            autoFocus
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActive(null);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault();
                toggleFilter();
              }
            }}
            aria-label="Cari aplikasi terpasang"
            placeholder="Cari nama, kategori, atau port"
            className="kidea-input"
          />
        </div>
      )}

      {!visible.length && (
        <p className="overview-empty" role="status">
          {catalogError ? 'Data aplikasi gagal dimuat.' : query
            ? 'Tidak ada aplikasi yang cocok.'
            : 'Belum ada aplikasi. Pilih aplikasi di Kidea App Store untuk memulai.'}
        </p>
      )}

      <ul>
        {visible.map((app) => {
          const expanded = active === app.id;
          const jobEv = activeJobs?.[app.id]?.event;
          const jobRunning = jobEv?.status === 'running';
          const busy = busyAppId === app.id || Boolean(jobRunning);
          const toggle = () => setActive(expanded ? null : app.id);
          const inspect = (tab: 'logs' | 'compose') => {
            setActive(null);
            onInspectApp(app, tab);
          };

          return (
            <li
              key={app.id}
              onKeyDown={(event) => {
                if (event.key === 'Escape' && expanded) {
                  event.currentTarget.querySelector<HTMLButtonElement>('button')?.focus();
                  setActive(null);
                }
              }}
            >
              <button
                type="button"
                className="overview-app"
                aria-expanded={expanded}
                disabled={busy}
                onClick={toggle}
                onContextMenu={(e) => {
                  e.preventDefault();
                  setActive(app.id);
                }}
              >
                <AppBrandIcon appId={app.id} iconUrl={app.iconUrl} />
                <span className="overview-app-name">{app.name}</span>
                <span className="overview-app-port">{app.port > 0 ? `:${app.port}` : '-'}</span>
                <span className="overview-status" data-status={app.status}>
                  {jobRunning
                    ? `${jobEv?.percent ?? 0}%`
                    : busy
                    ? 'Memproses'
                    : statuses[app.status] || app.status}
                </span>
                <MoreHorizontal size={18} />
              </button>

              {expanded && (
                <div className="overview-actions" role="group" aria-label={`Aksi ${app.name}`}>
                  {app.status === 'running' && app.scheme === 'tcp' && <code>{buildAppLaunchUrl(app)}</code>}
                  {app.status === 'running' && app.scheme !== 'tcp' && (
                    <button
                      type="button"
                      disabled={!dockerAvailable}
                      title={
                        dockerAvailable
                          ? `Buka ${buildAppLaunchUrl(app)}`
                          : preview ? 'Tidak tersedia dalam simulasi' : 'Docker tidak tersedia'
                      }
                      onClick={() => {
                        setActive(null);
                        window.open(buildAppLaunchUrl(app), '_blank', 'noopener,noreferrer');
                      }}
                    >
                      <ExternalLink />
                      Buka
                    </button>
                  )}
                  <button type="button" onClick={() => inspect('logs')}>
                    <ScrollText />
                    Lihat log
                  </button>
                  {canManage && (
                    <>
                      <button type="button" onClick={() => inspect('compose')}>
                        <FileCode2 />
                        Pengaturan
                      </button>
                      {onUpdateAppJob && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={async () => {
                            setActive(null);
                            try {
                              await onUpdateAppJob(app.id);
                            } catch (err) {
                              onToast('error', err instanceof Error ? err.message : 'Gagal memperbarui aplikasi.');
                            }
                          }}
                        >
                          <RefreshCw />
                          Perbarui
                        </button>
                      )}
                      {app.status === 'running' ? (
                        <>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => setConfirm({ app, action: 'restart' })}
                          >
                            <RotateCw />
                            Restart
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            className="text-[var(--status-danger)]"
                            onClick={() => setConfirm({ app, action: 'stop' })}
                          >
                            <Square />
                            Hentikan
                          </button>
                        </>
                      ) : (
                        <button type="button" disabled={busy} onClick={() => run(app, 'start')}>
                          <Play />
                          Mulai
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={busy}
                        className="text-[var(--status-danger)]"
                        onClick={() => {
                          setActive(null);
                          setUninstallTarget(app);
                        }}
                      >
                        <Trash2 />
                        Uninstall
                      </button>
                    </>
                  )}
                </div>
              )}
            </li>
          );
        })}
      </ul>

      {confirm && (
        <ConfirmDialog
          open
          title={`${confirm.action === 'stop' ? 'Hentikan' : 'Restart'} ${confirm.app.name}`}
          description={
            confirm.action === 'stop'
              ? 'Layanan akan berhenti hingga Anda menjalankannya kembali.'
              : 'Koneksi aktif ke layanan mungkin terputus sesaat saat kontainer dimulai ulang.'
          }
          confirmLabel={confirm.action === 'stop' ? 'Hentikan' : 'Restart'}
          cancelLabel="Batal"
          danger={confirm.action === 'stop'}
          onCancel={() => setConfirm(null)}
          onConfirm={() => {
            const target = confirm;
            setConfirm(null);
            run(target.app, target.action);
          }}
        />
      )}

      <AppUninstallDialog
        app={uninstallTarget}
        busy={Boolean(uninstallTarget && busyAppId === uninstallTarget.id)}
        onCancel={() => setUninstallTarget(null)}
        onConfirm={async (deleteData) => {
          if (!uninstallTarget) return;
          const target = uninstallTarget;
          setUninstallTarget(null);
          try {
            if (onUninstallAppJob) {
              await onUninstallAppJob(target.id, deleteData);
            } else {
              await onAppAction(target.id, 'uninstall', deleteData);
              onToast('info', `${target.name} berhasil di-uninstall.`);
            }
          } catch (err) {
            onToast('error', err instanceof Error ? err.message : 'Gagal uninstall aplikasi.');
          }
        }}
      />
    </section>
  );
}
