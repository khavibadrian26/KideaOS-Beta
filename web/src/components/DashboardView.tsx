// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useId, useState } from 'react';
import {
  AlertCircle, AlertTriangle, ArrowDown, ArrowRight, ArrowUp, ArrowUpRight,
  CheckCircle2, ChevronRight, Clock3, Cpu, FolderOpen, Globe, HardDrive,
  MemoryStick, Network, Server, type LucideIcon,
} from 'lucide-react';
import { formatBytes, formatRateKBps, formatUptime } from '../api';
import type { DiagnosisReport, LogEntry, NavPage, ServerNode, SystemMetrics } from '../types';
import { isPreviewRuntime } from '../utils/runtimeMode';
import { NAV_GROUPS } from './Sidebar';
import { buildSmoothPath } from './ui/MetricChart';
import type { WindowId } from './ui/WindowManager';
import { DashboardApps, type DashboardAppsProps } from './DashboardApps';
import './DashboardView.css';

interface DashboardViewProps extends DashboardAppsProps {
  metrics: SystemMetrics;
  wallpaper: { src: string; position: string };
  nodes: ServerNode[];
  logs: LogEntry[];
  diagnosis: DiagnosisReport | null;
  online: boolean;
  lastTelemetryAt: number;
  onRetryConnection: () => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  onOpenHostDiagnostics: (hostId: string) => void;
}

type Navigate = DashboardViewProps['onNavigate'];

function Trend({ values }: { values: number[] }) {
  const id = useId();
  if (values.length < 2) return null;
  const low = Math.min(...values);
  const range = Math.max(4, Math.max(...values) - low);
  const path = buildSmoothPath(values.map((value, i) => ({
    x: i * 100 / (values.length - 1),
    y: 32 - (value - low) * 27 / range,
  })));
  return (
    <svg className="overview-trend" viewBox="0 0 100 40" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".26" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".015" />
        </linearGradient>
      </defs>
      <path d={path + ' L100 40 H0 Z'} fill={`url(#${id})`} />
      <path d={path} fill="none" stroke="currentColor" strokeWidth="2" vectorEffect="non-scaling-stroke" strokeLinecap="round" />
    </svg>
  );
}

function Resource({ icon: Icon, label, tone, value, caption, onClick, children }: {
  icon: LucideIcon;
  label: string;
  tone: string;
  value: React.ReactNode;
  caption: React.ReactNode;
  onClick: () => void;
  children?: React.ReactNode;
}) {
  return (
    <button type="button" className="overview-panel overview-resource" data-tone={tone} onClick={onClick}>
      <span className="overview-label">
        <span><Icon size={17} /></span>{label}<ArrowUpRight size={15} />
      </span>
      <span className="overview-reading"><strong>{value}</strong>{children}</span>
      <span className="overview-caption">{caption}</span>
    </button>
  );
}

function Resources({ metrics: m, onNavigate, online }: Pick<DashboardViewProps, 'metrics' | 'onNavigate' | 'online'>) {
  const disk = m.disks[0];
  const interfaces = m.netInterfaces?.filter(n => n.ipv4) ?? [];
  const network = interfaces[0];
  const history = m.history ?? [];
  const percent = (v: number) => <>{Math.round(v)}<small>%</small></>;
  return (
    <section aria-label="Sumber daya server" className="overview-resources">
      <Resource
        icon={Cpu} label="CPU" tone="blue" value={percent(m.cpuPercent)}
        caption={`${m.cpuCores} inti${m.cpuTempC != null ? ' · ' + Math.round(m.cpuTempC) + ' °C' : ''}`}
        onClick={() => onNavigate('monitoring')}
      >
        <Trend values={history.map(h => h.cpuPercent)} />
      </Resource>
      <Resource
        icon={MemoryStick} label="Memori" tone="violet" value={percent(m.memPercent)}
        caption={`${formatBytes(m.memUsedBytes)} dari ${formatBytes(m.memTotalBytes)}`}
        onClick={() => onNavigate('monitoring')}
      >
        <Trend values={history.map(h => h.memPercent)} />
      </Resource>
      <Resource
        icon={HardDrive} label="Penyimpanan" tone="teal" value={disk ? percent(disk.usedPercent) : '—'}
        caption={disk ? `${formatBytes(disk.usedBytes)} dari ${formatBytes(disk.totalBytes)}` : 'Volume belum terdeteksi'}
        onClick={() => onNavigate('storage')}
      >
        {disk && (
          <span className="overview-capacity" aria-hidden="true">
            <span style={{ width: Math.min(100, disk.usedPercent) + '%', backgroundColor: disk.usedPercent > 90 ? 'var(--status-danger)' : undefined }} />
          </span>
        )}
      </Resource>
      <Resource
        icon={Network} label="Jaringan" tone="amber"
        value={!online ? 'Offline' : m.netSupported
          ? <span className="overview-speed"><ArrowDown size={17} />{formatRateKBps(m.netRxKBps)}</span>
          : network ? <>{interfaces.length}<small> antarmuka</small></> : '—'}
        caption={!online ? 'Koneksi terputus' : m.netSupported
          ? <><ArrowUp size={13} />{formatRateKBps(m.netTxKBps)}</>
          : network ? network.name : 'IP belum terdeteksi'}
        onClick={() => onNavigate('network')}
      >
        {online && m.netSupported && <Trend values={history.map(h => h.netRxKBps)} />}
      </Resource>
    </section>
  );
}

type Notice = { id: string; hostId: string; text: string; detail: string; critical: boolean };

function getNotices({ diagnosis, nodes, apps, metrics }: DashboardViewProps): Notice[] {
  const notices: Notice[] = [];
  for (const f of diagnosis?.findings ?? []) {
    if (f.severity === 'info') continue;
    if (nodes.some(n => !n.isLocal && n.status === 'warning' && f.id === 'fleet-' + n.id)) continue;
    let text = f.title;
    if (f.id === 'stopped-services') {
      const stopped = apps.filter(a => a.installed && a.status !== 'running');
      if (stopped.length) text = `${stopped.length} kontainer tidak berjalan · ${stopped.map(a => a.name).join(', ')}`;
    } else if (f.id === 'ram-pressure') {
      text = 'Penggunaan memori tinggi';
    } else if (f.id.startsWith('disk-')) {
      text = 'Ruang penyimpanan menipis di ' + f.id.slice(5);
    }
    notices.push({
      id: f.id, hostId: 'node-local-hub', text, critical: f.severity === 'critical',
      detail: metrics.hostname + ' · ' + f.technicalRootCause,
    });
  }
  for (const node of nodes) {
    if (node.isLocal || node.status === 'online') continue;
    const message = node.status === 'pending' ? 'Menunggu agen' : node.status === 'offline' ? 'Server terputus' : 'Beban server tinggi';
    notices.push({
      id: 'node-' + node.id, hostId: node.id, text: `${node.name} · ${message}`,
      critical: node.status === 'offline', detail: `${node.ipAddress} · ${node.lastSeen}`,
    });
  }
  return notices.sort((a, b) => Number(b.critical) - Number(a.critical));
}

const pinned = ['files', 'terminal', 'containers', 'backups', 'monitoring', 'settings'];
const modules = [
  { id: 'files' as const, label: 'Files', icon: FolderOpen },
  ...NAV_GROUPS.flatMap(group => group.items).filter(item => item.id !== 'dashboard'),
];
const quickModules = modules.filter(item => pinned.includes(item.id))
  .sort((a, b) => pinned.indexOf(a.id) - pinned.indexOf(b.id));
const otherModules = modules.filter(item => !pinned.includes(item.id));

function QuickAccess({ onNavigate, onOpenWindow, onOpenHostDiagnostics, currentUser }: DashboardViewProps) {
  const [showAll, setShowAll] = useState(false);
  const visible = showAll ? [...quickModules, ...otherModules] : quickModules;
  return (
    <section className="overview-panel overview-shortcuts" data-expanded={showAll} aria-labelledby="quick-heading">
      <div className="overview-head">
        <h2 id="quick-heading">Akses cepat</h2>
        <button type="button" className="overview-link" aria-expanded={showAll} onClick={() => setShowAll(!showAll)}>
          {showAll ? 'Ringkas' : 'Semua modul'} <ChevronRight size={15} />
        </button>
      </div>
      <div className="overview-modules">
        {visible.map(({ id, label, icon: Icon }) => (
          <button key={id} type="button" data-module={id}
            disabled={currentUser?.role === 'viewer' && (id === 'files' || id === 'terminal')}
            onClick={event => {
              if (id === 'files' || id === 'settings') onOpenWindow(id, event.currentTarget);
              else if (id === 'diagnostics') onOpenHostDiagnostics('node-local-hub');
              else onNavigate(id);
            }}>
            <span><Icon className="w-[22px] h-[22px]" strokeWidth={1.8} /></span>
            {label}
          </button>
        ))}
      </div>
    </section>
  );
}

function RecentActivity({ logs, onNavigate }: { logs: LogEntry[]; onNavigate: Navigate }) {
  return (
    <section className="overview-panel" aria-labelledby="activity-heading">
      <div className="overview-head">
        <h2 id="activity-heading">Aktivitas terbaru</h2>
        <button type="button" className="overview-link" onClick={() => onNavigate('logs')}>Semua log <ArrowRight size={15} /></button>
      </div>
      {!logs.length && <p className="overview-empty">Belum ada aktivitas yang tercatat.</p>}
      <ul className="overview-events">
        {logs.slice(-5).reverse().map(log => {
          const Icon = log.level === 'ERROR' ? AlertCircle : log.level === 'WARN' ? AlertTriangle : CheckCircle2;
          return (
            <li key={log.id} data-level={log.level}>
              <Icon size={16} aria-label={log.level} />
              <span>{log.source}</span>
              <span title={log.message}>{log.message}</span>
              <time>{log.timestamp}</time>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

export function DashboardView(props: DashboardViewProps) {
  const { metrics: m, online, wallpaper, lastTelemetryAt, onOpenHostDiagnostics, onNavigate } = props;
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 5000);
    return () => window.clearInterval(id);
  }, []);
  const age = Math.max(0, Math.round((now - lastTelemetryAt) / 1000));
  const stale = !online || age >= 15;
  const status = !online ? 'Terputus' : stale ? 'Data lama' : 'Terhubung';
  const health = m.healthScore < 60 ? 'Kritis' : m.healthScore < 82 ? 'Perlu perhatian' : 'Optimal';
  const ip = m.netInterfaces?.find(n => n.ipv4)?.ipv4;
  const notices = getNotices(props);
  const preview = isPreviewRuntime(m);

  return (
    <div className="overview">
      <header className="overview-hero" style={{ backgroundImage: `url("${wallpaper.src}")`, backgroundPosition: wallpaper.position }}>
        <div className="overview-identity">
          <div className="overview-connection" data-stale={stale}>
            <span>{status}</span>
            <span>KIDEA OS v{m.version}{preview && <span className="lg:hidden"> · Pratinjau</span>}</span>
          </div>
          <h1>Ringkasan server</h1>
          <div className="overview-meta">
            <span><Server size={15} />{m.os === 'win32' ? 'Windows' : m.os} · {m.arch}</span>
            {ip && <span><Globe size={15} />{ip}</span>}
            <span><Clock3 size={15} />Uptime {formatUptime(m.uptimeSeconds)}</span>
          </div>
        </div>
        <button type="button" className="overview-health"
          aria-label={`Kesehatan sistem ${m.healthScore} dari 100, ${stale ? 'data lama' : health}. Buka diagnostik`}
          onClick={() => onOpenHostDiagnostics('node-local-hub')}>
          <span className="overview-gauge" data-health={stale ? 'stale' : health}>
            <svg viewBox="0 0 80 80" aria-hidden="true">
              <circle cx="40" cy="40" r="36" stroke="#ffffff35" />
              <circle cx="40" cy="40" r="36" stroke="currentColor" strokeLinecap="round" pathLength="100"
                strokeDasharray={`${m.healthScore} 100`} transform="rotate(-90 40 40)" />
            </svg>
            <strong>{m.healthScore}</strong><small>/ 100</small>
          </span>
          <span>Kesehatan sistem<strong>{stale ? 'Data lama' : health} <ChevronRight size={16} /></strong></span>
        </button>
      </header>

      {stale && (
        <div className="overview-alert" data-critical="true" role="alert">
          <AlertCircle size={18} />
          <span>Telemetri {online ? 'belum diperbarui' : 'terputus'}. Data terakhir diterima {age} detik lalu.</span>
          <button type="button" onClick={props.onRetryConnection}>Hubungkan ulang</button>
        </div>
      )}
      <Resources metrics={m} onNavigate={onNavigate} online={online} />
      {notices.length > 0 && (
        <section aria-label="Perlu tindakan" className="overview-alerts">
          {notices.map(item => (
            <button key={item.id} type="button" className="overview-alert" data-critical={item.critical}
              title={item.detail} onClick={() => onOpenHostDiagnostics(item.hostId)}>
              <AlertTriangle size={17} />
              <span><strong>{item.critical ? 'Kritis' : 'Perlu perhatian'}</strong> {item.text}</span>
              <span>Diagnostik <ArrowRight size={15} /></span>
            </button>
          ))}
        </section>
      )}
      <div className="overview-workspace">
        <DashboardApps {...props} />
        <QuickAccess {...props} />
      </div>
      <RecentActivity logs={props.logs} onNavigate={onNavigate} />
    </div>
  );
}
