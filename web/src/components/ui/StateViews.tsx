// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import { AlertCircle, RefreshCw, WifiOff } from 'lucide-react';

export const EmptyState: React.FC<{
  icon: React.ComponentType<{ className?: string; strokeWidth?: number | string }>;
  title: string;
  description: string;
  action?: React.ReactNode;
}> = ({ icon: Icon, title, description, action }) => (
  <div className="kidea-panel p-8 text-center space-y-3">
    <div className="w-9 h-9 rounded-lg bg-[var(--bg-elevated)] border border-[var(--border-default)] flex items-center justify-center mx-auto text-[var(--text-muted)]">
      <Icon className="w-4 h-4" strokeWidth={1.5} />
    </div>
    <div className="space-y-1">
      <h3 className="text-sm font-medium text-[var(--text-primary)]">{title}</h3>
      <p className="text-xs text-[var(--text-secondary)] max-w-md mx-auto">{description}</p>
    </div>
    {action && <div className="pt-1">{action}</div>}
  </div>
);

export const ErrorState: React.FC<{
  title?: string;
  message: string;
  onRetry?: () => void;
}> = ({ title = 'Connection Error', message, onRetry }) => (
  <div className="kidea-panel p-6 max-w-lg mx-auto border border-[var(--status-danger)]/40 space-y-3 text-center">
    <div className="w-9 h-9 rounded-lg bg-[var(--status-danger-bg)] text-[var(--status-danger)] flex items-center justify-center mx-auto">
      <AlertCircle className="w-4 h-4" strokeWidth={1.5} />
    </div>
    <div className="space-y-1">
      <h3 className="text-sm font-medium text-[var(--text-primary)]">{title}</h3>
      <p className="text-xs text-[var(--text-secondary)]">{message}</p>
    </div>
    {onRetry && (
      <button
        onClick={onRetry}
        className="kidea-btn-primary inline-flex items-center gap-2 px-4 py-1.5 text-xs"
      >
        <RefreshCw className="w-4 h-4" strokeWidth={1.5} />
        Retry Connection
      </button>
    )}
  </div>
);

export const OfflineBanner: React.FC<{ onRetry?: () => void }> = ({ onRetry }) => (
  <div className="mx-4 sm:mx-6 mt-3 px-4 py-2.5 rounded-xl bg-[var(--status-warning-bg)] border border-[var(--status-warning)]/35 flex items-center justify-between gap-3 text-xs text-[var(--text-primary)]">
    <div className="flex items-center gap-2">
      <WifiOff className="w-4 h-4 text-[var(--status-warning)] shrink-0" strokeWidth={1.5} />
      <span>Connection to KIDEA daemon interrupted — reconnecting automatically</span>
    </div>
    {onRetry && (
      <button
        onClick={onRetry}
        className="kidea-btn-secondary px-3 py-1 text-xs shrink-0"
      >
        Reconnect
      </button>
    )}
  </div>
);
