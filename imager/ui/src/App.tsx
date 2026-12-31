// SPDX-License-Identifier: Apache-2.0

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { invokeTauri, isTauriRuntime } from './tauri';

interface ImageEntry {
  id: string;
  name: string;
  board: string;
  arch: string;
  kind: string;
  format: string;
  tier: string;
  url: string;
  sizeBytes: number;
  sha256: string;
  extractSizeBytes?: number;
  extractSha256?: string;
  version: string;
  commit: string;
  recommendedMedia?: string;
  notes?: string;
}

interface ImagesManifest {
  schemaVersion: number;
  product: string;
  version: string;
  commit: string;
  builtAt: string;
  images: ImageEntry[];
}

interface DeviceCandidate {
  path: string;
  model: string;
  serial: string;
  sizeBytes: number;
  bus: string;
  removable: boolean;
  readOnly: boolean;
  isSystemDisk: boolean;
  isBootDisk: boolean;
  hasSwapOrPagefile: boolean;
  mountPoints: string[];
}

interface FirstbootConfig {
  schemaVersion: number;
  hostname?: string;
  timezone?: string;
  sshAuthorizedKeys?: string[];
  wifiSsid?: string;
  wifiPassword?: string;
  wifiCountry?: string;
}

interface WriteJobResponse {
  ok: boolean;
  dryRun: boolean;
  bytesWritten: number;
  readbackSha256: string;
  firstbootValidated: boolean;
  firstbootWritten: boolean;
  message: string;
}

const FALLBACK_IMAGES: ImageEntry[] = [
  {
    id: 'x86_64-hybrid-iso',
    name: 'KideaOS Installer ISO (x86_64 UEFI + BIOS)',
    board: 'Mini PC / Server x86_64',
    arch: 'amd64',
    kind: 'iso',
    format: 'iso-hybrid',
    tier: 'tier-1',
    url: 'https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/KIDEA-OS-0.5.0-beta.1-39b12fc78cfd-amd64.iso',
    sizeBytes: 803536896,
    sha256: '',
    version: '0.5.0-beta.1',
    commit: '98aa677970d4',
    recommendedMedia: 'Flashdisk USB min. 2 GB',
  },
  {
    id: 'rpi4-rpi5-arm64',
    name: 'KideaOS Raspberry Pi 4 & 5 (ARM64)',
    board: 'Raspberry Pi 4 / 5',
    arch: 'arm64',
    kind: 'disk-image',
    format: 'img.xz',
    tier: 'tier-1',
    url: 'https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/KIDEA-OS-0.5.0-beta.1-90c9cdc9f021-rpi-arm64.img.xz',
    sizeBytes: 630308220,
    sha256: '',
    version: '0.5.0-beta.1',
    commit: '98aa677970d4',
    recommendedMedia: 'SSD USB 3.0 (disarankan) atau microSD A2 min. 16 GB',
  },
  {
    id: 'rk3588-orangepi5-arm64',
    name: 'KideaOS Orange Pi 5 (RK3588S ARM64)',
    board: 'Orange Pi 5',
    arch: 'arm64',
    kind: 'disk-image',
    format: 'img.xz',
    tier: 'tier-1',
    url: 'https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/KIDEA-OS-0.5.0-beta.1-90c9cdc9f021-rk3588-orangepi5-arm64.img.xz',
    sizeBytes: 417246248,
    sha256: '',
    version: '0.5.0-beta.1',
    commit: '98aa677970d4',
    recommendedMedia: 'SSD NVMe M.2 / eMMC atau microSD A2 min. 16 GB',
  },
  {
    id: 'rk3588-rock-5b-arm64',
    name: 'KideaOS Radxa Rock 5B (RK3588 ARM64)',
    board: 'Radxa Rock 5B',
    arch: 'arm64',
    kind: 'disk-image',
    format: 'img.xz',
    tier: 'tier-1',
    url: 'https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/KIDEA-OS-0.5.0-beta.1-90c9cdc9f021-rk3588-rock-5b-arm64.img.xz',
    sizeBytes: 411038720,
    sha256: '',
    version: '0.5.0-beta.1',
    commit: '98aa677970d4',
    recommendedMedia: 'SSD NVMe M.2 / eMMC atau microSD A2 min. 16 GB',
  },
  {
    id: 'arm64-uefi-iso',
    name: 'KideaOS Installer ISO (ARM64 UEFI Generik)',
    board: 'Server / VM ARM64 UEFI',
    arch: 'arm64',
    kind: 'iso',
    format: 'iso-uefi',
    tier: 'tier-1',
    url: 'https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/KIDEA-OS-0.5.0-beta.1-90c9cdc9f021-arm64.iso',
    sizeBytes: 744816640,
    sha256: '',
    version: '0.5.0-beta.1',
    commit: '98aa677970d4',
    recommendedMedia: 'Flashdisk USB min. 2 GB',
  },
];

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx += 1;
  }
  return `${val.toFixed(val >= 100 ? 0 : 1)} ${units[idx]}`;
}

export default function App() {
  const inTauri = isTauriRuntime();
  const [manifestMeta, setManifestMeta] = useState<{ version: string; commit: string } | null>(null);
  const [images, setImages] = useState<ImageEntry[]>(FALLBACK_IMAGES);
  const [selectedImageId, setSelectedImageId] = useState<string>(FALLBACK_IMAGES[0].id);
  const [devices, setDevices] = useState<DeviceCandidate[]>([]);
  const [selectedDevicePath, setSelectedDevicePath] = useState('');
  const [hostname, setHostname] = useState('kidea-nas');
  const [timezone, setTimezone] = useState('Asia/Jakarta');
  const [sshKey, setSshKey] = useState('');
  const [wifiSsid, setWifiSsid] = useState('');
  const [wifiPassword, setWifiPassword] = useState('');
  const [confirmErase, setConfirmErase] = useState(false);
  const [confirmTyped, setConfirmTyped] = useState('');
  const [loadingManifest, setLoadingManifest] = useState(false);
  const [loadingDevices, setLoadingDevices] = useState(false);
  const [busyMessage, setBusyMessage] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [result, setResult] = useState<WriteJobResponse | null>(null);

  const selectedImage = useMemo(
    () => images.find((img) => img.id === selectedImageId) ?? images[0],
    [images, selectedImageId]
  );
  const selectedDevice = useMemo(
    () => devices.find((d) => d.path === selectedDevicePath) ?? null,
    [devices, selectedDevicePath]
  );

  const refreshManifest = useCallback(async () => {
    if (!inTauri) return;
    setLoadingManifest(true);
    setErrorMsg(null);
    try {
      const m = await invokeTauri<ImagesManifest>('fetch_manifest', { url: null });
      const flashable = m.images.filter((i) => i.kind === 'iso' || i.kind === 'disk-image');
      if (flashable.length > 0) {
        setImages(flashable);
        setManifestMeta({ version: m.version, commit: m.commit });
        setSelectedImageId((prev) =>
          flashable.some((f) => f.id === prev) ? prev : flashable[0].id
        );
      }
    } catch (err) {
      setErrorMsg(`Gagal memuat images.json resmi: ${String(err)}`);
    } finally {
      setLoadingManifest(false);
    }
  }, [inTauri]);

  const refreshDevices = useCallback(async () => {
    if (!inTauri) return;
    setLoadingDevices(true);
    setErrorMsg(null);
    try {
      const reqBytes = selectedImage?.extractSizeBytes ?? selectedImage?.sizeBytes ?? null;
      const list = await invokeTauri<DeviceCandidate[]>('list_removable_devices', {
        requiredBytes: reqBytes,
      });
      setDevices(list);
      setSelectedDevicePath((prev) => (list.some((d) => d.path === prev) ? prev : ''));
    } catch (err) {
      setErrorMsg(`Gagal memindai perangkat removable: ${String(err)}`);
    } finally {
      setLoadingDevices(false);
    }
  }, [inTauri, selectedImage]);

  useEffect(() => {
    void refreshManifest();
    void refreshDevices();
  }, [refreshManifest, refreshDevices]);

  const buildOptionalFirstboot = (): FirstbootConfig | null => {
    const h = hostname.trim();
    const tz = timezone.trim();
    const key = sshKey.trim();
    const ssid = wifiSsid.trim();
    const pass = wifiPassword;
    if (!h && !tz && !key && !ssid) return null;
    return {
      schemaVersion: 1,
      hostname: h || undefined,
      timezone: tz || undefined,
      sshAuthorizedKeys: key ? [key] : [],
      wifiSsid: ssid || undefined,
      wifiPassword: ssid ? pass : undefined,
      wifiCountry: ssid ? 'ID' : undefined,
    };
  };

  const handleExportFirstboot = async () => {
    setErrorMsg(null);
    const cfg = buildOptionalFirstboot();
    if (!cfg) {
      setErrorMsg('Isi minimal hostname, zona waktu, SSH key, atau SSID Wi-Fi untuk membuat kidea-firstboot.json.');
      return;
    }
    try {
      const jsonText = inTauri
        ? await invokeTauri<string>('build_firstboot_json', { cfg })
        : JSON.stringify(cfg, null, 2);
      const blob = new Blob([jsonText], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'kidea-firstboot.json';
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setErrorMsg(`Validasi kidea-firstboot.json gagal: ${String(err)}`);
    }
  };

  const runFlash = async (dryRun: boolean) => {
    if (!selectedDevice || !selectedImage) return;
    setErrorMsg(null);
    setResult(null);
    setBusyMessage(
      dryRun
        ? 'Menjalankan simulasi aman (validasi 5 pagar disk sistem & identitas perangkat)...'
        : 'Mengunduh image, memverifikasi SHA-256 sumber, meminta izin administrator, lalu menulis & membaca ulang SHA-256...'
    );
    try {
      const resp = await invokeTauri<WriteJobResponse>('flash_image', {
        entry: selectedImage,
        target: {
          path: selectedDevice.path,
          model: selectedDevice.model,
          serial: selectedDevice.serial,
          sizeBytes: selectedDevice.sizeBytes,
        },
        firstboot: buildOptionalFirstboot(),
        dryRun,
      });
      setResult(resp);
    } catch (err) {
      setErrorMsg(String(err));
    } finally {
      setBusyMessage(null);
    }
  };

  const canDryRun = inTauri && Boolean(selectedDevice) && !busyMessage;
  const canWrite =
    inTauri &&
    Boolean(selectedDevice) &&
    Boolean(selectedImage?.sha256) &&
    confirmErase &&
    confirmTyped.trim().toUpperCase() === 'HAPUS' &&
    !busyMessage;

  return (
    <main style={{ maxWidth: 880, margin: '0 auto', padding: '24px 20px' }}>
      <header style={{ marginBottom: 20, borderBottom: '1px solid rgba(148,163,184,0.2)', paddingBottom: 14, display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 12 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 22 }}>Kidea Imager</h1>
          <p style={{ margin: '6px 0 0', color: '#94a3b8', fontSize: 14 }}>
            Tulis image resmi KideaOS dari <code>images.json</code> dengan verifikasi SHA-256 baca ulang.
            Disk sistem host disembunyikan dan diblokir secara keras di backend Rust.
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
          {inTauri
            ? manifestMeta
              ? `v${manifestMeta.version} · ${manifestMeta.commit.slice(0, 8)}`
              : 'Host Tauri Aktif'
            : 'Mode Pratinjau Browser'}
        </span>
      </header>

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

      {result && (
        <div style={{ marginBottom: 16, padding: 14, borderRadius: 10, background: 'rgba(34,197,94,0.14)', border: '1px solid rgba(74,222,128,0.45)', color: '#dcfce7', fontSize: 13 }}>
          <strong>{result.dryRun ? 'Simulasi Aman Lulus' : 'Penulisan & Verifikasi Lulus'}:</strong> {result.message}
          <div style={{ marginTop: 6, fontFamily: 'monospace', fontSize: 12, color: '#bbf7d0' }}>
            Tertulis: {formatBytes(result.bytesWritten)} · Readback SHA-256: {result.readbackSha256 || '—'}
          </div>
        </div>
      )}

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10 }}>
          <h2 style={{ margin: 0, fontSize: 16 }}>1. Pilih Target & Image KideaOS</h2>
          {inTauri && (
            <button
              type="button"
              onClick={() => void refreshManifest()}
              disabled={loadingManifest}
              style={{ padding: '6px 12px', borderRadius: 8, border: '1px solid #334155', background: '#0f172a', color: '#e2e8f0', cursor: 'pointer', fontSize: 12 }}
            >
              {loadingManifest ? 'Memuat...' : 'Muat Ulang Manifest'}
            </button>
          )}
        </div>
        <div style={{ display: 'grid', gap: 8 }}>
          {images.map((img) => (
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
                  {img.board} · {formatBytes(img.sizeBytes)}
                  {img.recommendedMedia ? ` · ${img.recommendedMedia}` : ''}
                </div>
              </span>
              <span style={{ fontSize: 12, color: '#7dd3fc', alignSelf: 'center', whiteSpace: 'nowrap' }}>
                {img.arch} · {img.format}
              </span>
            </label>
          ))}
        </div>
      </section>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 8 }}>
          <h2 style={{ margin: 0, fontSize: 16 }}>2. Pilih Media Removable (USB / SD / SSD USB)</h2>
          {inTauri && (
            <button
              type="button"
              onClick={() => void refreshDevices()}
              disabled={loadingDevices}
              style={{ padding: '6px 12px', borderRadius: 8, border: '1px solid #334155', background: '#0f172a', color: '#e2e8f0', cursor: 'pointer', fontSize: 12 }}
            >
              {loadingDevices ? 'Memindai...' : 'Segarkan USB'}
            </button>
          )}
        </div>
        {devices.length === 0 ? (
          <p style={{ margin: 0, fontSize: 13, color: '#94a3b8' }}>
            Sambungkan USB flash drive, kartu microSD, atau enclosure SSD USB lalu klik <strong>Segarkan USB</strong>.
            Disk sistem host (OS/EFI/swap) tidak pernah ditawarkan.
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
                {d.model} ({formatBytes(d.sizeBytes)} · {d.bus.toUpperCase()}) — {d.path}
              </option>
            ))}
          </select>
        )}
      </section>

      <section style={{ marginBottom: 18, padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(148,163,184,0.2)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10 }}>
          <h2 style={{ margin: 0, fontSize: 16 }}>3. Konfigurasi Awal Opsional (kidea-firstboot.json)</h2>
          <button
            type="button"
            onClick={() => void handleExportFirstboot()}
            style={{ padding: '6px 12px', borderRadius: 8, border: '1px solid #334155', background: '#0f172a', color: '#e2e8f0', cursor: 'pointer', fontSize: 12 }}
          >
            Unduh kidea-firstboot.json
          </button>
        </div>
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
          <label style={{ fontSize: 13, gridColumn: '1 / -1' }}>
            Kunci Publik SSH (opsional, mis. ssh-ed25519 ...)
            <input
              value={sshKey}
              onChange={(e) => setSshKey(e.target.value)}
              placeholder="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA..."
              style={{ display: 'block', width: '100%', marginTop: 4, padding: 8, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155', boxSizing: 'border-box' }}
            />
          </label>
        </div>
      </section>

      <section style={{ padding: 16, borderRadius: 12, background: '#111827', border: '1px solid rgba(248,113,113,0.35)' }}>
        <h2 style={{ margin: '0 0 8px', fontSize: 16, color: '#fca5a5' }}>4. Konfirmasi Ganda Sebelum Menulis</h2>
        <p style={{ margin: '0 0 10px', fontSize: 13, color: '#cbd5e1' }}>
          Image terpilih: <strong>{selectedImage?.name}</strong>. Seluruh data pada media removable yang dipilih akan dihapus permanen.
        </p>
        <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 13, marginBottom: 10 }}>
          <input type="checkbox" checked={confirmErase} onChange={(e) => setConfirmErase(e.target.checked)} />
          Saya memastikan media tujuan adalah media eksternal/removable dan data di dalamnya boleh dihapus.
        </label>
        <div style={{ display: 'flex', gap: 10, alignItems: 'center', flexWrap: 'wrap' }}>
          <input
            value={confirmTyped}
            onChange={(e) => setConfirmTyped(e.target.value)}
            placeholder="Ketik HAPUS untuk mengaktifkan tombol tulis"
            style={{ flex: 1, minWidth: 220, padding: 9, borderRadius: 8, background: '#0f172a', color: '#f8fafc', border: '1px solid #334155' }}
          />
          <button
            type="button"
            disabled={!canDryRun}
            onClick={() => void runFlash(true)}
            style={{
              padding: '10px 14px',
              borderRadius: 8,
              border: '1px solid #334155',
              fontWeight: 600,
              cursor: canDryRun ? 'pointer' : 'not-allowed',
              background: '#0f172a',
              color: canDryRun ? '#e2e8f0' : '#64748b',
            }}
          >
            Simulasi Aman (Dry-Run)
          </button>
          <button
            type="button"
            disabled={!canWrite}
            onClick={() => void runFlash(false)}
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
