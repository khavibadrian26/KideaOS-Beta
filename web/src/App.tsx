// SPDX-License-Identifier: Apache-2.0

import React, { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, connectTelemetryStream, subscribeAppJob } from './api';
import type {
  AppItem,
  AppJobEvent,
  AuthStatus,
  DiagnosisReport,
  InstallRequest,
  LogEntry,
  NavPage,
  ServerNode,
  ServerSettings,
  StoreStatus,
  SystemMetrics,
  ThemeMode,
} from './types';
import { Sidebar } from './components/Sidebar';
import { TopBar } from './components/TopBar';
import { LoginView } from './components/LoginView';
import { CommandPalette } from './components/ui/CommandPalette';
import { AppInspectModal } from './components/ui/AppInspectModal';
import { PersonalizationModal } from './components/ui/PersonalizationPanel';
import { WindowManager, type WindowEntry, type WindowId } from './components/ui/WindowManager';
import { FloatingDock } from './components/ui/FloatingDock';
import { FilesWindowContent } from './components/ui/FilesWindowContent';
import { FileTransfers } from './components/ui/FileTransfers';
import { SettingsWindowContent } from './components/ui/SettingsWindowContent';
import { ErrorState, OfflineBanner } from './components/ui/StateViews';
import { DashboardSkeleton, TableSkeleton } from './components/ui/Skeleton';
import { ToastStack, type ToastMessage } from './components/ui/Toast';
import { FolderOpen, Settings as SettingsIcon } from 'lucide-react';
import {
  DEFAULT_DIM,
  DEFAULT_WALLPAPER_ID,
  STORAGE_KEYS,
  WALLPAPER_PRESETS,
  clampDim,
  loadWallpaperState,
  processCustomWallpaperFile,
  resolveActiveWallpaper,
  safeRemove,
  safeWrite,
  type WallpaperState,
} from './utils/wallpaperStore';
import {
  analyzeWallpaperImage,
  applyAdaptiveTokens,
  computeAdaptiveTokens,
  getPresetSample,
  type WallpaperSample,
} from './utils/wallpaperAdaptive';
import {
  countCompletedSetupMilestones,
  loadSetupState,
  loadUiMode,
  normalizeSetupState,
  saveSetupState,
  saveUiMode,
  type BeginnerSetupState,
  type UiMode,
} from './utils/setupStore';

// Lazy-loaded operational views for fast initial bundle
const DashboardView = lazy(() =>
  import('./components/DashboardView').then((m) => ({ default: m.DashboardView }))
);
const SimpleHomeView = lazy(() =>
  import('./components/SimpleHomeView').then((m) => ({ default: m.SimpleHomeView }))
);
const SetupWizardView = lazy(() =>
  import('./components/SetupWizardView').then((m) => ({ default: m.SetupWizardView }))
);
const MyFilesView = lazy(() =>
  import('./components/MyFilesView').then((m) => ({ default: m.MyFilesView }))
);
const SharingView = lazy(() =>
  import('./components/SharingView').then((m) => ({ default: m.SharingView }))
);
const HelpView = lazy(() =>
  import('./components/HelpView').then((m) => ({ default: m.HelpView }))
);
const ActivityView = lazy(() =>
  import('./components/ActivityView').then((m) => ({ default: m.ActivityView }))
);
const ServersView = lazy(() =>
  import('./components/ServersView').then((m) => ({ default: m.ServersView }))
);
const StorageView = lazy(() =>
  import('./components/StorageView').then((m) => ({ default: m.StorageView }))
);
const NetworkView = lazy(() =>
  import('./components/NetworkView').then((m) => ({ default: m.NetworkView }))
);
const ContainersView = lazy(() =>
  import('./components/ContainersView').then((m) => ({ default: m.ContainersView }))
);
const ApplicationsView = lazy(() =>
  import('./components/ApplicationsView').then((m) => ({ default: m.ApplicationsView }))
);
const BackupsView = lazy(() =>
  import('./components/BackupsView').then((m) => ({ default: m.BackupsView }))
);
const MonitoringView = lazy(() =>
  import('./components/MonitoringView').then((m) => ({ default: m.MonitoringView }))
);
const LogsView = lazy(() =>
  import('./components/LogsView').then((m) => ({ default: m.LogsView }))
);
const DiagnosticsView = lazy(() =>
  import('./components/DiagnosticsView').then((m) => ({ default: m.DiagnosticsView }))
);
const UsersView = lazy(() =>
  import('./components/UsersView').then((m) => ({ default: m.UsersView }))
);
const TerminalView = lazy(() =>
  import('./components/TerminalView').then((m) => ({ default: m.TerminalView }))
);
const SettingsView = lazy(() =>
  import('./components/SettingsView').then((m) => ({ default: m.SettingsView }))
);

const DEFAULT_SETTINGS: ServerSettings = {
  serverName: 'KIDEA Server',
  theme: 'dark',
  sidebarCollapsed: false,
  compactTables: false,
  showOperationalHints: true,
};

export function App() {
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [settings, setSettings] = useState<ServerSettings>(DEFAULT_SETTINGS);
  const collapsed = settings.sidebarCollapsed;
  const [mobileOpen, setMobileOpen] = useState(false);
  const [activePage, setActivePage] = useState<NavPage>('dashboard');

  const [metrics, setMetrics] = useState<SystemMetrics | null>(null);
  const [apps, setApps] = useState<AppItem[]>([]);
  const [storeStatus, setStoreStatus] = useState<StoreStatus | null>(null);
  const [hostArch, setHostArch] = useState<string>('');
  const [appDataDir, setAppDataDir] = useState<string>('/DATA/AppData');
  const [dockerAvailable, setDockerAvailable] = useState(false);
  const [activeJobs, setActiveJobs] = useState<
    Record<string, { event: AppJobEvent | null; lines: string[] }>
  >({});
  const jobUnsubsRef = useRef<Map<string, () => void>>(new Map());
  const [nodes, setNodes] = useState<ServerNode[]>([]);
  const [enrollCommand, setEnrollCommand] = useState('');
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [diagnosis, setDiagnosis] = useState<DiagnosisReport | null>(null);

  const [busyAppId, setBusyAppId] = useState<string | null>(null);
  const [dashboardSearch, setDashboardSearch] = useState('');
  const [online, setOnline] = useState(true);
  const [lastTelemetryAt, setLastTelemetryAt] = useState<number>(() => Date.now());
  const [initError, setInitError] = useState<string | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [personalizationOpen, setPersonalizationOpen] = useState(false);
  const [wallpaperState, setWallpaperState] = useState<WallpaperState>(() => loadWallpaperState());
  const [wallSample, setWallSample] = useState<WallpaperSample>(() =>
    getPresetSample(loadWallpaperState().wallId)
  );
  const wallTriggerRef = useRef<HTMLButtonElement>(null);
  const [openWindows, setOpenWindows] = useState<WindowId[]>([]);
  const [minimizedWindows, setMinimizedWindows] = useState<WindowId[]>([]);
  const [activeWindow, setActiveWindow] = useState<WindowId | null>(null);
  const windowTriggerMap = useRef<Partial<Record<WindowId, HTMLElement | null>>>({});
  const [selectedDiagHostId, setSelectedDiagHostId] = useState<string | null>(null);
  const [preferredMode, setPreferredMode] = useState<UiMode>(() => loadUiMode());
  const [setupState, setSetupState] = useState<BeginnerSetupState>(() => loadSetupState());
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [inspectState, setInspectState] = useState<{ app: AppItem | null; tab: 'logs' | 'compose' }>({
    app: null,
    tab: 'logs',
  });

  // Keep theme attribute synchronized on root HTML element
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', settings.theme);
  }, [settings.theme]);

  const activeWallpaper = resolveActiveWallpaper(wallpaperState);

  // Sample active wallpaper luminance & dominant hue for adaptive contrast
  useEffect(() => {
    let active = true;
    setWallSample(getPresetSample(activeWallpaper.id));
    analyzeWallpaperImage(activeWallpaper.src).then((sampled) => {
      if (active) setWallSample(sampled);
    });
    return () => {
      active = false;
    };
  }, [activeWallpaper.id, activeWallpaper.src]);

  const adaptiveTokens = useMemo(
    () => computeAdaptiveTokens(wallSample, settings.theme, wallpaperState.dim),
    [wallSample, settings.theme, wallpaperState.dim]
  );

  // Apply computed WCAG-checked surface, scrim, text, and accent tokens
  useEffect(() => {
    document.documentElement.style.setProperty('--wall-opacity', String(wallpaperState.dim / 100));
    applyAdaptiveTokens(document.documentElement, adaptiveTokens);
  }, [adaptiveTokens, wallpaperState.dim]);

  const pushToast = useCallback((level: ToastMessage['level'], text: string) => {
    const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
    setToasts((prev) => [...prev.slice(-3), { id, level, text }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3800);
  }, []);

  const refreshAuthAndData = useCallback(async () => {
    try {
      const authStatus = await api.getAuthStatus();
      setAuth(authStatus);
      if (authStatus.authEnabled && !authStatus.authenticated) {
        setInitError(null);
        return;
      }

      if (authStatus.currentUser?.role === 'viewer') {
        setMetrics(await api.getMetrics());
        setOnline(true);
        setInitError(null);
        return;
      }
      const [cfg, m, a, f, l, d, srvSetup] = await Promise.all([
        api.getSettings(),
        api.getMetrics(),
        api.getApps(),
        api.getFleetNodes(),
        api.getLogs(),
        api.diagnose(),
        api.getSetupState().catch(() => null),
      ]);
      setSettings(cfg);
      setMetrics(m);
      setApps(a.apps);
      setStoreStatus(a.store ?? null);
      if (a.hostArch) setHostArch(a.hostArch);
      if (a.appDataDir) setAppDataDir(a.appDataDir);
      setDockerAvailable(a.dockerAvailable);
      setNodes(f.nodes);
      setEnrollCommand(f.enrollCommand);
      setLogs(l);
      setDiagnosis(d);
      if (srvSetup) {
        if (srvSetup.state) {
          const normalized = normalizeSetupState(srvSetup.state);
          setSetupState(normalized);
          saveSetupState(normalized);
        } else {
          const local = loadSetupState();
          if (
            local.shareCreated ||
            local.deviceChecked ||
            local.currentStep > 1 ||
            Boolean(local.ownerAccountUsername)
          ) {
            api.saveSetupState(local).catch(() => {});
          }
        }
      }
      setOnline(true);
      setLastTelemetryAt(Date.now());
      setInitError(null);
    } catch (e) {
      setInitError(e instanceof Error ? e.message : 'Failed to connect to KIDEA daemon');
    }
  }, []);

  useEffect(() => {
    refreshAuthAndData();
  }, [refreshAuthAndData]);

  useEffect(() => {
    if (!auth || (auth.authEnabled && !auth.authenticated)) return;
    const disconnect = connectTelemetryStream(
      (payload) => {
        setMetrics(payload.metrics);
        setLogs(payload.logs);
        setLastTelemetryAt(Date.now());
      },
      (isOnline) => setOnline(isOnline)
    );
    return disconnect;
  }, [auth]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setMobileOpen(false);
        setPaletteOpen((v) => !v);
        return;
      }
      if (e.key === '/') {
        const target = e.target as HTMLElement | null;
        const tag = target?.tagName;
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable) {
          return;
        }
        e.preventDefault();
        setMobileOpen(false);
        setPaletteOpen(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    return () => {
      jobUnsubsRef.current.forEach((unsub) => unsub());
      jobUnsubsRef.current.clear();
    };
  }, []);

  const refreshAppsState = useCallback(async () => {
    const [a, d, l] = await Promise.all([api.getApps(), api.diagnose(), api.getLogs()]);
    setApps(a.apps);
    setStoreStatus(a.store ?? null);
    if (a.hostArch) setHostArch(a.hostArch);
    if (a.appDataDir) setAppDataDir(a.appDataDir);
    setDockerAvailable(a.dockerAvailable);
    setDiagnosis(d);
    setLogs(l);
  }, []);

  const trackAppJob = useCallback(
    (jobId: string, appId: string) => {
      const prevUnsub = jobUnsubsRef.current.get(appId);
      if (prevUnsub) prevUnsub();

      const unsub = subscribeAppJob(
        jobId,
        (ev) => {
          setActiveJobs((prev) => {
            const cur = prev[appId] ?? { event: null, lines: [] };
            const nextLines = ev.line ? [...cur.lines.slice(-79), ev.line] : cur.lines;
            return { ...prev, [appId]: { event: ev, lines: nextLines } };
          });
          if (ev.status === 'done') {
            jobUnsubsRef.current.delete(appId);
            refreshAppsState().catch(() => {});
            pushToast('success', ev.message || 'Operasi aplikasi selesai.');
            window.setTimeout(() => {
              setActiveJobs((prev) => {
                if (prev[appId]?.event?.jobId !== jobId) return prev;
                const copy = { ...prev };
                delete copy[appId];
                return copy;
              });
            }, 3500);
          } else if (ev.status === 'error') {
            jobUnsubsRef.current.delete(appId);
            refreshAppsState().catch(() => {});
            pushToast('error', ev.error || ev.message || 'Operasi aplikasi gagal.');
          }
        },
        (errMsg) => {
          jobUnsubsRef.current.delete(appId);
          pushToast('error', errMsg);
        }
      );
      jobUnsubsRef.current.set(appId, unsub);
    },
    [pushToast, refreshAppsState]
  );

  const handleStartInstallJob = useCallback(
    async (req: InstallRequest) => {
      const res = await api.installAppJob(req);
      trackAppJob(res.jobId, req.id);
    },
    [trackAppJob]
  );

  const handleUpdateAppJob = useCallback(
    async (id: string) => {
      const res = await api.updateAppJob(id);
      trackAppJob(res.jobId, id);
    },
    [trackAppJob]
  );

  const handleUninstallAppJob = useCallback(
    async (id: string, deleteData: boolean) => {
      const res = await api.uninstallAppJob(id, deleteData);
      trackAppJob(res.jobId, id);
    },
    [trackAppJob]
  );

  const handleSyncStore = useCallback(async () => {
    const res = await api.syncAppStore(true);
    setStoreStatus(res.store);
    await refreshAppsState();
    pushToast('success', `Kidea Official Store disinkronkan (${res.appCount} aplikasi).`);
  }, [pushToast, refreshAppsState]);

  const handleAppAction = async (id: string, action: string, deleteData = false) => {
    setBusyAppId(id);
    try {
      await api.appAction(id, action, deleteData);
      await refreshAppsState();
    } finally {
      setBusyAppId(null);
    }
  };

  const handleLogout = async () => {
    await api.logout();
    refreshAuthAndData();
  };

  const handleToggleSidebar = () => {
    const next = { ...settings, sidebarCollapsed: !collapsed };
    setSettings(next);
    api.updateSettings(next).catch(() => pushToast('error', 'Ukuran menu hanya berlaku untuk sesi ini.'));
  };

  const handleToggleTheme = () => {
    const nextTheme: ThemeMode = settings.theme === 'dark' ? 'light' : 'dark';
    const next = { ...settings, theme: nextTheme };
    setSettings(next);
    api.updateSettings(next).catch(() => pushToast('error', 'Tema hanya berlaku untuk sesi ini.'));
  };

  const handleNavigate = useCallback((page: NavPage) => {
    setActivePage(page);
    setActiveWindow(null);
    window.scrollTo({ top: 0, behavior: 'instant' });
    if (page !== 'dashboard') {
      setDashboardSearch('');
    }
  }, []);

  const handleFocusDesktop = useCallback(() => {
    handleNavigate('dashboard');
    setMinimizedWindows(openWindows);
  }, [openWindows, handleNavigate]);

  const handleOpenWindow = useCallback((id: WindowId, trigger?: HTMLElement | null) => {
    if (trigger) {
      windowTriggerMap.current[id] = trigger;
    }
    setOpenWindows((prev) => (prev.includes(id) ? prev : [...prev, id]));
    setMinimizedWindows((prev) => prev.filter((x) => x !== id));
    setActiveWindow(id);
  }, []);

  const handleCloseWindow = useCallback((id: WindowId) => {
    setOpenWindows((prev) => prev.filter((x) => x !== id));
    setMinimizedWindows((prev) => prev.filter((x) => x !== id));
    setActiveWindow((cur) => (cur === id ? null : cur));
  }, []);

  const handleMinimizeWindow = (id: WindowId) => {
    setMinimizedWindows(prev => prev.includes(id) ? prev : [...prev, id]);
    setActiveWindow(current => current === id ? null : current);
  };

  const handleOpenHostDiagnostics = useCallback((hostId: string) => {
    setSelectedDiagHostId(hostId);
    handleNavigate('diagnostics');
  }, [handleNavigate]);

  const handleUpdateSetup = useCallback((next: BeginnerSetupState) => {
    setSetupState(next);
    saveSetupState(next);
    api.saveSetupState(next).catch(() => {});
  }, []);

  const canUseAdvanced = !auth?.authEnabled || auth.currentUser?.role === 'admin';
  const uiMode = canUseAdvanced ? preferredMode : 'simple';

  const handleChangeUiMode = useCallback(
    (nextMode: UiMode) => {
      if (nextMode === 'advanced' && !canUseAdvanced) {
        pushToast('error', 'Mode Lanjutan hanya tersedia untuk akun Pemilik/Admin.');
        return;
      }
      setPreferredMode(nextMode);
      setDashboardSearch('');
      setMobileOpen(false);
      saveUiMode(nextMode);
      handleFocusDesktop();
    },
    [canUseAdvanced, pushToast, handleFocusDesktop]
  );

  const setupProgressText = `${countCompletedSetupMilestones(setupState)}/5`;

  const handleUpdateCompose = useCallback(async (id: string, composeYaml: string) => {
    await api.updateAppCompose(id, composeYaml);
    const [a, d] = await Promise.all([api.getApps(), api.diagnose()]);
    setApps(a.apps);
    setDiagnosis(d);
  }, []);

  const handleSelectPresetWallpaper = useCallback((id: string) => {
    const preset = WALLPAPER_PRESETS.find((p) => p.id === id) ?? WALLPAPER_PRESETS[0];
    const persisted = safeWrite(STORAGE_KEYS.id, preset.id);
    setWallpaperState((prev) => ({
      ...prev,
      wallId: preset.id,
      storageWarning: !persisted,
      statusMessage: persisted
        ? `${preset.name} aktif dan pilihan tersimpan.`
        : `${preset.name} aktif untuk sesi ini. Browser tidak mengizinkan penyimpanan lokal.`,
    }));
  }, []);

  const handleDimChange = useCallback((rawDim: number) => {
    const nextDim = clampDim(rawDim);
    const persisted = safeWrite(STORAGE_KEYS.dim, String(nextDim));
    setWallpaperState((prev) => ({
      ...prev,
      dim: nextDim,
      storageWarning: !persisted ? true : prev.storageWarning,
      statusMessage: persisted
        ? prev.statusMessage
        : 'Tingkat redup berubah untuk sesi ini (penyimpanan browser penuh).',
    }));
  }, []);

  const handlePickCustomPhoto = useCallback(async (file: File) => {
    const res = await processCustomWallpaperFile(file);
    if (!res.ok || !res.dataUrl) {
      setWallpaperState((prev) => ({
        ...prev,
        storageWarning: true,
        statusMessage: res.message,
      }));
      return;
    }
    setWallpaperState((prev) => ({
      ...prev,
      wallId: 'custom',
      customPhoto: res.dataUrl!,
      storageWarning: !res.persisted,
      statusMessage: res.message,
    }));
  }, []);

  const handleResetWallpaper = useCallback(() => {
    safeRemove(STORAGE_KEYS.photo);
    const idSaved = safeWrite(STORAGE_KEYS.id, DEFAULT_WALLPAPER_ID);
    const dimSaved = safeWrite(STORAGE_KEYS.dim, String(DEFAULT_DIM));
    const def = WALLPAPER_PRESETS[0];
    setWallpaperState({
      wallId: def.id,
      customPhoto: null,
      dim: DEFAULT_DIM,
      storageWarning: !(idSaved && dimSaved),
      statusMessage:
        idSaved && dimSaved
          ? `Reset ke ${def.name} (${DEFAULT_DIM}%) selesai.`
          : `Reset ke ${def.name} aktif untuk sesi ini.`,
    });
  }, []);

  const warningCount = diagnosis?.findings.filter((f) => f.severity !== 'info').length ?? 0;

  const globalWallpaperLayers = (
    <>
      <div
        id="desktop-wall"
        aria-hidden="true"
        data-wallpaper={activeWallpaper.id}
        className="kidea-desktop-wall"
        style={{
          backgroundImage: `url("${activeWallpaper.src}")`,
          backgroundPosition: activeWallpaper.position,
        }}
      />
      <div id="desktop-tint" aria-hidden="true" className="kidea-desktop-tint" />
    </>
  );

  if (auth && auth.authEnabled && !auth.authenticated) {
    return (
      <>
        {globalWallpaperLayers}
        <LoginView setup={auth.setupRequired} serverName={settings.serverName} onSuccess={refreshAuthAndData} />
        <ToastStack toasts={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
      </>
    );
  }

  const isViewerOnly = Boolean(auth?.authEnabled && auth.currentUser?.role === 'viewer');
  const isAdmin = !isViewerOnly;

  const floatingWindows: WindowEntry[] = metrics
    ? [
        {
          id: 'files',
          title: 'Files — Penyimpanan NAS',
          icon: FolderOpen,
          content: isViewerOnly ? <p className="p-5 text-sm">Akses berkas memerlukan akun administrator.</p> : (
            <FilesWindowContent
              readOnly={isViewerOnly}
              onToast={pushToast}
              onOpenFullStorage={() => {
                handleCloseWindow('files');
                handleNavigate('storage');
              }}
            />
          ),
        },
        {
          id: 'settings',
          title: 'Pengaturan KIDEA',
          icon: SettingsIcon,
          content: (
            <SettingsWindowContent
              settings={settings}
              metrics={metrics}
              onUpdateSettings={setSettings}
              onToast={pushToast}
              wallpaperState={wallpaperState}
              adaptiveToneLabel={adaptiveTokens.toneLabel}
              onSelectPresetWallpaper={handleSelectPresetWallpaper}
              onDimChange={handleDimChange}
              onPickCustomPhoto={handlePickCustomPhoto}
              onResetWallpaper={handleResetWallpaper}
              onOpenFullStorage={() => {
                handleCloseWindow('settings');
                handleNavigate('storage');
              }}
              onOpenFullNetwork={() => {
                handleCloseWindow('settings');
                handleNavigate('network');
              }}
            />
          ),
        },
      ]
    : [];

  return (
    <FileTransfers>
      {uiMode === 'simple' && globalWallpaperLayers}
      <div
        className="relative z-10 min-h-screen text-[var(--text-primary)] flex flex-col overflow-x-clip"
        data-mode={uiMode}
        data-collapsed={collapsed}
      >
        <a href="#main-content" className="kidea-skip-link">
          Lewati navigasi
        </a>

        <Sidebar
          activePage={activePage}
          onNavigate={handleNavigate}
          mobileOpen={mobileOpen}
          onCloseMobile={() => setMobileOpen(false)}
          serverName={settings.serverName}
          metrics={metrics}
          warningCount={warningCount}
          online={online}
          uiMode={uiMode}
          onChangeUiMode={handleChangeUiMode}
          canUseAdvanced={canUseAdvanced}
          setupProgressText={setupProgressText}
        />

        <TopBar
          activePage={activePage}
          onOpenSearch={() => setPaletteOpen(true)}
          onOpenMobileMenu={() => setMobileOpen(true)}
          onFocusDesktop={handleFocusDesktop}
          onOpenPersonalization={() => setPersonalizationOpen(true)}
          onOpenWindow={handleOpenWindow}
          onOpenHostDiagnostics={handleOpenHostDiagnostics}
          wallTriggerRef={wallTriggerRef}
          onNavigate={handleNavigate}
          metrics={metrics}
          nodes={nodes}
          diagnosis={diagnosis}
          logs={logs}
          currentUser={auth?.currentUser}
          authEnabled={Boolean(auth?.authEnabled)}
          onLogout={handleLogout}
          theme={settings.theme}
          onToggleTheme={handleToggleTheme}
          online={online}
          mobileOpen={mobileOpen}
          collapsed={collapsed}
          onToggleCollapse={handleToggleSidebar}
          onToast={pushToast}
          uiMode={uiMode}
          onChangeUiMode={handleChangeUiMode}
          canUseAdvanced={canUseAdvanced}
        />

        {!online && activePage !== 'dashboard' && <OfflineBanner onRetry={refreshAuthAndData} />}

        <main id="main-content" className={uiMode === 'simple' ? 'flex-1 relative z-10 kidea-enter' : 'flex-1'}>
          {initError && !metrics ? (
            <div className="p-6">
              <ErrorState message={initError} onRetry={refreshAuthAndData} />
            </div>
          ) : !metrics ? (
            <DashboardSkeleton />
          ) : (
            <Suspense
              fallback={
                <div className="p-5">
                  <TableSkeleton />
                </div>
              }
            >
              {activePage === 'dashboard' &&
                (uiMode === 'simple' ? (
                  <SimpleHomeView
                    serverName={settings.serverName}
                    metrics={metrics}
                    online={online}
                    currentUser={auth?.currentUser}
                    canUseAdvanced={canUseAdvanced}
                    setupState={setupState}
                    searchQuery={dashboardSearch}
                    onSearchChange={setDashboardSearch}
                    onOpenSearch={() => setPaletteOpen(true)}
                    onNavigate={handleNavigate}
                    onOpenWindow={handleOpenWindow}
                    onSwitchToAdvanced={() => handleChangeUiMode('advanced')}
                    onRetryConnection={refreshAuthAndData}
                  />
                ) : (
                  <DashboardView
                    wallpaper={activeWallpaper}
                    metrics={metrics}
                    apps={apps}
                    nodes={nodes}
                    logs={logs}
                    diagnosis={diagnosis}
                    currentUser={auth?.currentUser}
                    online={online}
                    dockerAvailable={dockerAvailable}
                    lastTelemetryAt={lastTelemetryAt}
                    activeJobs={activeJobs}
                    onRetryConnection={refreshAuthAndData}
                    onToast={pushToast}
                    onAppAction={handleAppAction}
                    onUpdateAppJob={handleUpdateAppJob}
                    onUninstallAppJob={handleUninstallAppJob}
                    onNavigate={handleNavigate}
                    onOpenWindow={handleOpenWindow}
                    onOpenHostDiagnostics={handleOpenHostDiagnostics}
                    onInspectApp={(app, tab) => setInspectState({ app, tab })}
                    busyAppId={busyAppId}
                  />
                ))}

                {activePage === 'setup' && (
                  <SetupWizardView
                    metrics={metrics}
                    online={online}
                    authEnabled={Boolean(auth?.authEnabled)}
                    currentUser={auth?.currentUser}
                    setupState={setupState}
                    onUpdateSetup={handleUpdateSetup}
                    onAuthChanged={refreshAuthAndData}
                    onNavigate={handleNavigate}
                    onOpenWindow={handleOpenWindow}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'my-files' && isViewerOnly && (
                  <p className="p-5 text-sm">Akses berkas memerlukan akun administrator.</p>
                )}
                {activePage === 'my-files' && !isViewerOnly && (
                  <MyFilesView
                    readOnly={isViewerOnly}
                    setupState={setupState}
                    onNavigate={handleNavigate}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'sharing' && (
                  <SharingView
                    metrics={metrics}
                    setupState={setupState}
                    onUpdateSetup={handleUpdateSetup}
                    onNavigate={handleNavigate}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'help' && (
                  <HelpView metrics={metrics} onNavigate={handleNavigate} />
                )}

                {activePage === 'activity' && <ActivityView logs={logs} />}

                {activePage === 'servers' && (
                  <ServersView
                    nodes={nodes}
                    enrollCommand={enrollCommand}
                    compact={settings.compactTables}
                    authEnabled={Boolean(auth?.authEnabled)}
                    currentUser={auth?.currentUser}
                    onRefresh={refreshAuthAndData}
                    onOpenHostDiagnostics={handleOpenHostDiagnostics}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'storage' && (
                  <StorageView compact={settings.compactTables} onToast={pushToast} readOnly={isViewerOnly} />
                )}

                {activePage === 'network' && (
                  <NetworkView
                    metrics={metrics}
                    apps={apps}
                    compact={settings.compactTables}
                  />
                )}

                {activePage === 'containers' && (
                  <ContainersView
                    apps={apps}
                    dockerAvailable={dockerAvailable}
                    compact={settings.compactTables}
                    onAppAction={handleAppAction}
                    onUpdateAppJob={handleUpdateAppJob}
                    onUninstallAppJob={handleUninstallAppJob}
                    onInspectApp={(app, tab) => setInspectState({ app, tab })}
                    onNavigate={handleNavigate}
                    busyAppId={busyAppId}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'applications' && (
                  <ApplicationsView
                    apps={apps}
                    metrics={metrics}
                    storeStatus={storeStatus}
                    hostArch={hostArch}
                    appDataDir={appDataDir}
                    dockerAvailable={dockerAvailable}
                    compact={settings.compactTables}
                    activeJobs={activeJobs}
                    onStartInstallJob={handleStartInstallJob}
                    onUpdateAppJob={handleUpdateAppJob}
                    onUninstallAppJob={handleUninstallAppJob}
                    onSyncStore={handleSyncStore}
                    onTrackJob={trackAppJob}
                    onRefreshApps={refreshAppsState}
                    onInspectApp={(app, tab) => setInspectState({ app, tab })}
                    busyAppId={busyAppId}
                    setupCompleted={Boolean(setupState.sampleFileCreatedLocally && setupState.restoreTested)}
                    onNavigate={handleNavigate}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'backups' && (
                  <BackupsView
                    compact={settings.compactTables}
                    metrics={metrics}
                    setupState={setupState}
                    onUpdateSetup={handleUpdateSetup}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'monitoring' && <MonitoringView metrics={metrics} />}

                {activePage === 'logs' && (
                  <LogsView logs={logs} compact={settings.compactTables} />
                )}

                {activePage === 'diagnostics' && (
                  <DiagnosticsView
                    diagnosis={diagnosis}
                    metrics={metrics}
                    nodes={nodes}
                    online={online}
                    selectedHostId={selectedDiagHostId}
                    onSelectHostId={setSelectedDiagHostId}
                    onNavigate={handleNavigate}
                    onRefreshAll={refreshAuthAndData}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'users' && (
                  <UsersView
                    authEnabled={Boolean(auth?.authEnabled)}
                    compact={settings.compactTables}
                    setupState={setupState}
                    onUpdateSetup={handleUpdateSetup}
                    onAuthChanged={refreshAuthAndData}
                    onToast={pushToast}
                  />
                )}

                {activePage === 'terminal' && (
                  <TerminalView onRefreshLogs={refreshAuthAndData} onToast={pushToast} />
                )}

                {activePage === 'settings' && (
                  <SettingsView
                    settings={settings}
                    metrics={metrics}
                    onUpdate={setSettings}
                    onToast={pushToast}
                    wallpaperState={wallpaperState}
                    adaptiveToneLabel={adaptiveTokens.toneLabel}
                    onSelectPresetWallpaper={handleSelectPresetWallpaper}
                    onDimChange={handleDimChange}
                    onPickCustomPhoto={handlePickCustomPhoto}
                    onResetWallpaper={handleResetWallpaper}
                  />
                )}
              </Suspense>
            )}
        </main>

        <FloatingDock
          activePage={activePage}
          uiMode={uiMode}
          isAdmin={isAdmin}
          isViewerOnly={isViewerOnly}
          openWindows={openWindows}
          minimizedWindows={minimizedWindows}
          activeWindow={activeWindow}
          onFocusDesktop={handleFocusDesktop}
          onNavigate={page => {
            setMinimizedWindows(openWindows);
            handleNavigate(page);
          }}
          onOpenWindow={(id, trigger) => {
            if (activeWindow === id) handleMinimizeWindow(id);
            else handleOpenWindow(id, trigger);
          }}
          drawerOpen={mobileOpen}
          onOpenDrawer={() => setMobileOpen(true)}
        />

        <WindowManager
          windows={floatingWindows}
          openIds={openWindows}
          minimizedIds={minimizedWindows}
          activeId={activeWindow}
          onFocus={(id) => setActiveWindow(id)}
          onMinimize={handleMinimizeWindow}
          onRestore={(id) => {
            setMinimizedWindows((prev) => prev.filter((x) => x !== id));
            setActiveWindow(id);
          }}
          onClose={handleCloseWindow}
          lastTriggerMap={windowTriggerMap}
        />

        <PersonalizationModal
          open={personalizationOpen}
          onClose={() => setPersonalizationOpen(false)}
          triggerRef={wallTriggerRef}
          state={wallpaperState}
          adaptiveToneLabel={adaptiveTokens.toneLabel}
          onSelectPreset={handleSelectPresetWallpaper}
          onDimChange={handleDimChange}
          onPickCustomPhoto={handlePickCustomPhoto}
          onReset={handleResetWallpaper}
        />

        <CommandPalette
          open={paletteOpen}
          onClose={() => setPaletteOpen(false)}
          onNavigate={handleNavigate}
          onToggleTheme={handleToggleTheme}
          onOpenPersonalization={() => setPersonalizationOpen(true)}
          apps={apps}
          nodes={nodes}
        />

        <AppInspectModal
          app={inspectState.app}
          initialTab={inspectState.tab}
          onClose={() => setInspectState({ app: null, tab: 'logs' })}
          onSaved={refreshAppsState}
          onRedeployJob={(jobId, appId) => trackAppJob(jobId, appId)}
        />

        <ToastStack
          toasts={toasts}
          onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
        />
      </div>
    </FileTransfers>
  );
}

export default App;
