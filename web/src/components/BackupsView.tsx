// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  Archive,
  CalendarClock,
  CheckCircle2,
  HardDrive,
  Lock,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Trash2,
  Usb,
} from 'lucide-react';
import { api, formatBytes } from '../api';
import type {
  AppItem,
  BackupJobRequest,
  BackupSnapshot,
  BackupsStatusResponse,
  BackupMedia,
  FileItem,
  SystemMetrics,
} from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import { type SetupProgress, type BeginnerSetupState } from '../utils/setupStore';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { LearnButton } from './ui/LearnButton';
import { ErrorState } from './ui/StateViews';
import { ArchiveRecovery } from './ArchiveRecovery';

interface BackupsViewProps {
  compact: boolean;
  metrics: SystemMetrics;
  setupState: BeginnerSetupState;
  progress: SetupProgress;
  advanced: boolean;
  onOpenGuide: () => void;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}


const SOURCE_FOLDER_OPTIONS = ['/Documents', '/Media', '/Client-Archives', '/Docker-Volumes'];
const WEEKDAYS_ID = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];

export const BackupsView: React.FC<BackupsViewProps> = ({
  compact,
  metrics,
  setupState, progress, advanced, onOpenGuide,
  onUpdateSetup,
  onToast,
}) => {
  const isPreview = isPreviewRuntime(metrics);
  const [files, setFiles] = useState<FileItem[]>([]);
  const [policyYaml, setPolicyYaml] = useState('');
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [savingPolicy, setSavingPolicy] = useState(false);
  const [testingRestore, setTestingRestore] = useState(false);
  const [restoreOutput, setRestoreOutput] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<FileItem | null>(null);

  const [backupStatus, setBackupStatus] = useState<BackupsStatusResponse | null>(null);
  const [usbTargets, setUsbTargets] = useState<BackupMedia[]>([]);
  const [installedApps, setInstalledApps] = useState<AppItem[]>([]);
  const [showJobForm, setShowJobForm] = useState(false);
  const [savingJob, setSavingJob] = useState(false);
  const [runningJobId, setRunningJobId] = useState<string | null>(null);
  const [restoringSnapId, setRestoringSnapId] = useState<string | null>(null);
  const [deleteSnapTarget, setDeleteSnapTarget] = useState<BackupSnapshot | null>(null);
  const [visibleSnapshotCount, setVisibleSnapshotCount] = useState(10);
  const [jobForm, setJobForm] = useState<BackupJobRequest>({
    name: 'Cadangan Dokumen Harian',
    sourceFolders: ['/Documents'],
    targetPath: '/Backups/Arsip-Harian',
    includeSystemState: false,
    includeApps: [],
    engine: 'native',
    schedule: 'daily',
    hour: 2,
    dayOfWeek: 0,
    keepLast: 7,
    encrypted: false,
    passphrase: '',
    enabled: true,
  });
  const selectedMedia = usbTargets.find(volume =>
    volume.uuid && volume.uuid === jobForm.targetVolumeUUID &&
    (jobForm.targetPath === volume.mountPoint || jobForm.targetPath.startsWith(volume.mountPoint + '/'))
  );

  const loadBackups = async () => {
    setLoading(true);
    setErr(null);
    try {
      const [list, engineStatus, media, appsResp] = await Promise.all([
        api.listFiles('/Backups'),
        api.getBackupsStatus().catch(() => null),
        isPreview ? [] : api.getBackupMedia().catch(() => []),
        isPreview ? null : api.getApps().catch(() => null),
      ]);
      setFiles(list.items);
      if (engineStatus) {
        setBackupStatus(engineStatus);
      }
      setUsbTargets(media);
      if (appsResp?.apps) {
        setInstalledApps(appsResp.apps.filter((app) => app.installed));
      }
      const hasPolicy = list.items.some((f) => f.name === 'backup-policy.yaml');
      if (hasPolicy) {
        const pol = await api.readFile('/Backups/backup-policy.yaml');
        setPolicyYaml(pol.content);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Gagal memuat direktori /Backups');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadBackups();
  }, []);

  const handleSaveJob = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingJob(true);
    try {
      await api.saveBackupJob(jobForm);
      onToast('success', `Jadwal backup "${jobForm.name}" disimpan.`);
      setShowJobForm(false);
      setJobForm((prev) => ({ ...prev, passphrase: '' }));
      await loadBackups();
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Gagal menyimpan jadwal backup.');
    } finally {
      setSavingJob(false);
    }
  };

  const handleRunJob = async (jobId: string) => {
    setRunningJobId(jobId);
    try {
      const res = await api.runBackupJob(jobId);
      onToast('success', `Backup selesai (${res.snapshot.fileCount} berkas, ${formatBytes(res.snapshot.sizeBytes)}).`);
      await loadBackups();
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Eksekusi backup gagal.');
      await loadBackups();
    } finally {
      setRunningJobId(null);
    }
  };

  const handleRestoreSnapshot = async (snap: BackupSnapshot) => {
    setRestoringSnapId(snap.id);
    setRestoreOutput(null);
    try {
      const res = await api.restoreBackupSnapshot(snap.id, undefined, false);
      const r = res.result;
      setRestoreOutput(
        `Snapshot ${snap.id} dipulihkan ke ${r.restoredPath} (${r.filesRestored} berkas${r.sampleFile ? `, contoh: ${r.sampleFile}` : ''})`
      );
      onUpdateSetup({
        ...setupState,
        restoreTested: true,
        restoreTargetPath: r.restoredPath,
        lastRestoreVerifiedAt: new Date().toLocaleTimeString('id-ID'),
      });
      onToast('success', `Pemulihan terverifikasi ke ${r.restoredPath} berhasil tanpa menimpa data asli.`);
      await loadBackups();
    } catch (error) {
      onToast('error', error instanceof Error ? error.message : 'Pemulihan snapshot gagal.');
    } finally {
      setRestoringSnapId(null);
    }
  };

  const handleSavePolicy = async () => {
    setSavingPolicy(true);
    try {
      await api.writeFile('/Backups/backup-policy.yaml', policyYaml);
      onToast('success', 'Kebijakan backup (/Backups/backup-policy.yaml) disimpan.');
      loadBackups();
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Gagal menyimpan kebijakan');
    } finally {
      setSavingPolicy(false);
    }
  };

  const handleCreateSnapshotManifest = async () => {
    const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19);
    const filename = `/Backups/snapshot-manifest-${stamp}.json`;
    const manifest = JSON.stringify(
      {
        createdAt: new Date().toISOString(),
        target: setupState.backupTargetPath || '/Backups/Cadangan-Terpisah',
        type: 'configuration-manifest',
        note: 'Generated from KIDEA Control Backups workspace',
      },
      null,
      2
    );
    await api.writeFile(filename, manifest);
    // Exporting a configuration manifest does not verify a file backup.
    onToast(
      'info',
      `Manifest ${filename} dibuat. Status salinan file tetap sama.`
    );
    loadBackups();
  };

  const handleTestAlternativeRestore = async () => {
    setRestoreOutput(null);
    setTestingRestore(true);
    try {
      const sourcePath = `${setupState.backupTargetPath}/halo-kidea-backup.txt`;
      const { content } = await api.readFile(sourcePath);

      const altFolder = '/Backups/Uji-Pemulihan';
      const altFile = `${altFolder}/halo-kidea-pulih.txt`;
      await api.createFolder(altFolder);
      await api.writeFile(altFile, content);
      const verified = await api.readFile(altFile);

      if (verified.content !== content) {
        throw new Error('Isi file uji pemulihan tidak cocok');
      }

      setRestoreOutput(verified.content);
      onUpdateSetup({
        ...setupState,
        restoreTested: true,
        restoreTargetPath: altFile,
        lastRestoreVerifiedAt: new Date().toLocaleTimeString('id-ID'),
      });
      onToast('success', isPreview ? 'Simulasi pemulihan lokal berhasil.' : 'File uji berhasil dipulihkan ke lokasi alternatif.');
      loadBackups();
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Uji pemulihan gagal');
    } finally {
      setTestingRestore(false);
    }
  };

  const backupStatuses = progress.backup;

  const columns = useMemo<ColumnDef<FileItem>[]>(
    () => [
      {
        id: 'name',
        header: 'Arsip / Berkas',
        accessor: (f) => f.name,
        render: (f) => (
          <div className="flex items-center gap-2">
            <Archive className="w-4 h-4 text-[var(--accent)] shrink-0" />
            <span className="font-mono font-medium text-[var(--text-primary)]">{f.name}</span>
          </div>
        ),
      },
      {
        id: 'size',
        header: 'Ukuran',
        accessor: (f) => f.sizeBytes,
        render: (f) => (
          <span className="font-mono text-[var(--text-secondary)]">
            {f.isDir ? 'DIR' : formatBytes(f.sizeBytes)}
          </span>
        ),
      },
      {
        id: 'modified',
        header: 'Diubah',
        accessor: (f) => f.modifiedAt,
        render: (f) => <span className="font-mono text-[var(--text-secondary)]">{f.modifiedAt}</span>,
      },
      {
        id: 'actions',
        header: 'Aksi',
        sortable: false,
        align: 'right',
        accessor: (f) => f.path,
        render: (f) => (
          <button
            type="button"
            onClick={() => setDeleteTarget(f)}
            className="p-1.5 rounded hover:bg-[var(--status-danger-bg)] text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
            title="Hapus arsip"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </button>
        ),
      },
    ],
    []
  );

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Cadangan & Uji Pemulihan</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Simpan salinan terpisah dan uji pemulihan ke folder alternatif tanpa menimpa file asli.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <LearnButton topic="backup-raid" label="Pelajari Backup vs RAID" />
          <button
            type="button"
            onClick={loadBackups}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
          >
            <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Muat Ulang
          </button>
          <button
            type="button"
            onClick={handleCreateSnapshotManifest}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
          >
            <Plus className="w-4 h-4" strokeWidth={1.5} />
            Ekspor konfigurasi
          </button>
        </div>
      </div>

      {!isPreview && <ArchiveRecovery onRestored={() => void loadBackups()} />}
      {err && <ErrorState message={err} onRetry={loadBackups} />}

      {/* Explicit RAID vs Backup Callout + 3 Distinct Statuses */}
      <div className="kidea-panel p-4 space-y-3 text-xs">
        <div className="rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-subtle)] p-3 text-[var(--text-primary)]">
          <strong>RAID dan cadangan memiliki fungsi berbeda.</strong> Cadangkan file ke perangkat lain agar file yang terhapus atau rusak dapat dipulihkan.
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3">
            <div className="kidea-caption">1. Cadangan Disalin</div>
            <div
              className={`font-medium mt-1 ${
                backupStatuses.copied.ok
                  ? 'text-[var(--status-success)]'
                  : 'text-[var(--text-primary)]'
              }`}
            >
              {backupStatuses.copied.label}
            </div>
          </div>

          <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3">
            <div className="kidea-caption">2. Perangkat Terpisah</div>
            <div
              className={`font-medium mt-1 ${
                backupStatuses.separateDevice.verified
                  ? 'text-[var(--status-success)]'
                  : 'text-[var(--status-warning)]'
              }`}
            >
              {backupStatuses.separateDevice.label}
            </div>
          </div>

          <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="kidea-caption">3. Status Pemulihan</div>
              <div
                className={`font-medium mt-1 ${
                  backupStatuses.restored.ok
                    ? 'text-[var(--status-success)]'
                    : setupState.restoreTested
                    ? 'text-[var(--status-warning)]'
                    : 'text-[var(--text-primary)]'
                }`}
              >
                {backupStatuses.restored.label}
              </div>
              <div className="kidea-caption font-mono text-[11px] truncate">
                {setupState.restoreTargetPath || '/Backups/Uji-Pemulihan/halo-kidea-pulih.txt'}
              </div>
            </div>
            <button
              type="button"
              disabled={testingRestore}
              onClick={backupStatuses.copied.ok ? handleTestAlternativeRestore : onOpenGuide}
              className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs shrink-0"
            >
              <RotateCcw className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>{testingRestore ? 'Menguji...' : !backupStatuses.copied.ok ? 'Buka panduan' : isPreview ? 'Simulasikan' : 'Uji pulih'}</span>
            </button>
          </div>
        </div>

        {restoreOutput && (
          <div className="rounded-xl border border-[var(--status-success)]/35 bg-[var(--status-success-bg)] p-3 flex items-start gap-2">
            <CheckCircle2 className="w-4 h-4 text-[var(--status-success)] shrink-0 mt-0.5" strokeWidth={1.5} />
            <div className="min-w-0 space-y-1">
              <div className="font-medium text-[var(--text-primary)]">
                Pemulihan ke lokasi alternatif berhasil diverifikasi {isPreview ? '(Simulasi)' : ''}
              </div>
              <pre className="text-[11px] font-mono text-[var(--text-secondary)] whitespace-pre-wrap">
                {restoreOutput}
              </pre>
            </div>
          </div>
        )}
      </div>

      {/* Real Scheduled Backup & Verified Snapshot Restore Engine */}
      <div className="kidea-panel p-4 md:p-5 space-y-4 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-sm font-medium text-[var(--text-primary)] inline-flex items-center gap-2">
              <CalendarClock className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.6} />
              <span>Mesin Backup Terjadwal & Terenkripsi</span>
            </h2>
            <p className="kidea-caption mt-0.5">
              Buat jadwal otomatis harian/mingguan ke folder terpisah atau drive USB dengan enkripsi AES-256 dan verifikasi SHA-256.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {backupStatus?.tools && (
              <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] font-medium">
                  Bawaan AES-256
                </span>
                {backupStatus.tools.resticAvailable && (
                  <span className="px-2 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] font-medium">
                    Restic
                  </span>
                )}
                {backupStatus.tools.rcloneAvailable && (
                  <span className="px-2 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] font-medium">
                    Rclone
                  </span>
                )}
              </div>
            )}
            <button
              type="button"
              onClick={() => setShowJobForm((v) => !v)}
              className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
            >
              <Plus className="w-3.5 h-3.5" strokeWidth={1.7} />
              <span>{showJobForm ? 'Tutup Form' : 'Buat Jadwal Backup'}</span>
            </button>
          </div>
        </div>

        {showJobForm && (
          <form onSubmit={handleSaveJob} className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-4 space-y-3">
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
              <div>
                <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Nama Tugas Backup</label>
                <input
                  required
                  value={jobForm.name}
                  onChange={(e) => setJobForm({ ...jobForm, name: e.target.value })}
                  className="kidea-input w-full px-2.5 py-1.5 text-xs"
                />
              </div>
              <div>
                <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Lokasi Tujuan</label>
                <input
                  required
                  value={jobForm.targetPath}
                  onChange={(e) => {
                    const targetPath = e.target.value;
                    const volume = usbTargets.find(v => targetPath === v.mountPoint || targetPath.startsWith(v.mountPoint + '/'));
                    setJobForm({
                      ...jobForm, targetPath, targetVolumeUUID: volume?.uuid,
                      requireExternalDisk: Boolean(volume?.uuid && (volume === selectedMedia ? jobForm.requireExternalDisk : true)),
                    });
                  }}
                  placeholder="/Backups/Arsip-Harian atau /mnt/kidea-usb/..."
                  className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                />
                {usbTargets.length > 0 && (
                  <div className="flex flex-wrap gap-1.5 mt-1.5">
                    {usbTargets.map(volume => (
                      <button
                        key={volume.mountPoint}
                        type="button"
                        disabled={volume.readOnly || !volume.uuid}
                        onClick={() => setJobForm({
                          ...jobForm, targetPath: `${volume.mountPoint}/kidea-backups`,
                          targetVolumeUUID: volume.uuid, requireExternalDisk: true,
                        })}
                        className="inline-flex items-center gap-1 px-2 py-1 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[11px] disabled:opacity-60"
                      >
                        <Usb className="w-3 h-3" /> {volume.label || volume.mountPoint} · {formatBytes(volume.freeBytes)} kosong
                        {volume.readOnly ? ' · Hanya baca' : volume.uuid ? ` · ${volume.uuid.slice(0, 8)}` : ' · UUID tidak tersedia'}
                      </button>
                    ))}
                  </div>
                )}
                {selectedMedia && (
                  <div className="mt-2 space-y-1 text-[11px]">
                    <p>{selectedMedia.separateDisk ? 'Disk fisik berbeda dari sistem dan volume NAS.' : 'Disk fisik terpisah belum terverifikasi.'}</p>
                    <label className="flex items-start gap-2">
                      <input type="checkbox" checked={Boolean(jobForm.requireExternalDisk)}
                        onChange={e => setJobForm({ ...jobForm, requireExternalDisk: e.target.checked })} />
                      Wajibkan disk fisik terpisah dari sistem dan seluruh folder sumber
                    </label>
                    <p>Tugas berhenti jika volume terlepas atau UUID berubah.</p>
                  </div>
                )}
              </div>
              <div>
                <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Mesin Backup</label>
                <select
                  value={jobForm.engine}
                  onChange={(e) => setJobForm({ ...jobForm, engine: e.target.value as BackupJobRequest['engine'] })}
                  className="kidea-input w-full px-2.5 py-1.5 text-xs"
                >
                  <option value="native">Bawaan KideaOS (.tar.gz + AES-256)</option>
                  {backupStatus?.tools?.resticAvailable && <option value="restic">Restic (Snapshot Terenkripsi)</option>}
                  {backupStatus?.tools?.rcloneAvailable && <option value="rclone">Rclone (Arsip Berversi)</option>}
                </select>
              </div>
            </div>

            <div>
              <div className="text-[11px] text-[var(--text-secondary)] mb-1.5">Folder Sumber yang Dicadangkan</div>
              <div className="flex flex-wrap gap-2">
                {SOURCE_FOLDER_OPTIONS.map((folder) => {
                  const checked = jobForm.sourceFolders.includes(folder);
                  return (
                    <label
                      key={folder}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 cursor-pointer"
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={(e) => {
                          const next = e.target.checked
                            ? [...jobForm.sourceFolders, folder]
                            : jobForm.sourceFolders.filter((f) => f !== folder);
                          const hasSystem = Boolean(jobForm.includeSystemState || (jobForm.includeApps && jobForm.includeApps.length > 0));
                          setJobForm({ ...jobForm, sourceFolders: next.length || hasSystem ? next : ['/Documents'] });
                        }}
                      />
                      <span className="font-mono text-[11px]">{folder}</span>
                    </label>
                  );
                })}
              </div>
            </div>

            <div className="space-y-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
              <label className="flex items-start gap-2 cursor-pointer text-xs">
                <input
                  type="checkbox"
                  checked={Boolean(jobForm.includeSystemState)}
                  onChange={(e) => setJobForm({ ...jobForm, includeSystemState: e.target.checked })}
                />
                <span>
                  <strong className="font-medium text-[var(--text-primary)]">Sertakan akun, share SMB, pengaturan, dan konfigurasi aplikasi</strong>
                  <span className="block text-[11px] text-[var(--text-secondary)]">
                    Membuat snapshot konsisten kidea.db (SQLite) agar server dapat dipulihkan ke mesin baru.
                  </span>
                </span>
              </label>

              {installedApps.length > 0 && (
                <div className="pt-1 space-y-1.5">
                  <div className="text-[11px] text-[var(--text-secondary)]">
                    Data aplikasi (AppData) — kontainer yang aktif akan dijeda singkat saat pengarsipan agar basis data konsisten:
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {installedApps.map((app) => {
                      const selectedApps = jobForm.includeApps ?? [];
                      const checked = selectedApps.includes(app.id);
                      return (
                        <label
                          key={app.id}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-inset)] px-2.5 py-1 text-[11px] cursor-pointer"
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={(e) => {
                              const nextApps = e.target.checked
                                ? [...selectedApps, app.id]
                                : selectedApps.filter((id) => id !== app.id);
                              setJobForm({ ...jobForm, includeApps: nextApps });
                            }}
                          />
                          <span>{app.name}</span>
                        </label>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div>
                <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Jadwal</label>
                <select
                  value={jobForm.schedule}
                  onChange={(e) => setJobForm({ ...jobForm, schedule: e.target.value as BackupJobRequest['schedule'] })}
                  className="kidea-input w-full px-2.5 py-1.5 text-xs"
                >
                  <option value="manual">Manual saja</option>
                  <option value="daily">Harian</option>
                  <option value="weekly">Mingguan</option>
                </select>
              </div>
              {jobForm.schedule !== 'manual' && (
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Jam Eksekusi</label>
                  <input
                    type="number"
                    min={0}
                    max={23}
                    value={jobForm.hour}
                    onChange={(e) => setJobForm({ ...jobForm, hour: Number(e.target.value) || 0 })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
              )}
              {jobForm.schedule === 'weekly' && (
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Hari</label>
                  <select
                    value={jobForm.dayOfWeek}
                    onChange={(e) => setJobForm({ ...jobForm, dayOfWeek: Number(e.target.value) })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs"
                  >
                    {WEEKDAYS_ID.map((dayName, idx) => (
                      <option key={dayName} value={idx}>{dayName}</option>
                    ))}
                  </select>
                </div>
              )}
              {jobForm.engine === 'rclone' ? (
                <p className="text-[11px] text-[var(--text-secondary)]">
                  Kelola penghapusan versi Rclone di lokasi tujuan penyimpanan.
                </p>
              ) : (
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Simpan Versi Terakhir</label>
                  <input
                    type="number"
                    min={1}
                    max={90}
                    value={jobForm.keepLast}
                    onChange={(e) => setJobForm({ ...jobForm, keepLast: Number(e.target.value) || 7 })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-3 pt-1">
              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={jobForm.encrypted || jobForm.engine === 'restic'}
                  onChange={(e) => setJobForm({ ...jobForm, encrypted: e.target.checked })}
                />
                <span className="inline-flex items-center gap-1 font-medium text-[var(--text-primary)]">
                  <Lock className="w-3.5 h-3.5 text-[var(--accent)]" /> Enkripsi Arsip (AES-256)
                </span>
              </label>
              {(jobForm.encrypted || jobForm.engine === 'restic') && (
                <input
                  type="password"
                  required
                  minLength={8}
                  value={jobForm.passphrase || ''}
                  onChange={(e) => setJobForm({ ...jobForm, passphrase: e.target.value })}
                  placeholder="Kata sandi enkripsi (min. 8 karakter)"
                  className="kidea-input flex-1 min-w-[220px] px-2.5 py-1.5 text-xs font-mono"
                />
              )}
            </div>

            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setShowJobForm(false)} className="kidea-btn-secondary px-3 py-1.5 text-xs">
                Batal
              </button>
              <button type="submit" disabled={savingJob} className="kidea-btn-primary px-4 py-1.5 text-xs font-medium">
                {savingJob ? 'Menyimpan...' : 'Simpan Tugas Backup'}
              </button>
            </div>
          </form>
        )}

        {/* Job List */}
        {backupStatus && backupStatus.jobs.length > 0 ? (
          <div className="space-y-2">
            {backupStatus.jobs.map((job) => (
              <div
                key={job.id}
                className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 flex flex-wrap items-center justify-between gap-3"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium text-[var(--text-primary)]">{job.name}</span>
                    <span className="px-2 py-0.5 rounded bg-[var(--bg-surface)] text-[11px] font-mono">
                      {job.engine}
                    </span>
                    <span className="px-2 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[11px]">
                      {job.schedule === 'daily'
                        ? `Harian ${String(job.hour).padStart(2, '0')}:00`
                        : job.schedule === 'weekly'
                        ? `Mingguan (${WEEKDAYS_ID[job.dayOfWeek] ?? 'Min'}) ${String(job.hour).padStart(2, '0')}:00`
                        : 'Manual'}
                    </span>
                    {job.encrypted && (
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] text-[11px]">
                        <Lock className="w-3 h-3" /> Terenkripsi
                      </span>
                    )}
                    {job.includeSystemState && (
                      <span className="px-2 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[11px]">
                        State Sistem
                      </span>
                    )}
                    {job.includeApps && job.includeApps.length > 0 && (
                      <span className="px-2 py-0.5 rounded bg-[var(--bg-surface)] text-[var(--text-secondary)] text-[11px]">
                        {job.includeApps.length} aplikasi
                      </span>
                    )}
                    {job.targetVolumeUUID && (
                      <span className="text-[11px] text-[var(--text-secondary)]">
                        Volume {job.targetVolumeUUID.slice(0, 8)}{job.requireExternalDisk && ' · Wajib disk terpisah'}
                      </span>
                    )}
                    {job.lastStatus === 'error' && (
                      <span className="px-2 py-0.5 rounded bg-[var(--status-danger-bg)] text-[var(--status-danger)] text-[11px]">
                        Gagal
                      </span>
                    )}
                  </div>
                  <div className="kidea-caption font-mono truncate">
                    {job.sourceFolders.join(', ')} → {job.targetPath} · {job.engine === 'rclone' ? 'retensi di tujuan' : `retensi ${job.keepLast}`}
                    {job.lastError ? ` · Error: ${job.lastError}` : ''}
                  </div>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <button
                    type="button"
                    disabled={runningJobId === job.id || isPreview}
                    onClick={() => handleRunJob(job.id)}
                    className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-50"
                  >
                    <Play className="w-3.5 h-3.5" />
                    <span>{runningJobId === job.id ? 'Mencadangkan...' : 'Cadangkan Sekarang'}</span>
                  </button>
                  <button
                    type="button"
                    onClick={async () => {
                      await api.deleteBackupJob(job.id);
                      onToast('info', 'Jadwal backup dihapus.');
                      loadBackups();
                    }}
                    className="kidea-btn-secondary p-1.5 text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
                    title="Hapus jadwal"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        ) : (
          <p className="text-xs text-[var(--text-secondary)]">
            Belum ada jadwal backup otomatis. Klik <strong>Buat Jadwal Backup</strong> untuk mulai mencadangkan folder penting.
          </p>
        )}

        {/* Verified Snapshots */}
        {backupStatus?.snapshots && backupStatus.snapshots.length > 0 && (
          <div className="space-y-2 pt-2 border-t border-[var(--border-subtle)]">
            <div className="font-medium text-[var(--text-primary)]">Snapshot & Verifikasi Pemulihan</div>
            <div className="space-y-2">
              {backupStatus.snapshots.slice(0, visibleSnapshotCount).map((snap) => (
                <div
                  key={snap.id}
                  className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-3 flex flex-wrap items-center justify-between gap-3"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <HardDrive className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" />
                      <span className="font-medium text-[var(--text-primary)]">{snap.jobName}</span>
                      <span className="font-mono text-[11px] text-[var(--text-secondary)]">
                        {formatBytes(snap.sizeBytes)} · {snap.fileCount} berkas
                      </span>
                      {snap.separatePhysicalDisk ? (
                        <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] text-[11px]">
                          Disk fisik terpisah saat pencadangan
                        </span>
                      ) : snap.deviceVerifiable ? (
                        snap.separateDevice ? (
                          <span className="px-2 py-0.5 rounded bg-[var(--bg-surface)] text-[var(--text-muted)] text-[11px]" title="Partisi berbeda dapat berada pada disk fisik yang sama">
                            Filesystem Berbeda
                          </span>
                        ) : (
                          <span className="px-2 py-0.5 rounded bg-[var(--status-warning-bg)] text-[var(--status-warning)] text-[11px]">
                            Filesystem Sama dengan Sumber
                          </span>
                        )
                      ) : (
                        <span className="px-2 py-0.5 rounded bg-[var(--bg-surface)] text-[var(--text-muted)] text-[11px]">
                          Filesystem belum diverifikasi
                        </span>
                      )}
                      {snap.verifiedRestoreAt && (
                        <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] text-[11px]">
                          {snap.verifiedRestoreScope === 'sample' ? 'Sampel Pulih' : snap.verifiedRestoreScope === 'full' ? 'Pemulihan Penuh Teruji' : 'Pemulihan Teruji'}
                        </span>
                      )}
                    </div>
                    <div className="kidea-caption font-mono truncate">
                      {snap.targetPath} {snap.sha256 ? `· SHA256 ${snap.sha256.slice(0, 12)}…` : ''}
                      {snap.verifiedRestorePath ? ` · Pulih ke ${snap.verifiedRestorePath}` : ''}
                    </div>
                    {(snap.error || snap.restoreBlockedReason) && (
                      <p className="text-[11px] text-[var(--status-warning)]">
                        {snap.error || snap.restoreBlockedReason}
                      </p>
                    )}
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <button
                      type="button"
                      disabled={restoringSnapId === snap.id || snap.status !== 'completed' || Boolean(snap.restoreBlockedReason) || isPreview}
                      onClick={() => handleRestoreSnapshot(snap)}
                      className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-50"
                    >
                      <RotateCcw className="w-3.5 h-3.5" />
                      <span>{restoringSnapId === snap.id ? 'Memulihkan...' : 'Uji Pulih (Alternatif)'}</span>
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleteSnapTarget(snap)}
                      className="kidea-btn-secondary p-1.5 text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
                      title="Hapus snapshot"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              ))}
              {backupStatus.snapshots.length > visibleSnapshotCount && (
                <button type="button" onClick={() => setVisibleSnapshotCount((count) => count + 10)} className="kidea-btn-secondary px-3 py-1.5 text-xs">
                  Tampilkan snapshot lainnya
                </button>
              )}
            </div>
          </div>
        )}
      </div>

      <details open={advanced} className="group">
        <summary className="py-3 text-sm font-medium cursor-pointer text-[var(--accent)]">Lanjutan · Kebijakan dan riwayat cadangan</summary>
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        {/* Policy Editor */}
        <div className="kidea-panel p-5 space-y-3">
          <div>
            <h2 className="text-sm font-medium text-[var(--text-primary)]">
              Kebijakan Backup (<span className="font-mono">backup-policy.yaml</span>)
            </h2>
            <p className="text-xs text-[var(--text-secondary)] mt-1">
              Tersimpan di volume NAS. Penjadwalan otomatis memakai cron/systemd di KideaOS Linux.
            </p>
          </div>
          <textarea
            rows={8}
            value={policyYaml}
            onChange={(e) => setPolicyYaml(e.target.value)}
            className="kidea-input w-full p-3 text-xs font-mono"
          />
          <button
            type="button"
            disabled={savingPolicy}
            onClick={handleSavePolicy}
            className="kidea-btn-primary w-full py-2 text-xs inline-flex items-center justify-center gap-2"
          >
            <Save className="w-4 h-4" strokeWidth={1.5} />
            {savingPolicy ? 'Menyimpan...' : 'Simpan Kebijakan'}
          </button>
        </div>

        {/* Archives Table */}
        <div className="lg:col-span-2">
          <DataTable
            data={files}
            columns={columns}
            rowKey={(f) => f.path}
            loading={loading}
            compact={compact}
            searchPlaceholder="Filter arsip backup..."
            emptyTitle="Belum ada file backup"
            emptyDescription="Jalankan Uji Pulih atau Ekspor konfigurasi untuk menyimpan berkas ke /Backups."
          />
        </div>
      </div>

      </details>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`Hapus "${deleteTarget?.name ?? ''}"?`}
        description="File cadangan ini akan dihapus permanen dari /nas/Backups."
        confirmLabel="Hapus"
        cancelLabel="Batal"
        onCancel={() => setDeleteTarget(null)}
        onConfirm={async () => {
          if (deleteTarget) {
            await api.deleteFile(deleteTarget.path);
            setDeleteTarget(null);
            onToast('info', 'Berkas backup dihapus.');
            loadBackups();
          }
        }}
      />
      <ConfirmDialog
        open={Boolean(deleteSnapTarget)}
        title={`Hapus snapshot "${deleteSnapTarget?.jobName ?? ''}"?`}
        description={deleteSnapTarget?.engine === 'native'
          ? 'Arsip snapshot ini akan dihapus dari penyimpanan tujuan.'
          : 'Catatan snapshot akan dihapus dari KIDEA. Kelola arsip di penyimpanan tujuan.'}
        confirmLabel="Hapus Snapshot"
        cancelLabel="Batal"
        onCancel={() => setDeleteSnapTarget(null)}
        onConfirm={async () => {
          if (deleteSnapTarget) {
            await api.deleteBackupSnapshot(deleteSnapTarget.id);
            setDeleteSnapTarget(null);
            onToast('info', 'Snapshot backup dihapus.');
            loadBackups();
          }
        }}
      />
    </div>
  );
};
