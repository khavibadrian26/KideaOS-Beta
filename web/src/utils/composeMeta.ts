// SPDX-License-Identifier: Apache-2.0

import type { AppItem } from '../types';

export interface ParsedPortMapping {
  hostPort: number;
  containerPort: string;
  protocol: string;
  raw: string;
}

export interface ParsedVolumeMapping {
  hostPath: string;
  containerPath: string;
  mode: 'rw' | 'ro';
  raw: string;
}

export interface ComposeMetadata {
  image: string;
  versionTag: string;
  ports: ParsedPortMapping[];
  volumes: ParsedVolumeMapping[];
  restartPolicy: string;
  privileged: boolean;
  networkMode: string | null;
  xKideaDetected: boolean;
  supportedArch: ('amd64' | 'arm64')[];
}

export interface PortConflict {
  port: number;
  conflictWith: string;
}

const VERIFIED_KIDEA_IDS = new Set([
  'nextcloud',
  'jellyfin',
  'nginx-proxy',
  'postgres',
  'uptime-kuma',
  'ollama',
  'vaultwarden',
  'n8n',
  'gitea',
  'wg-easy',
]);

export function isVerifiedKideaApp(appId: string): boolean {
  return VERIFIED_KIDEA_IDS.has(appId);
}

/**
 * Normalize OS arch naming into amd64 / arm64 label.
 */
export function normalizeArchLabel(arch: string): 'amd64' | 'arm64' | string {
  const low = arch.toLowerCase();
  if (low === 'x64' || low === 'x86_64' || low === 'amd64') return 'amd64';
  if (low === 'arm64' || low === 'aarch64') return 'arm64';
  return low;
}

/**
 * Parse key deployment fields from Docker Compose YAML without executing anything.
 */
export function parseComposeMetadata(
  yaml: string,
  fallbackPort?: number
): ComposeMetadata {
  const lines = yaml.split(/\r?\n/);
  let image = '';
  let restartPolicy = 'unless-stopped';
  let privileged = false;
  let networkMode: string | null = null;
  const ports: ParsedPortMapping[] = [];
  const volumes: ParsedVolumeMapping[] = [];

  let section: 'ports' | 'volumes' | 'other' = 'other';

  for (const rawLine of lines) {
    const trimmed = rawLine.trim();
    if (!trimmed || trimmed.startsWith('#')) continue;

    if (/^[a-zA-Z0-9_-]+\s*:/.test(trimmed) && !trimmed.startsWith('-')) {
      const [keyPart, ...restParts] = trimmed.split(':');
      const key = keyPart.trim();
      const val = restParts.join(':').trim().replace(/^["']|["']$/g, '');

      if (key === 'ports') {
        section = 'ports';
      } else if (key === 'volumes') {
        section = 'volumes';
      } else {
        section = 'other';
      }

      if (key === 'image' && val) image = val;
      if (key === 'restart' && val) restartPolicy = val;
      if (key === 'privileged' && val === 'true') privileged = true;
      if (key === 'network_mode' && val) networkMode = val;
      continue;
    }

    if (trimmed.startsWith('-')) {
      const itemVal = trimmed.slice(1).trim().replace(/^["']|["']$/g, '');
      if (section === 'ports') {
        const m = itemVal.match(/^(?:[\d.]+:)?(\d+):([^/\s]+)(?:\/(tcp|udp))?/i);
        if (m) {
          ports.push({
            hostPort: Number(m[1]),
            containerPort: m[2],
            protocol: (m[3] || 'tcp').toLowerCase(),
            raw: itemVal,
          });
        }
      } else if (section === 'volumes') {
        const parts = itemVal.split(':');
        if (parts.length >= 2) {
          const mode = parts[2]?.toLowerCase() === 'ro' ? 'ro' : 'rw';
          volumes.push({
            hostPath: parts[0],
            containerPath: parts[1],
            mode,
            raw: itemVal,
          });
        } else if (parts[0]) {
          volumes.push({
            hostPath: parts[0],
            containerPath: parts[0],
            mode: 'rw',
            raw: itemVal,
          });
        }
      }
    }
  }

  if (ports.length === 0 && fallbackPort && fallbackPort > 0) {
    ports.push({
      hostPort: fallbackPort,
      containerPort: String(fallbackPort),
      protocol: 'tcp',
      raw: `${fallbackPort}:${fallbackPort}`,
    });
  }

  let versionTag = 'latest';
  if (image) {
    const slashIdx = image.lastIndexOf('/');
    const tail = slashIdx >= 0 ? image.slice(slashIdx + 1) : image;
    const colonIdx = tail.indexOf(':');
    if (colonIdx >= 0) {
      versionTag = tail.slice(colonIdx + 1) || 'latest';
    }
  }

  return {
    image: image || 'custom-image:latest',
    versionTag,
    ports,
    volumes,
    restartPolicy,
    privileged,
    networkMode,
    xKideaDetected: /^\s*x-kidea\s*:/m.test(yaml),
    supportedArch: ['amd64', 'arm64'],
  };
}

/**
 * Detect host port collisions against installed apps and reserved KIDEA Control port (8088).
 */
export function detectPortConflicts(
  hostPorts: number[],
  apps: AppItem[],
  ignoreAppId?: string,
  reservedPorts: { port: number; label: string }[] = [{ port: 8088, label: 'KIDEA Control Web UI' }]
): PortConflict[] {
  const conflicts: PortConflict[] = [];
  const seen = new Set<string>();

  for (const hp of hostPorts) {
    if (!Number.isFinite(hp) || hp <= 0) continue;

    for (const r of reservedPorts) {
      if (r.port === hp) {
        const key = `${hp}:${r.label}`;
        if (!seen.has(key)) {
          seen.add(key);
          conflicts.push({ port: hp, conflictWith: r.label });
        }
      }
    }

    for (const app of apps) {
      if (!app.installed || app.id === ignoreAppId) continue;
      const meta = parseComposeMetadata(app.composeYaml, app.port);
      const appHostPorts = meta.ports.map((p) => p.hostPort);
      if (appHostPorts.includes(hp) || app.port === hp) {
        const label = `${app.name} (${app.status})`;
        const key = `${hp}:${label}`;
        if (!seen.has(key)) {
          seen.add(key);
          conflicts.push({ port: hp, conflictWith: label });
        }
      }
    }
  }

  return conflicts;
}

/**
 * Replace host port on the first matching port mapping inside Compose YAML.
 */
export function replaceHostPortInCompose(
  yaml: string,
  oldPort: number,
  newPort: number
): string {
  const escaped = String(oldPort);
  const re = new RegExp(`(["']?)${escaped}:(\\d+(?:/(?:tcp|udp))?\\1)`, 'i');
  if (re.test(yaml)) {
    return yaml.replace(re, `$1${newPort}:$2`);
  }
  return yaml;
}
