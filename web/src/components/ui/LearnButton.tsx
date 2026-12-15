// SPDX-License-Identifier: Apache-2.0

import React, { useState } from 'react';
import { HelpCircle, X } from 'lucide-react';

export type LearnTopicId =
  | 'goal'
  | 'disk-check'
  | 'disk-format'
  | 'smb-share'
  | 'sample-file'
  | 'backup-raid'
  | 'restore-test'
  | 'owner-technician'
  | 'simple-vs-advanced';

interface LearnEntry {
  title: string;
  what: string;
  why: string;
  impact: string;
  verify: string;
}

const LEARN_TOPICS: Record<LearnTopicId, LearnEntry> = {
  goal: {
    title: 'Memilih Tujuan & Jalur Perangkat',
    what: 'Pilih tujuan utama "Berbagi folder" dan tentukan apakah perangkat ini dirakit sendiri, siap pakai dari KIDEA, atau disiapkan oleh mitra IT.',
    why: 'Menentukan alur akun pemilik dan keamanan awal agar tidak ada password default yang dipakai bersama-sama.',
    impact: 'Memastikan hanya Pemilik yang memegang kendali penuh sejak hari pertama tanpa menutup akses bantuan saat dibutuhkan.',
    verify: 'Jalur perangkat terpilih dan akun Pemilik siap dipakai tanpa pesan error.',
  },
  'disk-check': {
    title: 'Pemeriksaan Disk Secara Aman (Read-Only)',
    what: 'Lihat daftar disk, kapasitas terpakai, dan tanda "Disk Sistem" sebelum membuat folder berbagi.',
    why: 'Mencegah terhapusnya sistem operasi atau data lama Anda yang kebetulan sudah tersimpan di disk.',
    impact: 'Tidak ada data yang diubah pada tahap ini — pemeriksaan murni hanya membaca informasi perangkat.',
    verify: 'Status kapasitas disk terlihat nyata; jika disk tidak bisa dibaca, sistem menandainya jujur bukan menganggapnya kosong.',
  },
  'disk-format': {
    title: 'Memformat Disk (Khusus Admin)',
    what: 'Pemformatan dipisahkan dari setup biasa dan hanya dipakai jika Anda memang menyiapkan disk baru/kosong khusus data.',
    why: 'Format menghapus seluruh isi disk permanen; disk tempat sistem berjalan harus selalu dilindungi.',
    impact: 'Seluruh partisi dan berkas di disk non-sistem target akan terhapus permanen setelah konfirmasi ganda.',
    verify: 'Hanya gunakan disk virtual uji saat latihan — tidak perlu memformat disk utama untuk mulai berbagi folder.',
  },
  'smb-share': {
    title: 'Membuat Folder Berbagi Lokal (SMB)',
    what: 'Buat satu folder bersama dan centang akun pengguna yang diizinkan membukanya di jaringan lokal.',
    why: 'Akses tanpa tamu (Guest Nonaktif) memastikan orang asing di Wi-Fi yang sama tidak bisa membuka dokumen Anda.',
    impact: 'Folder dapat dibuka dari Windows Explorer atau macOS Finder hanya di jaringan lokal, tidak terekspos ke internet.',
    verify: 'Alamat jaringan lokal tampil dan akun yang tidak dipilih ditolak saat mencoba masuk.',
  },
  'sample-file': {
    title: 'Menguji File Pertama dari Perangkat Lain',
    what: 'Buat satu file contoh lalu buka dari komputer atau HP kedua menggunakan akun yang sudah diizinkan.',
    why: 'Membuktikan jalur jaringan, izin pengguna, dan penyimpanan bekerja nyata sebelum Anda menaruh file penting.',
    impact: 'Menambah satu file teks kecil bernama halo-kidea.txt di folder berbagi Anda.',
    verify: 'Status berubah menjadi "Folder bisa diakses" dan file terbaca mulus di perangkat kedua.',
  },
  'backup-raid': {
    title: 'Backup Terpisah vs RAID',
    what: 'Pilih folder/tujuan backup yang terpisah dari folder kerja utama.',
    why: 'RAID bukan pengganti backup. RAID menjaga server tetap menyala jika satu disk rusak, tetapi file yang terhapus atau terenkripsi ransomware tetap ikut hilang di kedua disk RAID.',
    impact: 'Menyediakan salinan terpisah sebagai jaring pengaman jika terjadi salah hapus atau kerusakan file.',
    verify: 'Tujuan backup terpisah berhasil disalin, lalu dilanjutkan dengan uji pemulihan.',
  },
  'restore-test': {
    title: 'Uji Pemulihan ke Lokasi Alternatif',
    what: 'Pulihkan satu file dari tujuan backup ke folder uji terpisah agar tidak menimpa file asli.',
    why: 'Backup baru bisa dipercaya jika sudah terbukti bisa dipulihkan kembali dengan isi yang utuh.',
    impact: 'Membuat satu file hasil uji di folder /Backups/Uji-Pemulihan tanpa menyentuh file asli Anda.',
    verify: 'Status berubah menjadi "Pemulihan berhasil diuji", bukan sekadar file berhasil disalin.',
  },
  'owner-technician': {
    title: 'Peran Pemilik vs Teknisi Mitra IT',
    what: 'Pemilik memegang akun admin pribadi; teknisi mitra IT hanya mendapat akses sementara selama diizinkan Pemilik.',
    why: 'Menghindari akun admin bersama agar klien selalu bisa mencabut akses teknisi setelah perangkat diserahkan.',
    impact: 'Saat akses teknisi dicabut, teknisi tidak lagi diizinkan masuk ke panel perangkat klien ini.',
    verify: 'Status akses teknisi menampilkan "Dicabut oleh Pemilik" atau "Diizinkan Sementara" dengan jelas.',
  },
  'simple-vs-advanced': {
    title: 'Mode Sederhana & Area Lanjutan',
    what: 'Gunakan Mode Sederhana untuk tugas harian (File Saya, Berbagi, Backup, Bantuan), dan buka Area Lanjutan hanya saat memerlukan kontrol teknis.',
    why: 'Mengurangi risiko salah tekan pada pengaturan Docker, RAID lanjutan, terminal, atau banyak server.',
    impact: 'Data dan layanan tetap sama; hanya tampilan dan tombol berisiko yang dipisahkan sesuai izin akun.',
    verify: 'Anda dapat berpindah antara Mode Sederhana dan Mode Lanjutan kapan saja dari menu utama.',
  },
};

interface LearnButtonProps {
  topic: LearnTopicId;
  label?: string;
}

export const LearnButton: React.FC<LearnButtonProps> = ({ topic, label = 'Pelajari' }) => {
  const [open, setOpen] = useState(false);
  const entry = LEARN_TOPICS[topic];

  return (
    <div className="inline-block">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 min-h-[36px] md:min-h-0 md:h-7 text-xs"
      >
        <HelpCircle className="w-3.5 h-3.5 text-[var(--accent)]" strokeWidth={1.5} />
        <span>{label}</span>
      </button>

      {open && (
        <div
          role="region"
          aria-label={`Panduan: ${entry.title}`}
          className="mt-2.5 rounded-xl border border-[var(--accent)]/40 bg-[var(--bg-inset)] p-3.5 text-xs space-y-2 max-w-2xl"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium text-[var(--text-primary)]">{entry.title}</span>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="p-1 rounded text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              aria-label="Tutup panduan"
            >
              <X className="w-3.5 h-3.5" strokeWidth={1.5} />
            </button>
          </div>
          <dl className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 text-[var(--text-secondary)]">
            <div>
              <dt className="font-medium text-[var(--text-primary)]">Apa yang perlu dilakukan?</dt>
              <dd className="mt-0.5">{entry.what}</dd>
            </div>
            <div>
              <dt className="font-medium text-[var(--text-primary)]">Kenapa?</dt>
              <dd className="mt-0.5">{entry.why}</dd>
            </div>
            <div>
              <dt className="font-medium text-[var(--text-primary)]">Apa dampaknya?</dt>
              <dd className="mt-0.5">{entry.impact}</dd>
            </div>
            <div>
              <dt className="font-medium text-[var(--text-primary)]">Bagaimana tahu ini berhasil?</dt>
              <dd className="mt-0.5">{entry.verify}</dd>
            </div>
          </dl>
        </div>
      )}
    </div>
  );
};
