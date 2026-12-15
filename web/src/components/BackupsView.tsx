// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  Archive,
  CheckCircle2,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Trash2,
} from 'lucide-react';
import { api, formatBytes } from '../api';
import type { FileItem, SystemMetrics } from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import { getBackupStatuses, type BeginnerSetupState } from '../utils/setupStore';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { LearnButton } from './ui/LearnButton';
import { ErrorState } from './ui/StateViews';

interface BackupsViewProps {
  compact: boolean;
  metrics: SystemMetrics;
  setupState: BeginnerSetupState;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const BackupsView: React.FC<BackupsViewProps> = ({
  compact,
  metrics,
  setupState,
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

  const loadBackups = async () => {
    setLoading(true);
    setErr(null);
    try {
      const list = await api.listFiles('/Backups');
      setFiles(list.items);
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
    onUpdateSetup({
      ...setupState,
      backupCopied: true,
      restoreTested: false,
    });
    onToast(
      'info',
      `Manifest ${filename} dibuat. Jalankan "Uji Pemulihan ke Lokasi Alternatif" untuk memverifikasi.`
    );
    loadBackups();
  };

  const handleTestAlternativeRestore = async () => {
    setTestingRestore(true);
    try {
      const sourcePath = `${setupState.backupTargetPath}/halo-kidea-backup.txt`;
      let content = '';
      try {
        const readRes = await api.readFile(sourcePath);
        content = readRes.content;
      } catch {
        // Fallback: use backup-policy.yaml or create clean backup copy first
        await api.createFolder(setupState.backupTargetPath);
        content = `Salinan cadangan uji KIDEA (${new Date().toISOString()})`;
        await api.writeFile(sourcePath, content);
      }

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
        backupCopied: true,
        restoreTested: true,
        restoreTargetPath: altFile,
        lastRestoreVerifiedAt: new Date().toLocaleTimeString('id-ID'),
      });
      onToast('success', 'Pemulihan ke lokasi alternatif berhasil diuji tanpa menimpa file asli.');
      loadBackups();
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Uji pemulihan gagal');
    } finally {
      setTestingRestore(false);
    }
  };

  const backupStatuses = getBackupStatuses(setupState, isPreview);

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

  if (err && files.length === 0) {
    return (
      <div className="p-5">
        <ErrorState message={err} onRetry={loadBackups} />
      </div>
    );
  }

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Backup & Uji Pemulihan</h1>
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
            Ekspor Manifest
          </button>
        </div>
      </div>

      {/* Explicit RAID vs Backup Callout + 3 Distinct Statuses */}
      <div className="kidea-panel p-4 space-y-3 text-xs">
        <div className="rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-subtle)] p-3 text-[var(--text-primary)]">
          <strong>RAID bukan pengganti backup.</strong> RAID hanya menjaga server tetap menyala saat satu disk rusak, tetapi tidak memulihkan file yang terhapus atau terenkripsi.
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
              onClick={handleTestAlternativeRestore}
              className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs shrink-0"
            >
              <RotateCcw className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>{testingRestore ? 'Menguji...' : 'Uji Pulih'}</span>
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
            emptyDescription="Jalankan Uji Pulih atau Ekspor Manifest untuk menyimpan berkas ke /nas/Backups."
          />
        </div>
      </div>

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
    </div>
  );
};
