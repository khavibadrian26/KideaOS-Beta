# Rencana Rilis Publik KideaOS v1.0.0 — Target Akhir Maret 2027

Disusun: 2 Januari 2027 · Target peluncuran publik: **31 Maret 2027** (12 minggu).
Dokumen ini menjadi jadwal operasional dari kode siap-beta hari ini hingga peluncuran publik `v1.0.0` yang jujur, terukur, dan terverifikasi pada perangkat fisik nyata.

## Fondasi Teknis yang Sudah Selesai (Per 2 Januari 2027)

- **Hardening instalasi boot-1 (`ProtectSystem=strict`) & paritas paket OS:** kelima jalur instalasi (`scripts/install-kidea.sh`, ISO x86_64, image Raspberry Pi 4/5, image RK3588 Orange Pi 5 / Radxa Rock 5B, dan image VM) pra-membuat `/var/lib/kidea/{nas-storage,apps,system-updates}`, `/mnt/kidea-usb`, `/mnt/kidea-pool`, `/etc/exports.d`, serta menyatukan format `/etc/kidea-release` agar fitur *System Update & Rollback* langsung membaca identitas rilis dengan akurat.
- **Full-Server Backup & Clean-Machine Restore lengkap:** arsip manifest v2 kini ikut mencadangkan dan memulihkan `fleet.json`, `notifications.json`, dan `remote.json` di samping `kidea.db`, `shares.json`, `settings.json`, `ai_config.json`, definisi aplikasi, serta AppData, lengkap dengan hot-reload thread-safe dan sinkronisasi ulang SMB + NFS.
- **Paket Diagnostik Satu Klik (`GET /api/system/support-bundle`):** endpoint khusus admin yang menghasilkan arsip `.tar.gz` berisi 8 laporan JSON dengan penyensoran otomatis seluruh token (`kidea_hub_*`, `kidea_node_*`, `tskey-*`, `Bearer`, `--token`, kata sandi, API key, dan bot token), dapat diunduh langsung dari panel *Diagnostik*.
- **Otomatisasi CI Rilis & Gate Kesiapan:** workflow `imager.yml` dan `desktop.yml` kini terpicu otomatis pada event `release: [published]` untuk melampirkan installer Windows/macOS/Linux ke GitHub Release tanpa terblokir filter `paths:`, dan `scripts/release-readiness.py --check` berjalan otomatis di `scripts/dev-check.sh`.

---

## Jadwal 12 Minggu Menuju Rilis Publik `v1.0.0`

| Fase | Rentang Tanggal | Versi / Tag | Fokus Pekerjaan | Syarat Lulus (Exit Gate) |
|---|---|---|---|---|
| **Fase 1 · Release Candidate Beta** | **2 – 15 Jan 2027** (Minggu 1–2) | `v0.6.0-beta.1` | Sinkronisasi versi lewat `scripts/release-readiness.py --set-version 0.6.0-beta.1`, terbitkan rilis GitHub agar seluruh artefak (tarball amd64/arm64, ISO hybrid x86_64, image RPi/RK3588/VM, Kidea Imager & Kidea Desktop 3 OS) terlampir otomatis. Verifikasi unduhan anonim dari luar CI dan kecocokan SHA-256. | Seluruh tautan unduhan publik mengembalikan HTTP 200 tanpa login, checksum cocok, dan semua workflow CI hijau. |
| **Fase 2 · Gelombang Uji Fisik 1 (Hardware QA)** | **16 Jan – 5 Feb 2027** (Minggu 3–5) | `v0.7.0-beta.2` | Eksekusi [Master Panduan Uji Fisik Terpadu](uji-fisik-terpadu.md) pada perangkat nyata: 3 mini PC x86_64 UEFI, 1 papan ARM64 fisik (Raspberry Pi 4/5 atau RK3588), 1 KideaNAS produksi, serta klien Windows, macOS, Linux, Android, dan iOS. Uji: flash USB via Kidea Imager, `kidea-firstboot.json`, aktivasi dari HP, SMB & NFS dari 2 klien, pembuatan RAID-1 & ganti disk rusak, backup 10 GiB ke USB eksternal, cabut USB saat backup (wajib gagal aman tanpa menulis ke disk sistem), serta restore penuh ke SSD baru dalam <= 60 menit. | Berita acara uji fisik lulus tanpa bug kritis pada boot, data loss, izin akses, maupun kegagalan restore. |
| **Fase 3 · Perbaikan Temuan Fisik, Code Signing & RC1** | **6 – 26 Feb 2027** (Minggu 6–8) | `v0.9.0-rc.1` | Tutup seluruh bug driver/Wi-Fi/NIC/RAID/USB yang ditemukan pada Gelombang Uji Fisik 1 (manfaatkan *Unduh Paket Diagnostik* dari mesin uji). Siapkan penandatanganan kode Windows Authenticode & macOS Developer ID / Notarization untuk Kidea Imager & Kidea Desktop agar peringatan SmartScreen/Gatekeeper hilang (opsional tetap dokumentasikan checksum bila sertifikat belum terbit). Uji 3 siklus upgrade & rollback OS nyata (`rc.1` <-> `beta.2`) dengan 10 aplikasi inti tetap utuh. | Zero P0/P1 terbuka, 3 siklus upgrade + rollback mempertahankan akun/share/aplikasi, seluruh 10 aplikasi inti lulus uji fungsi & rollback digest. |
| **Fase 4 · Pilot 14 Hari & Uji Kegunaan Pengguna Awam** | **27 Feb – 20 Mar 2027** (Minggu 9–11) | `v1.0.0-rc.2` | Jalankan 3–5 perangkat nyata terus-menerus selama 14 hari (keluarga & kantor kecil berbahasa Indonesia) dengan pemantauan Kidea Fleet, notifikasi aktif, dan backup harian otomatis. Lakukan uji kegunaan 5 pengguna awam menggunakan ponsel asli: aktivasi, sambungkan HP, unggah berkas pertama, dan bagikan folder anggota dalam <= 5 menit tanpa bantuan teknisi. Lakukan uji restore nyata pada tiap perangkat pilot di akhir hari ke-14. | >= 4 dari 5 pengguna awam berhasil <= 5 menit; 0 kehilangan data selama 14 hari; semua perangkat pilot berhasil dipulihkan dari cadangan; metrik RAM/watt/throughput SMB 1 & 8 GiB terdokumentasi jujur. |
| **Fase 5 · Pembekuan Kode & Peluncuran Publik** | **21 – 31 Mar 2027** (Minggu 12) | `v1.0.0` | Pembekuan fitur (*code freeze*) 21 Maret. Pembaruan dokumentasi dukungan perangkat per model yang benar-benar teruji, halaman unduhan resmi, catatan rilis publik, dan audit keamanan akhir. Tag & terbitkan `v1.0.0` pada 29–30 Maret, verifikasi unduhan anonim ulang, lalu umumkan ke publik paling lambat **31 Maret 2027**. | Rilis `v1.0.0` terbit lengkap di GitHub Releases dengan matriks perangkat teruji, checksum terverifikasi, dan zero regresi pada `dev-check.sh`. |

---

## Risiko Utama & Mitigasi

1. **Keterlambatan sertifikat Code Signing Windows/macOS:** mulai pengajuan sertifikat paling lambat pertengahan Januari 2027 agar selesai sebelum Fase 3.
2. **Perbedaan driver Wi-Fi/NIC pada mini PC bekas & papan ARM64:** catat model perangkat yang benar-benar lulus uji fisik ke matriks dukungan resmi; jangan mengklaim dukungan model yang belum pernah dibooting.
3. **Kegagalan tersembunyi pada backup/restore basis data aplikasi:** wajib membuka UI aplikasi setelah restore dan memverifikasi isi data/transaksi pengguna, bukan sekadar memeriksa status kontainer `running`.

## Perintah Rutin Sebelum Setiap Tag Rilis

```bash
# 1. Sinkronkan seluruh versi (VERSION, web, Tauri, Cargo)
python3 scripts/release-readiness.py --set-version 0.6.0-beta.1

# 2. Jalankan seluruh verifikasi lokal (Go, Linux amd64/arm64, Python, Web, Preview, Installer, Readiness)
bash scripts/dev-check.sh
```
