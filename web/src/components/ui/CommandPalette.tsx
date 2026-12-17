// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useModalDialog } from './useModalDialog';
import {
  Search,
  LayoutDashboard,
  Activity,
  Server,
  HardDrive,
  FolderOpen,
  Network,
  Box,
  LayoutGrid,
  Archive,
  LineChart,
  ScrollText,
  Stethoscope,
  Users,
  Terminal,
  Settings,
  ArrowRight,
  X,
  Compass,
  Share2,
  HelpCircle,
  Palette,
  Sun,
} from 'lucide-react';
import type { AppItem, NavPage, ServerNode } from '../../types';

interface CommandPaletteProps {
  open: boolean;
  isAdmin: boolean;
  onClose: () => void;
  onNavigate: (page: NavPage) => void;
  onToggleTheme?: () => void;
  onOpenPersonalization?: () => void;
  apps: AppItem[];
  nodes: ServerNode[];
}

interface PaletteItem {
  id: string;
  group: string;
  label: string;
  subtitle: string;
  icon: React.ComponentType<{ className?: string }>;
  action: () => void;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  open, isAdmin,
  onClose,
  onNavigate,
  onToggleTheme,
  onOpenPersonalization,
  apps,
  nodes,
}) => {
  const [query, setQuery] = useState('');
  const [selectedIdx, setSelectedIdx] = useState(0);
  const results = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (open) {
      setQuery('');
      setSelectedIdx(0);
    }
  }, [open]);

  const items = useMemo<PaletteItem[]>(() => {
    const pages: PaletteItem[] = [
      { id: 'p-dash', group: 'Navigasi', label: 'Beranda', subtitle: 'Desktop utama & ringkasan host', icon: LayoutDashboard, action: () => onNavigate('dashboard') },
      { id: 'p-setup', group: 'Navigasi', label: 'Panduan Setup', subtitle: 'Siapkan folder bersama, akses & pemulihan', icon: Compass, action: () => onNavigate('setup') },
      { id: 'p-files', group: 'Navigasi', label: 'File Saya', subtitle: 'Files · Unggah dan unduh berkas NAS', icon: FolderOpen, action: () => onNavigate('my-files') },
      { id: 'p-share', group: 'Navigasi', label: 'Berbagi', subtitle: 'Folder aktif dan panduan sambungan Windows/Mac', icon: Share2, action: () => onNavigate('sharing') },
      { id: 'p-help', group: 'Navigasi', label: 'Bantuan', subtitle: 'Panduan masalah umum tanpa terminal', icon: HelpCircle, action: () => onNavigate('help') },
      { id: 'p-act', group: 'Navigasi', label: 'Aktivitas', subtitle: 'Riwayat peristiwa dan audit sistem', icon: Activity, action: () => onNavigate('activity') },
      { id: 'p-srv', group: 'Navigasi', label: 'Server', subtitle: 'Host lokal dan daftar node', icon: Server, action: () => onNavigate('servers') },
      { id: 'p-stor', group: 'Navigasi', label: 'Penyimpanan', subtitle: 'Storage · Volume, berkas, dan berbagi SMB/NFS', icon: HardDrive, action: () => onNavigate('storage') },
      { id: 'p-net', group: 'Navigasi', label: 'Jaringan', subtitle: 'Antarmuka host, throughput, dan port', icon: Network, action: () => onNavigate('network') },
      { id: 'p-cont', group: 'Navigasi', label: 'Kontainer', subtitle: 'Aplikasi Docker dan konfigurasi Compose', icon: Box, action: () => onNavigate('containers') },
      { id: 'p-apps', group: 'Navigasi', label: 'App Store', subtitle: 'Katalog aplikasi kontainer', icon: LayoutGrid, action: () => onNavigate('applications') },
      { id: 'p-bak', group: 'Navigasi', label: 'Cadangan', subtitle: 'Status cadangan dan uji pemulihan', icon: Archive, action: () => onNavigate('backups') },
      { id: 'p-mon', group: 'Navigasi', label: 'Monitoring', subtitle: 'Grafik CPU, RAM, dan disk langsung', icon: LineChart, action: () => onNavigate('monitoring') },
      { id: 'p-logs', group: 'Navigasi', label: 'Log Sistem', subtitle: 'Log sistem dan layanan terfilter', icon: ScrollText, action: () => onNavigate('logs') },
      { id: 'p-diag', group: 'Navigasi', label: 'Diagnostik', subtitle: 'Aturan KIDEA Diagnostics dan konsol', icon: Stethoscope, action: () => onNavigate('diagnostics') },
      { id: 'p-usr', group: 'Navigasi', label: 'Pengguna & Izin', subtitle: 'Akun, peran, dan kunci autentikasi', icon: Users, action: () => onNavigate('users') },
      { id: 'p-term', group: 'Navigasi', label: 'Terminal', subtitle: 'KIDEA Safe Console', icon: Terminal, action: () => onNavigate('terminal') },
      { id: 'p-set', group: 'Navigasi', label: 'Pengaturan', subtitle: 'Tema, identitas server, dan API', icon: Settings, action: () => onNavigate('settings') },
    ];

    const quickActions: PaletteItem[] = [
      ...(onToggleTheme
        ? [{ id: 'a-theme', group: 'Tindakan', label: 'Ganti Tema Gelap / Terang', subtitle: 'Sesuaikan tema desktop KIDEA', icon: Sun, action: onToggleTheme }]
        : []),
      ...(onOpenPersonalization
        ? [{ id: 'a-wall', group: 'Tindakan', label: 'Ganti Wallpaper', subtitle: 'Pilih wallpaper dan atur redup', icon: Palette, action: onOpenPersonalization }]
        : []),
    ];

    const appItems: PaletteItem[] = apps.map((app) => ({
      id: `app-${app.id}`,
      group: app.installed ? 'Kontainer' : 'Katalog',
      label: app.name,
      subtitle: `${app.category} · :${app.port} · ${app.installed ? app.status : 'Available'}`,
      icon: app.installed ? Box : LayoutGrid,
      action: () => onNavigate(app.installed ? 'containers' : 'applications'),
    }));

    const nodeItems: PaletteItem[] = nodes.map((n) => ({
      id: `node-${n.id}`,
      group: 'Server',
      label: n.name,
      subtitle: `${n.clientOrg} · ${n.ipAddress} (${n.status})`,
      icon: Server,
      action: () => onNavigate('servers'),
    }));

    if (!isAdmin) return [...pages.filter(p => ['p-dash', 'p-net', 'p-mon', 'p-help'].includes(p.id)), ...quickActions];
    return [...pages, ...quickActions, ...appItems, ...nodeItems];
  }, [apps, nodes, isAdmin, onNavigate, onToggleTheme, onOpenPersonalization]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items.slice(0, 12);
    return items
      .filter(
        (it) =>
          it.label.toLowerCase().includes(q) ||
          it.subtitle.toLowerCase().includes(q) ||
          it.group.toLowerCase().includes(q)
      )
      .slice(0, 14);
  }, [items, query]);

  useEffect(() => {
    setSelectedIdx(0);
  }, [query]);

  const modal = useModalDialog(open, 'input');

  if (!open) return null;

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      const next = Math.min(filtered.length - 1, selectedIdx + 1);
      if (next >= 0) {
        setSelectedIdx(next);
        results.current?.children[next]?.scrollIntoView({ block: 'nearest' });
      }
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      const next = Math.max(0, selectedIdx - 1);
      setSelectedIdx(next);
      results.current?.children[next]?.scrollIntoView({ block: 'nearest' });
    } else if (e.key === 'Enter' && filtered[selectedIdx]) {
      e.preventDefault();
      filtered[selectedIdx].action();
      onClose();
    } else if (e.key === 'Escape') {
      onClose();
    }
  };

  return (
    <dialog ref={modal} onCancel={onClose}
      className="m-0 w-full h-full max-h-none max-w-none text-[var(--text-primary)] fixed inset-0 z-50 bg-black/45 flex items-start justify-center pt-[12vh] px-4"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label="Pencarian cepat"
    >
      <div
        className="kidea-glass-dialog rounded-2xl sm:rounded-3xl w-full max-w-xl overflow-hidden"
        onClick={(e) => e.stopPropagation()}
        onKeyDown={handleKeyDown}
      >
        <div className="flex items-center gap-3 px-4 py-3 border-b border-[var(--border-default)]">
          <Search className="w-4 h-4 text-[var(--text-muted)] shrink-0" strokeWidth={1.5} />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Cari modul, aplikasi, atau server"
            placeholder="Cari modul, aplikasi, atau server"
            className="min-w-0 flex-1 bg-transparent text-base sm:text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:outline-none"
          />
          <button
            onClick={onClose}
            className="p-1 rounded-lg text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            aria-label="Tutup pencarian"
          >
            <X className="w-4 h-4" strokeWidth={1.5} />
          </button>
        </div>

        <div ref={results} className="max-h-[min(20rem,55dvh)] overflow-y-auto divide-y divide-[var(--border-subtle)]">
          {filtered.length === 0 ? (
            <div className="py-10 text-center text-xs text-[var(--text-secondary)]">
              Tidak ada hasil untuk “{query}”.
            </div>
          ) : (
            filtered.map((item, idx) => {
              const Icon = item.icon;
              const active = idx === selectedIdx;
              return (
                <button
                  key={item.id}
                  onMouseEnter={() => setSelectedIdx(idx)}
                  onClick={() => {
                    item.action();
                    onClose();
                  }}
                  className={`w-full px-4 py-2.5 flex items-center justify-between gap-3 text-left transition-colors ${
                    active ? 'bg-[var(--accent-subtle)]' : 'hover:bg-[var(--bg-hover)]'
                  }`}
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-7 h-7 rounded-lg bg-[var(--bg-elevated)] border border-[var(--border-subtle)] flex items-center justify-center text-[var(--text-muted)] shrink-0">
                      <Icon className="w-4 h-4" />
                    </div>
                    <div className="min-w-0">
                      <div className="text-xs font-medium text-[var(--text-primary)] truncate">
                        {item.label}
                      </div>
                      <div className="text-xs text-[var(--text-secondary)] truncate">
                        {item.subtitle}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <span className="text-xs px-2 py-0.5 rounded bg-[var(--bg-elevated)] border border-[var(--border-subtle)] text-[var(--text-muted)]">
                      {item.group}
                    </span>
                    <ArrowRight className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                  </div>
                </button>
              );
            })
          )}
        </div>

        <div className="px-4 py-2 bg-[var(--bg-elevated)] border-t border-[var(--border-default)] flex items-center justify-between text-xs text-[var(--text-secondary)]">
          <span>↑ ↓ Pilih · Enter untuk membuka</span>
          <kbd className="kidea-kbd">Esc</kbd>
        </div>
      </div>
    </dialog>
  );
};
