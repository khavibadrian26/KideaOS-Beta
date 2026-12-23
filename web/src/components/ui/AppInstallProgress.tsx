// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useRef } from 'react';
import { CheckCircle2, AlertCircle, Loader2 } from 'lucide-react';
import type { AppJobEvent } from '../../types';

interface AppInstallProgressProps {
  event: AppJobEvent | null;
  lines: string[];
  compact?: boolean;
}

const PHASE_LABELS: Record<string, string> = {
  queued: 'Menunggu antrean',
  preflight: 'Memeriksa konfigurasi & port',
  'prepare-dirs': 'Menyiapkan folder AppData',
  snapshot: 'Membuat cadangan rollback',
  'apply-candidate': 'Menerapkan digest kandidat',
  pull: 'Mengunduh image kontainer',
  up: 'Menyalakan kontainer',
  healthcheck: 'Memverifikasi kesehatan layanan',
  rollback: 'Memulihkan versi & data sebelumnya',
  down: 'Menghentikan kontainer',
  done: 'Selesai',
  error: 'Terjadi kesalahan',
};

export const AppInstallProgress: React.FC<AppInstallProgressProps> = ({
  event,
  lines,
  compact = false,
}) => {
  const logBoxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [lines.length]);

  if (!event) return null;

  const pct = Math.max(0, Math.min(100, event.percent ?? 0));
  const isError = event.status === 'error';
  const isDone = event.status === 'done';
  const phaseLabel = PHASE_LABELS[event.phase] || event.phase || 'Memproses';

  const barColor = isError
    ? 'bg-[var(--status-danger)]'
    : isDone
    ? 'bg-[var(--status-success)]'
    : 'bg-[var(--accent)]';

  return (
    <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 space-y-2.5 text-xs">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0 font-medium text-[var(--text-primary)]">
          {isDone ? (
            <CheckCircle2 className="w-4 h-4 text-[var(--status-success)] shrink-0" strokeWidth={1.5} />
          ) : isError ? (
            <AlertCircle className="w-4 h-4 text-[var(--status-danger)] shrink-0" strokeWidth={1.5} />
          ) : (
            <Loader2 className="w-4 h-4 text-[var(--accent)] shrink-0 animate-spin" strokeWidth={1.5} />
          )}
          <span className="truncate">{event.message || phaseLabel}</span>
        </div>

        <div className="flex items-center gap-2 shrink-0 font-mono tabular-nums text-[var(--text-secondary)]">
          {event.resolvedPort ? <span>:{event.resolvedPort}</span> : null}
          <span>{pct}%</span>
        </div>
      </div>

      <div className="w-full h-1.5 rounded-full bg-[var(--bg-elevated)] overflow-hidden">
        <div
          className={`h-full rounded-full transition-[width] duration-200 ${barColor}`}
          style={{ width: `${pct}%` }}
        />
      </div>

      {!compact && lines.length > 0 && (
        <div
          ref={logBoxRef}
          className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 font-mono text-[11px] text-[var(--text-secondary)] max-h-36 overflow-y-auto space-y-0.5"
        >
          {lines.slice(-40).map((line, idx) => (
            <div key={idx} className="break-all">
              {line}
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
