// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useRef, useState } from 'react';
import { Maximize2, Minimize2, Minus, X } from 'lucide-react';

export type WindowId = 'files' | 'settings';

export interface WindowEntry {
  id: WindowId;
  title: string;
  icon: React.ComponentType<{ className?: string; strokeWidth?: number | string }>;
  content: React.ReactNode;
}

interface WindowManagerProps {
  windows: WindowEntry[];
  openIds: WindowId[];
  minimizedIds: WindowId[];
  activeId: WindowId | null;
  onFocus: (id: WindowId) => void;
  onMinimize: (id: WindowId) => void;
  onRestore: (id: WindowId) => void;
  onClose: (id: WindowId) => void;
  lastTriggerMap: React.MutableRefObject<Partial<Record<WindowId, HTMLElement | null>>>;
}

interface RectState {
  x: number;
  y: number;
  w: number;
  h: number;
  maximized: boolean;
}

function getDefaultRect(id: WindowId, vw: number, vh: number): RectState {
  const w = Math.min(id === 'files' ? 860 : 780, Math.max(460, vw - 80));
  const h = Math.min(620, Math.max(380, vh - 120));
  const offset = id === 'settings' ? 28 : 0;
  return {
    x: Math.max(24, Math.round((vw - w) / 2) + offset),
    y: Math.max(64, Math.round((vh - h) / 2) + offset),
    w,
    h,
    maximized: false,
  };
}

export const WindowManager: React.FC<WindowManagerProps> = ({
  windows,
  openIds,
  minimizedIds,
  activeId,
  onFocus,
  onMinimize,
  onRestore,
  onClose,
  lastTriggerMap,
}) => {
  const [rects, setRects] = useState<Partial<Record<WindowId, RectState>>>({});
  const [isMobile, setIsMobile] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth < 768 : false
  );
  const windowRefs = useRef<Partial<Record<WindowId, HTMLDivElement | null>>>({});
  const prevOpenRef = useRef<WindowId[]>([]);

  useEffect(() => {
    const onResize = () => setIsMobile(window.innerWidth < 768);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  // Restore keyboard focus when a window is brought back from the dock.
  useEffect(() => {
    if (!activeId || minimizedIds.includes(activeId)) return;
    const win = windowRefs.current[activeId];
    if (win && !win.contains(document.activeElement)) win.focus({ preventScroll: true });
  }, [activeId, minimizedIds]);

  // Ensure default geometry and restore focus on close.
  useEffect(() => {
    const prev = prevOpenRef.current;
    const newlyOpened = openIds.filter((id) => !prev.includes(id));
    const newlyClosed = prev.filter((id) => !openIds.includes(id));
    prevOpenRef.current = openIds;

    if (newlyOpened.length > 0) {
      setRects((cur) => {
        const next = { ...cur };
        for (const id of newlyOpened) {
          if (!next[id]) {
            next[id] = getDefaultRect(id, window.innerWidth, window.innerHeight);
          }
        }
        return next;
      });
    }

    if (newlyClosed.length > 0) {
      const lastClosed = newlyClosed[newlyClosed.length - 1];
      const trig = lastTriggerMap.current[lastClosed];
      if (trig && document.contains(trig)) {
        trig.focus();
      }
    }
  }, [openIds, lastTriggerMap]);

  // Escape closes active visible window
  useEffect(() => {
    const visibleOpen = openIds.filter((id) => !minimizedIds.includes(id));
    if (visibleOpen.length === 0) return;

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented && !document.querySelector('dialog[open]')) {
        const targetId =
          activeId && visibleOpen.includes(activeId)
            ? activeId
            : visibleOpen[visibleOpen.length - 1];
        if (targetId) {
          e.preventDefault();
          onClose(targetId);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [openIds, minimizedIds, activeId, onClose]);

  const startDrag = (id: WindowId, e: React.PointerEvent<HTMLDivElement>) => {
    if (isMobile) return;
    if ((e.target as HTMLElement).closest('button')) return;
    const rect = rects[id] ?? getDefaultRect(id, window.innerWidth, window.innerHeight);
    if (rect.maximized) return;

    onFocus(id);
    const startX = e.clientX;
    const startY = e.clientY;
    const origX = rect.x;
    const origY = rect.y;

    const onMove = (ev: PointerEvent) => {
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      const nextX = Math.min(vw - 140, Math.max(12 - rect.w + 140, origX + (ev.clientX - startX)));
      const nextY = Math.min(vh - 48, Math.max(48, origY + (ev.clientY - startY)));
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

  const toggleMaximize = (id: WindowId) => {
    onFocus(id);
    setRects((cur) => {
      const prev = cur[id] ?? getDefaultRect(id, window.innerWidth, window.innerHeight);
      return { ...cur, [id]: { ...prev, maximized: !prev.maximized } };
    });
  };

  const handleClose = (id: WindowId) => {
    onClose(id);
  };

  // Keep draft edits and folder locations when a dock shortcut minimizes a window.
  const openWindows = windows.filter(w => openIds.includes(w.id));

  return (
    <>
      {openWindows.map((win) => {
        const Icon = win.icon;
        const isActive = activeId === win.id;
        const initial = getDefaultRect(
          win.id,
          typeof window !== 'undefined' ? window.innerWidth : 1280,
          typeof window !== 'undefined' ? window.innerHeight : 800
        );
        const rect = rects[win.id] ?? initial;

        const style: React.CSSProperties = isMobile
          ? { inset: 0, zIndex: isActive ? 52 : 50 }
          : rect.maximized
          ? { left: 16, top: 'var(--topbar-height, 56px)', right: 16, bottom: 'var(--dock-clearance)', zIndex: isActive ? 45 : 42 }
          : {
              left: rect.x,
              top: rect.y,
              width: rect.w,
              height: rect.h,
              maxHeight: `max(220px, calc(100dvh - ${initial.y}px - var(--dock-clearance)))`,
              zIndex: isActive ? 45 : 42,
            };
        if (minimizedIds.includes(win.id)) style.display = 'none';

        return (
          <div
            key={win.id}
            ref={(el) => {
              windowRefs.current[win.id] = el;
            }}
            tabIndex={-1}
            role="dialog"
            aria-modal={isMobile ? true : undefined}
            aria-label={win.title}
            onMouseDown={() => onFocus(win.id)}
            style={style}
            className={`fixed flex flex-col overflow-hidden kidea-window focus:outline-none ${
              isMobile ? 'rounded-none' : 'rounded-2xl sm:rounded-3xl'
            }`}
          >
            {/* Title bar */}
            <div
              onPointerDown={(e) => startDrag(win.id, e)}
              onDoubleClick={() => {
                if (!isMobile) toggleMaximize(win.id);
              }}
              className={`px-3.5 h-12 md:h-11 border-b border-[var(--border-default)] flex items-center justify-between gap-2 shrink-0 select-none ${
                !isMobile && !rect.maximized ? 'cursor-grab active:cursor-grabbing' : ''
              }`}
            >
              <div className="flex items-center gap-2 min-w-0">
                <Icon className="w-4 h-4 text-[var(--accent)] shrink-0" strokeWidth={1.5} />
                <span className="kidea-widget-title text-[var(--text-primary)] truncate">
                  {win.title}
                </span>
              </div>

              <div className="flex items-center gap-1 shrink-0">
                {!isMobile && (
                  <>
                    <button
                      type="button"
                      onClick={() => onMinimize(win.id)}
                      className="w-8 h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                      aria-label={`Kecilkan ${win.title}`}
                      title="Kecilkan"
                    >
                      <Minus className="w-4 h-4" strokeWidth={1.5} />
                    </button>
                    <button
                      type="button"
                      onClick={() => toggleMaximize(win.id)}
                      className="w-8 h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
                      aria-label={
                        rect.maximized
                          ? `Kembalikan ukuran ${win.title}`
                          : `Maksimalkan ${win.title}`
                      }
                      title={rect.maximized ? 'Kembalikan ukuran' : 'Maksimalkan'}
                    >
                      {rect.maximized ? (
                        <Minimize2 className="w-4 h-4" strokeWidth={1.5} />
                      ) : (
                        <Maximize2 className="w-4 h-4" strokeWidth={1.5} />
                      )}
                    </button>
                  </>
                )}
                <button
                  type="button"
                  onClick={() => handleClose(win.id)}
                  className="w-11 h-11 md:w-8 md:h-8 grid place-items-center rounded-lg text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-[var(--status-danger-bg)]"
                  aria-label={`Tutup ${win.title}`}
                  title="Tutup"
                >
                  <X className="w-4 h-4" strokeWidth={1.5} />
                </button>
              </div>
            </div>

            {/* Body */}
            <div className="flex-1 min-h-0 overflow-hidden">{win.content}</div>
          </div>
        );
      })}

    </>
  );
};
