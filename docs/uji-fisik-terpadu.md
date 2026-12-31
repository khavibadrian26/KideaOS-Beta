# Master Panduan Uji Fisik Terpadu KideaOS (0.4 – 0.7)

- **Tanggal:** 29 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Kandidat rilis aktif:** [v0.5.0-beta.1](https://github.com/khavibadrian26/KideaOS-Beta/releases/tag/v0.5.0-beta.1) (commit `98aa677970d4`, 25 aset terbit & terverifikasi)
- **Tujuan:** Menggabungkan seluruh gerbang pengujian perangkat keras nyata dari [rencana-0.4-beta-internal.md](rencana-0.4-beta-internal.md), [rencana-0.5-beta-publik.md](rencana-0.5-beta-publik.md), dan [rencana-multiplatform-0.5-0.7.md](rencana-multiplatform-0.5-0.7.md) ke dalam satu lembar eksekusi terpadu.
- **Dokumen pendamping:**
  - Matriks perangkat per model: [perangkat/README.md](perangkat/README.md)
  - Matriks 10 aplikasi inti (`amd64` & `arm64`): [matriks-uji-10-aplikasi-inti.md](matriks-uji-10-aplikasi-inti.md)
  - Protokol uji kegunaan 5 pengguna HP (`0.5-08`): [uji-kegunaan-hp-0.5.md](uji-kegunaan-hp-0.5.md)
  - Prosedur rinci backup/USB 0.4: [uji-fisik-0.4-beta-internal.md](uji-fisik-0.4-beta-internal.md)

---

## Cara Menggunakan Panduan Ini

1. Jalankan pengujian secara berurutan dari **Bagian A** sampai **Bagian E** (atau per kelompok perangkat yang tersedia).
2. Centang `[x]` hanya bila kriteria lulus benar-benar tercapai pada perangkat nyata.
3. Setiap kegagalan, *hang*, teks membingungkan, atau perbedaan perilaku catat pada **Bagian F (Log Temuan & Revisi)** lengkap dengan log `journalctl`, model perangkat, dan langkah reproduksi. Setelah sesi uji selesai, seluruh temuan direvisi sekaligus.

---

## Bagian A · Verifikasi Rilis & Identitas Build (`0.4-07`, `MP-05`)

- [ ] **Unduhan anonim:** Unduh seluruh artefak rilis dari tab *private/incognito* (tanpa login GitHub): `install-kidea.sh`, tarball `amd64`/`arm64`, ISO `amd64`/`arm64`, image RPi 4/5, image RK3588, image VM VHDX/VZ, `images.json`, `rpi-imager-os-list.json`, dan `SHA256SUMS`.
- [ ] **Checksum cocok:** `sha256sum -c` lulus 100% pada setiap artefak yang diunduh.
- [ ] **Identitas build seragam:** Nilai **Version**, **Commit**, dan **Build Time** di halaman **Settings** dashboard cocok dengan `/etc/kidea-release` dan `manifest.json` rilis.

---

## Bagian B · Pemasangan, Boot & Perangkat Multi-Platform (`MP-02`, `MP-03`, `MP-05`, `MP-07`–`MP-13`)

### B.1 · Mini PC x86 UEFI & PC/Server BIOS Lama (`MP-02`, `0.5-06`)
- [ ] Tulis ISO `x86_64` hybrid ke flashdisk USB (`dd` / balenaEtcher / Rufus mode DD / Kidea Imager).
- [ ] Boot **UEFI** di mini PC x86 nyata: menu GRUB tampil jelas, pemilihan disk menampilkan model & ukuran, konfirmasi hapus disk tetap interaktif (tidak menghapus otomatis).
- [ ] Boot **Legacy BIOS** di PC/server x86 lama: menu `vesamenu` tampil tanpa teks terpotong, instalasi selesai bersih.
- [ ] Setelah reboot (USB dicabut), layar konsol `tty1` menampilkan URL + kode QR aktivasi; aktivasi dari HP berhasil, unggah berkas uji, reboot lagi, dan berkas tetap utuh (SHA-256 cocok).

### B.2 · Raspberry Pi 4 (8 GB) & Raspberry Pi 5 dari SSD USB (`MP-03`, `MP-05`, `0.5-07`)
- [ ] Jalankan Raspberry Pi Imager resmi dengan repo kustom:
  ```bash
  rpi-imager --repo https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.5.0-beta.1/rpi-imager-os-list.json
  ```
- [ ] Pastikan entri KideaOS tampil untuk Pi 4 & Pi 5, proses unduh + verifikasi `SHA-256` + tulis ke **SSD USB** lulus tanpa galat.
- [ ] (Opsional uji `MP-04` nyata) Salin `kidea-firstboot.example.json` → `kidea-firstboot.json` di partisi `KIDEA-BOOT` dengan SSID/Wi-Fi uji.
- [ ] Boot **Raspberry Pi 4** dan **Raspberry Pi 5** dari SSD USB:
  - [ ] Rootfs otomatis meluas memenuhi kapasitas SSD (`df -h /`).
  - [ ] `kidea-firstboot.json` otomatis terhapus setelah diterapkan dan sandi Wi-Fi tidak muncul di `/var/lib/kidea/firstboot-applied.json` maupun `journalctl`.
  - [ ] Konsol `tty1` menampilkan QR, aktivasi dari HP sukses, reboot mempertahankan akun & berkas uji.

### B.3 · Papan RK3588 & ISO `arm64` UEFI Generik (`MP-11`)
- [ ] Flash image RK3588 (`orangepi5` atau `rock-5b`) ke NVMe/eMMC/SD, boot, pastikan wizard login awal Armbian tidak menghalangi, QR konsol tampil, dan alur login + unggah + reboot lulus.
- [ ] Boot ISO `arm64` UEFI pada 1 VM atau server ARM64 UEFI nyata, selesaikan instalasi interaktif, reboot, dan verifikasi dashboard terbuka.

### B.4 · Kidea Imager Lintas 3 OS (`MP-07`)
- [ ] Jalankan Kidea Imager pada **Windows**, **macOS**, dan **Linux**:
  - [ ] **Uji keamanan wajib:** Disk sistem host (`C:\` / `PhysicalDrive0`, `/dev/disk0`, `/dev/nvme0n1` `/`) **tidak pernah** muncul pada daftar pilihan dan selalu ditolak oleh `kidea-imager-writer`.
  - [ ] Tulis image ke USB removable + verifikasi baca ulang `SHA-256` lulus; media hasil tulis berhasil boot.

### B.5 · Kidea Desktop Windows & macOS (`MP-08`, `MP-09`, `MP-10`, `MP-12`)
- [ ] **Windows 11 Pro (Hyper-V + External Virtual Switch, `MP-09`):** VM VHDX menyala, memperoleh IP LAN sendiri, SMB dapat diakses dari perangkat kedua di LAN via IP VM, UI tidak menampilkan panel S.M.A.R.T./RAID (`vm-desktop`), siklus stop/start/backup VHDX tidak menghilangkan data.
- [ ] **Windows Home (Mode Ringan WSL2, `MP-12`):** berjalan dengan `systemd` & `networkingMode=mirrored`, UI menampilkan peringatan jujur tanpa SMB port 445, akses web/unggah berkas berfungsi.
- [ ] **macOS 14+ Apple Silicon (`MP-10`) & Mac Intel (`MP-12`):** VM berjalan via VZ/Lima, dashboard terbuka dari HP di LAN, data bertahan setelah restart Mac, batasan mode VM tampil jelas di UI.

---

## Bagian C · Keamanan, Hak Akses & Pemulihan Bencana (`0.4-01`, `0.4-02`, `0.4-09`, `0.5-01`, `0.5-02`)

### C.1 · Isolasi Hak Docker (`0.5-01`)
- [ ] Jalankan `id kidea-svc` di host Linux terpasang: pastikan grup `docker` **TIDAK** ada pada daftar grup `kidea-svc`.
- [ ] Pasang, restart, dan hapus minimal 1 aplikasi Docker melalui dashboard — seluruh operasi Compose berjalan lewat `kidea-helper` tanpa error izin.

### C.2 · Peran Pemilik (`admin`), Anggota (`member`), dan Tamu (`viewer`) (`0.5-02`)
- [ ] Uji dari **dua klien berbeda** (mis. HP + PC) lewat browser dan SMB:
  - [ ] `admin`: penuh (unggah/unduh semua share, kelola pengguna, aplikasi, backup).
  - [ ] `member`: hanya melihat & mengunggah pada share yang diizinkan; akses share lain dan endpoint admin ditolak (`403`), tidak bisa menghapus folder root share.
  - [ ] `viewer`: hanya pemantauan; unggah/unduh transfer dan backup/recovery ditolak (`403`).

### C.3 · Backup Eksternal & Simulasi Kehilangan Disk Sistem (`0.4-01`, `0.4-02`, `0.4-09`)
- [ ] Siapkan dataset uji **10 GiB** di folder NAS + minimal 1 aplikasi dengan data/basis data (mis. **Memos** atau **Homebox**).
- [ ] Arahkan tugas backup ke **disk USB eksternal**, jalankan backup penuh, catat waktu & checksum.
- [ ] **Uji cabut USB:** Cabut disk USB eksternal, jalankan ulang backup → tugas **wajib gagal dengan pesan jelas** dan **tidak menulis apa pun ke disk sistem**.
- [ ] **Simulasi kehilangan disk sistem:** Pasang KideaOS bersih pada disk sistem baru, sambungkan disk USB cadangan saja (disk sistem lama dilepas), impor cadangan dari layar penyiapan/pemulihan:
  - [ ] Target waktu pemulihan 10 GiB: **≤ 60 menit** (catat durasi aktual: `___ menit`).
  - [ ] Verifikasi pasca-restore: akun pemilik & anggota bisa login, izin share cocok, `sha256sum` berkas cocok 100%, dan data aplikasi (catatan/transaksi) terbuka utuh di browser.

---

## Bagian D · 10 Aplikasi Inti & Rollback (`0.5-03`, `0.5-04`)

- [ ] Jalankan siklus penuh (**pasang → buat data pengguna → reboot → update digest kandidat → rollback → cek data utuh**) untuk 10 aplikasi inti (`memos`, `syncthing`, `pairdrop`, `homebox`, `ntfy`, `adguard`, `beszel`, `pocket-id`, `caddy`, `adminer`) pada `amd64` dan `arm64`.
- [ ] Catat seluruh hasil langsung pada [matriks-uji-10-aplikasi-inti.md](matriks-uji-10-aplikasi-inti.md).

---

## Bagian E · Kinerja, Pembaruan OTA (`1.0`), Uji Kegunaan HP & Matriks Perangkat (`0.5-08`, `MP-13`)

- [ ] **3 siklus upgrade & rollback sistem OTA (`1.0`):** Dari **Settings → Pembaruan Sistem KideaOS (OTA) & Rollback**, jalankan 3 siklus pembaruan & rollback (termasuk uji paket offline `.tar.gz` terverifikasi SHA-256 dan uji simulasi gagal sehat → *auto-rollback* otomatis via `kidea-helper`), lalu pastikan akun, share SMB, izin, dan data aplikasi tetap utuh 100%.
- [ ] Jalankan protokol 5 pengguna baru pada [uji-kegunaan-hp-0.5.md](uji-kegunaan-hp-0.5.md) (target lulus: **≥ 4 dari 5** menghubungkan HP & mengunggah berkas dalam **≤ 5 menit** tanpa bantuan).
- [ ] Catat RAM idle, daya listrik idle (30 menit), throughput SMB berkas 1 GiB & 8 GiB, serta hasil seluruh perangkat Tier 1 ke [perangkat/README.md](perangkat/README.md).

---

## Bagian F · Log Temuan Fisik & Daftar Revisi

Catat setiap kendala di bawah ini saat uji fisik berlangsung agar langsung bisa diperbaiki:

| ID Temuan | Bagian / Tiket | Perangkat & OS | Ringkasan Masalah | Prioritas (`P0`/`P1`/`P2`) | Bukti / Log (`journalctl`, screenshot) | Status Revisi |
|---|---|---|---|---|---|---|
| `QA-01` | *(contoh: B.1 / MP-02)* | *(model mini PC)* | *(isi masalah aktual)* | `P0` | *(tautan / potongan log)* | `[ ]` |
