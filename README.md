# KIDEA — Khavi Infrastructure Deployment & Automation

> **Infrastructure Starts with an Idea.**

**Lisensi:** [Apache-2.0](LICENSE) · Hak Cipta © 2026 Mhd. Khavi Badrian (lihat [NOTICE](NOTICE) dan [TRADEMARKS.md](TRADEMARKS.md)).

**KIDEA** adalah platform manajemen server Linux dan NAS modern (*KIDEA OS*, *KIDEA Server*, dan *KIDEA Control*) yang dibangun dengan daemon Go ultra-ringan (`kidead`), helper berhak istimewa terisolasi (`kidea-helper`), serta antarmuka berbasis React & TypeScript — mendukung Linux `amd64` (`x86_64`) dan `arm64` (`aarch64`).

## v0.4.0-beta.1 (Beta Internal)

Gunakan Go 1.24+ dan Node.js dengan npm. Jalankan versi ini di jaringan uji privat. Installer mengaktifkan HTTPS di port 8088. Perintah development tanpa --https masih menggunakan HTTP. Lihat [panduan instalasi cepat Linux (`amd64` & `arm64`)](docs/install-linux.md) dan [panduan mini PC dan smartphone](iso/PANDUAN.md). Jangan gunakan untuk menyimpan satu-satunya salinan data.

### Instalasi Cepat Linux (`amd64` & `arm64`) & ISO

Semua paket rilis resmi (tarball `linux/amd64`, `linux/arm64`, ISO `KIDEA-OS-<versi>-<sha12>-amd64.iso`, `manifest.json`, dan checksum `.sha256`) diterbitkan pada satu halaman: [GitHub Releases KideaOS-Beta](https://github.com/khavibadrian26/KideaOS-Beta/releases).

Untuk memasang KIDEA OS di atas Debian 12+, Ubuntu 22.04+, Raspberry Pi OS (64-bit), atau Armbian, unduh skrip installer sesuai tag rilis (termasuk kandidat beta seperti `v0.4.0-beta.1`) lalu jalankan:

```bash
curl -fsSL https://github.com/khavibadrian26/KideaOS-Beta/releases/download/<tag>/install-kidea.sh -o install-kidea.sh &&
  sudo bash ./install-kidea.sh --version <tag>
```

Untuk pemasangan baru dari ISO `amd64` (UEFI/BIOS), unduh `KIDEA-OS-<versi>-<sha12>-amd64.iso` beserta berkas `.sha256`-nya dari halaman rilis di atas, lalu verifikasi checksum (`sha256sum -c`) sebelum menulis ke USB.

Setelah terpasang, cocokkan identitas build (`Version`, `BuildCommit`, `BuildTime`) pada menu **Settings** di dashboard dan berkas `/etc/kidea-release` dengan `manifest.json` pada rilis yang sama. Jika rilis publik belum tersedia atau mengembalikan HTTP 404, gunakan skrip dari checkout dan arsip `kidea-os-linux-amd64.tar.gz` atau `kidea-os-linux-arm64.tar.gz` lokal. Langkah verifikasi checksum, pemasangan offline, dan simulasi ada di [panduan instalasi Linux](docs/install-linux.md).

### Pengembangan setelah v0.3.0 Alpha

Kode sumber dan [paket uji Debian amd64](iso/dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz) sudah mendukung transfer biner, pemeriksaan kapasitas volume siap unggah, `O_TMPFILE` di Linux, serta inventaris pohon mount `lsblk --tree`. ISO dan arsip rilis awal v0.3.0 tetap memakai kode lama. [Panduan uji transfer](iso/PANDUAN.md#uji-transfer-di-mini-pc) menjelaskan pilihan menjalankan paket tanpa memasang layanan dan cara membandingkan hasil unduhan.

- Masuk sebagai pemilik atau admin, buka **File Saya**, pilih folder, lalu **Unggah**. Jendela **Files** dan tab **File Browser** di Storage menyediakan perintah serta indikator ruang siap unggah (`uploadBytes` setelah menyisakan ruang pengaman hingga 5% / 512 MiB).
- Pilih satu atau beberapa berkas. Batas saat ini 8 GiB per berkas. Sistem menolak unggahan bila ruang siap unggah tidak cukup (`507`), volume hanya baca (`403`), atau kapasitas folder gagal diperiksa (`503`). Antrean berjalan selama tab tetap terbuka. **Batalkan** menghentikan sisa antrean. Berkas yang sudah selesai tetap ada. Periksa folder bila koneksi terputus saat server mengonfirmasi hasil.
- Unggahan bernama sama ditolak. Gunakan ikon **Unduh** untuk mengambil berkas asli. Editor ditujukan untuk teks UTF-8 sampai 128 KiB. Rincian unggahan menampilkan SHA-256 dari server.
- Di Windows, jalankan `.\start-kidea.ps1` untuk memulai Docker dan KideaOS di Ubuntu WSL2. Peluncur memakai layanan systemd `docker` dan `kidead` yang sudah terpasang. Buka http://localhost:8088.

### Aktivasi dan migrasi

- Daemon Go mengharuskan login. Buka halaman server, masukkan kode dari file `activation-code` di direktori data dan buat akun pemilik. Di Linux gunakan `sudo cat /var/lib/kidea/activation-code`. Kode berubah setiap restart sebelum aktivasi dan hanya dapat digunakan sekali.
- Saat upgrade, cadangkan direktori data terlebih dahulu. Jika tabel akun kosong, daemon mengimpor `users.json` ke `kidea.db`. Akun admin yang sudah memiliki password dapat langsung login. Hash lama diperbarui saat login berhasil. Lindungi salinan JSON lama. Pengaturan dan katalog masih menggunakan berkas terpisah.
- Viewer dibatasi pada pemantauan dan informasi sistem. Kelola file dan aplikasi dengan akun administrator.
- Untuk pengujian lokal, jalankan `.\start-kidea.ps1 -Preview`. Preview Windows memakai `127.0.0.1:8089`, cookie terpisah dan `kidea-preview-data`. Port 8088 khusus untuk KideaOS. Gunakan `KIDEA_PREVIEW_PORT` untuk memilih port preview lain.

### Build dan pengujian ISO

Di mesin Linux Debian amd64 bersih dengan Go 1.24+, npm, xorriso, QEMU x86, curl dan Python 3.11+, jalankan dari root proyek:

```bash
bash iso/build-iso.sh
bash iso/test-boot.sh
```

Pengujian QEMU merekam tampilan menu installer tanpa disk virtual. Gunakan --enter untuk memulai installer di RAM. Pengujian instalasi permanen, restart serta persistensi memerlukan VM dengan disk terpisah. Builder `iso/make-installer.py` memverifikasi dan menyematkan paket `dist-linux/kidea-os-linux-amd64.tar.gz` sehingga ISO membawa identitas build yang sama dengan paket Linux.

## Komponen Utama
- **KIDEA Control (`web/`):** Antarmuka manajemen infrastruktur bergaya Linear, Vercel, Proxmox VE, Cockpit, dan TrueNAS dengan tema Dark & Light, Command Palette (`Ctrl+K`), tabel data profesional (sorting, filtering, pagination, bulk actions, column visibility), serta grafik telemetri real-time via Server-Sent Events (SSE).
- **KIDEA Server Daemon (`kidead/`):** Mesin inti ditulis dengan **Go** dengan SQLite untuk akun lokal — mengumpulkan telemetri sistem nyata (`/proc` & `statfs` di Linux, `kernel32.dll` & `iphlpapi.dll` di Windows), manajemen Docker Compose, storage & file browser NAS, autentikasi pengguna, serta KIDEA Diagnostics Engine.
- **KIDEA OS ISO (`iso/`):** Skrip `xorriso` & unit `systemd` untuk membangun image bootable `KIDEA-OS-0.3.0-amd64.iso`.
- **Desktop Client (`desktop/`):** Panduan pembungkusan `KIDEA Control` menjadi aplikasi desktop Windows/macOS via Tauri.

## Menjalankan di Lingkungan Development / Preview

```bash
# 1. Build frontend KIDEA Control
cd web && npm install && npm run build

# 2. Jalankan KIDEA Server Daemon (API + UI di http://localhost:8088)
cd ../kidead && go run .
```

Untuk host Windows dengan kebijakan Smart App Control yang memblokir eksekusi binary Go lokal:
```powershell
.\start-kidea.ps1
```

## API Endpoints Utama
- `GET /api/system/metrics` & `GET /api/system/stream` (SSE real-time)
- `GET /api/system/logs` & `POST /api/terminal/exec` (Safe Console)
- `GET /api/storage/overview`, `/api/storage/files`, `/api/storage/shares` (`overview` menyertakan `nasVolume` dan pohon `physicalDrives`; `files` menyertakan `volume` folder tujuan)
- `PUT /api/storage/transfer?path=%2FMedia%2Ffoto.jpg` menerima badan biner `application/octet-stream`. Respons `201` memuat `path`, `sizeBytes` dan `sha256`. Nama bentrok menghasilkan `409`, ukuran berlebih `413`, ruang volume penuh `507`, kapasitas tak terbaca `503`, dan volume hanya baca `403`.
- `GET` dan `HEAD` pada jalur transfer yang sama mendukung unduhan sebagai lampiran serta `Range`. Semua metode transfer memerlukan sesi admin pada daemon Go.
- `GET /api/apps`, `POST /api/apps/action`, `POST /api/apps/compose`, `GET /api/apps/logs`
- `GET|POST|DELETE /api/fleet/nodes`
- `GET|POST /api/ai/config`, `GET /api/ai/diagnose`, `POST /api/ai/chat`, `POST /api/ai/remediate`
- `GET /api/auth/status`, `/api/auth/login`, `/api/auth/logout`, `/api/auth/users`, `/api/auth/password`, `/api/auth/lock`
- `GET|POST /api/settings`

### Verifikasi perubahan

Jalankan dari root dengan dependensi web terpasang. Di Windows, gunakan `npm.cmd` dan `.\node_modules\.bin\tsc.cmd` jika PowerShell membatasi skrip.

```sh
cd web
npm run build
./node_modules/.bin/tsc --noEmit
cd ../kidead
go test -count=1 ./...
go vet ./...
cd ..
node tests/preview-transfer.mjs
```

Gunakan variabel lingkungan `KIDEA_LARGE_TRANSFER=1` saat menjalankan tes Go untuk menguji 512 MiB + 17 byte. Tes standar memakai 4 MiB + 17 byte. Jalankan `node tests/preview-transfer.mjs --ui` untuk membuka server uji di port acak dengan data sementara. Kunjungi alamat `mobile.html` yang dicetak untuk memeriksa lebar 390 piksel. Tekan Enter di terminal untuk mengakhiri pengujian.

Dengan Node.js 22+, `node iso/test-storage-linux.mjs` menjalankan tes penyimpanan dan HTTPS di QEMU tanpa disk maupun NIC. Sediakan `vmlinuz` dan `initrd.gz` dari installer Debian amd64 di `iso/tools/install.amd` atau tetapkan `KIDEA_INSTALLER_DIR`. Tetapkan `QEMU` jika program QEMU tidak ada di PATH atau di `iso/tools/qemu`.

Jalankan `node iso/build-dev.mjs` dengan Go dan tar untuk membangun ulang paket uji serta checksum di `iso/dev/`. Proses ini mengganti paket uji sebelumnya. Gunakan `node iso/test-storage-linux.mjs --bundle` untuk menguji daemon dan halaman awal dari paket itu di QEMU.

## Lisensi & Tata Kelola

- **Lisensi Kode Sumber:** [Apache License 2.0](LICENSE) — Pemegang hak cipta: **Mhd. Khavi Badrian** (2026). Lihat [NOTICE](NOTICE).
- **Merek Dagang:** Nama dan logo KIDEA tidak dicakup oleh lisensi Apache-2.0. Lihat [TRADEMARKS.md](TRADEMARKS.md).
- **Komponen Pihak Ketiga & Kompatibilitas:** Daftar dependensi Go, npm, aset wallpaper, dan status kompatibilitas Apache-2.0 tersedia di [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
- **Kontribusi:** Kontribusi mengikuti prinsip *inbound = outbound* di bawah Apache-2.0 tanpa CLA. Lihat [CONTRIBUTING.md](CONTRIBUTING.md).
- **Catatan Kebijakan & Distribusi ISO:** Kebijakan ikon katalog dibahas di [docs/logo-policy.md](docs/logo-policy.md) dan catatan teknis paket Debian/GPL pada ISO ada di [docs/distribution-notes.md](docs/distribution-notes.md).
