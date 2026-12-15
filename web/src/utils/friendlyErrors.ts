// SPDX-License-Identifier: Apache-2.0

export interface FriendlyGuidance {
  title: string;
  summary: string;
  nextSteps: string[];
}

export interface OfflineTroubleshootingGuide {
  id: string;
  symptom: string;
  plainCause: string;
  steps: string[];
  actionLabel: string;
  targetPage: 'setup' | 'storage' | 'backups' | 'users';
}

export const OFFLINE_TROUBLESHOOTING_GUIDES: OfflineTroubleshootingGuide[] = [
  {
    id: 'device-not-found',
    symptom: 'Perangkat NAS tidak ditemukan di jaringan',
    plainCause:
      'Komputer atau HP Anda mungkin tidak terhubung ke jaringan Wi-Fi/router yang sama dengan KIDEA NAS, atau alamat IP NAS berubah.',
    steps: [
      'Pastikan komputer/HP terhubung ke jaringan lokal (Wi-Fi/LAN) yang sama dengan perangkat NAS.',
      'Periksa alamat IP terbaru pada kartu Perangkat & Jaringan di Beranda Mode Sederhana.',
      'Bila memakai alamat \\\\nama-perangkat gagal, masukkan langsung alamat IP lokal (contoh: \\\\192.168.1.x\\NamaFolder).',
    ],
    actionLabel: 'Buka Panduan Langkah 2–3',
    targetPage: 'setup',
  },
  {
    id: 'permission-denied',
    symptom: 'Izin folder ditolak saat dibuka dari Windows atau macOS',
    plainCause:
      'Akun yang Anda pakai untuk membuka folder belum diberi izin pada langkah Berbagi, atau Windows/macOS masih menyimpan kata sandi lama.',
    steps: [
      'Buka Panduan Setup Langkah 3 dan pastikan nama akun Anda tercetak pada daftar pengguna yang diizinkan.',
      'Di menu Pengguna & Izin, pastikan akun tersebut sudah memiliki kata sandi pribadi (bukan kosong).',
      'Keluarkan koneksi folder lama di komputer, lalu masuk ulang memakai username dan kata sandi akun tersebut.',
    ],
    actionLabel: 'Periksa Pengguna & Izin',
    targetPage: 'users',
  },
  {
    id: 'disk-nearly-full',
    symptom: 'Ruang disk hampir habis (di atas 80%)',
    plainCause:
      'Folder bersama atau arsip cadangan lama memenuhi penyimpanan utama sehingga penulisan file baru bisa gagal.',
    steps: [
      'Buka File Saya dan pindahkan atau hapus file besar yang sudah tidak dipakai.',
      'Arsipkan salinan lama ke media eksternal terpisah sebelum menghapus agar tidak kehilangan data.',
      'Periksa kapasitas disk kembali pada halaman Penyimpanan tanpa memformat disk.',
    ],
    actionLabel: 'Buka Penyimpanan & File',
    targetPage: 'storage',
  },
  {
    id: 'setup-interrupted',
    symptom: 'Koneksi terputus atau halaman tertutup saat setup berlangsung',
    plainCause:
      'Gangguan jaringan sementara atau perangkat tidur membuat proses terhenti di tengah jalan.',
    steps: [
      'Klik tombol "Lanjutkan Setup" di Beranda — kemajuan langkah Anda tersimpan otomatis di browser.',
      'Anda dapat langsung mengulang langkah yang tertunda; sistem memeriksa folder/akun yang sudah ada agar tidak ganda.',
      'Pastikan kabel LAN atau Wi-Fi ke perangkat KIDEA tetap menyala sebelum mengulang aksi.',
    ],
    actionLabel: 'Lanjutkan Panduan Setup',
    targetPage: 'setup',
  },
];

export function translateFriendlyError(raw: unknown, contextLabel = 'proses ini'): FriendlyGuidance {
  const text = raw instanceof Error ? raw.message : String(raw || '');
  const low = text.toLowerCase();

  if (low.includes('failed to fetch') || low.includes('networkerror') || low.includes('network')) {
    return {
      title: `Koneksi terputus saat menjalankan ${contextLabel}`,
      summary: 'Browser tidak menerima respons dari perangkat KIDEA di jaringan lokal.',
      nextSteps: [
        'Pastikan perangkat KIDEA tetap menyala dan terhubung ke router yang sama.',
        'Tunggu beberapa detik lalu tekan tombol Coba Lagi; langkah sebelumnya tidak hilang.',
      ],
    };
  }

  if (low.includes('401') || low.includes('unauthorized') || low.includes('authentication')) {
    return {
      title: 'Sesi masuk berakhir atau izin ditolak',
      summary: 'Akun saat ini belum masuk atau tidak memiliki hak administrator untuk mengubah pengaturan tersebut.',
      nextSteps: [
        'Masuk ulang menggunakan akun Pemilik/Admin Anda.',
        'Jika Anda memakai akun Viewer (hanya baca), minta Pemilik memberikan izin.',
      ],
    };
  }

  if (low.includes('enospc') || low.includes('space') || low.includes('full')) {
    return {
      title: 'Ruang penyimpanan penuh',
      summary: 'Disk tujuan tidak memiliki ruang kosong yang cukup untuk menyimpan file atau folder baru.',
      nextSteps: [
        'Buka File Saya dan hapus atau pindahkan file yang tidak lagi dibutuhkan.',
        'Gunakan disk backup terpisah jika folder cadangan yang penuh.',
      ],
    };
  }

  if (low.includes('sudah terdaftar') || low.includes('exists') || low.includes('duplicate')) {
    return {
      title: 'Data sudah ada sebelumnya',
      summary: 'Akun atau folder dengan nama tersebut sudah tercatat di perangkat Anda.',
      nextSteps: [
        'Anda bisa langsung memakai akun/folder yang sudah ada tanpa membuat ulang.',
        'Atau ganti dengan nama lain yang belum dipakai.',
      ],
    };
  }

  return {
    title: `Tidak dapat menyelesaikan ${contextLabel}`,
    summary:
      'Terjadi kendala sementara pada perangkat atau penyimpanan. Kemajuan Anda tetap tersimpan.',
    nextSteps: [
      'Periksa koneksi Wi-Fi/LAN lokal lalu klik tombol Coba Lagi.',
      'Jika masalah berlanjut, buka halaman Bantuan untuk panduan tanpa terminal.',
    ],
  };
}
