// SPDX-License-Identifier: Apache-2.0

import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, connectTelemetryStream, subscribeAppJob } from './api';
import type {
  AppItem,
  AppJobEvent,
  AuthStatus,
  DiagnosisReport,
  FleetEnrollCommands,
  FleetEvent,
  InstallRequest,
  LogEntry,
  NavPage,
  ServerNode,
  ServerSettings,
  StoreStatus,
  StorageOverview,
  SystemMetrics,
  ThemeMode,
  UserRole,
} from './types';
import { Sidebar } from './components/Sidebar';
import { TopBar } from './components/TopBar';
import { WindowManager, type WindowEntry, type WindowId, type WindowOrigin } from './components/ui/WindowManager';
import { LiveWallpaper } from './components/ui/LiveWallpaper';
import { FloatingDock } from './components/ui/FloatingDock';
import { FileTransfers } from './components/ui/FileTransfers';
import { ErrorBoundary } from './components/ui/ErrorBoundary';
import { ErrorState, OfflineBanner } from './components/ui/StateViews';
import { DashboardSkeleton, TableSkeleton } from './components/ui/Skeleton';
import { ToastStack, type ToastMessage } from './components/ui/Toast';
import {
  Activity,
  Archive,
  Box,
  Compass,
  FolderOpen,
  HardDrive,
  HelpCircle,
  LayoutGrid,
  LineChart,
  Network,
  Palette,
  ScrollText,
  Server,
  Settings as SettingsIcon,
  Share2,
  Stethoscope,
  Terminal,
  Users,
} from 'lucide-react';
import {
  DEFAULT_DIM,
  DEFAULT_LIVE_WALLPAPER,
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
  getSetupProgress,
  DEFAULT_SETUP_STATE,
  loadSetupState,
  loadUiMode,
  normalizeSetupState,
  saveSetupState,
  saveUiMode,
  type BeginnerSetupState,
  type UiMode,
} from './utils/setupStore';

import { canVisit, readLocation, writeLocation } from './utils/horizonNavigation';
import { isPreviewRuntime } from './utils/runtimeMode';
import { setDisplayPreference, useDisplayPreferences } from './utils/displayPreferences';

// Lazy-loaded operational views & modals for fast initial bundle
const LoginView = lazy(() =>
  import('./components/LoginView').then((m) => ({ default: m.LoginView }))
);
const CommandPalette = lazy(() =>
  import('./components/ui/CommandPalette').then((m) => ({ default: m.CommandPalette }))
);
const AppInspectModal = lazy(() =>
  import('./components/ui/AppInspectModal').then((m) => ({ default: m.AppInspectModal }))
);
const AppearanceControls = lazy(() =>
  import('./components/ui/PersonalizationPanel').then((m) => ({ default: m.AppearanceControls }))
);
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
  const toastTimersRef = useRef<Map<string, number>>(new Map());
  const jobCleanupTimersRef = useRef<Map<string, number>>(new Map());
  const [nodes, setNodes] = useState<ServerNode[]>([]);
  const [enrollCommand, setEnrollCommand] = useState('');
  const [enrollCommands, setEnrollCommands] = useState<FleetEnrollCommands | undefined>(undefined);
  const [fleetEvents, setFleetEvents] = useState<FleetEvent[]>([]);
  const [fleetHeartbeatSec, setFleetHeartbeatSec] = useState(15);
  const [fleetOfflineSec, setFleetOfflineSec] = useState(45);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [diagnosis, setDiagnosis] = useState<DiagnosisReport | null>(null);

  const [busyAppId, setBusyAppId] = useState<string | null>(null);
  const [catalogError, setCatalogError] = useState(false);
  const [overview, setOverview] = useState<StorageOverview | null>(null);
  const [online, setOnline] = useState(true);
  const [lastTelemetryAt, setLastTelemetryAt] = useState<number>(() => Date.now());
  const [initError, setInitError] = useState<string | null>(null);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [wallpaperState, setWallpaperState] = useState<WallpaperState>(() => loadWallpaperState());
  const [wallSample, setWallSample] = useState<WallpaperSample>(() =>
    getPresetSample(loadWallpaperState().wallId)
  );
  const wallTriggerRef = useRef<HTMLButtonElement>(null);
  const [desktopCovered, setDesktopCovered] = useState(false);
  const [activeWindow, setActiveWindow] = useState<WindowId | null>(null);
  const windowTriggerMap = useRef<Partial<Record<WindowId, HTMLElement | null>>>({});
  const windowOriginMap = useRef<Partial<Record<WindowId, WindowOrigin>>>({});
  const lastOriginRef = useRef<WindowOrigin | null>(null);
  const [viewportW, setViewportW] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth : 1440
  );
  const [selectedDiagHostId, setSelectedDiagHostId] = useState<string | null>(null);
  const [preferredMode, setPreferredMode] = useState<UiMode>(() => loadUiMode());
  const [setupState, setSetupState] = useState<BeginnerSetupState>(DEFAULT_SETUP_STATE);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [inspectState, setInspectState] = useState<{ app: AppItem | null; tab: 'logs' | 'compose' }>({
    app: null,
    tab: 'logs',
  });

  const hasMetrics = metrics !== null;
  const sessionReady = !!auth && (!auth.authEnabled || auth.authenticated);
  const isAdmin = sessionReady && (!auth?.authEnabled || auth.currentUser?.role === 'admin');
  const userRole: UserRole = isAdmin ? 'admin' : auth?.currentUser?.role === 'member' ? 'member' : 'viewer';
  const isMember = userRole === 'member';
  const isViewerOnly = !isAdmin;
  const canUseAdvanced = isAdmin;
  const uiMode = isAdmin ? preferredMode : 'simple';
  const activePage: NavPage =
    activeWindow && activeWindow !== 'appearance' && activeWindow !== 'files'
      ? activeWindow
      : 'dashboard';
  const preferences = useDisplayPreferences();
  const theme = preferences.followMode && uiMode === 'simple' && sessionReady ? 'light' : settings.theme;
  const progress = getSetupProgress(setupState, metrics, overview, auth?.currentUser);
  const sidebarOffset = uiMode === 'advanced' && viewportW >= 1024 ? (collapsed ? 76 : 204) : 0;

  useEffect(() => {
    const onResize = () => setViewportW(window.innerWidth);
    const onPointerDown = (e: PointerEvent) => {
      const target = (e.target as HTMLElement | null)?.closest('button, a, [role="button"]') as HTMLElement | null;
      if (target) {
        const rect = target.getBoundingClientRect();
        lastOriginRef.current = { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
      } else {
        lastOriginRef.current = { x: e.clientX, y: e.clientY };
      }
    };
    window.addEventListener('resize', onResize);
    window.addEventListener('pointerdown', onPointerDown, true);
    return () => {
      window.removeEventListener('resize', onResize);
      window.removeEventListener('pointerdown', onPointerDown, true);
    };
  }, []);

  useEffect(() => {
    const root = document.documentElement;
    root.dataset.theme = theme;
    root.dataset.motion = preferences.still ? 'reduce' : 'auto';
    root.dataset.transparency = preferences.solid ? 'reduce' : 'auto';
  }, [theme, preferences]);

  useEffect(() => {
    if (!sessionReady) return;
    const openShortcut = (): Exclude<NavPage, 'dashboard'> | null => {
      const raw = new URLSearchParams(window.location.search).get('open');
      if (!raw) return null;
      const map: Record<string, Exclude<NavPage, 'dashboard'>> = {
        files: 'my-files',
        'my-files': 'my-files',
        apps: 'applications',
        applications: 'applications',
        backups: 'backups',
        network: 'network',
      };
      const mapped = map[raw.toLowerCase()];
      return mapped && canVisit(mapped, userRole) ? mapped : null;
    };
    const restore = () => {
      const shortcut = openShortcut();
      if (shortcut) {
        const mode: UiMode = loadUiMode() === 'advanced' && isAdmin ? 'advanced' : 'simple';
        setPreferredMode(mode);
        setMobileOpen(false);
        setPaletteOpen(false);
        setActiveWindow(shortcut);
        history.replaceState(null, '', window.location.pathname + '#' + mode + '/' + shortcut);
        return;
      }
      const route = readLocation(location.hash, loadUiMode(), userRole);
      setPreferredMode(route.mode);
      setMobileOpen(false);
      setPaletteOpen(false);
      if (route.page === 'dashboard') {
        setActiveWindow(null);
      } else {
        const targetId: WindowId = route.page;
        setActiveWindow(targetId);
      }
      writeLocation(route.mode, route.page, true);
    };
    restore();
    window.addEventListener('popstate', restore);
    window.addEventListener('hashchange', restore);
    return () => {
      window.removeEventListener('popstate', restore);
      window.removeEventListener('hashchange', restore);
    };
  }, [isAdmin, userRole, sessionReady]);

  useEffect(() => {
    document.getElementById('main-content')?.scrollTo(0, 0);
  }, [uiMode]);

  const activeWallpaper = resolveActiveWallpaper(wallpaperState);

  // Sample active wallpaper luminance & dominant hue for adaptive contrast
  useEffect(() => {
    let active = true;
    setWallSample(getPresetSample(activeWallpaper.id));
    if (activeWallpaper.isCustom && activeWallpaper.src) {
      analyzeWallpaperImage(activeWallpaper.src).then((sampled) => {
        if (active) setWallSample(sampled);
      });
    }
    return () => {
      active = false;
    };
  }, [activeWallpaper.id, activeWallpaper.isCustom, activeWallpaper.src]);

  const adaptiveTokens = useMemo(
    () => computeAdaptiveTokens(wallSample, theme, wallpaperState.dim),
    [wallSample, theme, wallpaperState.dim]
  );

  // Apply computed WCAG-checked surface, scrim, text, and accent tokens
  useEffect(() => {
    document.documentElement.style.setProperty('--wall-opacity', String(wallpaperState.dim / 100));
    applyAdaptiveTokens(document.documentElement, adaptiveTokens);
  }, [adaptiveTokens, wallpaperState.dim]);

  const handleDismissToast = useCallback((id: string) => {
    const timer = toastTimersRef.current.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      toastTimersRef.current.delete(id);
    }
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const pushToast = useCallback((level: ToastMessage['level'], text: string) => {
    const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
    setToasts((prev) => [...prev.slice(-3), { id, level, text }]);
    const timer = window.setTimeout(() => {
      toastTimersRef.current.delete(id);
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 3800);
    toastTimersRef.current.set(id, timer);
  }, []);

  const refreshAuthAndData = useCallback(async () => {
    try {
      const authStatus = await api.getAuthStatus();
      setAuth(authStatus);
      if (authStatus.authEnabled && !authStatus.authenticated) {
        setInitError(null);
        setMetrics(null);
        setActiveWindow(null);
        setPaletteOpen(false);
        setMobileOpen(false);
        setInspectState({ app: null, tab: 'logs' });
        setOverview(null);
        setApps([]);
        setNodes([]);
        setDiagnosis(null);
        setLogs([]);
        setSetupState(DEFAULT_SETUP_STATE);
        return;
      }

      if (authStatus.currentUser?.role !== 'admin') {
        const isMemberUser = authStatus.currentUser?.role === 'member';
        setApps([]);
        setLogs([]);
        setDiagnosis(null);
        setNodes([]);
        setSetupState(DEFAULT_SETUP_STATE);
        setActiveWindow(null);
        if (isMemberUser) {
          const [m, storage] = await Promise.all([
            api.getMetrics(),
            api.getStorageOverview().catch(() => null),
          ]);
          setMetrics(m);
          setOverview(storage);
        } else {
          setOverview(null);
          setMetrics(await api.getMetrics());
        }
        setOnline(true);
        setInitError(null);
        return;
      }
      const [cfg, m, a, f, l, d, srvSetup, storage] = await Promise.all([
        api.getSettings(),
        api.getMetrics(),
        api.getApps().catch(() => null),
        api.getFleetNodes(),
        api.getLogs(),
        api.diagnose(),
        api.getSetupState().catch(() => null),
        api.getStorageOverview().catch(() => null),
      ]);
      setSettings(cfg);
      setMetrics(m);
      setOverview(storage);
      setCatalogError(!a);
      setApps(a?.apps ?? []);
      setStoreStatus(a?.store ?? null);
      if (a?.hostArch) setHostArch(a.hostArch);
      if (a?.appDataDir) setAppDataDir(a.appDataDir);
      setDockerAvailable(a?.dockerAvailable ?? m.dockerAvailable);
      setNodes(f.nodes);
      setEnrollCommand(f.enrollCommand);
      setEnrollCommands(f.enrollCommands);
      setFleetEvents(f.events ?? []);
      if (f.heartbeatIntervalSec) setFleetHeartbeatSec(f.heartbeatIntervalSec);
      if (f.offlineAfterSec) setFleetOfflineSec(f.offlineAfterSec);
      setLogs(l);
      setDiagnosis(d);
      const preview = isPreviewRuntime(m);
      const local = loadSetupState(preview);
      const saved = srvSetup?.state ? normalizeSetupState(srvSetup.state) : null;
      // Older servers store an untagged setup object. Never reuse a known demo on a live host.
      if (saved && (saved.demo == null || saved.demo === preview)) {
        setSetupState(saved);
        saveSetupState(saved, preview);
      } else {
        setSetupState(local);
        if (!saved && srvSetup && (local.shareCreated || local.deviceChecked || local.currentStep > 1 || local.ownerAccountUsername)) {
          api.saveSetupState({ ...local, demo: preview }).catch(() => {});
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
    if (!hasMetrics || !auth || (auth.authEnabled && !auth.authenticated)) return;
    const disconnect = connectTelemetryStream(
      (payload) => {
        setMetrics(payload.metrics);
        if (isAdmin && Array.isArray(payload.logs)) setLogs(payload.logs);
        setLastTelemetryAt(Date.now());
      },
      (isOnline) => {
        setOnline(isOnline);
        if (!isOnline && auth.authEnabled) {
          api.getAuthStatus().then(status => {
            if (!status.authenticated) refreshAuthAndData();
          }).catch(() => {});
        }
      }
    );
    return disconnect;
  }, [auth, hasMetrics, isAdmin, refreshAuthAndData]);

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
      toastTimersRef.current.forEach((timer) => window.clearTimeout(timer));
      toastTimersRef.current.clear();
      jobCleanupTimersRef.current.forEach((timer) => window.clearTimeout(timer));
      jobCleanupTimersRef.current.clear();
    };
  }, []);

  useEffect(() => {
    if (!isAdmin || !metrics || !['dashboard', 'my-files', 'applications'].includes(activePage)) return;
    let disposed = false;
    api.getStorageOverview().then(value => {
      if (!disposed) setOverview(value);
    }).catch(() => {});
    return () => { disposed = true; };
  }, [activePage, isAdmin, setupState.shareCreated, setupState.sharePath]);

  const refreshAppsState = useCallback(async () => {
    const [a, d, l] = await Promise.all([api.getApps(), api.diagnose(), api.getLogs()]);
    setCatalogError(false);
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
            const prevTimer = jobCleanupTimersRef.current.get(appId);
            if (prevTimer !== undefined) window.clearTimeout(prevTimer);
            const timer = window.setTimeout(() => {
              jobCleanupTimersRef.current.delete(appId);
              setActiveJobs((prev) => {
                if (prev[appId]?.event?.jobId !== jobId) return prev;
                const copy = { ...prev };
                delete copy[appId];
                return copy;
              });
            }, 3500);
            jobCleanupTimersRef.current.set(appId, timer);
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
    async (id: string, targetImage?: string) => {
      const res = await api.updateAppJob(id, targetImage);
      trackAppJob(res.jobId, id);
    },
    [trackAppJob]
  );

  const handleRollbackAppJob = useCallback(
    async (id: string) => {
      const res = await api.rollbackAppJob(id);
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

  const handleAppAction = useCallback(async (id: string, action: string, deleteData = false) => {
    setBusyAppId(id);
    try {
      await api.appAction(id, action, deleteData);
      await refreshAppsState();
    } finally {
      setBusyAppId(null);
    }
  }, [refreshAppsState]);

  const handleLogout = useCallback(async () => {
    await api.logout();
    refreshAuthAndData();
  }, [refreshAuthAndData]);

  const handleToggleSidebar = useCallback(() => {
    setSettings((prev) => {
      const next = { ...prev, sidebarCollapsed: !prev.sidebarCollapsed };
      api.updateSettings(next).catch(() => pushToast('error', 'Ukuran menu hanya berlaku untuk sesi ini.'));
      return next;
    });
  }, [pushToast]);

  const handleToggleTheme = useCallback(() => {
    setDisplayPreference('followMode', false);
    const nextTheme: ThemeMode = theme === 'dark' ? 'light' : 'dark';
    const next = { ...settings, theme: nextTheme };
    setSettings(next);
    if (isAdmin) api.updateSettings(next).catch(() => pushToast('error', 'Tema hanya berlaku untuk sesi ini.'));
  }, [theme, settings, isAdmin, pushToast]);

  const applySettings = useCallback((updated: ServerSettings) => {
    setSettings((prev) => {
      if (updated.theme !== prev.theme) setDisplayPreference('followMode', false);
      return updated;
    });
  }, []);

  const handleInspectApp = useCallback((app: AppItem, tab: 'logs' | 'compose') => {
    setInspectState({ app, tab });
  }, []);

  const handleCloseInspect = useCallback(() => {
    setInspectState({ app: null, tab: 'logs' });
  }, []);

  const handleOpenSearch = useCallback(() => setPaletteOpen(true), []);
  const handleCloseMobile = useCallback(() => setMobileOpen(false), []);
  const handleOpenDrawer = useCallback(() => setMobileOpen(true), []);

  const normalizeWinId = (id: WindowId): WindowId => (id === 'files' ? 'my-files' : id);

  const handleFocusDesktop = useCallback(() => {
    setActiveWindow(null);
    setMobileOpen(false);
    writeLocation(uiMode, 'dashboard');
    document.getElementById('main-content')?.scrollTo(0, 0);
  }, [uiMode]);

  const handleOpenWindow = useCallback(
    (rawId: WindowId, trigger?: HTMLElement | null) => {
      const id = normalizeWinId(rawId);
      if (!sessionReady) return;
      if (id !== 'appearance' && !canVisit(id as NavPage, userRole)) return;
      if (trigger) {
        windowTriggerMap.current[id] = trigger;
        const rect = trigger.getBoundingClientRect();
        windowOriginMap.current[id] = { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
      } else if (lastOriginRef.current) {
        windowOriginMap.current[id] = lastOriginRef.current;
      }
      setActiveWindow(id);
      setMobileOpen(false);
      writeLocation(uiMode, id === 'appearance' ? 'dashboard' : (id as NavPage));
    },
    [sessionReady, userRole, uiMode]
  );

  const handleCloseWindow = useCallback(() => {
    setActiveWindow(null);
    writeLocation(uiMode, 'dashboard');
  }, [uiMode]);

  const handleNavigate = useCallback(
    (page: NavPage) => {
      if (!sessionReady || !canVisit(page, userRole)) return;
      if (page === 'dashboard') {
        handleFocusDesktop();
        return;
      }
      handleOpenWindow(page);
    },
    [sessionReady, userRole, handleFocusDesktop, handleOpenWindow]
  );

  const handleOpenPersonalization = useCallback(
    (trigger?: HTMLElement | null) => {
      handleOpenWindow('appearance', trigger ?? wallTriggerRef.current);
    },
    [handleOpenWindow]
  );

  const handleOpenHostDiagnostics = useCallback(
    (hostId: string) => {
      setSelectedDiagHostId(hostId);
      handleNavigate('diagnostics');
    },
    [handleNavigate]
  );

  const preview = isPreviewRuntime(metrics);
  const handleUpdateSetup = useCallback(
    (next: BeginnerSetupState) => {
      const updated = { ...next, demo: preview };
      setSetupState(updated);
      saveSetupState(updated, preview);
      api.saveSetupState(updated).catch(() => {});
    },
    [preview]
  );

  const handleChangeUiMode = useCallback(
    (nextMode: UiMode) => {
      if (nextMode === 'advanced' && !canUseAdvanced) {
        pushToast('error', 'Mode Lanjutan hanya tersedia untuk akun Pemilik/Admin.');
        return;
      }
      setPreferredMode(nextMode);
      setActiveWindow(null);
      writeLocation(nextMode, 'dashboard');
      setMobileOpen(false);
      saveUiMode(nextMode);
      document.getElementById('main-content')?.scrollTo(0, 0);
    },
    [canUseAdvanced, pushToast]
  );

  const setupProgressText = `${progress.completed}/5`;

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

  const handleLiveWallpaperChange = useCallback((live: boolean) => {
    const persisted = safeWrite(STORAGE_KEYS.live, String(live));
    setWallpaperState((prev) => ({
      ...prev,
      live,
      storageWarning: !persisted ? true : prev.storageWarning,
      statusMessage: persisted
        ? live
          ? 'Live Motion aktif dan tersimpan di browser ini.'
          : 'Mode statis aktif — latar gradien dibekukan.'
        : 'Mode Live Motion berubah untuk sesi ini (penyimpanan browser penuh).',
    }));
  }, []);

  const handleResetWallpaper = useCallback(() => {
    safeRemove(STORAGE_KEYS.photo);
    const idSaved = safeWrite(STORAGE_KEYS.id, DEFAULT_WALLPAPER_ID);
    const dimSaved = safeWrite(STORAGE_KEYS.dim, String(DEFAULT_DIM));
    const liveSaved = safeWrite(STORAGE_KEYS.live, String(DEFAULT_LIVE_WALLPAPER));
    const def = WALLPAPER_PRESETS[0];
    setWallpaperState({
      wallId: def.id,
      customPhoto: null,
      dim: DEFAULT_DIM,
      live: DEFAULT_LIVE_WALLPAPER,
      storageWarning: !(idSaved && dimSaved && liveSaved),
      statusMessage:
        idSaved && dimSaved && liveSaved
          ? `Reset ke ${def.name} (${DEFAULT_DIM}%) selesai.`
          : `Reset ke ${def.name} aktif untuk sesi ini.`,
    });
  }, []);

  const warningCount = diagnosis?.findings.filter((f) => f.severity !== 'info').length ?? 0;

  const globalWallpaperLayers = (
    <>
      <LiveWallpaper
        id={activeWallpaper.id}
        src={activeWallpaper.src}
        position={activeWallpaper.position}
        isCustom={activeWallpaper.isCustom}
        live={wallpaperState.live}
        reducedMotion={preferences.still}
        paused={desktopCovered}
      />
      <div id="desktop-tint" aria-hidden="true" className="kidea-desktop-tint" />
    </>
  );

  const renderWindowContent = (id: WindowId): WindowEntry | null => {
    if (!metrics) return null;
    const fallback = (
      <div className="p-5">
        <TableSkeleton />
      </div>
    );
    const wrap = (node: React.ReactNode) => <Suspense fallback={fallback}>{node}</Suspense>;

    switch (id) {
      case 'my-files':
      case 'files':
        return {
          id: 'my-files',
          title: 'File Saya — Penyimpanan NAS',
          icon: FolderOpen,
          size: 'wide',
          content: !isAdmin && !isMember ? (
            <p className="p-5 text-sm">Akses berkas memerlukan akun anggota atau administrator.</p>
          ) : (
            wrap(
              <MyFilesView
                progress={progress}
                simpleMode={uiMode === 'simple'}
                readOnly={!isAdmin && !isMember}
                isMember={isMember}
                setupState={setupState}
                onNavigate={handleNavigate}
                onToast={pushToast}
              />
            )
          ),
        };
      case 'sharing':
        return {
          id: 'sharing',
          title: 'Berbagi Folder',
          icon: Share2,
          size: 'medium',
          content: wrap(
            <SharingView
              username={auth?.currentUser?.username}
              progress={progress}
              onOverview={setOverview}
              metrics={metrics}
              setupState={setupState}
              onUpdateSetup={handleUpdateSetup}
              onNavigate={handleNavigate}
              onToast={pushToast}
            />
          ),
        };
      case 'backups':
        return {
          id: 'backups',
          title: 'Cadangan & Pemulihan',
          icon: Archive,
          size: 'medium',
          content: wrap(
            <BackupsView
              onOpenGuide={() => handleNavigate('setup')}
              advanced={uiMode === 'advanced'}
              progress={progress}
              compact={settings.compactTables}
              metrics={metrics}
              setupState={setupState}
              onUpdateSetup={handleUpdateSetup}
              onToast={pushToast}
            />
          ),
        };
      case 'setup':
        return {
          id: 'setup',
          title: 'Panduan Setup',
          icon: Compass,
          size: 'wide',
          content: wrap(
            <SetupWizardView
              progress={progress}
              onOverview={setOverview}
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
          ),
        };
      case 'applications':
        return {
          id: 'applications',
          title: 'Kidea App Store',
          icon: LayoutGrid,
          size: 'store',
          noBodyPadding: true,
          content: wrap(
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
              onRollbackAppJob={handleRollbackAppJob}
              onUninstallAppJob={handleUninstallAppJob}
              onSyncStore={handleSyncStore}
              onTrackJob={trackAppJob}
              onRefreshApps={refreshAppsState}
              onInspectApp={handleInspectApp}
              busyAppId={busyAppId}
              setupCompleted={progress.completed === 5}
              online={online}
              catalogError={catalogError}
              onNavigate={handleNavigate}
              onToast={pushToast}
            />
          ),
        };
      case 'help':
        return {
          id: 'help',
          title: 'Bantuan',
          icon: HelpCircle,
          size: 'compact',
          content: wrap(<HelpView isAdmin={isAdmin} userRole={userRole} metrics={metrics} onNavigate={handleNavigate} />),
        };
      case 'activity':
        return {
          id: 'activity',
          title: 'Aktivitas Sistem',
          icon: Activity,
          size: 'compact',
          content: wrap(<ActivityView logs={logs} />),
        };
      case 'servers':
        return {
          id: 'servers',
          title: 'Server & Node Hub',
          icon: Server,
          size: 'wide',
          content: wrap(
            <ServersView
              nodes={nodes}
              enrollCommand={enrollCommand}
              enrollCommands={enrollCommands}
              events={fleetEvents}
              heartbeatIntervalSec={fleetHeartbeatSec}
              offlineAfterSec={fleetOfflineSec}
              compact={settings.compactTables}
              authEnabled={Boolean(auth?.authEnabled)}
              currentUser={auth?.currentUser}
              onRefresh={refreshAuthAndData}
              onOpenHostDiagnostics={handleOpenHostDiagnostics}
              onToast={pushToast}
            />
          ),
        };
      case 'storage':
        return {
          id: 'storage',
          title: 'Storage & Disk',
          icon: HardDrive,
          size: 'wide',
          content: wrap(
            <StorageView
              simpleMode={uiMode === 'simple'}
              compact={settings.compactTables}
              onToast={pushToast}
              readOnly={isViewerOnly}
            />
          ),
        };
      case 'network':
        return {
          id: 'network',
          title: 'Jaringan',
          icon: Network,
          size: 'medium',
          content: wrap(
            <NetworkView
              metrics={metrics}
              apps={apps}
              compact={settings.compactTables}
              onToast={pushToast}
              onNavigate={handleNavigate}
              readOnly={isViewerOnly}
            />
          ),
        };
      case 'containers':
        return {
          id: 'containers',
          title: 'Kontainer Docker',
          icon: Box,
          size: 'wide',
          content: wrap(
            <ContainersView
              apps={apps}
              dockerAvailable={dockerAvailable}
              compact={settings.compactTables}
              onAppAction={handleAppAction}
              onUpdateAppJob={handleUpdateAppJob}
              onRollbackAppJob={handleRollbackAppJob}
              onUninstallAppJob={handleUninstallAppJob}
              onInspectApp={handleInspectApp}
              onNavigate={handleNavigate}
              busyAppId={busyAppId}
              onToast={pushToast}
            />
          ),
        };
      case 'monitoring':
        return {
          id: 'monitoring',
          title: 'Monitoring',
          icon: LineChart,
          size: 'wide',
          content: wrap(<MonitoringView metrics={metrics} />),
        };
      case 'logs':
        return {
          id: 'logs',
          title: 'Log Sistem',
          icon: ScrollText,
          size: 'wide',
          content: wrap(<LogsView logs={logs} compact={settings.compactTables} />),
        };
      case 'diagnostics':
        return {
          id: 'diagnostics',
          title: 'Diagnostik Host',
          icon: Stethoscope,
          size: 'wide',
          content: wrap(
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
          ),
        };
      case 'users':
        return {
          id: 'users',
          title: 'Pengguna & Izin',
          icon: Users,
          size: 'medium',
          content: wrap(
            <UsersView
              authEnabled={Boolean(auth?.authEnabled)}
              compact={settings.compactTables}
              setupState={setupState}
              onUpdateSetup={handleUpdateSetup}
              onAuthChanged={refreshAuthAndData}
              onToast={pushToast}
            />
          ),
        };
      case 'terminal':
        return {
          id: 'terminal',
          title: 'Terminal Aman',
          icon: Terminal,
          size: 'wide',
          content: wrap(<TerminalView onRefreshLogs={refreshAuthAndData} onToast={pushToast} />),
        };
      case 'settings':
        return {
          id: 'settings',
          title: 'Pengaturan',
          icon: SettingsIcon,
          size: 'medium',
          content: wrap(
            <SettingsView
              settings={settings}
              metrics={metrics}
              onUpdate={applySettings}
              onToast={pushToast}
              wallpaperState={wallpaperState}
              adaptiveToneLabel={adaptiveTokens.toneLabel}
              onSelectPresetWallpaper={handleSelectPresetWallpaper}
              onDimChange={handleDimChange}
              onLiveChange={handleLiveWallpaperChange}
              onPickCustomPhoto={handlePickCustomPhoto}
              onResetWallpaper={handleResetWallpaper}
            />
          ),
        };
      case 'appearance':
        return {
          id: 'appearance',
          title: 'Tampilan & Personalisasi',
          icon: Palette,
          size: 'compact',
          content: (
            <div className="p-4 sm:p-5 space-y-4">
              <p className="text-xs text-[var(--text-secondary)]">
                Pilih wallpaper seluruh antarmuka, atur tingkat redup, dan sesuaikan preferensi kaca serta gerakan. Perubahan langsung terlihat dan tersimpan di browser ini.
              </p>
              {wrap(
                <AppearanceControls
                  state={wallpaperState}
                  adaptiveToneLabel={adaptiveTokens.toneLabel}
                  onSelectPreset={handleSelectPresetWallpaper}
                  onDimChange={handleDimChange}
                  onLiveChange={handleLiveWallpaperChange}
                  onPickCustomPhoto={handlePickCustomPhoto}
                  onReset={handleResetWallpaper}
                />
              )}
            </div>
          ),
        };
      default:
        return null;
    }
  };

  const activeWindowEntry = useMemo<WindowEntry | null>(
    () => (activeWindow ? renderWindowContent(activeWindow) : null),
    [
      activeWindow,
      metrics,
      uiMode,
      isAdmin,
      isMember,
      userRole,
      isViewerOnly,
      progress,
      setupState,
      online,
      auth,
      refreshAuthAndData,
      handleNavigate,
      handleOpenWindow,
      pushToast,
      apps,
      storeStatus,
      hostArch,
      appDataDir,
      dockerAvailable,
      settings,
      activeJobs,
      handleStartInstallJob,
      handleUpdateAppJob,
      handleRollbackAppJob,
      handleUninstallAppJob,
      handleSyncStore,
      trackAppJob,
      refreshAppsState,
      handleInspectApp,
      busyAppId,
      nodes,
      enrollCommand,
      enrollCommands,
      fleetEvents,
      fleetHeartbeatSec,
      fleetOfflineSec,
      handleOpenHostDiagnostics,
      logs,
      diagnosis,
      selectedDiagHostId,
      applySettings,
      wallpaperState,
      adaptiveTokens.toneLabel,
      handleSelectPresetWallpaper,
      handleDimChange,
      handleLiveWallpaperChange,
      handlePickCustomPhoto,
      handleResetWallpaper,
    ]
  );

  if (auth && auth.authEnabled && !auth.authenticated) {
    return (
      <>
        {globalWallpaperLayers}
        <Suspense fallback={<div className="min-h-screen" />}>
          <LoginView setup={auth.setupRequired} serverName={settings.serverName} onSuccess={refreshAuthAndData} />
        </Suspense>
        <ToastStack toasts={toasts} onDismiss={handleDismissToast} />
      </>
    );
  }

  return (
    <FileTransfers>
      {globalWallpaperLayers}
      <div
        className="horizon-shell relative z-10 text-[var(--text-primary)]"
        data-page={activePage}
        data-mode={uiMode}
        data-collapsed={collapsed}
      >
        <a href="#main-content" className="kidea-skip-link" onClick={e => {
          e.preventDefault();
          document.getElementById('main-content')?.focus();
        }}>
          Lewati navigasi
        </a>

        <Sidebar
          activePage={activePage}
          activeWindow={activeWindow}
          onNavigate={handleNavigate}
          mobileOpen={mobileOpen}
          onCloseMobile={handleCloseMobile}
          serverName={settings.serverName}
          metrics={metrics}
          warningCount={warningCount}
          online={online}
          uiMode={uiMode}
          onChangeUiMode={handleChangeUiMode}
          canUseAdvanced={canUseAdvanced}
          setupProgressText={setupProgressText}
          onOpenSearch={handleOpenSearch}
          onOpenPersonalization={handleOpenPersonalization}
        />

        <TopBar
          onOpenSearch={handleOpenSearch}
          onFocusDesktop={handleFocusDesktop}
          onOpenPersonalization={handleOpenPersonalization}
          onOpenWindow={handleOpenWindow}
          onOpenHostDiagnostics={handleOpenHostDiagnostics}
          wallTriggerRef={wallTriggerRef}
          onNavigate={handleNavigate}
          metrics={metrics}
          nodes={nodes}
          diagnosis={diagnosis}
          logs={logs}
          currentUser={auth?.currentUser}
          authEnabled={auth?.authEnabled ?? true}
          onLogout={handleLogout}
          theme={theme}
          onToggleTheme={handleToggleTheme}
          online={online}
          collapsed={collapsed}
          onToggleCollapse={handleToggleSidebar}
          onToast={pushToast}
          uiMode={uiMode}
          onChangeUiMode={handleChangeUiMode}
          canUseAdvanced={canUseAdvanced}
        />

        <main id="main-content" tabIndex={-1}>
          <ErrorBoundary variant="window" resetKey={uiMode} title="Beranda KideaOS">
            {!online && <OfflineBanner onRetry={refreshAuthAndData} />}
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
                {uiMode === 'simple' ? (
                  <SimpleHomeView
                    serverName={settings.serverName}
                    metrics={metrics}
                    online={online}
                    currentUser={auth?.currentUser}
                    canUseAdvanced={canUseAdvanced}
                    setupState={setupState}
                    progress={progress}
                    overview={overview}
                    onNavigate={handleNavigate}
                    onRetryConnection={refreshAuthAndData}
                  />
                ) : (
                  <DashboardView
                    overview={overview}
                    catalogError={catalogError}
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
                    onInspectApp={handleInspectApp}
                    busyAppId={busyAppId}
                  />
                )}
              </Suspense>
            )}
          </ErrorBoundary>
        </main>

        <FloatingDock
          activePage={activePage}
          uiMode={uiMode}
          isAdmin={isAdmin}
          userRole={userRole}
          activeWindow={activeWindow}
          onFocusDesktop={handleFocusDesktop}
          onNavigate={handleNavigate}
          onOpenWindow={handleOpenWindow}
          onOpenPersonalization={handleOpenPersonalization}
          drawerOpen={mobileOpen}
          onOpenDrawer={handleOpenDrawer}
        />

        <WindowManager
          windowEntry={activeWindowEntry}
          originMap={windowOriginMap}
          sidebarOffset={sidebarOffset}
          onClose={handleCloseWindow}
          lastTriggerMap={windowTriggerMap}
          onCoverageChange={setDesktopCovered}
        />

        {paletteOpen && (
          <Suspense fallback={null}>
            <CommandPalette
              isAdmin={isAdmin}
              open={paletteOpen}
              onClose={() => setPaletteOpen(false)}
              onNavigate={handleNavigate}
              onToggleTheme={handleToggleTheme}
              onOpenPersonalization={() => handleOpenPersonalization()}
              apps={apps}
              nodes={nodes}
            />
          </Suspense>
        )}

        {inspectState.app && (
          <Suspense fallback={null}>
            <AppInspectModal
              app={inspectState.app}
              initialTab={inspectState.tab}
              onClose={handleCloseInspect}
              onSaved={refreshAppsState}
              onRedeployJob={trackAppJob}
            />
          </Suspense>
        )}

        <ToastStack
          toasts={toasts}
          onDismiss={handleDismissToast}
        />
      </div>
    </FileTransfers>
  );
}

export default App;
