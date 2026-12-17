// SPDX-License-Identifier: Apache-2.0

export interface WallpaperPreset {
  id: string;
  name: string;
  subtitle: string;
  swatch: string;
}

export interface WallpaperState {
  wallId: string;
  customPhoto: string | null;
  dim: number;
  live: boolean;
  statusMessage: string;
  storageWarning: boolean;
}

export interface CustomPhotoResult {
  ok: boolean;
  persisted: boolean;
  dataUrl?: string;
  message: string;
}

export const DEFAULT_WALLPAPER_ID = 'kidea-deep';
export const DEFAULT_DIM = 32;
export const DEFAULT_LIVE_WALLPAPER = true;
export const MIN_DIM = 0;
export const MAX_DIM = 72;

export const STORAGE_KEYS = {
  id: 'kideaos.glass.wall.v1',
  photo: 'kideaos.glass.custom.v1',
  dim: 'kideaos.glass.dim.v1',
  live: 'kideaos.glass.live.v1',
} as const;

export const WALLPAPER_PRESETS: WallpaperPreset[] = [
  {
    id: 'kidea-deep',
    name: 'Kidea Deep',
    subtitle: 'Ambient Mesh',
    swatch:
      'radial-gradient(circle at 22% 24%, rgba(14, 58, 117, 0.95) 0%, transparent 58%), radial-gradient(circle at 78% 76%, rgba(13, 148, 136, 0.78) 0%, transparent 56%), linear-gradient(135deg, #060B18 0%, #091834 100%)',
  },
  {
    id: 'aurora-silk',
    name: 'Aurora Silk',
    subtitle: 'Silk Ribbons',
    swatch:
      'radial-gradient(circle at 26% 28%, rgba(20, 184, 166, 0.82) 0%, transparent 56%), radial-gradient(circle at 76% 68%, rgba(109, 40, 217, 0.85) 0%, transparent 58%), linear-gradient(135deg, #07091A 0%, #101433 100%)',
  },
  {
    id: 'twilight-dusk',
    name: 'Twilight Dusk',
    subtitle: 'Warm Glow',
    swatch:
      'radial-gradient(circle at 24% 30%, rgba(157, 23, 77, 0.86) 0%, transparent 58%), radial-gradient(circle at 78% 72%, rgba(234, 88, 12, 0.80) 0%, transparent 56%), linear-gradient(135deg, #131530 0%, #1E183A 100%)',
  },
  {
    id: 'obsidian-minimal',
    name: 'Obsidian Minimal',
    subtitle: 'Dark Slate',
    swatch:
      'radial-gradient(circle at 30% 28%, rgba(56, 189, 248, 0.35) 0%, transparent 54%), radial-gradient(circle at 74% 72%, rgba(30, 41, 59, 0.95) 0%, transparent 62%), linear-gradient(135deg, #090D16 0%, #111827 100%)',
  },
  {
    id: 'forest-mist',
    name: 'Forest Mist',
    subtitle: 'Emerald Waves',
    swatch:
      'radial-gradient(circle at 24% 32%, rgba(6, 95, 70, 0.92) 0%, transparent 58%), radial-gradient(circle at 76% 70%, rgba(45, 212, 191, 0.42) 0%, transparent 56%), linear-gradient(135deg, #051410 0%, #08231B 100%)',
  },
];

const ACCEPTED_TYPES = new Set([
  'image/jpeg',
  'image/png',
  'image/webp',
  'image/avif',
]);
const MAX_UPLOAD_BYTES = 12 * 1024 * 1024;

export function safeRead(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function safeWrite(key: string, value: string): boolean {
  try {
    window.localStorage.setItem(key, value);
    return true;
  } catch {
    return false;
  }
}

export function safeRemove(key: string): void {
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Ignore storage access errors
  }
}

export function clampDim(value: unknown): number {
  const num = Number(value);
  if (!Number.isFinite(num)) return DEFAULT_DIM;
  return Math.min(MAX_DIM, Math.max(MIN_DIM, Math.round(num)));
}

export function isValidCustomPhoto(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.startsWith('data:image/jpeg;base64,') &&
    value.length < 5_000_000
  );
}

export function loadWallpaperState(): WallpaperState {
  const rawId = safeRead(STORAGE_KEYS.id);
  const savedPhoto = safeRead(STORAGE_KEYS.photo);
  const savedDim = clampDim(safeRead(STORAGE_KEYS.dim) ?? DEFAULT_DIM);
  const savedLive = safeRead(STORAGE_KEYS.live);
  const customPhoto = isValidCustomPhoto(savedPhoto) ? savedPhoto : null;

  const isPreset = WALLPAPER_PRESETS.some((p) => p.id === rawId);
  let wallId: string;
  if (rawId === 'custom' && customPhoto) {
    wallId = 'custom';
  } else if (isPreset && rawId) {
    wallId = rawId;
  } else {
    wallId = DEFAULT_WALLPAPER_ID;
    // Automatically migrate removed legacy IDs or broken custom references to kidea-deep
    if (rawId !== null && rawId !== DEFAULT_WALLPAPER_ID) {
      safeWrite(STORAGE_KEYS.id, DEFAULT_WALLPAPER_ID);
    }
  }

  return {
    wallId,
    customPhoto,
    dim: savedDim,
    live: savedLive !== 'false' && savedLive !== '0',
    statusMessage: 'Foto pribadi tetap di perangkat ini.',
    storageWarning: false,
  };
}

export function resolveActiveWallpaper(state: WallpaperState): {
  id: string;
  name: string;
  src: string | null;
  position: string;
  isCustom: boolean;
} {
  if (state.wallId === 'custom' && isValidCustomPhoto(state.customPhoto)) {
    return {
      id: 'custom',
      name: 'Foto pribadi',
      src: state.customPhoto,
      position: 'center center',
      isCustom: true,
    };
  }
  const preset =
    WALLPAPER_PRESETS.find((p) => p.id === state.wallId) ?? WALLPAPER_PRESETS[0];
  return {
    id: preset.id,
    name: preset.name,
    src: null,
    position: 'center center',
    isCustom: false,
  };
}

function encodeImageScaled(
  img: HTMLImageElement,
  maxDim: number,
  quality: number
): string {
  const longest = Math.max(img.naturalWidth || 1, img.naturalHeight || 1);
  const scale = Math.min(1, maxDim / longest);
  const width = Math.max(1, Math.round(img.naturalWidth * scale));
  const height = Math.max(1, Math.round(img.naturalHeight * scale));
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    throw new Error('Canvas 2D context unavailable');
  }
  ctx.fillStyle = '#101b34';
  ctx.fillRect(0, 0, width, height);
  ctx.drawImage(img, 0, 0, width, height);
  return canvas.toDataURL('image/jpeg', quality);
}

/**
 * Resize and encode a local photo strictly on-device without uploading to the server.
 */
export async function processCustomWallpaperFile(
  file: File
): Promise<CustomPhotoResult> {
  if (!ACCEPTED_TYPES.has(file.type) || file.size > MAX_UPLOAD_BYTES) {
    return {
      ok: false,
      persisted: false,
      message: 'Pilih gambar JPG, PNG, WebP, atau AVIF hingga 12 MB.',
    };
  }

  const objectUrl = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = objectUrl;
    await img.decode();

    let dataUrl = encodeImageScaled(img, 1600, 0.77);
    let persisted = safeWrite(STORAGE_KEYS.photo, dataUrl);

    if (!persisted) {
      // Retry at a smaller resolution and quality before giving up persistence
      const compactUrl = encodeImageScaled(img, 1200, 0.6);
      persisted = safeWrite(STORAGE_KEYS.photo, compactUrl);
      if (persisted) {
        dataUrl = compactUrl;
      }
    }

    if (persisted) {
      const idSaved = safeWrite(STORAGE_KEYS.id, 'custom');
      return {
        ok: true,
        persisted: idSaved,
        dataUrl,
        message: idSaved
          ? 'Foto pribadi aktif dan tersimpan di perangkat ini.'
          : 'Foto pribadi aktif untuk sesi ini. Browser membatasi penyimpanan.',
      };
    }

    return {
      ok: true,
      persisted: false,
      dataUrl,
      message:
        'Penyimpanan browser penuh. Foto pribadi aktif untuk sesi ini saja dan tidak tersimpan setelah muat ulang.',
    };
  } catch {
    return {
      ok: false,
      persisted: false,
      message: 'Gambar tidak dapat dibuka. Coba file lain.',
    };
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}
