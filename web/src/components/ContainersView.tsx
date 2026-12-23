// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import {
  Play,
  Square,
  RotateCcw,
  RotateCw,
  Trash2,
  ExternalLink,
  FileCode2,
  ScrollText,
  Plus,
  RefreshCw,
} from 'lucide-react';
import { buildAppLaunchUrl } from '../api';
import type { AppItem, NavPage } from '../types';
import { AppBrandIcon } from './ui/AppBrandIcon';
import { AppUninstallDialog } from './ui/AppUninstallDialog';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';

interface ContainersViewProps {
  apps: AppItem[];
  dockerAvailable: boolean;
  compact: boolean;
  onAppAction: (id: string, action: string, deleteData?: boolean) => Promise<void>;
  onUpdateAppJob: (id: string) => Promise<void>;
  onRollbackAppJob?: (id: string) => Promise<void>;
  onUninstallAppJob: (id: string, deleteData: boolean) => Promise<void>;
  onInspectApp: (app: AppItem, tab: 'logs' | 'compose') => void;
  onNavigate: (page: NavPage) => void;
  busyAppId: string | null;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const ContainersView: React.FC<ContainersViewProps> = ({
  apps,
  dockerAvailable,
  compact,
  onAppAction,
  onUpdateAppJob,
  onRollbackAppJob,
  onUninstallAppJob,
  onInspectApp,
  onNavigate,
  busyAppId,
  onToast,
}) => {
  const [statusFilter, setStatusFilter] = useState<'all' | 'running' | 'stopped' | 'error'>('all');
  const [uninstallTarget, setUninstallTarget] = useState<AppItem | null>(null);
  const [rollbackTarget, setRollbackTarget] = useState<AppItem | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);

  const installed = useMemo(() => {
    const list = apps.filter((a) => a.installed);
    if (statusFilter === 'all') return list;
    return list.filter((a) => a.status === statusFilter);
  }, [apps, statusFilter]);

  const runningCount = apps.filter((a) => a.installed && a.status === 'running').length;
  const totalInstalled = apps.filter((a) => a.installed).length;

  const runBulkAction = async (rows: AppItem[], action: string, clear: () => void) => {
    setBulkBusy(true);
    try {
      for (const r of rows) {
        await onAppAction(r.id, action);
      }
      onToast('success', `Executed "${action}" on ${rows.length} container(s).`);
      clear();
    } finally {
      setBulkBusy(false);
    }
  };

  const columns = useMemo<ColumnDef<AppItem>[]>(
    () => [
      {
        id: 'name',
        header: 'Container / Service',
        accessor: (a) => a.name,
        render: (a) => (
          <div className="flex items-center gap-2.5">
            <AppBrandIcon appId={a.id} iconUrl={a.iconUrl} size="sm" />
            <div>
              <div className="font-medium text-[var(--text-primary)]">{a.name}</div>
              <div className="text-xs text-[var(--text-secondary)]">{a.category}</div>
            </div>
          </div>
        ),
      },
      {
        id: 'image',
        header: 'Image',
        accessor: (a) => a.image,
        render: (a) => (
          <div className="space-y-0.5">
            <span className="font-mono text-[11px] text-[var(--text-secondary)]">{a.installedImage || a.image}</span>
            {a.updateAvailable && (
              <div>
                <span className="inline-block px-1.5 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[10px] font-medium">
                  Update tersedia
                </span>
              </div>
            )}
          </div>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        accessor: (a) => a.status,
        render: (a) => (
          <span
            className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-medium ${
              a.status === 'running'
                ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                : a.status === 'error'
                ? 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
            }`}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full ${
                a.status === 'running'
                  ? 'bg-[var(--status-success)]'
                  : a.status === 'error'
                  ? 'bg-[var(--status-danger)]'
                  : 'bg-[var(--text-muted)]'
              }`}
            />
            {a.status}
          </span>
        ),
      },
      {
        id: 'port',
        header: 'Port',
        accessor: (a) => a.port,
        render: (a) => <span className="font-mono text-[var(--text-primary)]">:{a.port}</span>,
      },
      {
        id: 'ram',
        header: 'Est. RAM',
        accessor: (a) => a.ramEstimateMB,
        render: (a) => <span className="font-mono text-[var(--text-secondary)]">{a.ramEstimateMB} MB</span>,
      },
      {
        id: 'updated',
        header: 'Updated',
        defaultVisible: false,
        accessor: (a) => a.updatedAt,
        render: (a) => <span className="font-mono text-[11px] text-[var(--text-muted)]">{a.updatedAt}</span>,
      },
      {
        id: 'actions',
        header: 'Actions',
        sortable: false,
        align: 'right',
        accessor: (a) => a.id,
        render: (a) => {
          const busy = busyAppId === a.id || bulkBusy;
          return (
            <div className="flex items-center justify-end gap-1">
              <button
                disabled={!dockerAvailable || a.status !== 'running' || a.scheme === 'tcp'}
                onClick={() => window.open(buildAppLaunchUrl(a), '_blank', 'noopener,noreferrer')}
                className="p-1.5 rounded-lg hover:bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)] disabled:opacity-40"
                title={dockerAvailable ? `Buka ${buildAppLaunchUrl(a)}` : 'Docker tidak tersedia'}
              >
                <ExternalLink className="w-4 h-4" strokeWidth={1.5} />
              </button>
              <button
                disabled={busy}
                onClick={() => onUpdateAppJob(a.id)}
                className="p-1.5 rounded-lg hover:bg-[var(--accent-subtle)] text-[var(--text-muted)] hover:text-[var(--accent)]"
                title={a.updateAvailable && a.candidateImage ? `Perbarui ke ${a.candidateImage}` : 'Perbarui image'}
              >
                <RefreshCw className="w-4 h-4" strokeWidth={1.5} />
              </button>
              {a.rollbackAvailable && onRollbackAppJob && (
                <button
                  disabled={busy}
                  onClick={() => setRollbackTarget(a)}
                  className="p-1.5 rounded-lg hover:bg-[var(--status-warning-bg)] text-[var(--text-muted)] hover:text-[var(--status-warning)]"
                  title={`Rollback ke ${a.rollbackTargetImage || 'versi sebelumnya'}`}
                >
                  <RotateCcw className="w-4 h-4" strokeWidth={1.5} />
                </button>
              )}
              {a.status === 'running' ? (
                <button
                  disabled={busy}
                  onClick={() => onAppAction(a.id, 'stop')}
                  className="p-1.5 rounded-lg hover:bg-[var(--status-warning-bg)] text-[var(--text-muted)] hover:text-[var(--status-warning)]"
                  title="Stop"
                >
                  <Square className="w-4 h-4" strokeWidth={1.5} />
                </button>
              ) : (
                <button
                  disabled={busy}
                  onClick={() => onAppAction(a.id, 'start')}
                  className="p-1.5 rounded-lg hover:bg-[var(--status-success-bg)] text-[var(--status-success)]"
                  title="Start"
                >
                  <Play className="w-4 h-4" strokeWidth={1.5} />
                </button>
              )}
              <button
                disabled={busy}
                onClick={() => onAppAction(a.id, 'restart')}
                className="p-1.5 rounded-lg hover:bg-[var(--accent-subtle)] text-[var(--text-muted)] hover:text-[var(--accent)]"
                title="Restart"
              >
                <RotateCw className="w-4 h-4" strokeWidth={1.5} />
              </button>
              <button
                onClick={() => onInspectApp(a, 'logs')}
                className="p-1.5 rounded-lg hover:bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                title="Logs"
              >
                <ScrollText className="w-4 h-4" strokeWidth={1.5} />
              </button>
              <button
                onClick={() => onInspectApp(a, 'compose')}
                className="p-1.5 rounded-lg hover:bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                title="Edit Compose"
              >
                <FileCode2 className="w-4 h-4" strokeWidth={1.5} />
              </button>
              <button
                disabled={busy}
                onClick={() => setUninstallTarget(a)}
                className="p-1.5 rounded-lg hover:bg-[var(--status-danger-bg)] text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                title="Uninstall"
              >
                <Trash2 className="w-4 h-4" strokeWidth={1.5} />
              </button>
            </div>
          );
        },
      },
    ],
    [busyAppId, bulkBusy, onAppAction, onInspectApp]
  );

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Containers</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            {runningCount}/{totalInstalled} running ·{' '}
            {dockerAvailable ? 'Docker Compose Engine Active' : 'Docker tidak tersedia'}
          </p>
        </div>

        <button
          onClick={() => onNavigate('applications')}
          className="kidea-btn-primary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
        >
          <Plus className="w-4 h-4" strokeWidth={1.5} />
          Deploy from Catalog
        </button>
      </div>

      <DataTable
        data={installed}
        columns={columns}
        rowKey={(a) => a.id}
        selectable
        compact={compact}
        searchPlaceholder="Filter containers by name, image, or port"
        filters={
          <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
            {(['all', 'running', 'stopped', 'error'] as const).map((st) => (
              <button
                key={st}
                onClick={() => setStatusFilter(st)}
                className={`px-2.5 py-1 rounded-md capitalize font-medium ${
                  statusFilter === st
                    ? 'kidea-tab-active'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {st}
              </button>
            ))}
          </div>
        }
        bulkActions={(selected, clear) => (
          <>
            <button
              disabled={bulkBusy}
              onClick={() => runBulkAction(selected, 'start', clear)}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] font-medium"
            >
              Start Selected
            </button>
            <button
              disabled={bulkBusy}
              onClick={() => runBulkAction(selected, 'stop', clear)}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] font-medium"
            >
              Stop Selected
            </button>
            <button
              disabled={bulkBusy}
              onClick={() => runBulkAction(selected, 'restart', clear)}
              className="kidea-btn-secondary px-2.5 py-1 text-[11px] font-medium"
            >
              Restart Selected
            </button>
          </>
        )}
        renderExpandedRow={(a) => (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
            <div>
              <div className="text-xs text-[var(--text-muted)] mb-1">
                docker-compose.yml
              </div>
              <pre className="p-3 rounded-lg bg-[var(--bg-surface)] border border-[var(--border-default)] text-xs font-mono text-[var(--text-primary)] overflow-x-auto">
                {a.composeYaml}
              </pre>
            </div>
            <div>
              <div className="text-xs text-[var(--text-muted)] mb-1">
                Recent logs
              </div>
              <div className="p-3 rounded-lg bg-[var(--bg-surface)] border border-[var(--border-default)] text-xs font-mono text-[var(--text-secondary)] space-y-1 max-h-36 overflow-y-auto">
                {a.recentLogs.length > 0 ? (
                  a.recentLogs.map((l, i) => <div key={i}>{l}</div>)
                ) : (
                  <div>No log output recorded</div>
                )}
              </div>
            </div>
          </div>
        )}
        emptyTitle="No containers match filter"
        emptyDescription="Deploy an application from Operations > Applications or change the status filter."
      />

      <AppUninstallDialog
        app={uninstallTarget}
        busy={busyAppId === uninstallTarget?.id}
        onCancel={() => setUninstallTarget(null)}
        onConfirm={async (deleteData) => {
          if (uninstallTarget) {
            const target = uninstallTarget;
            setUninstallTarget(null);
            await onUninstallAppJob(target.id, deleteData);
          }
        }}
      />

      {rollbackTarget && onRollbackAppJob && (
        <ConfirmDialog
          open={Boolean(rollbackTarget)}
          title={`Pulihkan ${rollbackTarget.name} ke versi sebelumnya?`}
          description={`Image akan dikembalikan ke ${rollbackTarget.rollbackTargetImage || 'versi sebelumnya'} beserta data AppData yang dicadangkan sebelum pembaruan.`}
          confirmLabel="Pulihkan Sekarang"
          cancelLabel="Batal"
          onCancel={() => setRollbackTarget(null)}
          onConfirm={async () => {
            const target = rollbackTarget;
            setRollbackTarget(null);
            try {
              await onRollbackAppJob(target.id);
              onToast('info', `Memulai rollback ${target.name}...`);
            } catch (err) {
              onToast('error', err instanceof Error ? err.message : 'Gagal memulai rollback.');
            }
          }}
        />
      )}
    </div>
  );
};
