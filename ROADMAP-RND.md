# Roadmap pengembangan KideaOS

Edisi 18 Desember 2026 · Baseline v0.3.0 Alpha · Target pertama v0.4.0 beta internal

KideaOS menargetkan server rumahan dan kantor kecil yang bisa dipasang sendiri, dikelola dari ponsel, dan dipulihkan ketika disk atau pembaruan gagal. Prioritas produk adalah integritas data, kontrol akses, lalu kinerja dan keluasan katalog. Tahap berakhir saat syarat lulusnya terpenuhi. Estimasi minggu membantu mengatur pekerjaan.

## Urutan pengembangan

| Tahap | Pekerjaan | Syarat lulus |
|---|---|---|
| **0 · Integritas backup dan akses aplikasi** | Tangani sumber backup hilang, pemulihan nol berkas, pemilihan versi Restic/Rclone, dan tugas yang terputus saat restart. Gunakan arsip unik per cadangan. Lindungi template Frigate dan tinjau pemisahan akses Docker dari daemon web. | Uji otomatis membuktikan versi lama dan baru tetap berbeda, arsip rusak ditolak, dan status sukses hanya muncul setelah ada berkas yang dipulihkan. Uji di perangkat pilot memastikan aplikasi hanya terbuka pada antarmuka yang direncanakan. |
| **1 · Instalasi dan rilis yang dapat diulang · minggu 1–2** | Terbitkan ISO dan paket Linux dengan checksum serta identitas commit. Uji akses unduhan dari akun baru. Sederhanakan pemilihan disk, deteksi dependensi, aktivasi QR, sertifikat awal, dan pesan saat gagal. | Tiga pemasangan bersih pada mini PC UEFI menghasilkan dashboard dan login ponsel tanpa terminal setelah reboot. Satu perangkat ARM64 menjalankan alur paket Linux. Catat waktu setup, firmware, status Secure Boot, dan hasil pemadaman. |
| **2 · NAS dan pemulihan ke mesin bersih · minggu 3–5** | Uji SMB baca-saja, baca/tulis, pencabutan akses, dan pemulihan izin. Pastikan perangkat backup benar-benar terpisah. Pulihkan akun, konfigurasi, share, dan AppData dengan contoh basis data yang konsisten. Uji disk penuh, hard reset, dan retry. Sembunyikan kontrol NFS sampai ekspornya dapat diuji. | Pulihkan sampel 10 GiB ke mesin bersih dalam 60 menit dengan kehilangan data paling banyak 24 jam. Cocokkan SHA-256, buka aplikasi yang dipulihkan, dan buktikan izin benar setelah reboot. Uji unggahan sampai batas 8 GiB per file. |
| **3 · Katalog yang teruji · minggu 5–8** | Mulai dari kandidat dengan bukti terbaik. Kunci setiap image ke digest. Tambahkan pemeriksaan kesiapan per layanan, simpan versi yang terpasang, dan buktikan pembaruan serta rollback versi. Uji kebutuhan LAN untuk DNS, CCTV, dan aplikasi lain. | Minimal 10 aplikasi utama lolos alur pasang, siap, uji fungsi, restart, simpan data, pembaruan, dan uninstall. Publikasikan matriks per arsitektur. Tahan image dengan temuan kritis yang belum ditangani. |
| **4 · Ketahanan rilis dan pilot · minggu 8–12** | Pisahkan proses web dari kewenangan Docker, uji kebijakan akses jarak jauh, dan buat jalur pemulihan pembaruan yang juga menjaga akun, konfigurasi, serta data. Jalankan pilot LAN lebih dahulu. | Tiga siklus upgrade dan rollback pada perangkat uji berhasil. Sebanyak 3–5 perangkat pilot berjalan selama 14 hari. Setiap perangkat berhasil memulihkan setidaknya satu cadangan. Semua kegagalan boot, kehilangan data, dan akses tanpa izin yang diketahui sudah ditutup. |
| **5 · Ekspansi sesudah beta** | Tambahkan NFS, pengelolaan pool redundan, scrub, dan penggantian disk hanya setelah desain pemulihan dan kompatibilitas perangkat teruji. Evaluasi akses jarak jauh, ARM tambahan, dan pilihan deployment lain berdasarkan kebutuhan pilot. | Simulasikan kegagalan dan penggantian disk, uji pembatasan akses jaringan, dan ukur degradasi performa saat pemulihan berlangsung. |

Tahap awal mengasumsikan satu mini PC Intel/AMD, SSD uji kosong, media backup terpisah, perangkat ARM64, klien Windows, dan ponsel. QEMU dan WSL2 dapat menjalankan regresi software. Validasi UEFI, SMB, USB, konsumsi daya, dan jaringan dilakukan pada perangkat fisik.

## Pekerjaan awal dalam checkout ini

- Backup menolak sumber yang hilang dan arsip tanpa berkas. Tugas yang sebelumnya tertinggal pada status berjalan bisa dijadwalkan atau dijalankan kembali setelah layanan dimulai ulang.
- Restic menyimpan ID snapshot yang tepat. Rclone membuat satu arsip per cadangan dan memeriksa SHA-256 saat pemulihan. Catatan lama tanpa versi yang dapat dibuktikan tetap bisa dilihat, dengan petunjuk pemulihan langsung dari repositori atau tujuan lama.
- Pemulihan dilakukan di direktori sementara dan hasilnya dipublikasikan ke folder baru setelah pemeriksaan. Nama arsip unik menjaga dua cadangan yang dibuat dalam detik yang sama.
- Template Frigate untuk pemasangan baru memakai port HTTPS berautentikasi dan membatasi publikasi port ke loopback. Instalasi Frigate yang sudah berjalan perlu migrasi terencana karena Compose aktif disimpan terpisah.
- Pengujian lokal lulus untuk pemulihan dua versi dengan Restic 0.18.1 dan Rclone 1.60.1 pada backend lokal. Build `linux/amd64` dan `linux/arm64` lulus verifikasi paket dan simulasi installer. Uji ini belum mencakup penyedia Rclone eksternal dan boot pada server fisik.

Pemulihan akun, ACL dan AppData ke mesin kosong masih masuk tahap 2. Arsip native dan Rclone menerima berkas sampai 8 GiB per berkas. Versi Rclone dipertahankan di tujuan dan penghapusan dilakukan melalui penyimpanan tujuan. Sebelum mempromosikan Rclone di beta, uji keterbatasan penyimpanan sementara, pemulihan pada penyedia yang didukung, dan kebijakan retensi jarak jauh.

## Cara mengukur optimasi

| Metrik | Prosedur |
|---|---|
| Waktu pemasangan | Ukur dari boot media sampai login pertama. Pisahkan waktu pengunduhan paket dari langkah pengguna. Catat median dan nilai terburuk dari tiga percobaan. |
| RAM dan CPU idle | Ambil sampel satu menit sekali selama 30 menit setelah boot. Catat proses KIDEA dan total host secara terpisah, dengan dan tanpa aplikasi. Batas memori unit adalah konfigurasi, sedangkan RSS menunjukkan penggunaan aktual. |
| Transfer dan respons saat ada beban | Pakai SSD, NIC, klien, dan kabel yang sama untuk perbandingan dengan CasaOS atau openmediavault. Ukur SMB dan web pada berkas 1 GiB dan 8 GiB. Catat MiB/s, SHA-256, dan p95 waktu respons dashboard. |
| Pemulihan | Catat waktu pemulihan ke perangkat kosong, jumlah berkas, kecocokan hash, izin SMB, dan keberhasilan membuka basis data aplikasi. Gunakan target tahap 2. |

Simpan baseline sebelum optimasi. Untuk perubahan berikutnya, jalankan skenario yang sama dan catat selisih. Regresi lebih dari 10% pada waktu setup, RAM idle, atau throughput adalah batas awal untuk ditinjau sebelum rilis.

## Penerimaan aplikasi katalog

1. Cocokkan image dengan dokumentasi proyek atau Docker Official Images. Simpan tag, digest, arsitektur, dan sumber logonya.
2. Validasi Compose, port, dependensi, volume, dan izin host. Publikasi ke LAN harus menjadi pilihan yang jelas bagi pengguna.
3. Pindai setiap digest dengan basis data terkini. Catat tanggal, cakupan, dan tindak lanjut temuan.
4. Uji Pasang dari App Store sampai fungsi utama merespons. Uji data setelah restart dan uninstall dengan opsi simpan data. Untuk aplikasi multikontainer, uji seluruh stack.
5. Kaitkan hasil dengan digest, template, dan arsitektur yang diuji. Ulangi pengujian ketika salah satunya berubah.

## Referensi proyek

- [Arsitektur KideaOS](ARCHITECTURE.md)
- [Panduan uji fisik dan aktivasi](iso/PANDUAN.md)
- [Catatan validasi](iso/VALIDASI.md)
- [Panduan pemasangan Linux](docs/install-linux.md)
- [Sumber katalog](catalog/sources.json)
