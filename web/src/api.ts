// SPDX-License-Identifier: Apache-2.0

import type {
  AIConfig,
  AppItem,
  AppJobEvent,
  AppJobSnapshot,
  AppsResponse,
  AuthStatus,
  ChatResponse,
  CustomAppRequest,
  DiagnosisReport,
  FileItem,
  InstallRequest,
  LogEntry,
  PreflightResult,
  ServerNode,
  ServerSettings,
  ShareConfig,
  SMBRuntimeStatus,
  StorageOverview,
  StorageVolume,
  StoreStatus,
  SystemMetrics,
  UserAccount,
} from './types';

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    ...init,
  });
  if (!res.ok) {
    const text = await res.text();
    let msg = text || `HTTP ${res.status}`;
    try {
      const parsed = JSON.parse(text);
      if (parsed?.error) msg = parsed.error;
    } catch {
      // plain text fallback
    }
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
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
                  : 'Unggahan memerlukan akun administrator.')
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
  createUser: (payload: { username: string; displayName: string; role: 'admin' | 'viewer'; password: string }) =>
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
    }),
  execTerminal: (command: string) =>
    request<{ output: string }>('/api/terminal/exec', {
      method: 'POST',
      body: JSON.stringify({ command }),
    }),

  getStorageOverview: () => request<StorageOverview>('/api/storage/overview'),
  listFiles: (path: string) =>
    request<{ path: string; items: FileItem[]; volume?: StorageVolume | null }>(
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
  }) =>
    request<ShareConfig & { smbSynced?: boolean; smbError?: string }>('/api/storage/shares', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteShare: (id: string) =>
    request<{ ok: boolean; smbSynced?: boolean; smbError?: string }>(`/api/storage/shares?id=${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  syncSMBShares: () =>
    request<{ ok: boolean; smbStatus: SMBRuntimeStatus }>('/api/storage/shares/sync', {
      method: 'POST',
    }),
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
    }),
  getAppLogs: (id: string) =>
    request<{ id: string; logs: string[] }>(`/api/apps/logs?id=${encodeURIComponent(id)}`),
  getAppStoreStatus: () => request<StoreStatus>('/api/appstore/status'),
  syncAppStore: (force = false) =>
    request<{ ok: boolean; store: StoreStatus; appCount: number }>(
      `/api/appstore/sync${force ? '?force=1' : ''}`,
      { method: 'POST', body: JSON.stringify({ force }) }
    ),
  preflightApp: (id: string, composeYaml?: string) =>
    request<PreflightResult>('/api/appstore/preflight', {
      method: 'POST',
      body: JSON.stringify({ id, ...(composeYaml ? { composeYaml } : {}) }),
    }),
  installAppJob: (payload: InstallRequest) =>
    request<{ ok: boolean; jobId: string; appId: string; resolvedPort: number }>(
      '/api/appstore/install',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  updateAppJob: (id: string) =>
    request<{ ok: boolean; jobId: string; appId: string }>('/api/appstore/update', {
      method: 'POST',
      body: JSON.stringify({ id }),
    }),
  uninstallAppJob: (id: string, deleteData = false) =>
    request<{ ok: boolean; jobId: string; appId: string; deleteData: boolean }>(
      '/api/appstore/uninstall',
      { method: 'POST', body: JSON.stringify({ id, deleteData }) }
    ),
  deployCustomApp: (payload: CustomAppRequest) =>
    request<{ ok: boolean; jobId: string; app: AppItem; resolvedPort: number }>(
      '/api/appstore/custom',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  listAppJobs: () => request<{ jobs: AppJobSnapshot[] }>('/api/appstore/jobs'),

  getFleetNodes: () =>
    request<{ nodes: ServerNode[]; enrollCommand: string }>('/api/fleet/nodes'),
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
  diagnose: () => request<DiagnosisReport>('/api/ai/diagnose'),
  aiChat: (question: string) =>
    request<ChatResponse>('/api/ai/chat', {
      method: 'POST',
      body: JSON.stringify({ question }),
    }),
  remediate: (actionId: string) =>
    request<{ ok: boolean; message: string }>('/api/ai/remediate', {
      method: 'POST',
      body: JSON.stringify({ actionId }),
    }),
};

export function buildAppLaunchUrl(app: Pick<AppItem, 'port' | 'scheme' | 'indexPath' | 'portMappings'>): string {
  const scheme = app.scheme === 'https' ? 'https' : 'http';
  const local = app.portMappings?.some(p => p.raw?.startsWith('127.0.0.1:'));
  const host = local ? '127.0.0.1' :
    typeof window !== 'undefined' && window.location.hostname
      ? window.location.hostname
      : 'localhost';
  const rawIndex = (app.indexPath || '').trim();
  if (app.scheme === 'tcp') return `${host}:${app.port}`;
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
  onData: (data: { metrics: SystemMetrics; logs: LogEntry[] }) => void,
  onStatus: (online: boolean) => void
): () => void {
  let es: EventSource | null = null;
  let closed = false;
  let retryTimer: number | null = null;

  const connect = () => {
    if (closed) return;
    es = new EventSource('/api/system/stream', { withCredentials: true });
    es.addEventListener('telemetry', (evt) => {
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
      es?.close();
      es = null;
      if (!closed && retryTimer === null) {
        retryTimer = window.setTimeout(() => {
          retryTimer = null;
          connect();
        }, 3000);
      }
    };
  };

  connect();
  return () => {
    closed = true;
    if (retryTimer !== null) window.clearTimeout(retryTimer);
    es?.close();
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
