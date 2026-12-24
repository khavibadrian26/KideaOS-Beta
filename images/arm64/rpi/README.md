# Image KideaOS ARM64 untuk Raspberry Pi 4 & Raspberry Pi 5

Image siap boot ini dirancang untuk **Raspberry Pi 4 (64-bit)** dan **Raspberry Pi 5** tanpa proses installer interaktif. Pada boot pertama, KideaOS otomatis memperluas partisi rootfs, menerapkan `kidea-firstboot.json` bila tersedia pada partisi `KIDEA-BOOT` lalu menghapus kredensial sensitifnya, dan menampilkan kode QR aktivasi di layar konsol (`tty1`).

> **Rekomendasi media:** Gunakan **SSD USB** (USB 3.0 / NVMe enclosure) alih-alih kartu microSD. Beban tulis NAS, SQLite WAL, dan kontainer Docker jauh lebih andal serta cepat di SSD USB dibandingkan kartu microSD.

---

## 1. Cara Menulis Image (Flash)

### Opsi A — Raspberry Pi Imager (Repo Kustom Resmi)
1. Pasang [Raspberry Pi Imager](https://www.raspberrypi.com/software/) (`raspberrypi/rpi-imager`, lisensi **Apache-2.0**).
2. Jalankan Raspberry Pi Imager dengan URL repositori kustom KideaOS dari halaman GitHub Release:
   ```bash
   rpi-imager --repo https://github.com/khavibadrian26/KideaOS-Beta/releases/download/<TAG>/rpi-imager-os-list.json
   ```
3. Pilih **Raspberry Pi 4** atau **Raspberry Pi 5**, pilih **KideaOS**, pilih **SSD USB** (atau kartu SD), lalu klik tulis. Imager memverifikasi `image_download_sha256` dan `extract_sha256` secara otomatis.

### Opsi B — balenaEtcher atau `dd`
1. Unduh `KIDEA-OS-<versi>-<hash>-rpi-arm64.img.xz` beserta berkas `.sha256` dari GitHub Release.
2. Verifikasi checksum terlebih dahulu:
   ```bash
   sha256sum -c KIDEA-OS-*-rpi-arm64.img.xz.sha256
   ```
3. Tulis image menggunakan **balenaEtcher** (mendukung `.img.xz` langsung) atau `xz -dc ... | sudo dd of=/dev/sdX bs=4M status=progress conv=fsync`.

---

## 2. Konfigurasi Awal Opsional (`kidea-firstboot.json`)

Setelah proses flash selesai, partisi boot FAT32 berlabel **`KIDEA-BOOT`** memuat contoh berkas `kidea-firstboot.example.json`. Untuk mengatur *hostname*, zona waktu, kunci SSH, atau Wi-Fi sebelum boot pertama:

1. Salin `kidea-firstboot.example.json` menjadi **`kidea-firstboot.json`** di akar partisi `KIDEA-BOOT`.
2. Ubah nilai sesuai jaringan Anda (hapus bagian `wifi` jika memakai kabel LAN).
3. Saat boot pertama, `kidea-firstboot.service` menjalankan `kidead --apply-firstboot`, memvalidasi seluruh isi secara ketat, menerapkan pengaturan, lalu **menimpa dengan nol dan menghapus `kidea-firstboot.json`** agar sandi Wi-Fi tidak tersisa di partisi boot.

---

## 3. Keputusan Alat Build & Lisensi

- **Alat build image KideaOS:** `build-rpi-image.sh` (lisensi **Apache-2.0**) memodifikasi image dasar resmi Debian 13 Trixie `raspios_lite_arm64` yang checksum SHA-256-nya dipatok di `base-image.env`, menggunakan perkakas standar Linux (`parted`, `losetup`, `e2fsprogs`, `dosfstools`, `xz`, `useradd --root`) tanpa perlu *framework* pihak ketiga berlisensi GPL dan dapat dijalankan di runner `ubuntu-latest` x86_64 tanpa QEMU chroot.
- **Raspberry Pi Imager (`raspberrypi/rpi-imager`):** diverifikasi berlisensi **Apache-2.0** dan mendukung repositori kustom JSON V4 (`os-list-schema.json`) dengan verifikasi `image_download_sha256` & `extract_sha256`.

---

## 4. Menjalankan Build Lokal (Linux)

```bash
# Dry-run validasi tanpa root:
bash images/arm64/rpi/build-rpi-image.sh --dry-run --archive dist-linux/kidea-os-linux-arm64.tar.gz

# Build penuh (memerlukan sudo di Linux):
sudo bash images/arm64/rpi/build-rpi-image.sh --archive dist-linux/kidea-os-linux-arm64.tar.gz
```
