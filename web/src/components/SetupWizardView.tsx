// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import {
  AlertTriangle,
  Archive,
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle2,
  ChevronDown,
  Copy,
  FileCheck2,
  FolderCheck,
  Lock,
  RefreshCw,
  RotateCcw,
  Shield,
  ShieldAlert,
  UserCheck,
  Wifi,
} from 'lucide-react';
import { api, formatBytes } from '../api';
import type { NavPage, StorageOverview, SystemMetrics, UserAccount } from '../types';
import { translateFriendlyError, type FriendlyGuidance } from '../utils/friendlyErrors';
import { validatePassword } from '../utils/passwordValidation';
import { isPreviewRuntime } from '../utils/runtimeMode';
import {
  getBackupStatuses,
  getRemoteAccessStatus,
  getSampleFileStatus,
  sanitizeShareFolderName,
  type BeginnerSetupState,
  type InstallPath,
} from '../utils/setupStore';
import { LearnButton } from './ui/LearnButton';
import type { WindowId } from './ui/WindowManager';

interface SetupWizardViewProps {
  metrics: SystemMetrics;
  online: boolean;
  authEnabled: boolean;
  currentUser?: UserAccount;
  setupState: BeginnerSetupState;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onAuthChanged: () => void;
  onNavigate: (page: NavPage) => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

const STEP_SHORT_TITLES: Record<1 | 2 | 3 | 4 | 5, string> = {
  1: 'Siapkan folder bersama',
  2: 'Periksa disk tanpa mengubah data',
  3: 'Buat folder bersama',
  4: 'Uji file contoh',
  5: 'Backup & uji pemulihan',
};

function isSystemDiskMount(mount: string): boolean {
  const m = mount.trim();
  return m === '/' || m === '/boot' || m === '/boot/efi' || /^[A-Za-z]:\\?$/.test(m);
}

export const SetupWizardView: React.FC<SetupWizardViewProps> = ({
  metrics,
  online,
  setupState,
  onUpdateSetup,
  onAuthChanged,
  onNavigate,
  onOpenWindow,
  onToast,
}) => {
  const isPreview = isPreviewRuntime(metrics);
  const step = setupState.currentStep;

  const [users, setUsers] = useState<UserAccount[]>([]);
  const [overview, setOverview] = useState<StorageOverview | null>(null);
  const [loadingCheck, setLoadingCheck] = useState(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [friendlyErr, setFriendlyErr] = useState<FriendlyGuidance | null>(null);
  const [mobileProgressOpen, setMobileProgressOpen] = useState(false);

  // Step 1 owner setup (only shown when no admin with password exists, or if user expands optional path/tech)
  const [showPathOptions, setShowPathOptions] = useState(false);
  const [ownerUsername, setOwnerUsername] = useState(
    setupState.ownerAccountUsername || 'pemilik'
  );
  const [ownerDisplayName, setOwnerDisplayName] = useState('Pemilik NAS');
  const [ownerPassword, setOwnerPassword] = useState('');
  const [techName, setTechName] = useState(
    setupState.technicianAccess.technicianName || 'Mitra-IT'
  );
  const [allowTech, setAllowTech] = useState(setupState.technicianAccess.enabled);

  // Step 2 separate Admin format (never runs automatically)
  const [showAdminFormat, setShowAdminFormat] = useState(false);
  const [formatDiskTarget, setFormatDiskTarget] = useState<string>('');
  const [formatPhrase, setFormatPhrase] = useState('');

  // Step 3 share state
  const [folderInput, setFolderInput] = useState(setupState.shareFolderName);
  const [selectedUsers, setSelectedUsers] = useState<string[]>(setupState.shareAllowedUsers);
  const [copiedAddr, setCopiedAddr] = useState<'win' | 'mac' | null>(null);

  // Step 4 file content preview
  const [samplePreview, setSamplePreview] = useState<string | null>(null);

  // Step 5 backup path & restore preview
  const [backupPathInput, setBackupPathInput] = useState(setupState.backupTargetPath);
  const [restoredContentPreview, setRestoredContentPreview] = useState<string | null>(null);

  const primaryIp =
    metrics.netInterfaces?.find((n) => n.ipv4)?.ipv4 ||
    (typeof window !== 'undefined' ? window.location.hostname : 'kidea.local') ||
    'kidea.local';

  const loadEnvironmentCheck = async () => {
    setLoadingCheck(true);
    setFriendlyErr(null);
    try {
      const [uList, ov] = await Promise.all([api.listUsers(), api.getStorageOverview()]);
      setUsers(uList);
      setOverview(ov);

      const configuredOwner = uList.find((u) => u.role === 'admin' && u.hasPassword);
      if (configuredOwner && !setupState.ownerAccountUsername) {
        onUpdateSetup({
          ...setupState,
          ownerAccountUsername: configuredOwner.username,
          deviceChecked: true,
          selectedDiskMount: setupState.selectedDiskMount || ov.disks[0]?.mountPoint || null,
          shareAllowedUsers:
            setupState.shareAllowedUsers.length > 0
              ? setupState.shareAllowedUsers
              : [configuredOwner.username],
        });
      }

      if (selectedUsers.length === 0 && uList.length > 0) {
        const defUser = configuredOwner?.username || uList[0].username;
        setSelectedUsers([defUser]);
      }
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'pemeriksaan perangkat dan pengguna'));
    } finally {
      setLoadingCheck(false);
    }
  };

  useEffect(() => {
    loadEnvironmentCheck();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const validExistingOwner = users.find((u) => u.role === 'admin' && u.hasPassword);

  const setStep = (nextStep: 1 | 2 | 3 | 4 | 5) => {
    setFriendlyErr(null);
    setMobileProgressOpen(false);
    onUpdateSetup({ ...setupState, currentStep: nextStep });
  };

  const handleSelectInstallPath = (installPath: InstallPath) => {
    onUpdateSetup({ ...setupState, installPath });
  };

  // Step 1 submit: Never asks to create a second account if a valid owner already exists; never skips setting owner on brand new device.
  const handleStep1Continue = async (e: React.FormEvent) => {
    e.preventDefault();
    setFriendlyErr(null);

    const nowStamp = new Date().toLocaleString('id-ID');
    const techPatch =
      setupState.installPath === 'it-partner'
        ? {
            enabled: allowTech,
            technicianName: techName.trim() || 'Mitra-IT',
            grantedAt: allowTech ? setupState.technicianAccess.grantedAt || nowStamp : null,
            revokedAt: allowTech ? null : nowStamp,
          }
        : setupState.technicianAccess;

    // If valid owner account already exists and user isn't registering another, reuse directly!
    if (validExistingOwner) {
      onUpdateSetup({
        ...setupState,
        ownerAccountUsername: validExistingOwner.username,
        technicianAccess: techPatch,
        shareAllowedUsers:
          selectedUsers.length > 0 ? selectedUsers : [validExistingOwner.username],
        currentStep: 2,
      });
      if (selectedUsers.length === 0) setSelectedUsers([validExistingOwner.username]);
      return;
    }

    // New device activation: validate owner username & strong password (8+ chars, letters + numbers)
    const uname = ownerUsername.trim().toLowerCase().replace(/[^a-z0-9_-]/g, '');
    if (!uname) {
      setFriendlyErr({
        title: 'Username pemilik belum diisi',
        summary: 'Masukkan username singkat tanpa spasi untuk akun Pemilik perangkat.',
        nextSteps: ['Contoh: "budi" atau "pemilik".'],
      });
      return;
    }

    const pwdError = validatePassword(ownerPassword);
    if (pwdError) {
      setFriendlyErr({
        title: 'Kata sandi belum memenuhi syarat keamanan',
        summary: pwdError,
        nextSteps: ['Contoh yang valid: "Kidea2026" atau "Rumahku99".'],
      });
      return;
    }

    setBusyAction('owner');
    try {
      const currentUsers = await api.listUsers();
      const existing = currentUsers.find((u) => u.username.toLowerCase() === uname);
      if (!existing) {
        await api.createUser({
          username: uname,
          displayName: ownerDisplayName.trim() || uname,
          role: 'admin',
          password: ownerPassword,
        });
        onToast('success', `Akun Pemilik "${uname}" berhasil disiapkan.`);
      } else {
        await api.setPassword(existing.username, ownerPassword);
        onToast('success', `Kata sandi akun Pemilik "${existing.username}" disimpan.`);
      }

      const refreshed = await api.listUsers();
      setUsers(refreshed);
      onUpdateSetup({
        ...setupState,
        ownerAccountUsername: uname,
        technicianAccess: techPatch,
        shareAllowedUsers: selectedUsers.length > 0 ? selectedUsers : [uname],
        currentStep: 2,
      });
      if (selectedUsers.length === 0) setSelectedUsers([uname]);
      onAuthChanged();
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'menyiapkan akun Pemilik'));
    } finally {
      setBusyAction(null);
    }
  };

  // Step 3: Idempotent folder + share creation (no guest, no internet exposure)
  const handleCreateShareFolder = async (e: React.FormEvent) => {
    e.preventDefault();
    setFriendlyErr(null);
    const cleanName = sanitizeShareFolderName(folderInput);
    const sharePath = `/${cleanName}`;

    if (selectedUsers.length === 0) {
      setFriendlyErr({
        title: 'Pilih minimal satu pengguna yang diizinkan',
        summary: 'Tamu tanpa akun tidak diizinkan demi keamanan data keluarga atau kantor Anda.',
        nextSteps: ['Centang minimal satu nama pengguna di daftar sebelah.'],
      });
      return;
    }

    setBusyAction('share');
    try {
      const [rootList, ov] = await Promise.all([api.listFiles('/'), api.getStorageOverview()]);
      if (!rootList.items.some((it) => it.isDir && it.path.toLowerCase() === sharePath.toLowerCase())) {
        await api.createFolder(sharePath);
      }
      const existingShare = ov.shares.find(
        (s) =>
          s.path.toLowerCase() === sharePath.toLowerCase() ||
          s.name.toLowerCase() === cleanName.toLowerCase()
      );
      if (!existingShare) {
        await api.addShare({
          name: cleanName,
          path: sharePath,
          protocol: 'SMB',
          access: 'Read/Write',
          description: `Folder berbagi jaringan lokal untuk ${selectedUsers.join(', ')}`,
          allowedUsers: selectedUsers,
        });
      } else {
        await api.updateShareUsers(existingShare.id, selectedUsers);
      }

      setOverview(await api.getStorageOverview());
      onUpdateSetup({
        ...setupState,
        shareFolderName: cleanName,
        sharePath,
        shareCreated: true,
        shareAllowedUsers: selectedUsers,
      });
      onToast(
        'success',
        isPreview
          ? `Folder ${cleanName} dibuat lokal (Mode demo: berbagi jaringan belum aktif).`
          : `Berbagi folder "${cleanName}" siap untuk ${selectedUsers.join(', ')}.`
      );
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'menyiapkan berbagi folder'));
    } finally {
      setBusyAction(null);
    }
  };

  // Step 4: Create & read local sample file (never claims remote access is proven!)
  const handleCreateSampleFile = async () => {
    setFriendlyErr(null);
    const sharePath = setupState.sharePath || `/${sanitizeShareFolderName(folderInput)}`;
    const samplePath = `${sharePath}/halo-kidea.txt`;
    const sampleText = [
      'Halo dari KIDEA Control!',
      `Folder berbagi : ${setupState.shareFolderName}`,
      `Pengguna diizinkan : ${setupState.shareAllowedUsers.join(', ') || 'Pemilik'}`,
      `Dibuat pada : ${new Date().toISOString()}`,
      'File contoh ini dibuat di perangkat ini untuk uji awal.',
    ].join('\n');

    setBusyAction('sample');
    try {
      await api.writeFile(samplePath, sampleText);
      const readBack = await api.readFile(samplePath);
      if (!readBack.content.includes('Halo dari KIDEA Control!')) {
        throw new Error('File contoh gagal dibaca ulang');
      }
      setSamplePreview(readBack.content);
      onUpdateSetup({
        ...setupState,
        sampleFileCreatedLocally: true,
      });
      onToast(
        'success',
        isPreview
          ? 'File contoh dibuat di perangkat ini (Mode demo).'
          : 'File contoh dibuat. Uji membukanya dari komputer/HP lain di bawah.'
      );
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'membuat file contoh'));
    } finally {
      setBusyAction(null);
    }
  };

  // Step 5a: Copy sample file to separate backup folder & check honestly if physical device differs
  const handleCopyBackup = async () => {
    setFriendlyErr(null);
    const cleanTarget =
      '/' + backupPathInput.trim().replace(/^\/+|\/+$/g, '').replace(/\.\./g, '') ||
      '/Backups/Cadangan-Terpisah';
    const sharePath = setupState.sharePath || `/${setupState.shareFolderName}`;

    if (cleanTarget.toLowerCase() === sharePath.toLowerCase()) {
      setFriendlyErr({
        title: 'Pilih lokasi yang berbeda dari folder berbagi',
        summary: 'Menyalin cadangan ke folder yang sama tidak melindungi file jika folder tersebut terhapus.',
        nextSteps: ['Gunakan lokasi cadangan berbeda seperti /Backups/Cadangan-Terpisah.'],
      });
      return;
    }

    setBusyAction('backup-copy');
    try {
      const samplePath = `${sharePath}/halo-kidea.txt`;
      let content = samplePreview;
      if (!content) {
        try {
          content = (await api.readFile(samplePath)).content;
        } catch {
          content = `Salinan contoh KIDEA (${new Date().toISOString()})`;
          await api.writeFile(samplePath, content);
        }
      }

      await api.createFolder(cleanTarget);
      await api.writeFile(`${cleanTarget}/halo-kidea-backup.txt`, content);

      // Honestly detect whether backup physically sits on a separate disk/device
      const disks = overview?.disks || metrics.disks;
      const separatePhysicalDisk = !isPreview && disks.length > 1;
      const physicalNote = separatePhysicalDisk
        ? 'Terdeteksi lebih dari satu disk fisik di sistem (pastikan tujuan mengarah ke disk kedua).'
        : disks.length <= 1
        ? 'Lokasi fisik perangkat terpisah belum bisa diverifikasi (hanya 1 penyimpanan terdeteksi)'
        : 'Lokasi fisik perangkat terpisah belum bisa diverifikasi';

      onUpdateSetup({
        ...setupState,
        backupTargetPath: cleanTarget,
        backupCopied: true,
        backupOnSeparateDeviceVerified: false,
        backupPhysicalStatusNote: physicalNote,
        restoreTested: false,
      });
      onToast(
        'info',
        'Cadangan disalin. Lanjutkan dengan Uji Pemulihan ke lokasi alternatif.'
      );
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'menyalin file ke folder cadangan'));
    } finally {
      setBusyAction(null);
    }
  };

  // Step 5b: Restore test to alternative path (never overwrites original file)
  const handleTestRestoreAlternative = async () => {
    setFriendlyErr(null);
    const backupFile = `${setupState.backupTargetPath}/halo-kidea-backup.txt`;
    const altFolder = '/Backups/Uji-Pemulihan';
    const altFile = `${altFolder}/halo-kidea-pulih.txt`;

    setBusyAction('restore-test');
    try {
      const backupRead = await api.readFile(backupFile);
      await api.createFolder(altFolder);
      await api.writeFile(altFile, backupRead.content);
      const restoredRead = await api.readFile(altFile);

      if (restoredRead.content !== backupRead.content) {
        throw new Error('Isi file hasil pemulihan tidak cocok');
      }

      setRestoredContentPreview(restoredRead.content);
      onUpdateSetup({
        ...setupState,
        restoreTested: true,
        restoreTargetPath: altFile,
        lastRestoreVerifiedAt: new Date().toLocaleTimeString('id-ID'),
      });
      onToast(
        'success',
        isPreview
          ? 'Simulasi pemulihan lokal berhasil dijalankan.'
          : 'File berhasil dipulihkan ke lokasi alternatif tanpa menimpa file asli.'
      );
    } catch (err) {
      setFriendlyErr(translateFriendlyError(err, 'menguji pemulihan ke lokasi alternatif'));
    } finally {
      setBusyAction(null);
    }
  };

  const sampleStatus = getSampleFileStatus(setupState, isPreview);
  const remoteStatus = getRemoteAccessStatus(setupState, isPreview);
  const backupStatuses = getBackupStatuses(setupState, isPreview);

  const nonSystemDisks = (overview?.disks || metrics.disks).filter(
    (d) => !isSystemDiskMount(d.mountPoint)
  );
  const winShareAddr = `\\\\${primaryIp}\\${setupState.shareFolderName}`;
  const macShareAddr = `smb://${primaryIp}/${setupState.shareFolderName}`;

  const copyAddr = (kind: 'win' | 'mac', val: string) => {
    navigator.clipboard?.writeText(val);
    setCopiedAddr(kind);
    onToast('info', `Alamat folder untuk ${kind === 'win' ? 'Windows' : 'Mac'} disalin.`);
    window.setTimeout(() => setCopiedAddr(null), 1800);
  };

  const isStepComplete = (n: 1 | 2 | 3 | 4 | 5) =>
    (n === 1 && Boolean(validExistingOwner || setupState.ownerAccountUsername)) ||
    (n === 2 && setupState.deviceChecked) ||
    (n === 3 && setupState.shareCreated) ||
    (n === 4 && setupState.sampleFileCreatedLocally) ||
    (n === 5 && setupState.restoreTested);

  return (
    <div className="max-w-[1160px] mx-auto px-3 sm:px-5 lg:px-6 pt-4 pb-12 space-y-4">
      {/* Header */}
      <div className="kidea-panel p-4 sm:p-5 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg sm:text-xl font-medium text-[var(--text-primary)]">
            Siapkan Folder Bersama
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            Panduan bertahap tanpa terminal. Kemajuan Anda tersimpan otomatis jika halaman ditutup atau koneksi terputus.
          </p>
        </div>

        <button
          type="button"
          onClick={() => onNavigate('dashboard')}
          className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
        >
          <ArrowLeft className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          <span>Kembali ke Beranda</span>
        </button>
      </div>

      {/* Preview Mode Honest Banner */}
      {isPreview && (
        <div
          role="status"
          className="kidea-panel border border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)] p-3.5 flex items-start gap-2.5 text-xs"
        >
          <AlertTriangle
            className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5"
            strokeWidth={1.5}
          />
          <div>
            <span className="font-medium text-[var(--text-primary)]">
              Mode demo: berbagi ke perangkat lain belum aktif.{' '}
            </span>
            <span className="text-[var(--text-secondary)]">
              Di Windows Preview, pembuatan folder & file berjalan lokal di perangkat ini saja. Berbagi ke komputer/HP lain serta pemulihan penuh baru aktif saat dijalankan di KideaOS Linux.
            </span>
          </div>
        </div>
      )}

      {/* Offline / Friendly Error Banner */}
      {(!online || friendlyErr) && (
        <div
          role="alert"
          className="kidea-panel border border-[var(--status-danger)]/45 bg-[var(--status-danger-bg)] p-4 space-y-2 text-xs"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="font-medium text-[var(--text-primary)]">
              {friendlyErr ? friendlyErr.title : 'Koneksi terputus sementara'}
            </div>
            <button
              type="button"
              onClick={loadEnvironmentCheck}
              className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>Coba Lagi</span>
            </button>
          </div>
          <p className="text-[var(--text-secondary)]">
            {friendlyErr
              ? friendlyErr.summary
              : 'Kemajuan Anda aman. Sambungkan ulang jaringan lokal lalu klik Coba Lagi.'}
          </p>
          {friendlyErr && (
            <ul className="list-disc pl-5 space-y-0.5 text-[var(--text-primary)]">
              {friendlyErr.nextSteps.map((s) => (
                <li key={s}>{s}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      {/* Compact Mobile Progress Bar + Toggleable "Lihat progres" (390px friendly) */}
      <div className="sm:hidden kidea-panel p-3.5 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="text-xs font-medium text-[var(--text-primary)] truncate">
              Langkah {step} dari 5 · {STEP_SHORT_TITLES[step]}
            </div>
          </div>
          <button
            type="button"
            onClick={() => setMobileProgressOpen((v) => !v)}
            aria-expanded={mobileProgressOpen}
            className="kidea-btn-secondary inline-flex items-center gap-1 px-3 min-h-[44px] text-xs shrink-0"
          >
            <span>Lihat progres</span>
            <ChevronDown
              className={`w-4 h-4 transition-transform ${mobileProgressOpen ? 'rotate-180' : ''}`}
              strokeWidth={1.5}
            />
          </button>
        </div>

        {mobileProgressOpen && (
          <div className="pt-2 border-t border-[var(--border-subtle)] space-y-1.5">
            {([1, 2, 3, 4, 5] as const).map((n) => (
              <button
                key={n}
                type="button"
                onClick={() => setStep(n)}
                className={`w-full min-h-[44px] px-3 py-2 rounded-xl border text-left text-xs font-medium flex items-center justify-between gap-2 ${
                  step === n
                    ? 'kidea-tab-active border-[var(--accent)]'
                    : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                }`}
              >
                <span>
                  Langkah {n} dari 5 · {STEP_SHORT_TITLES[n]}
                </span>
                {isStepComplete(n) && (
                  <CheckCircle2 className="w-4 h-4 text-[var(--status-success)] shrink-0" strokeWidth={1.5} />
                )}
              </button>
            ))}
          </div>
        )}
      </div>

      {/* Desktop Stepper */}
      <nav aria-label="Tahapan setup" className="hidden sm:grid sm:grid-cols-5 gap-2">
        {([1, 2, 3, 4, 5] as const).map((num) => {
          const active = step === num;
          return (
            <button
              key={num}
              type="button"
              onClick={() => setStep(num)}
              aria-current={active ? 'step' : undefined}
              className={`min-h-[44px] px-3 py-2 rounded-xl border text-left text-xs font-medium flex items-center justify-between gap-2 transition-colors ${
                active
                  ? 'kidea-tab-active border-[var(--accent)]'
                  : 'bg-[var(--bg-card)] border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span className="truncate">
                {num}. {STEP_SHORT_TITLES[num]}
              </span>
              {isStepComplete(num) && (
                <CheckCircle2
                  className="w-4 h-4 text-[var(--status-success)] shrink-0"
                  strokeWidth={1.5}
                />
              )}
            </button>
          );
        })}
      </nav>

      {/* STEP 1: Satu Aksi Utama + Penetapan Pemilik Hanya Jika Belum Ada */}
      {step === 1 && (
        <section className="kidea-panel p-5 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="kidea-widget-title text-[var(--text-primary)]">
                Langkah 1 dari 5 — Siapkan folder bersama
              </h2>
              <p className="text-xs text-[var(--text-secondary)] mt-1">
                Tujuan awal ini membuat satu folder yang bisa dibuka anggota terpilih lalu memastikan filenya aman dengan cadangan.
              </p>
            </div>
            <LearnButton topic="goal" />
          </div>

          <form onSubmit={handleStep1Continue} className="space-y-4">
            {/* Valid existing owner detected -> DO NOT ask to create a second account! */}
            {validExistingOwner ? (
              <div className="rounded-2xl border border-[var(--status-success)]/40 bg-[var(--status-success-bg)] p-4 flex flex-wrap items-center justify-between gap-3 text-xs">
                <div className="flex items-start gap-2.5">
                  <Shield className="w-5 h-5 text-[var(--status-success)] shrink-0 mt-0.5" strokeWidth={1.5} />
                  <div>
                    <div className="text-sm font-medium text-[var(--text-primary)]">
                      Akun pemilik aktif sudah tersedia: {validExistingOwner.displayName} (@{validExistingOwner.username})
                    </div>
                    <p className="text-[var(--text-secondary)] mt-0.5">
                      Anda tidak perlu membuat akun kedua. Langsung lanjutkan untuk memeriksa disk dan menyiapkan folder pertama.
                    </p>
                  </div>
                </div>
              </div>
            ) : (
              /* New device / no passworded owner yet -> Require creating/securing owner with consistent 8-char rule */
              <div className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3 text-xs">
                <div className="flex items-start gap-2.5">
                  <Shield className="w-4 h-4 text-[var(--accent)] shrink-0 mt-0.5" strokeWidth={1.5} />
                  <div>
                    <div className="text-sm font-medium text-[var(--text-primary)]">
                      Tetapkan Pemilik Perangkat Pertama Kali
                    </div>
                    <p className="kidea-caption mt-0.5">
                      Perangkat baru wajib memiliki kata sandi pemilik pribadi (minimal 8 karakter, kombinasi huruf dan angka). Tidak ada kata sandi default bersama.
                    </p>
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                  <div>
                    <label className="block text-xs text-[var(--text-secondary)] mb-1">
                      Username Pemilik
                    </label>
                    <input
                      value={ownerUsername}
                      onChange={(e) => setOwnerUsername(e.target.value)}
                      placeholder="pemilik"
                      className="kidea-input w-full px-3 py-2 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="block text-xs text-[var(--text-secondary)] mb-1">
                      Nama Tampilan
                    </label>
                    <input
                      value={ownerDisplayName}
                      onChange={(e) => setOwnerDisplayName(e.target.value)}
                      placeholder="Pemilik NAS"
                      className="kidea-input w-full px-3 py-2 text-xs"
                    />
                  </div>
                  <div>
                    <label className="block text-xs text-[var(--text-secondary)] mb-1">
                      Kata Sandi Pribadi
                    </label>
                    <input
                      type="password"
                      value={ownerPassword}
                      onChange={(e) => setOwnerPassword(e.target.value)}
                      placeholder="Min. 8 karakter (huruf & angka)"
                      className="kidea-input w-full px-3 py-2 text-xs"
                    />
                  </div>
                </div>
              </div>
            )}

            {/* Secondary collapsible: pathway & IT partner handover (moved out of the upfront gate) */}
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3.5 text-xs">
              <button
                type="button"
                onClick={() => setShowPathOptions((v) => !v)}
                aria-expanded={showPathOptions}
                className="w-full flex items-center justify-between gap-2 text-left font-medium text-[var(--text-primary)]"
              >
                <span>Atur jalur pemasangan atau serah terima mitra IT (opsional)</span>
                <ChevronDown
                  className={`w-4 h-4 text-[var(--text-muted)] transition-transform ${
                    showPathOptions ? 'rotate-180' : ''
                  }`}
                  strokeWidth={1.5}
                />
              </button>

              {showPathOptions && (
                <div className="mt-3 pt-3 border-t border-[var(--border-subtle)] space-y-3">
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5">
                    {[
                      { id: 'kidea-nas' as const, title: 'KIDEA NAS siap pakai', desc: 'Perangkat siap pakai; pembeli memegang akun pemilik.' },
                      { id: 'diy' as const, title: 'Rakit sendiri', desc: 'Anda memasang KideaOS sendiri di perangkat pribadi.' },
                      { id: 'it-partner' as const, title: 'Dipasang oleh mitra IT', desc: 'Teknisi menyerahkan perangkat ke pemilik dan akses teknisi dapat dicabut.' },
                    ].map((p) => {
                      const active = setupState.installPath === p.id;
                      return (
                        <button
                          key={p.id}
                          type="button"
                          onClick={() => handleSelectInstallPath(p.id)}
                          className={`rounded-xl border p-3 text-left ${
                            active
                              ? 'border-[var(--accent)] bg-[var(--accent-subtle)]'
                              : 'border-[var(--border-default)] bg-[var(--bg-card)]'
                          }`}
                        >
                          <div className="font-medium text-[var(--text-primary)]">{p.title}</div>
                          <div className="kidea-caption mt-0.5">{p.desc}</div>
                        </button>
                      );
                    })}
                  </div>

                  {setupState.installPath === 'it-partner' && (
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-center pt-2">
                      <input
                        value={techName}
                        onChange={(e) => setTechName(e.target.value)}
                        placeholder="Nama teknisi / mitra IT"
                        className="kidea-input px-3 py-2 text-xs"
                      />
                      <label className="inline-flex items-center gap-2 cursor-pointer text-[var(--text-primary)]">
                        <input
                          type="checkbox"
                          checked={allowTech}
                          onChange={(e) => setAllowTech(e.target.checked)}
                        />
                        <span>Izinkan akses teknisi sementara (dapat dicabut pemilik)</span>
                      </label>
                    </div>
                  )}
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <span className="kidea-caption">
                Fitur Simpan foto dan Backup komputer menyusul setelah alur berbagi folder tuntas.
              </span>
              <button
                type="submit"
                disabled={busyAction === 'owner'}
                className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
              >
                <span>{busyAction === 'owner' ? 'Menyimpan...' : 'Siapkan folder bersama'}</span>
                <ArrowRight className="w-4 h-4" strokeWidth={1.5} />
              </button>
            </div>
          </form>
        </section>
      )}

      {/* STEP 2: Periksa disk tanpa mengubah data */}
      {step === 2 && (
        <section className="kidea-panel p-5 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="kidea-widget-title text-[var(--text-primary)]">
                Langkah 2 dari 5 — Periksa disk tanpa mengubah data
              </h2>
              <p className="text-xs text-[var(--text-secondary)] mt-1">
                Sistem memeriksa kapasitas yang tersedia dengan aman tanpa menghapus atau memformat berkas Anda.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <LearnButton topic="disk-check" />
              <button
                type="button"
                disabled={loadingCheck}
                onClick={loadEnvironmentCheck}
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[36px] md:h-7 text-xs"
              >
                <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                <span>Periksa Ulang</span>
              </button>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-1">
              <div className="kidea-caption">Perangkat</div>
              <div className="text-sm font-medium text-[var(--text-primary)]">
                {metrics.hostname} ({metrics.os}/{metrics.arch})
              </div>
              <div className="kidea-caption tabular-nums">
                Memori {formatBytes(metrics.memTotalBytes)}
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-1">
              <div className="kidea-caption flex items-center gap-1.5">
                <Wifi className="w-3.5 h-3.5 text-[var(--status-success)]" strokeWidth={1.5} />
                <span>Jaringan Lokal</span>
              </div>
              <div className="text-sm font-medium tabular-nums text-[var(--text-primary)]">
                {primaryIp}
              </div>
              <div className="kidea-caption">
                {metrics.netInterfaces && metrics.netInterfaces.length > 0
                  ? `${metrics.netInterfaces.length} jalur jaringan aktif`
                  : 'Alamat jaringan lokal belum terbaca'}
              </div>
            </div>
          </div>

          <div className="space-y-2.5">
            {(overview?.disks || metrics.disks).length === 0 ? (
              <div className="rounded-xl border border-[var(--status-warning)]/40 bg-[var(--status-warning-bg)] p-4 text-xs">
                <div className="font-medium text-[var(--text-primary)]">
                  Status disk: Tidak bisa diperiksa
                </div>
                <p className="text-[var(--text-secondary)] mt-1">
                  Informasi kapasitas tidak terbaca. Sistem tidak akan menganggap disk kosong dan tidak akan memformat apa pun.
                </p>
              </div>
            ) : (
              (overview?.disks || metrics.disks).map((d) => {
                const isSys = isSystemDiskMount(d.mountPoint);
                const hasData = d.usedBytes > 0 || Boolean(d.filesystem);
                return (
                  <div
                    key={d.mountPoint}
                    className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs"
                  >
                    <div className="space-y-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium text-sm text-[var(--text-primary)]">
                          {d.device}
                        </span>
                        {isSys && (
                          <span className="px-2 py-0.5 rounded bg-[var(--status-warning-bg)] text-[var(--status-warning)] text-[11px] font-medium">
                            Disk Sistem (Dilindungi)
                          </span>
                        )}
                      </div>
                      <div className="kidea-caption tabular-nums">
                        Kapasitas {formatBytes(d.totalBytes)} · Ruang kosong {formatBytes(d.freeBytes)}
                      </div>
                      <div className="text-xs text-[var(--status-success)] font-medium">
                        {hasData
                          ? 'Penyimpanan siap dipakai tanpa format'
                          : 'Status isi: Tidak bisa diperiksa'}
                      </div>
                    </div>

                    <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-[var(--status-success-bg)] text-[var(--status-success)] font-medium shrink-0">
                      <CheckCircle2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                      Pilihan Utama
                    </span>
                  </div>
                );
              })
            )}
          </div>

          {/* Separate Admin format area */}
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3.5 space-y-2 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <ShieldAlert className="w-4 h-4 text-[var(--status-warning)]" strokeWidth={1.5} />
                <span className="font-medium text-[var(--text-primary)]">
                  Format Disk Baru (Khusus Admin, Terpisah dari Setup)
                </span>
              </div>
              <div className="flex items-center gap-2">
                <LearnButton topic="disk-format" label="Pelajari" />
                <button
                  type="button"
                  onClick={() => setShowAdminFormat((v) => !v)}
                  className="kidea-btn-secondary px-2.5 py-1 text-xs"
                >
                  {showAdminFormat ? 'Sembunyikan' : 'Lihat Opsi'}
                </button>
              </div>
            </div>
            {showAdminFormat && (
              <div className="pt-2 border-t border-[var(--border-subtle)] space-y-2 text-[var(--text-secondary)]">
                {nonSystemDisks.length === 0 ? (
                  <p>Tidak ada disk tambahan non-sistem. Disk sistem selalu dikunci untuk mencegah kehilangan data.</p>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    <select
                      value={formatDiskTarget}
                      onChange={(e) => setFormatDiskTarget(e.target.value)}
                      className="kidea-input px-2.5 py-1.5 text-xs"
                    >
                      <option value="">-- Pilih disk non-sistem --</option>
                      {nonSystemDisks.map((d) => (
                        <option key={d.mountPoint} value={d.mountPoint}>
                          {d.device} ({formatBytes(d.totalBytes)})
                        </option>
                      ))}
                    </select>
                    <input
                      value={formatPhrase}
                      onChange={(e) => setFormatPhrase(e.target.value)}
                      placeholder="Ketik: HAPUS DATA DISK"
                      className="kidea-input px-2.5 py-1.5 text-xs font-mono"
                    />
                    <button
                      type="button"
                      disabled
                      className="kidea-btn-secondary px-3 py-1.5 text-xs opacity-50 cursor-not-allowed"
                    >
                      Belum Tersedia di Runtime Ini
                    </button>
                  </div>
                )}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
            <button
              type="button"
              onClick={() => setStep(1)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <ArrowLeft className="w-4 h-4" strokeWidth={1.5} />
              <span>Kembali</span>
            </button>
            <button
              type="button"
              onClick={() =>
                onUpdateSetup({ ...setupState, deviceChecked: true, currentStep: 3 })
              }
              className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <span>Pakai Penyimpanan Siap Pakai & Lanjut</span>
              <ArrowRight className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </section>
      )}

      {/* STEP 3: Berbagi folder (plain label) */}
      {step === 3 && (
        <section className="kidea-panel p-5 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="kidea-widget-title text-[var(--text-primary)]">
                Langkah 3 dari 5 — Berbagi folder
              </h2>
              <p className="text-xs text-[var(--text-secondary)] mt-1">
                Beri nama folder pertama Anda dan pilih siapa saja yang boleh membukanya. Akses tamu dimatikan dan folder tidak dibuka ke internet.
              </p>
            </div>
            <LearnButton topic="smb-share" />
          </div>

          <form onSubmit={handleCreateShareFolder} className="space-y-4">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-medium text-[var(--text-primary)] mb-1">
                  Nama Folder
                </label>
                <input
                  value={folderInput}
                  onChange={(e) => setFolderInput(e.target.value)}
                  placeholder="Dokumen-Keluarga"
                  className="kidea-input w-full px-3 py-2 text-xs"
                />
                <div className="mt-2 flex flex-wrap gap-2 text-[11px]">
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)]">
                    <Lock className="w-3 h-3" strokeWidth={1.5} />
                    Tamu tanpa akun: Ditolak
                  </span>
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)]">
                    <Shield className="w-3 h-3" strokeWidth={1.5} />
                    Hanya jaringan lokal
                  </span>
                </div>
              </div>

              <div>
                <div className="flex items-center justify-between mb-1">
                  <span className="text-xs font-medium text-[var(--text-primary)]">
                    Siapa yang boleh membuka folder ini?
                  </span>
                  <button
                    type="button"
                    onClick={() => onNavigate('users')}
                    className="text-xs text-[var(--accent)] hover:underline"
                  >
                    Kelola pengguna
                  </button>
                </div>
                <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-2.5 space-y-1.5 max-h-36 overflow-y-auto">
                  {users.map((u) => {
                    const checked = selectedUsers.includes(u.username);
                    return (
                      <label
                        key={u.id}
                        className="flex items-center justify-between gap-2 px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-xs cursor-pointer"
                      >
                        <span className="flex items-center gap-2">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() =>
                              setSelectedUsers((prev) =>
                                checked
                                  ? prev.filter((x) => x !== u.username)
                                  : [...prev, u.username]
                              )
                            }
                          />
                          <span className="font-medium text-[var(--text-primary)]">
                            {u.displayName} (@{u.username})
                          </span>
                        </span>
                        <span className="kidea-caption">{u.role}</span>
                      </label>
                    );
                  })}
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <button
                type="submit"
                disabled={busyAction === 'share'}
                className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
              >
                <FolderCheck className="w-4 h-4" strokeWidth={1.5} />
                <span>
                  {busyAction === 'share'
                    ? 'Menyiapkan...'
                    : setupState.shareCreated
                    ? 'Perbarui Folder Bersama'
                    : 'Buat Folder Bersama'}
                </span>
              </button>
              {setupState.shareCreated && (
                <span className="inline-flex items-center gap-1.5 text-xs text-[var(--status-success)] font-medium">
                  <CheckCircle2 className="w-4 h-4" strokeWidth={1.5} />
                  Folder {setupState.shareFolderName} siap {isPreview ? '(Mode demo)' : ''}
                </span>
              )}
            </div>
          </form>

          {/* Show usable address + copy ONLY when SMB helper & smbd are genuinely active! */}
          {setupState.shareCreated &&
            (!(!isPreview && overview?.smbStatus?.helperAvailable && overview?.smbStatus?.installed && overview?.smbStatus?.running) ? (
              <div className="rounded-2xl border border-[var(--status-warning)]/40 bg-[var(--status-warning-bg)] p-4 text-xs space-y-1">
                <div className="font-medium text-[var(--text-primary)]">
                  {isPreview
                    ? 'Mode demo: berbagi ke perangkat lain belum aktif'
                    : !overview?.smbStatus?.helperAvailable
                    ? 'Helper SMB belum terhubung'
                    : !overview?.smbStatus?.installed
                    ? 'Layanan Samba (smbd) belum terpasang'
                    : 'Layanan Samba (smbd) sedang berhenti'}
                </div>
                <p className="text-[var(--text-secondary)]">
                  {isPreview
                    ? 'Folder lokal berhasil dicatat, namun layanan berbagi ke Windows Explorer atau Finder Mac belum berjalan di Windows Preview sehingga alamat jaringan belum ditampilkan.'
                    : overview?.smbStatus?.detail ||
                      'Folder sudah dicatat, tetapi layanan berbagi jaringan SMB belum aktif sehingga alamat folder belum dapat digunakan dari perangkat lain. Buka menu Berbagi untuk mengatur kata sandi SMB dan sinkronisasi.'}
                </p>
              </div>
            ) : (
              <div className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3 text-xs">
                <div className="font-medium text-[var(--text-primary)]">
                  Cara Membuka dari Windows atau Mac
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-card)] p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="font-medium text-[var(--text-primary)]">
                        Windows (File Explorer)
                      </span>
                      <button
                        type="button"
                        onClick={() => copyAddr('win', winShareAddr)}
                        className="kidea-btn-primary inline-flex items-center gap-1 px-2.5 py-1 text-[11px]"
                      >
                        {copiedAddr === 'win' ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
                        <span>{copiedAddr === 'win' ? 'Tersalin' : 'Salin alamat folder'}</span>
                      </button>
                    </div>
                    <code className="block font-mono text-[var(--accent)] break-all">{winShareAddr}</code>
                    <p className="text-[var(--text-secondary)]">
                      Tempel di bilah alamat File Explorer, tekan Enter, lalu masuk memakai akun yang dipilih.
                    </p>
                  </div>

                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-card)] p-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <span className="font-medium text-[var(--text-primary)]">Mac (Finder)</span>
                      <button
                        type="button"
                        onClick={() => copyAddr('mac', macShareAddr)}
                        className="kidea-btn-primary inline-flex items-center gap-1 px-2.5 py-1 text-[11px]"
                      >
                        {copiedAddr === 'mac' ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
                        <span>{copiedAddr === 'mac' ? 'Tersalin' : 'Salin alamat folder'}</span>
                      </button>
                    </div>
                    <code className="block font-mono text-[var(--accent)] break-all">{macShareAddr}</code>
                    <p className="text-[var(--text-secondary)]">
                      Di Finder tekan <kbd className="kidea-kbd">Cmd+K</kbd>, tempel alamat, lalu masuk dengan akun yang dipilih.
                    </p>
                  </div>
                </div>
              </div>
            ))}

          <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
            <button
              type="button"
              onClick={() => setStep(2)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <ArrowLeft className="w-4 h-4" strokeWidth={1.5} />
              <span>Kembali</span>
            </button>
            <button
              type="button"
              disabled={!setupState.shareCreated}
              onClick={() => setStep(4)}
              className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs disabled:opacity-45"
            >
              <span>Lanjut ke Langkah 4 (Uji File)</span>
              <ArrowRight className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </section>
      )}

      {/* STEP 4: Pisahkan "File contoh dibuat" vs "Akses dari perangkat lain" */}
      {step === 4 && (
        <section className="kidea-panel p-5 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="kidea-widget-title text-[var(--text-primary)]">
                Langkah 4 dari 5 — Uji file contoh
              </h2>
              <p className="text-xs text-[var(--text-secondary)] mt-1">
                Membuat file contoh dari panel web hanya membuktikan penyimpanan di perangkat ini. Akses dari perangkat lain diuji terpisah.
              </p>
            </div>
            <LearnButton topic="sample-file" />
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-2.5">
              <div className="kidea-caption">1. File Contoh di Perangkat Ini</div>
              <div
                className={`text-sm font-medium ${
                  sampleStatus.created ? 'text-[var(--status-success)]' : 'text-[var(--text-primary)]'
                }`}
              >
                {sampleStatus.label}
              </div>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  disabled={busyAction === 'sample'}
                  onClick={handleCreateSampleFile}
                  className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
                >
                  <FileCheck2 className="w-4 h-4" strokeWidth={1.5} />
                  <span>{busyAction === 'sample' ? 'Membuat...' : 'Buat File Contoh'}</span>
                </button>
                <button
                  type="button"
                  onClick={() => onNavigate('my-files')}
                  className="kidea-btn-secondary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
                >
                  Lihat di File Saya
                </button>
                <button
                  type="button"
                  onClick={(e) => onOpenWindow('files', e.currentTarget)}
                  className="hidden md:inline-flex kidea-btn-secondary px-3 h-8 text-xs"
                >
                  Jendela Files
                </button>
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-2.5">
              <div className="kidea-caption">2. Akses dari Perangkat Lain</div>
              <div
                className={`text-sm font-medium ${
                  remoteStatus.confirmed
                    ? 'text-[var(--status-success)]'
                    : isPreview
                    ? 'text-[var(--status-warning)]'
                    : 'text-[var(--text-primary)]'
                }`}
              >
                {remoteStatus.label}
              </div>
              {isPreview ? (
                <p className="text-[var(--text-secondary)]">
                  Karena ini Windows Preview, uji buka dari laptop/HP lain belum tersedia. Status tetap dibedakan agar jujur.
                </p>
              ) : (
                <div className="space-y-2">
                  <p className="text-[var(--text-secondary)]">
                    Buka folder dari laptop/HP kedua memakai akun yang diizinkan, lalu konfirmasi secara manual.
                  </p>
                  <button
                    type="button"
                    onClick={() => {
                      onUpdateSetup({
                        ...setupState,
                        remoteAccessConfirmedByUser: true,
                        remoteAccessConfirmedAt: new Date().toLocaleString('id-ID'),
                      });
                      onToast('success', 'Dicatat: Dikonfirmasi pengguna.');
                    }}
                    className="kidea-btn-secondary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
                  >
                    {setupState.remoteAccessConfirmedByUser
                      ? 'Dikonfirmasi pengguna ✓'
                      : 'Saya sudah membuka dari perangkat lain'}
                  </button>
                </div>
              )}
            </div>
          </div>

          {samplePreview && (
            <pre className="p-3 rounded-lg bg-[var(--bg-inset)] border border-[var(--border-subtle)] text-[11px] font-mono text-[var(--text-primary)] overflow-x-auto">
              {samplePreview}
            </pre>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
            <button
              type="button"
              onClick={() => setStep(3)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <ArrowLeft className="w-4 h-4" strokeWidth={1.5} />
              <span>Kembali</span>
            </button>
            <button
              type="button"
              disabled={!setupState.sampleFileCreatedLocally}
              onClick={() => setStep(5)}
              className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs disabled:opacity-45"
            >
              <span>Lanjut ke Langkah 5 (Backup & Uji Pulih)</span>
              <ArrowRight className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </section>
      )}

      {/* STEP 5: 3 Status Backup Terpisah & Uji Pulih ke Lokasi Alternatif */}
      {step === 5 && (
        <section className="kidea-panel p-5 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="kidea-widget-title text-[var(--text-primary)]">
                Langkah 5 dari 5 — Backup & uji pemulihan
              </h2>
              <p className="text-xs text-[var(--text-secondary)] mt-1">
                Uji pemulihan menulis salinan ke lokasi alternatif agar file asli Anda tidak tertimpa.
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              <LearnButton topic="backup-raid" label="Pelajari Backup vs RAID" />
              <LearnButton topic="restore-test" label="Pelajari Uji Pulih" />
            </div>
          </div>

          <div className="rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-subtle)] p-3.5 text-xs text-[var(--text-primary)]">
            <strong>RAID bukan pengganti backup.</strong> Menaruh salinan di folder lain di disk yang sama juga belum melindungi dari kerusakan disk fisik.
          </div>

          {/* 3 Honest Separated Backup Statuses */}
          <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5 text-xs">
            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
              <div className="kidea-caption">1. Status Salinan</div>
              <div
                className={`font-medium ${
                  backupStatuses.copied.ok ? 'text-[var(--status-success)]' : 'text-[var(--text-primary)]'
                }`}
              >
                {backupStatuses.copied.label}
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
              <div className="kidea-caption">2. Perangkat Fisik Terpisah</div>
              <div
                className={`font-medium ${
                  backupStatuses.separateDevice.verified
                    ? 'text-[var(--status-success)]'
                    : 'text-[var(--status-warning)]'
                }`}
              >
                {backupStatuses.separateDevice.label}
              </div>
            </div>

            <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 space-y-1">
              <div className="kidea-caption">3. Status Pemulihan</div>
              <div
                className={`font-medium ${
                  backupStatuses.restored.ok
                    ? 'text-[var(--status-success)]'
                    : setupState.restoreTested
                    ? 'text-[var(--status-warning)]'
                    : 'text-[var(--text-primary)]'
                }`}
              >
                {backupStatuses.restored.label}
              </div>
            </div>
          </div>

          {/* Action A: Copy Backup */}
          <div className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3 text-xs">
            <div className="font-medium text-[var(--text-primary)]">
              Tahap A — Salin File Contoh ke Folder Cadangan
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <input
                value={backupPathInput}
                onChange={(e) => setBackupPathInput(e.target.value)}
                placeholder="/Backups/Cadangan-Terpisah"
                aria-label="Folder tujuan cadangan"
                className="kidea-input flex-1 min-w-[200px] px-3 py-2 text-xs font-mono"
              />
              <button
                type="button"
                disabled={busyAction === 'backup-copy'}
                onClick={handleCopyBackup}
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3.5 min-h-[44px] md:min-h-0 md:h-9 text-xs"
              >
                <Archive className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
                <span>
                  {busyAction === 'backup-copy' ? 'Menyalin...' : 'Salin ke Cadangan'}
                </span>
              </button>
            </div>
          </div>

          {/* Action B: Alternative Location Restore */}
          <div className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div className="font-medium text-[var(--text-primary)]">
                  Tahap B — Uji Pemulihan ke Lokasi Alternatif
                </div>
                <p className="kidea-caption mt-0.5">
                  Dipulihkan ke <code className="font-mono">/Backups/Uji-Pemulihan/halo-kidea-pulih.txt</code> agar file asli aman.
                </p>
              </div>
              <button
                type="button"
                disabled={!setupState.backupCopied || busyAction === 'restore-test'}
                onClick={handleTestRestoreAlternative}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 min-h-[44px] md:min-h-0 md:h-9 text-xs disabled:opacity-45"
              >
                <RotateCcw className="w-4 h-4" strokeWidth={1.5} />
                <span>
                  {busyAction === 'restore-test' ? 'Menguji...' : 'Uji Pulih (Lokasi Alternatif)'}
                </span>
              </button>
            </div>

            {restoredContentPreview && (
              <pre className="p-3 rounded-lg bg-[var(--bg-card)] border border-[var(--border-subtle)] text-[11px] font-mono text-[var(--status-success)] overflow-x-auto">
                {restoredContentPreview}
              </pre>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
            <button
              type="button"
              onClick={() => setStep(4)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <ArrowLeft className="w-4 h-4" strokeWidth={1.5} />
              <span>Kembali</span>
            </button>

            <button
              type="button"
              onClick={() => onNavigate('dashboard')}
              className="kidea-btn-primary inline-flex items-center gap-2 px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
            >
              <UserCheck className="w-4 h-4" strokeWidth={1.5} />
              <span>Selesai & Buka Beranda</span>
            </button>
          </div>
        </section>
      )}
    </div>
  );
};
