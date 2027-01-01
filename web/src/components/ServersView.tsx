// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  Eye,
  EyeOff,
  KeyRound,
  Pencil,
  Plus,
  Radio,
  RefreshCw,
  RotateCcw,
  Server,
  ShieldCheck,
  SlidersHorizontal,
  Stethoscope,
  Trash2,
} from 'lucide-react';
import { api } from '../api';
import type { FleetEnrollCommands, FleetEvent, ServerNode, UserAccount } from '../types';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';

interface ServersViewProps {
  nodes: ServerNode[];
  enrollCommand: string;
  enrollCommands?: FleetEnrollCommands;
  events?: FleetEvent[];
  heartbeatIntervalSec?: number;
  offlineAfterSec?: number;
  compact: boolean;
  authEnabled: boolean;
  currentUser?: UserAccount;
  onRefresh: () => void;
  onOpenHostDiagnostics: (hostId: string) => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

type StatusFilter = 'all' | 'online' | 'warning' | 'offline' | 'pending';
type AgentOSTab = 'linux' | 'macos' | 'windows';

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
  return cmd
    .replace(/(--token\s+)([^\s]+)/gi, '$1••••••••••••••••')
    .replace(/(-Token\s+")([^"]+)(")/gi, '$1••••••••••••••••$3');
}

function formatUptime(sec?: number | null): string {
  if (sec === null || sec === undefined || sec <= 0) return 'Tidak tersedia';
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const mins = Math.floor((sec % 3600) / 60);
  if (days > 0) return `${days}h ${hours}j`;
  if (hours > 0) return `${hours}j ${mins}m`;
  return `${mins}m`;
}

function formatEventTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

function eventBadgeColor(type: string): string {
  if (type === 'offline' || type === 'removed' || type === 'revoked') {
    return 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]';
  }
  if (type === 'warning' || type === 'rotated') {
    return 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]';
  }
  if (type === 'recovered' || type === 'enrolled' || type === 'online') {
    return 'bg-[var(--status-success-bg)] text-[var(--status-success)]';
  }
  return 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]';
}

function MetricMeter({ value, offline }: { value?: number | null; offline: boolean }) {
  if (offline || value === null || value === undefined) {
    return <span className="text-[var(--text-muted)] text-xs">—</span>;
  }
  const clamped = Math.max(0, Math.min(100, value));
  const barColor =
    clamped >= 85
      ? 'bg-[var(--status-danger)]'
      : clamped >= 70
        ? 'bg-[var(--status-warning)]'
        : 'bg-[var(--status-success)]';
  return (
    <div className="min-w-[68px] space-y-1">
      <div className="font-mono text-xs tabular-nums text-[var(--text-primary)]">
        {clamped.toFixed(1)}%
      </div>
      <div className="h-1 w-full rounded-full bg-[var(--bg-elevated)] overflow-hidden">
        <div className={`h-full rounded-full ${barColor}`} style={{ width: `${clamped}%` }} />
      </div>
    </div>
  );
}

export const ServersView: React.FC<ServersViewProps> = ({
  nodes,
  enrollCommand,
  enrollCommands,
  events = [],
  heartbeatIntervalSec = 15,
  offlineAfterSec = 45,
  compact,
  authEnabled,
  currentUser,
  onRefresh,
  onOpenHostDiagnostics,
  onToast,
}) => {
  const [osTab, setOsTab] = useState<AgentOSTab>('linux');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [orgFilter, setOrgFilter] = useState<string>('all');
  const [copied, setCopied] = useState(false);
  const [revealToken, setRevealToken] = useState(false);
  const [showAdd, setShowAdd] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [showEvents, setShowEvents] = useState(false);
  const [editingNode, setEditingNode] = useState<ServerNode | null>(null);
  const [removeTarget, setRemoveTarget] = useState<ServerNode | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ServerNode | null>(null);
  const [confirmRotate, setConfirmRotate] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [savingSettings, setSavingSettings] = useState(false);
  const [pingingId, setPingingId] = useState<string | null>(null);
  const [hbInput, setHbInput] = useState(heartbeatIntervalSec);
  const [offInput, setOffInput] = useState(offlineAfterSec);
  const [formErr, setFormErr] = useState<string | null>(null);
  const [form, setForm] = useState({
    name: '',
    clientOrg: '',
    role: 'Client Node',
    ipAddress: '',
    region: '',
  });
  const [editForm, setEditForm] = useState({
    name: '',
    clientOrg: '',
    role: 'Client Node',
    ipAddress: '',
    region: '',
  });

  useEffect(() => {
    setHbInput(heartbeatIntervalSec);
    setOffInput(offlineAfterSec);
  }, [heartbeatIntervalSec, offlineAfterSec]);

  const isAdmin = !authEnabled || currentUser?.role === 'admin';

  const summary = useMemo(() => {
    const out = { total: nodes.length, online: 0, warning: 0, offline: 0, pending: 0 };
    for (const n of nodes) {
      if (n.status === 'online') out.online++;
      else if (n.status === 'warning') out.warning++;
      else if (n.status === 'offline') out.offline++;
      else out.pending++;
    }
    return out;
  }, [nodes]);

  const orgOptions = useMemo(() => {
    const set = new Set<string>();
    for (const n of nodes) {
      if (n.clientOrg) set.add(n.clientOrg);
    }
    return Array.from(set).sort();
  }, [nodes]);

  // Show problematic nodes (offline / warning / pending) first, respecting active filters
  const filteredNodes = useMemo(() => {
    return [...nodes]
      .filter((n) => (statusFilter === 'all' ? true : n.status === statusFilter))
      .filter((n) => (orgFilter === 'all' ? true : n.clientOrg === orgFilter))
      .sort((a, b) => nodePriority(a.status) - nodePriority(b.status));
  }, [nodes, statusFilter, orgFilter]);

  const activeEnrollCommand = useMemo(() => {
    if (enrollCommands) {
      return enrollCommands[osTab] || enrollCommand;
    }
    return enrollCommand;
  }, [enrollCommands, osTab, enrollCommand]);

  const displayedEnrollCommand =
    revealToken && isAdmin ? activeEnrollCommand : maskEnrollToken(activeEnrollCommand);

  const handleCopy = () => {
    if (!isAdmin || !activeEnrollCommand) return;
    navigator.clipboard?.writeText(activeEnrollCommand);
    setCopied(true);
    onToast('info', `Perintah agen ${osTab.toUpperCase()} disalin ke clipboard (jangan simpan ke log).`);
    setTimeout(() => setCopied(false), 1800);
  };

  const handleRotateToken = async () => {
    setRotating(true);
    try {
      await api.rotateFleetToken();
      setConfirmRotate(false);
      onToast('success', 'Token pendaftaran Hub dirotasi. Node yang sudah terhubung tetap aktif.');
      onRefresh();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal merotasi token Hub.');
    } finally {
      setRotating(false);
    }
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingSettings(true);
    try {
      const res = await api.updateFleetSettings({
        heartbeatIntervalSec: Number(hbInput),
        offlineAfterSec: Number(offInput),
      });
      onToast(
        'success',
        `Pengaturan Fleet disimpan: heartbeat ${res.heartbeatIntervalSec} dtk, offline ${res.offlineAfterSec} dtk.`
      );
      setShowSettings(false);
      onRefresh();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal menyimpan pengaturan heartbeat.');
    } finally {
      setSavingSettings(false);
    }
  };

  const handlePing = async (n: ServerNode) => {
    setPingingId(n.id);
    try {
      const res = await api.pingFleetNode(n.id);
      onToast(res.reachable ? 'success' : 'error', res.message);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : `Gagal ping node ${n.name}.`);
    } finally {
      setPingingId(null);
    }
  };

  const openEditNode = (n: ServerNode) => {
    setEditingNode(n);
    setEditForm({
      name: n.name,
      clientOrg: n.clientOrg,
      role: n.role,
      ipAddress: n.ipAddress,
      region: n.region,
    });
  };

  const handleSaveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingNode || !editForm.name.trim()) return;
    try {
      await api.updateFleetNode({
        id: editingNode.id,
        name: editForm.name.trim(),
        clientOrg: editForm.clientOrg.trim() || 'KIDEA Fleet',
        role: editForm.role.trim() || 'Client Node',
        ipAddress: editForm.ipAddress.trim(),
        region: editForm.region.trim() || 'LAN / Remote',
      });
      setEditingNode(null);
      onToast('success', 'Metadata node diperbarui.');
      onRefresh();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal memperbarui metadata node.');
    }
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
        header: 'Grup / Peran',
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
        render: (n) => <MetricMeter value={n.cpuPercent} offline={n.status === 'offline'} />,
      },
      {
        id: 'mem',
        header: 'RAM',
        accessor: (n) => n.memPercent ?? -1,
        render: (n) => <MetricMeter value={n.memPercent} offline={n.status === 'offline'} />,
      },
      {
        id: 'disk',
        header: 'Disk',
        accessor: (n) => n.diskPercent ?? -1,
        render: (n) => <MetricMeter value={n.diskPercent} offline={n.status === 'offline'} />,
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
          <div className="inline-flex items-center justify-end gap-1">
            <button
              type="button"
              disabled={pingingId === n.id}
              onClick={() => handlePing(n)}
              className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1 text-[11px] disabled:opacity-45"
              title="Uji konektivitas TCP ke node"
            >
              <Radio className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>{pingingId === n.id ? 'Ping...' : 'Ping'}</span>
            </button>
            <button
              type="button"
              onClick={() => onOpenHostDiagnostics(n.id)}
              className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-1 text-[11px]"
              title="Buka diagnostik host"
            >
              <Stethoscope className="w-3.5 h-3.5 text-[var(--accent)]" strokeWidth={1.5} />
              <span>Diagnostik</span>
            </button>
            {!n.isLocal && isAdmin && (
              <>
                <button
                  type="button"
                  onClick={() => openEditNode(n)}
                  className="p-1.5 rounded-lg hover:bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                  title="Edit metadata node"
                  aria-label={`Edit node ${n.name}`}
                >
                  <Pencil className="w-3.5 h-3.5" strokeWidth={1.5} />
                </button>
                {n.tokenHint && (
                  <button
                    type="button"
                    onClick={() => setRevokeTarget(n)}
                    className="p-1.5 rounded-lg hover:bg-[var(--status-warning-bg)] text-[var(--text-muted)] hover:text-[var(--status-warning)]"
                    title="Cabut token agen node ini"
                    aria-label={`Cabut token node ${n.name}`}
                  >
                    <KeyRound className="w-3.5 h-3.5" strokeWidth={1.5} />
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setRemoveTarget(n)}
                  className="p-1.5 rounded-lg hover:bg-[var(--status-danger-bg)] text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                  title="Hapus node"
                  aria-label={`Hapus node ${n.name}`}
                >
                  <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                </button>
              </>
            )}
          </div>
        ),
      },
    ],
    [isAdmin, onOpenHostDiagnostics, pingingId]
  );

  const summaryCards: Array<{
    key: StatusFilter;
    label: string;
    value: number;
    toneClass: string;
  }> = [
    { key: 'all', label: 'Total Node', value: summary.total, toneClass: 'text-[var(--text-primary)]' },
    { key: 'online', label: 'Terhubung', value: summary.online, toneClass: 'text-[var(--status-success)]' },
    { key: 'warning', label: 'Peringatan', value: summary.warning, toneClass: 'text-[var(--status-warning)]' },
    { key: 'offline', label: 'Terputus', value: summary.offline, toneClass: 'text-[var(--status-danger)]' },
    { key: 'pending', label: 'Menunggu Agen', value: summary.pending, toneClass: 'text-[var(--text-secondary)]' },
  ];

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-xl font-medium text-[var(--text-primary)]">Servers & Fleet</h1>
            <span className="px-2 py-0.5 rounded text-[11px] font-medium bg-[var(--status-success-bg)] text-[var(--status-success)]">
              Multi-Server Gratis · Tanpa Batas Node
            </span>
          </div>
          <p className="text-xs text-[var(--text-secondary)]">
            Heartbeat agen nyata ({heartbeatIntervalSec} dtk, offline otomatis {offlineAfterSec} dtk) untuk Linux, macOS, dan Windows.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {isAdmin && (
            <button
              type="button"
              onClick={() => setShowSettings((v) => !v)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              <SlidersHorizontal className="w-3.5 h-3.5" strokeWidth={1.5} />
              Interval
            </button>
          )}
          <button
            type="button"
            onClick={onRefresh}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
            Muat Ulang
          </button>
          {isAdmin && (
            <button
              type="button"
              onClick={() => setShowAdd((v) => !v)}
              className="kidea-btn-primary inline-flex items-center gap-2 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
            >
              <Plus className="w-4 h-4" strokeWidth={1.5} />
              Daftarkan Node
            </button>
          )}
        </div>
      </div>

      {/* Clickable Live Fleet Summary Filter Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
        {summaryCards.map((card, i) => {
          const active = statusFilter === card.key;
          return (
            <button
              key={card.key}
              type="button"
              onClick={() => setStatusFilter(card.key)}
              className={`kidea-panel px-3.5 py-2.5 text-left transition-colors ${
                i === 4 ? 'col-span-2 sm:col-span-1' : ''
              } ${
                active
                  ? 'ring-1 ring-[var(--accent)] border-[var(--accent)]'
                  : 'hover:bg-[var(--bg-elevated)]'
              }`}
            >
              <div className="kidea-caption">{card.label}</div>
              <div className={`text-lg font-semibold tabular-nums ${card.toneClass}`}>
                {card.value}
              </div>
            </button>
          );
        })}
      </div>

      {/* Heartbeat & Offline Timeout Settings */}
      {showSettings && isAdmin && (
        <form onSubmit={handleSaveSettings} className="kidea-panel p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div>
              <div className="text-xs font-medium text-[var(--text-primary)]">
                Pengaturan Protokol Heartbeat Fleet
              </div>
              <div className="kidea-caption">
                Agen aktif akan otomatis menyesuaikan intervalnya pada heartbeat berikutnya.
              </div>
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Interval Heartbeat (5–300 detik)
              </label>
              <input
                type="number"
                min={5}
                max={300}
                value={hbInput}
                onChange={(e) => setHbInput(Number(e.target.value))}
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                Batas Waktu Offline (minimal 2× interval)
              </label>
              <input
                type="number"
                min={10}
                max={1800}
                value={offInput}
                onChange={(e) => setOffInput(Number(e.target.value))}
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div className="flex items-center gap-2">
              <button
                type="submit"
                disabled={savingSettings}
                className="kidea-btn-primary py-1.5 px-3 text-xs font-medium disabled:opacity-45"
              >
                {savingSettings ? 'Menyimpan...' : 'Simpan Pengaturan'}
              </button>
              <button
                type="button"
                onClick={() => setShowSettings(false)}
                className="kidea-btn-secondary py-1.5 px-3 text-xs"
              >
                Batal
              </button>
            </div>
          </div>
        </form>
      )}

      {/* Cross-OS Agent Enrollment Bar (Linux · macOS · Windows) */}
      <div className="kidea-panel p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="font-medium text-[var(--text-primary)] inline-flex items-center gap-2">
            <ShieldCheck className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Perintah Pendaftaran Agen KIDEA
          </span>
          <div className="inline-flex rounded-lg border border-[var(--border-default)] bg-[var(--bg-inset)] p-0.5">
            {(
              [
                { id: 'linux', label: 'Linux / KideaOS' },
                { id: 'macos', label: 'macOS' },
                { id: 'windows', label: 'Windows (PowerShell)' },
              ] as const
            ).map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => setOsTab(tab.id)}
                className={`px-2.5 py-1 rounded-md text-[11px] font-medium transition-colors ${
                  osTab === tab.id
                    ? 'bg-[var(--accent)] text-white'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {tab.label}
              </button>
            ))}
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 bg-[var(--bg-inset)] border border-[var(--border-default)] rounded-lg px-3 py-2">
          <code className="text-xs font-mono text-[var(--accent)] overflow-x-auto whitespace-nowrap flex-1 min-w-0">
            {displayedEnrollCommand || 'Hanya admin yang dapat melihat token pendaftaran Hub.'}
          </code>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              disabled={!isAdmin || !activeEnrollCommand}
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
              disabled={!isAdmin || !activeEnrollCommand}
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
            <button
              type="button"
              disabled={!isAdmin || rotating}
              onClick={() => setConfirmRotate(true)}
              className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs disabled:opacity-45"
              title="Rotasi token pendaftaran Hub (node yang sudah terdaftar tetap aktif)"
            >
              <RotateCcw className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>Rotasi Token</span>
            </button>
          </div>
        </div>
        <div className="kidea-caption">
          {osTab === 'linux' &&
            'Memasang unit systemd kidea-fleet-agent.service (memakai kidead --fleet-agent bila ada, atau agen standalone Linux).'}
          {osTab === 'macos' &&
            'Memasang LaunchDaemon com.kidea.fleet-agent untuk macOS Apple Silicon (ARM64) dan Intel.'}
          {osTab === 'windows' &&
            'Jalankan di PowerShell sebagai Administrator; memasang Scheduled Task KideaFleetAgent (Windows 10/11 & Server).'}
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

      {/* Edit Node Form */}
      {editingNode && (
        <form onSubmit={handleSaveEdit} className="kidea-panel p-4 space-y-3 border-[var(--accent)]">
          <div className="flex items-center justify-between">
            <div className="text-xs font-medium text-[var(--text-primary)]">
              Edit Metadata Node: <span className="font-mono">{editingNode.name}</span>
            </div>
            <button
              type="button"
              onClick={() => setEditingNode(null)}
              className="text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              Tutup
            </button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3 items-end">
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Hostname</label>
              <input
                value={editForm.name}
                onChange={(e) => setEditForm({ ...editForm, name: e.target.value })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Grup</label>
              <input
                value={editForm.clientOrg}
                onChange={(e) => setEditForm({ ...editForm, clientOrg: e.target.value })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Peran</label>
              <input
                value={editForm.role}
                onChange={(e) => setEditForm({ ...editForm, role: e.target.value })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">IP</label>
              <input
                value={editForm.ipAddress}
                onChange={(e) => setEditForm({ ...editForm, ipAddress: e.target.value })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Wilayah</label>
              <input
                value={editForm.region}
                onChange={(e) => setEditForm({ ...editForm, region: e.target.value })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <button type="submit" className="kidea-btn-primary py-1.5 px-3 text-xs font-medium">
              Simpan Perubahan
            </button>
          </div>
        </form>
      )}

      {/* Group Filter Bar (only when multiple orgs exist or filter active) */}
      {(orgOptions.length > 1 || statusFilter !== 'all') && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="kidea-caption">Grup:</span>
            <button
              type="button"
              onClick={() => setOrgFilter('all')}
              className={`px-2.5 py-1 rounded-md border text-[11px] ${
                orgFilter === 'all'
                  ? 'border-[var(--accent)] text-[var(--accent)] bg-[var(--bg-elevated)]'
                  : 'border-[var(--border-default)] text-[var(--text-secondary)]'
              }`}
            >
              Semua ({nodes.length})
            </button>
            {orgOptions.map((org) => (
              <button
                key={org}
                type="button"
                onClick={() => setOrgFilter(org)}
                className={`px-2.5 py-1 rounded-md border text-[11px] ${
                  orgFilter === org
                    ? 'border-[var(--accent)] text-[var(--accent)] bg-[var(--bg-elevated)]'
                    : 'border-[var(--border-default)] text-[var(--text-secondary)]'
                }`}
              >
                {org}
              </button>
            ))}
          </div>
          {statusFilter !== 'all' && (
            <button
              type="button"
              onClick={() => setStatusFilter('all')}
              className="text-[11px] text-[var(--accent)] hover:underline"
            >
              Reset filter status
            </button>
          )}
        </div>
      )}

      {/* Mobile Cards (390px friendly, zero horizontal scroll) */}
      <div className="md:hidden space-y-3">
        {filteredNodes.map((n) => {
          const meta = statusBadgeMeta(n.status);
          return (
            <div key={n.id} className="kidea-panel p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-sm font-medium text-[var(--text-primary)] truncate">
                    {n.name}
                  </div>
                  <div className="kidea-caption font-mono truncate">
                    {n.ipAddress} · {n.region}
                  </div>
                </div>
                <span
                  className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-medium shrink-0 ${meta.badgeClass}`}
                >
                  <span className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`} />
                  {meta.label}
                </span>
              </div>

              <div className="grid grid-cols-3 gap-2 text-xs pt-2 border-t border-[var(--border-subtle)]">
                <div>
                  <div className="kidea-caption">CPU</div>
                  <MetricMeter value={n.cpuPercent} offline={n.status === 'offline'} />
                </div>
                <div>
                  <div className="kidea-caption">RAM</div>
                  <MetricMeter value={n.memPercent} offline={n.status === 'offline'} />
                </div>
                <div>
                  <div className="kidea-caption">Disk</div>
                  <MetricMeter value={n.diskPercent} offline={n.status === 'offline'} />
                </div>
              </div>

              <div className="flex items-center justify-between text-[11px] text-[var(--text-secondary)]">
                <span className="truncate">{n.clientOrg}</span>
                <span className="font-mono tabular-nums shrink-0">{n.lastSeen}</span>
              </div>

              <div className="flex items-center justify-between gap-2">
                <button
                  type="button"
                  disabled={pingingId === n.id}
                  onClick={() => handlePing(n)}
                  className="kidea-btn-secondary min-h-[44px] px-3 text-xs inline-flex items-center justify-center gap-1.5"
                >
                  <Radio className="w-4 h-4" strokeWidth={1.5} />
                  <span>{pingingId === n.id ? '...' : 'Ping'}</span>
                </button>
                <button
                  type="button"
                  onClick={() => onOpenHostDiagnostics(n.id)}
                  className="kidea-btn-primary flex-1 min-h-[44px] text-xs inline-flex items-center justify-center gap-1.5"
                >
                  <Stethoscope className="w-4 h-4" strokeWidth={1.5} />
                  <span>Diagnostik</span>
                </button>
                {!n.isLocal && isAdmin && (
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
          data={filteredNodes}
          columns={columns}
          rowKey={(n) => n.id}
          compact={compact}
          searchPlaceholder="Cari node berdasarkan nama host, IP, atau organisasi"
          renderExpandedRow={(n) => (
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3 text-xs">
              <div>
                <div className="kidea-caption">Sistem Operasi</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.os}
                  {n.arch ? ` (${n.arch})` : ''}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Versi Agen</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.agentVersion || (n.isLocal ? 'Hub Lokal' : 'Belum terhubung')}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Kontainer</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.containers ?? 'Tidak tersedia'}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Latensi / Skor</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.latencyMs !== null && n.latencyMs !== undefined ? `${n.latencyMs} ms` : '—'}
                  {n.healthScore !== null && n.healthScore !== undefined
                    ? ` · ${n.healthScore}/100`
                    : ''}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Uptime</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {formatUptime(n.uptimeSec)}
                </div>
              </div>
              <div>
                <div className="kidea-caption">Status Agen</div>
                <div className="font-mono text-[var(--text-primary)] mt-1">
                  {n.agentConnected
                    ? `Terhubung${n.tokenHint ? ` (${n.tokenHint})` : ''}`
                    : n.status === 'offline'
                      ? 'Terputus (Offline)'
                      : 'Menunggu Handshake'}
                </div>
              </div>
            </div>
          )}
        />
      </div>

      {/* Collapsible Fleet Activity Timeline */}
      <div className="kidea-panel">
        <button
          type="button"
          onClick={() => setShowEvents((v) => !v)}
          className="w-full px-4 py-3 flex items-center justify-between text-xs font-medium text-[var(--text-primary)]"
        >
          <span className="inline-flex items-center gap-2">
            <Activity className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            Riwayat Aktivitas Fleet ({events.length})
          </span>
          {showEvents ? (
            <ChevronUp className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          ) : (
            <ChevronDown className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          )}
        </button>
        {showEvents && (
          <div className="px-4 pb-4 border-t border-[var(--border-subtle)] pt-3">
            {events.length === 0 ? (
              <div className="kidea-caption">
                Belum ada peristiwa transisi node. Peristiwa pendaftaran, offline, dan pemulihan akan muncul di sini.
              </div>
            ) : (
              <div className="space-y-2 max-h-60 overflow-y-auto">
                {events.slice(0, 20).map((ev) => (
                  <div
                    key={ev.id}
                    className="flex flex-wrap items-center justify-between gap-2 text-xs py-1 border-b border-[var(--border-subtle)] last:border-b-0"
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <span
                        className={`px-1.5 py-0.5 rounded text-[10px] font-mono uppercase shrink-0 ${eventBadgeColor(ev.type)}`}
                      >
                        {ev.type}
                      </span>
                      <span className="text-[var(--text-primary)] truncate">{ev.message}</span>
                    </div>
                    <span className="font-mono text-[11px] tabular-nums text-[var(--text-muted)] shrink-0">
                      {formatEventTime(ev.timestamp)}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      <ConfirmDialog
        open={Boolean(removeTarget)}
        title={`Hapus node "${removeTarget?.name ?? ''}"?`}
        description="Node akan dihapus dari inventaris KIDEA Hub dan token agennya langsung dicabut."
        confirmLabel="Hapus Node"
        cancelLabel="Batal"
        onCancel={() => setRemoveTarget(null)}
        onConfirm={async () => {
          if (removeTarget) {
            await api.removeFleetNode(removeTarget.id);
            setRemoveTarget(null);
            onToast('info', 'Node dihapus dan token agennya dicabut.');
            onRefresh();
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(revokeTarget)}
        title={`Cabut token agen "${revokeTarget?.name ?? ''}"?`}
        description="Agen pada node ini tidak lagi diizinkan mengirim heartbeat hingga didaftarkan ulang menggunakan token Hub. Data node tetap tersimpan."
        confirmLabel="Cabut Token"
        cancelLabel="Batal"
        onCancel={() => setRevokeTarget(null)}
        onConfirm={async () => {
          if (revokeTarget) {
            await api.revokeFleetNodeToken(revokeTarget.id);
            setRevokeTarget(null);
            onToast('info', 'Token agen node dicabut. Status node kembali Menunggu Agen.');
            onRefresh();
          }
        }}
      />

      <ConfirmDialog
        open={confirmRotate}
        title="Rotasi token pendaftaran Hub?"
        description="Perintah pendaftaran lama tidak dapat dipakai lagi untuk node baru. Node yang sudah terdaftar tetap terhubung menggunakan token per-node masing-masing."
        confirmLabel={rotating ? 'Merotasi...' : 'Rotasi Token'}
        cancelLabel="Batal"
        onCancel={() => setConfirmRotate(false)}
        onConfirm={handleRotateToken}
      />
    </div>
  );
};
