// SPDX-License-Identifier: Apache-2.0

import React, { useMemo } from 'react';
import {
  AlertTriangle,
  Archive,
  ArrowRight,
  Compass,
  FolderOpen,
  HardDrive,
  HelpCircle,
  Search,
  Settings,
  Share2,
  SlidersHorizontal,
  Users,
} from 'lucide-react';
import { formatBytes } from '../api';
import type { NavPage, SystemMetrics, UserAccount } from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import {
  countCompletedSetupMilestones,
  getBackupStatuses,
  getRemoteAccessStatus,
  getSampleFileStatus,
  type BeginnerSetupState,
} from '../utils/setupStore';
import { LearnButton } from './ui/LearnButton';
import type { WindowId } from './ui/WindowManager';

import './SimpleHomeView.css';

interface SimpleHomeViewProps {
  serverName: string;
  metrics: SystemMetrics;
  online: boolean;
  currentUser?: UserAccount;
  canUseAdvanced: boolean;
  setupState: BeginnerSetupState;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  onOpenSearch?: () => void;
  onNavigate: (page: NavPage) => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  onSwitchToAdvanced: () => void;
  onRetryConnection: () => void;
}

export const SimpleHomeView: React.FC<SimpleHomeViewProps> = ({
  serverName,
  metrics,
  online,
  currentUser,
  canUseAdvanced,
  setupState,
  searchQuery = '',
  onSearchChange,
  onOpenSearch,
  onNavigate,
  onOpenWindow,
  onSwitchToAdvanced,
  onRetryConnection,
}) => {
  const isPreview = isPreviewRuntime(metrics);
  const isViewer = currentUser?.role === 'viewer';
  const completedSteps = countCompletedSetupMilestones(setupState);
  const sampleStatus = getSampleFileStatus(setupState, isPreview);
  const remoteStatus = getRemoteAccessStatus(setupState, isPreview);
  const backupStatuses = getBackupStatuses(setupState, isPreview);

  const primaryDisk = metrics.disks[0] ?? null;
  const primaryIp =
    metrics.netInterfaces?.find((n) => n.ipv4)?.ipv4 ||
    (typeof window !== 'undefined' ? window.location.hostname : 'kidea.local');

  const homeApps: {
    id: string;
    label: string;
    desc: string;
    icon: React.ComponentType<{ className?: string; strokeWidth?: number | string }>;
    disabled?: boolean;
    onClick: (e: React.MouseEvent<HTMLButtonElement>) => void;
  }[] = useMemo(
    () => [
      ...(!isViewer
        ? [
            {
              id: 'simple-files',
              label: 'File Saya',
              desc: 'Unggah dan kelola berkas',
              icon: FolderOpen,
              onClick: () => onNavigate('my-files'),
            },
          ]
        : []),
      {
        id: 'simple-share',
        label: 'Berbagi',
        desc: isPreview ? 'Mode demo' : 'Windows & Mac',
        icon: Share2,
        onClick: () => onNavigate('sharing'),
      },
      {
        id: 'simple-backup',
        label: 'Backup',
        desc: 'Cadangan & pulih',
        icon: Archive,
        onClick: () => onNavigate('backups'),
      },
      {
        id: 'simple-setup',
        label: 'Panduan Setup',
        desc: `${completedSteps}/5 selesai`,
        icon: Compass,
        onClick: () => onNavigate('setup'),
      },
      {
        id: 'simple-help',
        label: 'Bantuan',
        desc: 'Panduan masalah',
        icon: HelpCircle,
        onClick: () => onNavigate('help'),
      },
      {
        id: 'simple-users',
        label: 'Pengguna',
        desc: 'Akun & izin',
        icon: Users,
        onClick: () => onNavigate('users'),
      },
      {
        id: 'simple-appearance',
        label: 'Tampilan',
        desc: 'Wallpaper & tema',
        icon: Settings,
        onClick: (e: React.MouseEvent<HTMLButtonElement>) => onOpenWindow('settings', e.currentTarget),
      },
      ...(canUseAdvanced
        ? [
            {
              id: 'simple-advanced',
              label: 'Area Lanjutan',
              desc: 'Kontainer & server',
              icon: SlidersHorizontal,
              onClick: () => onSwitchToAdvanced(),
            },
          ]
        : []),
    ],
    [isViewer, isPreview, completedSteps, canUseAdvanced, onNavigate, onOpenWindow, onSwitchToAdvanced]
  );

  const normalizedQuery = searchQuery.trim().toLowerCase();
  const filteredApps = useMemo(() => {
    if (!normalizedQuery) return homeApps;
    return homeApps.filter(
      (a) =>
        a.label.toLowerCase().includes(normalizedQuery) ||
        a.desc.toLowerCase().includes(normalizedQuery)
    );
  }, [homeApps, normalizedQuery]);

  return (
    <div className="alpen-home">
      <div className="alpen-heading">
        <div className="alpen-connection">
          <span className={online ? 'bg-emerald-400' : 'bg-red-400'} />
          {online ? 'Terhubung' : 'Terputus'} · {primaryIp}
        </div>
        <h1>{serverName || metrics.hostname}</h1>
        <div className="alpen-search alpen-glass">
          <Search size={17} aria-hidden />
          <input
            type="search"
            value={searchQuery}
            onChange={(event) => onSearchChange?.(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !filteredApps.length) onOpenSearch?.();
            }}
            placeholder="Cari menu atau pengaturan"
            aria-label="Cari menu atau pengaturan"
          />
          {onOpenSearch && (
            <button type="button" onClick={onOpenSearch} aria-label="Pencarian cepat (Ctrl+K)">
              <kbd>Ctrl K</kbd>
            </button>
          )}
        </div>
      </div>

      <section aria-label="Menu Mode Sederhana" className="alpen-menu">
        {filteredApps.map(({ id, icon: Icon, label, desc, onClick }) => (
          <button type="button" key={id} onClick={onClick} title={desc} data-app={id}>
            <span aria-hidden><Icon className="size-[30px]" strokeWidth={1.7} /></span>
            {label}
            <span className="sr-only">{desc}</span>
          </button>
        ))}
        {!filteredApps.length && (
          <p role="status" className="col-span-full">
            Tidak ada menu yang cocok dengan “{searchQuery}”.
          </p>
        )}
      </section>
      {/* Offline / Windows Preview Notices */}
      {(!online || isPreview) && (
        <div className="space-y-2.5">
          {!online && (
            <div
              role="alert"
              className="kidea-panel border-[var(--status-danger)]/45 bg-[var(--status-danger-bg)] p-4 flex flex-wrap items-center justify-between gap-3 text-xs"
            >
              <div className="space-y-0.5">
                <div className="font-medium text-[var(--text-primary)]">
                  Perangkat NAS belum merespons di jaringan
                </div>
                <p className="text-[var(--text-secondary)]">
                  Pastikan Wi-Fi atau kabel LAN lokal terhubung lalu tekan Hubungkan Ulang.
                </p>
              </div>
              <button
                type="button"
                onClick={onRetryConnection}
                className="kidea-btn-primary px-3.5 min-h-[44px] sm:min-h-0 sm:h-8 text-xs"
              >
                Hubungkan Ulang
              </button>
            </div>
          )}

          {isPreview && (
            <div
              role="status"
              className="kidea-panel border-[var(--status-warning)]/40 bg-[var(--status-warning-bg)] px-4 py-3 flex items-start gap-2.5 text-xs"
            >
              <AlertTriangle
                className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5"
                strokeWidth={1.5}
              />
              <div className="text-[var(--text-secondary)]">
                <strong className="font-medium text-[var(--text-primary)]">
                  Pratinjau lokal di Windows.{' '}
                </strong>
                Berkas tersimpan di komputer ini. Gunakan KIDEA OS di mini PC untuk berbagi folder lintas perangkat.
              </div>
            </div>
          )}
        </div>
      )}

      <section className="alpen-summary" aria-label="Ringkasan NAS">
        <button type="button" className="alpen-glass" onClick={() => onNavigate(isViewer ? 'help' : 'my-files')}>
          <span><HardDrive size={17} /> Penyimpanan <ArrowRight size={15} /></span>
          {primaryDisk ? (
            <>
              <strong>{formatBytes(primaryDisk.freeBytes)} tersedia</strong>
              <div className="alpen-meter" aria-hidden>
                <div
                  className={primaryDisk.usedPercent > 90 ? 'bg-red-400' : 'bg-teal-400'}
                  style={{ width: `${Math.min(100, primaryDisk.usedPercent)}%` }}
                />
              </div>
              <small>
                {formatBytes(primaryDisk.usedBytes)} dari {formatBytes(primaryDisk.totalBytes)} terpakai
                {' '}({primaryDisk.usedPercent.toFixed(0)}%)
              </small>
            </>
          ) : <strong>Kapasitas disk belum terbaca</strong>}
        </button>
        <button type="button" className="alpen-glass" onClick={() => onNavigate('sharing')}>
          <span><Share2 size={17} /> Berbagi <ArrowRight size={15} /></span>
          <strong>{setupState.shareFolderName}</strong>
          <small>{sampleStatus.label} · {remoteStatus.label}</small>
        </button>
        <button type="button" className="alpen-glass" onClick={() => onNavigate('backups')}>
          <span><Archive size={17} /> Backup <ArrowRight size={15} /></span>
          <strong>{backupStatuses.restored.label}</strong>
          <small>{backupStatuses.separateDevice.label}</small>
        </button>
      </section>

      <section className="alpen-setup alpen-glass">
        <button type="button" onClick={() => onNavigate('setup')}>
          <Compass size={20} />
          Panduan Setup
          <span>{completedSteps}/5 selesai</span>
          <ArrowRight size={16} />
        </button>
        <LearnButton topic="simple-vs-advanced" label="Pelajari" />
      </section>
    </div>
  );
};
