// SPDX-License-Identifier: Apache-2.0
import type { StorageOverview, SystemMetrics, UserAccount } from '../types';
import { isPreviewRuntime } from './runtimeMode';

export type UiMode = 'simple' | 'advanced';
export type InstallPath = 'diy' | 'kidea-nas' | 'it-partner';
export type SetupGoal = 'share-folder' | 'photos' | 'computer-backup';

export interface TechnicianAccessState {
  enabled: boolean;
  technicianName: string;
  grantedAt: string | null;
  revokedAt: string | null;
}

export interface BeginnerSetupState {
  demo?: boolean;
  remoteConfirmedBy?: string;
  goal: SetupGoal;
  installPath: InstallPath;
  currentStep: 1 | 2 | 3 | 4 | 5;
  ownerAccountUsername: string | null;
  technicianAccess: TechnicianAccessState;
  deviceChecked: boolean;
  selectedDiskMount: string | null;
  shareFolderName: string;
  sharePath: string;
  shareCreated: boolean;
  shareAllowedUsers: string[];
  sampleFileCreatedLocally: boolean;
  remoteAccessConfirmedByUser: boolean;
  remoteAccessConfirmedAt: string | null;
  backupTargetPath: string;
  backupCopied: boolean;
  backupOnSeparateDeviceVerified: boolean;
  backupPhysicalStatusNote: string;
  restoreTested: boolean;
  restoreTargetPath: string | null;
  lastRestoreVerifiedAt: string | null;
}

const UI_MODE_KEY = 'kidea.ui.mode.v1';
const setupKey = (preview: boolean) => preview ? 'kidea.beginner.setup.preview.v1' : 'kidea.beginner.setup.v1';

export const DEFAULT_SETUP_STATE: BeginnerSetupState = {
  goal: 'share-folder',
  installPath: 'kidea-nas',
  currentStep: 1,
  ownerAccountUsername: null,
  technicianAccess: {
    enabled: false,
    technicianName: '',
    grantedAt: null,
    revokedAt: null,
  },
  deviceChecked: false,
  selectedDiskMount: null,
  shareFolderName: 'Dokumen-Keluarga',
  sharePath: '/Dokumen-Keluarga',
  shareCreated: false,
  shareAllowedUsers: [],
  sampleFileCreatedLocally: false,
  remoteAccessConfirmedByUser: false,
  remoteAccessConfirmedAt: null,
  backupTargetPath: '/Backups/Cadangan-Terpisah',
  backupCopied: false,
  backupOnSeparateDeviceVerified: false,
  backupPhysicalStatusNote: 'Lokasi fisik perangkat terpisah belum bisa diverifikasi',
  restoreTested: false,
  restoreTargetPath: null,
  lastRestoreVerifiedAt: null,
};

export function loadUiMode(): UiMode {
  try {
    const val = window.localStorage.getItem(UI_MODE_KEY);
    return val === 'advanced' ? 'advanced' : 'simple';
  } catch {
    return 'simple';
  }
}

export function saveUiMode(mode: UiMode): boolean {
  try {
    window.localStorage.setItem(UI_MODE_KEY, mode);
    return true;
  } catch {
    return false;
  }
}

export function normalizeSetupState(rawInput: unknown): BeginnerSetupState {
  if (!rawInput || typeof rawInput !== 'object' || Array.isArray(rawInput)) {
    return DEFAULT_SETUP_STATE;
  }
  const parsed = rawInput as Partial<BeginnerSetupState> & {
    sampleFileCreated?: boolean;
    sampleFileVerified?: boolean;
  };
  const step = parsed.currentStep;
  const validStep = step === 1 || step === 2 || step === 3 || step === 4 || step === 5 ? step : 1;
  const installPath: InstallPath =
    parsed.installPath === 'diy' ||
    parsed.installPath === 'kidea-nas' ||
    parsed.installPath === 'it-partner'
      ? parsed.installPath
      : 'kidea-nas';

  return {
    ...DEFAULT_SETUP_STATE,
    ...parsed,
    goal: 'share-folder',
    installPath,
    currentStep: validStep,
    sampleFileCreatedLocally: Boolean(
      parsed.sampleFileCreatedLocally ?? parsed.sampleFileCreated ?? parsed.sampleFileVerified
    ),
    remoteAccessConfirmedByUser: Boolean(parsed.remoteAccessConfirmedByUser),
    backupOnSeparateDeviceVerified: Boolean(parsed.backupOnSeparateDeviceVerified),
    shareFolderName: sanitizeShareFolderName(parsed.shareFolderName || 'Dokumen-Keluarga'),
    shareAllowedUsers: Array.isArray(parsed.shareAllowedUsers) ? parsed.shareAllowedUsers : [],
    technicianAccess: {
      ...DEFAULT_SETUP_STATE.technicianAccess,
      ...(parsed.technicianAccess || {}),
    },
  };
}

export function loadSetupState(preview = false): BeginnerSetupState {
  try {
    const raw = window.localStorage.getItem(setupKey(preview));
    if (!raw) return DEFAULT_SETUP_STATE;
    return normalizeSetupState(JSON.parse(raw));
  } catch {
    return DEFAULT_SETUP_STATE;
  }
}

export function saveSetupState(state: BeginnerSetupState, preview = false): boolean {
  try {
    window.localStorage.setItem(setupKey(preview), JSON.stringify(state));
    return true;
  } catch {
    return false;
  }
}

export function sanitizeShareFolderName(raw: string): string {
  const cleaned = raw
    .trim()
    .replace(/[^a-zA-Z0-9_-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return cleaned || 'Dokumen-Keluarga';
}

export function getSampleFileStatus(
  state: BeginnerSetupState,
  isPreview: boolean
): { created: boolean; label: string } {
  if (!state.sampleFileCreatedLocally) {
    return { created: false, label: 'Belum dibuat' };
  }
  return {
    created: true,
    label: isPreview ? 'File contoh dibuat di perangkat ini' : 'File contoh dibuat',
  };
}

export function getRemoteAccessStatus(
  state: BeginnerSetupState,
  isPreview: boolean
): { confirmed: boolean; label: string } {
  if (isPreview) {
    return {
      confirmed: false,
      label: 'Mode demo: berbagi ke perangkat lain belum aktif',
    };
  }
  if (!state.remoteAccessConfirmedByUser) {
    return {
      confirmed: false,
      label: 'Belum dikonfirmasi dari perangkat lain',
    };
  }
  return {
    confirmed: true,
    label: state.remoteConfirmedBy ? 'Dikonfirmasi oleh ' + state.remoteConfirmedBy : 'Dikonfirmasi pengguna',
  };
}

export function getBackupStatuses(
  state: BeginnerSetupState,
  isPreview: boolean
): {
  copied: { ok: boolean; label: string };
  separateDevice: { verified: boolean; label: string };
  restored: { ok: boolean; label: string };
} {
  const copied = !state.backupCopied
    ? { ok: false, label: 'Belum disalin' }
    : {
        ok: true,
        label: isPreview ? 'Cadangan disalin (Mode demo)' : 'Cadangan disalin',
      };

  const separateDevice =
    !isPreview && state.backupOnSeparateDeviceVerified
      ? { verified: true, label: 'Cadangan berada di perangkat terpisah' }
      : {
          verified: false,
          label:
            state.backupPhysicalStatusNote ||
            'Lokasi fisik perangkat terpisah belum bisa diverifikasi',
        };

  const restored = !state.restoreTested
    ? { ok: false, label: 'Pemulihan belum diuji' }
    : isPreview
    ? { ok: false, label: 'Simulasi pemulihan lokal (Mode demo)' }
    : { ok: true, label: 'File berhasil dipulihkan' };

  return { copied, separateDevice, restored };
}

export function getSetupProgress(
  state: BeginnerSetupState,
  metrics: SystemMetrics | null,
  overview: StorageOverview | null,
  user?: UserAccount,
) {
  const preview = isPreviewRuntime(metrics);
  const owner = Boolean(state.ownerAccountUsername || (user?.role === 'admin' && user.hasPassword));
  const disk = (overview?.disks ?? metrics?.disks ?? []).some(d =>
    d.totalBytes > 0 && (!state.selectedDiskMount || d.mountPoint === state.selectedDiskMount)
  );
  const share = overview?.shares?.find(s => s.path === state.sharePath && s.protocol?.toUpperCase().includes('SMB'));
  const allowed = share?.allowedUsers ?? (preview ? state.shareAllowedUsers : []);
  const configured = Boolean(state.shareCreated && share?.enabled && allowed.length);
  const remote = getRemoteAccessStatus(state, preview);
  const sample = getSampleFileStatus(state, preview);
  const backup = getBackupStatuses(state, preview);
  const stages = [
    owner,
    state.deviceChecked && disk,
    configured,
    sample.created && (preview || remote.confirmed),
    backup.copied.ok && (preview ? state.restoreTested : backup.restored.ok),
  ];
  const firstMissing = stages.indexOf(false);
  const completed = firstMissing === -1 ? 5 : firstMissing;
  const nextStep = Math.min(completed + 1, 5) as BeginnerSetupState['currentStep'];
  const action = [
    'Siapkan akun', 'Periksa perangkat', 'Bagikan folder',
    sample.created ? 'Periksa akses' : 'Uji file contoh',
    backup.copied.ok ? 'Uji pemulihan' : 'Buat cadangan', 'Buka File Saya',
  ][completed];
  return { stages, completed, nextStep, action, preview, configured, allowed, sample, remote, backup };
}

export type SetupProgress = ReturnType<typeof getSetupProgress>;
