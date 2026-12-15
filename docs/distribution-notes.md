# Catatan Teknis Distribusi Biner, ISO Debian, dan Paket GPL — KIDEA OS

> **Penafian (Disclaimer):** Dokumen ini disusun sebagai **catatan teknis arsitektur dan rilis**, **bukan nasihat hukum**. Setiap bagian yang menyangkut penafsiran lisensi, pemenuhan kewajiban distribusi ulang, atau komersialisasi ditandai dengan **`[Perlu Tinjauan Hukum]`** agar ditinjau oleh konsultan hukum atau ahli lisensi open-source sebelum distribusi publik.

---

## 1. Dua Bentuk Artefak Distribusi & Komposisinya

Berdasarkan skrip build di repositori (`scripts/build-all.ps1`, `scripts/build-all.sh`, `iso/bundle.py`, `iso/build-iso.sh`, dan `iso/make-installer.py`), proyek menghasilkan dua bentuk distribusi utama yang berbeda dari sisi lisensi dan kandungannya:

1. **Paket Perangkat Lunak KIDEA Saja (`dist-linux/` dan `iso/KIDEA-0.3.0-debian-amd64.tar.gz`):**
   - Dibangun oleh `scripts/build-all.*` dan `iso/bundle.py`.
   - Hanya memuat biner Go `kidead` (`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`), berkas statis web `web/` (hasil build `web/dist`), berkas unit systemd (`kidead.service`), serta skrip `install-debian.sh`.
   - Kode KIDEA berada di bawah **Apache-2.0**, sedangkan daftar modul Go (`15`) dan paket npm (`163`) beserta kompatibilitasnya tercatat di `THIRD_PARTY_NOTICES.md`. Tidak ada biner Debian yang dibundel di dalam arsip ini.

2. **Image ISO Installer KIDEA OS (`iso/KIDEA-OS-0.3.0-amd64.iso`):**
   - Dibangun oleh `iso/make-installer.py` dengan melakukan remastering terhadap image resmi **`debian-13.8.0-amd64-netinst.iso`** (SHA-256 terverifikasi: `3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e`).
   - Skrip remaster menambahkan direktori `/kidea/` (memuat `kidead`, `web/`, `preseed.cfg`, `install.sh`, `kidead.service`, `kidea-console.service`), memperbarui menu boot (`/boot/grub/grub.cfg`, `/isolinux/isolinux.cfg`), dan memperbarui `/md5sum.txt`.
   - Selain kode KIDEA (Apache-2.0), file ISO tersebut **memuat paket sistem operasi Debian 13.8 (`trixie`)**, termasuk komponen dasar Linux seperti kernel Linux, GNU coreutils, GRUB, `systemd`, serta paket yang tercantum di `iso/preseed.cfg` (`sudo`, `iproute2`, `util-linux`), yang sebagian besar berlisensi **GPL-2.0**, **GPL-3.0**, atau **LGPL** (serta lisensi DFSG lainnya).

---

## 2. Kemandirian Teknis antara Kode KIDEA (Apache-2.0) dan Paket Debian (GPL/LGPL)

Secara teknis di tingkat sistem dan linkage:

- **Kompilasi Statis Tanpa C/GPL Library Linkage:** Daemon `kidead` dikompilasi sebagai biner Go mandiri dengan `CGO_ENABLED=0` (`iso/build-iso.sh`, `scripts/build-all.*`). SQLite dijalankan murni di Go/WebAssembly melalui `ncruces/go-sqlite3` dan `tetratelabs/wazero` tanpa menautkan pustaka dinamis/statis berlisensi GPL dari OS host.
- **Batas Proses User-Space:** Pada instalasi target (`iso/install.sh`), `kidead` dipasang terpisah ke `/usr/local/bin/kidead` (dijalankan sebagai pengguna sistem `kidea-svc`) dan aset frontend ke `/opt/kidea/web/`. Interaksi dengan OS Debian dilakukan melalui antarmuka kernel standar (`/proc`, syscall) atau pemanggilan utilitas baris perintah OS sebagai proses anak terpisah.
- **Paket Debian Tidak Dimodifikasi:** `iso/make-installer.py` tidak mengubah kode sumber maupun paket `.deb` bawaan Debian `netinst`; payload `/kidea/` ditambahkan secara terpisah di media installer dan disalin melalui `d-i preseed/late_command` (`iso/preseed.cfg`).
- **`[Perlu Tinjauan Hukum]`:** Memastikan bahwa penyertaan `/kidea/` bersama sistem Debian pada satu image ISO tetap diakui sebagai penggabungan (*aggregation*) dua perangkat lunak independen menurut GPLv2/GPLv3 (termasuk implikasi penggunaan skrip `preseed.cfg` / boot config terhadap batas *Corresponding Source* installer), serta memverifikasi kompatibilitas distribusi Apache-2.0 di samping komponen GPL-2.0-only vs GPL-3.0 dalam distro terkemas.

---

## 3. Kewajiban Sumber (*Corresponding Source*) Paket GPL/LGPL Saat ISO Didistribusikan `[Perlu Tinjauan Hukum]`

Meskipun kode milik KIDEA berdiri sendiri di bawah Apache-2.0, **mendistribusikan image ISO `KIDEA-OS-0.3.0-amd64.iso` (atau perangkat keras NAS dengan Debian + KIDEA OS terpasang di disk) ke pihak luar berarti mendistribusikan biner paket-paket Debian berlisensi GPL/LGPL yang terkandung di dalamnya.**

Secara praktis, kewajiban *Corresponding Source* pada lisensi GPLv2, GPLv3, dan LGPL berarti penerima ISO atau perangkat berhak memperoleh kode sumber yang tepat sesuai versi biner yang didistribusikan (bukan sekadar menunjuk ke situs upstream secara umum jika versi arsip berpotensi berubah atau dihapus dari mirror aktif).

### Rujukan Teknis Sumber Paket Debian

- **Rilis Acuan Saat Ini:** Debian `13.8.0` (`trixie`, arsitektur `amd64`), berbasis `debian-13.8.0-amd64-netinst.iso`.
- **Sumber Resmi & Arsip Versi Tepat:**
  - Repositori paket sumber Debian 13 (`deb-src`) untuk `trixie`.
  - Arsip snapshot ter-timestamp berdasarkan versi paket eksak di **Debian Snapshot Archive**: https://snapshot.debian.org/
  - Image ISO sumber resmi rilis titik Debian dari mirror CD/archive Debian (`cdimage.debian.org` / archive.debian.org saat rilis bergeser).

### Daftar Teknis Persiapan Sebelum Rilis ISO ke Publik `[Perlu Tinjauan Hukum]`

1. **Rekam Inventaris Paket Eksak per Rilis ISO:**
   - Dari ISO remaster maupun hasil instalasi bersih di VM uji, ekspor daftar seluruh `.deb` di media (`pool/` + `initrd` bila relevan) serta hasil `dpkg-query -W -f='${binary:Package}\t${Version}\t${source:Package}\t${source:Version}\n'` setelah instalasi selesai, lalu simpan manifest tersebut bersama SHA-256 ISO.
2. **Arsipkan Sumber Padanan (*Corresponding Source*) Secara Internal / Mirror Terkendali:**
   - Unduh dan simpan paket sumber Debian (`.dsc`, `.orig.tar.*`, `.debian.tar.*`) untuk setiap paket GPL/LGPL yang benar-benar ada di ISO atau image disk siap pakai (mis. via `apt-get source --download-only` terhadap daftar paket rilis tersebut dari rilis `13.8.0` / `snapshot.debian.org`).
   - Pastikan **seluruh skrip remaster dan konfigurasi** (`iso/make-installer.py`, `iso/build-iso.sh`, `iso/preseed.cfg`, `iso/install.sh`, `iso/boot-grub.cfg`, `iso/boot-bios.cfg`, `iso/kidead.service`, `iso/kidea-console.service`) ikut tersedia dalam repositori sumber rilis.
3. **Tentukan Mekanisme Pemenuhan Kewajiban Sumber:**
   - Untuk GPLv2/GPLv3, rilis publik biasanya dilakukan dengan menyediakan **tautan unduh langsung ke paket sumber** di lokasi yang sama dengan tempat unduhan ISO, atau menyertakan **penawaran tertulis (*Written Offer*)** yang berlaku minimal 3 tahun bila relevan untuk distribusi fisik/perangkat NAS (`[Perlu Tinjauan Hukum]` terkait bentuk mekanisme resmi untuk rilis unduhan web vs perangkat pra-instal).

---

## 4. Alat Build & Uji Lokal (`iso/tools/`)

Direktori `iso/tools/` (dikecualikan oleh `.gitignore`; petunjuk unduh berada di `iso/tools/README.md`) digunakan hanya di lingkungan pengembang Windows untuk membangun dan menguji ISO secara lokal:

- **QEMU** (`GPL-2.0-or-later` / `LGPL`),
- **xorriso** (`GPL-3.0-or-later`),
- **7-Zip** (`GNU LGPL` dengan catatan pembatasan kode unRAR).

Alat-alat ini **tidak ikut dibundel** ke dalam `KIDEA-0.3.0-debian-amd64.tar.gz`, `dist-linux/`, maupun `KIDEA-OS-0.3.0-amd64.iso`. Apabila kelak pihak proyek mendistribusikan aplikasi installer/flasher Windows yang menyertakan biner `xorriso`, `qemu`, atau `7z`, kewajiban kepatuhan lisensi dari alat yang dibundel tersebut akan berlaku (**`[Perlu Tinjauan Hukum]`**).

---

## 5. Catatan Tambahan & Ringkasan Poin `[Perlu Tinjauan Hukum]`

Berikut ringkasan hal-hal yang perlu ditinjau secara hukum sebelum distribusi ISO atau produk NAS komersial ke publik:

1. **`[Perlu Tinjauan Hukum]` — Mekanisme *Corresponding Source* Debian:** Memastikan proses arsip `.dsc`/tarball sumber Debian `13.8.0` serta format penawaran/hosting sumber memenuhi pasal distribusi GPLv2/GPLv3/LGPL untuk jalur unduhan ISO maupun unit NAS pra-instal.
2. **`[Perlu Tinjauan Hukum]` — Batas Agregasi ISO & GPL Compatibility:** Validasi hukum atas penyertaan payload Apache-2.0 + GPLv2/GPLv3 Debian pada satu image ISO installer.
3. **`[Perlu Tinjauan Hukum]` — Pengemasan Merek Debian:** Mengikuti pedoman merek dagang Debian (`https://www.debian.org/trademark`) jika merujuk atau mengemas media berbasis installer resmi Debian saat dipublikasikan.
4. **`[Perlu Tinjauan Hukum]` — Ikon & Merek Katalog Aplikasi:** Penentuan keputusan final atas `docs/logo-policy.md` (menghapus embed logo pihak ketiga dengan beralih ke fetch on-demand atau ikon generik) sebelum rilis ISO/komersial.
5. **`[Perlu Tinjauan Hukum]` — Penyertaan File Kepatuhan dalam Artefak Rilis:** Memastikan `LICENSE`, `NOTICE` (termasuk pengalihan catatan `NOTICE` upstream `wazero` dan `yaml.v3`), dan `THIRD_PARTY_NOTICES.md` ikut disertakan bersama distribusi biner (`dist-linux/`, tarball Debian, serta ISO).
