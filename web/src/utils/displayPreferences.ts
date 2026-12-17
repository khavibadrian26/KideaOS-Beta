// SPDX-License-Identifier: Apache-2.0
import { useSyncExternalStore } from 'react';
import { safeRead, safeWrite } from './wallpaperStore';

const storageKey = 'kidea.display.v1';
const defaults = { solid: false, still: false, followMode: true };
export type DisplayPreference = keyof typeof defaults;

function load() {
  try {
    const stored = JSON.parse(safeRead(storageKey) || '{}');
    return { solid: stored.solid === true, still: stored.still === true, followMode: stored.followMode !== false };
  } catch {
    return defaults;
  }
}

let current = load();
const listeners = new Set<() => void>();
function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => { listeners.delete(fn); };
}

export function setDisplayPreference(key: DisplayPreference, value: boolean) {
  current = { ...current, [key]: value };
  listeners.forEach(fn => fn());
  return safeWrite(storageKey, JSON.stringify(current));
}

export function useDisplayPreferences() {
  return useSyncExternalStore(subscribe, () => current);
}

