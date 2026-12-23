// SPDX-License-Identifier: Apache-2.0

import React, { useState } from 'react';
import { Lock } from 'lucide-react';
import { api } from '../api';
import type { ArchiveRestoreResult } from '../types';
import { ArchiveRecovery } from './ArchiveRecovery';
import { KideaLogo } from './ui/KideaLogo';

interface LoginViewProps {
  setup?: boolean;
  serverName: string;
  onSuccess: () => void;
}

export const LoginView: React.FC<LoginViewProps> = ({ setup, serverName, onSuccess }) => {
  const [username, setUsername] = useState('');
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [activated, setActivated] = useState(false);
  const [setupMode, setSetupMode] = useState<'new' | 'restore'>('new');
  const [restoreNotice, setRestoreNotice] = useState<string | null>(null);
  const needsOwner = setup && !activated;
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!username.trim() || !password) {
      setErr('Masukkan nama akun dan kata sandi.');
      return;
    }
    setErr(null);
    setLoading(true);
    try {
      if (needsOwner) {
        if (password !== confirm) throw new Error('Konfirmasi kata sandi tidak cocok.');
        await api.activate(code.trim(), username.trim(), password);
        setActivated(true);
        setCode('');
        setConfirm('');
      }
      await api.login(username.trim(), password);
      onSuccess();
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Gagal masuk.');
    } finally {
      setLoading(false);
    }
  };

  const handleRestored = (res: ArchiveRestoreResult) => {
    if (res.appliedSystemState) {
      const smbNote =
        res.smbUsersNeedReset && res.smbUsersNeedReset.length > 0
          ? ` Setelah masuk, atur ulang sandi SMB untuk: ${res.smbUsersNeedReset.join(', ')}.`
          : '';
      setRestoreNotice(
        `Server berhasil dipulihkan dari cadangan (${res.filesRestored} berkas). Masuk dengan akun dan kata sandi pemilik dari server lama.${smbNote}`
      );
      setActivated(true);
      setSetupMode('new');
      setCode('');
      setErr(null);
    }
  };

  const showingRestore = needsOwner && setupMode === 'restore';

  return (
    <div className="min-h-screen relative z-10 flex items-center justify-center p-4">
      <div className={`kidea-panel w-full ${showingRestore ? 'max-w-lg' : 'max-w-sm'} p-6 space-y-5`}>
        <div className="flex flex-col items-center text-center gap-2.5 pt-1">
          <KideaLogo variant="stacked" className="h-24 w-auto" alt="KideaOS" />
          <div className="space-y-0.5">
            <h1 className="text-sm font-medium text-[var(--text-primary)]">
              {serverName}
            </h1>
            <p className="text-xs text-[var(--text-secondary)]">
              {needsOwner
                ? showingRestore
                  ? 'Pulihkan server dari media cadangan lama'
                  : 'Aktifkan akun pemilik perangkat'
                : 'Masuk untuk mengelola server'}
            </p>
          </div>
        </div>

        {needsOwner && (
          <div className="grid grid-cols-2 gap-1 rounded-lg border border-[var(--border-default)] bg-[var(--bg-inset)] p-1 text-xs">
            <button
              type="button"
              onClick={() => { setSetupMode('new'); setErr(null); }}
              className={`min-h-10 rounded-md px-2 py-1.5 transition ${setupMode === 'new' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] font-medium' : 'text-[var(--text-secondary)]'}`}
            >
              Mulai server baru
            </button>
            <button
              type="button"
              onClick={() => { setSetupMode('restore'); setErr(null); }}
              className={`min-h-10 rounded-md px-2 py-1.5 transition ${setupMode === 'restore' ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] font-medium' : 'text-[var(--text-secondary)]'}`}
            >
              Pulihkan dari cadangan
            </button>
          </div>
        )}

        {restoreNotice && (
          <div className="px-3 py-2 rounded-lg bg-[var(--status-success-bg)] border border-[var(--status-success)]/35 text-xs text-[var(--status-success)]">
            {restoreNotice}
          </div>
        )}

        {err && (
          <div className="px-3 py-2 rounded-lg bg-[var(--status-danger-bg)] border border-[var(--status-danger)]/35 text-xs text-[var(--status-danger)]">
            {err}
          </div>
        )}

        {showingRestore ? (
          <div className="space-y-4">
            <label className="block text-xs space-y-2">
              Kode aktivasi server
              <input
                required
                autoComplete="off"
                autoCapitalize="none"
                value={code}
                onChange={(e) => setCode(e.target.value)}
                className="kidea-input w-full px-3 py-2 text-base sm:text-xs font-mono"
              />
              <span className="block text-[var(--text-secondary)]">
                Lihat kode di layar mini PC atau jalankan <code>sudo cat /var/lib/kidea/activation-code</code>.
              </span>
            </label>
            <ArchiveRecovery setupMode activationCode={code} onRestored={handleRestored} />
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-5">
            <div className="space-y-4">
              {needsOwner && (
                <label className="block text-xs space-y-2">
                  Kode aktivasi server
                  <input
                    required
                    autoComplete="off"
                    autoCapitalize="none"
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                    className="kidea-input w-full px-3 py-2 text-base sm:text-xs font-mono"
                  />
                  <span className="block text-[var(--text-secondary)]">
                    Lihat kode di layar mini PC atau jalankan <code>sudo cat /var/lib/kidea/activation-code</code>. Gunakan kata sandi minimal 8 karakter dengan huruf dan angka.
                  </span>
                </label>
              )}
              <div>
                <label htmlFor="username" className="block text-xs text-[var(--text-secondary)] mb-1">Nama akun</label>
                <input
                  id="username"
                  autoCapitalize="none"
                  autoComplete="username"
                  autoFocus={!needsOwner}
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  className="kidea-input w-full px-3 py-2 text-base sm:text-xs font-mono"
                />
              </div>
              <div>
                <label htmlFor="password" className="block text-xs text-[var(--text-secondary)] mb-1">Kata sandi</label>
                <input
                  id="password"
                  type="password"
                  autoComplete={needsOwner ? 'new-password' : 'current-password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="kidea-input w-full px-3 py-2 text-base sm:text-xs"
                />
              </div>
              {needsOwner && (
                <label className="block text-xs text-[var(--text-secondary)]">
                  Ulangi kata sandi
                  <input
                    className="kidea-input mt-1 w-full px-3 py-2 text-base sm:text-xs"
                    required
                    type="password"
                    autoComplete="new-password"
                    value={confirm}
                    onChange={(e) => setConfirm(e.target.value)}
                  />
                </label>
              )}
            </div>

            <button
              type="submit"
              disabled={loading}
              className="kidea-btn-primary w-full min-h-11 py-2 text-sm flex items-center justify-center gap-2 disabled:opacity-50"
            >
              <Lock className="w-4 h-4" strokeWidth={1.5} />
              {loading ? 'Memproses…' : needsOwner ? 'Aktifkan dan masuk' : 'Masuk'}
            </button>
          </form>
        )}

        <div className="text-xs text-center text-[var(--text-muted)]">
          KideaOS · 0.4.0-beta.1
        </div>
      </div>
    </div>
  );
};
