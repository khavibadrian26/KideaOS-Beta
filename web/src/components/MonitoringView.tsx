// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import { formatBytes, formatUptime } from '../api';
import type { SystemMetrics } from '../types';
import { MetricChart } from './ui/MetricChart';

interface MonitoringViewProps {
  metrics: SystemMetrics;
}

export const MonitoringView: React.FC<MonitoringViewProps> = ({ metrics }) => {
  const timestamps = metrics.history.map((h) => h.time);
  const cpuSeries = metrics.history.map((h) => h.cpuPercent);
  const memSeries = metrics.history.map((h) => h.memPercent);
  const txSeries = metrics.history.map((h) => h.netTxKBps);
  const rxSeries = metrics.history.map((h) => h.netRxKBps);

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">
            System Monitoring
          </h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Live host observability via SSE stream · {metrics.hostname} ({metrics.os}/{metrics.arch})
          </p>
        </div>

        <div className="text-xs font-mono tabular-nums text-[var(--text-secondary)] bg-[var(--bg-surface)] border border-[var(--border-default)] px-3 py-1.5 rounded-lg">
          Uptime: {formatUptime(metrics.uptimeSeconds)} · Samples: {metrics.history.length}/25
        </div>
      </div>

      {/* Hardware Spec Summary Strip */}
      <div className="kidea-panel grid grid-cols-2 md:grid-cols-4 divide-y md:divide-y-0 md:divide-x divide-[var(--border-subtle)] text-xs">
        <div className="p-4">
          <div className="text-xs text-[var(--text-muted)]">Processor</div>
          <div className="font-medium text-[var(--text-primary)] truncate mt-1" title={metrics.cpuModel}>
            {metrics.cpuModel}
          </div>
          <div className="font-mono text-xs text-[var(--text-secondary)] mt-1">
            {metrics.cpuCores} threads
            {metrics.cpuTempC !== undefined ? ` · ${metrics.cpuTempC.toFixed(1)}°C` : ''}
          </div>
        </div>
        <div className="p-4">
          <div className="text-xs text-[var(--text-muted)]">Physical memory</div>
          <div className="font-mono font-medium tabular-nums text-[var(--text-primary)] mt-1">
            {formatBytes(metrics.memUsedBytes)} / {formatBytes(metrics.memTotalBytes)}
          </div>
          <div className="font-mono text-xs tabular-nums text-[var(--text-secondary)] mt-1">
            {formatBytes(metrics.memFreeBytes)} available ({metrics.memPercent.toFixed(1)}%)
          </div>
        </div>
        <div className="p-4">
          <div className="text-xs text-[var(--text-muted)]">Kernel & platform</div>
          <div className="font-mono text-[var(--text-primary)] truncate mt-1">
            {metrics.kernelVersion}
          </div>
          <div className="font-mono text-xs text-[var(--text-secondary)] mt-1">
            {metrics.product} v{metrics.version}
          </div>
        </div>
        <div className="p-4">
          <div className="text-xs text-[var(--text-muted)]">Health score</div>
          <div className="font-mono font-medium tabular-nums text-[var(--text-primary)] mt-1">
            {metrics.healthScore}/100 ({metrics.healthStatus})
          </div>
          <div className="font-mono text-xs text-[var(--text-secondary)] mt-1">
            Docker: {metrics.dockerAvailable ? 'Available' : 'Preview Mode'}
          </div>
        </div>
      </div>

      {/* Charts */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <MetricChart
          title="CPU Utilization"
          subtitle="Total host CPU busy percentage"
          unit="%"
          maxY={100}
          height={200}
          timestamps={timestamps}
          series={[{ id: 'cpu', label: 'CPU %', color: '#68b5ff', data: cpuSeries }]}
        />

        <MetricChart
          title="Memory Utilization"
          subtitle="Allocated physical memory percentage"
          unit="%"
          maxY={100}
          height={200}
          timestamps={timestamps}
          series={[{ id: 'mem', label: 'Memory %', color: '#4cc38a', data: memSeries }]}
        />
      </div>

      <MetricChart
        title="Network Throughput"
        subtitle="Aggregate non-loopback interface transfer rates"
        unit=" KB/s"
        height={200}
        timestamps={timestamps}
        unavailable={!metrics.netSupported}
        unavailableMessage="Counter TX/RX jaringan tidak tersedia pada host pratinjau ini"
        series={[
          { id: 'tx', label: 'Upload (TX)', color: '#68b5ff', data: txSeries },
          { id: 'rx', label: 'Download (RX)', color: '#4cc38a', data: rxSeries },
        ]}
      />
    </div>
  );
};
