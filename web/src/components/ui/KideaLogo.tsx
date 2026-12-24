// SPDX-License-Identifier: Apache-2.0

import React from 'react';

export type KideaLogoVariant = 'mark' | 'lockup' | 'stacked' | 'wordmark';

interface KideaLogoProps {
  variant?: KideaLogoVariant;
  className?: string;
  alt?: string;
}

export const KideaLogo: React.FC<KideaLogoProps> = ({
  variant = 'mark',
  className = 'w-7 h-7',
  alt = '',
}) => {
  const isDecorative = alt === '';

  if (variant === 'mark') {
    return (
      <img
        src="/brand/kidea-mark.webp"
        alt={alt}
        aria-hidden={isDecorative ? true : undefined}
        draggable={false}
        decoding="async"
        className={`object-contain select-none pointer-events-none ${className}`}
      />
    );
  }

  return (
    <span className="inline-flex items-center shrink-0 select-none">
      <img
        src={`/brand/kidea-${variant}-dark.webp`}
        alt={alt}
        aria-hidden={isDecorative ? true : undefined}
        draggable={false}
        decoding="async"
        className={`kidea-brand-dark object-contain pointer-events-none ${className}`}
      />
      <img
        src={`/brand/kidea-${variant}-light.webp`}
        alt={alt}
        aria-hidden={isDecorative ? true : undefined}
        draggable={false}
        decoding="async"
        className={`kidea-brand-light object-contain pointer-events-none ${className}`}
      />
    </span>
  );
};
