// SPDX-License-Identifier: Apache-2.0

import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { AlertTriangle, CheckCircle2, Download, Upload, X } from 'lucide-react';
import { api, formatBytes } from '../../api';
import type { FileItem, StorageVolume } from '../../types';

interface TransferContext {
  busy: boolean;
  start: (folder: string, files: File[]) => void;
  completed: { folder: string } | null;
}

interface Progress {
  folder: string;
  name: string;
  index: number;
  count: number;
  sent: number;
  size: number;
}

interface Outcome {
  name: string;
  hash?: string;
  error?: string;
}

const Transfers = createContext<TransferContext | null>(null);

// Antrean berada di tingkat aplikasi agar tetap berjalan ketika pengguna berpindah tampilan.
export function FileTransfers({ children }: { children: React.ReactNode }) {
  const active = useRef<AbortController | null>(null);
  const [progress, setProgress] = useState<Progress | null>(null);
  const [completed, setCompleted] = useState<TransferContext['completed']>(null);
  const [summary, setSummary] = useState<{ folder: string; results: Outcome[]; cancelled: boolean } | null>(null);

  useEffect(() => () => {
    active.current?.abort();
    active.current = null;
  }, []);

  const start = async (folder: string, files: File[]) => {
    if (!files.length || active.current) return;
    const controller = new AbortController();
    active.current = controller;
    setSummary(null);
    const results: Outcome[] = [];
    for (const [i, file] of files.entries()) {
      if (controller.signal.aborted) break;
      const name = file.name;
      const path = (folder === '/' ? '' : folder) + '/' + name;
      const current = { folder, name, index: i + 1, count: files.length, sent: 0, size: file.size };
      setProgress(current);
      try {
        const receipt = await api.uploadFile(path, file, controller.signal, sent => setProgress({ ...current, sent }));
        results.push({ name, hash: receipt.sha256 });
      } catch (err) {
        if (controller.signal.aborted) break;
        results.push({ name, error: err instanceof Error ? err.message : 'Gagal mengunggah.' });
      }
    }
    if (active.current !== controller) return;
    active.current = null;
    setProgress(null);
    setSummary({ folder, results, cancelled: controller.signal.aborted });
    setCompleted({ folder });
  };

  const success = summary?.results.filter(r => r.hash).length ?? 0;
  const failures = (summary?.results.length ?? 0) - success;
  const percent = progress?.size ? Math.floor(progress.sent * 100 / progress.size) : 100;

  return (
    <Transfers.Provider value={{ busy: !!progress, start, completed }}>
      {children}
      {(progress || summary) && (
        <section aria-label="Transfer berkas" className="fixed z-[65] bottom-20 sm:bottom-24 left-3 right-3 sm:left-auto sm:w-96 kidea-popover p-4 space-y-2 text-xs text-[var(--text-primary)]">
          <div className="flex items-center justify-between gap-3">
            <div className="min-w-0 space-y-1" role="status">
              {progress ? (
                <div className="font-medium">Mengunggah {progress.index} dari {progress.count}</div>
              ) : (
                <div className="flex gap-2 items-center font-medium">
                  {!failures && !summary?.cancelled && <CheckCircle2 className="w-4 h-4 text-[var(--status-success)]" />}
                  {summary?.cancelled ? 'Unggahan dihentikan. ' : ''}{success} berhasil{failures ? ', ' + failures + ' gagal' : ''}
                </div>
              )}
              <p className="truncate text-[var(--text-secondary)]">Tujuan · /nas{progress?.folder ?? summary?.folder}</p>
            </div>
            {progress ? (
              <button type="button" onClick={() => active.current?.abort()} className="kidea-btn-secondary px-3 min-h-11 sm:min-h-8">Batalkan</button>
            ) : (
              <button type="button" aria-label="Tutup hasil unggahan" className="grid place-items-center w-11 h-11 sm:w-8 sm:h-8" onClick={() => setSummary(null)}>
                <X className="w-4 h-4" />
              </button>
            )}
          </div>
          {progress && (
            <>
              <p className="truncate">{progress.name}</p>
              <progress className="block w-full h-2 accent-[var(--accent)]" aria-label="Progres unggahan" max={100} value={percent} />
              <div className="flex justify-between gap-2 text-[var(--text-secondary)] tabular-nums">
                <span>{formatBytes(progress.sent)} / {formatBytes(progress.size)}</span>
                <span>{percent === 100 ? 'Menunggu konfirmasi server…' : percent + '%'}</span>
              </div>
            </>
          )}
          {summary && summary.results.length > 0 && (
            <details open={failures > 0} className="max-h-[32vh] overflow-auto">
              <summary className="cursor-pointer py-1 text-[var(--accent)]">Rincian berkas dan SHA-256</summary>
              {summary.results.map((item, i) => (
                <div className="py-2 border-t border-[var(--border-subtle)] break-all" key={i}>
                  <div>{item.name}</div>
                  {item.error ? <p className="text-[var(--status-danger)]">{item.error}</p> :
                    <code className="select-all text-[var(--text-secondary)]">{item.hash}</code>}
                </div>
              ))}
            </details>
          )}
        </section>
      )}
    </Transfers.Provider>
  );
}

export function VolumeCapacityBanner({
  volume,
  detailed = false,
}: {
  volume: StorageVolume | null | undefined;
  detailed?: boolean;
}) {
  if (volume === undefined) return null;
  if (volume === null) {
    return (
      <div
        role="status"
        className="flex items-start gap-2 rounded-lg border border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] px-3 py-2 text-xs text-[var(--text-primary)]"
      >
        <AlertTriangle className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5" strokeWidth={1.5} />
        <span>
          Kapasitas folder tidak dapat diperiksa — unggahan ditunda hingga status volume terbaca.
        </span>
      </div>
    );
  }
  if (volume.readOnly) {
    return (
      <div
        role="status"
        className="flex items-start gap-2 rounded-lg border border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] px-3 py-2 text-xs text-[var(--text-primary)]"
      >
        <AlertTriangle className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5" strokeWidth={1.5} />
        <div className="min-w-0 space-y-0.5">
          <div>Volume hanya baca — unggahan dan pembuatan berkas dinonaktifkan.</div>
          {detailed && (
            <div className="text-[11px] text-[var(--text-secondary)] break-all">
              Mount: {volume.mountPoint || '—'} · FS: {volume.filesystem || '—'}
              {volume.device ? ` · ${volume.device}` : ''}
            </div>
          )}
        </div>
      </div>
    );
  }
  const lowSpace = volume.uploadBytes === 0;
  return (
    <div
      role="status"
      className={`rounded-lg border px-3 py-2 text-xs tabular-nums flex flex-wrap items-center justify-between gap-x-4 gap-y-1 ${
        lowSpace
          ? 'border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] text-[var(--text-primary)]'
          : 'border-[var(--border-subtle)] bg-[var(--bg-inset)] text-[var(--text-secondary)]'
      }`}
    >
      <span>
        Siap unggah: <strong className="font-medium text-[var(--text-primary)]">{formatBytes(volume.uploadBytes)}</strong>
        {' · '}Bebas {formatBytes(volume.freeBytes)} dari {formatBytes(volume.totalBytes)} (ruang pengaman{' '}
        {formatBytes(volume.reserveBytes)})
      </span>
      {detailed && (
        <span className="text-[11px] text-[var(--text-muted)] break-all">
          Mount: {volume.mountPoint || '—'} · FS: {volume.filesystem || '—'}
          {volume.device ? ` · ${volume.device}` : ''}
        </span>
      )}
    </div>
  );
}

export function UploadButton({
  folder,
  onRefresh,
  disabled,
  volume,
}: {
  folder: string;
  onRefresh: () => void;
  disabled?: boolean;
  volume?: StorageVolume | null;
}) {
  const input = useRef<HTMLInputElement>(null);
  const transfers = useContext(Transfers)!;
  const last = useRef(transfers.completed);
  useEffect(() => {
    if (last.current === transfers.completed) return;
    last.current = transfers.completed;
    if (transfers.completed?.folder === folder) onRefresh();
  }, [transfers.completed, folder, onRefresh]);
  const blockedReason =
    volume === null
      ? 'Kapasitas folder tujuan tidak dapat diperiksa. Muat ulang folder dan coba lagi.'
      : volume?.readOnly
        ? 'Volume tujuan hanya bisa dibaca.'
        : volume && volume.uploadBytes === 0
          ? 'Ruang untuk unggahan tidak cukup setelah menyisakan ruang pengaman.'
          : null;
  return (
    <>
      <input
        ref={input} type="file" hidden multiple aria-label="Pilih berkas untuk diunggah"
        onChange={event => {
          const files = Array.from(event.currentTarget.files ?? []);
          event.currentTarget.value = '';
          transfers.start(folder, files);
        }}
      />
      <button
        type="button" disabled={disabled || transfers.busy || Boolean(blockedReason)} onClick={() => input.current?.click()}
        title={blockedReason || 'Pilih satu atau beberapa berkas, maksimal 8 GiB per berkas'}
        className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 min-h-11 md:min-h-8 text-xs disabled:opacity-50"
      >
        <Upload className="w-4 h-4" strokeWidth={1.5} /> Unggah
      </button>
    </>
  );
}

export function DownloadButton({ item }: { item: FileItem }) {
  if (item.isDir) return null;
  return (
    <a
      href={api.transferUrl(item.path)} download={item.name}
      aria-label={'Unduh ' + item.name} title={'Unduh ' + item.name}
      className="w-11 h-11 md:w-8 md:h-8 grid place-items-center rounded-lg text-[var(--text-primary)] bg-[var(--bg-hover)] md:bg-transparent hover:text-[var(--accent)] hover:bg-[var(--bg-hover)]"
    >
      <Download className="w-4 h-4" strokeWidth={1.8} />
    </a>
  );
}
