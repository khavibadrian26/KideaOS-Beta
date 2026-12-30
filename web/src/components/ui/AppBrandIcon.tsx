// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useState } from 'react';

interface AppBrandIconProps {
  appId: string;
  iconUrl?: string;
  size?: 'sm' | 'md' | 'lg' | 'squircle' | 'xl';
}

const AppBrandIconImpl: React.FC<AppBrandIconProps> = ({ appId, iconUrl, size = 'md' }) => {
  const [imgFailed, setImgFailed] = useState(false);

  useEffect(() => {
    setImgFailed(false);
  }, [iconUrl]);

  const box =
    size === 'xl'
      ? 'w-16 h-16 rounded-[18px]'
      : size === 'squircle'
      ? 'w-14 h-14 md:w-[60px] md:h-[60px] rounded-[16px]'
      : size === 'lg'
      ? 'w-12 h-12 rounded-xl'
      : size === 'sm'
      ? 'w-7 h-7 rounded-lg'
      : 'w-9 h-9 rounded-lg';

  const imgPad =
    size === 'sm' ? 'p-1' : size === 'xl' ? 'p-2.5' : size === 'lg' || size === 'squircle' ? 'p-2' : 'p-1.5';

  if (iconUrl && !imgFailed) {
    return (
      <div
        className={`${box} bg-[var(--bg-inset)] border border-[var(--border-default)] flex items-center justify-center shrink-0 overflow-hidden`}
      >
        <img
          src={iconUrl}
          alt=""
          loading="lazy"
          decoding="async"
          onError={() => setImgFailed(true)}
          className={`w-full h-full object-contain ${imgPad}`}
        />
      </div>
    );
  }

  const svgSize =
    size === 'xl'
      ? 'w-8 h-8'
      : size === 'squircle'
      ? 'w-7 h-7'
      : size === 'lg'
      ? 'w-6 h-6'
      : size === 'sm'
      ? 'w-4 h-4'
      : 'w-5 h-5';

  switch (appId) {
    case 'nextcloud':
      return (
        <div className={`${box} bg-[#0082C9] flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 36 20" fill="none" className={svgSize}>
            <circle cx="8" cy="10" r="4.2" stroke="white" strokeWidth="2.4" />
            <circle cx="18" cy="10" r="6" stroke="white" strokeWidth="2.6" />
            <circle cx="28" cy="10" r="4.2" stroke="white" strokeWidth="2.4" />
          </svg>
        </div>
      );
    case 'jellyfin':
      return (
        <div className={`${box} bg-[#182235] border border-[var(--border-default)] flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <path
              d="M16 4C11.5 4 5.5 19.5 7.2 23.2C8.9 26.9 23.1 26.9 24.8 23.2C26.5 19.5 20.5 4 16 4Z"
              stroke="#00A4DC"
              strokeWidth="2.6"
              fill="rgba(0,164,220,0.12)"
            />
            <path
              d="M16 11.5C14 11.5 11.2 18.2 12 20C12.8 21.8 19.2 21.8 20 20C20.8 18.2 18 11.5 16 11.5Z"
              fill="#00A4DC"
            />
          </svg>
        </div>
      );
    case 'nginx-proxy':
      return (
        <div className={`${box} bg-[#132924] border border-emerald-500/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <path
              d="M16 3L27 9.5V22.5L16 29L5 22.5V9.5L16 3Z"
              fill="#009639"
              fillOpacity="0.22"
              stroke="#10B981"
              strokeWidth="2"
            />
            <path d="M11.5 21V11L20.5 21V11" stroke="#34D399" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </div>
      );
    case 'postgres':
      return (
        <div className={`${box} bg-[#1B2B44] border border-blue-400/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <ellipse cx="16" cy="9.5" rx="8.5" ry="3.8" stroke="#60A5FA" strokeWidth="2.1" />
            <path d="M7.5 9.5V16C7.5 18.1 11.3 19.8 16 19.8C20.7 19.8 24.5 18.1 24.5 16V9.5" stroke="#60A5FA" strokeWidth="2.1" />
            <path d="M7.5 16V22.5C7.5 24.6 11.3 26.3 16 26.3C20.7 26.3 24.5 24.6 24.5 22.5V16" stroke="#3B82F6" strokeWidth="2.1" />
          </svg>
        </div>
      );
    case 'uptime-kuma':
      return (
        <div className={`${box} bg-[#16272B] border border-emerald-500/25 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <path
              d="M7 17.5C7 11.5 11 7 16 7C21 7 25 11.5 25 17.5C25 22.5 21.5 25 16 25C10.5 25 7 22.5 7 17.5Z"
              fill="#22C55E"
              fillOpacity="0.22"
              stroke="#4ADE80"
              strokeWidth="2.2"
            />
            <path d="M10.5 17.5H13.2L15 14L17.2 20L19 17.5H21.5" stroke="#4ADE80" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </div>
      );
    case 'ollama':
      return (
        <div className={`${box} bg-[#1F2430] border border-amber-400/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <circle cx="16" cy="17" r="7.5" stroke="#FBBF24" strokeWidth="2" />
            <path d="M11.5 11L10 6.5L14 9.5M20.5 11L22 6.5L18 9.5" stroke="#FBBF24" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
            <circle cx="13.5" cy="16.5" r="1.2" fill="#FBBF24" />
            <circle cx="18.5" cy="16.5" r="1.2" fill="#FBBF24" />
          </svg>
        </div>
      );
    case 'vaultwarden':
      return (
        <div className={`${box} bg-[#175DDC] flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <path
              d="M8 7H24V16C24 21.2 19.8 25.1 16 26.5C12.2 25.1 8 21.2 8 16V7Z"
              stroke="white"
              strokeWidth="2.3"
              fill="rgba(255,255,255,0.12)"
            />
            <rect x="14.6" y="7" width="2.8" height="19" fill="white" fillOpacity="0.85" />
          </svg>
        </div>
      );
    case 'n8n':
      return (
        <div className={`${box} bg-[#2A1B24] border border-rose-400/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <circle cx="8" cy="16" r="2.8" stroke="#FB7185" strokeWidth="2" />
            <circle cx="16" cy="10" r="2.8" stroke="#FB7185" strokeWidth="2" />
            <circle cx="16" cy="22" r="2.8" stroke="#FB7185" strokeWidth="2" />
            <circle cx="24" cy="16" r="2.8" stroke="#FB7185" strokeWidth="2" />
            <path d="M10.5 14.5L13.5 11.5M10.5 17.5L13.5 20.5M18.5 11.5L21.5 14.5M18.5 20.5L21.5 17.5" stroke="#FB7185" strokeWidth="1.8" />
          </svg>
        </div>
      );
    case 'gitea':
      return (
        <div className={`${box} bg-[#1C2A1E] border border-lime-500/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <path d="M8 12H20V19C20 22.3 17.3 25 14 25C10.7 25 8 22.3 8 19V12Z" fill="#84CC16" fillOpacity="0.2" stroke="#84CC16" strokeWidth="2" />
            <path d="M20 13.5H22.5C23.9 13.5 25 14.6 25 16C25 17.4 23.9 18.5 22.5 18.5H20" stroke="#84CC16" strokeWidth="2" />
            <circle cx="14" cy="18" r="1.8" fill="#84CC16" />
          </svg>
        </div>
      );
    case 'wg-easy':
      return (
        <div className={`${box} bg-[#2A191E] border border-red-500/30 flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <rect x="8.5" y="14" width="15" height="11" rx="2.5" stroke="#F87171" strokeWidth="2.1" fill="#EF4444" fillOpacity="0.15" />
            <path d="M11.5 14V11C11.5 8.5 13.5 6.5 16 6.5C18.5 6.5 20.5 8.5 20.5 11V14" stroke="#F87171" strokeWidth="2.1" />
            <circle cx="16" cy="19.5" r="1.6" fill="#F87171" />
          </svg>
        </div>
      );
    default:
      return (
        <div className={`${box} bg-[var(--bg-elevated)] border border-[var(--border-default)] flex items-center justify-center shrink-0`}>
          <svg viewBox="0 0 32 32" fill="none" className={svgSize}>
            <rect x="7" y="7" width="18" height="18" rx="4" stroke="var(--accent)" strokeWidth="2.2" />
            <circle cx="16" cy="16" r="3.5" fill="var(--accent)" />
          </svg>
        </div>
      );
  }
};

export const AppBrandIcon = React.memo(AppBrandIconImpl);
