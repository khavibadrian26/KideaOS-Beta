// SPDX-License-Identifier: Apache-2.0

import React from 'react';

export const SkeletonBlock: React.FC<{ className?: string }> = ({ className = 'h-4 w-full' }) => (
  <div
    className={`rounded-lg bg-[var(--bg-elevated)] ${className}`}
    aria-hidden="true"
  />
);

export const DashboardSkeleton: React.FC = () => (
  <div className="max-w-[1530px] mx-auto px-4 sm:px-6 lg:px-8 pt-6 pb-12 space-y-8">
    <div className="flex flex-col md:flex-row md:items-end justify-between gap-4 pt-2">
      <div className="space-y-2">
        <SkeletonBlock className="h-3 w-28" />
        <SkeletonBlock className="h-8 w-64" />
        <SkeletonBlock className="h-4 w-80 max-w-full" />
      </div>
      <SkeletonBlock className="h-9 w-44 rounded-lg" />
    </div>

    <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
      {[1, 2, 3, 4].map((i) => (
        <div key={i} className="kidea-card p-5 space-y-3 min-h-[112px]">
          <SkeletonBlock className="h-3 w-20" />
          <SkeletonBlock className="h-7 w-28" />
          <SkeletonBlock className="h-3 w-24" />
        </div>
      ))}
    </div>

    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <SkeletonBlock className="h-5 w-36" />
        <SkeletonBlock className="h-8 w-32 rounded-lg" />
      </div>
      <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 gap-4">
        {[1, 2, 3, 4, 5].map((i) => (
          <div key={i} className="kidea-tile p-4 min-h-[112px] flex flex-col items-center justify-center gap-3">
            <SkeletonBlock className="h-10 w-10 rounded-lg" />
            <SkeletonBlock className="h-3.5 w-20" />
          </div>
        ))}
      </div>
    </div>

    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <div className="kidea-card p-5 space-y-3">
        <SkeletonBlock className="h-5 w-40" />
        <SkeletonBlock className="h-28 w-full" />
      </div>
      <div className="kidea-card p-5 space-y-3">
        <SkeletonBlock className="h-5 w-40" />
        <SkeletonBlock className="h-28 w-full" />
      </div>
    </div>
  </div>
);

export const TableSkeleton: React.FC<{ rows?: number }> = ({ rows = 5 }) => (
  <div className="kidea-panel p-5 space-y-3">
    <div className="flex items-center justify-between gap-3">
      <SkeletonBlock className="h-8 w-56" />
      <SkeletonBlock className="h-8 w-32" />
    </div>
    <div className="space-y-2 pt-2">
      {Array.from({ length: rows }).map((_, i) => (
        <SkeletonBlock key={i} className="h-10 w-full" />
      ))}
    </div>
  </div>
);
