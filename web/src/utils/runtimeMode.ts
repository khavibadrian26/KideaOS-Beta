// SPDX-License-Identifier: Apache-2.0

import type { SystemMetrics } from '../types';

export type RuntimeMode = 'live' | 'preview' | 'offline';

export function isPreviewRuntime(metrics: SystemMetrics | null): boolean {
  return Boolean(
    metrics &&
      (/preview/i.test(metrics.kernelVersion) ||
        metrics.disks.some((d) => /preview/i.test(d.filesystem)))
  );
}

export function getRuntimeMode(metrics: SystemMetrics | null, online: boolean): RuntimeMode {
  if (!online) return 'offline';
  if (isPreviewRuntime(metrics)) return 'preview';
  return 'live';
}

export function getRuntimeLabel(mode: RuntimeMode): string {
  if (mode === 'offline') return 'Offline';
  if (mode === 'preview') return 'Pratinjau';
  return 'Live';
}
