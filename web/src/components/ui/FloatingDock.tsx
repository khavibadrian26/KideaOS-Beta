// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import {
  Activity,
  Archive,
  Box,
  Compass,
  FolderOpen,
  HardDrive,
  HelpCircle,
  Home,
  LayoutGrid,
  LineChart,
  Grip,
  Network,
  ScrollText,
  Server,
  Settings,
  Share2,
  SlidersHorizontal,
  Stethoscope,
  Terminal,
  Users,
} from 'lucide-react';
import type { NavPage } from '../../types';
import type { UiMode } from '../../utils/setupStore';
import type { WindowId } from './WindowManager';

interface FloatingDockProps {
  activePage: NavPage;
  uiMode: UiMode;
  isAdmin: boolean;
  isViewerOnly: boolean;
  openWindows: WindowId[];
  minimizedWindows: WindowId[];
  activeWindow: WindowId | null;
  onFocusDesktop: () => void;
  onNavigate: (page: NavPage) => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  drawerOpen: boolean;
  onOpenDrawer: () => void;
}

type IconComp = React.ComponentType<{ className?: string; strokeWidth?: number | string }>;

const PAGE_META: Record<NavPage, { label: string; icon: IconComp }> = {
  dashboard: { label: 'Beranda', icon: Home },
  setup: { label: 'Panduan Setup', icon: Compass },
  'my-files': { label: 'File Saya', icon: FolderOpen },
  sharing: { label: 'Berbagi', icon: Share2 },
  help: { label: 'Bantuan', icon: HelpCircle },
  activity: { label: 'Aktivitas', icon: Activity },
  servers: { label: 'Servers', icon: Server },
  storage: { label: 'Storage', icon: HardDrive },
  network: { label: 'Jaringan', icon: Network },
  containers: { label: 'Kontainer', icon: Box },
  applications: { label: 'App Store', icon: LayoutGrid },
  backups: { label: 'Backup', icon: Archive },
  monitoring: { label: 'Monitoring', icon: LineChart },
  logs: { label: 'Log Sistem', icon: ScrollText },
  diagnostics: { label: 'Diagnostik', icon: Stethoscope },
  users: { label: 'Pengguna', icon: Users },
  terminal: { label: 'Terminal', icon: Terminal },
  settings: { label: 'Pengaturan', icon: SlidersHorizontal },
};

type DockEntry =
  | { kind: 'page'; id: NavPage; disabled?: boolean }
  | { kind: 'window'; id: WindowId; label: string }
  | { kind: 'drawer'; id: 'menu' };

function moveFocus(event: React.KeyboardEvent<HTMLElement>) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button:enabled'));
  const index = buttons.indexOf(event.target as HTMLButtonElement);
  if (index < 0) return;
  const last = buttons.length - 1;
  let next: number;
  switch (event.key) {
    case 'ArrowLeft': next = index === 0 ? last : index - 1; break;
    case 'ArrowRight': next = index === last ? 0 : index + 1; break;
    case 'Home': next = 0; break;
    case 'End': next = last; break;
    default: return;
  }
  event.preventDefault();
  buttons[next].focus();
}

export function FloatingDock({
  activePage, uiMode, isAdmin, isViewerOnly, openWindows, minimizedWindows, activeWindow,
  onFocusDesktop, onNavigate, onOpenWindow, drawerOpen, onOpenDrawer,
}: FloatingDockProps) {
  const advanced = uiMode === 'advanced';
  const items: DockEntry[] = [{ kind: 'page', id: 'dashboard' }];
  if (advanced) {
    items.push({ kind: 'page', id: 'applications' });
    if (!isViewerOnly) items.push({ kind: 'window', id: 'files', label: 'Files' });
    items.push(
      { kind: 'page', id: 'monitoring' },
      { kind: 'page', id: 'storage' },
      { kind: 'page', id: 'terminal', disabled: !isAdmin },
    );
  } else {
    if (!isViewerOnly) items.push({ kind: 'page', id: 'my-files' });
    items.push(
      { kind: 'page', id: 'sharing' },
      { kind: 'page', id: 'backups' },
      { kind: 'page', id: 'setup' },
      { kind: 'page', id: 'help' },
    );
    if (!isViewerOnly && openWindows.includes('files')) {
      items.push({ kind: 'window', id: 'files', label: 'Files' });
    }
  }
  items.push({ kind: 'window', id: 'settings', label: advanced ? 'Settings' : 'Tampilan' });
  if (!items.some(item => item.kind === 'page' && item.id === activePage)) {
    items.push({ kind: 'page', id: activePage });
  }
  items.push({ kind: 'drawer', id: 'menu' });

  const foreground = activeWindow && !minimizedWindows.includes(activeWindow) ? activeWindow : null;

  return (
    <div className="kidea-dock-position">
      <nav
        aria-label="Dock cepat KIDEA"
        className="kidea-dock"
        style={{ '--dock-count': items.length } as React.CSSProperties}
        onKeyDown={moveFocus}
      >
        {items.map(item => {
          const { icon: Icon, label } = item.kind === 'page'
            ? PAGE_META[item.id]
            : item.kind === 'drawer'
              ? { icon: Grip, label: 'Semua Menu' }
              : { icon: item.id === 'files' ? FolderOpen : Settings, label: item.label };
          const current = item.kind === 'page' && item.id === activePage && !foreground;
          const focused = item.kind === 'window' && item.id === foreground;
          const open = item.kind === 'window' && openWindows.includes(item.id);
          const minimized = item.kind === 'window' && minimizedWindows.includes(item.id);
          const hint = minimized ? 'Diciutkan' : open && !focused ? 'Terbuka' : '';

          return (
            <button
              key={item.kind + '-' + item.id}
              type="button"
              className="kidea-dock-item"
              data-shortcut={item.id}
              data-open={open || undefined}
              data-active={current || focused || undefined}
              aria-label={label}
              aria-current={current ? 'page' : undefined}
              aria-pressed={item.kind === 'window' ? focused : undefined}
              aria-description={hint || undefined}
              aria-haspopup={item.kind !== 'page' ? 'dialog' : undefined}
              aria-expanded={item.kind === 'drawer' ? drawerOpen : undefined}
              aria-controls={item.kind === 'drawer' && drawerOpen ? 'kidea-sidebar' : undefined}
              disabled={item.kind === 'page' && item.disabled}
              onClick={event => {
                if (item.kind === 'drawer') onOpenDrawer();
                else if (item.kind === 'window') onOpenWindow(item.id, event.currentTarget);
                else if (item.id === 'dashboard') onFocusDesktop();
                else onNavigate(item.id);
              }}
            >
              <span aria-hidden="true" className="kidea-dock-icon">
                <Icon className="kidea-dock-glyph" strokeWidth={1.85} />
              </span>
              <span aria-hidden="true" className="kidea-dock-label">
                {label}{hint && ' · ' + hint}
              </span>
            </button>
          );
        })}
      </nav>
    </div>
  );
}
