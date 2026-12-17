// SPDX-License-Identifier: Apache-2.0
import type { StorageOverview, SystemMetrics, FileItem } from '../types';

export function storageSummary(metrics: SystemMetrics, overview: StorageOverview | null) {
  const volume = overview?.nasVolume;
  const disk = volume ?? metrics.disks?.[0];
  if (!disk?.totalBytes || !Number.isFinite(disk.freeBytes)) return null;
  const total = disk.totalBytes;
  const free = Math.min(total, Math.max(0, disk.freeBytes));
  const used = total - free;
  return {
    label: volume ? 'Volume NAS' : 'Disk ' + disk.mountPoint,
    total, used, free, percent: Math.round(100 * used / total),
  };
}

// FileItem has no protected flag. Root-level folders need the advanced controls.
export function canRemoveItem(item: FileItem, simpleMode: boolean) {
  return !(simpleMode && item.isDir && item.path.split('/').filter(Boolean).length <= 1);
}

