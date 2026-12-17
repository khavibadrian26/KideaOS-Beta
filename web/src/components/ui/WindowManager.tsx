// SPDX-License-Identifier: Apache-2.0

import React, { memo, useCallback, useEffect, useRef, useState } from 'react';
import { Maximize2, Minimize2, X } from 'lucide-react';
import type { NavPage } from '../../types';
import { ErrorBoundary } from './ErrorBoundary';
import './WindowManager.css';

export type WindowId = Exclude<NavPage, 'dashboard'> | 'appearance' | 'files';

export interface WindowOrigin {
  x: number;
  y: number;
}

export interface WindowEntry {
  id: WindowId;
  title: string;
  icon: React.ComponentType<{ className?: string; strokeWidth?: number | string }>;
  size?: 'compact' | 'medium' | 'wide' | 'store';
  noBodyPadding?: boolean;
  content: React.ReactNode;
}

interface WindowManagerProps {
  windowEntry: WindowEntry | null;
  originMap: React.MutableRefObject<Partial<Record<WindowId, WindowOrigin>>>;
  sidebarOffset?: number;
  onClose: () => void;
  lastTriggerMap: React.MutableRefObject<Partial<Record<WindowId, HTMLElement | null>>>;
  onCoverageChange?: (covered: boolean) => void;
}

interface RectState {
  x: number;
  y: number;
  w: number;
  h: number;
  maximized: boolean;
}

const EXIT_DURATION_MS = 220;

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined') return true;
  if (document.documentElement.dataset.motion === 'reduce') return true;
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function defaultSizeFor(size: WindowEntry['size'] = 'medium', id: WindowId): [number, number] {
  if (id === 'applications' || size === 'store') return [980, 640];
  if (size === 'compact' || id === 'appearance' || id === 'help' || id === 'activity') return [680, 520];
  if (
    size === 'wide' ||
    id === 'setup' ||
    id === 'storage' ||
    id === 'servers' ||
    id === 'containers' ||
    id === 'monitoring' ||
    id === 'diagnostics' ||
    id === 'logs' ||
    id === 'my-files' ||
    id === 'files' ||
    id === 'terminal'
  ) {
    return [880, 600];
  }
  return [780, 560];
}

function getDefaultRect(
  id: WindowId,
  size: WindowEntry['size'],
  vw: number,
  vh: number,
  sidebarOffset: number
): RectState {
  const topSpace = 62;
  const sideMargin = 24;
  const availW = Math.min(1040, Math.max(420, vw - sidebarOffset - sideMargin * 2));
  const availH = Math.min(680, Math.max(360, vh - topSpace - 36));
  const [prefW, prefH] = defaultSizeFor(size, id);
  const w = Math.min(prefW, availW);
  const h = Math.min(prefH, availH);
  const totalAvailW = Math.max(420, vw - sidebarOffset - sideMargin * 2);
  const totalAvailH = Math.max(360, vh - topSpace - 24);
  const x = sidebarOffset + sideMargin + Math.round((totalAvailW - w) / 2);
  const y = topSpace + Math.round((totalAvailH - h) / 2);
  return {
    x: Math.max(sidebarOffset + 12, Math.min(vw - w - 12, x)),
    y: Math.max(topSpace, Math.min(vh - h - 12, y)),
    w,
    h,
    maximized: false,
  };
}

const WindowManagerImpl: React.FC<WindowManagerProps> = ({
  windowEntry,
  originMap,
  sidebarOffset = 0,
  onClose,
  lastTriggerMap,
  onCoverageChange,
}) => {
  const [rects, setRects] = useState<Partial<Record<WindowId, RectState>>>({});
  const [closing, setClosing] = useState(false);
  const [isMobile, setIsMobile] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth < 768 : false
  );
  const windowRef = useRef<HTMLDivElement | null>(null);
  const exitTimerRef = useRef<number | null>(null);
  const prevWinIdRef = useRef<WindowId | null>(null);

  useEffect(() => {
    const onResize = () => setIsMobile(window.innerWidth < 768);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  useEffect(() => {
    return () => {
      if (exitTimerRef.current !== null) {
        window.clearTimeout(exitTimerRef.current);
      }
    };
  }, []);

  // Track window transitions cleanly: cancel stale exit timers when switching, focus new window,
  // and restore trigger focus only when returning completely to desktop (null).
  useEffect(() => {
    const prevId = prevWinIdRef.current;
    const nextId = windowEntry?.id ?? null;
    prevWinIdRef.current = nextId;

    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
      exitTimerRef.current = null;
    }
    setClosing(false);

    if (nextId && windowEntry) {
      setRects((cur) => {
        if (cur[nextId]) return cur;
        return {
          ...cur,
          [nextId]: getDefaultRect(
            nextId,
            windowEntry.size,
            window.innerWidth,
            window.innerHeight,
            sidebarOffset
          ),
        };
      });
      const el = windowRef.current;
      if (el && !el.contains(document.activeElement)) {
        el.focus({ preventScroll: true });
      }
    } else if (prevId && !nextId) {
      const trig = lastTriggerMap.current[prevId];
      if (trig && document.contains(trig)) {
        trig.focus();
      }
    }
  }, [windowEntry?.id, sidebarOffset, lastTriggerMap]);

  const triggerClose = useCallback(() => {
    if (!windowEntry) return;
    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
      exitTimerRef.current = null;
    }
    if (prefersReducedMotion()) {
      onClose();
      return;
    }
    setClosing(true);
    exitTimerRef.current = window.setTimeout(() => {
      exitTimerRef.current = null;
      setClosing(false);
      onClose();
    }, EXIT_DURATION_MS);
  }, [windowEntry, onClose]);

  // Escape closes active window unless a higher modal dialog is open.
  useEffect(() => {
    if (!windowEntry) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      if (document.querySelector('dialog[open]')) return;
      if (document.querySelector('[role="dialog"][aria-modal="true"]:not(.kidea-window)')) return;
      e.preventDefault();
      triggerClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [windowEntry, triggerClose]);

  const startDrag = (id: WindowId, size: WindowEntry['size'], e: React.PointerEvent<HTMLDivElement>) => {
    if (isMobile) return;
    if ((e.target as HTMLElement).closest('button')) return;
    const rect = rects[id] ?? getDefaultRect(id, size, window.innerWidth, window.innerHeight, sidebarOffset);
    if (rect.maximized) return;

    const startX = e.clientX;
    const startY = e.clientY;
    const origX = rect.x;
    const origY = rect.y;

    const onMove = (ev: PointerEvent) => {
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      const minX = Math.max(12 - rect.w + 140, sidebarOffset + 12 - rect.w + 140);
      const nextX = Math.min(vw - 140, Math.max(minX, origX + (ev.clientX - startX)));
      const nextY = Math.min(vh - 48, Math.max(56, origY + (ev.clientY - startY)));
      setRects((cur) => ({
        ...cur,
        [id]: { ...(cur[id] ?? rect), x: nextX, y: nextY },
      }));
    };

    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  };

  const toggleMaximize = (id: WindowId, size?: WindowEntry['size']) => {
    setRects((cur) => {
      const prev = cur[id] ?? getDefaultRect(id, size, window.innerWidth, window.innerHeight, sidebarOffset);
      return { ...cur, [id]: { ...prev, maximized: !prev.maximized } };
    });
  };

  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  const activeRect = windowEntry
    ? rects[windowEntry.id] ?? getDefaultRect(windowEntry.id, windowEntry.size, vw, vh, sidebarOffset)
    : null;
  const isCoveringDesktop = Boolean(windowEntry && !closing && (isMobile || activeRect?.maximized));

  useEffect(() => {
    onCoverageChange?.(isCoveringDesktop);
  }, [isCoveringDesktop, onCoverageChange]);

  useEffect(() => {
    return () => {
      onCoverageChange?.(false);
    };
  }, [onCoverageChange]);

  if (!windowEntry || !activeRect) return null;

  const win = windowEntry;
  const Icon = win.icon;
  const rect = activeRect;

  const origin = originMap.current[win.id];
  const originX = origin ? Math.max(0, Math.min(rect.w, origin.x - rect.x)) : Math.round(rect.w / 2);
  const originY = origin ? Math.max(0, Math.min(rect.h, origin.y - rect.y)) : Math.round(rect.h / 2);

  const style: React.CSSProperties = isMobile
    ? {
        inset: 0,
        zIndex: 64,
        transformOrigin: origin ? `${Math.round(origin.x)}px ${Math.round(origin.y)}px` : 'center center',
      }
    : rect.maximized
      ? {
          left: sidebarOffset + 12,
          top: 'calc(var(--topbar-height, 56px) + 10px)',
          right: 12,
          bottom: 12,
          zIndex: 48,
          transformOrigin: 'center center',
        }
      : {
          left: Math.max(sidebarOffset + 12, Math.min(vw - 160, rect.x)),
          top: Math.max(60, rect.y),
          width: Math.min(rect.w, Math.max(360, vw - sidebarOffset - 24)),
          height: rect.h,
          maxHeight: `max(240px, calc(100dvh - ${Math.max(60, rect.y)}px - 14px))`,
          zIndex: 48,
          transformOrigin: `${originX}px ${originY}px`,
        };

  return (
    <div
      key={win.id}
      ref={windowRef}
      tabIndex={-1}
      role="dialog"
      aria-modal={isMobile ? true : undefined}
      aria-label={win.title}
      data-active="true"
      data-mobile={isMobile || undefined}
      data-closing={closing || undefined}
      data-padding={win.noBodyPadding ? 'none' : undefined}
      style={style}
      className="kidea-window focus:outline-none"
    >
      {/* Windows-style Title Bar: Title Left + Expand/Close Right */}
      <div
        onPointerDown={(e) => startDrag(win.id, win.size, e)}
        onDoubleClick={() => {
          if (!isMobile) toggleMaximize(win.id, win.size);
        }}
        className={`kidea-window-titlebar ${
          !isMobile && !rect.maximized ? 'cursor-grab active:cursor-grabbing' : ''
        }`}
      >
        <div className="kidea-window-title">
          <Icon strokeWidth={1.75} />
          <span className="truncate">{win.title}</span>
        </div>

        <div className="kidea-window-controls" role="group" aria-label="Kontrol jendela">
          {!isMobile && (
            <button
              type="button"
              data-control="maximize"
              onClick={() => toggleMaximize(win.id, win.size)}
              className="kidea-window-ctrl"
              aria-label={
                rect.maximized ? `Kembalikan ukuran ${win.title}` : `Perbesar ${win.title}`
              }
              title={rect.maximized ? 'Kembalikan ukuran' : 'Perbesar'}
            >
              {rect.maximized ? (
                <Minimize2 className="w-4 h-4" strokeWidth={1.75} />
              ) : (
                <Maximize2 className="w-4 h-4" strokeWidth={1.75} />
              )}
            </button>
          )}
          <button
            type="button"
            data-control="close"
            onClick={triggerClose}
            className="kidea-window-ctrl"
            aria-label={`Tutup ${win.title}`}
            title="Tutup (Esc)"
          >
            <X className="w-4 h-4" strokeWidth={1.85} />
          </button>
        </div>
      </div>

      {/* Body */}
      <div className="kidea-window-body">
        <ErrorBoundary
          variant="window"
          resetKey={win.id}
          title={win.title}
          onCloseWindow={triggerClose}
        >
          {win.content}
        </ErrorBoundary>
      </div>
    </div>
  );
};

export const WindowManager = memo(WindowManagerImpl);
