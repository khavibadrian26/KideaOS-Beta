// SPDX-License-Identifier: Apache-2.0

import React, { useMemo } from 'react';
import { formatBytes } from '../api';
import type { AppItem, NavPage, NetInterface, SystemMetrics } from '../types';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { MetricChart } from './ui/MetricChart';
import { RemoteAccessPanel } from './ui/RemoteAccessPanel';

interface NetworkViewProps {
  metrics: SystemMetrics;
  apps: AppItem[];
  compact: boolean;
  onToast?: (level: 'success' | 'error' | 'info', text: string) => void;
  onNavigate?: (page: NavPage) => void;
  readOnly?: boolean;
}

export const NetworkView: React.FC<NetworkViewProps> = ({
  metrics,
  apps,
  compact,
  onToast,
  onNavigate,
  readOnly = false,
}) => {
  const timestamps = metrics.history.map((h) => h.time);
  const txSeries = metrics.history.map((h) => h.netTxKBps);
  const rxSeries = metrics.history.map((h) => h.netRxKBps);
  const activePorts = apps.filter((a) => a.installed && a.status === 'running');

  const columns = useMemo<ColumnDef<NetInterface>[]>(
    () => [
      {
        id: 'name',
        header: 'Interface',
        accessor: (i) => i.name,
        render: (i) => <span className="font-mono font-medium text-[var(--text-primary)]">{i.name}</span>,
      },
      {
        id: 'ipv4',
        header: 'IPv4 Address',
        accessor: (i) => i.ipv4,
        render: (i) => <span className="font-mono text-[var(--accent)]">{i.ipv4 || 'Unavailable'}</span>,
      },
      {
        id: 'mac',
        header: 'MAC Address',
        accessor: (i) => i.mac,
        render: (i) => <span className="font-mono text-[var(--text-secondary)]">{i.mac || '—'}</span>,
      },
      {
        id: 'status',
        header: 'Link Status',
        accessor: (i) => i.status,
        render: (i) => (
          <span
            className={`px-2 py-0.5 rounded text-[11px] font-medium ${
              i.status === 'up'
                ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
            }`}
          >
            {i.status}
          </span>
        ),
      },
      {
        id: 'traffic',
        header: 'Cumulative RX / TX',
        accessor: (i) => i.rxBytes + i.txBytes,
        render: (i) => (
          <span className="font-mono text-[var(--text-secondary)]">
            {i.rxBytes > 0 || i.txBytes > 0
              ? `${formatBytes(i.rxBytes)} / ${formatBytes(i.txBytes)}`
              : 'Unavailable'}
          </span>
        ),
      },
    ],
    []
  );

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div>
        <h1 className="text-xl font-medium text-[var(--text-primary)]">Jaringan & Akses Jarak Jauh</h1>
        <p className="text-xs text-[var(--text-secondary)]">
          Akses QR HP (PWA), Tailscale/Cloudflare Anti-CGNAT, reverse proxy aplikasi, dan antarmuka jaringan host
        </p>
      </div>

      <RemoteAccessPanel onToast={onToast} onNavigate={onNavigate} readOnly={readOnly} />

      <MetricChart
        title="Network Interface Throughput"
        unit=" KB/s"
        timestamps={timestamps}
        unavailable={!metrics.netSupported}
        unavailableMessage="Counter TX/RX tidak tersedia pada runtime pratinjau saat ini"
        series={[
          { id: 'tx', label: 'Upload (TX)', color: '#68b5ff', data: txSeries },
          { id: 'rx', label: 'Download (RX)', color: '#4cc38a', data: rxSeries },
        ]}
      />

      <DataTable
        data={metrics.netInterfaces ?? []}
        columns={columns}
        rowKey={(i) => i.name + i.ipv4}
        compact={compact}
        searchPlaceholder="Filter interfaces by name, IP, or MAC"
        emptyTitle="No network interfaces detected"
        emptyDescription="No active non-loopback network interfaces found on host"
      />

      {/* Active Listening Ports */}
      <div className="kidea-panel overflow-hidden">
        <div className="px-4 py-3 border-b border-[var(--border-subtle)] text-xs font-medium text-[var(--text-primary)]">
          Active Service Ports
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-[var(--border-default)] bg-[var(--bg-inset)] text-xs font-medium text-[var(--text-secondary)]">
                <th className="py-2 px-4">Service</th>
                <th className="py-2 px-4">Port</th>
                <th className="py-2 px-4">Protocol</th>
                <th className="py-2 px-4">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              <tr className="hover:bg-[var(--bg-hover)]">
                <td className="py-2 px-4 font-medium text-[var(--text-primary)]">KIDEA Control (Web/API)</td>
                <td className="py-2 px-4 font-mono text-[var(--accent)]">:8088</td>
                <td className="py-2 px-4 font-mono text-[var(--text-secondary)]">TCP/{window.location.protocol === 'https:' ? 'HTTPS' : 'HTTP'}</td>
                <td className="py-2 px-4">
                  <span className="px-2 py-0.5 rounded text-[11px] font-medium bg-[var(--status-success-bg)] text-[var(--status-success)]">
                    listening
                  </span>
                </td>
              </tr>
              {activePorts.map((a) => (
                <tr key={a.id} className="hover:bg-[var(--bg-hover)]">
                  <td className="py-2 px-4 font-medium text-[var(--text-primary)]">{a.name}</td>
                  <td className="py-2 px-4 font-mono text-[var(--accent)]">:{a.port}</td>
                  <td className="py-2 px-4 font-mono text-[var(--text-secondary)]">TCP</td>
                  <td className="py-2 px-4">
                    <span className="px-2 py-0.5 rounded text-[11px] font-medium bg-[var(--status-success-bg)] text-[var(--status-success)]">
                      running
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
