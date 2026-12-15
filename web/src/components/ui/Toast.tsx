// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import { CheckCircle2, AlertTriangle, AlertCircle, Info, X } from 'lucide-react';

export interface ToastMessage {
  id: string;
  level: 'success' | 'warning' | 'error' | 'info';
  text: string;
}

interface ToastStackProps {
  toasts: ToastMessage[];
  onDismiss: (id: string) => void;
}

export const ToastStack: React.FC<ToastStackProps> = ({ toasts, onDismiss }) => {
  if (toasts.length === 0) return null;
  return (
    <div className="kidea-toast-stack fixed bottom-4 right-4 z-50 flex flex-col gap-2 max-w-sm w-full pointer-events-none px-4 sm:px-0">
      {toasts.map((t) => {
        const Icon =
          t.level === 'success'
            ? CheckCircle2
            : t.level === 'warning'
            ? AlertTriangle
            : t.level === 'error'
            ? AlertCircle
            : Info;
        const color =
          t.level === 'success'
            ? 'text-[var(--status-success)]'
            : t.level === 'warning'
            ? 'text-[var(--status-warning)]'
            : t.level === 'error'
            ? 'text-[var(--status-danger)]'
            : 'text-[var(--accent)]';

        return (
          <div
            key={t.id}
            role="status"
            className="pointer-events-auto kidea-popover px-3.5 py-2.5 flex items-start gap-2.5 text-xs"
          >
            <Icon className={`w-4 h-4 shrink-0 mt-0.5 ${color}`} strokeWidth={1.5} />
            <span className="flex-1 text-[var(--text-primary)] leading-relaxed">{t.text}</span>
            <button
              onClick={() => onDismiss(t.id)}
              className="text-[var(--text-muted)] hover:text-[var(--text-primary)] shrink-0"
              aria-label="Tutup notifikasi"
            >
              <X className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        );
      })}
    </div>
  );
};
