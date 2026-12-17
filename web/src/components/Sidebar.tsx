// SPDX-License-Identifier: Apache-2.0

import React, { memo } from 'react';
import { useModalDialog } from './ui/useModalDialog';
import {
  Home,
  Palette,
  Search,
  LayoutDashboard,
  ArrowLeft,
  LayoutGrid,
  Box,
  HardDrive,
  Network,
  Activity,
  Server,
  LineChart,
  ScrollText,
  Stethoscope,
  Archive,
  Terminal,
  Users,
  Settings,
  X,
  Compass,
  FolderOpen,
  Share2,
  HelpCircle,
  SlidersHorizontal,
} from 'lucide-react';
import type { NavPage, SystemMetrics } from '../types';
import { getRuntimeLabel, getRuntimeMode } from '../utils/runtimeMode';
import type { UiMode } from '../utils/setupStore';
import { KideaLogo } from './ui/KideaLogo';

import type { WindowId } from './ui/WindowManager';

interface SidebarProps {
  activePage: NavPage;
  activeWindow: WindowId | null;
  onNavigate: (page: NavPage) => void;
  mobileOpen: boolean;
  onCloseMobile: () => void;
  serverName: string;
  metrics: SystemMetrics | null;
  warningCount: number;
  online: boolean;
  uiMode: UiMode;
  onChangeUiMode: (mode: UiMode) => void;
  canUseAdvanced: boolean;
  setupProgressText: string;
  onOpenSearch: () => void;
  onOpenPersonalization: () => void;
}

interface NavGroup {
  title: string;
  items: {
    id: NavPage;
    label: string;
    icon: React.ComponentType<{ className?: string; strokeWidth?: number | string }>;
  }[];
}

export const SIMPLE_NAV_GROUPS: NavGroup[] = [
  {
    title: 'Mode Sederhana',
    items: [
      { id: 'dashboard', label: 'Beranda', icon: Home },
      { id: 'setup', label: 'Panduan Setup', icon: Compass },
      { id: 'my-files', label: 'File Saya', icon: FolderOpen },
      { id: 'sharing', label: 'Berbagi', icon: Share2 },
      { id: 'backups', label: 'Cadangan', icon: Archive },
      { id: 'applications', label: 'App Store', icon: LayoutGrid },
      { id: 'help', label: 'Bantuan', icon: HelpCircle },
    ],
  },
  {
    title: 'Akses & Tampilan',
    items: [
      { id: 'users', label: 'Pemilik & Pengguna', icon: Users },
      { id: 'settings', label: 'Pengaturan', icon: Settings },
    ],
  },
];

export const NAV_GROUPS: NavGroup[] = [
  {
    title: 'Ruang kerja',
    items: [
      { id: 'dashboard', label: 'Ringkasan', icon: LayoutDashboard },
      { id: 'applications', label: 'App Store', icon: LayoutGrid },
      { id: 'my-files', label: 'File Saya', icon: FolderOpen },
      { id: 'sharing', label: 'Berbagi', icon: Share2 },
    ],
  },
  {
    title: 'Sistem',
    items: [
      { id: 'storage', label: 'Storage', icon: HardDrive },
      { id: 'monitoring', label: 'Monitoring', icon: LineChart },
      { id: 'backups', label: 'Cadangan', icon: Archive },
      { id: 'activity', label: 'Aktivitas', icon: Activity },
      { id: 'servers', label: 'Server', icon: Server },
      { id: 'network', label: 'Jaringan', icon: Network },
      { id: 'containers', label: 'Kontainer', icon: Box },
      { id: 'diagnostics', label: 'Diagnostik', icon: Stethoscope },
      { id: 'logs', label: 'Log sistem', icon: ScrollText },
      { id: 'terminal', label: 'Terminal', icon: Terminal },
    ],
  },
  {
    title: 'Preferensi',
    items: [
      { id: 'users', label: 'Pengguna & izin', icon: Users },
      { id: 'settings', label: 'Pengaturan', icon: Settings },
      { id: 'setup', label: 'Panduan setup', icon: Compass },
      { id: 'help', label: 'Bantuan', icon: HelpCircle },
    ],
  },
];

const SidebarImpl: React.FC<SidebarProps> = ({
  activePage,
  activeWindow,
  onNavigate,
  mobileOpen,
  onCloseMobile,
  serverName,
  metrics,
  warningCount,
  online,
  uiMode,
  onChangeUiMode,
  canUseAdvanced,
  setupProgressText,
  onOpenSearch,
  onOpenPersonalization,
}) => {
  const advanced = uiMode === 'advanced';
  const drawer = useModalDialog(mobileOpen, '[aria-label="Tutup navigasi"]');

  const runtimeMode = getRuntimeMode(metrics, online);
  const runtimeLabel = getRuntimeLabel(runtimeMode);

  const statusDot =
    runtimeMode === 'offline'
      ? 'bg-[var(--status-danger)]'
      : runtimeMode === 'preview'
      ? 'bg-[var(--status-warning)]'
      : !metrics || metrics.healthScore >= 82
      ? 'bg-[var(--status-success)]'
      : metrics.healthScore >= 60
      ? 'bg-[var(--status-warning)]'
      : 'bg-[var(--status-danger)]';

  const handleSelect = (page: NavPage) => {
    onNavigate(page);
    onCloseMobile();
  };

  const groupsToRender: NavGroup[] = !canUseAdvanced ? [{
    title: 'Hanya baca',
    items: [
      {id: 'dashboard', label: 'Beranda', icon: Home},
      {id: 'monitoring', label: 'Monitoring', icon: LineChart},
      {id: 'network', label: 'Jaringan', icon: Network},
      {id: 'help', label: 'Bantuan', icon: HelpCircle},
    ],
  }] : advanced ? NAV_GROUPS : [...SIMPLE_NAV_GROUPS];
  if (canUseAdvanced && !advanced) {
    const included = new Set(groupsToRender.flatMap(g => g.items.map(item => item.id)));
    const extras = NAV_GROUPS.flatMap(g => g.items).filter(item => !included.has(item.id));
    if (extras.length) groupsToRender.push({ title: 'Lanjutan', items: extras });
  }

  if (!advanced && !mobileOpen) return null;

  const sidebar = (
    <aside
      id="kidea-sidebar"
      aria-label="Menu navigasi lengkap"
      className={advanced ? 'advanced-sidebar' : 'relative w-[272px] max-w-[85vw] h-[100dvh] kidea-glass-dialog rounded-l-none rounded-r-2xl z-10 flex flex-col justify-between select-none p-3'}
    >
      <div className="flex flex-col min-h-0 flex-1">
        {/* Brand Header */}
        <div className={advanced ? 'advanced-brand' : 'flex items-center justify-between gap-2 mb-4'}>
          <button
            type="button"
            onClick={() => handleSelect('dashboard')}
            className="flex flex-col items-start gap-1 min-w-0 text-left rounded-lg py-0.5 hover:opacity-90 transition-opacity"
            aria-label="KideaOS — Beranda"
            title="KideaOS — Beranda"
          >
            <KideaLogo variant="lockup" className="h-7 w-auto max-w-[168px]" />
            {advanced && <KideaLogo variant="mark" className="advanced-mark w-8 h-8" />}
            {!advanced && serverName && serverName !== 'KIDEA Server' && (
              <small className="block text-[11px] font-mono font-normal text-[var(--text-muted)] truncate max-w-[180px] pl-0.5">
                {serverName}
              </small>
            )}
          </button>

          {mobileOpen && <button
            type="button"
            onClick={onCloseMobile}
            className="min-w-[44px] min-h-[44px] md:min-w-0 md:min-h-0 md:w-8 md:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            aria-label="Tutup navigasi"
          >
            <X className="w-4 h-4" strokeWidth={1.5} />
          </button>}
        </div>

        {/* Grouped Navigation */}
        <nav className="flex-1 overflow-y-auto pr-0.5" aria-label="Navigasi utama">
          {mobileOpen && (
            <div className="horizon-drawer-actions">
              <button type="button" onClick={() => { onCloseMobile(); onOpenSearch(); }}>
                <Search size={17} /> Cari menu
              </button>
              <button type="button" onClick={() => { onCloseMobile(); onOpenPersonalization(); }}>
                <Palette size={17} /> Tampilan
              </button>
            </div>
          )}
          {groupsToRender.map((group, groupIdx) => (
            <div key={group.title} className={advanced ? 'advanced-group' : groupIdx === 0 ? 'mt-0' : 'mt-4'}>
              <div className="px-2 mb-2 text-xs font-medium text-[var(--text-muted)]">
                {group.title}
              </div>
              <div className="space-y-1">
                {group.items.map((item) => {
                  const Icon = item.icon;
                  const active = activePage === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      title={item.label}
                      aria-label={item.id === 'diagnostics' && warningCount ? `Diagnostik, ${warningCount} peringatan` : advanced ? item.label : undefined}
                      onClick={() => handleSelect(item.id)}
                      aria-current={active ? 'page' : undefined}
                      className={`w-full min-h-[44px] md:min-h-0 md:h-9 flex items-center gap-2 rounded-lg border transition-[background-color,border-color,color] duration-150 text-sm px-2 text-left ${
                        active
                          ? 'bg-[var(--nav-active-bg)] border-[var(--nav-active-border)] text-[var(--text-primary)] font-medium'
                          : 'border-transparent text-[var(--text-secondary)] font-normal hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
                      }`}
                    >
                      <Icon
                        className={`w-4 h-4 shrink-0 ${
                          active ? 'text-[var(--text-primary)]' : 'text-[var(--text-muted)]'
                        }`}
                        strokeWidth={1.5}
                      />
                      <span className="truncate flex-1">{item.label}</span>
                      {item.id === 'setup' && (
                        <span className="text-xs kidea-metric-mono text-[var(--accent)]">
                          {setupProgressText}
                        </span>
                      )}
                      {item.id === 'diagnostics' && warningCount > 0 && (
                        <span className="advanced-badge text-xs kidea-metric-mono text-[var(--status-warning)]">
                          {warningCount}
                        </span>
                      )}
                    </button>
                  );
                })}
                {group.title === 'Preferensi' && canUseAdvanced && (
                  <button
                    type="button"
                    title="Tampilan"
                    aria-label={advanced ? 'Tampilan' : undefined}
                    onClick={() => {
                      onCloseMobile();
                      onOpenPersonalization();
                    }}
                    aria-current={activeWindow === 'appearance' ? 'page' : undefined}
                    className={`w-full min-h-[44px] md:min-h-0 md:h-9 flex items-center gap-2 rounded-lg border transition-[background-color,border-color,color] duration-150 text-sm px-2 text-left ${
                      activeWindow === 'appearance'
                        ? 'bg-[var(--nav-active-bg)] border-[var(--nav-active-border)] text-[var(--text-primary)] font-medium'
                        : 'border-transparent text-[var(--text-secondary)] font-normal hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
                    }`}
                  >
                    <Palette
                      className={`w-4 h-4 shrink-0 ${
                        activeWindow === 'appearance' ? 'text-[var(--text-primary)]' : 'text-[var(--text-muted)]'
                      }`}
                      strokeWidth={1.5}
                    />
                    <span className="truncate flex-1">Tampilan</span>
                  </button>
                )}
              </div>
            </div>
          ))}
        </nav>
      </div>

      {/* Mode Switcher + Status Tag */}
      {advanced ? (
        <div className="advanced-return">
          <button type="button" title="Mode Sederhana" aria-label="Mode Sederhana" onClick={() => onChangeUiMode('simple')}>
            <ArrowLeft size={17} />
            <span>Mode Sederhana</span>
          </button>
        </div>
      ) : (
        <div className="pt-3 mt-3 border-t border-[var(--border-subtle)] space-y-2 shrink-0">
          <button
            type="button"
            disabled={!canUseAdvanced}
            onClick={() => {
              onChangeUiMode('advanced');
              onCloseMobile();
            }}
            className="w-full min-h-[44px] md:min-h-0 md:h-8 px-2.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-elevated)] hover:bg-[var(--bg-hover)] text-xs font-medium text-[var(--text-primary)] flex items-center justify-between gap-2 disabled:opacity-45"
          >
            <span className="inline-flex items-center gap-2 truncate">
              <SlidersHorizontal className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" strokeWidth={1.5} />
              <span className="truncate">
                {canUseAdvanced ? 'Area Lanjutan' : 'Lanjutan (Admin)'}
              </span>
            </span>
            <span className="text-xs text-[var(--text-muted)] shrink-0">
              Teknis
            </span>
          </button>

          <button
            type="button"
            onClick={() => handleSelect('help')}
            className="w-full flex items-center gap-2.5 p-2 rounded-xl border border-[var(--border-subtle)] hover:bg-[var(--bg-hover)] text-left transition-colors"
          >
            <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${statusDot}`} />
            <div className="min-w-0">
              <div className="text-xs font-medium text-[var(--text-primary)] truncate">
                KIDEA OS
              </div>
              <div className="text-xs font-normal text-[var(--text-muted)] truncate tabular-nums">
                {runtimeLabel} · Sederhana
              </div>
            </div>
          </button>
        </div>
      )}
    </aside>
  );

  if (!mobileOpen) return sidebar;
  return (
    <dialog
      ref={drawer}
      aria-label="Navigasi"
      className="kidea-drawer"
      onCancel={onCloseMobile}
      onClick={(event) => {
        if (event.target === event.currentTarget) onCloseMobile();
      }}
    >
      {sidebar}
    </dialog>
  );
};

export const Sidebar = memo(SidebarImpl);
