// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';

interface ImageChoice {
  id: string;
  name: string;
  board: string;
  arch: 'amd64' | 'arm64';
  format: string;
  recommendedMedia: string;
}

interface RemovableDevice {
  path: string;
  model: string;
  sizeGB: number;
  bus: 'usb' | 'sd';
}

const DEFAULT_IMAGES: ImageChoice[] = [
  {
    id: 'x86_64-hybrid-iso',
    name: 'KideaOS Installer ISO (x86_64 UEFI + BIOS)',
    board: 'Mini PC / Server x86_64',
    arch: 'amd64',
    format: 'iso-hybrid',
    recommendedMedia: 'Flashdisk USB min. 2 GB',
  },
  {
    id: 'rpi4-rpi5-arm64',
    name: 'KideaOS Raspberry Pi 4 & 5 (ARM64)',
    board: 'Raspberry Pi 4 / 5',
    arch: 'arm64',
    format: 'img.xz',
    recommendedMedia: 'SSD USB 3.0 (disarankan) atau microSD A2 min. 16 GB',
  },
  {
    id: 'rk3588-orangepi5-arm64',
    name: 'KideaOS Orange Pi 5 (RK3588S ARM64)',
    board: 'Orange Pi 5',
    arch: 'arm64',
    format: 'img.xz',
    recommendedMedia: 'SSD NVMe M.2 / eMMC atau microSD A2 min. 16 GB',
  },
  {
    id: 'arm64-uefi-iso',
    name: 'KideaOS Installer ISO (ARM64 UEFI Generik)',
    board: 'Server / VM ARM64 UEFI',
    arch: 'arm64',
    format: 'iso-uefi',
    recommendedMedia: 'Flashdisk USB min. 2 GB',
  },
];

export default function App() {
  const [selectedImageId, setSelectedImageId] = useState(DEFAULT_IMAGES[0].id);
  const [devices] = useState<RemovableDevice[]>([]);
  const [selectedDevicePath, setSelectedDevicePath] = useState('');
  const [hostname, setHostname] = useState('kidea-nas');
  const [timezone, setTimezone] = useState('Asia/Jakarta');
  const [wifiSsid, setWifiSsid] = useState('');
  const [wifiPassword, setWifiPassword] = useState('');
  const [confirmErase, setConfirmErase] = useState(false);
  const [confirmTyped, setConfirmTyped] = useState('');

  const selectedImage = useMemo(
    () => DEFAULT_IMAGES.find((img) => img.id === selectedImageId) ?? DEFAULT_IMAGES[0],
    [selectedImageId]
  );
  const selectedDevice = useMemo(
    () => devices.find((d) => d.path === selectedDevicePath) ?? null,
    [devices, selectedDevicePath]
  );

  const canWrite =
    Boolean(selectedDevice) &&
    confirmErase &&
    confirmTyped.trim().toUpperCase() === 'HAPUS';

  return (
    <main style={{ maxWidth: 860, margin: '0 auto', padding: '24px 20px' }}>
      <header style={{ marginBottom: 20, borderBottom: '1px solid rgba(148,163,184,0.2)', paddingBottom: 14 }}>
        <h1 style={{ margin: 0, fontSize: 22 }}>Kidea Imager</h1>
        <p style={{ margin: '6px 0 0', color: '#94a3b8', fontSize: 14 }}>
          Tulis image resmi KideaOS dari <code>images.json</code> dengan verifikasi SHA-256 baca ulang.
          Disk sistem host disembunyikan dan diblokir secara keras di backend Rust.
        </p>
      </header>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <h2 style={{ margin: '0 0 10px', fontSize: 16 }}>1. Pilih Target & Image KideaOS</h2>
        <div style={{ display: 'grid', gap: 8 }}>
          {DEFAULT_IMAGES.map((img) => (
            <label
              key={img.id}
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                gap: 12,
                padding: 10,
                borderRadius: 8,
                cursor: 'pointer',
                background: img.id === selectedImageId ? 'rgba(14,165,233,0.16)' : 'rgba(15,23,42,0.7)',
                border: img.id === selectedImageId ? '1px solid #38bdf8' : '1px solid rgba(148,163,184,0.18)',
              }}
            >
              <span>
                <input
                  type="radio"
                  name="kidea-image"
                  checked={img.id === selectedImageId}
                  onChange={() => setSelectedImageId(img.id)}
                  style={{ marginRight: 8 }}
                />
                <strong>{img.name}</strong>
                <div style={{ marginLeft: 22, fontSize: 12, color: '#94a3b8' }}>
                  {img.board} · {img.recommendedMedia}
                </div>
              </span>
              <span style={{ fontSize: 12, color: '#7dd3fc', alignSelf: 'center' }}>{img.arch}</span>
            </label>
          ))}
        </div>
      </section>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <h2 style={{ margin: '0 0 8px', fontSize: 16 }}>2. Pilih Media Removable (USB / SD / SSD USB)</h2>
        {devices.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: '#94a3b8' }}>
            Sambungkan USB flash drive, kartu microSD, atau enclosure SSD USB. Disk sistem host (OS/EFI/swap) tidak pernah ditawarkan.
          </p>
        ) : (
          <select
            value={selectedDevicePath}
            onChange={(e) => setSelectedDevicePath(e.target.value)}
            style={{ width: '100%', padding: 10, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155' }}
          >
            <option value="">-- Pilih media removable --</option>
            {devices.map((d) => (
              <option key={d.path} value={d.path}>
                {d.model} ({d.sizeGB} GB · {d.bus.toUpperCase()}) — {d.path}
              </option>
            ))}
          </select>
        )}
      </section>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <h2 style={{ margin: '0 0 10px', fontSize: 16 }}>3. Konfigurasi Awal Opsional (kidea-firstboot.json)</h2>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
          <label style={{ fontSize: 13 }}>
            Hostname
            <input
              value={hostname}
              onChange={(e) => setHostname(e.target.value)}
              placeholder="kidea-nas"
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
          <label style={{ fontSize: 13 }}>
            Zona Waktu IANA
            <input
              value={timezone}
              onChange={(e) => setTimezone(e.target.value)}
              placeholder="Asia/Jakarta"
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
          <label style={{ fontSize: 13 }}>
            SSID Wi-Fi (opsional)
            <input
              value={wifiSsid}
              onChange={(e) => setWifiSsid(e.target.value)}
              placeholder="Kosongkan jika pakai kabel LAN"
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
          <label style={{ fontSize: 13 }}>
            Kata Sandi Wi-Fi (dihapus otomatis usai boot pertama)
            <input
              type="password"
              value={wifiPassword}
              onChange={(e) => setWifiPassword(e.target.value)}
              placeholder="Minimal 8 karakter"
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
        </div>
      </section>

      <section style={{ padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(248,113,113,0.35)' }}>
        <h2 style={{ margin: '0 0 8px', fontSize: 16, color: '#fca5a5' }}>4. Konfirmasi Ganda Sebelum Menulis</h2>
        <p style={{ margin: '0 0 10px', fontSize: 13, color: '#cbd5e1' }}>
          Image terpilih: <strong>{selectedImage.name}</strong>. Seluruh data pada media removable yang dipilih akan dihapus permanen.
        </p>
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 13, marginBottom: 10 }}>
          <input type="checkbox" checked={confirmErase} onChange={(e) => setConfirmErase(e.target.checked)} />
          Saya memastikan media tujuan adalah media eksternal/removable dan data di dalamnya boleh dihapus.
        </label>
        <div style={{ display: 'flex', gap: 10, alignItems: 'center' }}>
          <input
            value={confirmTyped}
            onChange={(e) => setConfirmTyped(e.target.value)}
            placeholder="Ketik HAPUS untuk mengaktifkan tombol tulis"
            style={{ flex: 1, padding: 9, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155' }}
          />
          <button
            type="button"
            disabled={!canWrite}
            style={{
              padding: '10px 18px',
              borderRadius: 8,
              border: 0,
              fontWeight: 600,
              cursor: canWrite ? 'pointer' : 'not-allowed',
              background: canWrite ? '#0284c7' : '#334155',
              color: '#f8fafc',
            }}
          >
            Tulis & Verifikasi SHA-256
          </button>
        </div>
      </section>
    </main>
  );
}
