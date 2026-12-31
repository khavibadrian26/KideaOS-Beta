// SPDX-License-Identifier: Apache-2.0

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Upload,
} from 'lucide-react';
import { api, formatBytes } from '../../api';
import type { SystemUpdateStatus } from '../../types';

interface SystemUpdatePanelProps {
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const SystemUpdatePanel: React.FC<SystemUpdatePanelProps> = ({ onToast }) => {
  const [status, setStatus] = useState<SystemUpdateStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [checking, setChecking] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [applying, setApplying] = useState(false);
  const [rollingBack, setRollingBack] = useState(false);
  const [reconnecting, setReconnecting] = useState(false);
  const [includePrerelease, setIncludePrerelease] = useState(true);
  const [offlineSha, setOfflineSha] = useState('');
  const [adminPassword, setAdminPassword] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const pollTimerRef = useRef<number | null>(null);

  const stopReconnectPoll = () => {
    if (pollTimerRef.current !== null) {
      window.clearInterval(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  };

  const loadStatus = useCallback(async () => {
    try {
      const st = await api.getSystemUpdateStatus();
      setStatus(st);
      setIncludePrerelease(st.includePrerelease);
      setErrorMsg(null);
      return st;
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
      return null;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadStatus();
    return () => stopReconnectPoll();
  }, [loadStatus]);

  const startReconnectWatch = (expectedTargetVersion: string) => {
    stopReconnectPoll();
    setReconnecting(true);
    let attempts = 0;
    pollTimerRef.current = window.setInterval(async () => {
      attempts += 1;
      try {
        const fresh = await api.getSystemUpdateStatus();
        setStatus(fresh);
        if (fresh.state === 'idle' && attempts >= 2) {
          stopReconnectPoll();
          setReconnecting(false);
          if (fresh.lastResult === 'auto-rolled-back') {
            onToast('error', fresh.lastMessage || 'Versi baru gagal sehat; sistem otomatis dikembalikan.');
          } else if (fresh.currentVersion === expectedTargetVersion || fresh.lastResult === 'ok') {
            onToast('success', fresh.lastMessage || `KideaOS kembali aktif pada v${fresh.currentVersion}.`);
          }
        }
      } catch {
        // Expected briefly while kidead restarts
      }
      if (attempts >= 20) {
        stopReconnectPoll();
        setReconnecting(false);
      }
    }, 2000);
  };

  const handleCheck = async () => {
    setChecking(true);
    setErrorMsg(null);
    try {
      const next = await api.checkSystemUpdate(includePrerelease);
      setStatus(next);
      if (next.updateAvailable && next.candidate) {
        onToast('info', `Pembaruan tersedia: v${next.candidate.version}`);
      } else if (next.candidate) {
        onToast('success', `Sistem sudah pada versi terbaru (v${next.currentVersion}).`);
      } else {
        onToast('info', 'Belum ditemukan rilis baru yang cocok untuk arsitektur ini.');
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setErrorMsg(msg);
      onToast('error', msg);
    } finally {
      setChecking(false);
    }
  };

  const handleOfflineUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setUploading(true);
    setErrorMsg(null);
    try {
      const resp = await api.uploadSystemUpdateBundle(file, offlineSha);
      setStatus(resp.status);
      onToast(
        'success',
        `Paket offline v${resp.stagedBundle.manifest.version} terverifikasi SHA-256 dan siap dipasang.`
      );
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setErrorMsg(msg);
      onToast('error', msg);
    } finally {
      setUploading(false);
    }
  };

  const handleApply = async (useStaged: boolean) => {
    if (!adminPassword.trim()) {
      setErrorMsg('Masukkan password admin untuk mengonfirmasi pemasangan pembaruan.');
      return;
    }
    setApplying(true);
    setErrorMsg(null);
    try {
      const resp = await api.applySystemUpdate({
        password: adminPassword,
        useStaged,
        includePrerelease,
      });
      setAdminPassword('');
      onToast('info', resp.result.detail || `Memasang v${resp.result.targetVersion}...`);
      startReconnectWatch(resp.result.targetVersion);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setErrorMsg(msg);
      onToast('error', msg);
    } finally {
      setApplying(false);
    }
  };

  const handleRollback = async () => {
    if (!adminPassword.trim()) {
      setErrorMsg('Masukkan password admin untuk mengonfirmasi rollback sistem.');
      return;
    }
    setRollingBack(true);
    setErrorMsg(null);
    try {
      const resp = await api.rollbackSystemUpdate(adminPassword);
      setAdminPassword('');
      onToast('info', resp.result.detail || `Mengembalikan ke v${resp.result.targetVersion}...`);
      startReconnectWatch(resp.result.targetVersion);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setErrorMsg(msg);
      onToast('error', msg);
    } finally {
      setRollingBack(false);
    }
  };

  if (loading) {
    return <div className="text-xs text-[var(--text-secondary)]">Memuat status pembaruan sistem...</div>;
  }

  return (
    <div className="space-y-4 text-xs">
      {errorMsg && (
        <div className="p-3 rounded-md border border-red-500/40 bg-red-500/10 text-red-200 flex items-start gap-2">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5 text-red-400" />
          <span>{errorMsg}</span>
        </div>
      )}

      {reconnecting && (
        <div className="p-3 rounded-md border border-sky-500/40 bg-sky-500/10 text-sky-200 flex items-center gap-2">
          <RefreshCw className="w-4 h-4 animate-spin shrink-0 text-sky-400" />
          <span>Layanan KideaOS sedang menerapkan perubahan dan memulai ulang. Memantau status kesehatan otomatis...</span>
        </div>
      )}

      {status?.lastResult === 'auto-rolled-back' && (
        <div className="p-3 rounded-md border border-amber-500/40 bg-amber-500/10 text-amber-200 flex items-start gap-2">
          <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5 text-amber-400" />
          <div>
            <div className="font-medium">Auto-Rollback Pernah Dipicu</div>
            <div className="text-[11px] opacity-90 mt-0.5">{status.lastMessage}</div>
          </div>
        </div>
      )}

      {status?.lastResult === 'ok' && status.lastMessage && (
        <div className="p-3 rounded-md border border-emerald-500/35 bg-emerald-500/10 text-emerald-200 flex items-start gap-2">
          <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5 text-emerald-400" />
          <span>{status.lastMessage}</span>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div className="p-3.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-inset)] space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)]">Versi Sistem Aktif</span>
            <span className="font-mono px-2 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--text-primary)]">
              v{status?.currentVersion || '—'}
            </span>
          </div>
          <div className="text-[11px] text-[var(--text-secondary)] space-y-1">
            <div>
              Commit: <span className="font-mono text-[var(--text-primary)]">{status?.currentCommit || '—'}</span> ·{' '}
              <span className="font-mono">{status?.os}/{status?.arch}</span>
            </div>
            <div>
              Helper OTA:{' '}
              <span className={status?.helperAvailable ? 'text-emerald-400 font-medium' : 'text-amber-300'}>
                {status?.helperAvailable ? 'Aktif & siap (terisolasi via kidea-helper)' : status?.helperReason || 'Tidak tersedia'}
              </span>
            </div>
            <div className="flex items-center gap-1.5 pt-1 text-[11px] text-[var(--text-muted)]">
              <ShieldCheck className="w-3.5 h-3.5 text-emerald-400 shrink-0" />
              <span>Akun, share SMB, izin, dan data aplikasi tetap dipertahankan saat upgrade maupun rollback.</span>
            </div>
          </div>
        </div>

        <div className="p-3.5 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-inset)] space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-primary)]">Slot Pemulihan (Rollback)</span>
            <span
              className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                status?.rollbackAvailable
                  ? 'bg-emerald-500/15 text-emerald-300'
                  : 'bg-[var(--bg-hover)] text-[var(--text-muted)]'
              }`}
            >
              {status?.rollbackAvailable ? `Siap: v${status.rollbackVersion}` : 'Belum ada snapshot'}
            </span>
          </div>
          <div className="text-[11px] text-[var(--text-secondary)] space-y-1">
            {status?.rollbackAvailable ? (
              <>
                <div>
                  Commit slot: <span className="font-mono text-[var(--text-primary)]">{status.rollbackCommit || '—'}</span>
                </div>
                <div>Disimpan pada: {status.rollbackCapturedAt || '—'}</div>
              </>
            ) : (
              <div>
                Snapshot slot rollback dibuat otomatis oleh <code>kidea-helper</code> tepat sebelum pembaruan pertama diterapkan.
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Check online & upload offline controls */}
      <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={() => void handleCheck()}
            disabled={checking}
            className="kidea-btn-primary px-3.5 py-1.5 text-xs font-medium inline-flex items-center gap-1.5"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${checking ? 'animate-spin' : ''}`} />
            {checking ? 'Memeriksa...' : 'Periksa Pembaruan'}
          </button>

          <label className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)] cursor-pointer">
            <input
              type="checkbox"
              checked={includePrerelease}
              onChange={(e) => setIncludePrerelease(e.target.checked)}
            />
            Sertakan kanal Beta / Prarilis
          </label>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            value={offlineSha}
            onChange={(e) => setOfflineSha(e.target.value)}
            placeholder="SHA-256 opsional (64 hex)"
            className="kidea-input px-2.5 py-1 text-[11px] font-mono w-48"
          />
          <input
            ref={fileInputRef}
            type="file"
            accept=".tar.gz,.tgz,application/gzip"
            className="hidden"
            onChange={(e) => void handleOfflineUpload(e)}
          />
          <button
            type="button"
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
            className="px-3 py-1.5 rounded-md border border-[var(--border-default)] bg-[var(--bg-inset)] hover:bg-[var(--bg-hover)] text-[var(--text-primary)] inline-flex items-center gap-1.5"
          >
            <Upload className="w-3.5 h-3.5" />
            {uploading ? 'Memverifikasi...' : 'Unggah Paket .tar.gz Offline'}
          </button>
        </div>
      </div>

      {/* Candidate or Staged Bundle Card */}
      {(status?.candidate || status?.stagedBundle) && (
        <div className="p-3.5 rounded-md border border-[var(--border-default)] bg-[var(--bg-inset)] space-y-2.5">
          {status.candidate && (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div className="font-medium text-[var(--text-primary)]">
                  Rilis Terdeteksi: v{status.candidate.version}{' '}
                  {status.updateAvailable ? (
                    <span className="ml-1 px-1.5 py-0.5 rounded bg-sky-500/20 text-sky-300 text-[10px]">
                      Lebih Baru
                    </span>
                  ) : (
                    <span className="ml-1 px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300 text-[10px]">
                      Sama / Terpasang
                    </span>
                  )}
                </div>
                <div className="text-[11px] text-[var(--text-secondary)] font-mono mt-0.5">
                  {status.candidate.assetName} ({formatBytes(status.candidate.sizeBytes)}) · SHA-256:{' '}
                  {status.candidate.expectedSha256.slice(0, 16)}...
                </div>
              </div>
            </div>
          )}

          {status.stagedBundle && (
            <div className="pt-2 border-t border-[var(--border-subtle)] text-[11px] text-[var(--text-secondary)]">
              <span className="text-emerald-300 font-medium">Paket Offline Terverifikasi:</span>{' '}
              <span className="font-mono text-[var(--text-primary)]">
                v{status.stagedBundle.manifest.version} ({status.stagedBundle.archiveName})
              </span>{' '}
              · SHA-256: <span className="font-mono">{status.stagedBundle.manifest.outerSha256.slice(0, 16)}...</span>
            </div>
          )}
        </div>
      )}

      {/* Admin password confirmation + Apply / Rollback Actions */}
      <div className="pt-2 border-t border-[var(--border-subtle)] flex flex-wrap items-center gap-2.5">
        <input
          type="password"
          value={adminPassword}
          onChange={(e) => setAdminPassword(e.target.value)}
          placeholder="Password admin untuk konfirmasi"
          autoComplete="current-password"
          className="kidea-input px-3 py-1.5 text-xs w-60"
        />

        {status?.candidate && (
          <button
            type="button"
            disabled={!status.helperAvailable || applying || rollingBack}
            onClick={() => void handleApply(false)}
            className="kidea-btn-primary px-3.5 py-1.5 text-xs font-medium inline-flex items-center gap-1.5 disabled:opacity-50"
          >
            <Download className="w-3.5 h-3.5" />
            {applying ? 'Memasang...' : `Pasang v${status.candidate.version}`}
          </button>
        )}

        {status?.stagedBundle && (
          <button
            type="button"
            disabled={!status.helperAvailable || applying || rollingBack}
            onClick={() => void handleApply(true)}
            className="kidea-btn-primary px-3.5 py-1.5 text-xs font-medium inline-flex items-center gap-1.5 disabled:opacity-50"
          >
            <Download className="w-3.5 h-3.5" />
            {applying ? 'Memasang...' : `Pasang Paket Offline v${status.stagedBundle.manifest.version}`}
          </button>
        )}

        <button
          type="button"
          disabled={!status?.helperAvailable || !status?.rollbackAvailable || applying || rollingBack}
          onClick={() => void handleRollback()}
          className="px-3.5 py-1.5 rounded-md border border-amber-500/40 bg-amber-500/10 hover:bg-amber-500/20 text-amber-200 font-medium inline-flex items-center gap-1.5 disabled:opacity-45"
        >
          <RotateCcw className="w-3.5 h-3.5" />
          {rollingBack
            ? 'Mengembalikan...'
            : status?.rollbackVersion
              ? `Rollback ke v${status.rollbackVersion}`
              : 'Rollback ke Versi Sebelumnya'}
        </button>
      </div>
    </div>
  );
};
