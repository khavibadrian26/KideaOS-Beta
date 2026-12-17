// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import {
  ChevronRight,
  FilePlus,
  FileText,
  Folder,
  FolderPlus,
  HardDrive,
  Lock,
  RefreshCw,
  Save,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { api, formatBytes } from '../../api';
import type { FileItem, StorageVolume } from '../../types';
import { ConfirmDialog } from './ConfirmDialog';
import { DownloadButton, UploadButton, VolumeCapacityBanner } from './FileTransfers';

import { canRemoveItem } from '../../utils/storageSummary';

interface FilesWindowContentProps {
  simpleMode: boolean;
  readOnly: boolean;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
  onOpenFullStorage: () => void;
}

export const FilesWindowContent: React.FC<FilesWindowContentProps> = ({
  readOnly, simpleMode,
  onToast,
  onOpenFullStorage,
}) => {
  const [rootFolders, setRootFolders] = useState<FileItem[]>([]);
  const [currentPath, setCurrentPath] = useState('/');
  const [items, setItems] = useState<FileItem[]>([]);
  const [volume, setVolume] = useState<StorageVolume | null | undefined>(undefined);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<{ path: string; message: string } | null>(null);
  const [query, setQuery] = useState('');
  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [editorFile, setEditorFile] = useState<{
    path: string;
    content: string;
    isNew?: boolean;
  } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<FileItem | null>(null);

  const loadDirectory = async (pathToLoad: string) => {
    setLoading(true);
    setLoadError(null);
    try {
      const res = await api.listFiles(pathToLoad);
      setCurrentPath(res.path);
      setItems(res.items);
      setVolume(res.volume ?? null);
      if (res.path === '/') {
        setRootFolders(res.items.filter((i) => i.isDir));
      }
    } catch (e) {
      const reason = e instanceof Error ? e.message : '';
      setLoadError({
        path: pathToLoad,
        message: /forbidden|denied|administrator required|403/i.test(reason)
          ? 'Akses ke folder ini ditolak.' : 'Folder tidak dapat dibuka.',
      });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadDirectory('/');
  }, []);

  const handleCreateFolder = async (e: React.FormEvent) => {
    e.preventDefault();
    if (readOnly || !newFolderName.trim()) return;
    const target = (currentPath === '/' ? '' : currentPath) + '/' + newFolderName.trim();
    try {
      await api.createFolder(target);
      setNewFolderName('');
      setShowNewFolder(false);
      onToast('success', `Folder ${target} dibuat.`);
      loadDirectory(currentPath);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal membuat folder.');
    }
  };

  const handleOpenFile = async (item: FileItem) => {
    try {
      const res = await api.readFile(item.path);
      setEditorFile({ path: item.path, content: res.content });
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal membaca berkas.');
    }
  };

  const handleSaveFile = async () => {
    if (readOnly || !editorFile || !editorFile.path.trim()) return;
    try {
      await api.writeFile(editorFile.path, editorFile.content);
      setEditorFile(null);
      onToast('success', 'Berkas disimpan ke NAS.');
      loadDirectory(currentPath);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal menyimpan berkas.');
    }
  };

  const filteredItems = items.filter((it) => {
    const q = query.trim().toLowerCase();
    return !q || it.name.toLowerCase().includes(q);
  });

  const breadcrumbs = currentPath.split('/').filter(Boolean);

  return (
    <div className="flex flex-col md:flex-row h-full min-h-0">
      {/* Left sidebar folder list */}
      <aside
        aria-label="Folder NAS utama"
        className="md:w-48 shrink-0 border-b md:border-b-0 md:border-r border-[var(--border-subtle)] bg-[var(--bg-inset)] p-2.5 flex md:flex-col gap-1.5 overflow-x-auto md:overflow-y-auto"
      >
        <button
          type="button"
          onClick={() => loadDirectory('/')}
          className={`inline-flex items-center gap-2 px-2.5 py-2 min-h-[44px] md:min-h-[34px] rounded-lg text-xs font-medium shrink-0 transition-colors ${
            currentPath === '/'
              ? 'kidea-tab-active'
              : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
          }`}
        >
          <HardDrive className="w-4 h-4 text-[var(--accent)] shrink-0" strokeWidth={1.5} />
          <span>Semua (/nas)</span>
        </button>

        {rootFolders.map((folder) => {
          const active =
            currentPath === folder.path || currentPath.startsWith(folder.path + '/');
          return (
            <button
              key={folder.path}
              type="button"
              onClick={() => loadDirectory(folder.path)}
              className={`inline-flex items-center gap-2 px-2.5 py-2 min-h-[44px] md:min-h-[34px] rounded-lg text-xs shrink-0 transition-colors ${
                active
                  ? 'kidea-tab-active font-medium'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              <Folder className="w-4 h-4 text-[var(--status-warning)] shrink-0" strokeWidth={1.5} />
              <span className="truncate">{folder.name}</span>
            </button>
          );
        })}

        <div className="hidden md:block mt-auto pt-2 border-t border-[var(--border-subtle)]">
          <button
            type="button"
            onClick={onOpenFullStorage}
            className="w-full text-left px-2.5 py-1.5 rounded-lg text-xs text-[var(--accent)] hover:underline"
          >
            Buka Storage & Shares →
          </button>
        </div>
      </aside>

      {/* Main directory listing */}
      <div className="flex-1 min-w-0 flex flex-col min-h-0">
        {/* Path & Actions Toolbar */}
        <div className="p-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1 text-xs font-mono overflow-x-auto min-w-0">
            <button
              type="button"
              onClick={() => loadDirectory('/')}
              className="px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-[var(--accent)] font-medium shrink-0"
            >
              /nas
            </button>
            {breadcrumbs.map((seg, idx) => {
              const target = '/' + breadcrumbs.slice(0, idx + 1).join('/');
              return (
                <React.Fragment key={target}>
                  <ChevronRight className="w-3.5 h-3.5 text-[var(--text-muted)] shrink-0" strokeWidth={1.5} />
                  <button
                    type="button"
                    onClick={() => loadDirectory(target)}
                    className="px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-[var(--text-primary)] shrink-0"
                  >
                    {seg}
                  </button>
                </React.Fragment>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {!readOnly && <UploadButton folder={currentPath} volume={volume} onRefresh={() => loadDirectory(currentPath)} disabled={loading || !!loadError} />}
            {readOnly && (
              <span className="inline-flex items-center gap-1 px-2 py-1 rounded bg-[var(--bg-elevated)] border border-[var(--border-default)] text-xs text-[var(--text-secondary)]">
                <Lock className="w-3.5 h-3.5" strokeWidth={1.5} />
                Hanya Baca (Viewer)
              </span>
            )}
            <button
              type="button"
              disabled={readOnly || Boolean(volume?.readOnly)}
              onClick={() => setShowNewFolder((v) => !v)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 min-h-[44px] md:min-h-0 md:h-8 text-xs disabled:opacity-45"
            >
              <FolderPlus className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>Folder Baru</span>
            </button>
            <button
              type="button"
              disabled={readOnly || Boolean(volume?.readOnly)}
              onClick={() =>
                setEditorFile({
                  path: (currentPath === '/' ? '' : currentPath) + '/catatan.txt',
                  content: '',
                  isNew: true,
                })
              }
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 min-h-[44px] md:min-h-0 md:h-8 text-xs disabled:opacity-45"
            >
              <FilePlus className="w-4 h-4" strokeWidth={1.5} />
              <span>Berkas Baru</span>
            </button>
            <button
              type="button"
              onClick={() => loadDirectory(currentPath)}
              className="kidea-btn-secondary w-11 h-11 md:w-8 md:h-8 grid place-items-center"
              title="Muat ulang folder"
              aria-label="Muat ulang folder"
            >
              <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            </button>
          </div>
        </div>

        {/* Search & New folder inline bar */}
        <div className="px-3 py-2 border-b border-[var(--border-subtle)] flex flex-wrap items-center gap-2">
          <div className="relative flex-1 min-w-[160px]">
            <Search
              className="w-4 h-4 text-[var(--text-muted)] absolute left-2.5 top-1/2 -translate-y-1/2"
              strokeWidth={1.5}
            />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter berkas di folder ini"
              className="kidea-input w-full pl-8 pr-3 py-1.5 text-xs"
            />
          </div>
          {showNewFolder && !readOnly && (
            <form onSubmit={handleCreateFolder} className="flex items-center gap-2">
              <input
                autoFocus
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Nama folder baru"
                className="kidea-input px-2.5 py-1.5 text-xs w-40"
              />
              <button type="submit" className="kidea-btn-primary px-3 py-1.5 text-xs">
                Buat
              </button>
              <button
                type="button"
                onClick={() => setShowNewFolder(false)}
                className="kidea-btn-secondary px-2.5 py-1.5 text-xs"
              >
                Batal
              </button>
            </form>
          )}
        </div>

        <div className="px-3 pt-2">
          <VolumeCapacityBanner volume={volume} />
        </div>

        {/* File list */}
        <div className="flex-1 overflow-y-auto divide-y divide-[var(--border-subtle)] p-2">
          {loading ? (
            <div className="py-10 text-center text-xs text-[var(--text-secondary)]">
              Memuat isi direktori NAS...
            </div>
          ) : loadError ? (
            <div role="alert" className="py-10 text-center space-y-3 text-sm">
              <p>{loadError.message}</p>
              <button type="button" className="kidea-btn-secondary px-4 min-h-[44px]"
                onClick={() => loadDirectory(loadError.path)}>Coba lagi</button>
            </div>
          ) : filteredItems.length === 0 ? (
            <div className="py-10 text-center text-xs text-[var(--text-secondary)]">
              {query ? 'Tidak ada berkas yang cocok.' : 'Folder ini kosong.'}
            </div>
          ) : (
            filteredItems.map((item) => (
              <div
                key={item.path}
                className="flex items-center justify-between gap-3 px-2.5 py-2 rounded-lg hover:bg-[var(--bg-hover)]"
              >
                <button
                  type="button"
                  onClick={() => (item.isDir ? loadDirectory(item.path) : handleOpenFile(item))}
                  className="flex items-center gap-2.5 min-w-0 flex-1 text-left min-h-[36px]"
                >
                  {item.isDir ? (
                    <Folder className="w-4 h-4 text-[var(--status-warning)] shrink-0" strokeWidth={1.5} />
                  ) : (
                    <FileText className="w-4 h-4 text-[var(--accent)] shrink-0" strokeWidth={1.5} />
                  )}
                  <span className="text-xs font-medium text-[var(--text-primary)] truncate">
                    {item.name}
                  </span>
                </button>

                <div className="flex items-center gap-3 shrink-0">
                  <span className="hidden sm:inline text-xs font-mono tabular-nums text-[var(--text-muted)]">
                    {item.isDir ? 'Folder' : formatBytes(item.sizeBytes)}
                  </span>
                  <span className="hidden md:inline text-xs font-mono tabular-nums text-[var(--text-muted)]">
                    {item.modifiedAt}
                  </span>
                  {!readOnly && <DownloadButton item={item} />}
                  {!readOnly && canRemoveItem(item, simpleMode) && (
                    <button
                      type="button"
                      onClick={() => setDeleteTarget(item)}
                      className="w-9 h-9 md:w-7 md:h-7 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--status-danger)] hover:bg-[var(--status-danger-bg)]"
                      title={`Hapus ${item.name}`}
                      aria-label={`Hapus ${item.name}`}
                    >
                      <Trash2 className="w-4 h-4" strokeWidth={1.5} />
                    </button>
                  )}
                </div>
              </div>
            ))
          )}
        </div>
      </div>

      {/* Inline File Preview / Editor */}
      {editorFile && (
        <div className="fixed inset-0 z-[60] bg-black/60 flex items-center justify-center p-4">
          <div className="kidea-popover w-full max-w-xl overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-default)] flex items-center justify-between gap-2">
              {editorFile.isNew ? (
                <input
                  value={editorFile.path}
                  onChange={(e) => setEditorFile({ ...editorFile, path: e.target.value })}
                  className="kidea-input flex-1 px-2.5 py-1 text-xs font-mono"
                />
              ) : (
                <span className="text-xs font-mono text-[var(--accent)] truncate">
                  {editorFile.path}
                </span>
              )}
              <button
                type="button"
                onClick={() => setEditorFile(null)}
                className="w-9 h-9 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                aria-label="Tutup editor"
              >
                <X className="w-4 h-4" strokeWidth={1.5} />
              </button>
            </div>
            <div className="p-4 space-y-3">
              <textarea
                rows={12}
                readOnly={readOnly}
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
                {!readOnly && (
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
        description="Berkas atau folder akan dihapus secara permanen dari penyimpanan NAS host."
        confirmLabel="Hapus"
        cancelLabel="Batal"
        onCancel={() => setDeleteTarget(null)}
        onConfirm={async () => {
          if (!deleteTarget || !canRemoveItem(deleteTarget, simpleMode)) return;
          try {
            await api.deleteFile(deleteTarget.path);
            onToast('info', `${deleteTarget.name} dihapus.`);
            setDeleteTarget(null);
            loadDirectory(currentPath);
          } catch (err) {
            onToast('error', err instanceof Error ? err.message : 'Gagal menghapus.');
          }
        }}
      />
    </div>
  );
};
