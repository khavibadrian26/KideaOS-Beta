// SPDX-License-Identifier: Apache-2.0

import React, { useState } from 'react';

type BackendId = 'windows-hyper-v' | 'windows-wsl2-lite' | 'macos-apple-silicon-vz' | 'macos-intel-lima';

interface BackendProfile {
  id: BackendId;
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
  const [selectedId, setSelectedId] = useState<BackendId>('windows-hyper-v');
  const [vmState, setVmState] = useState<'stopped' | 'running'>('stopped');
  const profile = PROFILES.find((p) => p.id === selectedId) ?? PROFILES[0];

  return (
    <main style={{ maxWidth: 880, margin: '0 auto', padding: '24px 20px' }}>
      <header style={{ marginBottom: 18, borderBottom: '1px solid rgba(148,163,184,0.2)', paddingBottom: 14 }}>
        <h1 style={{ margin: 0, fontSize: 22 }}>Kidea Desktop</h1>
        <p style={{ margin: '6px 0 0', color: '#94a3b8', fontSize: 14 }}>
          Jalankan KideaOS Linux sebagai <strong>server pribadi di PC/Mac</strong> (Windows Hyper-V, WSL2 Mode Ringan, macOS Apple Silicon & Intel).
        </p>
      </header>

      <div style={{ marginBottom: 18, padding: 14, borderRadius: 10, background: 'rgba(245,158,11,0.12)', border: '1px solid rgba(245,158,11,0.4)', fontSize: 13, color: '#fde68a' }}>
        <strong>Catatan jujur mode VM:</strong> Kidea Desktop adalah <em>server pribadi di PC/Mac</em>, bukan pengganti NAS 24/7.
        Saat PC/Mac tidur atau mati, layanan KideaOS ikut berhenti. Panel S.M.A.R.T. dan RAID otomatis disembunyikan (<code>vm-desktop</code>).
      </div>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <h2 style={{ margin: '0 0 10px', fontSize: 16 }}>Backend Host Terdeteksi / Dipilih</h2>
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
            <h2 style={{ margin: 0, fontSize: 16 }}>Status Appliance VM</h2>
            <div style={{ fontSize: 12, color: '#94a3b8', marginTop: 4 }}>
              Image: <code>{profile.imageId}</code> · SMB Port 445:{' '}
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
              background: vmState === 'running' ? 'rgba(34,197,94,0.18)' : 'rgba(148,163,184,0.18)',
              color: vmState === 'running' ? '#86efac' : '#cbd5e1',
            }}
          >
            {vmState === 'running' ? 'Berjalan' : 'Berhenti'}
          </span>
        </div>

        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
          <button
            type="button"
            onClick={() => setVmState(vmState === 'running' ? 'stopped' : 'running')}
            style={{ padding: '9px 16px', borderRadius: 8, border: 0, fontWeight: 600, cursor: 'pointer', background: '#0284c7', color: '#fff' }}
          >
            {vmState === 'running' ? 'Hentikan VM' : 'Nyalakan VM'}
          </button>
          <button
            type="button"
            disabled={vmState !== 'running'}
            style={{ padding: '9px 16px', borderRadius: 8, border: '1px solid #334155', cursor: vmState === 'running' ? 'pointer' : 'not-allowed', background: '#0f172a', color: '#f8fafc' }}
          >
            Buka Dashboard & QR HP
          </button>
          <button
            type="button"
            style={{ padding: '9px 16px', borderRadius: 8, border: '1px solid #334155', cursor: 'pointer', background: '#0f172a', color: '#f8fafc' }}
          >
            Cadangkan Disk VM (SHA-256)
          </button>
        </div>

        <ul style={{ margin: '14px 0 0', paddingLeft: 18, color: '#cbd5e1', fontSize: 13 }}>
          {profile.limitations.map((item) => (
            <li key={item} style={{ marginBottom: 4 }}>{item}</li>
          ))}
        </ul>
      </section>
    </main>
  );
}
