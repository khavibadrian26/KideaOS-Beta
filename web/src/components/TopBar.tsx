// SPDX-License-Identifier: Apache-2.0

import React, { memo, useEffect, useRef, useState } from 'react';
import {
  Search,
  Bell,
  Home,
  LayoutDashboard,
  PanelLeft,
  AlertTriangle,
  Info,
  LogOut,
  User as UserIcon,
  Settings,
  Shield,
  Sun,
  Moon,
  ChevronDown,
  Palette,
  Terminal,
  Power,
  PowerOff,
  RotateCw,
  FolderOpen,
} from 'lucide-react';
import { api } from '../api';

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
  onOpenSearch: () => void;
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
  collapsed: boolean;
  onToggleCollapse: () => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
  uiMode: UiMode;
  onChangeUiMode: (mode: UiMode) => void;
  canUseAdvanced: boolean;
}

function nodePriority(status: ServerNode['status']): number {
  if (status === 'offline') return 0;
  if (status === 'warning') return 1;
  if (status === 'pending') return 2;
  return 3;
}

const TopBarImpl: React.FC<TopBarProps> = ({
  onOpenSearch,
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
        containerRef.current?.querySelector<HTMLButtonElement>('[aria-expanded="true"][data-popup]')?.focus();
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


  const warnings = diagnosis?.findings.filter((f) => f.severity !== 'info') ?? [];
  const recentAlerts = logs
    .filter((l) => l.level === 'WARN' || l.level === 'ERROR')
    .slice(-4)
    .reverse();
  const notifCount = warnings.length;
  const initial = (currentUser?.displayName || currentUser?.username || 'K')
    .trim().split(/\s+/).slice(0, 2).map(name => name[0]).join('').toUpperCase();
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

  return (
    <>
      <header ref={containerRef} className="kidea-topbar">
        <div className="horizon-identity">
          <button type="button" className="horizon-brand" onClick={() => { setOpenMenu(null); onFocusDesktop?.(); }}
            aria-label="KideaOS — Beranda Desktop">
            <KideaLogo variant="lockup" className="h-6 w-auto" />
            <KideaLogo variant="mark" className="horizon-mark w-6 h-6" />
          </button>
          {metrics && (
            <div className="horizon-host">
              <button type="button" data-popup="server" onClick={() => setOpenMenu(m => m === 'server' ? null : 'server')}
                aria-expanded={openMenu === 'server'} aria-haspopup="menu"
                title={`Pilih host · ${metrics.hostname} · ${runtimeLabel}`}
                aria-label={`Pilih host ${metrics.hostname}, ${runtimeLabel}`}>
                <span>{runtimeLabel}<ChevronDown size={13} /></span>
              </button>
              {openMenu === 'server' && (
                <div
                  role="menu"
                  className="absolute left-0 top-11 sm:top-9 w-72 max-w-[calc(100vw-24px)] max-h-[70dvh] overflow-y-auto kidea-popover p-2 z-40 space-y-1"
                >
                  <div className="px-2 py-1 text-xs font-medium text-[var(--text-muted)] flex items-center justify-between">
                    <span className="truncate">{metrics.hostname} · {nodes.length} host</span>
                    <span>{runtimeLabel}</span>
                  </div>
                  {sortedNodes.length === 0 && <p className="p-2 text-xs">Tidak ada host lain yang tersedia.</p>}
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

          {advanced && <button type="button" className="advanced-toggle" onClick={onToggleCollapse}
            aria-label={collapsed ? 'Perluas menu samping' : 'Ciutkan menu samping'}
            aria-expanded={!collapsed} aria-controls="kidea-sidebar">
            <PanelLeft size={18} />
          </button>}
        </div>
        {canUseAdvanced ? (
          <div className="horizon-modes" role="group" aria-label="Mode antarmuka">
            <button type="button" aria-pressed={!advanced} onClick={() => { setOpenMenu(null); onChangeUiMode('simple'); }}>
              <Home size={17} /> Sederhana
            </button>
            <button type="button" aria-pressed={advanced} onClick={() => { setOpenMenu(null); onChangeUiMode('advanced'); }}>
              <LayoutDashboard size={17} /> Lanjutan
            </button>
          </div>
        ) : <span className="text-xs text-[var(--text-secondary)]">{currentUser && 'Hanya baca'}</span>}
        <div className="horizon-tools">
          <button type="button" className="horizon-search" onClick={() => { setOpenMenu(null); onOpenSearch(); }}
            aria-label="Pencarian cepat (Ctrl+K)">
            <Search size={18} /><span>Cari</span><kbd>Ctrl K</kbd>
          </button>
          <button type="button" className="wallpaper-toggle" ref={wallTriggerRef} aria-label="Tampilan" title="Tampilan"
            onClick={() => { setOpenMenu(null); onOpenPersonalization(); }}>
            <Palette size={21} />
          </button>
          <button type="button" className="relative" data-popup="notif"
            onClick={() => setOpenMenu(m => m === 'notif' ? null : 'notif')}
            aria-expanded={openMenu === 'notif'} title="Notifikasi sistem" aria-label="Notifikasi sistem">
            <Bell size={21} />
            {(notifCount > 0 || recentAlerts.length > 0) && <span className="horizon-alert-dot" />}
          </button>
          <button type="button" className="account-toggle" data-popup="user"
            onClick={() => setOpenMenu(m => m === 'user' ? null : 'user')}
            aria-expanded={openMenu === 'user'} title={currentUser?.displayName || 'Menu pengguna dan sistem'}
            aria-label="Menu pengguna dan sistem">
            <span>{initial}</span>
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
                  {currentUser?.displayName || currentUser?.username || 'Pengguna lokal'}
                </div>
                <div className="kidea-caption flex items-center gap-1.5 mt-0.5">
                  <Shield className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>
                    @{currentUser?.username || 'lokal'} · {currentUser?.role || 'admin'} · {clock}
                  </span>
                </div>
              </div>

              <div className="p-2 space-y-0.5">
                <button className="horizon-menu-item" type="button" onClick={() => { setOpenMenu(null); onOpenSearch(); }}>
                  <Search size={16} /> Cari menu
                </button>
                <button className="horizon-menu-item" type="button" onClick={() => { setOpenMenu(null); onOpenPersonalization(); }}>
                  <Palette size={16} /> Tampilan
                </button>
                {isAdmin && <>
                <button
                  type="button"
                  onClick={(e) => {
                    const trig = e.currentTarget;
                    setOpenMenu(null);
                    onOpenWindow('my-files', trig);
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                >
                  <FolderOpen className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  <span>File Saya</span>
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
                  <span>Pengaturan</span>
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

                </>}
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

export const TopBar = memo(TopBarImpl);
