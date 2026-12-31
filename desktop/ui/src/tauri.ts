// SPDX-License-Identifier: Apache-2.0

interface TauriGlobal {
  core?: {
    invoke: <T>(cmd: string, args?: Record<string, unknown>) => Promise<T>;
  };
}

function getTauriGlobal(): TauriGlobal | undefined {
  if (typeof window === 'undefined') return undefined;
  return (window as unknown as { __TAURI__?: TauriGlobal }).__TAURI__;
}

export function isTauriRuntime(): boolean {
  return Boolean(getTauriGlobal()?.core?.invoke);
}

export async function invokeTauri<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  const invoke = getTauriGlobal()?.core?.invoke;
  if (!invoke) {
    throw new Error('Fungsi host hanya aktif saat dijalankan di dalam aplikasi Kidea Desktop (Tauri).');
  }
  return invoke<T>(cmd, args);
}
