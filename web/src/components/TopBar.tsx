// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useRef, useState } from 'react';
import {
  Search,
  Bell,
  Menu,
  PanelLeft,
  Server,
  AlertTriangle,
  Info,
  LogOut,
  User as UserIcon,
  Settings,
  Shield,
  Sun,
  Moon,
  ChevronDown,
  Image as ImageIcon,
  Terminal,
  Power,
  PowerOff,
  RotateCw,
  FolderOpen,
  ArrowLeft,
} from 'lucide-react';
import { api } from '../api';
import { NAV_GROUPS, SIMPLE_NAV_GROUPS } from './Sidebar';
import type {
  DiagnosisReport,
  LogEntry,
  NavPage,
  ServerNode,
  SystemMetrics,
  ThemeMode,
  UserAccount,
} from '../types';
import { getRuntimeLabel, getRuntimeMode } from '../utils/runtimeMode';
import { KideaLogo } from './ui/KideaLogo';
import { PowerActionDialog, type PowerActionType } from './ui/PowerActionDialog';
import type { WindowId } from './ui/WindowManager';
import type { UiMode } from '../utils/setupStore';

interface TopBarProps {
  activePage: NavPage;
  onOpenSearch: () => void;
  onOpenMobileMenu: () => void;
  onFocusDesktop?: () => void;
  onOpenPersonalization: () => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  onOpenHostDiagnostics: (hostId: string) => void;
  wallTriggerRef?: React.RefObject<HTMLButtonElement>;
  onNavigate: (page: NavPage) => void;
  metrics: SystemMetrics | null;
  nodes: ServerNode[];
  diagnosis: DiagnosisReport | null;
  logs: LogEntry[];
  currentUser?: UserAccount;
  authEnabled: boolean;
  onLogout: () => void;
  theme: ThemeMode;
  onToggleTheme: () => void;
  online: boolean;
  mobileOpen?: boolean;
  collapsed: boolean;
  onToggleCollapse: () => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
  uiMode: UiMode;
  onChangeUiMode: (mode: UiMode) => void;
  canUseAdvanced: boolean;
}

function getBreadcrumb(page: NavPage): { section: string; title: string } {
  for (const g of [...SIMPLE_NAV_GROUPS, ...NAV_GROUPS]) {
    const found = g.items.find((i) => i.id === page);
    if (found) {
      return { section: g.title, title: found.label };
    }
  }
  return { section: 'Utama', title: 'Beranda' };
}

function nodePriority(status: ServerNode['status']): number {
  if (status === 'offline') return 0;
  if (status === 'warning') return 1;
  if (status === 'pending') return 2;
  return 3;
}

export const TopBar: React.FC<TopBarProps> = ({
  activePage,
  onOpenSearch,
  onOpenMobileMenu,
  onFocusDesktop,
  onOpenPersonalization,
  onOpenWindow,
  onOpenHostDiagnostics,
  wallTriggerRef,
  onNavigate,
  metrics,
  nodes,
  diagnosis,
  logs,
  currentUser,
  authEnabled,
  onLogout,
  theme,
  onToggleTheme,
  online,
  mobileOpen = false,
  collapsed,
  onToggleCollapse,
  onToast,
  uiMode,
  onChangeUiMode,
  canUseAdvanced,
}) => {
  const [openMenu, setOpenMenu] = useState<'server' | 'notif' | 'user' | null>(null);
  const [powerConfirm, setPowerConfirm] = useState<PowerActionType | null>(null);
  const [powerAvailable, setPowerAvailable] = useState<boolean | null>(null);
  const [powerBusy, setPowerBusy] = useState(false);
  const [powerError, setPowerError] = useState<string | null>(null);
  const [clock, setClock] = useState(() =>
    new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  );
  const containerRef = useRef<HTMLElement>(null);

  useEffect(() => {
    const tick = () =>
      setClock(new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));
    tick();
    const id = window.setInterval(tick, 30000);
    return () => window.clearInterval(id);
  }, []);

  useEffect(() => {
    const handleClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpenMenu(null);
      }
    };
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && openMenu) {
        setOpenMenu(null);
      }
    };
    document.addEventListener('mousedown', handleClick);
    window.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('mousedown', handleClick);
      window.removeEventListener('keydown', handleKey);
    };
  }, [openMenu]);

  const crumb = getBreadcrumb(activePage);
  const warnings = diagnosis?.findings.filter((f) => f.severity !== 'info') ?? [];
  const recentAlerts = logs
    .filter((l) => l.level === 'WARN' || l.level === 'ERROR')
    .slice(-4)
    .reverse();
  const notifCount = warnings.length;
  const initial = (currentUser?.displayName || currentUser?.username || 'K')
    .charAt(0)
    .toUpperCase();
  const isDashboard = activePage === 'dashboard';
  const advanced = uiMode === 'advanced';
  const runtimeMode = getRuntimeMode(metrics, online);
  const runtimeLabel = getRuntimeLabel(runtimeMode);
  const isAdmin = !authEnabled || currentUser?.role === 'admin';
  const isPreview = runtimeMode === 'preview';

  useEffect(() => {
    if (openMenu !== 'user') return;
    if (!isAdmin || isPreview || !online) {
      setPowerAvailable(false);
      return;
    }
    let cancelled = false;
    api
      .getPowerStatus()
      .then((res) => {
        if (!cancelled) setPowerAvailable(Boolean(res.available));
      })
      .catch(() => {
        if (!cancelled) setPowerAvailable(false);
      });
    return () => {
      cancelled = true;
    };
  }, [openMenu, isAdmin, isPreview, online]);

  const sortedNodes = [...nodes].sort((a, b) => nodePriority(a.status) - nodePriority(b.status));

  const dotColor =
    runtimeMode === 'offline'
      ? 'bg-[var(--status-danger)]'
      : runtimeMode === 'preview'
      ? 'bg-[var(--status-warning)]'
      : 'bg-[var(--status-success)]';

  return (
    <>
      <header
        ref={containerRef}
        className="sticky top-0 z-30 w-full h-11 px-3 sm:px-5 kidea-topbar flex items-center justify-between gap-2 text-xs font-medium"
      >
        {/* Left: Drawer Trigger, Brand, Host Selector & Back to Desktop */}
        <div className="flex items-center gap-1.5 sm:gap-2.5 min-w-0">
          {advanced && (
            <button
              type="button"
              className="advanced-toggle"
              onClick={onToggleCollapse}
              aria-expanded={!collapsed}
              aria-controls="kidea-sidebar"
              aria-label={collapsed ? 'Perluas menu samping' : 'Ciutkan menu samping'}
              title={collapsed ? 'Perluas menu samping' : 'Ciutkan menu samping'}
            >
              <PanelLeft size={18} />
            </button>
          )}
          <button
            type="button"
            onClick={() => { setOpenMenu(null); onOpenMobileMenu(); }}
            className="min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg border border-transparent hover:border-[var(--border-default)] hover:bg-[var(--bg-hover)] text-[var(--text-secondary)] hover:text-[var(--text-primary)] shrink-0 transition-colors"
            aria-label="Buka semua menu"
            aria-controls="kidea-sidebar"
            aria-expanded={mobileOpen}
            title="Semua menu"
          >
            <Menu className="w-4 h-4" strokeWidth={1.5} />
          </button>

          {!advanced && <button
            type="button"
            onClick={() => (onFocusDesktop ? onFocusDesktop() : onNavigate('dashboard'))}
            className="inline-flex items-center shrink-0 text-left rounded-lg px-1 py-0.5 hover:opacity-85 transition-opacity"
            aria-label="KideaOS — Beranda Desktop"
            title="KideaOS — Beranda Desktop"
          >
            <span className="hidden min-[380px]:inline-flex items-center">
              <KideaLogo variant="lockup" className="h-5 sm:h-[22px] w-auto" />
            </span>
            <span className="inline-flex min-[380px]:hidden items-center">
              <KideaLogo variant="mark" className="w-6 h-6" />
            </span>
          </button>}

          {metrics && (
            <div className="relative flex items-center gap-1.5 min-w-0">
              {!advanced && <span className="hidden sm:inline text-[var(--text-muted)]" aria-hidden="true">
                •
              </span>}
              <button
                type="button"
                onClick={() => setOpenMenu((m) => (m === 'server' ? null : 'server'))}
                aria-expanded={openMenu === 'server'}
                aria-haspopup="menu"
                title={`Pilih host (${metrics.hostname} · ${runtimeLabel})`}
                aria-label={`Pilih host ${metrics.hostname}`}
                className="min-h-[40px] sm:min-h-0 sm:h-7 px-2 rounded-lg hover:bg-[var(--bg-hover)] inline-flex items-center gap-1.5 text-xs font-mono text-[var(--text-secondary)] hover:text-[var(--text-primary)] shrink-0 transition-colors"
              >
                {advanced ? <Server size={17} className="shrink-0" /> : <span className={`w-1.5 h-1.5 rounded-full shrink-0 sm:hidden ${dotColor}`} />}
                <span className={advanced ? 'truncate' : 'hidden min-[440px]:inline max-w-[110px] sm:max-w-[150px] truncate'}>
                  {metrics.hostname}
                </span>
                <ChevronDown className="w-3.5 h-3.5 text-[var(--text-muted)] shrink-0" strokeWidth={1.5} />
              </button>

              {openMenu === 'server' && (
                <div
                  role="menu"
                  className="absolute left-0 top-11 sm:top-9 w-72 max-w-[calc(100vw-24px)] max-h-[70dvh] overflow-y-auto kidea-popover p-2 z-40 space-y-1"
                >
                  <div className="px-2 py-1 text-xs font-medium text-[var(--text-muted)] flex items-center justify-between">
                    <span>Pilih Host ({nodes.length})</span>
                    <span>{runtimeLabel}</span>
                  </div>
                  {sortedNodes.map((n) => {
                    const statusLabel =
                      n.status === 'online'
                        ? 'Terhubung'
                        : n.status === 'warning'
                        ? 'Peringatan'
                        : n.status === 'offline'
                        ? 'Terputus'
                        : 'Menunggu';
                    return (
                      <button
                        key={n.id}
                        type="button"
                        role="menuitem"
                        onClick={() => {
                          setOpenMenu(null);
                          if (n.status !== 'online') {
                            onOpenHostDiagnostics(n.id);
                          } else {
                            onNavigate(n.isLocal ? 'dashboard' : 'servers');
                          }
                        }}
                        className="w-full px-2 py-2 rounded-lg flex items-center justify-between gap-2 text-left hover:bg-[var(--bg-hover)] text-xs transition-colors"
                      >
                        <div className="min-w-0">
                          <div className="font-medium text-[var(--text-primary)] truncate">
                            {n.name}
                          </div>
                          <div className="kidea-caption truncate kidea-metric-mono">
                            {n.ipAddress} · {n.isLocal ? runtimeLabel : `Terlihat: ${n.lastSeen}`}
                          </div>
                        </div>
                        <span
                          className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs font-medium shrink-0 ${
                            n.status === 'online'
                              ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                              : n.status === 'warning'
                              ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                              : 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                          }`}
                        >
                          {statusLabel}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          {advanced && (
            <button type="button" className="advanced-runtime" onClick={() => onNavigate('network')}>
              <span className={`w-1.5 h-1.5 rounded-full ${dotColor}`} />
              {runtimeLabel}
            </button>
          )}
          {!advanced && !isDashboard && (
            <div className="hidden md:flex items-center gap-1.5 text-xs shrink-0 pl-1 border-l border-[var(--border-subtle)]">
              <button
                type="button"
                onClick={() => (onFocusDesktop ? onFocusDesktop() : onNavigate('dashboard'))}
                className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors"
              >
                <ArrowLeft className="w-3.5 h-3.5" strokeWidth={1.5} />
                <span>Beranda</span>
              </button>
              <span className="text-[var(--text-muted)]">/</span>
              <span className="font-medium text-[var(--text-primary)]">{crumb.title}</span>
            </div>
          )}
        </div>

        {/* Right: Status, Mode Switcher, Search, Theme, Wallpaper, Notifications, Clock, User/Power */}
        <div className="flex items-center gap-1 sm:gap-1.5 shrink-0 relative">
          {advanced && (
            <button type="button" onClick={() => { setOpenMenu(null); onOpenSearch(); }} className="advanced-search" aria-label="Pencarian cepat (Ctrl+K)">
              <Search size={17} />
              <span>Cari modul, aplikasi, server</span>
              <kbd>Ctrl K</kbd>
            </button>
          )}
          {!advanced && !isDashboard && (
            <button
              type="button"
              onClick={onOpenSearch}
              aria-label="Pencarian cepat (Ctrl+K)"
              title="Pencarian cepat (Ctrl+K)"
              className="min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] transition-colors"
            >
              <Search className="w-4 h-4" strokeWidth={1.5} />
            </button>
          )}

          {!advanced && (
            <>
              <button
                type="button"
                disabled={!canUseAdvanced}
                onClick={() => onChangeUiMode('advanced')}
                className="hidden md:inline-flex h-7 px-2.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-chip)] hover:bg-[var(--bg-hover)] items-center gap-1.5 text-xs font-medium text-[var(--text-primary)] shrink-0 disabled:opacity-45 transition-colors"
                title="Beralih ke Area Lanjutan (Docker, Terminal, Multi-Server)"
              >
                <span>Area Lanjutan</span>
              </button>

              <button
                type="button"
                onClick={() => onNavigate('help')}
                className="hidden sm:inline-flex items-center gap-1.5 h-7 px-2 rounded-lg bg-[var(--bg-chip)] border border-[var(--border-subtle)] text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] transition-colors"
                title={`Status: ${runtimeLabel}`}
              >
                <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${dotColor}`} />
                <span>{online ? (isPreview ? 'Preview' : 'Terhubung') : 'Offline'}</span>
              </button>
            </>
          )}

          <button
            type="button"
            onClick={onToggleTheme}
            className="theme-toggle min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] shrink-0 transition-colors"
            title={theme === 'dark' ? 'Beralih ke Tema Terang' : 'Beralih ke Tema Gelap'}
            aria-label={theme === 'dark' ? 'Beralih ke Tema Terang' : 'Beralih ke Tema Gelap'}
          >
            {theme === 'dark' ? (
              <Sun className="w-4 h-4" strokeWidth={1.5} />
            ) : (
              <Moon className="w-4 h-4" strokeWidth={1.5} />
            )}
          </button>

          <button
            ref={wallTriggerRef}
            type="button"
            onClick={() => {
              setOpenMenu(null);
              onOpenPersonalization();
            }}
            className="wallpaper-toggle max-[359px]:hidden min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] shrink-0 transition-colors"
            title="Ganti wallpaper"
            aria-label="Ganti wallpaper"
          >
            <ImageIcon className="w-4 h-4 shrink-0" strokeWidth={1.5} />
          </button>

          <button
            type="button"
            onClick={() => setOpenMenu((m) => (m === 'notif' ? null : 'notif'))}
            aria-expanded={openMenu === 'notif'}
            className="relative min-w-[40px] min-h-[40px] sm:min-w-0 sm:min-h-0 sm:w-8 sm:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] shrink-0 transition-colors"
            title="Notifikasi sistem"
            aria-label="Notifikasi sistem"
          >
            <Bell className="w-4 h-4" strokeWidth={1.5} />
            {notifCount > 0 && (
              <span className="absolute top-2 right-2 sm:top-1.5 sm:right-1.5 w-1.5 h-1.5 rounded-full bg-[var(--status-warning)]" />
            )}
          </button>

          {!advanced && <div
            aria-label="Waktu sistem"
            className="hidden sm:block px-1.5 text-xs font-mono tabular-nums text-[var(--text-primary)] shrink-0"
          >
            {clock}
          </div>}

          <button
            type="button"
            onClick={() => setOpenMenu((m) => (m === 'user' ? null : 'user'))}
            aria-expanded={openMenu === 'user'}
            className="account-toggle min-h-[40px] sm:min-h-0 sm:h-7 pl-1.5 pr-1.5 rounded-full bg-[var(--bg-elevated)] border border-[var(--border-default)] hover:bg-[var(--bg-hover)] text-[var(--text-primary)] text-xs font-medium inline-flex items-center gap-1 shrink-0 transition-colors"
            title={currentUser?.displayName || 'Menu Pengguna & Sistem'}
            aria-label="Menu pengguna dan sistem"
          >
            <span className="w-5 h-5 rounded-full bg-[var(--btn-primary-bg)] text-[var(--btn-primary-ink)] text-xs font-medium grid place-items-center">
              {initial}
            </span>
            <ChevronDown className="w-3 h-3 text-[var(--text-muted)]" strokeWidth={1.5} />
          </button>

          {/* Notifications Popover */}
          {openMenu === 'notif' && (
            <div className="absolute right-0 top-12 md:top-10 w-80 max-w-[calc(100vw-24px)] kidea-popover overflow-hidden z-40">
              <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex items-center justify-between">
                <span className="text-xs font-medium text-[var(--text-primary)]">Notifikasi</span>
                <span className="text-xs font-mono tabular-nums text-[var(--text-muted)]">
                  {notifCount} perlu tindakan
                </span>
              </div>
              <div className="max-h-72 overflow-y-auto divide-y divide-[var(--border-subtle)]">
                {warnings.length === 0 && recentAlerts.length === 0 ? (
                  <div className="p-5 text-center text-xs text-[var(--text-secondary)]">
                    Tidak ada peringatan aktif
                  </div>
                ) : (
                  <>
                    {warnings.map((w) => (
                      <button
                        key={w.id}
                        type="button"
                        onClick={() => {
                          setOpenMenu(null);
                          onOpenHostDiagnostics('node-local-hub');
                        }}
                        className="w-full px-4 py-2.5 text-left hover:bg-[var(--bg-hover)] flex items-start gap-2.5 transition-colors"
                      >
                        <AlertTriangle
                          className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5"
                          strokeWidth={1.5}
                        />
                        <div className="min-w-0">
                          <div className="text-xs font-medium text-[var(--text-primary)]">
                            {w.title}
                          </div>
                          <div className="text-xs text-[var(--text-secondary)] truncate">
                            {w.recommendedFix}
                          </div>
                        </div>
                      </button>
                    ))}
                    {recentAlerts.map((l) => (
                      <button
                        key={l.id}
                        type="button"
                        onClick={() => {
                          setOpenMenu(null);
                          onNavigate('logs');
                        }}
                        className="w-full px-4 py-2.5 text-left hover:bg-[var(--bg-hover)] flex items-start gap-2.5 transition-colors"
                      >
                        <Info
                          className="w-4 h-4 text-[var(--text-muted)] shrink-0 mt-0.5"
                          strokeWidth={1.5}
                        />
                        <div className="min-w-0">
                          <div className="text-xs font-mono text-[var(--text-primary)]">
                            [{l.level}] {l.source}
                          </div>
                          <div className="text-xs text-[var(--text-secondary)] truncate">
                            {l.message}
                          </div>
                        </div>
                      </button>
                    ))}
                  </>
                )}
              </div>
            </div>
          )}

          {/* User, Terminal, Theme & Power Menu */}
          {openMenu === 'user' && (
            <div className="absolute right-0 top-12 md:top-10 w-64 max-w-[calc(100vw-24px)] kidea-popover overflow-hidden z-40">
              <div className="px-4 py-3 border-b border-[var(--border-subtle)]">
                <div className="text-xs font-medium text-[var(--text-primary)]">
                  {currentUser?.displayName || 'Khavi'}
                </div>
                <div className="kidea-caption flex items-center gap-1.5 mt-0.5">
                  <Shield className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>
                    @{currentUser?.username || 'khavi'} · {currentUser?.role || 'admin'}
                  </span>
                </div>
              </div>

              <div className="p-2 space-y-0.5">
                <button
                  type="button"
                  onClick={(e) => {
                    const trig = e.currentTarget;
                    setOpenMenu(null);
                    onOpenWindow('files', trig);
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <FolderOpen className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>Buka Jendela Files</span>
                </button>

                <button
                  type="button"
                  onClick={(e) => {
                    const trig = e.currentTarget;
                    setOpenMenu(null);
                    onOpenWindow('settings', trig);
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <Settings className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>Pengaturan Cepat</span>
                </button>

                <button
                  type="button"
                  onClick={() => {
                    setOpenMenu(null);
                    onNavigate('users');
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <UserIcon className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>Pengguna & Izin</span>
                </button>

                <button
                  type="button"
                  onClick={() => {
                    setOpenMenu(null);
                    onToggleTheme();
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  {theme === 'dark' ? (
                    <Sun className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  ) : (
                    <Moon className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  )}
                  <span>{theme === 'dark' ? 'Beralih ke Tema Terang' : 'Beralih ke Tema Gelap'}</span>
                </button>

                <button
                  type="button"
                  disabled={!isAdmin}
                  onClick={() => {
                    setOpenMenu(null);
                    onNavigate('terminal');
                  }}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-45 disabled:cursor-not-allowed"
                >
                  <span className="inline-flex items-center gap-2">
                    <Terminal className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                    <span>Terminal</span>
                  </span>
                  {!isAdmin && <span className="kidea-caption">Khusus Admin</span>}
                </button>

                {/* Power actions governed by admin permissions, helper availability, and 2-step re-auth */}
                <div className="my-1 border-t border-[var(--border-subtle)] pt-1">
                  <div className="px-2.5 py-1 kidea-caption">Aksi Daya</div>
                  {!isAdmin ? (
                    <div className="px-2.5 py-1.5 text-xs text-[var(--text-muted)]">
                      Hanya tersedia untuk administrator
                    </div>
                  ) : powerAvailable === null ? (
                    <div className="px-2.5 py-1.5 text-xs text-[var(--text-muted)]">
                      Memeriksa layanan daya...
                    </div>
                  ) : !powerAvailable ? (
                    <div className="px-2.5 py-1.5 text-xs text-[var(--text-muted)] leading-relaxed">
                      Fitur ini hanya tersedia pada instalasi KIDEA OS
                    </div>
                  ) : (
                    <>
                      <button
                        type="button"
                        onClick={() => {
                          setOpenMenu(null);
                          setPowerError(null);
                          setPowerConfirm('restart-service');
                        }}
                        className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--status-warning)] hover:bg-[var(--status-warning-bg)]"
                      >
                        <RotateCw className="w-4 h-4" strokeWidth={1.5} />
                        <span>Restart Daemon KIDEA</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setOpenMenu(null);
                          setPowerError(null);
                          setPowerConfirm('reboot');
                        }}
                        className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--status-danger)] hover:bg-[var(--status-danger-bg)]"
                      >
                        <Power className="w-4 h-4" strokeWidth={1.5} />
                        <span>Reboot Host Server</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setOpenMenu(null);
                          setPowerError(null);
                          setPowerConfirm('shutdown');
                        }}
                        className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--status-danger)] hover:bg-[var(--status-danger-bg)]"
                      >
                        <PowerOff className="w-4 h-4" strokeWidth={1.5} />
                        <span>Matikan Host Server</span>
                      </button>
                    </>
                  )}
                </div>

                {authEnabled && (
                  <div className="border-t border-[var(--border-subtle)] pt-1">
                    <button
                      type="button"
                      onClick={() => {
                        setOpenMenu(null);
                        onLogout();
                      }}
                      className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--status-danger)] hover:bg-[var(--status-danger-bg)]"
                    >
                      <LogOut className="w-4 h-4" strokeWidth={1.5} />
                      <span>Keluar</span>
                    </button>
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      </header>

      <PowerActionDialog
        action={powerConfirm}
        hostname={metrics?.hostname}
        busy={powerBusy}
        errorMessage={powerError}
        onCancel={() => {
          if (powerBusy) return;
          setPowerConfirm(null);
          setPowerError(null);
        }}
        onConfirm={async (act, password) => {
          setPowerBusy(true);
          setPowerError(null);
          try {
            const res = await api.triggerPowerAction({
              action: act,
              password,
              unit: act === 'restart-service' ? 'kidead' : undefined,
            });
            setPowerConfirm(null);
            onToast('success', res.message);
          } catch (err) {
            setPowerError(err instanceof Error ? err.message : 'Gagal mengeksekusi aksi daya.');
          } finally {
            setPowerBusy(false);
          }
        }}
      />
    </>
  );
};
