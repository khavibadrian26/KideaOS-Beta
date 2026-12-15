// SPDX-License-Identifier: Apache-2.0

export interface WallpaperSample {
  luminance: number; // 0..1 average WCAG relative luminance
  topLuminance: number; // 0..1 average relative luminance of top 30% (TopBar zone)
  hue: number; // 0..360 dominant hue
  saturation: number; // 0..1 dominant saturation
  tone: 'light' | 'dark';
}

export interface AdaptivePaletteTokens {
  tone: 'light' | 'dark';
  toneLabel: string;
  scrimTop: string;
  scrimBase: string;
  vars: Record<string, string>;
}

export type Rgb = [number, number, number];

const FALLBACK_SAMPLE: WallpaperSample = {
  luminance: 0.22,
  topLuminance: 0.22,
  hue: 214,
  saturation: 0.28,
  tone: 'dark',
};

// Initial calibrated samples for the 5 offline presets so first paint matches without flash
const PRESET_SAMPLES: Record<string, WallpaperSample> = {
  '2835436': { luminance: 0.36, topLuminance: 0.42, hue: 214, saturation: 0.34, tone: 'dark' }, // Fajar Alpen
  '214109': { luminance: 0.19, topLuminance: 0.24, hue: 205, saturation: 0.32, tone: 'dark' }, // Danau Pinus
  '10903696': { luminance: 0.16, topLuminance: 0.21, hue: 162, saturation: 0.44, tone: 'dark' }, // Aurora Nordland
  '28902496': { luminance: 0.49, topLuminance: 0.56, hue: 28, saturation: 0.52, tone: 'light' }, // Gurun Senja
  '31148079': { luminance: 0.14, topLuminance: 0.12, hue: 216, saturation: 0.38, tone: 'dark' }, // Tokyo Tengah Malam
};

const sampleCache = new Map<string, WallpaperSample>();

export function getPresetSample(wallpaperId: string): WallpaperSample {
  return PRESET_SAMPLES[wallpaperId] ?? FALLBACK_SAMPLE;
}

function srgbToLinear(c: number): number {
  const s = c / 255;
  return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
}

export function relativeLuminance(rgb: Rgb): number {
  return 0.2126 * srgbToLinear(rgb[0]) + 0.7152 * srgbToLinear(rgb[1]) + 0.0722 * srgbToLinear(rgb[2]);
}

export function contrastRatio(a: Rgb, b: Rgb): number {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  const lighter = Math.max(la, lb);
  const darker = Math.min(la, lb);
  return (lighter + 0.05) / (darker + 0.05);
}

export function hslToRgb(h: number, s: number, l: number): Rgb {
  const hue = ((h % 360) + 360) % 360;
  const sat = Math.max(0, Math.min(1, s));
  const lig = Math.max(0, Math.min(1, l));
  const c = (1 - Math.abs(2 * lig - 1)) * sat;
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1));
  const m = lig - c / 2;
  let r = 0;
  let g = 0;
  let b = 0;
  if (hue < 60) {
    r = c; g = x;
  } else if (hue < 120) {
    r = x; g = c;
  } else if (hue < 180) {
    g = c; b = x;
  } else if (hue < 240) {
    g = x; b = c;
  } else if (hue < 300) {
    r = x; b = c;
  } else {
    r = c; b = x;
  }
  return [
    Math.round((r + m) * 255),
    Math.round((g + m) * 255),
    Math.round((b + m) * 255),
  ];
}

export function rgbToHex(rgb: Rgb): string {
  return '#' + rgb.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, '0')).join('');
}

function rgbToRgba(rgb: Rgb, alpha: number): string {
  return `rgba(${Math.round(rgb[0])}, ${Math.round(rgb[1])}, ${Math.round(rgb[2])}, ${alpha.toFixed(2)})`;
}

function blendOver(fg: Rgb, fgAlpha: number, bg: Rgb): Rgb {
  return [
    fg[0] * fgAlpha + bg[0] * (1 - fgAlpha),
    fg[1] * fgAlpha + bg[1] * (1 - fgAlpha),
    fg[2] * fgAlpha + bg[2] * (1 - fgAlpha),
  ];
}

function rgbToHsl(r: number, g: number, b: number): { h: number; s: number; l: number } {
  const rn = r / 255;
  const gn = g / 255;
  const bn = b / 255;
  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const l = (max + min) / 2;
  if (max === min) return { h: 0, s: 0, l };
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  let h = 0;
  if (max === rn) h = (gn - bn) / d + (gn < bn ? 6 : 0);
  else if (max === gn) h = (bn - rn) / d + 2;
  else h = (rn - gn) / d + 4;
  return { h: h * 60, s, l };
}

function minContrast(fg: Rgb, surfaces: Rgb[]): number {
  return Math.min(...surfaces.map((s) => contrastRatio(fg, s)));
}

function ensureAccessibleHsl(
  hue: number,
  sat: number,
  startL: number,
  direction: 'lighter' | 'darker',
  surfaces: Rgb[],
  target = 4.5
): Rgb {
  let l = startL;
  let rgb = hslToRgb(hue, sat, l);
  for (let i = 0; i < 40; i++) {
    if (minContrast(rgb, surfaces) >= target) return rgb;
    l = direction === 'lighter' ? Math.min(0.96, l + 0.02) : Math.max(0.14, l - 0.02);
    rgb = hslToRgb(hue, sat, l);
  }
  return rgb;
}

export function computeAdaptiveTokens(
  sample: WallpaperSample,
  theme: 'dark' | 'light',
  dimPercent: number
): AdaptivePaletteTokens {
  const userDim = Math.max(0.3, Math.min(0.72, dimPercent / 100));
  const tintHue = sample.saturation < 0.12 ? 214 : sample.hue;
  // Keep neutral tint subtle (max 6-8%) so surfaces remain calm rather than painted
  const tintSatDark = sample.saturation < 0.12 ? 0.06 : 0.08;
  const tintSatLight = sample.saturation < 0.12 ? 0.04 : 0.05;

  // Avoid violet/magenta drift on neutral chrome; keep accent anchored cleanly
  const accentHue =
    sample.saturation < 0.12
      ? 214
      : tintHue >= 265 && tintHue <= 315
        ? 214
        : tintHue;
  const accentSat = theme === 'dark' ? 0.72 : 0.74;

  const isLightWall = sample.luminance >= 0.48;
  const isBrightTop = sample.topLuminance >= 0.48;

  if (theme === 'dark') {
    const wallFloor = isLightWall
      ? Math.min(0.66, 0.46 + (sample.luminance - 0.48) * 0.45)
      : Math.max(0.36, 0.32 + sample.luminance * 0.25);
    const baseOpacity = Math.max(userDim, wallFloor);
    const topOpacity = Math.min(0.72, isBrightTop ? Math.max(baseOpacity, 0.56) : baseOpacity * 0.88);

    const appRgb = hslToRgb(tintHue, tintSatDark, 0.06);
    const surfaceRgb = hslToRgb(tintHue, tintSatDark, 0.09);
    const cardRgb = hslToRgb(tintHue, tintSatDark, 0.095);
    const cardStrongRgb = hslToRgb(tintHue, tintSatDark, 0.085);
    const sidebarRgb = hslToRgb(tintHue, tintSatDark, 0.075);
    const insetRgb = hslToRgb(tintHue, tintSatDark, 0.055);

    const cardAlpha = isLightWall ? 0.94 : 0.87;
    const cardStrongAlpha = isLightWall ? 0.96 : 0.92;
    const glassBgAlpha = isLightWall ? 0.86 : 0.72;
    const glassBgStrongAlpha = isLightWall ? 0.94 : 0.88;
    const sidebarAlpha = isLightWall ? 0.94 : 0.89;
    const insetAlpha = isLightWall ? 0.84 : 0.72;

    // Worst-case white wall behind scrim ensures text stays legible even over snow/sunlight
    const scrimWallWhite = blendOver([16, 20, 28], baseOpacity, [255, 255, 255]);
    const worstCard = blendOver(cardRgb, cardAlpha, scrimWallWhite);
    const worstGlass = blendOver(cardRgb, glassBgAlpha, scrimWallWhite);
    const worstInset = blendOver(insetRgb, insetAlpha, scrimWallWhite);
    const checkSurfaces = [cardRgb, worstCard, worstGlass, worstInset];

    const textPrimary: Rgb = [243, 245, 248];
    const textSecondary = ensureAccessibleHsl(tintHue, 0.12, 0.77, 'lighter', checkSurfaces, 4.7);
    const textMuted = ensureAccessibleHsl(tintHue, 0.10, 0.65, 'lighter', [cardRgb, worstCard, worstGlass], 4.55);

    const accentRgb = ensureAccessibleHsl(accentHue, accentSat, 0.60, 'lighter', checkSurfaces, 4.6);

    // Button background uses a controlled mid-tone, guaranteeing >= 4.5:1 with either white or near-black ink
    let btnBg = hslToRgb(accentHue, Math.min(0.76, accentSat + 0.04), 0.47);
    const darkInk: Rgb = [14, 17, 23];
    const lightInk: Rgb = [255, 255, 255];
    let btnInk = contrastRatio(lightInk, btnBg) >= contrastRatio(darkInk, btnBg) ? lightInk : darkInk;
    if (contrastRatio(btnInk, btnBg) < 4.5) {
      btnBg = ensureAccessibleHsl(
        accentHue,
        accentSat,
        btnInk === lightInk ? 0.44 : 0.64,
        btnInk === lightInk ? 'darker' : 'lighter',
        [btnInk],
        4.6
      );
    }
    const btnHover =
      btnInk === lightInk
        ? hslToRgb(accentHue, accentSat, Math.max(0.24, rgbToHsl(...btnBg).l - 0.06))
        : hslToRgb(accentHue, accentSat, Math.min(0.84, rgbToHsl(...btnBg).l + 0.06));

    const toneLabel = isLightWall
      ? 'Latar terang · kontras panel & scrim diperkuat'
      : 'Latar gelap · palet netral seimbang';

    return {
      tone: isLightWall ? 'light' : 'dark',
      toneLabel,
      scrimTop: rgbToRgba(appRgb, topOpacity),
      scrimBase: rgbToRgba(appRgb, baseOpacity),
      vars: {
        '--bg-app': rgbToHex(appRgb),
        '--bg-surface': rgbToRgba(surfaceRgb, 0.97),
        '--bg-card': rgbToRgba(cardRgb, cardAlpha),
        '--bg-card-strong': rgbToRgba(cardStrongRgb, cardStrongAlpha),
        '--glass-bg': rgbToRgba(cardRgb, glassBgAlpha),
        '--glass-bg-strong': rgbToRgba(surfaceRgb, glassBgStrongAlpha),
        '--bg-sidebar': rgbToRgba(sidebarRgb, sidebarAlpha),
        '--bg-inset': rgbToRgba(insetRgb, insetAlpha),
        '--bg-search': rgbToRgba(insetRgb, 0.84),
        '--bg-elevated': 'rgba(255, 255, 255, 0.08)',
        '--bg-hover': 'rgba(255, 255, 255, 0.12)',
        '--bg-chip': 'rgba(255, 255, 255, 0.08)',
        '--border-default': 'rgba(243, 245, 248, 0.12)',
        '--border-subtle': 'rgba(243, 245, 248, 0.08)',
        '--text-primary': rgbToHex(textPrimary),
        '--text-secondary': rgbToHex(textSecondary),
        '--text-muted': rgbToHex(textMuted),
        '--accent': rgbToHex(accentRgb),
        '--accent-ink': '#FFFFFF',
        '--accent-subtle': rgbToRgba(accentRgb, 0.16),
        '--btn-primary-bg': rgbToHex(btnBg),
        '--btn-primary-hover': rgbToHex(btnHover),
        '--btn-primary-ink': rgbToHex(btnInk),
        '--nav-active-bg': rgbToRgba(accentRgb, 0.16),
        '--nav-active-border': rgbToRgba(accentRgb, 0.36),
        '--nav-active-bar': rgbToHex(accentRgb),
        '--wall-scrim-top': rgbToRgba(appRgb, topOpacity),
        '--wall-scrim-base': rgbToRgba(appRgb, baseOpacity),
      },
    };
  }

  // Light theme
  const lightWallFloor = !isLightWall
    ? Math.min(0.64, 0.44 + (0.48 - sample.luminance) * 0.42)
    : Math.max(0.32, userDim * 0.85);
  const baseOpacity = Math.max(userDim * 0.92, lightWallFloor);
  const topOpacity = Math.min(0.72, !isBrightTop ? Math.max(baseOpacity, 0.56) : baseOpacity * 0.88);

  const appRgb = hslToRgb(tintHue, tintSatLight, 0.95);
  const surfaceRgb: Rgb = [255, 255, 255];
  const cardRgb = hslToRgb(tintHue, tintSatLight, 0.985);
  const cardStrongRgb: Rgb = [255, 255, 255];
  const sidebarRgb = hslToRgb(tintHue, tintSatLight, 0.975);
  const insetRgb = hslToRgb(tintHue, tintSatLight, 0.94);

  const cardAlpha = !isLightWall ? 0.95 : 0.90;
  const cardStrongAlpha = !isLightWall ? 0.97 : 0.93;
  const glassBgAlpha = !isLightWall ? 0.90 : 0.78;
  const glassBgStrongAlpha = !isLightWall ? 0.96 : 0.90;
  const sidebarAlpha = !isLightWall ? 0.95 : 0.90;
  const insetAlpha = 0.88;

  // Worst-case black wallpaper behind light scrim
  const scrimWallBlack = blendOver(appRgb, baseOpacity, [0, 0, 0]);
  const worstCard = blendOver(cardRgb, cardAlpha, scrimWallBlack);
  const worstGlass = blendOver(cardRgb, glassBgAlpha, scrimWallBlack);
  const worstInset = blendOver(insetRgb, insetAlpha, scrimWallBlack);
  const checkSurfaces = [cardRgb, worstCard, worstGlass, worstInset];

  const textPrimary: Rgb = [17, 24, 39];
  const textSecondary = ensureAccessibleHsl(tintHue, 0.14, 0.28, 'darker', checkSurfaces, 4.8);
  const textMuted = ensureAccessibleHsl(tintHue, 0.12, 0.36, 'darker', [cardRgb, worstCard, worstGlass], 4.55);

  const accentRgb = ensureAccessibleHsl(accentHue, accentSat, 0.42, 'darker', checkSurfaces, 4.6);

  let btnBg = ensureAccessibleHsl(accentHue, accentSat, 0.42, 'darker', [[255, 255, 255]], 4.6);
  const lightInk: Rgb = [255, 255, 255];
  const btnHover = hslToRgb(accentHue, accentSat, Math.max(0.20, rgbToHsl(...btnBg).l - 0.06));

  const toneLabel = isLightWall
    ? 'Latar terang · tema terang selaras'
    : 'Latar gelap · kejernihan tema terang diperkuat';

  return {
    tone: isLightWall ? 'light' : 'dark',
    toneLabel,
    scrimTop: rgbToRgba(appRgb, topOpacity),
    scrimBase: rgbToRgba(appRgb, baseOpacity),
    vars: {
      '--bg-app': rgbToHex(appRgb),
      '--bg-surface': rgbToRgba(surfaceRgb, 0.98),
      '--bg-card': rgbToRgba(cardRgb, cardAlpha),
      '--bg-card-strong': rgbToRgba(cardStrongRgb, cardStrongAlpha),
      '--glass-bg': rgbToRgba(cardRgb, glassBgAlpha),
      '--glass-bg-strong': rgbToRgba(surfaceRgb, glassBgStrongAlpha),
      '--bg-sidebar': rgbToRgba(sidebarRgb, sidebarAlpha),
      '--bg-inset': rgbToRgba(insetRgb, insetAlpha),
      '--bg-search': 'rgba(255, 255, 255, 0.86)',
      '--bg-elevated': 'rgba(17, 24, 39, 0.05)',
      '--bg-hover': 'rgba(17, 24, 39, 0.08)',
      '--bg-chip': 'rgba(255, 255, 255, 0.78)',
      '--border-default': 'rgba(17, 24, 39, 0.11)',
      '--border-subtle': 'rgba(17, 24, 39, 0.07)',
      '--text-primary': rgbToHex(textPrimary),
      '--text-secondary': rgbToHex(textSecondary),
      '--text-muted': rgbToHex(textMuted),
      '--accent': rgbToHex(accentRgb),
      '--accent-ink': '#FFFFFF',
      '--accent-subtle': rgbToRgba(accentRgb, 0.11),
      '--btn-primary-bg': rgbToHex(btnBg),
      '--btn-primary-hover': rgbToHex(btnHover),
      '--btn-primary-ink': rgbToHex(lightInk),
      '--nav-active-bg': 'rgba(255, 255, 255, 0.90)',
      '--nav-active-border': rgbToRgba(accentRgb, 0.34),
      '--nav-active-bar': rgbToHex(accentRgb),
      '--wall-scrim-top': rgbToRgba(appRgb, topOpacity),
      '--wall-scrim-base': rgbToRgba(appRgb, baseOpacity),
    },
  };
}

export function applyAdaptiveTokens(root: HTMLElement, tokens: AdaptivePaletteTokens): void {
  root.setAttribute('data-wall-tone', tokens.tone);
  for (const [key, value] of Object.entries(tokens.vars)) {
    root.style.setProperty(key, value);
  }
}

export async function analyzeWallpaperImage(src: string): Promise<WallpaperSample> {
  const cached = sampleCache.get(src);
  if (cached) return cached;

  try {
    const img = new Image();
    img.decoding = 'async';
    img.src = src;
    await img.decode();

    const w = 24;
    const h = 16;
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    if (!ctx) return FALLBACK_SAMPLE;

    ctx.drawImage(img, 0, 0, w, h);
    const { data } = ctx.getImageData(0, 0, w, h);

    let lumSum = 0;
    let topLumSum = 0;
    let topCount = 0;
    let vx = 0;
    let vy = 0;
    let satSum = 0;
    let weightSum = 0;
    const topRows = Math.ceil(h * 0.3);

    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const idx = (y * w + x) * 4;
        const r = data[idx];
        const g = data[idx + 1];
        const b = data[idx + 2];
        const lum = relativeLuminance([r, g, b]);
        lumSum += lum;
        if (y < topRows) {
          topLumSum += lum;
          topCount++;
        }
        const hsl = rgbToHsl(r, g, b);
        const midWeight = Math.max(0, 1 - Math.abs(hsl.l - 0.5) * 1.4);
        const weight = hsl.s * midWeight;
        if (weight > 0.02) {
          const rad = (hsl.h * Math.PI) / 180;
          vx += Math.cos(rad) * weight;
          vy += Math.sin(rad) * weight;
          satSum += hsl.s * weight;
          weightSum += weight;
        }
      }
    }

    const total = w * h;
    const luminance = lumSum / total;
    const topLuminance = topCount > 0 ? topLumSum / topCount : luminance;
    let hue = 214;
    let saturation = 0.2;
    if (weightSum > 0.01) {
      hue = ((Math.atan2(vy, vx) * 180) / Math.PI + 360) % 360;
      saturation = Math.min(1, satSum / weightSum);
    }

    const result: WallpaperSample = {
      luminance,
      topLuminance,
      hue,
      saturation,
      tone: luminance >= 0.48 ? 'light' : 'dark',
    };
    sampleCache.set(src, result);
    return result;
  } catch {
    return FALLBACK_SAMPLE;
  }
}
