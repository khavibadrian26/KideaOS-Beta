// SPDX-License-Identifier: Apache-2.0

import type {
  AIConfig,
  AppItem,
  AppJobEvent,
  AppJobSnapshot,
  AppsResponse,
  ArchiveRestoreResult,
  AuthStatus,
  BackupJob,
  BackupJobRequest,
  BackupMedia,
  BackupRestoreResult,
  BackupSnapshot,
  BackupsStatusResponse,
  ChatResponse,
  CustomAppRequest,
  DiagnosisReport,
  DiskSMARTResponse,
  FileItem,
  InstallRequest,
  LogEntry,
  NotificationPublicConfig,
  NotificationTestResult,
  NotificationUpdateRequest,
  PreflightResult,
  RecoveryArchive,
  RemoteConfig,
  RemoteStatusResponse,
  ResticSnapshotInfo,
  FleetEnrollCommands,
  FleetEvent,
  FleetPingResult,
  FleetSummary,
  ServerNode,
  ServerSettings,
  ShareConfig,
  SMBRuntimeStatus,
  StorageOverview,
  StorageVolume,
  StoreStatus,
  SystemMetrics,
  SystemUpdateActionResult,
  SystemUpdateStagedBundle,
  SystemUpdateStatus,
  TailscaleActionResult,
  USBMountResult,
  USBUnmountResult,
  UserAccount,
  UserRole,
} from './types';

const DEFAULT_TIMEOUT_MS = 15000;
const LONG_TIMEOUT_MS = 60000;
const BACKUP_TIMEOUT_MS = 90 * 60 * 1000;

async function request<T>(url: string, init?: RequestInit, timeoutMs = DEFAULT_TIMEOUT_MS): Promise<T> {
  const controller = new AbortController();
  const callerSignal = init?.signal;
  let timedOut = false;

  const onCallerAbort = () => controller.abort();
  if (callerSignal) {
    if (callerSignal.aborted) {
      controller.abort();
    } else {
      callerSignal.addEventListener('abort', onCallerAbort, { once: true });
    }
  }

  const timer = window.setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, timeoutMs);

  try {
    const headers = new Headers(init?.headers);
    if (!(init?.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    const res = await fetch(url, {
      credentials: 'include',
      ...init,
      headers,
      signal: controller.signal,
    });

    const text = await res.text();
    if (!res.ok) {
      let msg = '';
      if (text) {
        try {
          const parsed = JSON.parse(text);
          if (parsed?.error) msg = String(parsed.error);
        } catch {
          const trimmed = text.trim();
          if (trimmed && !trimmed.startsWith('<')) {
            msg = trimmed;
          }
        }
      }
      if (!msg) {
        if (res.status === 502 || res.status === 503 || res.status === 504) {
          msg = 'Layanan KideaOS sedang sibuk atau memulai ulang. Coba beberapa saat lagi.';
        } else {
          msg = `Permintaan gagal (HTTP ${res.status}).`;
        }
      }
      throw new Error(msg);
    }

    if (res.status === 204 || !text.trim()) {
      return {} as T;
    }
    return JSON.parse(text) as T;
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      if (timedOut) {
        throw new Error('Permintaan ke server melebihi batas waktu. Periksa koneksi jaringan Anda dan coba lagi.');
      }
      throw err;
    }
    if (err instanceof TypeError) {
      throw new Error('Tidak dapat terhubung ke server KideaOS. Pastikan perangkat aktif dan terhubung ke jaringan.');
    }
    throw err;
  } finally {
    window.clearTimeout(timer);
    if (callerSignal) {
      callerSignal.removeEventListener('abort', onCallerAbort);
    }
  }
}

export interface UploadReceipt {
  path: string;
  sizeBytes: number;
  sha256: string;
}

const transferUrl = (path: string) => '/api/storage/transfer?path=' + encodeURIComponent(path);

function uploadFile(path: string, file: File, signal: AbortSignal, onProgress: (bytes: number) => void) {
  return new Promise<UploadReceipt>((resolve, reject) => {
    if (signal.aborted) return reject(new DOMException('Dibatalkan', 'AbortError'));
    if (file.size > 8 * 1024 ** 3) return reject(new Error('Ukuran berkas melebihi batas 8 GiB.'));
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    xhr.open('PUT', transferUrl(path));
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.responseType = 'json';
    xhr.upload.onprogress = event => onProgress(event.loaded);
    xhr.onload = () => {
      const receipt = xhr.response;
      if (xhr.status === 201 && receipt?.sizeBytes === file.size && receipt.path === path && receipt.sha256) {
        resolve(receipt);
      } else {
        const error =
          xhr.status === 401
            ? 'Sesi berakhir. Masuk kembali.'
              : xhr.status === 403
              ? (receipt?.error && receipt.error !== 'administrator required'
                  ? receipt.error
                  : 'Anda tidak memiliki izin mengunggah pada folder ini.')
              : receipt?.error || 'Server belum mengonfirmasi unggahan. Periksa folder tujuan.';
        reject(new Error(error));
      }
    };
    xhr.onerror = () => reject(new Error('Koneksi terputus. Periksa folder tujuan sebelum mencoba lagi.'));
    xhr.onabort = () => reject(new DOMException('Dibatalkan', 'AbortError'));
    xhr.onloadend = () => signal.removeEventListener('abort', abort);
    signal.addEventListener('abort', abort, { once: true });
    xhr.send(file);
  });
}

export const api = {
  transferUrl,
  uploadFile,
  getAuthStatus: () => request<AuthStatus>('/api/auth/status'),
  activate: (code: string, username: string, password: string) =>
    request<{ ok: boolean }>('/api/auth/activate', {
      method: 'POST', body: JSON.stringify({ code, username, password }),
    }),
  login: (username: string, password: string) =>
    request<{ ok: boolean; user: UserAccount }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
  listUsers: () => request<UserAccount[]>('/api/auth/users'),
  createUser: (payload: { username: string; displayName: string; role: UserRole; password: string }) =>
    request<UserAccount>('/api/auth/users', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteUser: (id: string) =>
    request<{ ok: boolean }>(`/api/auth/users?id=${encodeURIComponent(id)}`, { method: 'DELETE' }),
  setPassword: (username: string, password: string) =>
    request<{ ok: boolean }>('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  setAuthLock: (enabled: boolean) =>
    request<{ ok: boolean; authEnabled: boolean }>('/api/auth/lock', {
      method: 'POST',
      body: JSON.stringify({ enabled }),
    }),

  getSettings: () => request<ServerSettings>('/api/settings'),
  updateSettings: (cfg: Partial<ServerSettings>) =>
    request<ServerSettings>('/api/settings', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),

  getMetrics: () => request<SystemMetrics>('/api/system/metrics'),
  getLogs: () => request<LogEntry[]>('/api/system/logs'),
  getPowerStatus: () =>
    request<{ available: boolean; reason?: string; version?: string; commit?: string }>('/api/system/power'),
  triggerPowerAction: (payload: {
    action: 'reboot' | 'shutdown' | 'restart-service';
    password: string;
    unit?: 'kidead' | 'smbd';
  }) =>
    request<{ ok: boolean; action: string; message: string }>('/api/system/power', {
      method: 'POST',
      body: JSON.stringify(payload),
    }, LONG_TIMEOUT_MS),
  execTerminal: (command: string) =>
    request<{ output: string }>('/api/terminal/exec', {
      method: 'POST',
      body: JSON.stringify({ command }),
    }, LONG_TIMEOUT_MS),

  getStorageOverview: () => request<StorageOverview>('/api/storage/overview'),
  listFiles: (path: string) =>
    request<{ path: string; items: FileItem[]; volume?: StorageVolume | null; readOnly?: boolean }>(
      `/api/storage/files?path=${encodeURIComponent(path)}`
    ),
  createFolder: (path: string) =>
    request<{ ok: boolean }>('/api/storage/files', {
      method: 'POST',
      body: JSON.stringify({ action: 'mkdir', path }),
    }),
  writeFile: (path: string, content: string) =>
    request<{ ok: boolean }>('/api/storage/files', {
      method: 'POST',
      body: JSON.stringify({ action: 'write', path, content }),
    }),
  readFile: (path: string) =>
    request<{ content: string }>('/api/storage/files', {
      method: 'POST',
      body: JSON.stringify({ action: 'read', path }),
    }),
  deleteFile: (path: string) =>
    request<{ ok: boolean }>(`/api/storage/files?path=${encodeURIComponent(path)}`, {
      method: 'DELETE',
    }),
  toggleShare: (id: string) =>
    request<ShareConfig & { smbSynced?: boolean; smbError?: string }>('/api/storage/shares', {
      method: 'POST',
      body: JSON.stringify({ action: 'toggle', id }),
    }),
  updateShareUsers: (id: string, allowedUsers: string[]) =>
    request<ShareConfig & { smbSynced?: boolean; smbError?: string }>('/api/storage/shares', {
      method: 'POST',
      body: JSON.stringify({ action: 'update-users', id, allowedUsers }),
    }),
  addShare: (payload: {
    name: string;
    path: string;
    protocol: string;
    access: string;
    description: string;
    allowedUsers?: string[];
    nfsClients?: string[];
  }) =>
    request<ShareConfig & { smbSynced?: boolean; smbError?: string; nfsSynced?: boolean; nfsError?: string }>(
      '/api/storage/shares',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),
  syncNFSShares: () =>
    request<{ appliedCount: number; activeExports?: string[]; reloaded: boolean; detail: string }>(
      '/api/storage/nfs/sync',
      { method: 'POST' },
      LONG_TIMEOUT_MS
    ),
  createStoragePool: (payload: {
    name: string;
    raidLevel: 'raid0' | 'raid1' | 'raid5' | 'raid10';
    filesystem: 'ext4' | 'btrfs';
    devices: string[];
    confirmDestroy: boolean;
    password: string;
  }) =>
    request<{ name: string; arrayDevice: string; mountPath: string; raidLevel: string; filesystem: string; detail: string }>(
      '/api/storage/pools',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      LONG_TIMEOUT_MS
    ),
  replacePoolDisk: (payload: {
    arrayDevice: string;
    removeDevice?: string;
    addDevice: string;
    confirmDestroy: boolean;
    password: string;
  }) =>
    request<{ arrayDevice: string; detail: string }>(
      '/api/storage/pools/replace',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      },
      LONG_TIMEOUT_MS
    ),
  deleteShare: (id: string) =>
    request<{ ok: boolean; smbSynced?: boolean; smbError?: string }>(`/api/storage/shares?id=${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  syncSMBShares: () =>
    request<{ ok: boolean; smbStatus: SMBRuntimeStatus }>('/api/storage/shares/sync', {
      method: 'POST',
    }, LONG_TIMEOUT_MS),
  setSMBUser: (username: string, password: string) =>
    request<{ ok: boolean; smbStatus: SMBRuntimeStatus }>('/api/storage/smb-users', {
      method: 'POST',
      body: JSON.stringify({ action: 'set', username, password }),
    }),
  removeSMBUser: (username: string) =>
    request<{ ok: boolean; smbStatus: SMBRuntimeStatus }>('/api/storage/smb-users', {
      method: 'POST',
      body: JSON.stringify({ action: 'remove', username }),
    }),
  getSetupState: () => request<{ state: unknown }>('/api/setup/state'),
  saveSetupState: (state: unknown) =>
    request<{ ok: boolean }>('/api/setup/state', {
      method: 'POST',
      body: JSON.stringify(state),
    }),

  getApps: () => request<AppsResponse>('/api/apps'),
  appAction: (id: string, action: string, deleteData = false) =>
    request<AppItem>('/api/apps/action', {
      method: 'POST',
      body: JSON.stringify({ id, action, deleteData }),
    }),
  updateAppCompose: (id: string, composeYaml: string, redeploy = false) =>
    request<AppItem | { app: AppItem; jobId: string }>('/api/apps/compose', {
      method: 'POST',
      body: JSON.stringify({ id, composeYaml, redeploy }),
    }, LONG_TIMEOUT_MS),
  getAppLogs: (id: string) =>
    request<{ id: string; logs: string[] }>(`/api/apps/logs?id=${encodeURIComponent(id)}`),
  getAppStoreStatus: () => request<StoreStatus>('/api/appstore/status'),
  syncAppStore: (force = false) =>
    request<{ ok: boolean; store: StoreStatus; appCount: number }>(
      `/api/appstore/sync${force ? '?force=1' : ''}`,
      { method: 'POST', body: JSON.stringify({ force }) },
      LONG_TIMEOUT_MS
    ),
  preflightApp: (id: string, composeYaml?: string) =>
    request<PreflightResult>('/api/appstore/preflight', {
      method: 'POST',
      body: JSON.stringify({ id, ...(composeYaml ? { composeYaml } : {}) }),
    }),
  installAppJob: (payload: InstallRequest) =>
    request<{ ok: boolean; jobId: string; appId: string; resolvedPort: number }>(
      '/api/appstore/install',
      { method: 'POST', body: JSON.stringify(payload) },
      LONG_TIMEOUT_MS
    ),
  updateAppJob: (id: string, targetImage?: string) =>
    request<{ ok: boolean; jobId: string; appId: string }>('/api/appstore/update', {
      method: 'POST',
      body: JSON.stringify(targetImage ? { id, targetImage } : { id }),
    }, LONG_TIMEOUT_MS),
  rollbackAppJob: (id: string) =>
    request<{ ok: boolean; jobId: string; appId: string }>('/api/appstore/rollback', {
      method: 'POST',
      body: JSON.stringify({ id }),
    }, LONG_TIMEOUT_MS),
  checkAppHealth: (id: string) =>
    request<{
      appId: string;
      healthy: boolean;
      protocol: string;
      target: string;
      statusCode?: number;
      latencyMs: number;
      checkedAt: string;
      message: string;
    }>('/api/appstore/healthcheck', {
      method: 'POST',
      body: JSON.stringify({ id }),
    }),
  uninstallAppJob: (id: string, deleteData = false) =>
    request<{ ok: boolean; jobId: string; appId: string; deleteData: boolean }>(
      '/api/appstore/uninstall',
      { method: 'POST', body: JSON.stringify({ id, deleteData }) },
      LONG_TIMEOUT_MS
    ),
  deployCustomApp: (payload: CustomAppRequest) =>
    request<{ ok: boolean; jobId: string; app: AppItem; resolvedPort: number }>(
      '/api/appstore/custom',
      { method: 'POST', body: JSON.stringify(payload) },
      LONG_TIMEOUT_MS
    ),
  listAppJobs: () => request<{ jobs: AppJobSnapshot[] }>('/api/appstore/jobs'),

  getFleetNodes: () =>
    request<{
      nodes: ServerNode[];
      summary?: FleetSummary;
      events?: FleetEvent[];
      enrollCommand: string;
      enrollCommands?: FleetEnrollCommands;
      heartbeatIntervalSec?: number;
      offlineAfterSec?: number;
    }>('/api/fleet/nodes'),
  rotateFleetToken: () =>
    request<{ ok: boolean; enrollCommand: string; enrollCommands?: FleetEnrollCommands }>(
      '/api/fleet/token/rotate',
      { method: 'POST' }
    ),
  updateFleetNode: (payload: {
    id: string;
    name: string;
    clientOrg: string;
    role: string;
    ipAddress: string;
    region: string;
  }) =>
    request<ServerNode>('/api/fleet/nodes', {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  revokeFleetNodeToken: (id: string) =>
    request<ServerNode>(`/api/fleet/nodes/revoke?id=${encodeURIComponent(id)}`, {
      method: 'POST',
    }),
  pingFleetNode: (id: string) =>
    request<FleetPingResult>(`/api/fleet/nodes/ping?id=${encodeURIComponent(id)}`, {
      method: 'POST',
    }),
  updateFleetSettings: (payload: { heartbeatIntervalSec: number; offlineAfterSec: number }) =>
    request<{ ok: boolean; heartbeatIntervalSec: number; offlineAfterSec: number }>(
      '/api/fleet/settings',
      {
        method: 'POST',
        body: JSON.stringify(payload),
      }
    ),
  addFleetNode: (payload: {
    name: string;
    clientOrg: string;
    role: string;
    ipAddress: string;
    region: string;
  }) =>
    request<ServerNode>('/api/fleet/nodes', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  removeFleetNode: (id: string) =>
    request<{ ok: boolean }>(`/api/fleet/nodes?id=${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  getAIConfig: () => request<AIConfig>('/api/ai/config'),
  updateAIConfig: (cfg: Partial<AIConfig>) =>
    request<AIConfig>('/api/ai/config', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),
  diagnose: () => request<DiagnosisReport>('/api/ai/diagnose', undefined, LONG_TIMEOUT_MS),
  aiChat: (question: string) =>
    request<ChatResponse>('/api/ai/chat', {
      method: 'POST',
      body: JSON.stringify({ question }),
    }, LONG_TIMEOUT_MS),
  remediate: (actionId: string) =>
    request<{ ok: boolean; message: string }>('/api/ai/remediate', {
      method: 'POST',
      body: JSON.stringify({ actionId }),
    }),

  getDiskSmart: (device?: string) =>
    request<DiskSMARTResponse>(
      device ? `/api/storage/smart?device=${encodeURIComponent(device)}` : '/api/storage/smart',
      undefined,
      LONG_TIMEOUT_MS
    ),
  mountUsbDrive: (device: string, label?: string) =>
    request<USBMountResult>('/api/storage/usb/mount', {
      method: 'POST',
      body: JSON.stringify({ device, label: label || undefined }),
    }),
  unmountUsbDrive: (mountPoint: string) =>
    request<USBUnmountResult>('/api/storage/usb/unmount', {
      method: 'POST',
      body: JSON.stringify({ mountPoint }),
    }),

  getBackupsStatus: () => request<BackupsStatusResponse>('/api/backups/status'),
  getBackupMedia: (activationCode?: string) =>
    request<BackupMedia[]>('/api/backups/recovery/media', {
      headers: activationCode?.trim() ? { 'X-Kidea-Activation-Code': activationCode.trim() } : undefined,
    }),
  scanBackupFolder: (folder: string, activationCode?: string) =>
    request<RecoveryArchive[]>(
      `/api/backups/recovery/scan?folder=${encodeURIComponent(folder)}`,
      { headers: activationCode?.trim() ? { 'X-Kidea-Activation-Code': activationCode.trim() } : undefined },
      LONG_TIMEOUT_MS
    ),
  restoreArchive: (
    folder: string,
    name: string,
    passphrase: string,
    allowLegacy: boolean,
    expectedSha256?: string,
    options?: { applySystem?: boolean; activationCode?: string }
  ) =>
    request<ArchiveRestoreResult>('/api/backups/recovery/restore', {
      method: 'POST',
      headers: options?.activationCode?.trim()
        ? { 'X-Kidea-Activation-Code': options.activationCode.trim() }
        : undefined,
      body: JSON.stringify({
        folder,
        name,
        passphrase,
        allowLegacy,
        expectedSha256,
        applySystem: Boolean(options?.applySystem),
      }),
    }, BACKUP_TIMEOUT_MS),
  scanResticRecovery: (folder: string, passphrase: string, activationCode?: string) =>
    request<ResticSnapshotInfo[]>('/api/backups/recovery/restic/scan', {
      method: 'POST',
      headers: activationCode?.trim() ? { 'X-Kidea-Activation-Code': activationCode.trim() } : undefined,
      body: JSON.stringify({ folder, passphrase }),
    }, LONG_TIMEOUT_MS),
  restoreResticRecovery: (folder: string, snapshotId: string, passphrase: string, activationCode?: string) =>
    request<ArchiveRestoreResult>('/api/backups/recovery/restic/restore', {
      method: 'POST',
      headers: activationCode?.trim() ? { 'X-Kidea-Activation-Code': activationCode.trim() } : undefined,
      body: JSON.stringify({ folder, snapshotId, passphrase }),
    }, BACKUP_TIMEOUT_MS),
  saveBackupJob: (job: BackupJobRequest) =>
    request<BackupJob>('/api/backups/jobs', {
      method: 'POST',
      body: JSON.stringify(job),
    }),
  deleteBackupJob: (id: string) =>
    request<{ ok: boolean }>(`/api/backups/jobs?id=${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  runBackupJob: (jobId: string) =>
    request<{ ok: boolean; snapshot: BackupSnapshot }>('/api/backups/run', {
      method: 'POST',
      body: JSON.stringify({ jobId }),
    }, BACKUP_TIMEOUT_MS),
  restoreBackupSnapshot: (snapshotId: string, passphrase?: string, sampleOnly = false) =>
    request<{ ok: boolean; result: BackupRestoreResult }>('/api/backups/restore', {
      method: 'POST',
      body: JSON.stringify({ snapshotId, passphrase: passphrase || undefined, sampleOnly }),
    }, BACKUP_TIMEOUT_MS),
  deleteBackupSnapshot: (snapshotId: string) =>
    request<{ ok: boolean }>(`/api/backups/snapshots?snapshotId=${encodeURIComponent(snapshotId)}`, {
      method: 'DELETE',
    }),

  getNotificationsConfig: () => request<NotificationPublicConfig>('/api/notifications/config'),
  saveNotificationsConfig: (cfg: NotificationUpdateRequest) =>
    request<NotificationPublicConfig>('/api/notifications/config', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),
  testNotification: (channel = 'all') =>
    request<{ ok: boolean; results: NotificationTestResult[] }>('/api/notifications/test', {
      method: 'POST',
      body: JSON.stringify({ channel }),
    }),

  getRemoteStatus: () => request<RemoteStatusResponse>('/api/remote/status'),
  saveRemoteConfig: (cfg: RemoteConfig) =>
    request<RemoteConfig>('/api/remote/config', {
      method: 'POST',
      body: JSON.stringify(cfg),
    }),
  tailscaleAction: (payload: {
    action: 'up' | 'down';
    authKey?: string;
    hostname?: string;
    acceptDns?: boolean;
  }) =>
    request<TailscaleActionResult>('/api/remote/tailscale', {
      method: 'POST',
      body: JSON.stringify(payload),
    }, LONG_TIMEOUT_MS),
  remoteQrUrl: (targetUrl: string) =>
    `/api/remote/qr?url=${encodeURIComponent(targetUrl)}`,

  getSystemUpdateStatus: () =>
    request<SystemUpdateStatus>('/api/system/update/status'),
  checkSystemUpdate: (includePrerelease?: boolean) =>
    request<SystemUpdateStatus>('/api/system/update/check', {
      method: 'POST',
      body: JSON.stringify(
        typeof includePrerelease === 'boolean' ? { includePrerelease } : {}
      ),
    }, LONG_TIMEOUT_MS),
  uploadSystemUpdateBundle: (file: File, expectedSha256?: string) => {
    const qs = expectedSha256?.trim()
      ? `?sha256=${encodeURIComponent(expectedSha256.trim().toLowerCase())}`
      : '';
    return request<{ ok: boolean; stagedBundle: SystemUpdateStagedBundle; status: SystemUpdateStatus }>(
      `/api/system/update/upload${qs}`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/octet-stream' },
        body: file,
      },
      BACKUP_TIMEOUT_MS
    );
  },
  applySystemUpdate: (payload: {
    password: string;
    useStaged?: boolean;
    includePrerelease?: boolean;
  }) =>
    request<{ ok: boolean; result: SystemUpdateActionResult }>('/api/system/update/apply', {
      method: 'POST',
      body: JSON.stringify(payload),
    }, BACKUP_TIMEOUT_MS),
  rollbackSystemUpdate: (password: string) =>
    request<{ ok: boolean; result: SystemUpdateActionResult }>('/api/system/update/rollback', {
      method: 'POST',
      body: JSON.stringify({ password }),
    }, LONG_TIMEOUT_MS),
  supportBundleUrl: () => '/api/system/support-bundle',
};

export function buildAppProxyUrl(app: Pick<AppItem, 'id' | 'indexPath' | 'scheme'>): string {
  const rawIndex = (app.indexPath || '').trim();
  const suffix =
    !rawIndex || rawIndex === '/' ? '/' : rawIndex.startsWith('/') ? rawIndex : `/${rawIndex}`;
  return `/app-proxy/${encodeURIComponent(app.id)}${suffix}`;
}

export function buildAppLaunchUrl(
  app: Pick<AppItem, 'port' | 'scheme' | 'indexPath' | 'portMappings'> & { id?: string }
): string {
  const scheme = app.scheme === 'https' ? 'https' : 'http';
  const local = app.portMappings?.some(p => p.raw?.startsWith('127.0.0.1:'));
  const browserHost =
    typeof window !== 'undefined' && window.location.hostname
      ? window.location.hostname
      : 'localhost';
  const browserHttps =
    typeof window !== 'undefined' && window.location.protocol === 'https:';
  const isBrowserLocalhost =
    browserHost === 'localhost' || browserHost === '127.0.0.1' || browserHost === '::1';

  const rawIndex = (app.indexPath || '').trim();
  if (app.scheme === 'tcp') return `${local ? '127.0.0.1' : browserHost}:${app.port}`;

  // Use authenticated KideaOS reverse proxy when accessing a loopback-only app from remote/mobile,
  // or when KideaOS is opened over HTTPS (prevents Mixed Content / unreachable 127.0.0.1).
  if (app.id && ((local && !isBrowserLocalhost) || (browserHttps && scheme === 'http'))) {
    return buildAppProxyUrl({ id: app.id, indexPath: app.indexPath, scheme: app.scheme });
  }

  const host = local ? '127.0.0.1' : browserHost;
  const suffix =
    !rawIndex || rawIndex === '/' ? '' : rawIndex.startsWith('/') ? rawIndex : `/${rawIndex}`;
  return app.port > 0 ? `${scheme}://${host}:${app.port}${suffix}` : `${scheme}://${host}${suffix}`;
}

export function subscribeAppJob(
  jobId: string,
  onEvent: (event: AppJobEvent) => void,
  onError?: (err: string) => void
): () => void {
  const es = new EventSource(`/api/appstore/jobs/${encodeURIComponent(jobId)}/stream`, {
    withCredentials: true,
  });
  let completed = false;
  es.addEventListener('progress', (evt) => {
    try {
      const parsed = JSON.parse((evt as MessageEvent).data) as AppJobEvent;
      onEvent(parsed);
      if (parsed.status === 'done' || parsed.status === 'error') {
        completed = true;
        es.close();
      }
    } catch {
      // ignore malformed event payload
    }
  });
  es.onerror = () => {
    if (!completed) {
      es.close();
      onError?.('Koneksi progres terputus.');
    }
  };
  return () => {
    completed = true;
    es.close();
  };
}

export function streamAppLogs(
  id: string,
  onLine: (line: string) => void,
  onError?: () => void
): () => void {
  const es = new EventSource(`/api/apps/logs/stream?id=${encodeURIComponent(id)}`, {
    withCredentials: true,
  });
  es.addEventListener('log', (evt) => {
    try {
      const parsed = JSON.parse((evt as MessageEvent).data) as { line?: string };
      if (parsed.line) onLine(parsed.line);
    } catch {
      // ignore malformed packet
    }
  });
  es.onerror = () => {
    onError?.();
  };
  return () => es.close();
}

export function connectTelemetryStream(
  onData: (data: { metrics: SystemMetrics; logs?: LogEntry[] }) => void,
  onStatus: (online: boolean) => void
): () => void {
  let es: EventSource | null = null;
  let closed = false;
  let retryTimer: number | null = null;
  let hiddenTimer: number | null = null;
  let backoffMs = 3000;

  const clearTimers = () => {
    if (retryTimer !== null) {
      window.clearTimeout(retryTimer);
      retryTimer = null;
    }
    if (hiddenTimer !== null) {
      window.clearTimeout(hiddenTimer);
      hiddenTimer = null;
    }
  };

  const closeStream = () => {
    if (es) {
      es.close();
      es = null;
    }
  };

  const connect = () => {
    if (closed || es) return;
    if (typeof document !== 'undefined' && document.hidden) return;
    es = new EventSource('/api/system/stream', { withCredentials: true });
    es.addEventListener('telemetry', (evt) => {
      backoffMs = 3000;
      onStatus(true);
      try {
        const parsed = JSON.parse((evt as MessageEvent).data);
        if (parsed?.metrics) {
          onData(parsed);
        }
      } catch {
        // ignore malformed packet
      }
    });
    es.onerror = () => {
      onStatus(false);
      closeStream();
      if (!closed && retryTimer === null && (typeof document === 'undefined' || !document.hidden)) {
        const delay = backoffMs;
        backoffMs = Math.min(20000, backoffMs * 2);
        retryTimer = window.setTimeout(() => {
          retryTimer = null;
          connect();
        }, delay);
      }
    };
  };

  const onVisibilityChange = () => {
    if (closed || typeof document === 'undefined') return;
    if (document.hidden) {
      if (retryTimer !== null) {
        window.clearTimeout(retryTimer);
        retryTimer = null;
      }
      if (hiddenTimer === null && es) {
        hiddenTimer = window.setTimeout(() => {
          hiddenTimer = null;
          closeStream();
        }, 5000);
      }
    } else {
      if (hiddenTimer !== null) {
        window.clearTimeout(hiddenTimer);
        hiddenTimer = null;
      }
      backoffMs = 3000;
      connect();
    }
  };

  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange);
  }
  connect();

  return () => {
    closed = true;
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityChange);
    }
    clearTimers();
    closeStream();
  };
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(val >= 100 ? 0 : 1)} ${units[idx]}`;
}

export function formatRateKBps(kbps: number): string {
  if (!kbps || kbps <= 0) return '0 KB/s';
  if (kbps >= 1024) {
    return `${(kbps / 1024).toFixed(1)} MB/s`;
  }
  return `${kbps.toFixed(1)} KB/s`;
}

export function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h ${mins}m`;
  if (hours > 0) return `${hours}h ${mins}m`;
  return `${mins}m`;
}
