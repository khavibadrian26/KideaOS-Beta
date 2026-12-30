// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import {
  ArrowLeft,
  ChevronRight,
  FileText,
  Folder,
  FolderPlus,
  Lock,
  RefreshCw,
  Save,
  Share2,
  Trash2,
  X,
} from 'lucide-react';
import { api, formatBytes } from '../api';
import type { FileItem, NavPage, StorageVolume } from '../types';
import type { BeginnerSetupState } from '../utils/setupStore';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DownloadButton, UploadButton, VolumeCapacityBanner } from './ui/FileTransfers';

import { canRemoveItem } from '../utils/storageSummary';
import type { SetupProgress } from '../utils/setupStore';

interface MyFilesViewProps {
  progress: SetupProgress;
  simpleMode: boolean;
  readOnly: boolean;
  isMember?: boolean;
  setupState: BeginnerSetupState;
  onNavigate: (page: NavPage) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const MyFilesView: React.FC<MyFilesViewProps> = ({
  readOnly,
  isMember = false,
  progress,
  simpleMode,
  setupState,
  onNavigate,
  onToast,
}) => {
  const [currentPath, setCurrentPath] = useState('/');
  const [items, setItems] = useState<FileItem[]>([]);
  const [volume, setVolume] = useState<StorageVolume | null | undefined>(undefined);
  const [folderReadOnly, setFolderReadOnly] = useState(false);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [editorFile, setEditorFile] = useState<{ path: string; content: string } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<FileItem | null>(null);
  const effectiveReadOnly = readOnly || folderReadOnly;

  const loadFiles = async (targetPath = currentPath) => {
    setLoading(true);
    setErr(null);
    try {
      const res = await api.listFiles(targetPath);
      setCurrentPath(res.path);
      setItems(res.items);
      setVolume(res.volume ?? null);
      setFolderReadOnly(Boolean(res.readOnly));
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Gagal membuka daftar folder.');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadFiles('/');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleCreateFolder = async (e: React.FormEvent) => {
    e.preventDefault();
    if (effectiveReadOnly || !newFolderName.trim()) return;
    const clean = newFolderName.trim().replace(/[\\/]/g, '-');
    const target = (currentPath === '/' ? '' : currentPath) + '/' + clean;
    try {
      await api.createFolder(target);
      setNewFolderName('');
      setShowNewFolder(false);
      onToast('success', `Folder "${clean}" berhasil dibuat.`);
      loadFiles(currentPath);
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Gagal membuat folder.');
    }
  };

  const handleOpenFile = async (item: FileItem) => {
    try {
      const res = await api.readFile(item.path);
      setEditorFile({ path: item.path, content: res.content });
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Berkas tidak bisa dibuka.');
    }
  };

  const handleSaveFile = async () => {
    if (effectiveReadOnly || !editorFile) return;
    try {
      await api.writeFile(editorFile.path, editorFile.content);
      setEditorFile(null);
      onToast('success', 'Perubahan berkas disimpan.');
      loadFiles(currentPath);
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Gagal menyimpan berkas.');
    }
  };

  const breadcrumbs = currentPath.split('/').filter(Boolean);
  const needsInitialSetup = currentPath === '/' && !progress.configured && items.length === 0;

  return (
    <div className="max-w-[1160px] mx-auto px-3 sm:px-5 lg:px-6 pt-4 pb-12 space-y-4">
      {/* Top Navigation & Actions */}
      <div className="kidea-panel p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-0.5">
          <h1 className="text-lg sm:text-xl font-medium text-[var(--text-primary)]">
            File Saya
          </h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Unggah foto, video, dan dokumen hingga 8 GiB per berkas. Nama yang sudah ada akan dilewati.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => onNavigate('dashboard')}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <ArrowLeft className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Kembali ke Beranda</span>
          </button>

          {!isMember && (
            <button
              type="button"
              onClick={() => onNavigate('sharing')}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              <Share2 className="w-4 h-4" strokeWidth={1.5} />
              <span>Berbagi Folder</span>
            </button>
          )}
        </div>
      </div>

      {/* Breadcrumbs & Folder Actions */}
      <div className="kidea-panel p-3.5 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1 text-xs overflow-x-auto min-w-0">
            <button
              type="button"
              onClick={() => loadFiles('/')}
              className="px-2.5 py-1.5 rounded-lg hover:bg-[var(--bg-hover)] text-[var(--accent)] font-medium shrink-0"
            >
              Folder Utama
            </button>
            {breadcrumbs.map((seg, idx) => {
              const target = '/' + breadcrumbs.slice(0, idx + 1).join('/');
              return (
                <React.Fragment key={target}>
                  <ChevronRight className="w-3.5 h-3.5 text-[var(--text-muted)] shrink-0" strokeWidth={1.5} />
                  <button
                    type="button"
                    onClick={() => loadFiles(target)}
                    className="px-2 py-1.5 rounded-lg hover:bg-[var(--bg-hover)] text-[var(--text-primary)] shrink-0"
                  >
                    {seg}
                  </button>
                </React.Fragment>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {!effectiveReadOnly && <UploadButton folder={currentPath} volume={volume} onRefresh={() => loadFiles()} disabled={loading || !!err} />}
            {effectiveReadOnly ? (
              <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded bg-[var(--bg-elevated)] text-xs text-[var(--text-secondary)]">
                <Lock className="w-3.5 h-3.5" strokeWidth={1.5} />
                {isMember && currentPath === '/' ? 'Pilih folder yang dibagikan' : 'Hanya Baca'}
              </span>
            ) : (
              <button
                type="button"
                disabled={Boolean(volume?.readOnly)}
                onClick={() => setShowNewFolder((v) => !v)}
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs disabled:opacity-45"
              >
                <FolderPlus className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                <span>Folder Baru</span>
              </button>
            )}
            <button
              type="button"
              onClick={() => loadFiles(currentPath)}
              className="kidea-btn-secondary min-w-[44px] min-h-[44px] md:min-w-0 md:min-h-0 md:w-8 md:h-8 grid place-items-center"
              aria-label="Muat ulang daftar folder"
              title="Muat ulang"
            >
              <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            </button>
          </div>
        </div>

        <VolumeCapacityBanner volume={volume} />

        {showNewFolder && !effectiveReadOnly && (
          <form
            onSubmit={handleCreateFolder}
            className="flex flex-wrap items-center gap-2 pt-2 border-t border-[var(--border-subtle)]"
          >
            <input
              autoFocus
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              placeholder="Contoh: Foto-Liburan"
              className="kidea-input flex-1 min-w-[180px] px-3 py-2 text-xs"
            />
            <button
              type="submit"
              className="kidea-btn-primary px-3.5 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              Buat Folder
            </button>
            <button
              type="button"
              onClick={() => setShowNewFolder(false)}
              className="kidea-btn-secondary px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              Batal
            </button>
          </form>
        )}

        {/* Folder & File List */}
        {err ? (
          <div className="p-4 rounded-xl bg-[var(--status-danger-bg)] text-xs text-[var(--text-primary)] flex flex-wrap items-center justify-between gap-2">
            <span role="alert">{/forbidden|denied|administrator required|403/i.test(err) ? 'Akses ke folder ini ditolak.' : err}</span>
            <button
              type="button"
              onClick={() => loadFiles(currentPath)}
              className="kidea-btn-primary px-3 py-1.5 text-xs"
            >
              Coba Lagi
            </button>
          </div>
        ) : loading ? (
          <div className="py-10 text-center text-xs text-[var(--text-secondary)]">
            Memuat folder dan file...
          </div>
        ) : items.length === 0 ? (
          <div className="py-10 text-center space-y-3">
            <div className="text-sm font-medium text-[var(--text-primary)]">
              {isMember && currentPath === '/'
                ? 'Belum ada folder yang dibagikan ke akun Anda'
                : needsInitialSetup
                ? 'Belum ada folder di sini'
                : 'Folder ini masih kosong'}
            </div>
            <p className="text-xs text-[var(--text-secondary)] max-w-md mx-auto">
              {isMember && currentPath === '/'
                ? 'Minta pemilik server mengizinkan akun Anda pada salah satu folder di menu Berbagi Folder.'
                : effectiveReadOnly
                ? 'Belum ada berkas yang dapat dilihat.'
                : 'Pilih Unggah untuk menambahkan berkas dari perangkat Anda.'}
            </p>
            <div className="flex flex-wrap justify-center gap-2">
              {!isMember && needsInitialSetup ? (
                <button
                  type="button"
                  onClick={() => onNavigate('setup')}
                  className="kidea-btn-primary px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
                >
                  {progress.action}
                </button>
              ) : currentPath !== '/' && (
                <button
                  type="button"
                  onClick={() => loadFiles('/')}
                  className="kidea-btn-secondary px-4 min-h-[44px] md:min-h-0 md:h-9 text-xs"
                >
                  Kembali ke Folder Utama
                </button>
              )}
            </div>
          </div>
        ) : (
          <div className="divide-y divide-[var(--border-subtle)]">
            {items.map((item) => {
              const isSharedFolder =
                item.isDir &&
                progress.configured &&
                item.path.toLowerCase() === setupState.sharePath.toLowerCase();

              return (
                <div
                  key={item.path}
                  className="py-2.5 px-2 flex items-center justify-between gap-3 rounded-lg hover:bg-[var(--bg-hover)]"
                >
                  <button
                    type="button"
                    onClick={() => (item.isDir ? loadFiles(item.path) : handleOpenFile(item))}
                    className="flex items-center gap-3 min-w-0 flex-1 text-left min-h-[44px]"
                  >
                    {item.isDir ? (
                      <Folder
                        className="w-5 h-5 text-[var(--status-warning)] shrink-0"
                        strokeWidth={1.5}
                      />
                    ) : (
                      <FileText
                        className="w-5 h-5 text-[var(--accent)] shrink-0"
                        strokeWidth={1.5}
                      />
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-medium text-[var(--text-primary)] truncate">
                          {item.name}
                        </span>
                        {isSharedFolder && (
                          <span className="px-2 py-0.5 rounded bg-[var(--status-success-bg)] text-[var(--status-success)] text-[11px] font-medium">
                            Folder bersama
                          </span>
                        )}
                      </div>
                      <div className="kidea-caption tabular-nums">
                        {item.isDir
                          ? isSharedFolder
                            ? `${progress.preview ? "Demo · " : ""}${progress.allowed.length} akun diizinkan`
                            : 'Ketuk untuk membuka folder'
                          : `${formatBytes(item.sizeBytes)} · Diubah ${item.modifiedAt}`}
                      </div>
                    </div>
                  </button>

                  <div className="flex items-center gap-1.5 shrink-0">
                    {!readOnly && <DownloadButton item={item} />}
                    {!isMember && isSharedFolder && (
                      <button
                        type="button"
                        onClick={() => onNavigate('sharing')}
                        className="hidden sm:inline-flex kidea-btn-secondary px-2.5 py-1 text-xs"
                      >
                        Lihat Berbagi
                      </button>
                    )}
                    {!effectiveReadOnly && canRemoveItem(item, simpleMode) && (
                      <button
                        type="button"
                        onClick={() => setDeleteTarget(item)}
                        className="min-w-[44px] min-h-[44px] md:min-w-0 md:min-h-0 md:w-8 md:h-8 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--status-danger)] hover:bg-[var(--status-danger-bg)]"
                        aria-label={`Hapus ${item.name}`}
                        title={`Hapus ${item.name}`}
                      >
                        <Trash2 className="w-4 h-4" strokeWidth={1.5} />
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {!isMember && !progress.configured && currentPath === '/' && items.length > 0 && (
        <aside className="kidea-panel p-3 flex flex-wrap items-center justify-between gap-2 text-xs">
          <p className="text-[var(--text-secondary)]">
            Transfer web sudah tersedia. Aktifkan Samba untuk berbagi folder melalui SMB.
          </p>
          <button type="button" onClick={() => onNavigate('setup')} className="kidea-btn-secondary px-3 min-h-11 md:min-h-8">
            Panduan folder bersama
          </button>
        </aside>
      )}

      {/* File Viewer / Editor Modal */}
      {editorFile && (
        <div
          className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-3 sm:p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="kidea-glass-dialog w-full max-w-xl overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-default)] flex items-center justify-between gap-2">
              <span className="text-xs font-mono text-[var(--accent)] truncate">
                {editorFile.path}
              </span>
              <button
                type="button"
                onClick={() => setEditorFile(null)}
                className="min-w-[44px] min-h-[44px] md:min-w-0 md:min-h-0 md:w-8 md:h-8 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                aria-label="Tutup pratinjau file"
              >
                <X className="w-4 h-4" strokeWidth={1.5} />
              </button>
            </div>
            <div className="p-4 space-y-3">
              <textarea
                rows={12}
                readOnly={effectiveReadOnly}
                value={editorFile.content}
                onChange={(e) => setEditorFile({ ...editorFile, content: e.target.value })}
                className="kidea-input w-full p-3 text-xs font-mono"
              />
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setEditorFile(null)}
                  className="kidea-btn-secondary px-3 py-1.5 text-xs"
                >
                  Tutup
                </button>
                {!effectiveReadOnly && (
                  <button
                    type="button"
                    onClick={handleSaveFile}
                    className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                  >
                    <Save className="w-4 h-4" strokeWidth={1.5} />
                    <span>Simpan</span>
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`Hapus "${deleteTarget?.name ?? ''}"?`}
        description="Berkas atau folder ini akan dihapus permanen dari penyimpanan."
        confirmLabel="Hapus"
        cancelLabel="Batal"
        onCancel={() => setDeleteTarget(null)}
        onConfirm={async () => {
          if (!deleteTarget || !canRemoveItem(deleteTarget, simpleMode)) return;
          try {
            await api.deleteFile(deleteTarget.path);
            onToast('info', `${deleteTarget.name} dihapus.`);
            setDeleteTarget(null);
            loadFiles(currentPath);
          } catch (e) {
            onToast('error', e instanceof Error ? e.message : 'Gagal menghapus.');
          }
        }}
      />
    </div>
  );
};
