// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { AlertTriangle, Lock, X } from 'lucide-react';

export type PowerActionType = 'reboot' | 'shutdown' | 'restart-service';

interface PowerActionDialogProps {
  action: PowerActionType | null;
  hostname?: string;
  busy?: boolean;
  errorMessage?: string | null;
  onCancel: () => void;
  onConfirm: (action: PowerActionType, password: string) => Promise<void> | void;
}

function getActionMeta(action: PowerActionType, hostname?: string) {
  const host = hostname || 'server';
  switch (action) {
    case 'shutdown':
      return {
        title: `Matikan ${host}?`,
        description:
          'Server akan mati. Anda harus menyalakannya secara manual. Seluruh aplikasi, folder berbagi, dan koneksi aktif akan berhenti.',
        finalLabel: 'Matikan Server',
        danger: true,
      };
    case 'reboot':
      return {
        title: `Reboot ${host}?`,
        description:
          'Server akan dimulai ulang. Seluruh aplikasi, folder berbagi, dan sesi aktif akan terputus sementara sampai server kembali menyala.',
        finalLabel: 'Reboot Server',
        danger: true,
      };
    case 'restart-service':
      return {
        title: 'Restart layanan daemon KIDEA?',
        description:
          'Koneksi panel web dan telemetri akan terputus beberapa detik sementara layanan KIDEA dimulai ulang.',
        finalLabel: 'Restart Layanan',
        danger: false,
      };
  }
}

export const PowerActionDialog: React.FC<PowerActionDialogProps> = ({
  action,
  hostname,
  busy = false,
  errorMessage = null,
  onCancel,
  onConfirm,
}) => {
  const [step, setStep] = useState<1 | 2>(1);
  const [password, setPassword] = useState('');

  useEffect(() => {
    setStep(1);
    setPassword('');
  }, [action]);

  useEffect(() => {
    if (!action) return;
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) {
        onCancel();
      }
    };
    window.addEventListener('keydown', handleEsc);
    return () => window.removeEventListener('keydown', handleEsc);
  }, [action, busy, onCancel]);

  if (!action) return null;

  const meta = getActionMeta(action, hostname);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!password || busy) return;
    void onConfirm(action, password);
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4"
      onClick={() => !busy && onCancel()}
      role="dialog"
      aria-modal="true"
      aria-labelledby="power-dialog-title"
    >
      <div
        className="kidea-popover rounded-2xl w-full max-w-md p-6 space-y-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <div
              className={`w-9 h-9 rounded-lg flex items-center justify-center shrink-0 ${
                meta.danger
                  ? 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                  : 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
              }`}
            >
              {step === 1 ? (
                <AlertTriangle className="w-4 h-4" strokeWidth={1.5} />
              ) : (
                <Lock className="w-4 h-4" strokeWidth={1.5} />
              )}
            </div>
            <div>
              <h3 id="power-dialog-title" className="text-sm font-medium text-[var(--text-primary)]">
                {meta.title}
              </h3>
              <p className="text-xs text-[var(--text-secondary)] mt-1 leading-relaxed">
                {step === 1
                  ? meta.description
                  : 'Masukkan kembali kata sandi akun administrator yang sedang login untuk mengeksekusi aksi ini.'}
              </p>
            </div>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="p-1 rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)] disabled:opacity-45"
            aria-label="Tutup dialog"
          >
            <X className="w-4 h-4" strokeWidth={1.5} />
          </button>
        </div>

        {step === 1 ? (
          <div className="flex justify-end gap-2 pt-3 border-t border-[var(--border-subtle)]">
            <button
              type="button"
              onClick={onCancel}
              className="kidea-btn-secondary px-3 py-1.5 text-xs"
            >
              Batal
            </button>
            <button
              type="button"
              onClick={() => setStep(2)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                meta.danger
                  ? 'bg-[var(--status-danger)] text-white hover:opacity-90'
                  : 'kidea-btn-primary'
              }`}
            >
              Lanjutkan
            </button>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-3 pt-2 border-t border-[var(--border-subtle)]">
            <div>
              <label
                htmlFor="power-admin-password"
                className="block text-xs font-medium text-[var(--text-secondary)] mb-1"
              >
                Kata sandi admin
              </label>
              <input
                id="power-admin-password"
                type="password"
                autoComplete="current-password"
                autoFocus
                disabled={busy}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Masukkan kata sandi Anda"
                className="kidea-input w-full px-3 py-2 text-xs"
              />
            </div>

            {errorMessage && (
              <div
                role="alert"
                className="px-3 py-2 rounded-lg text-xs bg-[var(--status-danger-bg)] text-[var(--status-danger)]"
              >
                {errorMessage}
              </div>
            )}

            <div className="flex items-center justify-between gap-2 pt-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => setStep(1)}
                className="kidea-btn-secondary px-3 py-1.5 text-xs"
              >
                Kembali
              </button>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={busy}
                  onClick={onCancel}
                  className="kidea-btn-secondary px-3 py-1.5 text-xs"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={!password || busy}
                  className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors disabled:opacity-50 ${
                    meta.danger
                      ? 'bg-[var(--status-danger)] text-white hover:opacity-90'
                      : 'kidea-btn-primary'
                  }`}
                >
                  {busy ? 'Memproses...' : meta.finalLabel}
                </button>
              </div>
            </div>
          </form>
        )}
      </div>
    </div>
  );
};
