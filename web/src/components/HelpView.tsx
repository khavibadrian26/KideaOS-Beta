// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import { ArrowRight, BookOpen, CheckCircle2, HelpCircle, Info, ShieldAlert } from 'lucide-react';
import type { NavPage, SystemMetrics, UserRole } from '../types';
import { OFFLINE_TROUBLESHOOTING_GUIDES } from '../utils/friendlyErrors';
import { isPreviewRuntime } from '../utils/runtimeMode';
import { LearnButton } from './ui/LearnButton';

import { canVisit } from '../utils/horizonNavigation';

interface HelpViewProps {
  isAdmin: boolean;
  userRole?: UserRole;
  metrics: SystemMetrics;
  onNavigate: (page: NavPage) => void;
}

export const HelpView: React.FC<HelpViewProps> = ({ metrics, onNavigate, isAdmin, userRole }) => {
  const isPreview = isPreviewRuntime(metrics);
  const access: UserRole = isAdmin ? 'admin' : userRole === 'member' ? 'member' : 'viewer';

  return (
    <div className="max-w-[1160px] mx-auto px-3 sm:px-5 lg:px-6 pt-4 pb-12 space-y-5">
      <div className="kidea-panel p-5 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg sm:text-xl font-medium text-[var(--text-primary)] flex items-center gap-2">
            <HelpCircle className="w-5 h-5 text-[var(--accent)]" strokeWidth={1.5} />
            <span>Pusat Bantuan Lokal KIDEA</span>
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            Seluruh panduan pemulihan ini bekerja 100% tanpa internet, tanpa AI, dan tanpa perlu membuka terminal.
          </p>
        </div>

        {isAdmin && <button
          type="button"
          onClick={() => onNavigate('setup')}
          className="kidea-btn-primary inline-flex items-center gap-1.5 px-3.5 min-h-[44px] md:min-h-0 md:h-8 text-xs"
        >
          <span>Buka Panduan Setup</span>
          <ArrowRight className="w-4 h-4" strokeWidth={1.5} />
        </button>}
      </div>

      {/* Offline problem -> concrete next steps */}
      <section aria-labelledby="help-troubleshoot-title" className="space-y-3">
        <h2 id="help-troubleshoot-title" className="kidea-widget-title text-[var(--text-primary)]">
          Masalah Umum & Langkah Berikutnya
        </h2>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {OFFLINE_TROUBLESHOOTING_GUIDES.map((g) => (
            <article key={g.id} className="kidea-panel p-4 flex flex-col justify-between gap-3 text-xs">
              <div className="space-y-2">
                <div className="flex items-start gap-2">
                  <ShieldAlert
                    className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5"
                    strokeWidth={1.5}
                  />
                  <h3 className="text-sm font-medium text-[var(--text-primary)]">{g.symptom}</h3>
                </div>
                <p className="text-[var(--text-secondary)]">{g.plainCause}</p>
                <ol className="list-decimal pl-4 space-y-1 text-[var(--text-primary)]">
                  {g.steps.map((s) => (
                    <li key={s}>{s}</li>
                  ))}
                </ol>
              </div>
              {canVisit(g.targetPage, access) && <div className="pt-2 border-t border-[var(--border-subtle)] flex justify-end">
                <button
                  type="button"
                  onClick={() => onNavigate(g.targetPage)}
                  className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 min-h-[44px] md:min-h-0 md:h-8 text-xs"
                >
                  <span>{g.actionLabel}</span>
                  <ArrowRight className="w-3.5 h-3.5" strokeWidth={1.5} />
                </button>
              </div>}
            </article>
          ))}
        </div>
      </section>

      {/* Inline Educational Reference */}
      <section className="kidea-panel p-5 space-y-3 text-xs">
        <div className="flex items-center gap-2 font-medium text-[var(--text-primary)]">
          <BookOpen className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
          <span>Pelajari Konsep Penting di Dalam KIDEA</span>
        </div>
        <div className="flex flex-wrap gap-2">
          <LearnButton topic="backup-raid" label="Kenapa RAID Bukan Backup?" />
          <LearnButton topic="restore-test" label="Kenapa Uji Pulih Penting?" />
          <LearnButton topic="smb-share" label="Keamanan Folder Berbagi" />
          <LearnButton topic="owner-technician" label="Hak Pemilik vs Mitra IT" />
        </div>
      </section>

      {/* Honest Runtime Legend */}
      <section className="kidea-panel p-4 flex items-start gap-3 text-xs">
        {isPreview ? (
          <Info className="w-4 h-4 text-[var(--status-warning)] shrink-0 mt-0.5" strokeWidth={1.5} />
        ) : (
          <CheckCircle2 className="w-4 h-4 text-[var(--status-success)] shrink-0 mt-0.5" strokeWidth={1.5} />
        )}
        <div className="space-y-1">
          <div className="font-medium text-[var(--text-primary)]">
            {isPreview
              ? 'Tentang Label "Simulasi" (Preview Runtime)'
              : 'Mode Host Linux Langsung Aktif'}
          </div>
          <p className="text-[var(--text-secondary)]">
            Saat berjalan di Windows/mode pratinjau tanpa layanan sistem Linux, KIDEA menandai fitur tingkat OS (seperti daemon SMB jaringan, format blok, dan kontrol Docker) dengan label <strong>Simulasi</strong> agar tidak menyesatkan Anda.
          </p>
        </div>
      </section>
    </div>
  );
};
