// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import { Download } from 'lucide-react';
import type { LogEntry } from '../types';
import { DataTable, type ColumnDef } from './ui/DataTable';

interface LogsViewProps {
  logs: LogEntry[];
  compact: boolean;
}

export const LogsView: React.FC<LogsViewProps> = ({ logs, compact }) => {
  const [levelFilter, setLevelFilter] = useState<'ALL' | 'INFO' | 'WARN' | 'ERROR'>('ALL');

  const filtered = useMemo(
    () =>
      logs
        .filter((l) => (levelFilter === 'ALL' ? true : l.level === levelFilter))
        .slice()
        .reverse(),
    [logs, levelFilter]
  );

  const exportLogs = () => {
    const blob = new Blob([JSON.stringify(filtered, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `kidea-logs-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const columns = useMemo<ColumnDef<LogEntry>[]>(
    () => [
      {
        id: 'timestamp',
        header: 'Time',
        accessor: (l) => l.timestamp,
        widthClass: 'w-28',
        render: (l) => <span className="font-mono text-[11px] text-[var(--text-secondary)]">{l.timestamp}</span>,
      },
      {
        id: 'level',
        header: 'Level',
        accessor: (l) => l.level,
        widthClass: 'w-24',
        render: (l) => (
          <span
            className={`px-1.5 py-0.5 rounded text-xs font-mono font-medium ${
              l.level === 'ERROR'
                ? 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                : l.level === 'WARN'
                ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                : 'bg-[var(--accent-subtle)] text-[var(--accent)]'
            }`}
          >
            {l.level}
          </span>
        ),
      },
      {
        id: 'source',
        header: 'Source',
        accessor: (l) => l.source,
        widthClass: 'w-36',
        render: (l) => <span className="font-mono text-[11px] text-[var(--text-primary)]">{l.source}</span>,
      },
      {
        id: 'message',
        header: 'Message',
        accessor: (l) => l.message,
        render: (l) => <span className="text-[var(--text-primary)]">{l.message}</span>,
      },
    ],
    []
  );

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">System Logs</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Searchable, sortable audit and operational log stream ({logs.length} buffered entries)
          </p>
        </div>

        <button
          onClick={exportLogs}
          className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
        >
          <Download className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          Export JSON
        </button>
      </div>

      <DataTable
        data={filtered}
        columns={columns}
        rowKey={(l) => l.id}
        compact={compact}
        defaultPageSize={25}
        searchPlaceholder="Search logs by source or message"
        filters={
          <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
            {(['ALL', 'INFO', 'WARN', 'ERROR'] as const).map((lvl) => (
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
        }
        renderExpandedRow={(l) => (
          <div className="text-xs font-mono space-y-1">
            <div className="text-[var(--text-secondary)]">ID: {l.id}</div>
            <div className="text-[var(--text-primary)]">{l.message}</div>
          </div>
        )}
      />
    </div>
  );
};
