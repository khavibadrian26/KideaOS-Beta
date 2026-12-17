// SPDX-License-Identifier: Apache-2.0

import React, { memo, useEffect, useRef, useState } from 'react';
import './LiveWallpaper.css';

export interface LiveWallpaperProps {
  id: string;
  src: string | null;
  position: string;
  isCustom: boolean;
  live: boolean;
  reducedMotion?: boolean;
  paused?: boolean;
}

interface WallpaperLayer {
  seq: number;
  id: string;
  src: string | null;
  position: string;
  isCustom: boolean;
}

const CROSSFADE_MS = 680;

function renderLayerContent(layer: WallpaperLayer) {
  if (layer.isCustom && layer.src) {
    return (
      <div
        className="kidea-live-wall-custom"
        style={{
          backgroundImage: `url("${layer.src}")`,
          backgroundPosition: layer.position,
        }}
      />
    );
  }
  return (
    <div className="kidea-live-wall-canvas">
      <div className="kidea-live-orb kidea-live-orb--1" />
      <div className="kidea-live-orb kidea-live-orb--2" />
      <div className="kidea-live-orb kidea-live-orb--3" />
      <div className="kidea-live-orb kidea-live-orb--4" />
      <div className="kidea-live-grain" />
    </div>
  );
}

const LiveWallpaperImpl: React.FC<LiveWallpaperProps> = ({
  id,
  src,
  position,
  isCustom,
  live,
  reducedMotion = false,
  paused = false,
}) => {
  const [tabHidden, setTabHidden] = useState<boolean>(() =>
    typeof document !== 'undefined' ? document.visibilityState !== 'visible' : false
  );
  const [fullscreenActive, setFullscreenActive] = useState<boolean>(() =>
    typeof document !== 'undefined' ? Boolean(document.fullscreenElement) : false
  );
  const [osReducedMotion, setOsReducedMotion] = useState<boolean>(() =>
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
      : false
  );

  const motionReduced = Boolean(reducedMotion || osReducedMotion);
  const motionReducedRef = useRef(motionReduced);
  motionReducedRef.current = motionReduced;

  const seqRef = useRef(1);
  const fadeTimerRef = useRef<number | null>(null);
  const [currentLayer, setCurrentLayer] = useState<WallpaperLayer>(() => ({
    seq: 1,
    id,
    src,
    position,
    isCustom,
  }));
  const [prevLayer, setPrevLayer] = useState<WallpaperLayer | null>(null);
  const currentRef = useRef(currentLayer);
  currentRef.current = currentLayer;

  // Auto-pause when tab is hidden / minimized
  useEffect(() => {
    const onVisibilityChange = () => {
      setTabHidden(document.visibilityState !== 'visible');
    };
    document.addEventListener('visibilitychange', onVisibilityChange);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
    };
  }, []);

  // Auto-pause when browser enters native fullscreen
  useEffect(() => {
    const onFullscreenChange = () => {
      setFullscreenActive(Boolean(document.fullscreenElement));
    };
    document.addEventListener('fullscreenchange', onFullscreenChange);
    return () => {
      document.removeEventListener('fullscreenchange', onFullscreenChange);
    };
  }, []);

  // Respect OS-level prefers-reduced-motion changes live
  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    const onChange = (e: MediaQueryListEvent) => setOsReducedMotion(e.matches);
    setOsReducedMotion(mq.matches);
    mq.addEventListener('change', onChange);
    return () => {
      mq.removeEventListener('change', onChange);
    };
  }, []);

  // Crossfade smoothly when active preset or custom photo changes
  useEffect(() => {
    const cur = currentRef.current;
    if (cur.id === id && cur.src === src && cur.isCustom === isCustom) {
      if (cur.position !== position) {
        setCurrentLayer((prev) => ({ ...prev, position }));
      }
      return;
    }

    if (fadeTimerRef.current !== null) {
      window.clearTimeout(fadeTimerRef.current);
      fadeTimerRef.current = null;
    }

    seqRef.current += 1;
    const nextLayer: WallpaperLayer = {
      seq: seqRef.current,
      id,
      src,
      position,
      isCustom,
    };

    if (motionReducedRef.current) {
      setPrevLayer(null);
      setCurrentLayer(nextLayer);
      return;
    }

    setPrevLayer(cur);
    setCurrentLayer(nextLayer);
    fadeTimerRef.current = window.setTimeout(() => {
      fadeTimerRef.current = null;
      setPrevLayer(null);
    }, CROSSFADE_MS);
  }, [id, src, position, isCustom]);

  useEffect(() => {
    return () => {
      if (fadeTimerRef.current !== null) {
        window.clearTimeout(fadeTimerRef.current);
      }
    };
  }, []);

  const isLiveActive = Boolean(live && !isCustom && !motionReduced);
  const isPaused = Boolean(paused || tabHidden || fullscreenActive);

  return (
    <div
      id="desktop-wall"
      aria-hidden="true"
      data-wallpaper={id}
      data-preset-type={isCustom ? 'custom' : 'gradient'}
      data-live={isLiveActive ? 'on' : 'off'}
      data-paused={isPaused ? 'true' : 'false'}
      className="kidea-desktop-wall kidea-live-wall overflow-hidden"
    >
      {prevLayer && (
        <div
          key={`exit-${prevLayer.seq}`}
          data-preset={prevLayer.isCustom ? 'custom' : prevLayer.id}
          className="kidea-live-wall-layer kidea-live-wall-layer--exiting"
        >
          {renderLayerContent(prevLayer)}
        </div>
      )}

      <div
        key={`active-${currentLayer.seq}`}
        data-preset={currentLayer.isCustom ? 'custom' : currentLayer.id}
        className={`kidea-live-wall-layer${prevLayer ? ' kidea-live-wall-layer--entering' : ''}`}
      >
        {renderLayerContent(currentLayer)}
      </div>
    </div>
  );
};

export const LiveWallpaper = memo(LiveWallpaperImpl);
