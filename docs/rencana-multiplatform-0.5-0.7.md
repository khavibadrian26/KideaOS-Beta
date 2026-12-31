# Rencana Teknis & Backlog Multi-Platform KideaOS (0.5–0.7)

- **Tanggal dokumen:** 21 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Commit dasar:** `2a5972c3affd` (beserta perubahan lokal saat perencanaan)
- **Referensi utama:** [Rencana 0.4 Beta Internal](rencana-0.4-beta-internal.md) · [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Arsitektur](../ARCHITECTURE.md) · [Roadmap R&D](../ROADMAP-RND.md)
- **Prasyarat mulai:** Pengembangan perangkat lunak untuk tiket `MP-*` dapat dilanjutkan langsung sesuai urutan backlog setelah implementasi & verifikasi otomatis prasyarat 0.4 beres. *Catatan (Keputusan User 2026-12-25):* seluruh pengujian fisik digabung ke **Fase Uji Fisik Terpadu** di akhir pengembangan setelah seluruh sistem selesai dibangun.

---

## Panduan Lanjut untuk AI Agent Berikutnya (Handoff)

Protokol sama dengan dokumen 0.4:

1. **Baca status terkini:** Periksa tabel **Backlog Multi-Platform (`MP-01` s.d. `MP-13`)** dan bagian **Log Progres & Catatan Handoff** di bawah, lalu jalankan `git status` dan `git diff --stat`.
2. **Kerjakan berurutan:** Pastikan prasyarat P0 0.4 sudah beres, ambil tiket `[ ]` teratas (atau lanjutkan `[/]`), ubah ke `[/]` saat mulai.
3. **Tutup tiket dengan bukti:** Ubah ke `[x]` hanya setelah DoD dan verifikasi terkait lulus, lalu tambahkan entri di bagian **Log Progres**.
4. **Perintah verifikasi rutin:**
   - **Backend Go** (dari `kidead/`):
     ```bash
     go test -count=1 ./...
     go vet ./...
     ```
   - **Frontend** (dari `web/`):
     ```bash
     npx tsc --noEmit
     npm run build
     ```
   - **Suite penuh** (WSL/Linux):
     ```bash
     bash scripts/dev-check.sh
     ```
   - **Image/VM:** tambahkan uji boot QEMU (`iso/test-boot.sh`) dan uji pada perangkat fisik yang sesuai tier.
5. **Batasan penting:** **Jangan mengarang spesifikasi atau alur instalasi KideaNAS.** Detail alur fleksibel KideaNAS harus diminta langsung dari tim perusahaan dan dicatat di bagian **Pertanyaan Terbuka**.
6. **Kebijakan Uji Fisik di Akhir (Keputusan User 2026-12-25):** Kerjakan seluruh implementasi perangkat lunak, *pipeline* build, uji unit/integrasi, dan simulasi QEMU/VM pada `MP-01` s.d. `MP-13` sampai tuntas tanpa berhenti menunggu pengujian perangkat fisik di tengah jalan. Seluruh pengujian perangkat keras nyata digabung ke **Fase Uji Fisik Terpadu** di akhir pengembangan; setiap kendala yang ditemukan saat uji fisik direvisi sekaligus. Tiket yang sudah selesai secara perangkat lunak namun menunggu uji fisik tetap berstatus `[/]` secara jujur hingga pengujian fisik lulus.

---

## 1. Prinsip Arsitektur (Keputusan + Alasan)

- **Inti KideaOS tetap Linux (basis Debian 13).**
  Fungsi inti NAS (Samba, inspeksi disk/SMART/mdadm, Docker Engine, systemd, dan `kidea-helper`) hanya tersedia untuk Linux. Di checkout ini seluruh helper berupa `*_linux.go` (`kidead/internal/helper/*_linux.go`, `kidead/cmd/kidea-helper/run_linux.go`), sedangkan berkas Windows hanya menyediakan telemetri dan volume untuk kebutuhan dev (`kidead/internal/system/telemetry_windows.go`, `kidead/internal/storage/volume_windows.go`). ZimaOS, umbrelOS, dan FygoOS juga berbasis Linux dan berjalan di PC melalui VM. **Jangan membangun helper NAS native Windows/macOS.**
- **Arsitektur yang didukung:**
  - `linux/amd64` (baseline `x86-64-v2` agar mini PC lama tetap didukung).
  - `linux/arm64` (ARMv8+: Raspberry Pi 4/5, RK3588, server Ampere, VM Apple Silicon).
  - `riscv64` = eksperimental, dievaluasi setelah 1.0 karena ketersediaan image Docker masih terbatas.
  - **32-bit (`armv7`/`i386`) tidak didukung.**
  - [`scripts/build-all.sh`](../scripts/build-all.sh) sudah membangun target `amd64` dan `arm64`.
- **Tiga cara pemasangan:**
  1. **Bare-metal** melalui **Kidea Imager** (ISO x86_64 / image ARM64 per papan).
  2. **PC Windows/macOS** melalui **Kidea Desktop** (VM appliance yang menjalankan KideaOS Linux).
  3. **Linux yang sudah ada** melalui [`scripts/install-kidea.sh`](../scripts/install-kidea.sh) (sudah tersedia).
- **Capability flags per host:**
  Daemon melaporkan mode host (`bare-metal`, `vm-desktop`, `linux-package`) beserta fitur yang benar-benar tersedia di host tersebut (SMART, RAID, USB passthrough, SMB di port 445). UI menyembunyikan fitur yang tidak tersedia, selaras dengan temuan audit P2 (*"tampilkan fungsi yang dapat digunakan di host itu"*). Lokasi implementasi: `kidead/internal/system/` (types + collector) dan komponen `web/`.

---

## 2. Workstream MP-A · Image Instalasi Universal (Bahan untuk Imager)

1. **ISO `x86_64` hybrid UEFI+BIOS** yang dapat ditulis langsung ke USB (`dd`/Etcher/Imager). Perluas [`iso/make-installer.py`](../iso/make-installer.py) dan [`iso/build-iso.sh`](../iso/build-iso.sh). Tampilkan pemilih disk yang jelas (model, ukuran, dan peringatan penghapusan data).
2. **ISO installer `arm64` UEFI** untuk server/VM ARM64 generik, berbasis Debian `arm64` netinst dengan pola yang sama seperti `amd64` (checksum dipatok di skrip).
3. **Image ARM64 per papan (siap boot tanpa installer):**
   - Rootfs diperluas otomatis pada boot pertama, lalu konsol menampilkan QR aktivasi.
   - Usulan direktori: `images/arm64/<papan>/`.
   - Alat build yang dievaluasi: `debos` atau Armbian build framework (catat lisensinya saat dipilih).
   - Catatan Raspberry Pi: tidak memakai UEFI dan membutuhkan firmware/partisi boot khusus; sarankan boot dari SSD USB alih-alih kartu SD.
4. **Konfigurasi awal via partisi FAT `KIDEA-BOOT`:**
   - Berkas `kidea-firstboot.json` (hostname, zona waktu, kunci SSH opsional, Wi-Fi opsional) dibaca oleh [`kidead/firstboot.go`](../kidead/firstboot.go) yang sudah ada.
   - Wajib validasi ketat (tolak input tidak valid) dan hapus kredensial sensitif setelah diterapkan.
5. **Manifest image `images.json`:**
   - Berisi nama, papan, arsitektur, URL, ukuran, SHA-256, versi/commit, dan tier.
   - Dibuat oleh pipeline rilis (perluas [`scripts/package-release.py`](../scripts/package-release.py) atau buat `scripts/generate-image-manifest.py`) dan diunggah ke GitHub Release sebagai lanjutan tiket `0.4-07`.

---

## 3. Workstream MP-B · Kidea Imager (Windows x64/arm64, macOS universal, Linux AppImage/deb)

- **Fase 1 (jalur cepat):** terbitkan `os_list` berformat repositori kustom Raspberry Pi Imager sehingga Raspberry Pi Imager resmi dapat memasang KideaOS lewat opsi repo kustom. Verifikasi dukungan fitur ini dan lisensi `rpi-imager` sebelum mengklaimnya secara publik. Image juga harus kompatibel ditulis menggunakan balenaEtcher.
- **Fase 2 (aplikasi bermerek):** **Kidea Imager**, dibangun dengan Tauri (sejalan dengan [`ARCHITECTURE.md`](../ARCHITECTURE.md) *"Opsional Tauri Desktop"*) atau fork `rpi-imager` bila lisensinya sesuai — diputuskan pada tiket spike `MP-06`.
- **Alur utama:** pilih perangkat → unduh dari `images.json` → verifikasi SHA-256 → tulis raw ke USB/SD melalui helper ber-elevasi → baca ulang untuk verifikasi → isi `kidea-firstboot.json` opsional.
- **Keamanan wajib:** hanya tampilkan disk removable/eksternal secara default, konfirmasi ganda sebelum menulis, dan **jangan pernah menawarkan disk sistem host**.
- **Distribusi & penandatanganan kode:** Authenticode (Windows) dan Developer ID + notarisasi (macOS). Tanpa tanda tangan kode, SmartScreen/Gatekeeper akan memblokir pengguna; anggaran sertifikat dicatat di **Pertanyaan Terbuka**.

---

## 4. Workstream MP-C · Kidea Desktop (VM Appliance di Windows/macOS)

Aplikasi host berbasis Tauri (berbagi komponen UI dengan `web/`) yang mengunduh image VM KideaOS dari `images.json`, membuat dan menyalakan VM, menampilkan URL/QR dashboard, menangani start/stop/update, serta mencadangkan disk VM.

- **Windows:**
  - Jalur utama: **Hyper-V** (Windows 10 22H2 / Windows 11 Pro, Enterprise, Education) dengan *External Virtual Switch* agar VM memperoleh IP LAN sendiri, dikelola lewat modul PowerShell Hyper-V. Image: VHDX `amd64`/`arm64`.
  - **Windows Home** (tanpa Hyper-V): sediakan **"mode ringan" WSL2** (`wsl --import` rootfs KideaOS dengan systemd dan jaringan *mirrored*) tanpa SMB di port 445, cukup akses web/WebDAV. Tampilkan batasan ini secara jelas di UI.
- **macOS 13+:**
  - Gunakan **Apple Virtualization.framework** (`arm64` di Apple Silicon, `amd64` di Intel).
  - Evaluasi penggunaan **Lima** (Apache-2.0) + `socket_vmnet` untuk jaringan bridged, alih-alih menulis glue hypervisor sendiri.

**Pitfall wajib diperhatikan:**
1. **Konflik port 445:** di Windows port 445 dipakai SMB Windows; di macOS dipakai bila File Sharing aktif. SMB KideaOS hanya dapat diakses melalui IP VM *bridged*.
2. **Entitlement jaringan macOS:** jaringan *bridged* di Virtualization.framework membutuhkan entitlement `com.apple.vm.networking` yang memerlukan persetujuan Apple. Alternatifnya NAT + port forward, atau `socket_vmnet` yang membutuhkan helper root.
3. **Passthrough disk fisik terbatas:** di Hyper-V memerlukan disk *offline* via `Add-VMHardDiskDrive -DiskNumber`; di macOS VZ praktis tidak tersedia. Karena itu data disimpan di disk virtual pada volume host, dan SMART/RAID tidak tersedia di mode VM (wajib disaring lewat capability flags).
4. **Posisi produk mode VM:** diposisikan sebagai *"server pribadi di PC"*, bukan pengganti NAS 24/7. Saat PC tidur atau mati, layanan ikut berhenti — UI harus menjelaskannya dengan jujur.

---

## 5. Workstream MP-D · Program Kompatibilitas Perangkat

- **Tier dukungan:**
  - **Tier 0 — KideaNAS:** perangkat referensi perusahaan (alur instalasi fleksibel diperoleh dari tim internal).
  - **Tier 1 — Diuji tiap rilis:** 1 mini PC x86 UEFI, 1 server/PC BIOS lama, Raspberry Pi 5, Raspberry Pi 4 8GB, 1 papan RK3588, VM Hyper-V, dan VM macOS Apple Silicon.
  - **Tier 2 — Diuji komunitas.**
  - **Tier 3 — Upaya terbaik.**
- **Matriks per model (`docs/perangkat/README.md`):** catat hasil uji pasang, reboot, login dari HP, SMB, USB disk, backup+restore, serta idle RAM/watt. Selaras dengan syarat audit agar dukungan perangkat dipublikasikan per model.
- **Katalog aplikasi per arsitektur:** tandai aplikasi yang digest image-nya tersedia untuk `arm64` (rujuk `catalog/reports` dan `tests/catalog-verify.py`), serta sembunyikan aplikasi yang tidak tersedia untuk arsitektur host.

---

## 6. Pembagian Versi (Usulan)

- **0.5 · Installer universal + Imager fase 1:** MP-A lengkap untuk `x86_64` hybrid + `arm64` Raspberry Pi 4/5, `images.json`, repo kustom Raspberry Pi Imager, dan capability flags. *(Item audit 0.5 — pembatasan hak Docker, peran anggota non-admin, dan pembaruan aplikasi teruji — tetap berjalan pada versi ini.)*
- **0.6 · Kidea Imager fase 2 + Kidea Desktop Windows (Hyper-V) & macOS (Apple Silicon):** termasuk penandatanganan kode.
- **0.7 · Ekspansi perangkat:** RK3588, ISO `arm64` UEFI generik, WSL2 mode ringan, Kidea Desktop di Mac Intel, dan matriks Tier 1 lengkap.
- Kriteria **1.0** dari [audit-kompetitif-2026-12-21.md](audit-kompetitif-2026-12-21.md) tidak berubah.

---

## 7. Backlog Multi-Platform (`MP-01` s.d. `MP-13`)

> **Konvensi status:** `[ ]` Belum mulai · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi

| Status | ID | Versi | Tugas | File/Direktori Utama | Kriteria Selesai (DoD) |
|---|---|---|---|---|---|
| [x] | **MP-01** | 0.5 | Capability flags mode host (`bare-metal`, `vm-desktop`, `linux-package`) + UI menyembunyikan fitur tidak tersedia | `kidead/internal/system/`, `web/src/` | Unit test deteksi mode lulus; UI pada mode VM tidak menampilkan SMART/RAID. |
| [/] | **MP-02** | 0.5 | ISO `x86_64` hybrid UEFI+BIOS siap flash USB + pemilih disk yang jelas | `iso/` | Boot UEFI & BIOS lulus di QEMU (`iso/test-boot.sh`) dan 1 mini PC fisik dari USB hasil `dd`/Etcher. |
| [/] | **MP-03** | 0.5 | Image Raspberry Pi 4/5 siap boot + perluasan rootfs otomatis + QR konsol | `images/arm64/rpi/` | Boot fisik Pi 4 & Pi 5 dari SSD USB, login dari HP, reboot, dan berkas tetap ada. |
| [x] | **MP-04** | 0.5 | Konfigurasi awal `kidea-firstboot.json` pada partisi `KIDEA-BOOT` | `kidead/firstboot.go`, `kidead/firstboot_test.go` | Tes membuktikan input tidak valid ditolak dan kredensial dihapus setelah dipakai. |
| [/] | **MP-05** | 0.5 | `images.json` di pipeline rilis + repo kustom Raspberry Pi Imager | `scripts/`, `.github/workflows/release.yml` | Raspberry Pi Imager resmi menampilkan & menulis KideaOS dari URL repo; SHA-256 cocok. |
| [x] | **MP-06** | 0.6 | Spike: Tauri vs fork `rpi-imager` (lisensi, helper elevasi, ukuran) → [ADR tertulis](adr-mp06-kidea-imager.md) | `docs/` | Dokumen keputusan arsitektur disetujui dan tersimpan. |
| [/] | **MP-07** | 0.6 | Kidea Imager fase 2 (Win/macOS/Linux) + penandatanganan kode | `imager/` | Tulis & verifikasi lulus di ketiga OS; disk sistem host tidak pernah ditawarkan. |
| [/] | **MP-08** | 0.6 | Image VM (VHDX `amd64`/`arm64`, image VZ `arm64`) di pipeline rilis | `images/vm/` | Boot berhasil di Hyper-V dan Apple Virtualization.framework; dashboard terbuka. |
| [/] | **MP-09** | 0.6 | Kidea Desktop Windows (Hyper-V + External Virtual Switch) | `desktop/` | Windows 11 Pro bersih → VM jalan → SMB dari klien lain via IP VM → stop/start/update tanpa kehilangan data. |
| [/] | **MP-10** | 0.6 | Kidea Desktop macOS Apple Silicon (VZ/Lima) | `desktop/` | macOS 14+ M-series, dashboard terbuka dari HP di LAN, data bertahan setelah restart Mac. |
| [/] | **MP-11** | 0.7 | Image RK3588 + ISO `arm64` UEFI generik | `images/arm64/`, `iso/` | Lulus boot & alur dasar pada 1 papan RK3588 fisik dan 1 VM `arm64` UEFI. |
| [/] | **MP-12** | 0.7 | Mode ringan WSL2 (Windows Home) + Kidea Desktop Mac Intel | `desktop/`, `images/vm/` | Berjalan tanpa SMB port 445; seluruh batasan tampil jelas di UI. |
| [/] | **MP-13** | 0.5–0.7 | [Matriks kompatibilitas perangkat](perangkat/README.md) dan filter katalog per arsitektur *(berkelanjutan)* | `docs/perangkat/`, `kidead/internal/apps/` | Setiap perangkat Tier 1 memiliki baris hasil uji terbaru dan katalog menyembunyikan aplikasi yang tidak tersedia di arsitektur host. |

---

## 8. Di Luar Cakupan / Ditunda

Item berikut ditunda dan menjadi kandidat setelah 0.7 berdasarkan permintaan pilot:
- NAS bermerek (Synology, QNAP, TrueNAS, Unraid) melalui kontainer atau app VM (tidak dapat di-flash bare-metal).
- Image VM Proxmox/ESXi (`qcow2`, `OVA`).
- Instalasi jaringan PXE.
- Dukungan `riscv64`.
- Arsitektur 32-bit (`armv7`, `i386`).

---

## 9. Pertanyaan Terbuka

- Detail alur instalasi fleksibel **KideaNAS** (perlu dari tim perusahaan agar dapat diadopsi ke Kidea Imager dan Kidea Desktop).
- Anggaran sertifikat penandatanganan kode: Authenticode (Windows) dan Apple Developer ID (macOS).
- Keputusan apakah mengajukan entitlement `com.apple.vm.networking` ke Apple atau menggunakan `socket_vmnet`/NAT.
- Daftar papan ARM yang paling diprioritaskan untuk pasar Indonesia.

---

## 10. Gerbang Lulus per Versi

### 0.5 · Installer Universal + Imager Fase 1
- [ ] Seluruh P0 0.4 (`0.4-01` s.d. `0.4-07`) telah lulus.
- [ ] `MP-01` s.d. `MP-05` lulus DoD (termasuk boot fisik mini PC USB, Pi 4, dan Pi 5 dari SSD USB).
- [ ] Repo kustom Raspberry Pi Imager dapat menampilkan, mengunduh, dan memverifikasi SHA-256 KideaOS.

### 0.6 · Kidea Imager Fase 2 + Kidea Desktop (Windows Hyper-V & macOS Apple Silicon)
- [ ] `MP-06` s.d. `MP-10` lulus DoD pada perangkat dan OS bersih.
- [ ] Build rilis Win/macOS telah ditandatangani (atau keterbatasan peringatan OS terdokumentasi bila belum).
- [ ] Uji keamanan memastikan Kidea Imager tidak pernah menawarkan disk sistem host.

### 0.7 · Ekspansi Perangkat
- [ ] `MP-11` dan `MP-12` lulus DoD pada perangkat RK3588, VM ARM64 UEFI, Windows Home WSL2, dan Mac Intel.
- [ ] `MP-13`: seluruh perangkat Tier 1 memiliki hasil uji terbaru di `docs/perangkat/README.md`.

---

## 11. Log Progres & Catatan Handoff

### Template Entri
```markdown
- **Tanggal / Agent:** YYYY-MM-DD
- **Tiket:** MP-XX (status: `[x]` atau `[/]`)
- **Ringkasan perubahan:** daftar berkas dan inti perubahan yang dibuat
- **Hasil tes & verifikasi:** perintah/uji fisik yang dijalankan dan hasilnya
- **Catatan / Langkah berikutnya:** posisi terakhir, hal yang belum diuji, dan tiket selanjutnya
```

### Riwayat Progres
- **2026-12-31 · Penguatan `MP-07`, `MP-09`, `MP-10`, `MP-12` (Integrasi Host Nyata & Pipeline Bundling Installer Tauri v2 3 OS — status tiket tetap `[/]` menunggu Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:**
    - Tambah generator ikon RGBA/ICO/ICNS pure-Python (`scripts/generate-tauri-icons.py`) dan stager sidecar `externalBin` (`scripts/stage-tauri-sidecar.py`), lengkapi `icons/` + `capabilities/default.json` + versi numerik `0.5.0` (kompatibel WiX `.msi`) pada `imager/src-tauri/` dan `desktop/src-tauri/`.
    - **Kidea Imager (`imager/`):** Tambah `imager/core/src/host.rs` (enumerasi perangkat blok Windows PowerShell / Linux `lsblk` / macOS `diskutil+plutil` yang selalu disaring 5 pagar `DevicePolicy`, pengambil `images.json` resmi + pengunduh SHA-256 pure-Rust, elevasi `kidea-imager-writer` UAC/`osascript`/`pkexec` via `--result-out`, dan *zero-overwrite scrubbing* `job.json`), perluas `imager/writer-helper` (`--probe-devices` & re-probe otoritatif di proses ber-elevasi), serta sambungkan seluruh tombol `imager/ui` ke command Tauri v2.
    - **Kidea Desktop (`desktop/`):** Tambah `desktop/core/src/host.rs` (deteksi live Hyper-V/WSL2/Lima & switch eksternal, dekoder UTF-16LE WSL, unduh & dekompresi `.vhdx.xz` terverifikasi SHA-256, aksi *start/stop/backup/open dashboard* + mode *dry-run*), perluas `desktop/cli` (`--probe`, `--status`, `--switches`, `--start/--stop/--backup`), dan sambungkan `desktop/ui` ke backend Tauri v2.
    - **Pipeline Installer 3 OS:** Perluas [`.github/workflows/imager.yml`](../.github/workflows/imager.yml) dan [`.github/workflows/desktop.yml`](../.github/workflows/desktop.yml) dengan job `bundle-installers` (`ubuntu-22.04` `.deb`/`.AppImage`, `macos-latest` `.dmg`, `windows-latest` `-setup.exe`/`.msi` + `.sha256` + lampiran otomatis ke GitHub Release pada tag `v*` / `workflow_dispatch`).
- **2026-12-31 · Publikasi Rilis Multi-Platform `v0.5.0-beta.1` (commit `98aa677970d4`, run `52410647905`):**
  - **Ringkasan publikasi:** Seluruh 25 aset kandidat rilis [v0.5.0-beta.1](https://github.com/khavibadrian26/KideaOS-Beta/releases/tag/v0.5.0-beta.1) telah terbit publik: paket Linux `amd64`/`arm64`, ISO `amd64`/`arm64`, image Raspberry Pi 4/5 (`rpi-arm64`), image RK3588 (`orangepi5`, `rock-5b`), image VM (`vm-hyperv-amd64`, `vm-hyperv-arm64`, `vm-vz-arm64`), `images.json` (10 entri, `commit=98aa677970d4`), `rpi-imager-os-list.json`, `install-kidea.sh`, `manifest.json`, dan `SHA256SUMS`.
  - **Hasil verifikasi:** Pipeline `Release Multi-Arch Linux`, `CI`, `Build & Test Kidea Imager` (Linux/macOS/Windows), dan `Build & Test Kidea Desktop` (Linux/macOS/Windows) seluruhnya lulus (`success`) pada commit `98aa677970d4`; unduhan anonim aset rilis terverifikasi.
  - **Langkah berikutnya:** Eksekusi **Fase Uji Fisik Terpadu** pada perangkat nyata mengikuti [docs/uji-fisik-terpadu.md](uji-fisik-terpadu.md); seluruh tiket yang membutuhkan validasi perangkat keras tetap berstatus `[/]` sampai teruji langsung.
- **2026-12-29 · `MP-09`, `MP-10`, `MP-12` (status `[/]` — seluruh inti perangkat lunak Kidea Desktop & CI selesai; uji OS nyata Windows Pro Hyper-V, Windows Home WSL2, macOS Apple Silicon & Mac Intel masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Bangun workspace `desktop/` berbasis **Tauri v2 (Rust + TypeScript/React)**:
    - `desktop/core` (`kidea-desktop-core`): `platform.rs` (pemilihan backend deterministik & kapabilitas jujur untuk Windows Hyper-V, Windows Home WSL2 mode ringan tanpa SMB 445, macOS Apple Silicon VZ/Lima, serta Mac Intel Lima/QEMU), `hyperv.rs` (generator skrip PowerShell Hyper-V Gen-2 External Virtual Switch & backup VHDX anti-injeksi), `wsl2.rs` (`wsl --import` + `systemd=true` + `networkingMode=mirrored` tanpa SMB 445), `lima.rs` (generator `kidea-desktop.yaml` `vmType: vz` / `qemu` + `socket_vmnet` opsional), dan `state.rs` (penyimpanan state atomik).
    - `desktop/cli` (`kidea-desktop-ctl`), `desktop/src-tauri/` (shell Tauri v2), `desktop/ui/` (React + TypeScript + Vite menampilkan peringatan jujur *"server pribadi di PC/Mac"* & batasan SMB port 445 per backend), `desktop/README.md`, serta workflow CI 3 OS [`.github/workflows/desktop.yml`](../.github/workflows/desktop.yml).
  - **Hasil verifikasi:** `cargo test --workspace` (`desktop/core` seluruh unit test lulus tanpa warning), `desktop/ui` `tsc --noEmit` & `vite build`, `add-spdx.py --check`, dan validasi YAML v3 atas `desktop.yml` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** Seluruh tiket perangkat lunak `MP-01` s.d. `MP-13` (0.5–0.7) telah dibangun & terverifikasi otomatis; tinggal menyiapkan protokol **`0.5-08`** (uji kegunaan 5 pengguna HP) lalu masuk **Fase Uji Fisik Terpadu**.
- **2026-12-29 · `MP-07` (status `[/]` — inti Rust `imager/core`, `imager/writer-helper`, shell Tauri v2, UI TypeScript/React & CI 3 OS selesai; uji tulis USB fisik di 3 OS & penandatanganan kode masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Pasang Rust `1.101.0` (`stable-x86_64-pc-windows-gnu`), bangun workspace `imager/`:
    - `imager/core` (`kidea-imager-core`): `manifest.rs` (validasi `images.json` HTTPS + SHA-256), `device_policy.rs` (**5 pagar pengaman keras** memblokir disk sistem/boot/swap/internal Windows `\\.\PhysicalDrive0`/`C:\`, macOS `/dev/disk0`/`/System/Volumes/Data`, Linux `/dev/nvme0n1`/`/` + anti-TOCTOU identitas), `firstboot.rs` (selaras penuh dengan `kidead/firstboot.go` & teruji langsung terhadap `images/arm64/rpi/kidea-firstboot.example.json`), serta `verify.rs` (tulis raw & dekompresi `.xz` pure-Rust `lzma-rs` + **verifikasi baca ulang SHA-256**).
    - `imager/writer-helper` (`kidea-imager-writer`): helper minimal ber-elevasi dengan validasi ulang identitas disk & mode `--dry-run`.
    - `imager/src-tauri/` (shell Tauri v2) & `imager/ui/` (React + TypeScript + Vite dengan konfirmasi ganda ketik `HAPUS`), `imager/README.md`, serta workflow CI 3 OS [`.github/workflows/imager.yml`](../.github/workflows/imager.yml) (`ubuntu-latest`, `macos-latest`, `windows-latest`).
  - **Hasil verifikasi:** `cargo test --workspace` (`8` tes `kidea-imager-core` + `2` tes `kidea-imager-writer`, seluruhnya lulus tanpa warning), `imager/ui` `tsc --noEmit` & `vite build`, `add-spdx.py --check`, dan validasi YAML v3 atas `imager.yml` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `MP-09` & `MP-10` (**Kidea Desktop** — `desktop/` untuk Windows Hyper-V & macOS Apple Silicon VZ/Lima) lalu `MP-12` (mode ringan WSL2 & Mac Intel).
- **2026-12-29 · `MP-11` (status `[/]` — ISO `arm64` UEFI generik & builder RK3588 selesai di kode/CI; boot papan RK3588 fisik & VM `arm64` UEFI penuh masuk Fase Uji Fisik Terpadu):**
  - **ISO `arm64` UEFI generik (`iso/{boot-grub-arm64.cfg,build-iso.sh,install.sh,install-target.sh,make-installer.py,test-menu.py,test-hybrid-iso.py}`):** Tambah dukungan `--arch arm64` berbasis Debian 13.8.0 `debian-13.8.0-arm64-netinst.iso` (SHA-256 terpatok `f4e05f67b5c7...`), menu GRUB `/install.a64/vmlinuz` dengan pemilihan disk manual, `install.sh` & `install-target.sh` lintas `amd64`/`arm64`, verifikasi UEFI GPT di `make-installer.py`, serta mode `--arch arm64` (`qemu-system-aarch64` + `edk2-aarch64-code.fd`) di `test-menu.py`.
  - **Builder RK3588 (`images/arm64/rk3588/{boards.env,build-rk3588-image.sh,README.md,test-rk3588-builder.py}`):** Profil **Orange Pi 5 (`orangepi5`)** dan **Radxa Rock 5B (`rock-5b`)** berbasis Armbian Debian 13 Trixie minimal kernel `6.18.65` (SHA-256 terpatok), deteksi partisi `ext4`/`vfat` dinamis, `useradd --root` tanpa QEMU chroot, perluasan rootfs otomatis, `kidea-firstboot.service`, konsol QR `tty1`, nonaktifkan wizard login awal Armbian, serta transparansi lisensi (KideaOS Apache-2.0, Armbian GPL-2.0).
  - **Manifest & Pipeline Rilis:** Perluas `scripts/generate-image-manifest.py` & `scripts/test-image-manifest.py` (10 entri `images.json`), `.github/workflows/release.yml` (`build_arm64_iso`, `build_rk3588_images`, cek `curl -fsIL` anonim), dan `scripts/dev-check.sh`.
  - **Hasil verifikasi:** `MP11_LF_OK`, `add-spdx.py --check`, `iso/test-hybrid-iso.py`, `sh -n`/`bash -n` di WSL2 pada `iso/{install.sh,install-target.sh,build-iso.sh}`, `images/arm64/rk3588/test-rk3588-builder.py` (Windows & WSL2 `--dry-run` `orangepi5` + `rock-5b` + uji negatif), `scripts/test-image-manifest.py` (10 entri), serta parse YAML v3 atas `release.yml` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** Pasang toolchain Rust untuk **`MP-07`** (Kidea Imager fase 2 — `imager/`).
- **2026-12-29 · `MP-08` (status `[/]` — builder VM, manifest & pipeline rilis selesai; boot fisik Hyper-V/macOS masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Tambah `images/vm/{base-images.env,kidea-vm-mode.conf,build-vm-image.sh,README.md,test-vm-builder.py}` untuk membangun image VM **Hyper-V VHDX dinamis (`amd64` & `arm64`)** dan **Apple Virtualization.framework/Lima raw UEFI (`arm64`)** berbasis Debian 13 Trixie `20261217-2695` (checksum SHA-512 dipatok), dengan drop-in `KIDEA_HOST_MODE=vm-desktop`, perluasan rootfs otomatis, `kidea-firstboot.service`, dan `useradd --root` tanpa QEMU chroot. Perluas `scripts/generate-image-manifest.py` + `scripts/test-image-manifest.py` (7 entri `images.json`), `.github/workflows/release.yml` (`build_vm_images` + tag `v*` otomatis + cek `curl -fsIL`), serta `scripts/dev-check.sh`.
  - **Hasil verifikasi:** `VM_LF_OK`, `add-spdx.py --check`, `images/vm/test-vm-builder.py` (uji konversi VHDX nyata via `qemu-img.exe` dengan tanda tangan `vhdxfile` di Windows + `bash -n` & `--dry-run` seluruh 3 target & uji negatif di WSL2), `scripts/test-image-manifest.py`, `images/arm64/rpi/test-rpi-builder.py`, `iso/test-hybrid-iso.py`, dan validasi YAML v3 atas `release.yml` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `MP-07` (Kidea Imager fase 2 — `imager/`, perlu toolchain Rust/`cargo` di host atau CI) / `MP-11` (image RK3588 + ISO `arm64` UEFI generik).
- **2026-12-29 · `MP-06` (status `[x]`):**
  - **Ringkasan perubahan:** Simpan dokumen keputusan arsitektur [docs/adr-mp06-kidea-imager.md](adr-mp06-kidea-imager.md) — memilih **Tauri v2 (backend Rust + UI TypeScript/React)** untuk **Kidea Imager (`MP-07`)** dibanding fork `rpi-imager` (C++/Qt 6), mencakup perbandingan lisensi (Apache-2.0/MIT vs Qt LGPLv3), ukuran installer (~5–12 MB vs ~25–50 MB), pemisahan `imager/core` + `imager/writer-helper` ber-elevasi, 5 pagar pengaman anti-hapus disk sistem host, verifikasi baca ulang SHA-256, kompatibilitas `kidea-firstboot.json`, dan rencana penandatanganan kode Windows/macOS (selaras dengan keputusan stack **Go + TypeScript/React + Rust/Tauri**). Fase 1 (`rpi-imager-os-list.json`, `MP-05`) tetap dipertahankan.
  - **Langkah berikutnya:** `MP-07` — bangun fondasi & implementasi **Kidea Imager** (`imager/`).
- **2026-12-29 · `MP-13` (status `[/]` — filter katalog per arsitektur & matriks perangkat siap; baris uji fisik masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Tambah [docs/perangkat/README.md](perangkat/README.md) (7 target Tier 1, panduan pengisian & pengukuran idle/USB/SMB/restore, serta dokumentasi perilaku filter arsitektur); perbarui `kidead/internal/apps/{types.go,store.go,catalog_manager.go,orchestrator.go,update.go,store_test.go,catalog_manager_test.go}` agar `/api/apps` dan `/api/appstore/status` menyembunyikan aplikasi katalog yang tidak cocok dengan arsitektur host (tetap menampilkan aplikasi yang sudah terpasang dengan `installed: true` & `archCompatible: false` serta menolak pemasangan baru lintas-arsitektur); perbarui `web/src/components/ApplicationsView.tsx`, `kidea-preview-server.mjs`, `preview-appstore.mjs`, dan `tests/preview-transfer.mjs`.
  - **Hasil verifikasi:** `add-spdx.py --check`, `pack-bundled-apps.py --check`, `generate-core-matrix.py --check`, `iso/test-hybrid-iso.py`, `images/arm64/rpi/test-rpi-builder.py`, `scripts/test-image-manifest.py`, `go test -timeout 60s -count=1 ./...` & `go vet ./...`, cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`3,59s`), dan `node tests/preview-transfer.mjs` (`PASS preview: filter katalog, instalasi lama dan penolakan pemasangan`) — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `MP-06` (ADR keputusan arsitektur Kidea Imager: Tauri vs fork `rpi-imager`).
- **2026-12-25 · `MP-03` (`[/]`) & `MP-05` (`[/]` — selesai perangkat lunak; uji fisik masuk Fase Uji Fisik Terpadu):**
  - **`MP-03` (`images/arm64/rpi/{base-image.env,build-rpi-image.sh,kidea-expand-rootfs.sh,kidea-expand-rootfs.service,kidea-firstboot.service,kidea-firstboot.example.json,README.md,test-rpi-builder.py}`, `kidead/firstboot_test.go`):** Builder image siap boot Raspberry Pi 4/5 ARM64 berbasis Debian 13 Trixie `raspios_lite_arm64` yang checksum SHA-256-nya dipatok (`2026-12-24-raspios-trixie-arm64-lite.img.xz`), pelabelan partisi FAT `KIDEA-BOOT`, perluasan rootfs otomatis idempoten (`growpart`/`parted` + `resize2fs`), unit `kidea-firstboot.service` (`--apply-firstboot` + `chown -R kidea-svc:kidea-svc`), konsol QR pada `tty1`, rekomendasi SSD USB, serta verifikasi lisensi `rpi-imager` (**Apache-2.0**). `TestRPiFirstbootExampleJSONValid` dan `test-rpi-builder.py` (termasuk `bash -n` & `--dry-run` positif/negatif di WSL2) lulus.
  - **`MP-05` (`scripts/generate-image-manifest.py`, `scripts/test-image-manifest.py`, `.github/workflows/release.yml`, `scripts/dev-check.sh`):** Generator & validator ketat `images.json` dan `rpi-imager-os-list.json` (format V4 `os-list-schema.json`: `extract_size`, `extract_sha256`, `image_download_size`, `image_download_sha256`, `devices: ["pi4-64bit", "pi5-64bit"]`, `init_format: "none"`), terintegrasi penuh ke workflow rilis GitHub Actions (build image RPi, unggah artefak + GitHub Release, dan cek `curl -fsIL` anonim). `test-image-manifest.py` (termasuk dekompresi `lzma` & uji negatif) lulus.
  - **Uji fisik ditunda ke Fase Uji Fisik Terpadu:** boot Pi 4/5 fisik dari SSD USB serta tes flash langsung lewat Raspberry Pi Imager dari URL rilis publik.
- **2026-12-25 · `MP-04` (`[x]`) & `MP-02` (`[/]`):**
  - **`MP-04` (`kidead/firstboot.go`, `kidead/firstboot_os_linux.go`, `kidead/firstboot_os_other.go`, `kidead/main.go`, `kidead/firstboot_test.go`):** Validasi ketat `kidea-firstboot.json` (batas 16 KiB, tolak symlink/field tak dikenal/data tambahan, RFC 1123 hostname selain `localhost`, `serverName` 1–64 rune, zona waktu IANA tanpa traversal, allowlist tipe kunci SSH tanpa opsi perintah, Wi-Fi SSID/WPA/kode negara). Kredensial dihapus dengan *zero-overwrite* + `Sync` + `Remove` setelah sukses diterapkan, ditulis ringkasan non-rahasia `firstboot-applied.json` (`0600`), dan sandi Wi-Fi diredaksi dari pesan error maupun memori. Flag `--firstboot-file` & `--apply-firstboot` ditambahkan. Seluruh `TestFirstboot*` lulus (subtes symlink dilewati di Windows non-admin).
  - **`MP-02` (`iso/preseed.cfg`, `iso/boot-grub.cfg`, `iso/boot-bios.cfg`, `iso/make-installer.py`, `iso/test-menu.py`, `iso/test-hybrid-iso.py`):** Penegakan interaktivitas partisi/konfirmasi hapus disk (`check_preseed_interactive`), pembaruan label menu `Docker terisolasi via helper` & `pilih disk manual` (disesuaikan ke lebar 640×480 `vesamenu.c32` BIOS agar tidak terpotong), verifikasi otomatis struktur hybrid USB (`MBR 0x55AA`, `MBR isohybrid`, `GPT`, `ESP 0xef` `/boot/grub/efi.img`, El Torito BIOS+UEFI), serta mode `--media usb` & `--uefi auto` pada `iso/test-menu.py`. Uji build sementara (`804.585.472 B`) + `test-hybrid-iso.py --iso` + QEMU BIOS (`menu-bios.png`) dan UEFI USB (`menu-uefi.png`) lulus. **Tersisa untuk `[x]`:** uji flash & boot fisik dari USB pada 1 mini PC x86 nyata.
- **2026-12-21 · Perencanaan:** Keputusan user ditetapkan — Windows/macOS via VM appliance **Kidea Desktop**, instalasi ke NAS/server pihak ketiga via **Kidea Imager**, urutan setelah P0 0.4 selesai (`0.4-01` s.d. `0.4-07`). Belum ada kode yang diubah.
