// SPDX-License-Identifier: Apache-2.0
import { memo } from 'react';
import { ArrowRight, ChevronRight, CloudUpload, FolderClosed, HelpCircle, Activity, Network, Users } from 'lucide-react';
import { formatBytes } from '../api';
import { getHostModeLabel } from '../utils/runtimeMode';
import type { NavPage, StorageOverview, SystemMetrics, UserAccount } from '../types';
import type { BeginnerSetupState, SetupProgress } from '../utils/setupStore';
import { storageSummary } from '../utils/storageSummary';
import { NasIllustration } from './ui/NasIllustration';
import './SimpleHomeView.css';

interface SimpleHomeViewProps {
  serverName: string;
  metrics: SystemMetrics;
  overview: StorageOverview | null;
  online: boolean;
  currentUser?: UserAccount;
  canUseAdvanced: boolean;
  setupState: BeginnerSetupState;
  progress: SetupProgress;
  onNavigate: (page: NavPage) => void;
  onRetryConnection: () => void;
}

function SimpleHomeViewImpl({
  serverName, metrics, overview, online, currentUser, canUseAdvanced: admin,
  setupState, progress, onNavigate, onRetryConnection,
}: SimpleHomeViewProps) {
  const { completed, action, preview, configured, allowed, backup, sample } = progress;
  const firstName = currentUser?.displayName?.trim().split(/\s+/)[0] || currentUser?.username;
  const volume = storageSummary(metrics, overview);
  const folder = <strong>{setupState.shareFolderName}</strong>;
  const next = [
    'Siapkan akun pemilik untuk mengelola file dan akses keluarga.',
    'Periksa ruang penyimpanan sebelum membuat folder bersama.',
    <>Atur berbagi untuk folder {folder} dan pilih siapa yang boleh membukanya.</>,
    sample.created ? <>Konfirmasikan akses ke {folder} dari perangkat lain.</> : <>Buat dan baca file contoh di {folder}.</>,
    backup.copied.ok ? 'Uji pemulihan salinan ke folder terpisah.' : 'Simpan salinan file contoh untuk menguji pemulihan.',
    preview ? 'Panduan demo selesai. Akses jaringan perlu diuji pada NAS asli.' : 'Panduan selesai. Buka file Anda atau periksa cadangan terbaru.',
  ][completed];
  const isMember = currentUser?.role === 'member';
  const mainTarget = admin ? (completed === 5 ? 'my-files' : 'setup') : isMember ? 'my-files' : 'monitoring';
  const shortcuts: [NavPage, typeof Users, string, string][] = admin ? [
    ['my-files', FolderClosed, 'File Saya', 'Buka file dan folder'],
    ['sharing', Users, 'Berbagi', configured ? (preview ? 'Konfigurasi demo' : allowed.length + ' akun diizinkan') : overview ? 'Belum diatur' : 'Belum diketahui'],
    ['backups', CloudUpload, 'Cadangan', setupState.restoreTested ? backup.restored.label : backup.copied.label],
  ] : isMember ? [
    ['my-files', FolderClosed, 'File Saya', 'Folder bersama Anda'],
    ['monitoring', Activity, 'Monitoring', 'CPU dan memori'],
    ['help', HelpCircle, 'Bantuan', 'Panduan penggunaan'],
  ] : [
    ['monitoring', Activity, 'Monitoring', 'CPU dan memori'],
    ['network', Network, 'Jaringan', 'Koneksi perangkat'],
    ['help', HelpCircle, 'Bantuan', 'Panduan penggunaan'],
  ];

  return (
    <div className="horizon-home">
      <section className="horizon-hero" aria-labelledby="home-title">
        <div className="horizon-welcome">
          <div className="horizon-status" data-offline={!online}>
            <span>{online ? 'Terhubung' : 'Offline'}</span>
            <span>·</span><span title={metrics.hostname}>{serverName || metrics.hostname}</span>
            {metrics.capabilities?.hostMode === 'vm-desktop' && (
              <>
                <span>·</span>
                <span>{getHostModeLabel(metrics.capabilities.hostMode)}</span>
              </>
            )}
          </div>
          <h1 id="home-title">Selamat datang{firstName && ', ' + firstName}</h1>
          <p>{!online ? 'Koneksi ke perangkat terputus. Kapasitas yang ditampilkan adalah data terakhir.'
            : isMember ? 'Akses dan unggah berkas pada folder bersama yang dibagikan kepada Anda.'
            : !admin ? 'Pantau kondisi perangkat dengan akses hanya baca.' : next}</p>
          <div className="horizon-actions">
            <button type="button" className="horizon-primary"
              onClick={() => online ? onNavigate(mainTarget) : onRetryConnection()}>
              {!online ? 'Coba lagi' : admin ? action : isMember ? 'Buka File Saya' : 'Lihat monitoring'} <ArrowRight size={18} />
            </button>
            {admin && <button type="button" className="horizon-steps" onClick={() => onNavigate('setup')}
              aria-label={`Panduan Setup, ${completed} dari 5 selesai${preview ? ' dalam demo' : ''}`}>
              <span aria-hidden="true">{progress.stages.map((_, i) => <i key={i} data-done={i < completed} />)}</span>
              {completed} dari 5 selesai
            </button>}
          </div>
        </div>
        <button type="button" className="horizon-device" title={volume?.label}
          aria-label={`Lihat ${volume?.label || 'penyimpanan'}${volume ? ', ' + volume.percent + '% terpakai' : ''}`}
          onClick={() => onNavigate(admin ? 'storage' : 'monitoring')}>
          <NasIllustration />
          {volume ? <span className="horizon-disk">
            <span><strong>{formatBytes(volume.used)} dari {formatBytes(volume.total)}</strong><span>{volume.percent}% terpakai</span></span>
            <span className="horizon-meter"><i style={{width: volume.percent + '%'}} /></span>
          </span> : <span>Kapasitas belum terbaca</span>}
        </button>
      </section>
      <section className="horizon-shortcuts" aria-label="Pintasan">
        {shortcuts.map(([id, Icon, label, description]) => (
          <button key={id} type="button" onClick={() => onNavigate(id)}>
            <span className="horizon-tile" data-icon={id}><Icon /></span>
            <span><strong>{label}</strong><small>{description}</small></span>
            <ChevronRight size={18} />
          </button>
        ))}
      </section>
    </div>
  );
}

export const SimpleHomeView = memo(SimpleHomeViewImpl);
