# Panduan Instalasi Linux KIDEA OS (`amd64` & `arm64`)

Panduan ini menjelaskan cara memasang **KIDEA OS** di server atau SBC Linux yang sudah terpasang sistem operasi berbasis Debian/Ubuntu dengan satu skrip otomatis: [`scripts/install-kidea.sh`](../scripts/install-kidea.sh).

---

## 1. Perangkat & OS yang Didukung

| Arsitektur | Contoh Perangkat | OS yang Didukung (64-bit, wajib `systemd`) |
|---|---|---|
| **`amd64` (`x86_64`)** | Mini PC Intel/AMD, PC server, server kantor, VPS cloud | Debian 12+, Ubuntu 22.04+, Linux Mint / Pop!_OS |
| **`arm64` (`aarch64`)** | Raspberry Pi 4 / Pi 5 (64-bit), Orange Pi, NanoPi, VM/Server ARM | Raspberry Pi OS Lite/Desktop 64-bit, Armbian 64-bit, Debian/Ubuntu Server `arm64` |

> **Catatan:** Sistem Linux 32-bit (`armhf`, `i386`) belum didukung. Pastikan perangkat menjalankan userland Linux 64-bit (`uname -m` = `x86_64` atau `aarch64` serta `dpkg --print-architecture` = `amd64` atau `arm64`).

---

## 2. Instalasi dari GitHub Releases

Semua artefak rilis — skrip `install-kidea.sh`, tarball `kidea-os-linux-amd64.tar.gz`, tarball `kidea-os-linux-arm64.tar.gz`, ISO `amd64`/`arm64`, image Raspberry Pi 4/5 & RK3588, image VM Hyper-V/macOS, `images.json`, `rpi-imager-os-list.json`, `manifest.json`, dan checksum `.sha256` — tersedia di satu halaman: [GitHub Releases KideaOS-Beta](https://github.com/khavibadrian26/KideaOS-Beta/releases).

Untuk mengunci ke tag rilis tertentu (termasuk kandidat pra-rilis seperti `v0.5.0-beta.1`), unduh skrip dari tag tersebut lalu jalankan dengan `--version`:

```bash
curl -fsSL https://github.com/khavibadrian26/KideaOS-Beta/releases/download/<tag>/install-kidea.sh -o install-kidea.sh &&
  sudo bash ./install-kidea.sh --version <tag>
```

Untuk pemasangan baru dari ISO `amd64` (UEFI/BIOS), unduh `KIDEA-OS-<versi>-<sha12>-amd64.iso` beserta berkas `.sha256`-nya, lalu verifikasi sebelum menulis ke USB:

```bash
sha256sum -c KIDEA-OS-<versi>-<sha12>-amd64.iso.sha256
```

Setelah pemasangan selesai, cocokkan identitas build (`Version`, `BuildCommit`, dan `BuildTime`) di menu **Settings** dashboard dan `/etc/kidea-release` dengan isi `manifest.json` pada halaman rilis. Jika skrip atau arsip mengembalikan HTTP 404 (misalnya rilis publik belum diterbitkan), gunakan [paket lokal](#3-instalasi-dari-paket-lokal).

Secara default, installer akan:
1. Mendeteksi arsitektur CPU (`amd64` atau `arm64`) dan memverifikasi kompatibilitas ELF binary.
2. Mengunduh arsip rilis `kidea-os-linux-<arch>.tar.gz` beserta `.sha256` dari GitHub Releases resmi dan memvalidasi integritasnya sebelum memasang.
3. Membuat user sistem tak berhak istimewa `kidea-svc`, memasang `kidead`, `kidea-helper`, Web UI ke `/opt/kidea/web`, dan unit `systemd`.
4. Memasang **Docker Engine + Docker Compose v2** serta mengaktifkan akses App Store secara terisolasi melalui `kidea-helper` dan drop-in `/etc/systemd/system/kidead.service.d/20-docker-appstore.conf` (`ReadWritePaths` & `KIDEA_APPDATA_DIR`; `kidea-svc` berjalan **tanpa** grup `docker`).
5. Memasang dan menyalakan **Samba (`smbd`)** agar fitur *Berbagi Folder* langsung siap digunakan.
6. Melakukan pemeriksaan kesehatan HTTP/HTTPS setelah menyalakan layanan (dan **rollback otomatis** bila upgrade gagal menyala).

---

## 3. Instalasi dari Paket Lokal

Siapkan skrip `scripts/install-kidea.sh`, arsip yang sesuai, dan file checksum `.sha256`. Paket KIDEA dibaca dari disk. Pemasangan Docker dan Samba tetap dapat memerlukan akses APT jika dependensinya belum tersedia.

```bash
sha256sum -c kidea-os-linux-amd64.tar.gz.sha256 &&
  sudo bash scripts/install-kidea.sh --tarball ./kidea-os-linux-amd64.tar.gz
```

Pada target ARM64, gunakan nama arsip dan checksum yang memuat `arm64`.

Atau langsung dari folder hasil build `dist-linux/`:

```bash
sudo bash scripts/install-kidea.sh --from-dir ./dist-linux
```

Anda juga dapat menyimulasikan seluruh alur installer tanpa mengubah sistem menggunakan `--dry-run`:

```bash
bash scripts/install-kidea.sh --dry-run --arch arm64 --tarball ./dist-linux/kidea-os-linux-arm64.tar.gz
```

---

## 4. Referensi Opsi Installer

| Flag | Default | Keterangan |
|---|---|---|
| `--version <vX.Y.Z\|latest>` | `latest` | Memilih tag GitHub Release yang diunduh (`latest` atau tag tertentu seperti `v0.5.0-beta.1`). |
| `--repo <owner/repo>` | `khavibadrian26/KideaOS-Beta` | Repositori GitHub sumber rilis. |
| `--release-url <url>` | *(kosong)* | Mirror/URL dasar kustom yang menyediakan `kidea-os-linux-<arch>.tar.gz` dan `.sha256`. |
| `--tarball <path>` | *(kosong)* | Pasang dari berkas arsip `.tar.gz` lokal (mode offline). |
| `--from-dir <dir>` | *(kosong)* | Pasang langsung dari direktori hasil build (mis. `dist-linux`). |
| `--sha256 <hex>` | *(otomatis `.sha256`)* | Nilai hash SHA-256 yang diharapkan untuk arsip. |
| `--skip-checksum` | *(aktif)* | Lewati pengecekan SHA-256 (tidak disarankan kecuali pengujian internal). |
| `--port <1-65535>` | `8088` | Port layanan web/API KIDEA Control (ditulis ke drop-in `10-config.conf`). |
| `--http` | `HTTPS` aktif | Jalankan tanpa `--https` (hanya cocok di jaringan privat terisolasi atau di balik reverse proxy). |
| `--appdata-dir <path>` | `/DATA/AppData` | Lokasi penyimpanan data persisten aplikasi Docker. |
| `--no-docker` | Docker terpasang | Melewati pemasangan Docker Engine dan menonaktifkan akses App Store. |
| `--strict` | Non-aktif | Mode *least-privilege* ketat: tetap menjaga `kidea-svc` tanpa grup `docker`, menghapus `20-docker-appstore.conf`, dan menonaktifkan RPC Docker/App Store di `kidea-helper` (`--disable-docker` lewat `/etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf`). |
| `--no-samba` | Samba terpasang | Melewati pemasangan dan pengaktifan layanan Samba (`smbd`). |
| `--dry-run` | Non-aktif | Simulasi rencana instalasi atau uninstall tanpa menyentuh sistem (aman dijalankan tanpa `sudo`). |
| `--arch <amd64\|arm64>` | Deteksi host | Memaksa simulasi target arsitektur; hanya boleh dipakai bersama `--dry-run`. |
| `--uninstall` | Non-aktif | Menghentikan & menghapus layanan/biner KIDEA. Data `/var/lib/kidea` dan AppData **tetap aman dipertahankan**. |
| `--purge-data --yes` | Non-aktif | Menghapus data `/var/lib/kidea` dan `$KIDEA_APPDATA_DIR` secara permanen saat `--uninstall`. |

---

## 5. Catatan Keamanan & Model Hak Akses

- Unit dasar [`iso/kidead.service`](../iso/kidead.service) tetap menjalankan daemon web sebagai user sistem terbatas `kidea-svc` (`ProtectSystem=strict`, `NoNewPrivileges=true`).
- Operasi root seperti reboot, shutdown, dan pengelolaan konfigurasi/user Samba (`smb.conf`, `smbpasswd`) tetap dipisahkan ke [`iso/kidea-helper.service`](../iso/kidea-helper.service) melalui Unix socket `/run/kidea/helper.sock` dengan verifikasi kernel `SO_PEERCRED` dan allowlist tetap.
- Pada instalasi standar, `kidea-svc` **tidak pernah** dimasukkan ke grup `docker`. Drop-in `/etc/systemd/system/kidead.service.d/20-docker-appstore.conf` hanya mengatur `ReadWritePaths` dan `Environment=KIDEA_APPDATA_DIR`, sedangkan seluruh operasi Docker Compose divalidasi kebijakannya (`ValidateComposePolicy`) dan dijalankan secara terisolasi oleh `kidea-helper`. Pengguna yang ingin menonaktifkan RPC Docker/App Store sepenuhnya di `kidea-helper` dapat menjalankan installer dengan `--strict` (memasang `/etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf` dengan `--disable-docker`) atau `--no-docker`.
- Jangan mengekspos port dashboard (`8088`) langsung ke internet publik tanpa VPN (WireGuard/Tailscale) atau reverse proxy TLS yang terautentikasi.

---

## 6. Membangun & Menerbitkan Rilis Multi-Arsitektur

Untuk membangun paket `linux/amd64` dan `linux/arm64` sekaligus secara lokal dari repositori:

- **Windows (PowerShell):**
  ```powershell
  .\scripts\dev-check.ps1
  .\scripts\build-all.ps1
  ```
- **Linux / macOS / WSL2 (Bash):**
  ```bash
  bash scripts/dev-check.sh
  bash scripts/build-all.sh
  ```

Hasil build akan tersedia di `dist-linux/`:
- `kidea-os-linux-amd64.tar.gz` + `.sha256`
- `kidea-os-linux-arm64.tar.gz` + `.sha256`
- `linux-amd64/{kidead,kidea-helper}` & `linux-arm64/{kidead,kidea-helper}`
- `SHA256SUMS` & `manifest.json`

Untuk mempublikasikan rilis otomatis ke GitHub Releases melalui workflow [`.github/workflows/release.yml`](../.github/workflows/release.yml), pastikan isi berkas `VERSION` cocok dengan tag lalu dorong tag `v<VERSION>`:

```bash
git tag v0.5.0-beta.1
git push origin v0.5.0-beta.1
```
