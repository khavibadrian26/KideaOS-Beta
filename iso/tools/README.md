# Alat Build & Uji ISO Eksternal (`iso/tools/`)

Direktori ini menyimpan biner pihak ketiga dan media instalasi Debian untuk membangun serta menguji ISO **KIDEA OS** (`iso/make-installer.py`, `iso/test-boot.sh`, `iso/test-storage-linux.mjs`).

> **Catatan Git & Lisensi:** Seluruh biner dan image di dalam `iso/tools/` **dikecualikan oleh `.gitignore`** dan tidak disimpan di repositori Git karena ukurannya besar serta memiliki kewajiban distribusi lisensi pihak ketiga (GPL-2.0, GPL-3.0-or-later, LGPL). Jangan menghapus atau men-commit biner lokal dari direktori ini.

---

## Ringkasan Versi Terpasang / Direkomendasikan

| Alat / Artefak | Versi Terverifikasi | Lokasi Lokal | Lisensi |
|---|---|---|---|
| **QEMU (`qemu-system-x86_64`)** + OVMF | `11.1.93` | `iso/tools/qemu/` | GPL-2.0 / LGPL (`iso/tools/qemu/COPYING`) |
| **GNU xorriso** | `1.5.8.2-1` (MSYS2) | `iso/tools/usr/bin/xorriso.exe` | GPL-3.0-or-later |
| **7-Zip** | `26.06` | `iso/tools/7zip/` | GNU LGPL + pembatasan unRAR |
| **Debian netinst amd64 ISO** | `13.8.0` | `iso/debian-13.8.0-amd64-netinst.iso` | DFSG / GPL / lainnya |
| **Kernel & Initrd Installer** | Dari ISO Debian `13.8.0` | `iso/tools/install.amd/{vmlinuz,initrd.gz}` | DFSG / GPL |

---

## Cara Mengunduh & Menyiapkan

### A. Linux (Debian / Ubuntu / WSL2)
Pasang paket langsung dari repositori resmi distribusi tanpa perlu menyalin biner ke `iso/tools/`:

```bash
sudo apt-get update
sudo apt-get install -y xorriso qemu-system-x86 ovmf p7zip-full curl python3
```

Skrip `iso/make-installer.py` otomatis memakai `xorriso` dari `PATH` (atau override melalui variabel lingkungan `XORRISO=/path/ke/xorriso`), dan `iso/test-storage-linux.mjs` otomatis memakai `qemu-system-x86_64` dari `PATH` (atau override `QEMU`).

### B. Windows (Pengembangan Lokal)
Jika tidak memakai `PATH` sistem, letakkan alat di dalam `iso/tools/` sesuai struktur berikut:

1. **QEMU (`11.1.93` atau terbaru):**
   - Unduh installer/arsip resmi Windows dari https://qemu.weilnetz.de/w64/ (atau rilis QEMU resmi di https://www.qemu.org/download/#windows).
   - Ekstrak atau salin isi direktori QEMU (termasuk `qemu-system-x86_64.exe` dan folder `share/` berisi firmware EDK2/OVMF) ke `iso/tools/qemu/`.
   - Verifikasi:
     ```powershell
     .\iso\tools\qemu\qemu-system-x86_64.exe --version
     ```

2. **GNU xorriso (`1.5.8.2-1` / MSYS2):**
   - Pasang MSYS2 (https://www.msys2.org/), lalu jalankan di MSYS2 shell:
     ```bash
     pacman -S --needed msys/xorriso
     ```
   - `iso/make-installer.py` juga mencari `C:\Program Files\Git\usr\bin` dan fallback ke `iso/tools/usr/bin/xorriso.exe` (salin `xorriso.exe` beserta DLL dependensi MSYS2 dari `usr/bin/` bila menggunakan fallback lokal).
   - Verifikasi:
     ```powershell
     .\iso\tools\usr\bin\xorriso.exe -version
     ```

3. **7-Zip (`26.06`):**
   - Unduh paket resmi dari https://www.7-zip.org/download.html dan ekstrak/salin (`7z.exe`, `7z.dll`) ke `iso/tools/7zip/` (digunakan untuk ekstraksi arsip/ISO bila perlu).

4. **Debian `13.8.0` amd64 netinst ISO + `install.amd`:**
   - Unduh ISO dasar ke `iso/debian-13.8.0-amd64-netinst.iso`:
     - URL: `https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.8.0-amd64-netinst.iso` (atau arsip `debian-cd/13.8.0/amd64/iso-cd/` bila versi `current` telah berganti).
   - **Verifikasi SHA-256 wajib cocok** (sama dengan konstanta `expected` di `iso/make-installer.py`):
     ```text
     3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e  debian-13.8.0-amd64-netinst.iso
     ```
   - Ekstrak `vmlinuz` dan `initrd.gz` dari ISO ke `iso/tools/install.amd/` (bisa memakai `xorriso -osirrox on -indev iso/debian-13.8.0-amd64-netinst.iso -extract /install.amd iso/tools/install.amd` atau 7-Zip) untuk menjalankan uji QEMU `node iso/test-storage-linux.mjs --bundle`.
