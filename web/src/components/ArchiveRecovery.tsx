// SPDX-License-Identifier: Apache-2.0

import React, { useState } from 'react';
import { ChevronDown, RotateCcw, Usb } from 'lucide-react';
import { api, formatBytes } from '../api';
import type { ArchiveRestoreResult, BackupMedia, RecoveryArchive } from '../types';

interface ArchiveRecoveryProps {
  onRestored?: (result: ArchiveRestoreResult) => void;
}

export function ArchiveRecovery({ onRestored }: ArchiveRecoveryProps) {
  const [open, setOpen] = useState(false);
  const [folder, setFolder] = useState('/Backups/Arsip-Harian');
  const [media, setMedia] = useState<BackupMedia[]>([]);
  const [archives, setArchives] = useState<RecoveryArchive[] | null>(null);
  const [selected, setSelected] = useState<RecoveryArchive | null>(null);
  const [passphrase, setPassphrase] = useState('');
  const [allowLegacy, setAllowLegacy] = useState(false);
  const [busy, setBusy] = useState<'scan' | 'restore' | null>(null);
  const [error, setError] = useState('');
  const [result, setResult] = useState<ArchiveRestoreResult | null>(null);

  function selectArchive(archive: RecoveryArchive | null) {
    setSelected(archive);
    setPassphrase('');
    setAllowLegacy(false);
    setError('');
    setResult(null);
  }

  function changeFolder(path: string) {
    setFolder(path);
    setArchives(null);
    selectArchive(null);
  }

  async function scan(event: React.FormEvent) {
    event.preventDefault();
    changeFolder(folder.trim());
    setBusy('scan');
    try {
      const found = await api.scanBackupFolder(folder.trim());
      setArchives(found);
      if (found.length === 1) selectArchive(found[0]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Folder cadangan tidak dapat dibaca.');
    } finally {
      setBusy(null);
    }
  }

  async function restore(event: React.FormEvent) {
    event.preventDefault();
    if (!selected || busy) return;
    setBusy('restore');
    setError('');
    setResult(null);
    try {
      const restored = await api.restoreArchive(folder, selected.name, passphrase, allowLegacy, selected.sha256);
      selectArchive(null);
      setResult(restored);
      onRestored?.(restored);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Arsip gagal dipulihkan.');
    } finally {
      setPassphrase('');
      setBusy(null);
    }
  }

  return (
    <div className="kidea-panel p-4 text-sm min-w-0">
      <button type="button" className="flex w-full items-center gap-2 text-left font-medium"
        aria-expanded={open} disabled={Boolean(busy)}
        onClick={() => {
          if (!open) api.getBackupMedia().then(setMedia).catch(() => setMedia([]));
          setPassphrase('');
          setOpen(!open);
        }}>
        <RotateCcw size={16} className="text-[var(--accent)]" />
        Pulihkan dari cadangan lama
        <ChevronDown size={16} className={`ml-auto ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div className="mt-3 space-y-3">
          <p className="text-xs text-[var(--text-secondary)]">
            Pilih folder di server atau USB yang terpasang. Sertakan berkas .recovery.json di samping arsip agar KideaOS
            bisa memeriksa isinya. Berkas dipulihkan ke folder baru di /Backups. Akun, pengaturan, dan aplikasi tetap seperti semula.
          </p>
          <form onSubmit={scan} className="space-y-2">
            <div className="flex flex-wrap items-end gap-2">
              <label className="min-w-0 flex-1 basis-56 text-xs">
                Folder arsip
                <input required disabled={Boolean(busy)} value={folder} onChange={(e) => changeFolder(e.target.value)}
                  className="kidea-input block w-full mt-1 px-3 py-2 font-mono" />
              </label>
              <button type="submit" disabled={Boolean(busy) || !folder.trim()} className="kidea-btn-secondary px-3 py-2 text-xs">
                {busy === 'scan' ? 'Memindai…' : 'Cari arsip'}
              </button>
            </div>
            <div className="flex flex-wrap gap-2 text-xs">
              {['/Backups', '/Backups/Arsip-Harian'].map(path => (
                <button key={path} type="button" disabled={Boolean(busy)} onClick={() => changeFolder(path)}
                  className="kidea-btn-secondary px-2 py-1">{path}</button>
              ))}
              {media.map(volume => (
                <button key={volume.mountPoint} type="button" disabled={Boolean(busy)}
                  className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1 max-w-full break-all"
                  onClick={() => changeFolder(`${volume.mountPoint}/kidea-backups`)}>
                  <Usb size={14} /> {volume.label || volume.mountPoint}{volume.uuid && ` · ${volume.uuid.slice(0, 8)}`}
                </button>
              ))}
            </div>
            {media.length === 0 && (
              <p className="text-xs text-[var(--text-muted)]">
                USB belum terdeteksi? Buka Storage &amp; Disk, pilih Pasang USB, lalu buka kembali panel ini.
              </p>
            )}
          </form>
          {archives?.length === 0 && <p role="status">Folder ini belum berisi arsip .tar.gz atau .tar.gz.kidea.enc.</p>}
          {archives && archives.length > 0 && (
            <form onSubmit={restore} className="space-y-3">
              <label className="block text-xs">
                Arsip yang akan dipulihkan
                <select className="kidea-input mt-1 block w-full min-w-0 px-2 py-2" disabled={Boolean(busy)}
                  value={selected?.name ?? ''} required
                  onChange={e => selectArchive(archives.find(a => a.name === e.target.value) ?? null)}>
                  <option value="">Pilih arsip</option>
                  {archives.map(a => <option key={a.name} value={a.name}>{a.name}</option>)}
                </select>
              </label>
              {selected && (
                <div className="space-y-3 text-xs">
                  <p className="break-all">{selected.name} · {formatBytes(selected.sizeBytes)} · {new Date(selected.modifiedAt).toLocaleString('id-ID')}
                    {selected.fileCount ? ` · ${selected.fileCount} berkas` : ''}
                  </p>
                  {selected.problem ? <p role="alert" className="text-[var(--status-danger)]">{selected.problem}</p> : (
                    <>
                      {selected.encrypted && (
                        <label className="block">Kata sandi cadangan
                          <input className="kidea-input mt-1 block w-full px-3 py-2" type="password" autoComplete="off" required
                            value={passphrase} disabled={Boolean(busy)} onChange={e => setPassphrase(e.target.value)} />
                        </label>
                      )}
                      {!selected.hasManifest && (
                        <label className="flex items-start gap-2">
                          <input type="checkbox" required checked={allowLegacy} disabled={Boolean(busy)}
                            onChange={e => setAllowLegacy(e.target.checked)} />
                          Saya ingin memulihkan arsip lama ini tanpa mencocokkan checksum dan jumlah berkas dengan manifest asli.
                        </label>
                      )}
                      <button type="submit" className="kidea-btn-primary px-3 py-2" disabled={Boolean(busy)}>
                        {busy === 'restore' ? 'Memulihkan… Biarkan jendela ini terbuka' : 'Pulihkan berkas'}
                      </button>
                    </>
                  )}
                </div>
              )}
            </form>
          )}
          {error && <p role="alert" className="text-xs break-words text-[var(--status-danger)]">{error}</p>}
          {result && <p role="status" className="break-words text-xs text-[var(--status-success)]">
            {result.filesRestored} berkas dipulihkan ke <strong>{result.restoredPath}</strong>.{' '}
            {result.manifestMatched ? 'Checksum dan jumlah berkas cocok.' : 'Arsip lama dipulihkan tanpa manifest.'}
          </p>}
        </div>
      )}
    </div>
  );
}
