// SPDX-License-Identifier: Apache-2.0

import React, { useState } from 'react';
import { ChevronDown, RefreshCw, RotateCcw, Usb } from 'lucide-react';
import { api, formatBytes } from '../api';
import type {
  ArchiveRestoreResult,
  BackupMedia,
  RecoveryArchive,
  ResticSnapshotInfo,
} from '../types';

interface ArchiveRecoveryProps {
  setupMode?: boolean;
  activationCode?: string;
  onRestored?: (result: ArchiveRestoreResult) => void;
}

function hasSystemBundle(archive: RecoveryArchive | null): boolean {
  if (!archive || archive.manifestVersion !== 2 || !archive.scope) return false;
  return Boolean(archive.scope.systemState || (archive.scope.apps && archive.scope.apps.length > 0));
}

export function ArchiveRecovery({
  setupMode = false,
  activationCode = '',
  onRestored,
}: ArchiveRecoveryProps) {
  const [open, setOpen] = useState(setupMode);
  const [sourceType, setSourceType] = useState<'native' | 'restic'>('native');
  const [folder, setFolder] = useState('/Backups/Arsip-Harian');
  const [media, setMedia] = useState<BackupMedia[]>([]);
  const [mediaLoaded, setMediaLoaded] = useState(false);

  // Native archive state
  const [archives, setArchives] = useState<RecoveryArchive[] | null>(null);
  const [selected, setSelected] = useState<RecoveryArchive | null>(null);
  const [passphrase, setPassphrase] = useState('');
  const [allowLegacy, setAllowLegacy] = useState(false);
  const [applySystem, setApplySystem] = useState(false);

  // Restic repository state
  const [resticPassphrase, setResticPassphrase] = useState('');
  const [resticSnapshots, setResticSnapshots] = useState<ResticSnapshotInfo[] | null>(null);
  const [selectedResticId, setSelectedResticId] = useState('');

  const [busy, setBusy] = useState<'media' | 'scan' | 'restore' | null>(null);
  const [error, setError] = useState('');
  const [result, setResult] = useState<ArchiveRestoreResult | null>(null);

  const code = setupMode ? activationCode.trim() : undefined;

  function selectArchive(archive: RecoveryArchive | null) {
    setSelected(archive);
    setPassphrase('');
    setAllowLegacy(false);
    setApplySystem(setupMode ? hasSystemBundle(archive) : false);
    setError('');
    setResult(null);
  }

  function changeFolder(path: string) {
    setFolder(path);
    setArchives(null);
    setResticSnapshots(null);
    setSelectedResticId('');
    selectArchive(null);
  }

  async function refreshMedia() {
    if (setupMode && !code) {
      setError('Masukkan kode aktivasi server terlebih dahulu.');
      return;
    }
    setBusy('media');
    setError('');
    try {
      const items = await api.getBackupMedia(code);
      setMedia(items);
      setMediaLoaded(true);
    } catch (err) {
      setMedia([]);
      setMediaLoaded(true);
      setError(err instanceof Error ? err.message : 'Media USB belum dapat diperiksa.');
    } finally {
      setBusy(null);
    }
  }

  async function scanNative(event: React.FormEvent) {
    event.preventDefault();
    if (setupMode && !code) {
      setError('Masukkan kode aktivasi server terlebih dahulu.');
      return;
    }
    const target = folder.trim();
    changeFolder(target);
    setBusy('scan');
    try {
      const found = await api.scanBackupFolder(target, code);
      setArchives(found);
      if (found.length === 1) selectArchive(found[0]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Folder cadangan tidak dapat dibaca.');
    } finally {
      setBusy(null);
    }
  }

  async function restoreNative(event: React.FormEvent) {
    event.preventDefault();
    if (!selected || busy) return;
    if (setupMode && !code) {
      setError('Masukkan kode aktivasi server terlebih dahulu.');
      return;
    }
    setBusy('restore');
    setError('');
    setResult(null);
    try {
      const restored = await api.restoreArchive(
        folder.trim(),
        selected.name,
        passphrase,
        allowLegacy,
        selected.sha256,
        {
          applySystem: applySystem && hasSystemBundle(selected),
          activationCode: code,
        }
      );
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

  async function scanRestic(event: React.FormEvent) {
    event.preventDefault();
    if (setupMode && !code) {
      setError('Masukkan kode aktivasi server terlebih dahulu.');
      return;
    }
    if (!resticPassphrase.trim()) {
      setError('Kata sandi repositori Restic wajib diisi.');
      return;
    }
    setBusy('scan');
    setError('');
    setResult(null);
    setResticSnapshots(null);
    setSelectedResticId('');
    try {
      const found = await api.scanResticRecovery(folder.trim(), resticPassphrase, code);
      setResticSnapshots(found);
      if (found.length === 1) setSelectedResticId(found[0].id);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Repositori Restic tidak dapat dibaca.');
    } finally {
      setBusy(null);
    }
  }

  async function restoreRestic(event: React.FormEvent) {
    event.preventDefault();
    if (!selectedResticId || busy) return;
    if (setupMode && !code) {
      setError('Masukkan kode aktivasi server terlebih dahulu.');
      return;
    }
    setBusy('restore');
    setError('');
    setResult(null);
    try {
      const restored = await api.restoreResticRecovery(
        folder.trim(),
        selectedResticId,
        resticPassphrase,
        code
      );
      setResult(restored);
      onRestored?.(restored);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Snapshot Restic gagal dipulihkan.');
    } finally {
      setBusy(null);
    }
  }

  const body = (
    <div className={setupMode ? 'space-y-3' : 'mt-3 space-y-3'}>
      <p className="text-xs text-[var(--text-secondary)]">
        {setupMode
          ? 'Pilih media USB atau folder cadangan lama. Untuk mengembalikan akun, share SMB, dan aplikasi, gunakan arsip manifest v2 (sertakan berkas .recovery.json di samping arsip).'
          : 'Pilih folder di server atau USB yang terpasang. Sertakan berkas .recovery.json di samping arsip agar KideaOS dapat memverifikasi isi dan cakupannya.'}
      </p>

      {!setupMode && (
        <div className="inline-flex rounded-lg border border-[var(--border-default)] bg-[var(--bg-inset)] p-0.5 text-xs">
          <button
            type="button"
            disabled={Boolean(busy)}
            onClick={() => { setSourceType('native'); setError(''); setResult(null); }}
            className={`px-3 py-1 rounded-md transition ${sourceType === 'native' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] font-medium' : 'text-[var(--text-secondary)]'}`}
          >
            Arsip Bawaan (.tar.gz)
          </button>
          <button
            type="button"
            disabled={Boolean(busy)}
            onClick={() => { setSourceType('restic'); setError(''); setResult(null); }}
            className={`px-3 py-1 rounded-md transition ${sourceType === 'restic' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] font-medium' : 'text-[var(--text-secondary)]'}`}
          >
            Repositori Restic
          </button>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-2 text-xs">
        {['/Backups', '/Backups/Arsip-Harian'].map((path) => (
          <button
            key={path}
            type="button"
            disabled={Boolean(busy)}
            onClick={() => changeFolder(path)}
            className="kidea-btn-secondary px-2 py-1"
          >
            {path}
          </button>
        ))}
        <button
          type="button"
          disabled={Boolean(busy)}
          onClick={() => void refreshMedia()}
          className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1"
        >
          <RefreshCw size={13} className={busy === 'media' ? 'animate-spin' : ''} />
          Deteksi media USB
        </button>
        {media.map((volume) => (
          <button
            key={volume.mountPoint}
            type="button"
            disabled={Boolean(busy)}
            className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1 max-w-full break-all"
            onClick={() => changeFolder(`${volume.mountPoint}/kidea-backups`)}
          >
            <Usb size={14} /> {volume.label || volume.mountPoint}
            {volume.uuid && ` · ${volume.uuid.slice(0, 8)}`}
          </button>
        ))}
      </div>

      {mediaLoaded && media.length === 0 && (
        <p className="text-xs text-[var(--text-muted)]">
          USB belum terdeteksi? {setupMode ? 'Pastikan drive USB terpasang pada mesin ini.' : 'Buka Storage & Disk, pilih Pasang USB, lalu klik Deteksi media USB.'}
        </p>
      )}

      {sourceType === 'native' || setupMode ? (
        <>
          <form onSubmit={scanNative} className="flex flex-wrap items-end gap-2">
            <label className="min-w-0 flex-1 basis-52 text-xs">
              Folder arsip
              <input
                required
                disabled={Boolean(busy)}
                value={folder}
                onChange={(e) => changeFolder(e.target.value)}
                className="kidea-input block w-full mt-1 px-3 py-2 text-base sm:text-xs font-mono"
              />
            </label>
            <button
              type="submit"
              disabled={Boolean(busy) || !folder.trim()}
              className="kidea-btn-secondary min-h-11 sm:min-h-0 px-3 py-2 text-xs"
            >
              {busy === 'scan' ? 'Memindai…' : 'Cari arsip'}
            </button>
          </form>

          {archives?.length === 0 && (
            <p role="status" className="text-xs">Folder ini belum berisi arsip .tar.gz atau .tar.gz.kidea.enc.</p>
          )}

          {archives && archives.length > 0 && (
            <form onSubmit={restoreNative} className="space-y-3">
              <label className="block text-xs">
                Arsip yang akan dipulihkan
                <select
                  className="kidea-input mt-1 block w-full min-w-0 px-2 py-2 text-base sm:text-xs"
                  disabled={Boolean(busy)}
                  value={selected?.name ?? ''}
                  required
                  onChange={(e) => selectArchive(archives.find((a) => a.name === e.target.value) ?? null)}
                >
                  <option value="">Pilih arsip</option>
                  {archives.map((a) => (
                    <option key={a.name} value={a.name}>
                      {a.name}{a.manifestVersion === 2 ? ' (v2)' : ''}
                    </option>
                  ))}
                </select>
              </label>

              {selected && (
                <div className="space-y-3 text-xs">
                  <p className="break-all">
                    {selected.name} · {formatBytes(selected.sizeBytes)} ·{' '}
                    {new Date(selected.createdAt || selected.modifiedAt).toLocaleString('id-ID')}
                    {selected.fileCount ? ` · ${selected.fileCount} berkas` : ''}
                  </p>

                  {selected.manifestVersion === 2 && selected.scope && (
                    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-inset)] p-2.5 space-y-1">
                      <p className="font-medium text-[var(--text-primary)]">
                        Manifest v2
                        {selected.sourceHostname ? ` · ${selected.sourceHostname}` : ''}
                        {selected.kideaVersion ? ` · KideaOS v${selected.kideaVersion}` : ''}
                      </p>
                      <p className="text-[var(--text-secondary)]">
                        Folder: {selected.scope.folders?.length ? selected.scope.folders.join(', ') : '-'}
                      </p>
                      <p className="text-[var(--text-secondary)]">
                        State sistem: {selected.scope.systemState ? 'Akun, share SMB & pengaturan' : 'Tidak disertakan'}
                      </p>
                      <p className="text-[var(--text-secondary)]">
                        Aplikasi: {selected.scope.apps?.length ? selected.scope.apps.join(', ') : 'Tidak disertakan'}
                      </p>
                    </div>
                  )}

                  {selected.problem ? (
                    <p role="alert" className="text-[var(--status-danger)]">{selected.problem}</p>
                  ) : (
                    <>
                      {selected.encrypted && (
                        <label className="block">
                          Kata sandi cadangan
                          <input
                            className="kidea-input mt-1 block w-full px-3 py-2 text-base sm:text-xs"
                            type="password"
                            autoComplete="off"
                            required
                            value={passphrase}
                            disabled={Boolean(busy)}
                            onChange={(e) => setPassphrase(e.target.value)}
                          />
                        </label>
                      )}

                      {hasSystemBundle(selected) && (
                        <label className="flex items-start gap-2">
                          <input
                            type="checkbox"
                            checked={applySystem}
                            disabled={Boolean(busy)}
                            onChange={(e) => setApplySystem(e.target.checked)}
                          />
                          <span>
                            {setupMode
                              ? 'Pulihkan penuh ke mesin ini (akun, share SMB, pengaturan, folder NAS, dan data aplikasi).'
                              : 'Terapkan akun, share SMB, pengaturan, dan data aplikasi ke server ini (menimpa konfigurasi saat ini).'}
                          </span>
                        </label>
                      )}

                      {!selected.hasManifest && (
                        <label className="flex items-start gap-2">
                          <input
                            type="checkbox"
                            required
                            checked={allowLegacy}
                            disabled={Boolean(busy)}
                            onChange={(e) => setAllowLegacy(e.target.checked)}
                          />
                          Saya ingin memulihkan arsip lama ini tanpa mencocokkan checksum dan jumlah berkas dengan manifest asli.
                        </label>
                      )}

                      <button
                        type="submit"
                        className="kidea-btn-primary w-full sm:w-auto min-h-11 sm:min-h-0 px-3 py-2"
                        disabled={Boolean(busy)}
                      >
                        {busy === 'restore'
                          ? 'Memulihkan… Biarkan jendela ini terbuka'
                          : applySystem && hasSystemBundle(selected)
                          ? 'Pulihkan server penuh'
                          : 'Pulihkan berkas'}
                      </button>
                    </>
                  )}
                </div>
              )}
            </form>
          )}
        </>
      ) : (
        <>
          <form onSubmit={scanRestic} className="space-y-2">
            <div className="flex flex-wrap items-end gap-2">
              <label className="min-w-0 flex-1 basis-52 text-xs">
                Folder repositori Restic
                <input
                  required
                  disabled={Boolean(busy)}
                  value={folder}
                  onChange={(e) => changeFolder(e.target.value)}
                  className="kidea-input block w-full mt-1 px-3 py-2 text-base sm:text-xs font-mono"
                />
              </label>
              <label className="min-w-0 flex-1 basis-44 text-xs">
                Kata sandi Restic
                <input
                  required
                  type="password"
                  autoComplete="off"
                  disabled={Boolean(busy)}
                  value={resticPassphrase}
                  onChange={(e) => setResticPassphrase(e.target.value)}
                  className="kidea-input block w-full mt-1 px-3 py-2 text-base sm:text-xs"
                />
              </label>
              <button
                type="submit"
                disabled={Boolean(busy) || !folder.trim() || !resticPassphrase.trim()}
                className="kidea-btn-secondary min-h-11 sm:min-h-0 px-3 py-2 text-xs"
              >
                {busy === 'scan' ? 'Memindai…' : 'Pindai snapshot'}
              </button>
            </div>
          </form>

          {resticSnapshots?.length === 0 && (
            <p role="status" className="text-xs">Repositori ini belum memiliki snapshot yang dapat dipulihkan.</p>
          )}

          {resticSnapshots && resticSnapshots.length > 0 && (
            <form onSubmit={restoreRestic} className="space-y-3 text-xs">
              <label className="block">
                Snapshot Restic yang akan dipulihkan
                <select
                  className="kidea-input mt-1 block w-full min-w-0 px-2 py-2 text-base sm:text-xs"
                  disabled={Boolean(busy)}
                  value={selectedResticId}
                  required
                  onChange={(e) => setSelectedResticId(e.target.value)}
                >
                  <option value="">Pilih snapshot</option>
                  {resticSnapshots.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.shortId} · {new Date(s.time).toLocaleString('id-ID')}{s.hostname ? ` · ${s.hostname}` : ''}
                    </option>
                  ))}
                </select>
              </label>
              <button
                type="submit"
                className="kidea-btn-primary w-full sm:w-auto min-h-11 sm:min-h-0 px-3 py-2"
                disabled={Boolean(busy) || !selectedResticId}
              >
                {busy === 'restore' ? 'Memulihkan snapshot…' : 'Pulihkan snapshot Restic'}
              </button>
            </form>
          )}
        </>
      )}

      {error && (
        <p role="alert" className="text-xs break-words text-[var(--status-danger)]">{error}</p>
      )}

      {result && (
        <div role="status" className="rounded-lg border border-[var(--status-success)]/35 bg-[var(--status-success-bg)] p-2.5 space-y-1 text-xs text-[var(--status-success)]">
          <p className="break-words">
            {result.appliedSystemState
              ? `Pemulihan penuh selesai (${result.filesRestored} berkas).`
              : `${result.filesRestored} berkas dipulihkan ke ${result.restoredPath}.`}{' '}
            {result.manifestMatched ? 'Checksum dan jumlah berkas cocok.' : 'Arsip lama dipulihkan tanpa manifest.'}
          </p>
          {result.restoredFolders && result.restoredFolders.length > 0 && (
            <p>Folder: {result.restoredFolders.join(', ')}</p>
          )}
          {result.restoredApps && result.restoredApps.length > 0 && (
            <p>
              Aplikasi dipulihkan: {result.restoredApps.join(', ')}
              {result.startedApps && result.startedApps.length > 0 ? ` (aktif: ${result.startedApps.join(', ')})` : ''}
            </p>
          )}
          {result.smbUsersNeedReset && result.smbUsersNeedReset.length > 0 && (
            <p className="text-[var(--text-primary)]">
              Catatan SMB: atur ulang kata sandi Samba untuk akun berikut agar akses folder jaringan kembali aktif: {result.smbUsersNeedReset.join(', ')}.
            </p>
          )}
          {result.warnings && result.warnings.length > 0 && (
            <ul className="list-disc list-inside text-[var(--text-primary)]">
              {result.warnings.map((w, i) => <li key={i}>{w}</li>)}
            </ul>
          )}
        </div>
      )}
    </div>
  );

  if (setupMode) {
    return <div className="min-w-0 text-sm">{body}</div>;
  }

  return (
    <div className="kidea-panel p-4 text-sm min-w-0">
      <button
        type="button"
        className="flex w-full items-center gap-2 text-left font-medium"
        aria-expanded={open}
        disabled={Boolean(busy)}
        onClick={() => {
          if (!open) void refreshMedia();
          setPassphrase('');
          setOpen(!open);
        }}
      >
        <RotateCcw size={16} className="text-[var(--accent)]" />
        Pulihkan dari cadangan lama
        <ChevronDown size={16} className={`ml-auto ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && body}
    </div>
  );
}
