// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { AlertTriangle, Trash2, X } from 'lucide-react';
import type { AppItem } from '../../types';

interface AppUninstallDialogProps {
  app: AppItem | null;
  busy?: boolean;
  onCancel: () => void;
  onConfirm: (deleteData: boolean) => Promise<void> | void;
}

export const AppUninstallDialog: React.FC<AppUninstallDialogProps> = ({
  app,
  busy = false,
  onCancel,
  onConfirm,
}) => {
  // Always reset to false (safe-by-default) every time dialog opens for an app
  const [deleteData, setDeleteData] = useState(false);

  useEffect(() => {
    setDeleteData(false);
  }, [app?.id]);

  useEffect(() => {
    if (!app) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onCancel();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [app, busy, onCancel]);

  if (!app) return null;

  const dataPath = app.appDataPath || `/DATA/AppData/${app.id}`;

  return (
    <div
      className="fixed inset-0 z-50 bg-black/55 flex items-center justify-center p-4"
      onClick={() => !busy && onCancel()}
      role="dialog"
      aria-modal="true"
      aria-labelledby="uninstall-app-title"
    >
      <div
        className="kidea-popover rounded-2xl w-full max-w-md p-6 space-y-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <div className="w-9 h-9 rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger)] flex items-center justify-center shrink-0">
              <Trash2 className="w-4 h-4" strokeWidth={1.5} />
            </div>
            <div>
              <h3 id="uninstall-app-title" className="text-sm font-medium text-[var(--text-primary)]">
                Uninstall {app.name}
              </h3>
              <p className="text-xs text-[var(--text-secondary)] mt-1 leading-relaxed">
                Kontainer dan layanan untuk {app.name} akan dihentikan serta dihapus dari daftar aplikasi berjalan.
              </p>
            </div>
          </div>

          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="p-1.5 rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            aria-label="Tutup dialog"
          >
            <X className="w-4 h-4" strokeWidth={1.5} />
          </button>
        </div>

        <label
          className={`block rounded-xl border p-3.5 text-xs cursor-pointer transition-colors ${
            deleteData
              ? 'border-[var(--status-danger)]/50 bg-[var(--status-danger-bg)]'
              : 'border-[var(--border-default)] bg-[var(--bg-inset)] hover:border-[var(--border-default)]'
          }`}
        >
          <span className="flex items-start gap-2.5">
            <input
              type="checkbox"
              checked={deleteData}
              onChange={(e) => setDeleteData(e.target.checked)}
              className="mt-0.5 h-4 w-4 rounded border-[var(--border-default)] accent-[var(--status-danger)] shrink-0"
            />
            <span className="space-y-1 min-w-0">
              <span className="block font-medium text-[var(--text-primary)]">
                Hapus seluruh data aplikasi
              </span>
              <code className="block font-mono text-[11px] text-[var(--text-secondary)] break-all">
                {dataPath}
              </code>
              {deleteData ? (
                <span className="flex items-center gap-1.5 text-[11px] text-[var(--status-danger)] pt-0.5">
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0" strokeWidth={1.5} />
                  Semua berkas dan basis data di folder ini akan dihapus permanen.
                </span>
              ) : (
                <span className="block text-[11px] text-[var(--text-muted)]">
                  Biarkan tidak tercentang agar konfigurasi dan berkas tetap aman jika dipasang ulang nanti.
                </span>
              )}
            </span>
          </span>
        </label>

        <div className="flex justify-end gap-2 pt-3 border-t border-[var(--border-subtle)]">
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="kidea-btn-secondary px-3.5 min-h-[40px] md:min-h-0 md:h-8 text-xs"
          >
            Batal
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => onConfirm(deleteData)}
            className="px-3.5 min-h-[40px] md:min-h-0 md:h-8 rounded-lg text-xs font-medium bg-[var(--status-danger)] text-white hover:opacity-90 transition-opacity disabled:opacity-50"
          >
            {busy ? 'Menghapus…' : deleteData ? 'Uninstall & Hapus Data' : 'Uninstall (Simpan Data)'}
          </button>
        </div>
      </div>
    </div>
  );
};
