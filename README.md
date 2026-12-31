# KIDEA - Khavi Infrastructure Deployment & Automation

> **Infrastructure Starts with an Idea.**

**Lisensi:** [Apache-2.0](LICENSE) · Hak Cipta © 2026 Khavi Badrian (lihat [NOTICE](NOTICE) dan [TRADEMARKS.md](TRADEMARKS.md)).

**KIDEA** adalah platform manajemen server Linux dan NAS modern (*KIDEA OS*, *KIDEA Server*, dan *KIDEA Control*) yang dibangun dengan daemon Go ultra-ringan (`kidead`), helper berhak istimewa terisolasi (`kidea-helper`), antarmuka berbasis React & TypeScript, serta utilitas host lintas platform berbasis Rust & Tauri v2 (**Kidea Imager** & **Kidea Desktop**) — mendukung Linux `amd64` (`x86_64`) dan `arm64` (`aarch64`).

## v0.5.0-beta.1 (Kandidat Beta Multi-Platform)

Kandidat rilis **`v0.5.0-beta.1`** ditujukan untuk pengujian pada jaringan uji privat dan pelaksanaan **Fase Uji Fisik Terpadu** ([panduan uji fisik terpadu](docs/uji-fisik-terpadu.md) · [matriks perangkat Tier 1](docs/perangkat/README.md)). Installer mengaktifkan HTTPS pada port `8088` (mode development tanpa `--https` menggunakan HTTP). **Jangan gunakan kandidat beta untuk menyimpan satu-satunya salinan data** sebelum lulus pengujian pada perangkat fisik Anda.

Semua **25 artefak rilis resmi** (`v0.5.0-beta.1`) — termasuk skrip installer, paket Linux `amd64`/`arm64`, ISO `amd64`/`arm64`, image Raspberry Pi 4/5, image RK3588, image VM Hyper-V/macOS, `images.json`, `rpi-imager-os-list.json`, `manifest.json`, dan `SHA256SUMS` — diterbitkan pada satu halaman: [GitHub Releases KideaOS-Beta](https://github.com/khavibadrian26/KideaOS-Beta/releases).

### 3 Jalur Pemasangan

#### 1. Linux yang Sudah Ada (`amd64` & `arm64`)
Untuk memasang KIDEA OS di atas Debian 12+, Ubuntu 22.04+, Raspberry Pi OS (64-bit), atau Armbian (64-bit):

```bash
curl -fsSL https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/install-kidea.sh -o install-kidea.sh &&
  sudo bash ./install-kidea.sh --version v0.5.0-beta.1
```

Lihat [panduan instalasi Linux (`amd64` & `arm64`)](docs/install-linux.md) untuk opsi offline (`--tarball`), `--strict`, `--dry-run`, dan verifikasi checksum.

#### 2. Bare-Metal PC/Server & SBC ARM64
Tulis image ke flashdisk USB atau SSD USB menggunakan **Kidea Imager** ([`imager/`](imager/README.md)), Raspberry Pi Imager, balenaEtcher, atau `dd` (selalu cocokkan `.sha256` terlebih dahulu):

- **Mini PC x86 UEFI & PC/Server BIOS lama:** ISO hybrid `KIDEA-OS-<versi>-<sha12>-amd64.iso` (pemilihan disk interaktif dengan konfirmasi manual).
- **Server / VM ARM64 UEFI generik:** ISO `KIDEA-OS-<versi>-<sha12>-arm64.iso`.
- **Raspberry Pi 4 (8 GB) & Raspberry Pi 5 (`arm64`, disarankan SSD USB):** image siap boot `*-rpi-arm64.img.xz` ([panduan RPi](images/arm64/rpi/README.md)), atau langsung lewat repositori kustom Raspberry Pi Imager resmi:
  ```bash
  rpi-imager --repo https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/rpi-imager-os-list.json
  ```
- **Papan RK3588 (`arm64`):** image siap boot untuk Orange Pi 5 (`*-rk3588-orangepi5-arm64.img.xz`) dan Radxa Rock 5B (`*-rk3588-rock-5b-arm64.img.xz`) ([panduan RK3588](images/arm64/rk3588/README.md)).
- **Konfigurasi awal tanpa layar (opsional):** letakkan berkas `kidea-firstboot.json` (hostname, zona waktu, kunci SSH, atau Wi-Fi) pada partisi `KIDEA-BOOT`; daemon memvalidasi berkas secara ketat lalu menimpa nol dan menghapusnya otomatis setelah diterapkan.

#### 3. PC Windows & macOS (Kidea Desktop / Appliance VM)
Untuk menjalankan KIDEA OS sebagai *server pribadi di PC/Mac* melalui **Kidea Desktop** ([`desktop/`](desktop/README.md)) dan image VM resmi ([panduan image VM](images/vm/README.md)):

- **Windows 10/11 Pro/Enterprise/Education:** Hyper-V Gen-2 dengan *External Virtual Switch* memakai image VHDX (`*-vm-hyperv-amd64.vhdx.xz` atau `*-vm-hyperv-arm64.vhdx.xz`).
- **Windows Home:** mode ringan WSL2 (tanpa SMB port 445; akses via Web/API dengan batasan ditampilkan jujur di UI).
- **macOS (Apple Silicon & Mac Intel):** Apple Virtualization.framework / Lima memakai `*-vm-vz-arm64.img.xz` (Apple Silicon) atau Lima/QEMU (Mac Intel).

Setelah terpasang melalui jalur mana pun, cocokkan identitas build (`Version`, `BuildCommit`, `BuildTime`) pada menu **Settings** di dashboard dan berkas `/etc/kidea-release` dengan `manifest.json` atau `images.json` (10 entri target) pada rilis yang sama. Lihat juga [panduan mini PC dan smartphone](iso/PANDUAN.md).

### Kemampuan & Keamanan Utama (`v0.4` – `v0.5`)

- **Isolasi Hak Docker & Update Aplikasi Terkendali:** Daemon web `kidead` (`kidea-svc`) berjalan **tanpa** grup `docker`. Seluruh eksekusi Docker Compose divalidasi kebijakannya (*policy allowlist*) dan dijalankan secara terisolasi oleh `kidea-helper` melalui Unix socket `/run/kidea/helper.sock` (`SO_PEERCRED`). App Store mendukung pembaruan berbasis digest kandidat, pemeriksaan kesiapan (*healthcheck*) sebelum status menjadi `running`, rollback versi & data, serta filter katalog otomatis sesuai arsitektur host (`amd64`/`arm64`).
- **Kontrol Akses `admin`, `member`, dan `viewer`:**
  - `admin` (pemilik/administrator) mengelola penuh server, pengguna, aplikasi, dan backup sistem.
  - `member` (anggota keluarga/staf) dapat membaca dan mengunggah berkas hanya pada folder/share yang ditugaskan melalui Web maupun SMB tanpa hak mengelola server.
  - `viewer` dibatasi pada pemantauan dan informasi sistem.
- **Penanganan Berkas & Transfer Web:** Masuk sebagai `admin` (atau `member` pada folder yang diizinkan), buka **File Saya**, **Files**, atau **Storage → File Browser**. Sistem menampilkan ruang siap unggah (`uploadBytes` setelah menyisakan ruang pengaman hingga 5% / 512 MiB), mendukung unggahan hingga 8 GiB per berkas, memakai `O_TMPFILE` di Linux, menolak nama bentrok (`409`), ruang penuh (`507`), volume hanya baca (`403`), atau kapasitas tak terbaca (`503`), serta mengembalikan checksum SHA-256 server. Editor teks UTF-8 mendukung berkas sampai 128 KiB. Lihat [panduan uji transfer](iso/PANDUAN.md#uji-transfer-di-mini-pc).
- **Backup Eksternal & Pemulihan Mesin Bersih:** Mendukung mesin backup native, Restic, dan Rclone; mengikat tugas eksternal ke identitas volume fisik (berhenti aman saat disk USB dicabut); serta mendukung impor dan pemulihan akun, share, izin, dan data aplikasi saat aktivasi awal mesin pengganti.
- **Capability Flags Mode Host & Kidea Fleet Multi-Server Gratis:** Daemon mendeteksi mode `bare-metal`, `vm-desktop`, atau `linux-package` dan menyembunyikan fitur yang tidak tersedia pada host (mis. S.M.A.R.T./RAID di mode VM). Fitur **Kidea Fleet** untuk pengelolaan banyak server tersedia **100% gratis** tanpa paket langganan berbayar.

### Aktivasi dan Migrasi

- Daemon Go mengharuskan aktivasi awal. Buka halaman server (atau pindai kode QR pada konsol `tty1`), masukkan kode dari berkas `activation-code` di direktori data (`sudo cat /var/lib/kidea/activation-code` di Linux), lalu buat akun pemilik — atau pilih opsi **Impor Cadangan** untuk memulihkan server dari media backup. Kode aktivasi berubah setiap restart sebelum aktivasi dan hanya dapat dipakai sekali.
- Saat upgrade, cadangkan direktori data terlebih dahulu. Jika tabel akun kosong, daemon mengimpor `users.json` ke `kidea.db` dan memperbarui hash lama secara otomatis saat login berhasil.
- Di Windows (development/WSL2), jalankan `.\start-kidea.ps1` untuk memulai Docker dan KideaOS di Ubuntu WSL2 (`http://localhost:8088`). Untuk preview lokal terpisah, jalankan `.\start-kidea.ps1 -Preview` (`127.0.0.1:8089`, `kidea-preview-data`, atau ubah lewat `KIDEA_PREVIEW_PORT`).

### Build dan Pengujian ISO

Di mesin Linux Debian amd64 bersih dengan Go 1.24+, npm, `xorriso`, QEMU, `curl`, dan Python 3.11+, jalankan dari root proyek:

```bash
bash iso/build-iso.sh
bash iso/test-boot.sh
```

Builder `iso/make-installer.py` memverifikasi dan menyematkan paket `dist-linux/kidea-os-linux-<arch>.tar.gz` (`amd64` maupun `--arch arm64`) sehingga ISO membawa identitas build yang sama dengan paket Linux. Pengujian QEMU memverifikasi menu installer BIOS & UEFI; pengujian instalasi permanen, reboot, serta persistensi di perangkat fisik mengikuti [panduan uji fisik terpadu](docs/uji-fisik-terpadu.md).

## Komponen Utama
- **KIDEA Control (`web/`):** Antarmuka manajemen infrastruktur berbasis React, TypeScript, dan Vite dengan Mode Sederhana & Lanjutan, tema Dark & Light, Command Palette (`Ctrl+K`), tabel data profesional, serta grafik telemetri real-time via Server-Sent Events (SSE).
- **KIDEA Server Daemon & Helper (`kidead/`):** Mesin inti ditulis dengan **Go** (`kidead` + helper terisolasi `kidea-helper`) dan SQLite tertanam — mencakup telemetri sistem nyata, manajemen Docker Compose terisolasi, storage & file browser NAS, sinkronisasi SMB, backup/restore, autentikasi RBAC (`admin`/`member`/`viewer`), Fleet Hub gratis, serta KIDEA Diagnostics Engine.
- **Image & Installer Multi-Platform (`iso/`, `images/`):** Builder ISO hybrid `amd64` & UEFI `arm64`, image siap boot Raspberry Pi 4/5 (`images/arm64/rpi/`), image RK3588 (`images/arm64/rk3588/`), dan image VM Hyper-V VHDX / Apple VZ (`images/vm/`).
- **Kidea Imager (`imager/`):** Aplikasi penulis media boot lintas Windows/macOS/Linux berbasis **Rust + Tauri v2** (`kidea-imager-core` & `kidea-imager-writer`) dengan 5 pagar pengaman anti-tulis disk sistem host, validasi `images.json`, verifikasi baca ulang SHA-256, dan generator `kidea-firstboot.json`.
- **Kidea Desktop (`desktop/`):** Aplikasi host berbasis **Rust + Tauri v2** (`kidea-desktop-core` & `kidea-desktop-ctl`) untuk menjalankan KIDEA OS di PC Windows (Hyper-V External Switch / WSL2 mode ringan) dan macOS (Apple Virtualization.framework / Lima).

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
- `GET` dan `HEAD` pada jalur transfer yang sama mendukung unduhan sebagai lampiran serta `Range`. Akses transfer terbuka untuk sesi `admin`, serta sesi `member` khusus pada folder yang diizinkan (`403` di luar izin).
- `GET /api/apps`, `POST /api/apps/action`, `POST /api/apps/compose`, `GET /api/apps/logs`
- `GET|POST|DELETE /api/fleet/nodes`
- `GET|POST /api/ai/config`, `GET /api/ai/diagnose`, `POST /api/ai/chat`, `POST /api/ai/remediate`
- `GET /api/auth/status`, `/api/auth/login`, `/api/auth/logout`, `/api/auth/users`, `/api/auth/password`, `/api/auth/lock`
- `GET|POST /api/settings`

### Verifikasi Perubahan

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

Untuk pengujian komponen Rust (`imager/` & `desktop/`):
```sh
cd imager && cargo test --workspace
cd ../desktop && cargo test --workspace
```

Di Linux/WSL2, seluruh pemeriksaan lintas arsitektur, SPDX, aset katalog, builder image, dan installer dapat dijalankan sekaligus lewat `bash scripts/dev-check.sh`.

Gunakan variabel lingkungan `KIDEA_LARGE_TRANSFER=1` saat menjalankan tes Go untuk menguji 512 MiB + 17 byte. Tes standar memakai 4 MiB + 17 byte. Jalankan `node tests/preview-transfer.mjs --ui` untuk membuka server uji di port acak dengan data sementara. Kunjungi alamat `mobile.html` yang dicetak untuk memeriksa lebar 390 piksel. Tekan Enter di terminal untuk mengakhiri pengujian.

Dengan Node.js 22+, `node iso/test-storage-linux.mjs` menjalankan tes penyimpanan dan HTTPS di QEMU tanpa disk maupun NIC. Sediakan `vmlinuz` dan `initrd.gz` dari installer Debian amd64 di `iso/tools/install.amd` atau tetapkan `KIDEA_INSTALLER_DIR`. Tetapkan `QEMU` jika program QEMU tidak ada di PATH atau di `iso/tools/qemu`.

Jalankan `node iso/build-dev.mjs` dengan Go dan tar untuk membangun ulang paket uji serta checksum di `iso/dev/`. Proses ini mengganti paket uji sebelumnya. Gunakan `node iso/test-storage-linux.mjs --bundle` untuk menguji daemon dan halaman awal dari paket itu di QEMU.

## Lisensi & Tata Kelola

- **Lisensi Kode Sumber:** [Apache License 2.0](LICENSE) — Pemegang hak cipta: **Khavi Badrian** (2026). Lihat [NOTICE](NOTICE).
- **Merek Dagang:** Nama dan logo KIDEA tidak dicakup oleh lisensi Apache-2.0. Lihat [TRADEMARKS.md](TRADEMARKS.md).
- **Komponen Pihak Ketiga & Kompatibilitas:** Daftar dependensi Go, npm, aset wallpaper, dan status kompatibilitas Apache-2.0 tersedia di [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
- **Kontribusi:** Kontribusi mengikuti prinsip *inbound = outbound* di bawah Apache-2.0 tanpa CLA. Lihat [CONTRIBUTING.md](CONTRIBUTING.md).
- **Catatan Kebijakan & Distribusi ISO:** Kebijakan ikon katalog dibahas di [docs/logo-policy.md](docs/logo-policy.md) dan catatan teknis paket Debian/GPL pada ISO ada di [docs/distribution-notes.md](docs/distribution-notes.md).
