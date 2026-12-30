// SPDX-License-Identifier: Apache-2.0

import React, { memo, useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import {
  Activity,
  CloudUpload,
  Compass,
  FolderClosed,
  Grip,
  HardDrive,
  HelpCircle,
  History,
  Home,
  LayoutDashboard,
  LayoutGrid,
  Network,
  Palette,
  Users,
  type LucideIcon,
} from 'lucide-react';
import type { NavPage, UserRole } from '../../types';
import type { UiMode } from '../../utils/setupStore';
import type { WindowId } from './WindowManager';
import './FloatingDock.css';

interface FloatingDockProps {
  activePage: NavPage;
  uiMode: UiMode;
  isAdmin: boolean;
  userRole?: UserRole;
  activeWindow: WindowId | null;
  onFocusDesktop: () => void;
  onNavigate: (page: NavPage) => void;
  onOpenWindow: (id: WindowId, trigger?: HTMLElement | null) => void;
  onOpenPersonalization: (trigger?: HTMLElement | null) => void;
  drawerOpen: boolean;
  onOpenDrawer: () => void;
}

type Shortcut = [NavPage | 'appearance' | 'menu', string, LucideIcon];

const simple: Shortcut[] = [
  ['dashboard', 'Beranda', Home],
  ['my-files', 'File Saya', FolderClosed],
  ['sharing', 'Berbagi', Users],
  ['backups', 'Cadangan', CloudUpload],
  ['setup', 'Panduan', Compass],
  ['applications', 'App Store', LayoutGrid],
];

const advanced: Shortcut[] = [
  ['dashboard', 'Ringkasan', LayoutDashboard],
  ['applications', 'Aplikasi', LayoutGrid],
  ['storage', 'Storage', HardDrive],
  ['monitoring', 'Monitoring', Activity],
  ['activity', 'Aktivitas', History],
  ['my-files', 'File Saya', FolderClosed],
];

const member: Shortcut[] = [
  ['dashboard', 'Beranda', Home],
  ['my-files', 'File Saya', FolderClosed],
  ['monitoring', 'Monitoring', Activity],
  ['help', 'Bantuan', HelpCircle],
];

const viewer: Shortcut[] = [
  ['dashboard', 'Beranda', Home],
  ['monitoring', 'Monitoring', Activity],
  ['network', 'Jaringan', Network],
  ['help', 'Bantuan', HelpCircle],
];

const phone = matchMedia('(max-width: 720px)');
const finePointer = matchMedia('(hover: hover) and (pointer: fine)');

function subscribePhone(update: () => void) {
  phone.addEventListener('change', update);
  return () => phone.removeEventListener('change', update);
}

function reducedMotionActive(): boolean {
  if (typeof window === 'undefined') return true;
  if (document.documentElement.dataset.motion === 'reduce') return true;
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function moveFocus(event: React.KeyboardEvent<HTMLElement>) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button:enabled'));
  const index = buttons.indexOf(event.target as HTMLButtonElement);
  if (index < 0) return;
  const last = buttons.length - 1;
  let next: number;
  switch (event.key) {
    case 'ArrowLeft':
      next = index === 0 ? last : index - 1;
      break;
    case 'ArrowRight':
      next = index === last ? 0 : index + 1;
      break;
    case 'Home':
      next = 0;
      break;
    case 'End':
      next = last;
      break;
    default:
      return;
  }
  event.preventDefault();
  buttons[next].focus();
}

function FloatingDockImpl({
  activePage,
  uiMode,
  isAdmin,
  userRole,
  activeWindow,
  onFocusDesktop,
  onOpenWindow,
  onOpenPersonalization,
  drawerOpen,
  onOpenDrawer,
}: FloatingDockProps) {
  const compact = useSyncExternalStore(subscribePhone, () => phone.matches);
  const [visible, setVisible] = useState(false);
  const [focusWithin, setFocusWithin] = useState(false);

  const dockPosRef = useRef<HTMLDivElement>(null);
  const navRef = useRef<HTMLElement>(null);
  const hideTimerRef = useRef<number | null>(null);
  const rafRef = useRef<number | null>(null);
  const pointerHoveredRef = useRef(false);
  const touchStartYRef = useRef<number | null>(null);

  const effectiveRole: UserRole = isAdmin ? 'admin' : userRole === 'member' ? 'member' : 'viewer';
  const items = (effectiveRole === 'member' ? member : !isAdmin ? viewer : uiMode === 'advanced' ? advanced : simple).slice(
    0,
    compact ? 4 : 6
  );
  if (!compact) items.push(['appearance', 'Tampilan', Palette]);
  const otherPage = !items.some(([id]) => id === activePage);
  items.push(['menu', 'Lainnya', Grip]);

  const clearHideTimer = useCallback(() => {
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current);
      hideTimerRef.current = null;
    }
  }, []);

  const revealDock = useCallback(() => {
    clearHideTimer();
    setVisible(true);
  }, [clearHideTimer]);

  const scheduleHide = useCallback(() => {
    clearHideTimer();
    hideTimerRef.current = window.setTimeout(() => {
      hideTimerRef.current = null;
      if (!pointerHoveredRef.current && !focusWithin && !drawerOpen) {
        setVisible(false);
      }
    }, 500);
  }, [clearHideTimer, focusWithin, drawerOpen]);

  useEffect(() => {
    if (focusWithin || drawerOpen) {
      clearHideTimer();
      setVisible(true);
    } else if (!pointerHoveredRef.current && visible) {
      scheduleHide();
    }
  }, [focusWithin, drawerOpen, visible, clearHideTimer, scheduleHide]);

  // Hide dock when tapping/clicking outside on touch or non-hovered screens.
  useEffect(() => {
    if (!visible) return;
    const onOutsidePointerDown = (e: PointerEvent) => {
      const target = e.target as Node | null;
      if (!target) return;
      if (dockPosRef.current?.contains(target)) return;
      if ((e.target as HTMLElement | null)?.closest?.('.kidea-dock-trigger')) return;
      pointerHoveredRef.current = false;
      setVisible(false);
    };
    document.addEventListener('pointerdown', onOutsidePointerDown);
    return () => document.removeEventListener('pointerdown', onOutsidePointerDown);
  }, [visible]);

  useEffect(() => {
    return () => {
      clearHideTimer();
      if (rafRef.current !== null) window.cancelAnimationFrame(rafRef.current);
    };
  }, [clearHideTimer]);

  const resetMagnification = useCallback(() => {
    if (rafRef.current !== null) {
      window.cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
    const nav = navRef.current;
    if (!nav) return;
    nav.querySelectorAll<HTMLButtonElement>('button').forEach((btn) => {
      btn.style.removeProperty('--mag-scale');
      btn.style.removeProperty('--mag-lift');
    });
  }, []);

  const handleDockPointerMove = useCallback((e: React.PointerEvent<HTMLElement>) => {
    if (!finePointer.matches || reducedMotionActive()) return;
    const clientX = e.clientX;
    if (rafRef.current !== null) window.cancelAnimationFrame(rafRef.current);
    rafRef.current = window.requestAnimationFrame(() => {
      rafRef.current = null;
      const nav = navRef.current;
      if (!nav) return;
      const radius = 132;
      const buttons = nav.querySelectorAll<HTMLButtonElement>('button');
      buttons.forEach((btn) => {
        const rect = btn.getBoundingClientRect();
        const centerX = rect.left + rect.width / 2;
        const dist = Math.abs(clientX - centerX);
        if (dist >= radius) {
          btn.style.setProperty('--mag-scale', '1');
          btn.style.setProperty('--mag-lift', '0px');
          return;
        }
        const ratio = Math.cos((dist / radius) * (Math.PI / 2));
        const scale = 1 + ratio * 0.28;
        const lift = -Math.round(ratio * 10 * 10) / 10;
        btn.style.setProperty('--mag-scale', scale.toFixed(3));
        btn.style.setProperty('--mag-lift', `${lift}px`);
      });
    });
  }, []);

  const handleTriggerTouchStart = (e: React.TouchEvent<HTMLDivElement>) => {
    touchStartYRef.current = e.touches[0]?.clientY ?? null;
  };

  const handleTriggerTouchMove = (e: React.TouchEvent<HTMLDivElement>) => {
    if (touchStartYRef.current === null) return;
    const dy = touchStartYRef.current - (e.touches[0]?.clientY ?? touchStartYRef.current);
    if (dy > 20) {
      touchStartYRef.current = null;
      revealDock();
    }
  };

  return (
    <>
      {/* Bottom-edge hot-zone + subtle pill indicator (does not occupy content layout space) */}
      <div
        className="kidea-dock-trigger"
        data-hidden-dock={!visible || undefined}
        onMouseEnter={() => {
          pointerHoveredRef.current = true;
          revealDock();
        }}
        onMouseLeave={() => {
          pointerHoveredRef.current = false;
          scheduleHide();
        }}
        onTouchStart={handleTriggerTouchStart}
        onTouchMove={handleTriggerTouchMove}
      >
        <button
          type="button"
          className="kidea-dock-indicator"
          aria-label={visible ? 'Sembunyikan Dock cepat KIDEA' : 'Tampilkan Dock cepat KIDEA'}
          aria-expanded={visible}
          onFocus={revealDock}
          onClick={() => {
            if (visible) setVisible(false);
            else revealDock();
          }}
        >
          <span aria-hidden="true" />
        </button>
      </div>

      {/* Spring-animated macOS auto-hide floating dock */}
      <div
        ref={dockPosRef}
        className="kidea-dock-position"
        data-visible={visible ? 'true' : 'false'}
        aria-hidden={!visible && !focusWithin}
        onMouseEnter={() => {
          pointerHoveredRef.current = true;
          revealDock();
        }}
        onMouseLeave={() => {
          pointerHoveredRef.current = false;
          resetMagnification();
          scheduleHide();
        }}
        onFocusCapture={() => {
          setFocusWithin(true);
          revealDock();
        }}
        onBlurCapture={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
            setFocusWithin(false);
            if (!pointerHoveredRef.current && !drawerOpen) {
              scheduleHide();
            }
          }
        }}
      >
        <nav
          ref={navRef}
          aria-label="Dock cepat KIDEA"
          className="kidea-dock"
          onPointerMove={handleDockPointerMove}
          onPointerLeave={resetMagnification}
          onKeyDown={(e) => {
            if (e.key === 'Escape' && !drawerOpen) {
              e.preventDefault();
              e.stopPropagation();
              setFocusWithin(false);
              pointerHoveredRef.current = false;
              setVisible(false);
              (document.activeElement as HTMLElement | null)?.blur?.();
              return;
            }
            moveFocus(e);
          }}
        >
          {items.map(([id, label, Icon], index) => {
            const more = id === 'menu';
            const windowId: WindowId | null =
              id === 'dashboard' || id === 'menu' ? null : (id as WindowId);
            const isOpenWindow = Boolean(
              windowId &&
                (windowId === activeWindow || (windowId === 'my-files' && activeWindow === 'files'))
            );
            const current = !activeWindow && (id === 'dashboard' || (more && otherPage));
            const hint = isOpenWindow ? 'Sedang aktif' : undefined;
            return (
              <React.Fragment key={id}>
                {!compact && index === 4 && <span className="dock-divider" aria-hidden="true" />}
                <button
                  type="button"
                  tabIndex={visible || focusWithin ? 0 : -1}
                  data-shortcut={id}
                  data-open={isOpenWindow || undefined}
                  data-active={
                    current ||
                    isOpenWindow ||
                    (more && (drawerOpen || (compact && activeWindow === 'appearance'))) ||
                    undefined
                  }
                  aria-label={label}
                  aria-current={current || isOpenWindow ? 'page' : undefined}
                  aria-description={hint}
                  title={hint ? `${label} · ${hint}` : label}
                  aria-haspopup={more ? 'dialog' : undefined}
                  aria-expanded={more ? drawerOpen : undefined}
                  aria-controls={more && drawerOpen ? 'kidea-sidebar' : undefined}
                  onClick={(event) => {
                    if (id === 'menu') {
                      onOpenDrawer();
                    } else if (id === 'appearance') {
                      onOpenPersonalization(event.currentTarget);
                    } else if (id === 'dashboard') {
                      onFocusDesktop();
                    } else if (windowId) {
                      onOpenWindow(windowId, event.currentTarget);
                    }
                    if (compact && id !== 'menu') {
                      setVisible(false);
                    }
                  }}
                >
                  <span className="horizon-tile" data-icon={id}>
                    <Icon strokeWidth={2} />
                  </span>
                  {label}
                </button>
              </React.Fragment>
            );
          })}
        </nav>
      </div>
    </>
  );
}

export const FloatingDock = memo(FloatingDockImpl);
