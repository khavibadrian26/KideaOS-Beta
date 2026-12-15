// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import { Activity } from 'lucide-react';

export interface ChartSeries {
  id: string;
  label: string;
  color: string;
  data: number[];
}

interface MetricChartProps {
  title: string;
  subtitle?: string;
  unit: string;
  timestamps: string[];
  series: ChartSeries[];
  maxY?: number;
  height?: number;
  timeRangeLabel?: string;
  unavailable?: boolean;
  unavailableMessage?: string;
  loading?: boolean;
}

export function buildSmoothPath(points: { x: number; y: number }[]): string {
  if (points.length === 0) return '';
  if (points.length === 1) return `M${points[0].x.toFixed(1)} ${points[0].y.toFixed(1)}`;
  let d = `M${points[0].x.toFixed(1)} ${points[0].y.toFixed(1)}`;
  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i];
    const p1 = points[i + 1];
    const cx = ((p0.x + p1.x) / 2).toFixed(1);
    d += ` C${cx} ${p0.y.toFixed(1)}, ${cx} ${p1.y.toFixed(1)}, ${p1.x.toFixed(1)} ${p1.y.toFixed(1)}`;
  }
  return d;
}

export const MetricChart: React.FC<MetricChartProps> = ({
  title,
  subtitle,
  unit,
  timestamps,
  series,
  maxY,
  height = 200,
  timeRangeLabel = 'Live · 2s interval',
  unavailable = false,
  unavailableMessage = 'Telemetry source unavailable on current host',
  loading = false,
}) => {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const count = Math.max(
    timestamps.length,
    ...series.map((s) => s.data.length),
    0
  );

  const computedMax = useMemo(() => {
    if (maxY !== undefined) return maxY;
    const all = series.flatMap((s) => s.data);
    const highest = Math.max(10, ...all);
    return Math.ceil(highest * 1.15);
  }, [series, maxY]);

  const svgW = 640;
  const padL = 44;
  const padR = 12;
  const padT = 12;
  const padB = 24;
  const plotW = svgW - padL - padR;
  const plotH = height - padT - padB;

  const yTicks = [0, 0.25, 0.5, 0.75, 1];

  const getX = (idx: number) => {
    if (count <= 1) return padL + plotW;
    return padL + (idx / (count - 1)) * plotW;
  };

  const getY = (val: number) => {
    const clamped = Math.min(computedMax, Math.max(0, val));
    return padT + plotH - (clamped / computedMax) * plotH;
  };

  const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    if (count < 2) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * svgW;
    const norm = Math.max(0, Math.min(1, (relX - padL) / plotW));
    setHoverIdx(Math.round(norm * (count - 1)));
  };

  return (
    <div className="kidea-panel p-5 space-y-4">
      {/* Header + Legend */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-baseline gap-3">
            <h3 className="text-sm font-medium text-[var(--text-primary)]">{title}</h3>
            <span className="text-xs font-mono text-[var(--text-muted)]">
              {timeRangeLabel}
            </span>
          </div>
          {subtitle && (
            <p className="text-xs text-[var(--text-secondary)] mt-0.5">{subtitle}</p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-4 text-xs">
          {series.map((s) => {
            const latest = s.data[s.data.length - 1];
            return (
              <span key={s.id} className="inline-flex items-center gap-2 text-[var(--text-secondary)]">
                <span className="w-2.5 h-0.5 rounded-full" style={{ backgroundColor: s.color }} />
                <span>{s.label}</span>
                {!unavailable && latest !== undefined && (
                  <span className="font-mono font-medium text-[var(--text-primary)] tabular-nums">
                    {latest.toFixed(1)}
                    {unit}
                  </span>
                )}
              </span>
            );
          })}
        </div>
      </div>

      {/* Body */}
      {loading ? (
        <div className="rounded-lg bg-[var(--bg-elevated)]" style={{ height }} />
      ) : unavailable ? (
        <div
          className="rounded-xl border border-dashed border-[var(--border-default)] bg-[var(--bg-inset)] flex flex-col items-center justify-center gap-2 text-center px-4"
          style={{ height }}
        >
          <Activity className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
          <span className="text-xs font-medium text-[var(--text-secondary)]">Tidak tersedia</span>
          <span className="text-xs text-[var(--text-muted)] max-w-md">{unavailableMessage}</span>
        </div>
      ) : count < 2 ? (
        <div
          className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-inset)] flex items-center justify-center text-xs text-[var(--text-secondary)]"
          style={{ height }}
        >
          Mengumpulkan sampel telemetri awal
        </div>
      ) : (
        <div className="relative select-none">
          <svg
            viewBox={`0 0 ${svgW} ${height}`}
            className="w-full overflow-visible"
            style={{ height }}
            onMouseMove={handleMouseMove}
            onMouseLeave={() => setHoverIdx(null)}
          >
            <defs>
              {series.map((s) => (
                <linearGradient key={s.id} id={`mc-grad-${s.id}`} x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={s.color} stopOpacity="0.16" />
                  <stop offset="100%" stopColor={s.color} stopOpacity="0" />
                </linearGradient>
              ))}
            </defs>

            {/* Gridlines & Y-Axis Labels */}
            {yTicks.map((ratio) => {
              const val = computedMax * ratio;
              const y = getY(val);
              return (
                <g key={ratio}>
                  <line
                    x1={padL}
                    y1={y}
                    x2={svgW - padR}
                    y2={y}
                    stroke="var(--border-subtle)"
                    strokeWidth="1"
                    strokeDasharray={ratio === 0 ? undefined : '3 3'}
                  />
                  <text
                    x={padL - 8}
                    y={y + 3}
                    textAnchor="end"
                    fill="var(--text-muted)"
                    fontSize="11"
                    fontFamily="JetBrains Mono, monospace"
                  >
                    {val >= 100 ? Math.round(val) : val.toFixed(0)}
                    {unit}
                  </text>
                </g>
              );
            })}

            {/* X-Axis Start / Mid / End */}
            {[0, Math.floor((count - 1) / 2), count - 1].map((idx) => (
              <text
                key={idx}
                x={getX(idx)}
                y={height - 4}
                textAnchor={idx === 0 ? 'start' : idx === count - 1 ? 'end' : 'middle'}
                fill="var(--text-muted)"
                fontSize="11"
                fontFamily="JetBrains Mono, monospace"
              >
                {timestamps[idx] ?? ''}
              </text>
            ))}

            {/* Smooth Series Paths + Soft Area */}
            {series.map((s) => {
              const pts = s.data.map((v, i) => ({ x: getX(i), y: getY(v) }));
              const lineD = buildSmoothPath(pts);
              const firstX = pts[0]?.x.toFixed(1) ?? String(padL);
              const lastX = pts[pts.length - 1]?.x.toFixed(1) ?? String(padL + plotW);
              const baseline = (padT + plotH).toFixed(1);
              const areaD = `${lineD} L${lastX} ${baseline} L${firstX} ${baseline} Z`;

              return (
                <g key={s.id}>
                  <path d={areaD} fill={`url(#mc-grad-${s.id})`} />
                  <path
                    d={lineD}
                    fill="none"
                    stroke={s.color}
                    strokeWidth="1.75"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </g>
              );
            })}

            {/* Hover Crosshair */}
            {hoverIdx !== null && (
              <g>
                <line
                  x1={getX(hoverIdx)}
                  y1={padT}
                  x2={getX(hoverIdx)}
                  y2={padT + plotH}
                  stroke="var(--text-muted)"
                  strokeWidth="1"
                  strokeDasharray="2 2"
                />
                {series.map((s) => {
                  const val = s.data[hoverIdx];
                  if (val === undefined) return null;
                  return (
                    <circle
                      key={s.id}
                      cx={getX(hoverIdx)}
                      cy={getY(val)}
                      r="3.5"
                      fill={s.color}
                      stroke="var(--bg-surface)"
                      strokeWidth="1.5"
                    />
                  );
                })}
              </g>
            )}
          </svg>

          {/* Interactive Tooltip */}
          {hoverIdx !== null && (
            <div
              className="pointer-events-none absolute top-2 right-3 kidea-popover px-3 py-2 text-xs space-y-1 z-10"
            >
              <div className="font-mono text-xs text-[var(--text-muted)]">
                {timestamps[hoverIdx] ?? `#${hoverIdx + 1}`}
              </div>
              {series.map((s) => {
                const v = s.data[hoverIdx];
                if (v === undefined) return null;
                return (
                  <div key={s.id} className="flex items-center justify-between gap-4">
                    <span className="inline-flex items-center gap-2 text-[var(--text-secondary)]">
                      <span className="w-2 h-2 rounded-full" style={{ backgroundColor: s.color }} />
                      {s.label}
                    </span>
                    <span className="font-mono font-medium text-[var(--text-primary)] tabular-nums">
                      {v.toFixed(1)}
                      {unit}
                    </span>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
