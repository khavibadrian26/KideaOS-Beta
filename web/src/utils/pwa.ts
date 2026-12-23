// SPDX-License-Identifier: Apache-2.0

import { useEffect, useState } from 'react';

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
}

let deferredPrompt: BeforeInstallPromptEvent | null = null;
let installedFlag = false;
let initialized = false;
let registrationFailed = false;
const listeners = new Set<() => void>();

function notifyListeners() {
  listeners.forEach((fn) => fn());
}

export function isStandalonePwa(): boolean {
  if (typeof window === 'undefined') return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return (
    window.matchMedia('(display-mode: standalone)').matches ||
    nav.standalone === true
  );
}

export function isIosBrowser(): boolean {
  if (typeof window === 'undefined') return false;
  const ua = window.navigator.userAgent || '';
  return /iphone|ipad|ipod/i.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
}

export function installGuide() {
  const ua = typeof navigator === 'undefined' ? '' : navigator.userAgent;
  if (/HarmonyOS|OpenHarmony|HuaweiBrowser/i.test(ua))
    return 'Di Huawei Browser buka menu halaman dan pilih Tambahkan ke layar utama bila tersedia. Pintasan membuka server di browser.';
  if (isIosBrowser())
    return 'Di Safari pada iPhone atau iPad, ketuk Bagikan → Tambahkan ke Layar Utama. Aktifkan Buka sebagai App Web jika tersedia.';
  if (/Android/i.test(ua))
    return 'Di Chrome Android buka menu ⋮ dan pilih Instal aplikasi atau Tambahkan ke layar utama jika tersedia.';
  if (/Macintosh|Mac OS X/i.test(ua) && /Safari/i.test(ua) && !/Chrome|Chromium|Edg/i.test(ua))
    return 'Di Safari pada macOS Sonoma 14 atau lebih baru, pilih File → Tambahkan ke Dock.';
  return 'Di komputer, gunakan ikon instalasi di bilah alamat Chrome atau Edge bila tersedia. Anda juga dapat menyimpan halaman ini sebagai markah.';
}

export function initPwaPromptCapture(): void {
  if (initialized || typeof window === 'undefined') return;
  initialized = true;
  installedFlag = isStandalonePwa();

  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault();
    deferredPrompt = e as BeforeInstallPromptEvent;
    notifyListeners();
  });

  window.addEventListener('appinstalled', () => {
    deferredPrompt = null;
    installedFlag = true;
    notifyListeners();
  });
}

export function registerServiceWorker(): void {
  if (typeof window === 'undefined' || !('serviceWorker' in navigator)) return;
  if (window.location.port === '5173') return;

  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => {
      registrationFailed = true;
      notifyListeners();
    });
  });
}

export function usePwaInstall() {
  const [canPrompt, setCanPrompt] = useState<boolean>(() => Boolean(deferredPrompt));
  const [workerError, setWorkerError] = useState(registrationFailed);
  const [isInstalled, setIsInstalled] = useState<boolean>(
    () => installedFlag || isStandalonePwa()
  );

  useEffect(() => {
    initPwaPromptCapture();
    const sync = () => {
      setCanPrompt(Boolean(deferredPrompt));
      setWorkerError(registrationFailed);
      setIsInstalled(installedFlag || isStandalonePwa());
    };
    listeners.add(sync);
    sync();

    const media = window.matchMedia('(display-mode: standalone)');
    const onMedia = () => sync();
    media.addEventListener?.('change', onMedia);

    return () => {
      listeners.delete(sync);
      media.removeEventListener?.('change', onMedia);
    };
  }, []);

  const triggerInstall = async (): Promise<'accepted' | 'dismissed' | 'unavailable'> => {
    if (!deferredPrompt) return 'unavailable';
    const ev = deferredPrompt;
    await ev.prompt();
    const choice = await ev.userChoice;
    if (choice.outcome === 'accepted') {
      deferredPrompt = null;
      installedFlag = true;
      notifyListeners();
    }
    return choice.outcome;
  };

  return {
    canPrompt,
    isInstalled,
    guide: installGuide(),
    workerError,
    isSecureContext: typeof window !== 'undefined' ? window.isSecureContext : false,
    triggerInstall,
  };
}
