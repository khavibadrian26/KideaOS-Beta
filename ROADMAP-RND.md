# Rencana R&D KideaOS

Edisi 15 Desember 2026 · Usulan 12 minggu · Target rilis internal v0.4.0 beta

## Tujuan

KideaOS menjadi sistem operasi server rumahan dan NAS yang dapat dipasang pada mini PC amd64 dan dikelola lewat browser ponsel atau desktop. Rilis beta harus membuktikan tiga alur utama dari awal hingga akhir: instalasi dan aktivasi, penyimpanan dan pemulihan data, serta pemasangan aplikasi dari katalog.

## Titik awal

| Area | Bukti yang tersedia | Yang belum terbukti |
|---|---|---|
| Installer Debian amd64 | Boot BIOS dan UEFI diuji di QEMU. Instalasi penuh melalui BIOS, aktivasi, dan login ulang lulus. | Instalasi UEFI penuh di perangkat fisik, aktivasi QR dari ponsel, pemadaman, serta Secure Boot. |
| NAS | Transfer streaming, pemeriksaan kapasitas, dan inventaris disk diuji di lingkungan pengembangan. | SMB/NFS dengan izin aktual, backup terjadwal, dan pemulihan dari kegagalan perangkat. |
| App Store | Sepuluh aplikasi awal diuji sampai layanan merespons. Workspace memuat 143 kandidat tambahan dan 43 laporan uji. Dari laporan tersebut, 27 mencatat startup berhasil serta pemindaian dengan target terdeteksi dan nol temuan kritis. | Verifikasi ulang 27 kandidat melalui alur App Store, kelayakan seluruh kandidat lain, dan penerapan katalog tambahan ke server utama. Pekerjaan WSL sebelumnya terhenti saat batas penggunaan peninjauan otomatis tercapai. |

## Roadmap eksperimen

| Waktu | Pertanyaan R&D | Eksperimen dan ukuran keberhasilan |
|---|---|---|
| Minggu 1–2 | Bisakah pengguna baru memasang KideaOS sendiri? | Uji pada satu mini PC fisik dengan UEFI dan disk uji terpisah. Jalankan tiga siklus dari instalasi bersih hingga aktivasi QR, login dari ponsel di LAN, reboot, dan pemadaman. Ketiganya harus selesai tanpa intervensi terminal setelah installer. Rekam waktu menuju dashboard. |
| Minggu 3–4 | Bisakah data dipulihkan ketika transfer, disk, atau pembaruan gagal? | Uji unggah 1 dan 8 GiB, pembatalan, ruang penuh, nama bertabrakan, serta putus daya pada perangkat uji. Cocokkan SHA-256 setelah unduh, reboot, dan pemulihan. Pulihkan akun, konfigurasi, dan sampel AppData ke mesin bersih dari backup terpisah. Target awal untuk pilot adalah kehilangan data maksimal 24 jam dan pemulihan dalam 60 menit untuk sampel 10 GiB. |
| Minggu 5–6 | Apakah akses berbagi mengikuti peran dan izin berkas? | Implementasikan SMB terlebih dahulu. Uji dari Windows dan ponsel, termasuk pengguna baca-saja, penolakan akses lintas share, dan pencabutan akses setelah reboot. Evaluasi NFS dengan klien Linux jika dibutuhkan pilot. |
| Minggu 7–9 | Bisakah katalog diperluas tanpa mengorbankan kualitas pemasangan? | Jalankan validasi kandidat secara bertahap. Rilis gelombang pertama setelah sedikitnya 25 tambahan lulus seluruh kriteria katalog. Lanjutkan sampai lebih dari 100 tambahan memenuhi kriteria yang sama. Sediakan status dan alasan penundaan per aplikasi. |
| Minggu 10–12 | Apakah beta cukup stabil untuk pilot kecil? | Jalankan 3–5 perangkat selama 14 hari. Ukur kegagalan instalasi, waktu setup, penggunaan RAM saat idle, dan masalah backup. Lakukan 3 siklus upgrade dan rollback pada perangkat uji. Buka beta saat seluruh syarat rilis terpenuhi. |

Validasi katalog dapat berjalan sejak minggu pertama saat perangkat uji tersedia. Jadwal di atas mengasumsikan satu mini PC, disk yang boleh diformat, media backup terpisah, ponsel, dan klien Windows. Sesuaikan jadwal berdasarkan kecepatan unduhan image, hasil uji fisik, dan kapasitas tim.

## Kriteria penerimaan aplikasi katalog

1. Cocokkan image dengan dokumentasi proyek atau Docker Official Images. Simpan sumber versi stabil, tag, digest SHA-256, arsitektur, dan sumber logo serta ketentuan penggunaannya.
2. Validasi Compose sebelum rilis. Tetapkan akses dan port sesuai kebutuhan aplikasi. Untuk layanan yang hanya perlu diakses lokal, gunakan loopback. Catat kebutuhan akses LAN, kapabilitas tambahan, dependensi, dan kredensial awal secara eksplisit.
3. Pindai digest yang akan dipasang menggunakan basis data kerentanan terbaru. Tahan temuan kritis dan hasil dengan cakupan pemindaian kosong. Tinjau temuan tinggi berdasarkan paparan dan perbaikan yang tersedia. Simpan tanggal dan hasil pemindaian.
4. Uji klik Pasang melalui App Store dan tunggu layanan siap. Gunakan HTTP, kueri SQL, atau klien protokol sesuai aplikasi. Uji restart, persistensi data, dan uninstall dengan opsi simpan data. Untuk aplikasi dengan beberapa layanan, uji seluruh stack.
5. Verifikasi logo dan detail aplikasi dari browser. Publikasikan hanya kombinasi digest, Compose, arsitektur, dan hasil uji yang cocok. Ulangi verifikasi ketika digest berubah atau muncul advisori yang relevan.

## Syarat rilis beta

- Installer UEFI berhasil pada perangkat fisik dan pemilihan disk dapat diverifikasi sebelum penulisan.
- Aktivasi dari ponsel, akses NAS berbasis peran, integritas berkas, serta pemulihan backup dibuktikan dari perangkat bersih.
- Upgrade dan rollback menjaga akun, konfigurasi, serta data. Paket rilis memiliki checksum dan langkah pemulihan yang sudah diuji.
- Semua aplikasi yang ditawarkan untuk instalasi memiliki bukti sesuai kriteria katalog. Laporkan jumlah aplikasi yang benar-benar lulus dan status target 100+.
- Tidak ada cacat terbuka yang menyebabkan kehilangan data, akses tanpa izin, kegagalan boot, atau pemulihan yang tidak bisa dijalankan.

## Sprint pertama di Antigravity

1. Cocokkan commit, checksum daemon WSL, versi ISO, dan laporan aplikasi. Catat perbedaan antara build yang berjalan dan perubahan di workspace.
2. Siapkan matriks uji QEMU, WSL2, dan mini PC fisik. Catat versi, perangkat, langkah, hasil yang diharapkan, hasil aktual, dan bukti. Tautkan ke `iso/VALIDASI.md`.
3. Jalankan uji UEFI fisik serta satu pemulihan backup. Gunakan temuan untuk menentukan prioritas perbaikan installer dan penyimpanan.
4. Cocokkan ulang 27 kandidat dengan digest dan konfigurasi terbaru. Lanjutkan dari laporan yang sudah ada, uji pemasangan lewat App Store, dan siapkan gelombang pertama berdasarkan hasil.
5. Tinjau bukti setiap minggu dan tetapkan keputusan lanjut, perbaiki, atau tunda untuk tiap eksperimen.

## Referensi proyek

- [Serah terima proyek](HANDOFF.md)
- [Arsitektur KideaOS](ARCHITECTURE.md)
- [Panduan pengujian fisik](iso/PANDUAN.md)
- [Catatan validasi](iso/VALIDASI.md)
- [Sumber dan logo katalog](catalog/sources.json)
