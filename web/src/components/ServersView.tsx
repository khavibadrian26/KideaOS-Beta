// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import {
  Check,
  Copy,
  Eye,
  EyeOff,
  Plus,
  Server,
  ShieldCheck,
  Stethoscope,
  Trash2,
} from 'lucide-react';
import { api } from '../api';
import type { ServerNode, UserAccount } from '../types';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';

interface ServersViewProps {
  nodes: ServerNode[];
  enrollCommand: string;
  compact: boolean;
  authEnabled: boolean;
  currentUser?: UserAccount;
  onRefresh: () => void;
  onOpenHostDiagnostics: (hostId: string) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

function nodePriority(status: ServerNode['status']): number {
  if (status === 'offline') return 0;
  if (status === 'warning') return 1;
  if (status === 'pending') return 2;
  return 3;
}

function statusBadgeMeta(status: ServerNode['status']): {
  label: string;
  badgeClass: string;
  dotClass: string;
} {
  if (status === 'online') {
    return {
      label: 'Terhubung',
      badgeClass: 'bg-[var(--status-success-bg)] text-[var(--status-success)]',
      dotClass: 'bg-[var(--status-success)]',
    };
  }
  if (status === 'warning') {
    return {
      label: 'Peringatan',
      badgeClass: 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]',
      dotClass: 'bg-[var(--status-warning)]',
    };
  }
  if (status === 'offline') {
    return {
      label: 'Terputus',
      badgeClass: 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]',
      dotClass: 'bg-[var(--status-danger)]',
    };
  }
  return {
    label: 'Menunggu Agen',
    badgeClass: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]',
    dotClass: 'bg-[var(--text-muted)]',
  };
}

function maskEnrollToken(cmd: string): string {
  return cmd.replace(/(--token\s+)([^\s]+)/i, '$1••••••••••••••••');
}

export const ServersView: React.FC<ServersViewProps> = ({
  nodes,
  enrollCommand,
  compact,
  authEnabled,
  currentUser,
  onRefresh,
  onOpenHostDiagnostics,
  onToast,
}) => {
  const [copied, setCopied] = useState(false);
  const [revealToken, setRevealToken] = useState(false);
  const [showAdd, setShowAdd] = useState(false);
  const [removeTarget, setRemoveTarget] = useState<ServerNode | null>(null);
  const [formErr, setFormErr] = useState<string | null>(null);
  const [form, setForm] = useState({
    name: '',
    clientOrg: '',
    role: 'Client Node',
    ipAddress: '',
    region: '',
  });

  const isAdmin = !authEnabled || currentUser?.role === 'admin';

  // Show problematic nodes (offline / warning / pending) first
  const sortedNodes = useMemo(
    () => [...nodes].sort((a, b) => nodePriority(a.status) - nodePriority(b.status)),
    [nodes]
  );

  const displayedEnrollCommand =
    revealToken && isAdmin ? enrollCommand : maskEnrollToken(enrollCommand);

  const handleCopy = () => {
    if (!isAdmin) return;
    navigator.clipboard?.writeText(enrollCommand);
    setCopied(true);
    onToast('info', 'Perintah pendaftaran agen disalin ke clipboard (jangan simpan ke log).');
    setTimeout(() => setCopied(false), 1800);
  };

  const handleAdd = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.name.trim() || !form.clientOrg.trim()) {
      setFormErr('Nama host dan organisasi wajib diisi.');
      return;
    }
    setFormErr(null);
    try {
      await api.addFleetNode({
        name: form.name.trim(),
        clientOrg: form.clientOrg.trim(),
        role: form.role,
        ipAddress: form.ipAddress.trim() || '10.24.0.10',
        region: form.region.trim() || 'Custom Network',
      });
      setForm({ name: '', clientOrg: '', role: 'Client Node', ipAddress: '', region: '' });
      setShowAdd(false);
      onToast('success', 'Node server terdaftar. Menunggu handshake Agen KIDEA.');
      onRefresh();
    } catch (err) {
      setFormErr(err instanceof Error ? err.message : 'Gagal mendaftarkan node.');
    }
  };

  const columns = useMemo<ColumnDef<ServerNode>[]>(
    () => [
      {
        id: 'name',
        header: 'Host',
        accessor: (n) => n.name,
        render: (n) => (
          <div className="flex items-center gap-2.5">
            <Server className="w-4 h-4 text-[var(--text-muted)] shrink-0" strokeWidth={1.5} />
            <div>
              <div className="font-medium text-[var(--text-primary)]">{n.name}</div>
              <div className="kidea-caption font-mono">
                {n.ipAddress} · {n.region}
              </div>
            </div>
          </div>
        ),
      },
      {
        id: 'org',
        header: 'Organisasi / Peran',
        accessor: (n) => n.clientOrg,
        render: (n) => (
          <div>
            <div className="text-[var(--text-primary)]">{n.clientOrg}</div>
            <div className="kidea-caption">{n.role}</div>
          </div>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        accessor: (n) => n.status,
        render: (n) => {
          const meta = statusBadgeMeta(n.status);
          return (
            <span
              className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-medium ${meta.badgeClass}`}
            >
              <span className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`} />
              {meta.label}
            </span>
          );
        },
      },
      {
        id: 'cpu',
        header: 'CPU',
        accessor: (n) => n.cpuPercent ?? -1,
        render: (n) =>
          n.status !== 'offline' && n.cpuPercent !== null && n.cpuPercent !== undefined ? (
            <span className="font-mono tabular-nums text-[var(--text-primary)]">
              {n.cpuPercent.toFixed(1)}%
            </span>
          ) : (
            <span className="text-[var(--text-muted)]">Tidak tersedia</span>
          ),
      },
      {
        id: 'mem',
        header: 'RAM',
        accessor: (n) => n.memPercent ?? -1,
        render: (n) =>
          n.status !== 'offline' && n.memPercent !== null && n.memPercent !== undefined ? (
            <span className="font-mono tabular-nums text-[var(--text-primary)]">
              {n.memPercent.toFixed(1)}%
            </span>
          ) : (
            <span className="text-[var(--text-muted)]">Tidak tersedia</span>
          ),
      },
      {
        id: 'seen',
        header: 'Terakhir Terlihat',
        accessor: (n) => n.lastSeen,
        render: (n) => (
          <span className="font-mono text-[11px] tabular-nums text-[var(--text-secondary)]">
            {n.lastSeen}
          </span>
        ),
      },
      {
        id: 'actions',
        header: 'Aksi',
        sortable: false,
        align: 'right',
        accessor: (n) => n.id,
        render: (n) => (
          <div className="inline-flex items-center justify-end gap-1.5">
            <button
              type="button"
              onClick={() => onOpenHostDiagnostics(n.id)}
              className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1 text-[11px]"
            >
              <Stethoscope className="w-3.5 h-3.5 text-[var(--accent)]" strokeWidth={1.5} />
              <span>Diagnostik</span>
            </button>
            {!n.isLocal && (
              <button
                type="button"
                onClick={() => setRemoveTarget(n)}
                className="p-1.5 rounded-lg hover:bg-[var(--status-danger-bg)] text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                title="Hapus node"
                aria-label={`Hapus node ${n.name}`}
              >
                <Trash2 className="w-4 h-4" strokeWidth={1.5} />
              </button>
            )}
          </div>
        ),
      },
    ],
    [onOpenHostDiagnostics]
  );

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Servers & Fleet</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Node bermasalah diprioritaskan paling atas untuk mempercepat triase multi-server
          </p>
        </div>

        <button
          type="button"
          onClick={() => setShowAdd((v) => !v)}
          className="kidea-btn-primary inline-flex items-center gap-2 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
        >
          <Plus className="w-4 h-4" strokeWidth={1.5} />
          Daftarkan Node
        </button>
      </div>

      {/* Agent Enrollment Bar (Token masked by default) */}
      <div className="kidea-panel p-4 space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-2">
            <ShieldCheck className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Perintah Pendaftaran Agen KIDEA
          </span>
          <span className="kidea-caption">
            Token disembunyikan secara default; jangan mencatat token ke log
          </span>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 bg-[var(--bg-inset)] border border-[var(--border-default)] rounded-lg px-3 py-2">
          <code className="text-xs font-mono text-[var(--accent)] overflow-x-auto whitespace-nowrap flex-1 min-w-0">
            {displayedEnrollCommand}
          </code>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              disabled={!isAdmin}
              onClick={() => setRevealToken((v) => !v)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs disabled:opacity-45"
            >
              {revealToken ? (
                <EyeOff className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              ) : (
                <Eye className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              )}
              <span>{revealToken ? 'Sembunyikan' : 'Tampilkan token'}</span>
            </button>
            <button
              type="button"
              disabled={!isAdmin}
              onClick={handleCopy}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs disabled:opacity-45"
            >
              {copied ? (
                <Check className="w-3.5 h-3.5 text-[var(--status-success)]" strokeWidth={1.5} />
              ) : (
                <Copy className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              )}
              {copied ? 'Disalin' : 'Salin'}
            </button>
          </div>
        </div>
      </div>

      {/* Register Form */}
      {showAdd && (
        <form onSubmit={handleAdd} className="kidea-panel p-4 space-y-3">
          {formErr && (
            <div className="px-3 py-2 rounded bg-[var(--status-danger-bg)] text-xs text-[var(--status-danger)]">
              {formErr}
            </div>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 items-end">
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Hostname *
              </label>
              <input
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="prod-worker-01"
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Organisasi / Grup *
              </label>
              <input
                value={form.clientOrg}
                onChange={(e) => setForm({ ...form, clientOrg: e.target.value })}
                placeholder="Cluster Produksi"
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Alamat IP / VPN
              </label>
              <input
                value={form.ipAddress}
                onChange={(e) => setForm({ ...form, ipAddress: e.target.value })}
                placeholder="10.24.0.15"
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Wilayah / DC
              </label>
              <input
                value={form.region}
                onChange={(e) => setForm({ ...form, region: e.target.value })}
                placeholder="Jakarta-DC1"
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <button type="submit" className="kidea-btn-primary py-1.5 px-3 text-xs font-medium">
              Simpan Node
            </button>
          </div>
        </form>
      )}

      {/* Mobile Cards (390px friendly: Hostname, Status, RAM, Last Seen — zero horizontal scroll) */}
      <div className="md:hidden space-y-3">
        {sortedNodes.map((n) => {
          const meta = statusBadgeMeta(n.status);
          return (
            <div key={n.id} className="kidea-panel p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-sm font-medium text-[var(--text-primary)] truncate">
                    {n.name}
                  </div>
                  <div className="kidea-caption font-mono truncate">{n.ipAddress}</div>
                </div>
                <span
                  className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-medium shrink-0 ${meta.badgeClass}`}
                >
                  <span className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`} />
                  {meta.label}
                </span>
              </div>

              <div className="grid grid-cols-2 gap-2 text-xs pt-2 border-t border-[var(--border-subtle)]">
                <div>
                  <div className="kidea-caption">RAM</div>
                  <div className="font-medium tabular-nums text-[var(--text-primary)]">
                    {n.status !== 'offline' && n.memPercent !== null && n.memPercent !== undefined
                      ? `${n.memPercent.toFixed(1)}%`
                      : 'Tidak tersedia'}
                  </div>
                </div>
                <div>
                  <div className="kidea-caption">Terakhir Terlihat</div>
                  <div className="font-medium tabular-nums text-[var(--text-primary)] truncate">
                    {n.lastSeen}
                  </div>
                </div>
              </div>

              <div className="flex items-center justify-between gap-2">
                <button
                  type="button"
                  onClick={() => onOpenHostDiagnostics(n.id)}
                  className="kidea-btn-primary flex-1 min-h-[44px] text-xs inline-flex items-center justify-center gap-1.5"
                >
                  <Stethoscope className="w-4 h-4" strokeWidth={1.5} />
                  <span>Diagnostik Host</span>
                </button>
                {!n.isLocal && (
                  <button
                    type="button"
                    onClick={() => setRemoveTarget(n)}
                    className="kidea-btn-secondary min-w-[44px] min-h-[44px] grid place-items-center text-[var(--status-danger)]"
                    aria-label={`Hapus node ${n.name}`}
                  >
                    <Trash2 className="w-4 h-4" strokeWidth={1.5} />
                  </button>
                )}
              </div>
            </div>
          );
        })}
      </div>

      {/* Desktop DataTable */}
      <div className="hidden md:block">
        <DataTable
          data={sortedNodes}
          columns={columns}
          rowKey={(n) => n.id}
          compact={compact}
          searchPlaceholder="Cari node berdasarkan nama host, IP, atau organisasi"
          renderExpandedRow={(n) => (
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
              <div>
                <div className="kidea-caption">Sistem Operasi</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">{n.os}</div>
              </div>
              <div>
                <div className="kidea-caption">Kontainer</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.containers ?? 'Tidak tersedia'}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Latensi</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.latencyMs !== null && n.latencyMs !== undefined
                    ? `${n.latencyMs} ms`
                    : 'Tidak tersedia'}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Status Agen</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.agentConnected ? 'Terhubung' : 'Menunggu Handshake'}
                </div>
              </div>
            </div>
          )}
        />
      </div>

      <ConfirmDialog
        open={Boolean(removeTarget)}
        title={`Hapus node "${removeTarget?.name ?? ''}"?`}
        description="Node akan dihapus dari inventaris KIDEA Hub."
        confirmLabel="Hapus Node"
        cancelLabel="Batal"
        onCancel={() => setRemoveTarget(null)}
        onConfirm={async () => {
          if (removeTarget) {
            await api.removeFleetNode(removeTarget.id);
            setRemoveTarget(null);
            onToast('info', 'Node dihapus dari daftar fleet.');
            onRefresh();
          }
        }}
      />
    </div>
  );
};
