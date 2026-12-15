// SPDX-License-Identifier: Apache-2.0

export interface WallpaperPreset {
  id: string;
  name: string;
  src: string;
  thumb: string;
  position: string;
  author: string;
  sourceUrl: string;
}

export interface WallpaperState {
  wallId: string;
  customPhoto: string | null;
  dim: number;
  statusMessage: string;
  storageWarning: boolean;
}

export interface CustomPhotoResult {
  ok: boolean;
  persisted: boolean;
  dataUrl?: string;
  message: string;
}

export const DEFAULT_WALLPAPER_ID = '2835436';
export const DEFAULT_DIM = 49;
export const MIN_DIM = 30;
export const MAX_DIM = 72;
export const PEXELS_LICENSE_URL = 'https://www.pexels.com/license/';

export const STORAGE_KEYS = {
  id: 'kideaos.glass.wall.v1',
  photo: 'kideaos.glass.custom.v1',
  dim: 'kideaos.glass.dim.v1',
} as const;

export const WALLPAPER_PRESETS: WallpaperPreset[] = [
  {
    id: '2835436',
    name: 'Fajar Alpen',
    src: '/wallpapers/fajar-alpen.jpg',
    thumb: '/wallpapers/fajar-alpen-thumb.jpg',
    position: 'center 47%',
    author: 'Francesco Ungaro',
    sourceUrl: 'https://www.pexels.com/photo/photo-of-snow-capped-mountains-during-dawn-2835436/',
  },
  {
    id: '214109',
    name: 'Danau Pinus',
    src: '/wallpapers/danau-pinus.jpg',
    thumb: '/wallpapers/danau-pinus-thumb.jpg',
    position: 'center 50%',
    author: 'Photo Collections',
    sourceUrl: 'https://www.pexels.com/photo/dark-dawn-environment-evening-214109/',
  },
  {
    id: '10903696',
    name: 'Aurora Nordland',
    src: '/wallpapers/aurora-nordland.jpg',
    thumb: '/wallpapers/aurora-nordland-thumb.jpg',
    position: 'center 42%',
    author: 'stein egil liland',
    sourceUrl:
      'https://www.pexels.com/photo/green-aurora-lights-over-snow-covered-mountain-during-night-time-10903696/',
  },
  {
    id: '28902496',
    name: 'Gurun Senja',
    src: '/wallpapers/gurun-senja.jpg',
    thumb: '/wallpapers/gurun-senja-thumb.jpg',
    position: 'center 50%',
    author: 'Mo Eid',
    sourceUrl: 'https://www.pexels.com/photo/aerial-view-of-desert-sand-dunes-at-sunset-28902496/',
  },
  {
    id: '31148079',
    name: 'Tokyo Tengah Malam',
    src: '/wallpapers/tokyo-tengah-malam.jpg',
    thumb: '/wallpapers/tokyo-tengah-malam-thumb.jpg',
    position: 'center 45%',
    author: 'Rhys Abel',
    sourceUrl:
      'https://www.pexels.com/photo/tokyo-city-skyline-at-night-aerial-view-31148079/',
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
  const savedId = safeRead(STORAGE_KEYS.id) || DEFAULT_WALLPAPER_ID;
  const savedPhoto = safeRead(STORAGE_KEYS.photo);
  const savedDim = clampDim(safeRead(STORAGE_KEYS.dim) ?? DEFAULT_DIM);
  const customPhoto = isValidCustomPhoto(savedPhoto) ? savedPhoto : null;

  const isPreset = WALLPAPER_PRESETS.some((p) => p.id === savedId);
  const wallId =
    savedId === 'custom' && customPhoto
      ? 'custom'
      : isPreset
      ? savedId
      : DEFAULT_WALLPAPER_ID;

  return {
    wallId,
    customPhoto,
    dim: savedDim,
    statusMessage: 'Foto pribadi tetap di perangkat ini.',
    storageWarning: false,
  };
}

export function resolveActiveWallpaper(state: WallpaperState): {
  id: string;
  name: string;
  src: string;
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
    src: preset.src,
    position: preset.position,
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
