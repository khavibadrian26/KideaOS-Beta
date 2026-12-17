// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useId, useRef, useState } from 'react';
import { ChevronDown, Image as ImageIcon, RotateCcw, Upload, X } from 'lucide-react';
import {
  MAX_DIM,
  MIN_DIM,
  PEXELS_LICENSE_URL,
  WALLPAPER_PRESETS,
  type WallpaperState,
} from '../../utils/wallpaperStore';

import { setDisplayPreference, useDisplayPreferences, type DisplayPreference } from '../../utils/displayPreferences';

interface AppearanceControlsProps {
  state: WallpaperState;
  adaptiveToneLabel?: string;
  onSelectPreset: (id: string) => void;
  onDimChange: (dim: number) => void;
  onPickCustomPhoto: (file: File) => void;
  onReset: () => void;
}

export const AppearanceControls: React.FC<AppearanceControlsProps> = ({
  state,
  adaptiveToneLabel,
  onSelectPreset,
  onDimChange,
  onPickCustomPhoto,
  onReset,
}) => {
  const fileInputRef = useRef<HTMLInputElement>(null);
  const preferences = useDisplayPreferences();
  const [sessionOnly, setSessionOnly] = useState(false);
  const options: [DisplayPreference, string][] = [
    ['followMode', 'Gunakan tema terang di Mode Sederhana'],
    ['solid', 'Kurangi transparansi'],
    ['still', 'Kurangi gerakan'],
  ];
  const rangeId = useId();
  const statusId = useId();

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (file) {
      onPickCustomPhoto(file);
    }
  };

  return (
    <div className="space-y-4">
      {/* Five built-in offline wallpapers */}
      <div
        role="group"
        aria-label="Lima wallpaper bawaan"
        className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-5 gap-2.5"
      >
        {WALLPAPER_PRESETS.map((preset) => {
          const active = state.wallId === preset.id;
          return (
            <button
              key={preset.id}
              type="button"
              aria-pressed={active}
              onClick={() => onSelectPreset(preset.id)}
              className={`group rounded-xl border p-1.5 min-h-[44px] text-left transition-colors min-w-0 ${
                active
                  ? 'border-[var(--accent)] bg-[var(--accent-subtle)]'
                  : 'border-[var(--border-default)] bg-[var(--bg-inset)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              <img
                src={preset.thumb}
                alt=""
                loading="lazy"
                className="block w-full aspect-[1.55] object-cover rounded-lg bg-[var(--bg-elevated)]"
              />
              <span className="mt-1.5 block px-1 text-xs font-medium leading-snug text-[var(--text-primary)] line-clamp-2 min-h-8">
                {preset.name}
              </span>
            </button>
          );
        })}
      </div>

      {/* Dim slider + custom local photo + Reset */}
      <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
        <label
          htmlFor={rangeId}
          className="inline-flex items-center gap-3 text-xs font-medium text-[var(--text-primary)]"
        >
          <span>Redupkan</span>
          <input
            id={rangeId}
            type="range"
            min={MIN_DIM}
            max={MAX_DIM}
            value={state.dim}
            onChange={(e) => onDimChange(Number(e.target.value))}
            className="w-28 sm:w-32 accent-[var(--accent)] cursor-pointer"
          />
          <output
            htmlFor={rangeId}
            className="w-9 text-right text-xs font-medium tabular-nums text-[var(--text-secondary)]"
          >
            {state.dim}%
          </output>
        </label>

        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp,image/avif"
            tabIndex={-1}
            className="sr-only"
            aria-label="Pilih file foto pribadi"
            onChange={handleFileChange}
          />
          <button
            type="button"
            onClick={() => fileInputRef.current?.click()}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <Upload className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Pilih foto sendiri</span>
          </button>
          <button
            type="button"
            onClick={onReset}
            className="kidea-btn-secondary inline-flex items-center gap-2 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
          >
            <RotateCcw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Reset</span>
          </button>
        </div>
      </div>

      {/* Live status & local privacy guarantee */}
      <div
        id={statusId}
        role="status"
        aria-live="polite"
        className={`flex items-center gap-2 text-xs min-h-[1.25rem] ${
          state.storageWarning
            ? 'text-[var(--status-warning)]'
            : 'text-[var(--text-secondary)]'
        }`}
      >
        <ImageIcon className="w-4 h-4 shrink-0 text-[var(--text-muted)]" strokeWidth={1.5} />
        <span>
          {state.wallId === 'custom' && (
            <strong className="font-medium text-[var(--text-primary)] mr-1.5">
              [Foto pribadi aktif]
            </strong>
          )}
          {state.statusMessage}
        </span>
      </div>
      {adaptiveToneLabel && (
        <p className="text-xs text-[var(--text-muted)]">{adaptiveToneLabel}</p>
      )}

      <fieldset className="horizon-options">
        <legend>Preferensi tampilan</legend>
        {options.map(([key, label]) => <label key={key}>
          {label}
          <input type="checkbox" role="switch" checked={preferences[key]}
            onChange={e => setSessionOnly(!setDisplayPreference(key, e.target.checked))} />
        </label>)}
        {sessionOnly && <p role="status">Preferensi hanya berlaku untuk sesi ini. Penyimpanan browser tidak tersedia.</p>}
      </fieldset>
      {/* Photo credits & source links */}
      <details className="border-t border-[var(--border-subtle)] pt-3 text-xs text-[var(--text-secondary)] group">
        <summary className="cursor-pointer list-none inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)] hover:text-[var(--accent)]">
          <ChevronDown
            className="w-4 h-4 text-[var(--text-muted)] transition-transform group-open:rotate-180"
            strokeWidth={1.5}
          />
          <span>Sumber foto dan lisensi</span>
        </summary>
        <div className="mt-2.5 space-y-2 pl-5">
          <ul className="space-y-1 list-disc pl-4">
            {WALLPAPER_PRESETS.map((preset) => (
              <li key={preset.id}>
                <a
                  href={preset.sourceUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-[var(--accent)] underline underline-offset-2 hover:opacity-85"
                >
                  {preset.name}
                </a>{' '}
                <span className="text-[var(--text-muted)]">· {preset.author}</span>
              </li>
            ))}
          </ul>
          <p className="text-[var(--text-muted)]">
            Foto disimpan secara lokal untuk penggunaan offline.{' '}
            <a
              href={PEXELS_LICENSE_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="text-[var(--accent)] underline underline-offset-2 hover:opacity-85"
            >
              Lisensi Pexels
            </a>
            .
          </p>
        </div>
      </details>
    </div>
  );
};

interface PersonalizationModalProps {
  open: boolean;
  onClose: () => void;
  triggerRef?: React.RefObject<HTMLButtonElement>;
  state: WallpaperState;
  adaptiveToneLabel?: string;
  onSelectPreset: (id: string) => void;
  onDimChange: (dim: number) => void;
  onPickCustomPhoto: (file: File) => void;
  onReset: () => void;
}

const FOCUSABLE_SELECTOR =
  'button:not([disabled]), a[href], input:not([disabled]):not([tabindex="-1"]), summary, [tabindex]:not([tabindex="-1"])';

export const PersonalizationModal: React.FC<PersonalizationModalProps> = ({
  open,
  onClose,
  triggerRef,
  state,
  adaptiveToneLabel,
  onSelectPreset,
  onDimChange,
  onPickCustomPhoto,
  onReset,
}) => {
  const dialogRef = useRef<HTMLDivElement>(null);
  const closeBtnRef = useRef<HTMLButtonElement>(null);
  const wasOpenRef = useRef(false);
  const opener = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (open) {
      if (!wasOpenRef.current) opener.current = document.activeElement as HTMLElement;
      wasOpenRef.current = true;
      const timer = window.setTimeout(() => {
        closeBtnRef.current?.focus();
      }, 0);

      const handleKeyDown = (e: KeyboardEvent) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          onClose();
          return;
        }
        if (e.key === 'Tab' && dialogRef.current) {
          const focusables = Array.from(
            dialogRef.current.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)
          ).filter((el) => el.offsetParent !== null);
          if (focusables.length === 0) return;
          const first = focusables[0];
          const last = focusables[focusables.length - 1];
          if (e.shiftKey && document.activeElement === first) {
            e.preventDefault();
            last.focus();
          } else if (!e.shiftKey && document.activeElement === last) {
            e.preventDefault();
            first.focus();
          }
        }
      };

      window.addEventListener('keydown', handleKeyDown);
      return () => {
        window.clearTimeout(timer);
        window.removeEventListener('keydown', handleKeyDown);
      };
    } else if (wasOpenRef.current) {
      wasOpenRef.current = false;
      const triggerEl = opener.current?.isConnected && opener.current !== document.body
        ? opener.current : triggerRef?.current;
      if (triggerEl && triggerEl.offsetParent !== null) {
        triggerEl.focus();
      }
    }
  }, [open, onClose, triggerRef]);

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-3 sm:p-4"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-labelledby="personalization-title"
    >
      <div
        ref={dialogRef}
        className="kidea-glass-dialog w-full max-w-[760px] max-h-[88dvh] overflow-y-auto overscroll-contain p-4 sm:p-5 space-y-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2
              id="personalization-title"
              className="text-base font-medium text-[var(--text-primary)]"
            >
              Personalisasi
            </h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              Pilih wallpaper seluruh antarmuka. Perubahan langsung terlihat dan tersimpan di browser ini.
            </p>
          </div>
          <button
            ref={closeBtnRef}
            type="button"
            onClick={onClose}
            className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs shrink-0"
          >
            <X className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span>Selesai</span>
          </button>
        </div>

        <AppearanceControls
          state={state}
          adaptiveToneLabel={adaptiveToneLabel}
          onSelectPreset={onSelectPreset}
          onDimChange={onDimChange}
          onPickCustomPhoto={onPickCustomPhoto}
          onReset={onReset}
        />
      </div>
    </div>
  );
};
