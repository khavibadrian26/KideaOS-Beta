// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import { Activity, AlertCircle, AlertTriangle, CheckCircle2 } from 'lucide-react';
import type { LogEntry } from '../types';
import { EmptyState } from './ui/StateViews';

interface ActivityViewProps {
  logs: LogEntry[];
}

export const ActivityView: React.FC<ActivityViewProps> = ({ logs }) => {
  const [sourceFilter, setSourceFilter] = useState<string>('ALL');
  const [levelFilter, setLevelFilter] = useState<string>('ALL');

  const sources = useMemo(
    () => ['ALL', ...Array.from(new Set(logs.map((l) => l.source)))],
    [logs]
  );

  const filtered = useMemo(
    () =>
      logs
        .filter((l) => (sourceFilter === 'ALL' ? true : l.source === sourceFilter))
        .filter((l) => (levelFilter === 'ALL' ? true : l.level === levelFilter))
        .slice()
        .reverse(),
    [logs, sourceFilter, levelFilter]
  );

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">System Activity</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Chronological feed of daemon, container, storage, and authentication events
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <select
            value={sourceFilter}
            onChange={(e) => setSourceFilter(e.target.value)}
            className="kidea-input px-3 py-1.5 text-xs"
            aria-label="Filter by source"
          >
            {sources.map((s) => (
              <option key={s} value={s}>
                Source: {s}
              </option>
            ))}
          </select>

          <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
            {['ALL', 'INFO', 'WARN', 'ERROR'].map((lvl) => (
              <button
                key={lvl}
                onClick={() => setLevelFilter(lvl)}
                className={`px-2.5 py-1 rounded-md font-medium ${
                  levelFilter === lvl
                    ? 'kidea-tab-active'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {lvl}
              </button>
            ))}
          </div>
        </div>
      </div>

      {filtered.length === 0 ? (
        <EmptyState
          icon={Activity}
          title="No matching activity"
          description="Adjust the source or severity filters to view events"
        />
      ) : (
        <div className="kidea-panel divide-y divide-[var(--border-subtle)] overflow-hidden">
          {filtered.map((item) => {
            const Icon =
              item.level === 'ERROR'
                ? AlertCircle
                : item.level === 'WARN'
                ? AlertTriangle
                : CheckCircle2;
            const iconColor =
              item.level === 'ERROR'
                ? 'text-[var(--status-danger)]'
                : item.level === 'WARN'
                ? 'text-[var(--status-warning)]'
                : 'text-[var(--status-success)]';

            return (
              <div
                key={item.id}
                className="px-4 py-3 flex items-center justify-between gap-4 text-xs hover:bg-[var(--bg-hover)]"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <Icon className={`w-4 h-4 shrink-0 ${iconColor}`} strokeWidth={1.5} />
                  <span className="font-mono text-xs text-[var(--text-muted)] shrink-0">
                    {item.source}
                  </span>
                  <span className="text-[var(--text-primary)] truncate">{item.message}</span>
                </div>
                <span className="font-mono text-xs tabular-nums text-[var(--text-muted)] shrink-0">
                  {item.timestamp}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
