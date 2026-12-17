// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useRef, useState } from 'react';
import { X, Save, RefreshCw, Radio } from 'lucide-react';
import { api, streamAppLogs } from '../../api';
import type { AppItem } from '../../types';
import { AppBrandIcon } from './AppBrandIcon';

interface AppInspectModalProps {
  app: AppItem | null;
  initialTab: 'logs' | 'compose';
  onClose: () => void;
  onSaved: () => void;
  onRedeployJob?: (jobId: string, appId: string) => void;
}

export const AppInspectModal: React.FC<AppInspectModalProps> = ({
  app,
  initialTab,
  onClose,
  onSaved,
  onRedeployJob,
}) => {
  const [tab, setTab] = useState<'logs' | 'compose'>(initialTab);
  const [yaml, setYaml] = useState('');
  const [logs, setLogs] = useState<string[]>([]);
  const [loadingLogs, setLoadingLogs] = useState(false);
  const [liveStream, setLiveStream] = useState(false);
  const [saving, setSaving] = useState(false);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const saveTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (saveTimerRef.current !== null) {
        window.clearTimeout(saveTimerRef.current);
      }
    };
  }, []);

  useEffect(() => {
    setTab(initialTab);
    setLiveStream(false);
    setErrorMsg(null);
    if (!app) return;
    setYaml(app.composeYaml);
    setLogs(app.recentLogs);
    setSavedNotice(null);
    let cancelled = false;
    setLoadingLogs(true);
    api
      .getAppLogs(app.id)
      .then((res) => {
        if (!cancelled) setLogs(res.logs);
      })
      .catch(() => {
        // keep fallback logs
      })
      .finally(() => {
        if (!cancelled) setLoadingLogs(false);
      });
    return () => {
      cancelled = true;
    };
  }, [app?.id, initialTab]);

  useEffect(() => {
    if (!app) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [app, onClose]);

  useEffect(() => {
    if (!app || tab !== 'logs' || !liveStream) return;
    setLogs([]);
    const close = streamAppLogs(
      app.id,
      (line) => {
        setLogs((prev) => [...prev.slice(-199), line]);
      },
      () => {
        setLiveStream(false);
      }
    );
    return close;
  }, [app?.id, tab, liveStream]);

  const fetchLogs = async (id: string) => {
    setLoadingLogs(true);
    try {
      const res = await api.getAppLogs(id);
      setLogs(res.logs);
    } catch {
      // keep fallback logs
    } finally {
      setLoadingLogs(false);
    }
  };

  if (!app) return null;

  const handleSaveCompose = async (redeploy: boolean) => {
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await api.updateAppCompose(app.id, yaml, redeploy);
      setSavedNotice(redeploy ? 'Konfigurasi disimpan dan kontainer diterapkan ulang.' : 'Konfigurasi Compose tersimpan.');
      if ('jobId' in res && res.jobId && onRedeployJob) {
        onRedeployJob(res.jobId, app.id);
      }
      onSaved();
      if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = window.setTimeout(() => {
        saveTimerRef.current = null;
        setSavedNotice(null);
      }, 3000);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Gagal menyimpan konfigurasi.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 bg-black/55 flex items-center justify-center p-4"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
    >
      <div
        className="kidea-popover w-full max-w-2xl overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="px-4 py-3 border-b border-[var(--border-default)] flex items-center justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <AppBrandIcon appId={app.id} iconUrl={app.iconUrl} size="sm" />
            <div className="min-w-0">
              <h3 className="text-sm font-medium text-[var(--text-primary)] truncate">{app.name}</h3>
              <p className="text-xs font-mono text-[var(--text-muted)] truncate">{app.image}</p>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
              <button
                type="button"
                onClick={() => setTab('logs')}
                className={`px-2.5 py-1 rounded-md font-medium ${
                  tab === 'logs'
                    ? 'kidea-tab-active'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                Log
              </button>
              <button
                type="button"
                onClick={() => setTab('compose')}
                className={`px-2.5 py-1 rounded-md font-medium ${
                  tab === 'compose'
                    ? 'kidea-tab-active'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                docker-compose.yml
              </button>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="p-1.5 rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              aria-label="Tutup"
            >
              <X className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </div>

        <div className="p-4 space-y-3">
          {tab === 'logs' ? (
            <div className="space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs text-[var(--text-secondary)]">Output Kontainer</span>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    onClick={() => setLiveStream((v) => !v)}
                    className={`inline-flex items-center gap-1.5 px-2 py-1 rounded-md text-xs border ${
                      liveStream
                        ? 'border-[var(--status-success)]/45 bg-[var(--status-success-bg)] text-[var(--status-success)]'
                        : 'border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    <Radio className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{liveStream ? 'Live SSE Aktif' : 'Stream Live'}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setLiveStream(false);
                      fetchLogs(app.id);
                    }}
                    disabled={loadingLogs}
                    className="inline-flex items-center gap-1.5 text-xs text-[var(--accent)] hover:underline"
                  >
                    <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{loadingLogs ? 'Memuat…' : 'Segarkan'}</span>
                  </button>
                </div>
              </div>
              <div className="p-3 rounded-md bg-[var(--bg-inset)] border border-[var(--border-default)] text-[11px] font-mono text-[var(--text-primary)] space-y-1 max-h-80 overflow-y-auto">
                {logs.length > 0 ? (
                  logs.map((line, i) => (
                    <div key={i} className="break-all">
                      {line}
                    </div>
                  ))
                ) : (
                  <div className="text-[var(--text-muted)]">Belum ada catatan log untuk layanan ini.</div>
                )}
              </div>
            </div>
          ) : (
            <div className="space-y-3">
              {errorMsg && (
                <div className="px-3 py-2 rounded-lg bg-[var(--status-danger-bg)] text-xs text-[var(--status-danger)]">
                  {errorMsg}
                </div>
              )}
              <textarea
                rows={12}
                value={yaml}
                onChange={(e) => setYaml(e.target.value)}
                className="kidea-input w-full p-3 text-xs font-mono"
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs text-[var(--status-success)]">{savedNotice || ''}</span>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => handleSaveCompose(false)}
                    disabled={saving}
                    className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                  >
                    <Save className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>{saving ? 'Menyimpan…' : 'Simpan Compose'}</span>
                  </button>
                  {app.installed && (
                    <button
                      type="button"
                      onClick={() => handleSaveCompose(true)}
                      disabled={saving}
                      className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 py-1.5 text-xs"
                    >
                      <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                      <span>Simpan & Terapkan Ulang</span>
                    </button>
                  )}
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
