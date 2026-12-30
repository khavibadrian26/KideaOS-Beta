// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import { UserPlus, Trash2, KeyRound, Lock, Shield, User as UserIcon } from 'lucide-react';
import { api } from '../api';
import type { UserAccount, UserRole } from '../types';
import { validatePassword } from '../utils/passwordValidation';
import type { BeginnerSetupState } from '../utils/setupStore';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { LearnButton } from './ui/LearnButton';
import { ErrorState } from './ui/StateViews';

interface UsersViewProps {
  authEnabled: boolean;
  compact: boolean;
  setupState: BeginnerSetupState;
  onUpdateSetup: (next: BeginnerSetupState) => void;
  onAuthChanged: () => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const UsersView: React.FC<UsersViewProps> = ({
  authEnabled,
  compact,
  setupState,
  onUpdateSetup,
  onAuthChanged,
  onToast,
}) => {
  const [users, setUsers] = useState<UserAccount[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [actionErr, setActionErr] = useState<string | null>(null);

  const [showAdd, setShowAdd] = useState(false);
  const [form, setForm] = useState({
    username: '',
    displayName: '',
    role: 'member' as UserRole,
    password: '',
  });
  const [pwdTarget, setPwdTarget] = useState<string | null>(null);
  const [newPwd, setNewPwd] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<UserAccount | null>(null);

  const loadUsers = async () => {
    setLoading(true);
    setErr(null);
    try {
      setUsers(await api.listUsers());
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to load user accounts');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadUsers();
  }, []);

  const handleAddUser = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.username.trim()) {
      setActionErr('Username is required.');
      return;
    }
    if (form.password) {
      const err = validatePassword(form.password);
      if (err) {
        setActionErr(err);
        return;
      }
    }
    setActionErr(null);
    try {
      await api.createUser(form);
      setForm({ username: '', displayName: '', role: 'member', password: '' });
      setShowAdd(false);
      onToast('success', 'User account created.');
      loadUsers();
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : 'Failed to create user');
    }
  };

  const handleSetPassword = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pwdTarget) return;
    const pwdErr = validatePassword(newPwd);
    if (pwdErr) {
      setActionErr(pwdErr);
      return;
    }
    setActionErr(null);
    try {
      await api.setPassword(pwdTarget, newPwd);
      setPwdTarget(null);
      setNewPwd('');
      onToast('success', `Password updated for ${pwdTarget}.`);
      loadUsers();
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : 'Failed to update password');
    }
  };

  const handleToggleLock = async () => {
    setActionErr(null);
    try {
      await api.setAuthLock(!authEnabled);
      onToast('success', !authEnabled ? 'Authentication lock enabled.' : 'Authentication lock disabled.');
      onAuthChanged();
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : 'Failed to toggle authentication lock');
    }
  };

  const columns = useMemo<ColumnDef<UserAccount>[]>(
    () => [
      {
        id: 'username',
        header: 'Account',
        accessor: (u) => u.username,
        render: (u) => (
          <div>
            <div className="font-medium text-[var(--text-primary)]">{u.displayName}</div>
            <div className="text-xs font-mono text-[var(--text-secondary)]">@{u.username}</div>
          </div>
        ),
      },
      {
        id: 'role',
        header: 'Role',
        accessor: (u) => u.role,
        render: (u) => (
          <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] text-[11px]">
            {u.role === 'admin' ? (
              <Shield className="w-3 h-3 text-[var(--accent)]" />
            ) : (
              <UserIcon className={`w-3 h-3 ${u.role === 'member' ? 'text-[var(--status-success)]' : 'text-[var(--text-secondary)]'}`} />
            )}
            {u.role === 'admin' ? 'admin' : u.role === 'member' ? 'member (anggota)' : 'viewer'}
          </span>
        ),
      },
      {
        id: 'hasPassword',
        header: 'Credentials',
        accessor: (u) => (u.hasPassword ? 'set' : 'unset'),
        render: (u) => (
          <span
            className={`px-2 py-0.5 rounded text-[11px] font-medium ${
              u.hasPassword
                ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                : 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
            }`}
          >
            {u.hasPassword ? 'Configured' : 'Not Set'}
          </span>
        ),
      },
      {
        id: 'createdAt',
        header: 'Created',
        accessor: (u) => u.createdAt,
        render: (u) => <span className="font-mono text-[var(--text-secondary)]">{u.createdAt}</span>,
      },
      {
        id: 'actions',
        header: 'Actions',
        sortable: false,
        align: 'right',
        accessor: (u) => u.id,
        render: (u) => (
          <div className="flex items-center justify-end gap-1.5">
            <button
              onClick={() => {
                setPwdTarget(u.username);
                setNewPwd('');
                setActionErr(null);
              }}
              className="kidea-btn-secondary inline-flex items-center gap-1 px-2.5 py-1 text-[11px]"
            >
              <KeyRound className="w-3 h-3" />
              Set Password
            </button>
            <button
              onClick={() => setDeleteTarget(u)}
              className="p-1.5 rounded hover:bg-[var(--status-danger-bg)] text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
              title="Delete account"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
          </div>
        ),
      },
    ],
    []
  );

  if (err && users.length === 0) {
    return (
      <div className="p-5">
        <ErrorState message={err} onRetry={loadUsers} />
      </div>
    );
  }

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">
            Users & Permissions
          </h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Manage administrator and operator accounts and enforce login protection
          </p>
        </div>

        <button
          onClick={() => setShowAdd((v) => !v)}
          className="kidea-btn-primary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
        >
          <UserPlus className="w-4 h-4" strokeWidth={1.5} />
          Add User
        </button>
      </div>

      {actionErr && (
        <div className="px-4 py-3 rounded-xl bg-[var(--status-danger-bg)] border border-[var(--status-danger)]/35 text-xs text-[var(--status-danger)]">
          {actionErr}
        </div>
      )}

      {/* Owner Activation & Revocable IT Partner Access */}
      <div className="kidea-panel p-5 space-y-3 text-xs">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="text-sm font-medium text-[var(--text-primary)]">
              Kepemilikan Perangkat & Akses Mitra IT
            </div>
            <p className="text-[var(--text-secondary)] mt-0.5">
              Jangan gunakan akun admin default bersama. Akun Pemilik menentukan kapan teknisi mitra IT boleh membantu dan bisa mencabut aksesnya kapan saja.
            </p>
          </div>
          <LearnButton topic="owner-technician" />
        </div>

        {users.some((u) => u.role === 'admin' && !u.hasPassword) && (
          <div className="rounded-xl border border-[var(--status-warning)]/40 bg-[var(--status-warning-bg)] p-3 text-[var(--text-primary)]">
            Terdapat akun admin yang belum memiliki kata sandi pribadi. Klik <strong>Set Password</strong> pada akun Pemilik Anda lalu aktifkan Auth Lock agar perangkat terlindungi.
          </div>
        )}

        <div className="rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3.5 flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="font-medium text-[var(--text-primary)]">
              Status Akses Teknisi Mitra IT ({setupState.technicianAccess.technicianName || 'Mitra-IT'})
            </div>
            <div className="kidea-caption mt-0.5">
              {setupState.technicianAccess.enabled
                ? `Diizinkan oleh Pemilik sejak ${setupState.technicianAccess.grantedAt || 'sesi ini'}. Pemilik berhak mencabut kapan saja.`
                : setupState.technicianAccess.revokedAt
                ? `Dicabut oleh Pemilik pada ${setupState.technicianAccess.revokedAt}.`
                : 'Tidak aktif — hanya akun Pemilik dan pengguna lokal yang memiliki akses.'}
            </div>
            <div className="kidea-caption mt-1">
              Pengelolaan lintas banyak klien belum diaktifkan sebelum isolasi peran multi-klien diverifikasi di backend.
            </div>
          </div>

          <button
            type="button"
            onClick={() => {
              const nextEnabled = !setupState.technicianAccess.enabled;
              const stamp = new Date().toLocaleString('id-ID');
              onUpdateSetup({
                ...setupState,
                technicianAccess: {
                  ...setupState.technicianAccess,
                  enabled: nextEnabled,
                  grantedAt: nextEnabled ? stamp : setupState.technicianAccess.grantedAt,
                  revokedAt: nextEnabled ? null : stamp,
                },
              });
              onToast(
                'info',
                nextEnabled
                  ? 'Akses sementara teknisi diaktifkan atas izin Pemilik.'
                  : 'Akses teknisi mitra IT dicabut oleh Pemilik.'
              );
            }}
            className={`px-3 min-h-[44px] md:min-h-0 md:h-8 rounded-lg text-xs font-medium ${
              setupState.technicianAccess.enabled
                ? 'bg-[var(--status-danger-bg)] text-[var(--status-danger)] border border-[var(--status-danger)]/40'
                : 'kidea-btn-secondary'
            }`}
          >
            {setupState.technicianAccess.enabled ? 'Cabut Akses Teknisi' : 'Izinkan Teknisi Sementara'}
          </button>
        </div>
      </div>

      {/* Auth Lock Toggle */}
      <div className="kidea-panel p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-start gap-3">
          <div className="w-8 h-8 rounded-lg bg-[var(--bg-elevated)] border border-[var(--border-default)] text-[var(--text-muted)] flex items-center justify-center shrink-0">
            <Lock className="w-4 h-4" strokeWidth={1.5} />
          </div>
          <div>
            <div className="text-xs font-medium text-[var(--text-primary)]">
              Dashboard & API Authentication Lock
            </div>
            <p className="text-xs text-[var(--text-secondary)] mt-0.5">
              {authEnabled
                ? 'Active — all API routes and KIDEA Control require a valid HttpOnly session cookie'
                : 'Disabled — open for local preview. Set an admin password first to enable protection'}
            </p>
          </div>
        </div>

        <button
          disabled={authEnabled} onClick={handleToggleLock}
          className={`px-3 py-1.5 rounded-md text-xs font-medium ${
            authEnabled
              ? 'bg-[var(--status-success-bg)] text-[var(--status-success)] border border-[var(--status-success)]/30'
              : 'kidea-btn-secondary'
          }`}
        >
          {authEnabled ? 'Auth Lock: Enabled' : 'Enable Auth Lock'}
        </button>
      </div>

      {showAdd && (
        <form onSubmit={handleAddUser} className="kidea-panel p-4 space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 items-end">
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Username *</label>
              <input
                value={form.username}
                onChange={(e) => setForm({ ...form, username: e.target.value })}
                placeholder="ops_user"
                className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Display Name</label>
              <input
                value={form.displayName}
                onChange={(e) => setForm({ ...form, displayName: e.target.value })}
                placeholder="Operations Team"
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Role</label>
              <select
                value={form.role}
                onChange={(e) => setForm({ ...form, role: e.target.value as UserRole })}
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              >
                <option value="admin">Admin (Pemilik)</option>
                <option value="member">Anggota (Akses & Unggah Folder Bersama)</option>
                <option value="viewer">Viewer (Hanya Pantau)</option>
              </select>
            </div>
            <div>
              <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Password</label>
              <input
                type="password"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                placeholder="Min. 8 huruf & angka"
                className="kidea-input w-full px-2.5 py-1.5 text-xs"
              />
            </div>
            <button type="submit" className="kidea-btn-primary py-1.5 px-3 text-xs font-medium">
              Create Account
            </button>
          </div>
          {form.role === 'member' && (
            <p className="text-[11px] text-[var(--text-secondary)]">
              Akun anggota hanya dapat membaca atau mengunggah ke folder yang diizinkan di menu <strong>Berbagi Folder</strong> (web maupun SMB), tanpa akses pengelolaan server.
            </p>
          )}
        </form>
      )}

      {pwdTarget && (
        <form onSubmit={handleSetPassword} className="kidea-panel p-4 flex flex-wrap items-end gap-3">
          <div className="flex-1 min-w-[220px]">
            <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
              New password for <span className="font-mono text-[var(--text-primary)]">{pwdTarget}</span>
            </label>
            <input
              type="password"
              autoFocus
              value={newPwd}
              onChange={(e) => setNewPwd(e.target.value)}
              placeholder="Minimal 8 karakter (huruf dan angka)"
              className="kidea-input w-full px-3 py-1.5 text-xs"
            />
          </div>
          <div className="flex gap-2">
            <button type="submit" className="kidea-btn-primary px-3.5 py-1.5 text-xs font-medium">
              Update Password
            </button>
            <button
              type="button"
              onClick={() => {
                setPwdTarget(null);
                setNewPwd('');
              }}
              className="kidea-btn-secondary px-3 py-1.5 text-xs"
            >
              Cancel
            </button>
          </div>
        </form>
      )}

      <DataTable
        data={users}
        columns={columns}
        rowKey={(u) => u.id}
        loading={loading}
        compact={compact}
        searchPlaceholder="Filter users..."
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={`Delete account "${deleteTarget?.username ?? ''}"?`}
        description="The user account will be permanently removed and lose access to KIDEA Control."
        confirmLabel="Delete Account"
        onCancel={() => setDeleteTarget(null)}
        onConfirm={async () => {
          if (deleteTarget) {
            try {
              await api.deleteUser(deleteTarget.id);
              setDeleteTarget(null);
              onToast('info', 'User account deleted.');
              loadUsers();
            } catch (e) {
              setActionErr(e instanceof Error ? e.message : 'Failed to delete user');
              setDeleteTarget(null);
            }
          }
        }}
      />
    </div>
  );
};
