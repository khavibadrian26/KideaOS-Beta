// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  Stethoscope,
  Send,
  Settings,
  MessageSquare,
  AlertTriangle,
  Info,
  ShieldAlert,
  HelpCircle,
  RefreshCw,
  Server,
  Download,
} from 'lucide-react';
import { api } from '../api';
import type { AIConfig, DiagnosisReport, NavPage, ServerNode, SystemMetrics } from '../types';

interface DiagnosticsViewProps {
  diagnosis: DiagnosisReport | null;
  metrics: SystemMetrics;
  nodes: ServerNode[];
  online: boolean;
  selectedHostId: string | null;
  onSelectHostId: (id: string | null) => void;
  onNavigate: (page: NavPage) => void;
  onRefreshAll: () => void;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

interface ChatMessage {
  role: 'user' | 'ai';
  text: string;
  engine?: string;
  time: string;
}

const QUICK_PROMPTS = [
  'Ringkas kondisi kesehatan server sekarang',
  'Analisis penggunaan RAM dan rekomendasinya',
  'Periksa kapasitas penyimpanan NAS',
  'Status seluruh server & node',
];

function renderFormattedText(text: string) {
  const parts = text.split(/(\*\*[^*]+\*\*)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return (
        <strong key={idx} className="font-semibold text-[var(--text-primary)]">
          {part.slice(2, -2)}
        </strong>
      );
    }
    return <React.Fragment key={idx}>{part}</React.Fragment>;
  });
}

function nodePriority(status: ServerNode['status']): number {
  if (status === 'offline') return 0;
  if (status === 'warning') return 1;
  if (status === 'pending') return 2;
  return 3;
}

export const DiagnosticsView: React.FC<DiagnosticsViewProps> = ({
  diagnosis,
  metrics,
  nodes,
  online,
  selectedHostId,
  onSelectHostId,
  onNavigate,
  onRefreshAll,
  onToast,
}) => {
  const [subTab, setSubTab] = useState<'diagnose' | 'chat' | 'settings'>('diagnose');

  const [input, setInput] = useState('');
  const [sending, setSending] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([
    {
      role: 'ai',
      text: 'KIDEA Diagnostics Assistant siap. Ajukan pertanyaan terkait CPU, RAM, storage, kontainer, atau fleet node.',
      engine: 'KIDEA Diagnostic Engine',
      time: new Date().toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }),
    },
  ]);

  const [cfg, setCfg] = useState<AIConfig>({
    provider: 'auto',
    apiKey: '',
    hasApiKey: false,
    model: 'gemini-2.5-flash',
    ollamaUrl: 'http://127.0.0.1:11434',
    openaiUrl: 'https://api.openai.com/v1/chat/completions',
  });
  const [savingCfg, setSavingCfg] = useState(false);
  const [downloadingBundle, setDownloadingBundle] = useState(false);

  useEffect(() => {
    api.getAIConfig().then(setCfg).catch(() => {});
  }, []);

  const orderedNodes = useMemo(
    () => [...nodes].sort((a, b) => nodePriority(a.status) - nodePriority(b.status)),
    [nodes]
  );

  const activeNode = useMemo(
    () => orderedNodes.find((n) => n.id === selectedHostId) ?? null,
    [orderedNodes, selectedHostId]
  );

  const filteredFindings = useMemo(() => {
    if (!diagnosis) return [];
    if (!activeNode) return diagnosis.findings;
    if (activeNode.isLocal) {
      return diagnosis.findings.filter((f) => !f.id.startsWith('fleet-'));
    }
    return diagnosis.findings.filter(
      (f) => f.id === `fleet-${activeNode.id}` || f.title.includes(activeNode.name)
    );
  }, [diagnosis, activeNode]);

  const sendQuestion = async (q: string) => {
    const trimmed = q.trim();
    if (!trimmed || sending) return;
    setInput('');
    const now = new Date().toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
    setMessages((prev) => [...prev, { role: 'user', text: trimmed, time: now }]);
    setSending(true);
    try {
      const res = await api.aiChat(trimmed);
      setMessages((prev) => [
        ...prev,
        { role: 'ai', text: res.reply, engine: res.engineUsed, time: res.timestamp },
      ]);
    } catch {
      setMessages((prev) => [
        ...prev,
        { role: 'ai', text: 'Gagal menghubungi mesin diagnostik.', time: now },
      ]);
    } finally {
      setSending(false);
    }
  };

  const saveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingCfg(true);
    try {
      const updated = await api.updateAIConfig(cfg);
      setCfg(updated);
      onToast('success', `Konfigurasi AI provider disimpan (${updated.provider.toUpperCase()}).`);
      onRefreshAll();
    } finally {
      setSavingCfg(false);
    }
  };

  const downloadSupportBundle = async () => {
    if (downloadingBundle) return;
    setDownloadingBundle(true);
    try {
      const res = await fetch(api.supportBundleUrl(), { credentials: 'include' });
      if (!res.ok) {
        let msg = `Gagal mengunduh paket diagnostik (HTTP ${res.status}).`;
        try {
          const data = await res.json();
          if (data?.error) msg = String(data.error);
        } catch {
          // ignore non-json error body
        }
        throw new Error(msg);
      }
      const blob = await res.blob();
      const cd = res.headers.get('Content-Disposition') || '';
      const match = cd.match(/filename="?([^";]+)"?/i);
      const filename = match?.[1] || `kidea-support-${new Date().toISOString().slice(0, 10)}.tar.gz`;
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      onToast('success', `Paket diagnostik aman (${filename}) berhasil diunduh tanpa kredensial rahasia.`);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal mengunduh paket diagnostik.');
    } finally {
      setDownloadingBundle(false);
    }
  };

  const showDisconnectedNotice =
    (activeNode && !activeNode.isLocal && (activeNode.status === 'offline' || activeNode.status === 'pending')) ||
    ((!activeNode || activeNode.isLocal) && !online);

  return (
    <div className="p-4 md:p-6 space-y-5 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">
            Diagnostik Multi-Server
          </h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Mesin: <span className="font-mono text-[var(--text-primary)]">{diagnosis?.engineUsed ?? 'KIDEA Diagnostic Rules Engine'}</span>
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={downloadSupportBundle}
            disabled={downloadingBundle}
            title="Unduh arsip .tar.gz diagnostik (token & kata sandi otomatis disensor)"
            className="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-medium bg-[var(--bg-inset)] border border-[var(--border-default)] text-[var(--text-primary)] hover:border-[var(--accent-primary)] disabled:opacity-60 transition-colors"
          >
            <Download className="w-3.5 h-3.5" strokeWidth={1.5} />
            {downloadingBundle ? 'Menyiapkan Paket...' : 'Unduh Paket Diagnostik'}
          </button>

          <div className="inline-flex bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
            {[
              { id: 'diagnose', label: 'Temuan', icon: Stethoscope },
              { id: 'chat', label: 'Konsol Interaktif', icon: MessageSquare },
              { id: 'settings', label: 'AI Provider', icon: Settings },
            ].map((t) => {
              const Icon = t.icon;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setSubTab(t.id as typeof subTab)}
                  className={`flex items-center gap-2 px-3 py-1.5 rounded-md font-medium ${
                    subTab === t.id
                      ? 'kidea-tab-active'
                      : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <Icon className="w-4 h-4" strokeWidth={1.5} />
                  {t.label}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* Host Selector Bar (Problematic hosts shown first) */}
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => onSelectHostId(null)}
          className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors ${
            !selectedHostId
              ? 'kidea-tab-active'
              : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
          }`}
        >
          <span>Semua Host ({nodes.length})</span>
        </button>

        {orderedNodes.map((n) => {
          const active = selectedHostId === n.id;
          const badge =
            n.status === 'offline'
              ? 'Terputus'
              : n.status === 'warning'
              ? 'Peringatan'
              : n.status === 'pending'
              ? 'Menunggu'
              : 'Sehat';
          return (
            <button
              key={n.id}
              type="button"
              onClick={() => onSelectHostId(n.id)}
              className={`inline-flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors ${
                active
                  ? 'kidea-tab-active'
                  : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Server className="w-3.5 h-3.5 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>{n.name}</span>
              <span
                className={`px-1.5 py-0.5 rounded text-xs ${
                  n.status === 'online'
                    ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                    : n.status === 'warning'
                    ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                    : 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]'
                }`}
              >
                {badge}
              </span>
            </button>
          );
        })}
      </div>

      {subTab === 'diagnose' && diagnosis && (
        <div className="space-y-4">
          <div className="kidea-panel p-4 flex flex-wrap items-center justify-between gap-3">
            <div>
              <span className="kidea-caption font-mono">
                Dipindai pada {diagnosis.generatedAt} · Host target: {activeNode ? activeNode.name : metrics.hostname}
              </span>
              <p className="text-xs font-medium text-[var(--text-primary)] mt-1">
                {showDisconnectedNotice
                  ? `Host ${activeNode?.name ?? metrics.hostname} terputus — terakhir terlihat: ${
                      activeNode?.lastSeen ?? metrics.timestamp
                    }. Skor kesehatan tidak ditampilkan dari data lama.`
                  : diagnosis.summary}
              </p>
            </div>
            <button
              type="button"
              onClick={onRefreshAll}
              className="kidea-btn-secondary inline-flex items-center gap-2 px-3 py-1.5 text-xs"
            >
              <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              Pindai Ulang
            </button>
          </div>

          {showDisconnectedNotice && (
            <div className="kidea-panel border border-[var(--status-danger)]/40 bg-[var(--status-danger-bg)] p-4 flex items-start gap-3 text-xs">
              <ShieldAlert className="w-4 h-4 text-[var(--status-danger)] shrink-0 mt-0.5" strokeWidth={1.5} />
              <div className="space-y-1">
                <div className="font-medium text-[var(--text-primary)]">
                  Node terputus — tidak ada skor kesehatan aktif
                </div>
                <p className="text-[var(--text-secondary)]">
                  Terakhir terlihat: <span className="font-mono">{activeNode?.lastSeen ?? metrics.timestamp}</span>. Periksa agen KIDEA atau konektivitas jaringan host sebelum menjalankan remediasi.
                </p>
              </div>
            </div>
          )}

          {filteredFindings.length === 0 ? (
            <div className="kidea-panel p-5 text-xs text-[var(--text-secondary)]">
              Tidak ada temuan tambahan pada host yang dipilih.
            </div>
          ) : (
            <div className="space-y-3">
              {filteredFindings.map((f) => (
                <div key={f.id} className="kidea-panel p-5 space-y-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex items-start gap-3">
                      {f.severity === 'critical' ? (
                        <ShieldAlert className="w-4 h-4 text-[var(--status-danger)] shrink-0 mt-0.5" strokeWidth={1.5} />
                      ) : f.severity === 'warning' ? (
                        <AlertTriangle className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5" strokeWidth={1.5} />
                      ) : (
                        <Info className="w-4 h-4 text-[var(--text-muted)] shrink-0 mt-0.5" strokeWidth={1.5} />
                      )}
                      <div>
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-xs font-mono text-[var(--text-muted)]">
                            {f.category}
                          </span>
                          <span className="text-[var(--text-muted)]">·</span>
                          <h3 className="text-sm font-medium text-[var(--text-primary)]">{f.title}</h3>
                        </div>
                        <p className="text-xs text-[var(--text-secondary)] mt-1">
                          {f.beginnerExplanation}
                        </p>
                      </div>
                    </div>

                    {f.actionId && (
                      <button
                        type="button"
                        onClick={() => onNavigate('help')}
                        className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                        title="Perbaikan otomatis AI ditunda — gunakan panduan pemulihan lokal tanpa internet"
                      >
                        <HelpCircle className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
                        <span>Panduan Lokal (AI Auto-Fix Ditunda)</span>
                      </button>
                    )}
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3 pt-3 border-t border-[var(--border-subtle)] text-xs">
                    <div className="rounded-lg bg-[var(--bg-inset)] border border-[var(--border-subtle)] p-3">
                      <div className="text-[var(--text-muted)] font-medium mb-1">Akar Masalah</div>
                      <div className="font-mono text-[var(--text-primary)]">{f.technicalRootCause}</div>
                    </div>
                    <div className="rounded-lg bg-[var(--bg-inset)] border border-[var(--border-subtle)] p-3">
                      <div className="text-[var(--status-success)] font-medium mb-1">Rekomendasi</div>
                      <div className="text-[var(--text-primary)]">{f.recommendedFix}</div>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {subTab === 'chat' && (
        <div className="kidea-panel overflow-hidden flex flex-col h-[520px]">
          <div className="flex-1 overflow-y-auto p-4 space-y-3">
            {messages.map((m, i) => (
              <div key={i} className={`flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
                <div
                  className={`max-w-[85%] rounded-xl px-4 py-3 text-xs leading-relaxed whitespace-pre-line ${
                    m.role === 'user'
                      ? 'bg-[var(--bg-elevated)] border border-[var(--border-default)] text-[var(--text-primary)]'
                      : 'bg-[var(--bg-inset)] border border-[var(--border-subtle)] text-[var(--text-primary)]'
                  }`}
                >
                  <div>{renderFormattedText(m.text)}</div>
                  <div className="text-xs font-mono mt-1.5 text-[var(--text-muted)]">
                    {m.engine ? `${m.engine} · ` : ''}
                    {m.time}
                  </div>
                </div>
              </div>
            ))}
            {sending && (
              <div className="text-xs text-[var(--text-secondary)]">Menganalisis telemetri...</div>
            )}
          </div>

          <div className="px-4 py-2.5 border-t border-[var(--border-subtle)] flex flex-wrap gap-2 bg-[var(--bg-inset)]">
            {QUICK_PROMPTS.map((p) => (
              <button
                type="button"
                key={p}
                onClick={() => sendQuestion(p)}
                className="text-xs px-2.5 py-1 rounded-lg bg-[var(--bg-surface)] border border-[var(--border-default)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                {p}
              </button>
            ))}
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              sendQuestion(input);
            }}
            className="p-3 border-t border-[var(--border-default)] flex items-center gap-2"
          >
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Tanyakan kondisi memori, penyimpanan, kontainer, atau status fleet"
              className="kidea-input flex-1 px-3 py-1.5 text-xs"
            />
            <button
              type="submit"
              disabled={sending}
              className="kidea-btn-primary p-2"
              aria-label="Kirim"
            >
              <Send className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </form>
        </div>
      )}

      {subTab === 'settings' && (
        <form onSubmit={saveConfig} className="kidea-panel p-5 space-y-4 max-w-2xl">
          <div>
            <h2 className="text-sm font-medium text-[var(--text-primary)]">
              Provider AI Diagnostik
            </h2>
            <p className="text-xs text-[var(--text-secondary)] mt-1">
              Pilih diagnostik offline bawaan, Cloud LLM (Gemini / OpenAI), atau Ollama lokal
            </p>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
            {[
              { id: 'auto', label: 'Offline Bawaan' },
              { id: 'gemini', label: 'Google Gemini' },
              { id: 'openai', label: 'OpenAI / API' },
              { id: 'ollama', label: 'Ollama Lokal' },
            ].map((p) => (
              <button
                type="button"
                key={p.id}
                onClick={() => setCfg({ ...cfg, provider: p.id as AIConfig['provider'] })}
                className={`py-2 px-3 rounded-md text-xs font-medium border ${
                  cfg.provider === p.id
                    ? 'bg-[var(--accent-subtle)] border-[var(--accent)] text-[var(--text-primary)]'
                    : 'bg-[var(--bg-inset)] border-[var(--border-default)] text-[var(--text-secondary)]'
                }`}
              >
                {p.label}
              </button>
            ))}
          </div>

          {(cfg.provider === 'gemini' || cfg.provider === 'openai') && (
            <div className="space-y-3">
              <div>
                <label className="block text-xs text-[var(--text-secondary)] mb-1">
                  API Key ({cfg.provider.toUpperCase()})
                </label>
                <input
                  type="password"
                  value={cfg.apiKey}
                  onChange={(e) => setCfg({ ...cfg, apiKey: e.target.value })}
                  placeholder={cfg.hasApiKey ? 'Tersimpan (masukkan baru untuk mengganti)' : 'Masukkan API Key...'}
                  className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-[var(--text-secondary)] mb-1">Model</label>
                <input
                  value={cfg.model}
                  onChange={(e) => setCfg({ ...cfg, model: e.target.value })}
                  className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
                />
              </div>
              {cfg.provider === 'openai' && (
                <div>
                  <label className="block text-xs text-[var(--text-secondary)] mb-1">Endpoint URL</label>
                  <input
                    value={cfg.openaiUrl}
                    onChange={(e) => setCfg({ ...cfg, openaiUrl: e.target.value })}
                    className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
                  />
                </div>
              )}
            </div>
          )}

          {cfg.provider === 'ollama' && (
            <div className="space-y-3">
              <div>
                <label className="block text-xs text-[var(--text-secondary)] mb-1">Ollama URL</label>
                <input
                  value={cfg.ollamaUrl}
                  onChange={(e) => setCfg({ ...cfg, ollamaUrl: e.target.value })}
                  className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-xs text-[var(--text-secondary)] mb-1">Model Ollama</label>
                <input
                  value={cfg.model}
                  onChange={(e) => setCfg({ ...cfg, model: e.target.value })}
                  className="kidea-input w-full px-3 py-1.5 text-xs font-mono"
                />
              </div>
            </div>
          )}

          <button
            type="submit"
            disabled={savingCfg}
            className="kidea-btn-primary px-4 py-1.5 text-xs font-medium"
          >
            {savingCfg ? 'Menyimpan...' : 'Simpan Konfigurasi'}
          </button>
        </form>
      )}
    </div>
  );
};
