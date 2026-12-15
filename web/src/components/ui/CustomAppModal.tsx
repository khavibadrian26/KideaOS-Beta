// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';
import { Code2, Plus, Rocket, Sliders, Trash2, X } from 'lucide-react';
import { api } from '../../api';
import type { AppItem, AppJobEvent, CustomAppRequest } from '../../types';
import { AppInstallProgress } from './AppInstallProgress';

interface CustomAppModalProps {
  open: boolean;
  appDataDir: string;
  dockerAvailable: boolean;
  onClose: () => void;
  onDeployed: (jobId: string, app: AppItem) => void;
  activeJob?: { event: AppJobEvent | null; lines: string[] } | null;
}

const STARTER_CUSTOM_YAML = `name: aplikasi-saya
services:
  aplikasi-saya:
    image: nginx:alpine
    restart: unless-stopped
    ports:
      - "8190:80/tcp"
    volumes:
      - /DATA/AppData/aplikasi-saya/html:/usr/share/nginx/html
x-kidea:
  main: aplikasi-saya
  title: Aplikasi Saya
  category: Custom
  tagline: Layanan kontainer mandiri KideaOS
  port_map: "8190"
  index: /
  scheme: http
`;

function slugifyId(val: string): string {
  return val
    .toLowerCase()
    .trim()
    .replace(/[_\s.]+/g, '-')
    .replace(/[^a-z0-9-]/g, '')
    .replace(/-+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 63);
}

export const CustomAppModal: React.FC<CustomAppModalProps> = ({
  open,
  appDataDir,
  dockerAvailable,
  onClose,
  onDeployed,
  activeJob,
}) => {
  const [mode, setMode] = useState<'form' | 'yaml'>('form');
  const [name, setName] = useState('');
  const [id, setId] = useState('');
  const [idEdited, setIdEdited] = useState(false);
  const [image, setImage] = useState('');
  const [category, setCategory] = useState('Custom');
  const [tagline, setTagline] = useState('');
  const [restartPolicy, setRestartPolicy] = useState('unless-stopped');
  const [autoResolvePorts, setAutoResolvePorts] = useState(true);
  const [ports, setPorts] = useState<{ hostPort: string; containerPort: string; protocol: 'tcp' | 'udp' }[]>([
    { hostPort: '8190', containerPort: '80', protocol: 'tcp' },
  ]);
  const [volumes, setVolumes] = useState<{ hostPath: string; containerPath: string; mode: 'rw' | 'ro' }[]>([
    { hostPath: '', containerPath: '/data', mode: 'rw' },
  ]);
  const [envs, setEnvs] = useState<{ key: string; value: string }[]>([]);
  const [composeYaml, setComposeYaml] = useState(STARTER_CUSTOM_YAML);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError(null);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !submitting) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, submitting, onClose]);

  if (!open) return null;

  const handleNameChange = (nextName: string) => {
    setName(nextName);
    if (!idEdited) {
      setId(slugifyId(nextName));
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const payload: CustomAppRequest =
        mode === 'yaml'
          ? {
              id: id.trim() || undefined,
              name: name.trim() || id.trim() || 'Aplikasi Kustom',
              composeYaml,
              autoResolvePorts,
            }
          : {
              id: id.trim() || slugifyId(name),
              name: name.trim(),
              image: image.trim(),
              category: category.trim() || 'Custom',
              tagline: tagline.trim() || undefined,
              restartPolicy,
              autoResolvePorts,
              ports: ports
                .map((p) => {
                  const hp = Number(p.hostPort);
                  if (!p.containerPort.trim() && (!Number.isInteger(hp) || hp <= 0)) return null;
                  return {
                    hostPort: Number.isInteger(hp) && hp > 0 ? hp : 0,
                    containerPort: p.containerPort.trim() || String(hp),
                    protocol: p.protocol,
                  };
                })
                .filter((x): x is NonNullable<typeof x> => Boolean(x)),
              volumes: volumes
                .filter((v) => v.containerPath.trim())
                .map((v) => ({
                  hostPath: v.hostPath.trim(),
                  containerPath: v.containerPath.trim(),
                  mode: v.mode,
                })),
              env: Object.fromEntries(
                envs.filter((ev) => ev.key.trim()).map((ev) => [ev.key.trim(), ev.value])
              ),
            };

      const res = await api.deployCustomApp(payload);
      onDeployed(res.jobId, res.app);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal memasang aplikasi kustom.');
    } finally {
      setSubmitting(false);
    }
  };

  const isRunning = activeJob?.event?.status === 'running';
  const busy = submitting || Boolean(isRunning);

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-3 sm:p-4"
      onClick={() => !busy && onClose()}
      role="dialog"
      aria-modal="true"
      aria-labelledby="custom-app-title"
    >
      <div
        className="kidea-glass-dialog w-full max-w-2xl max-h-[90dvh] flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="px-5 py-4 border-b border-[var(--border-subtle)] flex items-center justify-between gap-3">
          <div>
            <h2 id="custom-app-title" className="text-base font-medium text-[var(--text-primary)]">
              Pasang Aplikasi Kustom
            </h2>
            <p className="kidea-caption mt-0.5">
              Deploy image Docker atau konfigurasi docker-compose.yml mandiri ke {appDataDir || '/DATA/AppData'}
            </p>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="w-8 h-8 grid place-items-center rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            aria-label="Tutup dialog"
          >
            <X className="w-4 h-4" strokeWidth={1.5} />
          </button>
        </div>

        <div className="px-5 pt-3 border-b border-[var(--border-subtle)] flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setMode('form')}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 mb-2.5 rounded-lg text-xs font-medium ${
              mode === 'form'
                ? 'kidea-tab-active'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
            }`}
          >
            <Sliders className="w-3.5 h-3.5" strokeWidth={1.5} />
            <span>Form Sederhana</span>
          </button>
          <button
            type="button"
            onClick={() => setMode('yaml')}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 mb-2.5 rounded-lg text-xs font-medium ${
              mode === 'yaml'
                ? 'kidea-tab-active'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
            }`}
          >
            <Code2 className="w-3.5 h-3.5" strokeWidth={1.5} />
            <span>Compose YAML</span>
          </button>
        </div>

        <form onSubmit={handleSubmit} className="flex-1 overflow-y-auto p-5 space-y-4 text-xs">
          {error && (
            <div
              role="alert"
              className="rounded-xl border border-[var(--status-danger)]/45 bg-[var(--status-danger-bg)] px-3.5 py-2.5 text-[var(--status-danger)]"
            >
              {error}
            </div>
          )}

          {activeJob?.event && (
            <AppInstallProgress event={activeJob.event} lines={activeJob.lines} />
          )}

          {mode === 'form' ? (
            <>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">Nama Aplikasi</span>
                  <input
                    required
                    value={name}
                    onChange={(e) => handleNameChange(e.target.value)}
                    placeholder="Contoh: Portainer CE"
                    className="kidea-input w-full px-3 py-2 text-xs"
                  />
                </label>

                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">ID Stack (unik)</span>
                  <input
                    required
                    value={id}
                    onChange={(e) => {
                      setIdEdited(true);
                      setId(slugifyId(e.target.value));
                    }}
                    placeholder="portainer-ce"
                    className="kidea-input w-full px-3 py-2 text-xs font-mono"
                  />
                </label>

                <label className="block space-y-1 sm:col-span-2">
                  <span className="text-[var(--text-secondary)]">Image Docker</span>
                  <input
                    required
                    value={image}
                    onChange={(e) => setImage(e.target.value)}
                    placeholder="Contoh: portainer/portainer-ce:lts"
                    className="kidea-input w-full px-3 py-2 text-xs font-mono"
                  />
                </label>

                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">Kategori</span>
                  <input
                    value={category}
                    onChange={(e) => setCategory(e.target.value)}
                    className="kidea-input w-full px-3 py-2 text-xs"
                  />
                </label>

                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">Kebijakan Restart</span>
                  <select
                    value={restartPolicy}
                    onChange={(e) => setRestartPolicy(e.target.value)}
                    className="kidea-input w-full px-3 py-2 text-xs"
                  >
                    <option value="unless-stopped">unless-stopped</option>
                    <option value="always">always</option>
                    <option value="on-failure">on-failure</option>
                    <option value="no">no</option>
                  </select>
                </label>

                <label className="block space-y-1 sm:col-span-2">
                  <span className="text-[var(--text-secondary)]">Ringkasan Singkat (opsional)</span>
                  <input
                    value={tagline}
                    onChange={(e) => setTagline(e.target.value)}
                    placeholder="Deskripsi singkat aplikasi"
                    className="kidea-input w-full px-3 py-2 text-xs"
                  />
                </label>
              </div>

              {/* Ports */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="font-medium text-[var(--text-primary)]">Port Jaringan</span>
                  <button
                    type="button"
                    onClick={() => setPorts((p) => [...p, { hostPort: '', containerPort: '', protocol: 'tcp' }])}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Plus className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>Tambah Port</span>
                  </button>
                </div>
                {ports.map((p, idx) => (
                  <div key={idx} className="grid grid-cols-[1fr_1fr_80px_32px] gap-2 items-center">
                    <input
                      type="number"
                      min={1}
                      max={65535}
                      value={p.hostPort}
                      onChange={(e) =>
                        setPorts((prev) => prev.map((x, i) => (i === idx ? { ...x, hostPort: e.target.value } : x)))
                      }
                      placeholder="Port Host"
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <input
                      value={p.containerPort}
                      onChange={(e) =>
                        setPorts((prev) => prev.map((x, i) => (i === idx ? { ...x, containerPort: e.target.value } : x)))
                      }
                      placeholder="Port Kontainer"
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <select
                      value={p.protocol}
                      onChange={(e) =>
                        setPorts((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, protocol: e.target.value as 'tcp' | 'udp' } : x))
                        )
                      }
                      className="kidea-input px-2 py-1.5 font-mono text-xs"
                    >
                      <option value="tcp">tcp</option>
                      <option value="udp">udp</option>
                    </select>
                    <button
                      type="button"
                      onClick={() => setPorts((prev) => prev.filter((_, i) => i !== idx))}
                      className="p-1.5 rounded text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                      aria-label="Hapus baris port"
                    >
                      <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                    </button>
                  </div>
                ))}
              </div>

              {/* Volumes */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="font-medium text-[var(--text-primary)]">Volume Data</span>
                  <button
                    type="button"
                    onClick={() => setVolumes((v) => [...v, { hostPath: '', containerPath: '', mode: 'rw' }])}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Plus className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>Tambah Volume</span>
                  </button>
                </div>
                {volumes.map((v, idx) => (
                  <div key={idx} className="grid grid-cols-[1fr_1fr_68px_32px] gap-2 items-center">
                    <input
                      value={v.hostPath}
                      onChange={(e) =>
                        setVolumes((prev) => prev.map((x, i) => (i === idx ? { ...x, hostPath: e.target.value } : x)))
                      }
                      placeholder={`Otomatis di AppData/${id || 'app'}`}
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <input
                      value={v.containerPath}
                      onChange={(e) =>
                        setVolumes((prev) => prev.map((x, i) => (i === idx ? { ...x, containerPath: e.target.value } : x)))
                      }
                      placeholder="/data"
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <select
                      value={v.mode}
                      onChange={(e) =>
                        setVolumes((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, mode: e.target.value as 'rw' | 'ro' } : x))
                        )
                      }
                      className="kidea-input px-2 py-1.5 font-mono text-xs"
                    >
                      <option value="rw">rw</option>
                      <option value="ro">ro</option>
                    </select>
                    <button
                      type="button"
                      onClick={() => setVolumes((prev) => prev.filter((_, i) => i !== idx))}
                      className="p-1.5 rounded text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                      aria-label="Hapus baris volume"
                    >
                      <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                    </button>
                  </div>
                ))}
              </div>

              {/* Env Vars */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="font-medium text-[var(--text-primary)]">Variabel Lingkungan</span>
                  <button
                    type="button"
                    onClick={() => setEnvs((ev) => [...ev, { key: '', value: '' }])}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    <Plus className="w-3.5 h-3.5" strokeWidth={1.5} />
                    <span>Tambah Variabel</span>
                  </button>
                </div>
                {envs.map((ev, idx) => (
                  <div key={idx} className="grid grid-cols-[1fr_1fr_32px] gap-2 items-center">
                    <input
                      value={ev.key}
                      onChange={(e) =>
                        setEnvs((prev) => prev.map((x, i) => (i === idx ? { ...x, key: e.target.value } : x)))
                      }
                      placeholder="NAMA_VARIABEL"
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <input
                      value={ev.value}
                      onChange={(e) =>
                        setEnvs((prev) => prev.map((x, i) => (i === idx ? { ...x, value: e.target.value } : x)))
                      }
                      placeholder="Nilai"
                      className="kidea-input px-2.5 py-1.5 font-mono text-xs"
                    />
                    <button
                      type="button"
                      onClick={() => setEnvs((prev) => prev.filter((_, i) => i !== idx))}
                      className="p-1.5 rounded text-[var(--text-muted)] hover:text-[var(--status-danger)]"
                      aria-label="Hapus variabel"
                    >
                      <Trash2 className="w-3.5 h-3.5" strokeWidth={1.5} />
                    </button>
                  </div>
                ))}
              </div>
            </>
          ) : (
            <div className="space-y-3">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">ID Stack (opsional jika ada di YAML)</span>
                  <input
                    value={id}
                    onChange={(e) => {
                      setIdEdited(true);
                      setId(slugifyId(e.target.value));
                    }}
                    placeholder="otomatis dari YAML"
                    className="kidea-input w-full px-3 py-2 text-xs font-mono"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="text-[var(--text-secondary)]">Nama Tampilan (opsional)</span>
                  <input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Otomatis dari x-kidea"
                    className="kidea-input w-full px-3 py-2 text-xs"
                  />
                </label>
              </div>
              <label className="block space-y-1">
                <span className="text-[var(--text-secondary)]">Konfigurasi docker-compose.yml (mendukung metadata x-kidea)</span>
                <textarea
                  rows={12}
                  value={composeYaml}
                  onChange={(e) => setComposeYaml(e.target.value)}
                  className="kidea-input w-full p-3 font-mono text-xs"
                />
              </label>
            </div>
          )}

          <label className="flex items-center gap-2.5 rounded-xl border border-[var(--border-default)] bg-[var(--bg-inset)] p-3 cursor-pointer">
            <input
              type="checkbox"
              checked={autoResolvePorts}
              onChange={(e) => setAutoResolvePorts(e.target.checked)}
              className="h-4 w-4 rounded accent-[var(--accent)]"
            />
            <span className="text-[var(--text-primary)]">
              Otomatis pilih port kosong terdekat bila port utama bentrok
            </span>
          </label>

          <div className="flex items-center justify-end gap-2 pt-3 border-t border-[var(--border-subtle)]">
            <button
              type="button"
              disabled={busy}
              onClick={onClose}
              className="kidea-btn-secondary px-3.5 py-1.5 text-xs"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={busy}
              className="kidea-btn-primary inline-flex items-center gap-1.5 px-4 py-1.5 text-xs disabled:opacity-50"
            >
              <Rocket className="w-3.5 h-3.5" strokeWidth={1.5} />
              <span>{busy ? 'Menjalankan…' : dockerAvailable ? 'Deploy Sekarang' : 'Deploy (Simulasi)'}</span>
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
