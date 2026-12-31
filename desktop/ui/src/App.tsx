// SPDX-License-Identifier: Apache-2.0

import React, { useCallback, useEffect, useState } from 'react';
import { invokeTauri, isTauriRuntime } from './tauri';

type BackendId =
  | 'windows-hyper-v'
  | 'windows-wsl2-lite'
  | 'macos-apple-silicon-vz'
  | 'macos-intel-lima'
  | 'unsupported';

interface DesktopState {
  version: string;
  backend: BackendId;
  status: 'not-installed' | 'stopped' | 'running' | 'updating';
  vmName: string;
  diskPath: string;
  dashboardUrl: string;
  lastBackupAt: string;
  lastBackupSha256: string;
}

interface DesktopPlan {
  backend: BackendId;
  imageId: string;
  hostMode: string;
  smbPort445Available: boolean;
  smartRaidAvailable: boolean;
  bridgedLanAvailable: boolean;
  productNotice: string;
  limitations: string[];
}

interface DesktopStatusView {
  probe: {
    os: string;
    arch: string;
    hypervAvailable: boolean;
    wsl2Available: boolean;
    limaAvailable: boolean;
    socketVmnetAvailable: boolean;
  };
  plan: DesktopPlan;
  state: DesktopState;
  dataDir: string;
  hypervSwitches: string[];
}

interface DesktopActionResult {
  ok: boolean;
  dryRun: boolean;
  action: string;
  backend: BackendId;
  state: DesktopState;
  scriptPreview: string;
  message: string;
}

interface BackendProfile {
  id: Exclude<BackendId, 'unsupported'>;
  title: string;
  subtitle: string;
  imageId: string;
  smb445: boolean;
  bridgedLan: boolean;
  limitations: string[];
}

const PROFILES: BackendProfile[] = [
  {
    id: 'windows-hyper-v',
    title: 'Windows Pro/Edu/Enterprise · Hyper-V',
    subtitle: 'VM Generation 2 UEFI (VHDX) dengan External Virtual Switch',
    imageId: 'vm-hyperv-amd64 / vm-hyperv-arm64',
    smb445: true,
    bridgedLan: true,
    limitations: [
      'SMB port 445 diakses via IP LAN VM (External Virtual Switch), tidak bentrok dengan SMB Windows host.',
      'S.M.A.R.T., RAID, dan passthrough disk fisik tidak tersedia di mode VM.',
    ],
  },
  {
    id: 'windows-wsl2-lite',
    title: 'Windows Home · Mode Ringan WSL2',
    subtitle: 'wsl --import rootfs KideaOS + systemd + jaringan mirrored',
    imageId: 'linux-package-amd64 / arm64',
    smb445: false,
    bridgedLan: false,
    limitations: [
      'SMB port 445 TIDAK tersedia di Windows Home/WSL2 karena port 445 dipakai Windows — gunakan akses web/WebDAV.',
      'S.M.A.R.T., RAID, dan passthrough USB fisik tidak tersedia di lingkungan WSL2.',
    ],
  },
  {
    id: 'macos-apple-silicon-vz',
    title: 'macOS 13+ Apple Silicon · VZ / Lima',
    subtitle: 'Apple Virtualization.framework (aarch64) + socket_vmnet opsional',
    imageId: 'vm-vz-arm64',
    smb445: true,
    bridgedLan: true,
    limitations: [
      'Jaringan LAN langsung & SMB port 445 memerlukan socket_vmnet (bridged); tanpa itu memakai NAT + port forward web.',
      'S.M.A.R.T., RAID, dan passthrough disk fisik tidak tersedia di Virtualization.framework.',
    ],
  },
  {
    id: 'macos-intel-lima',
    title: 'macOS 13+ Intel · Lima (HVF/QEMU)',
    subtitle: 'VM x86_64 via Lima (Apache-2.0) untuk Mac Intel',
    imageId: 'vm-hyperv-amd64',
    smb445: false,
    bridgedLan: false,
    limitations: [
      'Mac Intel memakai backend Lima/QEMU (HVF); konsumsi daya lebih tinggi dibanding Apple Silicon VZ.',
      'Akses SMB port 445 dari perangkat LAN lain memerlukan socket_vmnet.',
    ],
  },
];

export default function App() {
  const inTauri = isTauriRuntime();
  const [selectedId, setSelectedId] = useState<Exclude<BackendId, 'unsupported'>>('windows-hyper-v');
  const [statusView, setStatusView] = useState<DesktopStatusView | null>(null);
  const [vmStatus, setVmStatus] = useState<'not-installed' | 'stopped' | 'running' | 'updating'>('stopped');
  const [dashboardUrl, setDashboardUrl] = useState('https://localhost:8088');
  const [switchName, setSwitchName] = useState('External LAN');
  const [memoryMb, setMemoryMb] = useState(2048);
  const [cpuCount, setCpuCount] = useState(2);
  const [busyMessage, setBusyMessage] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [actionResult, setActionResult] = useState<DesktopActionResult | null>(null);

  const profile = PROFILES.find((p) => p.id === selectedId) ?? PROFILES[0];

  const refreshHostStatus = useCallback(async () => {
    if (!inTauri) return;
    setErrorMsg(null);
    try {
      const view = await invokeTauri<DesktopStatusView>('probe_host_and_status');
      setStatusView(view);
      if (view.plan.backend !== 'unsupported') {
        setSelectedId(view.plan.backend);
      }
      setVmStatus(view.state.status);
      if (view.state.dashboardUrl) {
        setDashboardUrl(view.state.dashboardUrl);
      }
      if (view.hypervSwitches.length > 0) {
        setSwitchName((prev) =>
          view.hypervSwitches.includes(prev) ? prev : view.hypervSwitches[0]
        );
      }
    } catch (err) {
      setErrorMsg(`Gagal memindai host: ${String(err)}`);
    }
  }, [inTauri]);

  useEffect(() => {
    void refreshHostStatus();
  }, [refreshHostStatus]);

  const handleStart = async (dryRun: boolean) => {
    if (!inTauri) {
      setVmStatus('running');
      return;
    }
    setErrorMsg(null);
    setActionResult(null);
    setBusyMessage(
      dryRun
        ? 'Menyusun & memvalidasi skrip/konfigurasi VM (Dry-Run)...'
        : 'Menyiapkan image VM terverifikasi SHA-256 dan menyalakan appliance KideaOS...'
    );
    try {
      const res = await invokeTauri<DesktopActionResult>('start_appliance', {
        req: {
          backend: selectedId,
          switchName: switchName.trim() || 'External LAN',
          memoryMb,
          cpuCount,
          webPort: 8088,
          dryRun,
        },
      });
      setActionResult(res);
      if (!dryRun) {
        setVmStatus(res.state.status);
        setDashboardUrl(res.state.dashboardUrl);
        await refreshHostStatus();
      }
    } catch (err) {
      setErrorMsg(String(err));
    } finally {
      setBusyMessage(null);
    }
  };

  const handleStop = async (dryRun: boolean) => {
    if (!inTauri) {
      setVmStatus('stopped');
      return;
    }
    setErrorMsg(null);
    setActionResult(null);
    setBusyMessage(dryRun ? 'Menyiapkan simulasi hentikan VM...' : 'Menghentikan appliance VM...');
    try {
      const res = await invokeTauri<DesktopActionResult>('stop_appliance', { dryRun });
      setActionResult(res);
      if (!dryRun) {
        setVmStatus(res.state.status);
        await refreshHostStatus();
      }
    } catch (err) {
      setErrorMsg(String(err));
    } finally {
      setBusyMessage(null);
    }
  };

  const handleBackup = async (dryRun: boolean) => {
    if (!inTauri) return;
    setErrorMsg(null);
    setActionResult(null);
    setBusyMessage(
      dryRun
        ? 'Menyiapkan simulasi cadangan disk VM...'
        : 'Mencadangkan disk VM dan menghitung verifikasi SHA-256...'
    );
    try {
      const res = await invokeTauri<DesktopActionResult>('backup_appliance', { dryRun });
      setActionResult(res);
      if (!dryRun) {
        await refreshHostStatus();
      }
    } catch (err) {
      setErrorMsg(String(err));
    } finally {
      setBusyMessage(null);
    }
  };

  const handleOpenDashboard = async () => {
    if (!inTauri) {
      window.open(dashboardUrl, '_blank', 'noopener,noreferrer');
      return;
    }
    setErrorMsg(null);
    try {
      await invokeTauri<void>('open_dashboard', { url: dashboardUrl });
    } catch (err) {
      setErrorMsg(String(err));
    }
  };

  const activeLimitations =
    statusView && statusView.plan.backend === selectedId
      ? statusView.plan.limitations
      : profile.limitations;

  return (
    <main style={{ maxWidth: 900, margin: '0 auto', padding: '24px 20px' }}>
      <header style={{ marginBottom: 18, borderBottom: '1px solid rgba(148,163,184,0.2)', paddingBottom: 14, display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 12 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 22 }}>Kidea Desktop</h1>
          <p style={{ margin: '6px 0 0', color: '#94a3b8', fontSize: 14 }}>
            Jalankan KideaOS Linux sebagai <strong>server pribadi di PC/Mac</strong> (Windows Hyper-V, WSL2 Mode Ringan, macOS Apple Silicon & Intel).
          </p>
        </div>
        <span
          style={{
            padding: '4px 10px',
            borderRadius: 999,
            fontSize: 12,
            fontWeight: 600,
            whiteSpace: 'nowrap',
            background: inTauri ? 'rgba(14,165,233,0.16)' : 'rgba(245,158,11,0.16)',
            color: inTauri ? '#7dd3fc' : '#fde68a',
          }}
        >
          {inTauri && statusView
            ? `${statusView.probe.os}/${statusView.probe.arch} · ${statusView.plan.backend}`
            : inTauri
              ? 'Host Tauri Aktif'
              : 'Mode Pratinjau Browser'}
        </span>
      </header>

      <div style={{ marginBottom: 18, padding: 14, borderRadius: 10, background: 'rgba(245,158,11,0.12)', border: '1px solid rgba(245,158,11,0.4)', fontSize: 13, color: '#fde68a' }}>
        <strong>Catatan jujur mode VM:</strong> Kidea Desktop adalah <em>server pribadi di PC/Mac</em>, bukan pengganti NAS 24/7.
        Saat PC/Mac tidur atau mati, layanan KideaOS ikut berhenti. Panel S.M.A.R.T. dan RAID otomatis disembunyikan (<code>vm-desktop</code>).
      </div>

      {errorMsg && (
        <div style={{ marginBottom: 16, padding: 12, borderRadius: 10, background: 'rgba(239,68,68,0.14)', border: '1px solid rgba(248,113,113,0.45)', color: '#fecaca', fontSize: 13 }}>
          {errorMsg}
        </div>
      )}

      {busyMessage && (
        <div style={{ marginBottom: 16, padding: 12, borderRadius: 10, background: 'rgba(14,165,233,0.14)', border: '1px solid rgba(56,189,248,0.45)', color: '#bae6fd', fontSize: 13 }}>
          {busyMessage}
        </div>
      )}

      {actionResult && (
        <div style={{ marginBottom: 16, padding: 14, borderRadius: 10, background: 'rgba(34,197,94,0.14)', border: '1px solid rgba(74,222,128,0.45)', color: '#dcfce7', fontSize: 13 }}>
          <strong>{actionResult.dryRun ? 'Simulasi Rencana Lulus' : 'Aksi Host Berhasil'}:</strong> {actionResult.message}
          {actionResult.scriptPreview && (
            <pre style={{ margin: '10px 0 0', padding: 10, borderRadius: 8, background: '#020617', color: '#e2e8f0', overflowX: 'auto', fontSize: 12 }}>
              {actionResult.scriptPreview}
            </pre>
          )}
        </div>
      )}

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10 }}>
          <h2 style={{ margin: 0, fontSize: 16 }}>Backend Host Terdeteksi / Dipilih</h2>
          {inTauri && (
            <button
              type="button"
              onClick={() => void refreshHostStatus()}
              style={{ padding: '6px 12px', borderRadius: 8, border: '1px solid #334155', background: '#0f172a', color: '#e2e8f0', cursor: 'pointer', fontSize: 12 }}
            >
              Segarkan Status Host
            </button>
          )}
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
          {PROFILES.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => setSelectedId(p.id)}
              style={{
                textAlign: 'left',
                padding: 12,
                borderRadius: 10,
                cursor: 'pointer',
                background: p.id === selectedId ? 'rgba(14,165,233,0.16)' : 'rgba(15,23,42,0.7)',
                border: p.id === selectedId ? '1px solid #38bdf8' : '1px solid rgba(148,163,184,0.18)',
                color: '#f8fafc',
              }}
            >
              <div style={{ fontWeight: 600, fontSize: 14 }}>{p.title}</div>
              <div style={{ fontSize: 12, color: '#94a3b8', marginTop: 4 }}>{p.subtitle}</div>
            </button>
          ))}
        </div>
      </section>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 16 }}>Status & Konfigurasi Appliance VM</h2>
            <div style={{ fontSize: 12, color: '#94a3b8', marginTop: 4 }}>
              Image: <code>{profile.imageId}</code> · URL: <code>{dashboardUrl}</code> · SMB Port 445:{' '}
              <strong style={{ color: profile.smb445 ? '#86efac' : '#fca5a5' }}>
                {profile.smb445 ? 'Tersedia via IP VM' : 'Tidak tersedia (Web/WebDAV saja)'}
              </strong>
            </div>
          </div>
          <span
            style={{
              padding: '4px 10px',
              borderRadius: 999,
              fontSize: 12,
              fontWeight: 600,
              background: vmStatus === 'running' ? 'rgba(34,197,94,0.18)' : 'rgba(148,163,184,0.18)',
              color: vmStatus === 'running' ? '#86efac' : '#cbd5e1',
            }}
          >
            {vmStatus === 'running'
              ? 'Berjalan'
              : vmStatus === 'not-installed'
                ? 'Belum Terpasang'
                : 'Berhenti'}
          </span>
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr 1fr', gap: 10, marginBottom: 14 }}>
          {selectedId === 'windows-hyper-v' ? (
            <label style={{ fontSize: 13 }}>
              External Virtual Switch Hyper-V
              {statusView && statusView.hypervSwitches.length > 0 ? (
                <select
                  value={switchName}
                  onChange={(e) => setSwitchName(e.target.value)}
                  style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155' }}
                >
                  {statusView.hypervSwitches.map((sw) => (
                    <option key={sw} value={sw}>{sw}</option>
                  ))}
                </select>
              ) : (
                <input
                  value={switchName}
                  onChange={(e) => setSwitchName(e.target.value)}
                  placeholder="External LAN"
                  style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
                />
              )}
            </label>
          ) : (
            <div style={{ fontSize: 12, color: '#94a3b8', alignSelf: 'center' }}>
              Direktori state: <code>{statusView?.dataDir ?? 'KideaDesktop'}</code>
            </div>
          )}
          <label style={{ fontSize: 13 }}>
            RAM VM (MiB)
            <input
              type="number"
              min={1024}
              max={65536}
              step={512}
              value={memoryMb}
              onChange={(e) => setMemoryMb(Number(e.target.value) || 2048)}
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
          <label style={{ fontSize: 13 }}>
            vCPU
            <input
              type="number"
              min={1}
              max={16}
              value={cpuCount}
              onChange={(e) => setCpuCount(Number(e.target.value) || 2)}
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
        </div>

        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
          <button
            type="button"
            disabled={Boolean(busyMessage)}
            onClick={() => void handleStart(true)}
            style={{ padding: '9px 14px', borderRadius: 8, border: '1px solid #334155', fontWeight: 600, cursor: 'pointer', background: '#0f172a', color: '#e2e8f0' }}
          >
            Simulasi Rencana (Dry-Run)
          </button>
          {vmStatus === 'running' ? (
            <button
              type="button"
              disabled={Boolean(busyMessage)}
              onClick={() => void handleStop(false)}
              style={{ padding: '9px 16px', borderRadius: 8, border: 0, fontWeight: 600, cursor: 'pointer', background: '#dc2626', color: '#fff' }}
            >
              Hentikan VM
            </button>
          ) : (
            <button
              type="button"
              disabled={Boolean(busyMessage)}
              onClick={() => void handleStart(false)}
              style={{ padding: '9px 16px', borderRadius: 8, border: 0, fontWeight: 600, cursor: 'pointer', background: '#0284c7', color: '#fff' }}
            >
              Pasang / Nyalakan VM
            </button>
          )}
          <button
            type="button"
            disabled={vmStatus !== 'running' && inTauri}
            onClick={() => void handleOpenDashboard()}
            style={{ padding: '9px 16px', borderRadius: 8, border: '1px solid #334155', cursor: vmStatus === 'running' || !inTauri ? 'pointer' : 'not-allowed', background: '#0f172a', color: '#f8fafc' }}
          >
            Buka Dashboard & QR HP
          </button>
          <button
            type="button"
            disabled={Boolean(busyMessage) || !inTauri}
            onClick={() => void handleBackup(false)}
            style={{ padding: '9px 16px', borderRadius: 8, border: '1px solid #334155', cursor: inTauri ? 'pointer' : 'not-allowed', background: '#0f172a', color: '#f8fafc' }}
          >
            Cadangkan Disk VM (SHA-256)
          </button>
        </div>

        {statusView?.state.lastBackupSha256 && (
          <div style={{ marginTop: 12, fontSize: 12, color: '#94a3b8', fontFamily: 'monospace' }}>
            Cadangan terakhir ({statusView.state.lastBackupAt}): SHA-256 {statusView.state.lastBackupSha256}
          </div>
        )}

        <ul style={{ margin: '14px 0 0', paddingLeft: 18, color: '#cbd5e1', fontSize: 13 }}>
          {activeLimitations.map((item) => (
            <li key={item} style={{ marginBottom: 4 }}>{item}</li>
          ))}
        </ul>
      </section>
    </main>
  );
}
