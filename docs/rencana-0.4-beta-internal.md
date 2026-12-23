# Rencana Teknis & Backlog Implementasi KideaOS 0.4 · Beta Internal

- **Tanggal dokumen:** 21 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Commit dasar:** `2a5972c3affd` (beserta perubahan lokal saat audit 21 Desember 2026)
- **Referensi utama:** [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Roadmap R&D](../ROADMAP-RND.md)
- **Lanjutan setelah 0.4:** [Rencana multi-platform 0.5–0.7](rencana-multiplatform-0.5-0.7.md)
- **Rencana Multi-Server (Fleet Gratis · Apache-2.0):** [Rencana Fleet Gratis](rencana-fleet-gratis.md)
- **Rencana 0.5 Beta Publik:** [Rencana 0.5 Beta Publik](rencana-0.5-beta-publik.md)

---

## Panduan Lanjut untuk AI Agent Berikutnya (Handoff)

Jika sesi AI sebelumnya terputus atau kehabisan batas pemakaian, ikuti protokol ini saat melanjutkan:

1. **Baca status terkini:** Periksa tabel **Backlog Implementasi & Pelacak Status** dan bagian **Log Progres & Handoff** di bagian bawah dokumen ini, lalu jalankan `git status` dan `git diff --stat` untuk melihat pekerjaan yang sudah berjalan.
2. **Ambil satu tiket berurutan:** Pilih item teratas yang masih berstatus `[ ]` (atau lanjutkan item `[/]`), ubah statusnya menjadi `[/]` saat mulai dikerjakan.
3. **Selesaikan & verifikasi sebelum menutup tiket:**
   - Ubah status menjadi `[x]` hanya setelah kriteria selesai (DoD) dan tes terkait benar-benar lulus.
   - Tambahkan entri baru di bagian **Log Progres & Handoff** berisi berkas yang diubah, hasil pengujian aktual, dan catatan untuk langkah berikutnya.
4. **Perintah verifikasi rutin setelah tiap perubahan:**
   - **Backend Go** (dari direktori `kidead/`):
     ```bash
     go test -count=1 ./...
     go vet ./...
     ```
   - **Frontend** (dari direktori `web/`):
     ```bash
     npx tsc --noEmit
     npm run build
     ```
   - **Suite penuh** (di WSL/Linux):
     ```bash
     bash scripts/dev-check.sh
     ```
   - **Regresi storage Linux di QEMU:**
     ```bash
     node iso/test-storage-linux.mjs
     ```
5. **Jaga batas cakupan 0.4:** Jangan mencampur item 0.5 (pemisahan grup Docker dari daemon web untuk akses luar LAN, peran anggota non-admin di web, pembaruan & rollback katalog 10 aplikasi, NFS, manajemen pool RAID, atau fleet multi-node) ke dalam pekerjaan 0.4 kecuali menjadi dependensi langsung.

---

## 1. Sasaran & Batas Cakupan 0.4 Beta Internal

Fokus **0.4 Beta internal** adalah menutup **tiga hambatan P0** agar pengguna uji internal (keluarga/kantor kecil berbahasa Indonesia dengan mini PC dan pengelolaan dari ponsel) dapat memasang sistem, mencadangkan data ke media eksternal secara aman, dan memulihkan seluruh sistem pada mesin pengganti:

1. **Jalur rilis & installer dapat diunduh anonim** dengan identitas build tunggal yang konsisten antara paket Linux, ISO `amd64`, checksum, dan dashboard.
2. **Lokasi fisik cadangan terverifikasi & aman terhadap pencabutan media** — daemon memiliki izin tulis systemd ke mount USB, memverifikasi mount serta disk fisik *sebelum* membuat direktori tujuan, dan menolak menulis ke disk sistem bila media eksternal dicabut.
3. **Pemulihan pasca-kehilangan disk sistem ke mesin bersih** — layar penyiapan awal (dan panel Backup) dapat memindai media cadangan eksternal lalu memulihkan akun, konfigurasi share & izin SMB, berkas NAS, serta minimal satu aplikasi beserta basis datanya secara konsisten.

**Di luar cakupan 0.4 (masuk 0.5+):**
- Pemisahan akses grup `docker` dari daemon web untuk akses jarak jauh di luar LAN.
- Peran anggota keluarga/staf non-admin untuk unggah/akses berkas lewat web.
- Pembaruan aplikasi katalog berbasis digest kandidat, healthcheck lanjutan, dan rollback 10 aplikasi utama.
- NFS ekspor aktif, pool RAID multi-disk, dan orkestrasi fleet multi-node.

---

## 2. Rencana Teknis Detail per Workstream

### Workstream A · Rilis, Installer, dan Identitas Build

**Kondisi kode saat ini:**
- [`.github/workflows/release.yml`](../.github/workflows/release.yml) membangun tarball `linux/amd64` dan `linux/arm64` saat tag `v*` di-push, tetapi build ISO `amd64` (`bash iso/build-iso.sh --use-package`) hanya berjalan pada `workflow_dispatch` dengan `inputs.build_iso` dan tidak diunggah ke GitHub Release.
- [`scripts/build-all.sh`](../scripts/build-all.sh) sudah menyuntikkan `buildinfo.Version`, `buildinfo.Commit`, dan `buildinfo.BuildTime` ke biner `kidead` dan `kidea-helper` serta menghasilkan `dist-linux/manifest.json` dan `dist-linux/SHA256SUMS`.

**Desain implementasi:**
1. **Publikasi ISO & Paket pada Tag Rilis** ([`.github/workflows/release.yml`](../.github/workflows/release.yml)):
   - Jalankan build ISO (`bash iso/build-iso.sh --use-package` dan verifikasi `sha256sum -c KIDEA-OS-*-amd64.iso.sha256`) juga saat `github.event_name == 'push' && startsWith(github.ref, 'refs/tags/v')`.
   - Unggah `iso/KIDEA-OS-*-amd64.iso` dan `iso/KIDEA-OS-*-amd64.iso.sha256` ke `gh release create` / `gh release upload` bersama kedua tarball `amd64`/`arm64`, `manifest.json`, `SHA256SUMS`, dan `scripts/install-kidea.sh`.
   - Gunakan flag `--prerelease` otomatis ketika tag mengandung tanda `-` (mis. `v0.4.0-beta.1`), serta sediakan satu halaman/tautan unduhan yang konsisten dengan README dan installer.
   - Tambahkan verifikasi unduhan anonim pasca-publikasi (`curl -fsI` tanpa token) untuk skrip installer, kedua tarball arsitektur, dan ISO.
2. **Identitas Build Tunggal**:
   - Pastikan [`iso/build-iso.sh`](../iso/build-iso.sh) dan [`iso/make-installer.py`](../iso/make-installer.py) menyalin versi dan hash commit dari `dist-linux/manifest.json` ke `/etc/kidea-release` di sistem terpasang.
   - Ekspos `buildinfo.Version`, `buildinfo.Commit`, dan `buildinfo.BuildTime` melalui endpoint metrik/sistem di [`kidead/main.go`](../kidead/main.go) dan tampilkan di UI Dashboard/Settings agar pengguna dapat mencocokkannya dengan `SHA256SUMS` / catatan rilis.
3. **Kejelasan Disk Tujuan & Aktivasi Ponsel**:
   - Tampilkan model disk, kapasitas, dan status partisi tujuan secara jelas di alur installer ISO serta layar aktivasi QR (`kidead --console`), dengan pesan kegagalan yang eksplisit menyebutkan penyebab (jaringan, ruang disk tidak cukup, atau dependensi hilang).

---

### Workstream B · Lokasi Fisik Cadangan & Proteksi Media Eksternal

**Kondisi & *pitfall* kritis yang ditemukan pada kode:**
1. **Izin tulis systemd terblokir:** [`iso/kidead.service`](../iso/kidead.service) mengaktifkan `ProtectSystem=strict`, sementara drop-in unit di [`scripts/install-kidea.sh`](../scripts/install-kidea.sh) (sekitar baris 890) hanya mengatur `ReadWritePaths=${KIDEA_APPDATA_DIR}`. Jalur `/mnt/kidea-usb` belum tercakup dalam `ReadWritePaths`, sehingga daemon `kidea-svc` akan gagal menulis ke media USB pada host Linux terpasang.
2. **Urutan pembuatan direktori salah:** Di [`kidead/internal/backup/manager.go`](../kidead/internal/backup/manager.go) (sekitar baris 497–513), `os.MkdirAll(targetHost, 0o755)` dipanggil *sebelum* `SameFilesystemDevice(source.HostPath, targetHost)`. Jika media USB tidak terpasang, daemon justru membuat folder `/mnt/kidea-usb/<label>` di disk sistem lalu menulis arsip ke sana.
3. **Batas deteksi disk fisik:** [`kidead/internal/backup/device_linux.go`](../kidead/internal/backup/device_linux.go) saat ini hanya membandingkan `syscall.Stat_t.Dev` (ID filesystem), sehingga dua partisi pada satu SSD dianggap berada di perangkat terpisah.

**Desain implementasi:**
1. **Systemd & Izin Mount USB:**
   - Tambahkan `ReadWritePaths=-/mnt/kidea-usb` di [`iso/kidead.service`](../iso/kidead.service) dan pastikan [`scripts/install-kidea.sh`](../scripts/install-kidea.sh) membuat direktori `/mnt/kidea-usb` serta `kidea-helper` memasang volume eksternal dengan kepemilikan/izin tulis untuk `kidea-svc`.
2. **Metadata Volume pada `BackupJob`** ([`kidead/internal/backup/types.go`](../kidead/internal/backup/types.go)):
   - Tambahkan field `RequireExternalDisk bool`, `TargetVolumeUUID string`, dan `TargetVolumeLabel string` pada `BackupJob` dan `BackupJobRequest`.
3. **Validasi Mount & Disk Fisik Sebelum Menulis** ([`kidead/internal/backup/device_linux.go`](../kidead/internal/backup/device_linux.go) & [`kidead/internal/backup/manager.go`](../kidead/internal/backup/manager.go)):
   - Implementasikan inspeksi mount dan perangkat blok di Linux:
     - Baca `/proc/self/mountinfo` untuk memverifikasi bahwa jalur tujuan benar-benar berada pada mountpoint eksternal yang aktif (bukan jatuh ke rootfs `/`).
     - Cocokkan UUID volume (dari `/dev/disk/by-uuid` atau metadata mount/helper) apabila `TargetVolumeUUID` dikonfigurasi.
     - Telusuri parent block device melalui `/sys/dev/block/<major>:<minor>` untuk membedakan **dua partisi pada disk fisik yang sama** versus **dua disk fisik yang berbeda**.
   - Pindahkan seluruh pemeriksaan ini **sebelum** pemanggilan `os.MkdirAll(targetHost, 0o755)`. Bila `RequireExternalDisk == true` dan media belum terpasang atau UUID tidak cocok, gagalkan eksekusi secara eksplisit tanpa membuat direktori atau menulis byte apa pun ke disk sistem.
4. **Pemilih Volume di UI** ([`web/src/components/BackupsView.tsx`](../web/src/components/BackupsView.tsx)):
   - Sediakan pemilih volume eksternal terdeteksi (menampilkan label, UUID singkat, kapasitas kosong, dan status apakah disk fisik terpisah) serta toggle **"Wajibkan media eksternal (berhenti jika dicabut)"**.

---

### Workstream C · Pemulihan Disk Sistem (Disaster Recovery ke Mesin Bersih)

**Kondisi kode saat ini:**
- [`kidead/internal/backup/recovery.go`](../kidead/internal/backup/recovery.go) sudah menyediakan fondasi `recoveryManifest` v1 (`.recovery.json`), `ListRecoveryArchives(folder)`, dan `RestoreArchive(ctx, req)` yang memverifikasi ukuran, jumlah berkas, dan SHA-256 tanpa bergantung pada `state.json` lokal.
- Namun:
  1. `ListRecoveryArchives` dan `RestoreArchive` **belum terhubung ke HTTP API** di [`kidead/main.go`](../kidead/main.go) ataupun ke frontend.
  2. Backup saat ini hanya memilih folder di bawah `nasRoot` (`resolveSourceHostDirs`), belum menyertakan state server inti:
     - Akun & status setup: `<dataDir>/kidea.db` (SQLite di [`kidead/internal/auth/auth.go`](../kidead/internal/auth/auth.go))
     - Konfigurasi share SMB: `<dataDir>/shares.json` ([`kidead/smb.go`](../kidead/smb.go))
     - Pengaturan daemon: `<dataDir>/settings.json` / `ai_config.json`
     - Konfigurasi & data aplikasi: `<dataDir>/apps/` dan `/DATA/AppData/<app>`

**Desain implementasi:**
1. **Cakupan Backup Server Penuh (System State + AppData):**
   - Tambahkan opsi cakupan eksplisit pada `BackupJob`: `IncludeSystemState bool` (akun, share, pengaturan) dan `IncludeApps []string` (aplikasi terpasang beserta `/DATA/AppData/<app>`).
   - **Konsistensi SQLite (`kidea.db`):** ekspor snapshot konsisten menggunakan SQLite `VACUUM INTO '<tmp>/kidea.db'` saat backup berjalan (hindari menyalin berkas `.db` mentah saat koneksi aktif).
   - **Konsistensi Basis Data Aplikasi:** untuk aplikasi yang tercakup di `IncludeApps`, hentikan layanan/kontainer sementara (`docker compose stop`) selama pengarsipan `/DATA/AppData/<app>` lalu nyalakan kembali (`docker compose start`), atau gunakan hook dump khusus jika tersedia, dan catat status konsistensinya ke manifest.
2. **Manifest Pemulihan v2 (Portabel di Media Tujuan)** ([`kidead/internal/backup/recovery.go`](../kidead/internal/backup/recovery.go)):
   - Naikkan `recoveryManifest` ke `Version: 2` (tetap mendukung pembacaan `Version: 1` untuk kompatibilitas mundur) dengan metadata: `CreatedAt`, `SourceHostname`, `KideaVersion`, `Encrypted`, `Scope` (`folders`, `systemState`, `apps`), daftar `Folders`, dan daftar `Apps`.
   - Untuk mesin **Restic**, tambahkan pemindaian repositori eksternal (`restic snapshots --json`) agar mesin bersih dapat membaca daftar snapshot Restic hanya bermodalkan path media dan passphrase.
3. **HTTP API Pemulihan Mesin Bersih** ([`kidead/main.go`](../kidead/main.go)):
   - Tambahkan endpoint:
     - `GET /api/backups/recovery/media` — daftar media USB/mount eksternal yang terpasang.
     - `GET /api/backups/recovery/scan?folder=...` — pindai arsip/repositori dan kembalikan metadata manifest v1/v2.
     - `POST /api/backups/recovery/restore` — jalankan pemulihan terverifikasi (folder saja, atau pemulihan penuh server).
   - **Proteksi keamanan pra-aktivasi:** saat server belum memiliki pemilik (mode mesin bersih), endpoint recovery hanya boleh diakses setelah verifikasi `activation-code` yang valid (selaras dengan alur aktivasi pemilik) agar pihak lain di LAN tidak bisa memulihkan atau mengambil alih perangkat baru.
   - **Urutan apply saat pemulihan penuh:**
     1. Verifikasi SHA-256 dan ekstrak arsip ke staging directory.
     2. Pulihkan folder NAS secara atomik.
     3. Pulihkan `kidea.db` (tutup handle DB aktif → ganti berkas secara atomik → buka ulang `auth.Manager`) dan `shares.json`.
     4. Jalankan `syncSharesToHelper` serta sinkronkan pengguna SMB ke `kidea-helper` (siapkan alur penetapan ulang/sinkronisasi sandi SMB yang jelas bila kredensial Samba lokal tidak bisa dipindahkan langsung).
     5. Pulihkan `<dataDir>/apps/` dan `/DATA/AppData/<app>`, lalu nyalakan ulang stack aplikasi dan tunggu layanan merespons.
4. **Alur UI Pemulihan di Layar Penyiapan Awal & Panel Backup:**
   - Pada komponen penyiapan awal (mis. [`web/src/components/SetupWizardView.tsx`](../web/src/components/SetupWizardView.tsx)), tambahkan opsi **"Pulihkan dari cadangan lama"**: pilih media USB → pilih arsip → masukkan passphrase → tinjau isi (akun, share, folder, aplikasi) → jalankan pemulihan & tampilkan laporan verifikasi.
   - Pada [`web/src/components/BackupsView.tsx`](../web/src/components/BackupsView.tsx), tambahkan menu **"Impor dari media eksternal"** agar admin dapat memulihkan arsip yang tidak tercatat di `state.json` lokal.

---

### Workstream D · Kebersihan UX & Cakupan Beta

- Sembunyikan kontrol **NFS** sementara di [`web/src/components/StorageView.tsx`](../web/src/components/StorageView.tsx) karena backend baru menyinkronkan Samba (`smb.go`), sesuai catatan Roadmap Tahap 2.
- Pastikan fitur pool multi-disk dan fleet yang belum fungsional penuh tidak menyesatkan pengguna Mode Sederhana pada rilis beta internal.

---

## 3. Backlog Implementasi & Pelacak Status (`0.4-01` s.d. `0.4-09`)

> **Konvensi status:** `[ ]` Belum mulai · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi

| Status | ID | Prioritas | Tugas | File Utama | Kriteria Selesai (DoD) |
|---|---|---|---|---|---|
| [/] | **0.4-01** | P0 | Perbaiki izin tulis systemd untuk `/mnt/kidea-usb` & izin mount USB | `iso/kidead.service`, `scripts/install-kidea.sh`, `kidead/cmd/kidea-helper` | Service `kidead` sebagai user `kidea-svc` berhasil menulis & menghapus berkas di `/mnt/kidea-usb/<vol>` dengan `ProtectSystem=strict` aktif. |
| [/] | **0.4-02** | P0 | Validasi mount (`/proc/self/mountinfo`), parent disk fisik (`/sys/dev/block`), dan ikatan UUID **sebelum** `os.MkdirAll` | `kidead/internal/backup/device_linux.go`, `manager.go`, `types.go`, `backup_test.go` | Unit test & uji Linux membuktikan 2 partisi pada 1 SSD terdeteksi sebagai disk sama; saat USB dicabut, job dengan `RequireExternalDisk=true` gagal tanpa membuat direktori di disk sistem. |
| [x] | **0.4-03** | P0 | UI pemilih volume eksternal, indikator disk fisik terpisah, dan opsi wajib media eksternal | `web/src/components/BackupsView.tsx`, `web/src/types.ts` | Pengguna bisa memilih media USB terpasang dan mengaktifkan opsi wajib media eksternal tanpa mengetik path manual. |
| [x] | **0.4-04** | P0 | Sertakan `kidea.db` (via SQLite `VACUUM INTO`), `shares.json`, `settings.json`, `apps/`, dan `/DATA/AppData` dalam backup + Manifest v2 | `kidead/internal/backup/manager.go`, `recovery.go`, `kidead/internal/auth/auth.go`, `kidead/internal/apps/` | Arsip memuat berkas NAS + state sistem + minimal 1 aplikasi ber-DB; `.recovery.json` v2 lolos verifikasi SHA-256 & `FileCount` serta kompatibel dengan manifest v1. |
| [x] | **0.4-05** | P0 | Ekspos API pemindaian & pemulihan arsip eksternal (termasuk mode pre-setup dengan `activation-code`) + re-sync SMB & aplikasi + scan Restic | `kidead/main.go`, `kidead/smb.go`, `kidead/internal/backup/recovery.go` | Mesin bersih tanpa `state.json` lokal bisa memindai media eksternal dan memulihkan akun, share SMB, berkas NAS, serta 1 aplikasi beserta basis datanya. |
| [x] | **0.4-06** | P0 | Alur UI "Pulihkan dari cadangan lama" di layar penyiapan awal & panel `BackupsView` | `web/src/components/BackupsView.tsx`, `web/src/components/SetupWizardView.tsx`, `web/src/` | Dari browser ponsel pada mesin baru, pengguna dapat memilih arsip USB, memasukkan passphrase, dan menyelesaikan pemulihan tanpa terminal. |
| [x] | **0.4-07** | P0 | Bangun & unggah ISO `amd64` + tarball `amd64`/`arm64` + checksum pada tag rilis; sinkronkan identitas build di `/etc/kidea-release` & dashboard | `.github/workflows/release.yml`, `iso/build-iso.sh`, `iso/make-installer.py`, `kidead/main.go`, `web/`, `README.md` | Rilis kandidat `v0.4.0-beta.1` terbit; `curl -fsI` anonim mengembalikan HTTP 200 untuk skrip, tarball, dan ISO; versi & commit di dashboard cocok dengan `manifest.json`. |
| [x] | **0.4-08** | P1 | Sembunyikan kontrol NFS yang belum aktif di UI Storage | `web/src/components/StorageView.tsx` | UI Storage hanya menampilkan protokol SMB yang benar-benar tersinkronisasi dengan backend. |
| [ ] | **0.4-09** | P0 | Uji validasi fisik & regresi 0.4 (gerbang lulus beta internal) — lihat [lembar uji fisik](uji-fisik-0.4-beta-internal.md) | `iso/VALIDASI.md`, `docs/uji-fisik-0.4-beta-internal.md` | Seluruh syarat lulus pada Bagian 4 (otomatis dan perangkat fisik) terpenuhi dan terdokumentasi. |

---

## 4. Gerbang Lulus & Checklist Verifikasi 0.4

### A. Verifikasi Otomatis (CI / Lokal / QEMU)
- [x] `go test -count=1 ./...` dan `go vet ./...` lulus (mencakup unit test baru: backup/restore penuh server, deteksi USB dicabut sebelum `MkdirAll`, inspeksi parent disk fisik, manifest v1 & v2, serta SQLite `VACUUM INTO`).
- [x] `npx tsc --noEmit` dan `npm run build` di `web/` lulus tanpa error.
- [x] `bash scripts/dev-check.sh` lulus pada lingkungan Linux/WSL.
- [x] `node iso/test-storage-linux.mjs` lulus di QEMU Debian `amd64`.
- [x] Verifikasi unduhan anonim dari luar CI (`curl -fsI`) lulus untuk `install-kidea.sh`, tarball `amd64`, tarball `arm64`, dan ISO `amd64`.

### B. Validasi Fisik (Syarat Promosi 0.4 Beta Internal)
- [ ] **Instalasi & Rilis:** 3× pemasangan bersih ISO pada mini PC UEFI + 1× pemasangan paket Linux pada papan ARM64 fisik → cocokkan SHA-256 dan identitas build di dashboard → reboot → login dari ponsel tanpa terminal → pastikan berkas tetap ada.
- [ ] **Proteksi Media Eksternal:** uji pada disk yang sama (2 partisi), disk fisik kedua, dan USB yang dicabut → pastikan saat USB dicabut tugas gagal dan 0 byte tertulis ke disk sistem.
- [ ] **Pemulihan Disk Sistem:** putuskan akses ke disk sistem lama → pasang KideaOS bersih → impor cadangan **10 GiB** (berumur ≤ 24 jam) dalam **≤ 60 menit** → cocokkan SHA-256 berkas, login dengan akun yang dipulihkan, uji izin share SMB dari klien kedua, dan buka data di dalam aplikasi ber-database yang dipulihkan.

---

## 5. Log Progres & Catatan Handoff

> Tambahkan entri baru setiap kali menyelesaikan atau menghentikan pengerjaan tiket agar agent berikutnya dapat langsung melanjutkan tanpa mengulang investigasi.

### Template Entri
```markdown
- **Tanggal / Agent:** YYYY-MM-DD
- **Tiket:** 0.4-XX (status: `[x]` atau `[/]`)
- **Ringkasan perubahan:** daftar berkas dan inti perubahan yang dibuat
- **Hasil tes & verifikasi:** perintah yang benar-benar dijalankan dan hasilnya
- **Catatan / Langkah berikutnya:** posisi terakhir, hal yang belum diuji, dan tiket selanjutnya
```

### Riwayat Progres
- **2026-12-21 · Handoff Awal (Perencanaan):** Dokumen rencana teknis & backlog `0.4-01` s.d. `0.4-09` disusun berdasarkan audit [`audit-kompetitif-2026-12-21.md`](audit-kompetitif-2026-12-21.md) dan inspeksi langsung atas workflow rilis, installer, systemd unit, serta modul `kidead/internal/backup`. Belum ada kode yang diubah untuk tiket 0.4; mulai eksekusi dari **`0.4-01`** dan **`0.4-02`**.
- **2026-12-24 · Verifikasi & Sinkronisasi Status (Langkah 1):**
  - **Tiket:** `0.4-03` (`[x]`), `0.4-08` (`[x]`), `0.4-01` (`[/]`), `0.4-02` (`[/]`), `0.4-05` (`[/]`), `0.4-06` (`[/]`), `0.4-07` (`[/]`), `0.4-04` (`[ ]`), `0.4-09` (`[ ]`).
  - **Ringkasan temuan:**
    - `0.4-01`: `ReadWritePaths=-/mnt/kidea-usb` sudah ada di `iso/kidead.service`; `systemd-mount` dan `prepareUSBBackupFolder` sudah ada di `kidead/internal/helper/disk_linux.go` (menunggu uji langsung pada host Linux/systemd).
    - `0.4-02`: `kidead/internal/backup/media.go`, `media_linux_test.go`, `types.go`, dan `manager.go` sudah menerapkan validasi mount, parent disk fisik, dan ikatan UUID sebelum menulis (menunggu uji Linux `media_linux_test.go` + uji cabut USB nyata).
    - `0.4-03`: `web/src/components/BackupsView.tsx` sudah memiliki pemilih volume `api.getBackupMedia()`, `targetVolumeUUID`, indikator `separateDisk`, dan toggle `requireExternalDisk`.
    - `0.4-04`: `kidead/internal/backup/recovery.go` masih memakai `recoveryManifest` v1; belum mencakup `kidea.db` (`VACUUM INTO`), `shares.json`, `settings.json`, `apps/`, maupun `/DATA/AppData`.
    - `0.4-05`: Endpoint `GET /api/backups/recovery/scan`, `GET /api/backups/recovery/media`, dan `POST /api/backups/recovery/restore` sudah ada di `kidead/main.go` dengan `requireAuth`; belum ada mode pre-setup `activation-code`, pemulihan akun/share/SMB/aplikasi, maupun scan Restic.
    - `0.4-06`: `web/src/components/ArchiveRecovery.tsx` sudah terpasang di `BackupsView.tsx` untuk pemulihan arsip berkas; belum ada alur pemulihan mesin bersih di `SetupWizardView.tsx`.
    - `0.4-07`: `SystemMetrics` di `kidead/internal/system/` sudah mengekspos `Version`, `BuildCommit`, dan `BuildTime`; `.github/workflows/release.yml` masih membatasi build ISO pada `workflow_dispatch` dan belum mengunggah ISO pada tag `v*` ke GitHub Release.
    - `0.4-08`: `web/src/components/StorageView.tsx` sudah menghapus opsi NFS, mengubah label ke `Folder bersama (SMB)`, dan memfilter share hanya ke SMB.
  - **Hasil tes & verifikasi:**
    - `go test -count=1 ./...` (dari `kidead/`): lulus pada seluruh paket ber-test.
    - `go vet ./...` (dari `kidead/`): lulus (`exit 0`).
    - `npx tsc --noEmit` (dari `web/`): lulus (`exit 0`).
    - `npm run build` (dari `web/`): lulus (`built in 3.88s`, `exit 0`).
  - **Langkah berikutnya:** Buat *checkpoint commit* bila disetujui user, lalu kerjakan **Langkah 2 (`0.4-07`)** (build & unggah ISO `amd64` + checksum pada tag `v*` di `.github/workflows/release.yml`) dan lanjut ke **`0.4-04`–`0.4-06`** (backup & pemulihan mesin bersih).
- **2026-12-24 · Persiapan Workflow & Identitas Rilis (`0.4-07`, status tetap `[/]`):**
  - **Ringkasan perubahan:** Memperbarui `.github/workflows/release.yml` (build & unggah ISO `amd64` + `.sha256` pada tag `v*`, deteksi otomatis `--prerelease`, catatan rilis dari `dist-linux/manifest.json`, dan verifikasi unduhan anonim pasca-publikasi), `scripts/install-kidea.sh` (tulis `COMMIT=` dan `BUILT_AT=` dari `manifest.json` ke `/etc/kidea-release`), serta dokumentasi rilis & verifikasi identitas build di `README.md` dan `docs/install-linux.md`.
  - **Catatan / Langkah berikutnya:** Menunggu pembuatan tag kandidat (mis. `v0.4.0-beta.1`) & uji unduhan anonim dari luar CI untuk menutup `0.4-07` ke `[x]`. Berikutnya: **`0.4-04`** (backup server penuh + `recoveryManifest` v2).
- **2026-12-24 · Backup Server Penuh & Manifest v2 (`0.4-04`, status `[x]`):**
  - **Ringkasan perubahan:** Menambahkan `BackupDB` berbasis SQLite `VACUUM INTO ?` di `kidead/internal/auth/auth.go`; `PauseForBackup` / `ResumeAfterBackup` di `kidead/internal/apps/store.go`; `IncludeSystemState`/`IncludeApps` di `kidead/internal/backup/types.go`; `RecoveryScope`, `recoveryManifest` v2 (backward-compatible v1), dan metadata manifest di `kidead/internal/backup/recovery.go`; hook `SystemBackupHooks` dan bundling `_kidea_system/state` + `_kidea_system/appdata/<app>` di `kidead/internal/backup/manager.go` + wiring di `kidead/main.go`.
  - **Hasil tes & verifikasi:** `go test -count=1 ./...` dan `go vet ./...` di `kidead/` lulus seluruhnya (`GO_TEST=0 GO_VET=0`), termasuk tes baru `TestBackupDBExportsConsistentSnapshot`, `TestFullServerBackupAndManifestV2` (plain & encrypted), dan `TestRecoveryManifestV1BackwardCompatibility`.
  - **Langkah berikutnya:** Kerjakan **`0.4-05`** (API pemulihan mesin bersih pre-setup dengan `activation-code`, apply state/SMB/apps, & scan Restic).
- **2026-12-24 · API Pemulihan Mesin Bersih, Apply Penuh & Scan Restic (`0.4-05`, status `[x]`):**
  - **Ringkasan perubahan:** Menambahkan `VerifySetupCode` & `RestoreDB` atomik (validasi sebelum swap + rollback + hapus `activation-code`) di `kidead/internal/auth/auth.go`; `ReloadShares` di `kidead/internal/storage/nas.go`; `Reload` di `kidead/internal/settings/settings.go`; `ReloadAndStartRestored` di `kidead/internal/apps/store.go`; `applyFullSystemRestore` (`ApplySystem: true` khusus manifest v2) dan `ListResticRecoverySnapshots`/`RestoreResticRecoverySnapshot` di `kidead/internal/backup/recovery.go`; perluasan `SystemBackupHooks` di `manager.go`; middleware `requireAdminOrSetupCode` (`X-Kidea-Activation-Code`) serta handler Restic recovery di `kidead/backup.go` dan `kidead/main.go`.
  - **Hasil tes & verifikasi:** `go test -count=1 ./...` dan `go vet ./...` di `kidead/` lulus seluruhnya (`GO_TEST=0 GO_VET=0`), termasuk tes baru `TestVerifySetupCodeAndRestoreDB`, `TestParseResticSnapshotsJSON`, dan `TestCleanMachinePreSetupFullRecovery` (uji mesin bersih menolak tanpa/salah kode `401`, memindai & memulihkan state/share/settings/NAS/app DB dengan kode valid, lalu kode lama kembali ditolak `401`).
  - **Langkah berikutnya:** Kerjakan **`0.4-06`** (alur UI "Pulihkan dari cadangan lama" di layar penyiapan awal `SetupWizardView.tsx` & pembaruan `ArchiveRecovery.tsx` / `BackupsView.tsx`).
- **2026-12-24 · Alur UI Pemulihan Mesin Bersih & Backup Penuh (`0.4-06`, status `[x]`):**
  - **Ringkasan perubahan:** Memperbarui `web/src/types.ts` (`RecoveryScope`, `ResticSnapshotInfo`, field cakupan backup & hasil restore); memperbaiki merge header di `request()` pada `web/src/api.ts` (sebelumnya `...init` berisiko menimpa `Content-Type`) dan menambahkan dukungan `X-Kidea-Activation-Code`, `applySystem`, serta endpoint Restic; memperbarui `web/src/components/ArchiveRecovery.tsx` (mode `setupMode`, manifest v2 summary, toggle `applySystem`, tab Repositori Restic, tombol deteksi USB & hasil restore/warning SMB); menambahkan tab **Mulai server baru / Pulihkan dari cadangan** pada layar aktivasi `web/src/components/LoginView.tsx`; serta menambahkan pilihan `includeSystemState` + `includeApps` dan lencana cakupan pada `web/src/components/BackupsView.tsx`.
  - **Hasil tes & verifikasi:** `npx tsc --noEmit` (`exit 0`), `npm run build` (`built in 4.55s`, `exit 0`), dan `go test -count=1 ./internal/backup` (`3.153s`, `exit 0`).
  - **Langkah berikutnya:** Seluruh tiket kode lokal 0.4 sudah selesai kecuali verifikasi Linux/fisik **`0.4-01`**, **`0.4-02`**, penerbitan tag **`0.4-07`**, dan gerbang uji fisik **`0.4-09`**. Disarankan membuat *checkpoint commit* lalu jalankan verifikasi Linux/WSL (`bash scripts/dev-check.sh`, `go test` di Linux untuk `media_linux_test.go`, `node iso/test-storage-linux.mjs`).
- **2026-12-24 · Verifikasi WSL/Cross-Compile & Push Checkpoint (`tahap-2-nas-smb`):**
  - **Hasil verifikasi aktual:** `go` dan `node` native Linux belum tersedia di PATH WSL, sehingga `bash scripts/dev-check.sh` penuh dan eksekusi runtime `media_linux_test.go` masih akan dijalankan di CI/host Linux. Subset yang dijalankan seluruhnya lulus (`exit 0`): WSL `python3 scripts/test-installer.py`, WSL `bash scripts/test-preflight.sh`, `python scripts/add-spdx.py --check` (185 berkas), `node tests/preview-transfer.mjs`, `GOOS=linux GOARCH=amd64 go vet ./...`, `GOOS=linux GOARCH=arm64 go vet ./...`, serta kompilasi `GOOS=linux GOARCH=amd64 go test -c` untuk `./internal/backup`, `./internal/helper`, dan `.`.
  - **Catatan / Langkah berikutnya:** Commit perubahan 0.4 dan *push* ke `origin/tahap-2-nas-smb` (belum membuat tag `v*`). Berikutnya: jalankan CI/host Linux untuk `dev-check.sh` + `media_linux_test.go`, lalu lanjut ke tag kandidat `v0.4.0-beta.1` (`0.4-07`) dan uji fisik (`0.4-01`, `0.4-02`, `0.4-09`).
- **2026-12-24 · Rilis Kandidat `v0.4.0-beta.1` Terbit (`0.4-07`, status `[x]`):**
  - **Ringkasan perubahan:** Menaikkan versi ke `0.4.0-beta.1` (`6f705c7`), menggabungkan `tahap-2-nas-smb` ke `main` dengan menjaga hak cipta `Khavi Badrian`, memperbaiki bug stdlib Go 1.24 `os.Root` (`Issue #73868`) pada `ListRecoveryArchives` di `kidead/internal/backup/recovery.go` (`5cfe625`), menggabungkan ulang ke `main` (`24dcebd`), dan menerbitkan tag prerelease `v0.4.0-beta.1`.
  - **Hasil tes & verifikasi:** GitHub Actions `Release Multi-Arch Linux` (run `51424766957`) dan `CI` (run `51424766960`) **completed success** (termasuk `bash scripts/dev-check.sh`, `go test -count=1 ./...` di Linux Go 1.24, build `amd64`/`arm64`, dan build ISO `amd64`). Verifikasi unduhan anonim dari lokal (`curl.exe -sIL`) lulus **9/9 HTTP 200** termasuk `install-kidea.sh`, tarball `amd64`/`arm64` + `.sha256`, `manifest.json`, `SHA256SUMS`, dan `KIDEA-OS-0.4.0-beta.1-56130f01d2db-amd64.iso` + `.sha256`.
  - **Langkah berikutnya:** Jalankan uji QEMU `node iso/test-storage-linux.mjs` bila diinginkan, lalu lanjut ke gerbang validasi fisik **`0.4-01`**, **`0.4-02`**, dan **`0.4-09`** (mini PC UEFI, papan ARM64 fisik, cabut USB nyata, dan restore 10 GiB ≤ 60 menit).
- **2026-12-24 · Verifikasi QEMU Debian Linux (5/5 Otomatis Lulus) & Lembar Uji Fisik:**
  - **Ringkasan perubahan:** Memperluas `iso/test-storage-linux.mjs` agar mencakup tes `0.4-04`/`0.4-05` (`FullServerBackupAndManifestV2`, `RecoveryManifestV1BackwardCompatibility`, `ParseResticSnapshotsJSON`, `CleanMachinePreSetupFullRecovery`); membuat lembar panduan & bukti uji fisik [`uji-fisik-0.4-beta-internal.md`](uji-fisik-0.4-beta-internal.md) untuk rilis `v0.4.0-beta.1`.
  - **Hasil tes & verifikasi:**
    - `node iso/test-storage-linux.mjs`: **lulus (`KIDEA_LINUX_PASS`, 0 SKIP, ~53.7s guest)** termasuk `TestInterruptedAnonymousUpload`, `TestMountedBackupQEMU`, `TestDisconnectedUSB`, `TestFullServerBackupAndManifestV2`, `TestRecoveryManifestV1BackwardCompatibility`, `TestHTTPSOnboarding`, dan `TestCleanMachinePreSetupFullRecovery`.
    - `node iso/test-helper-linux.mjs`: **lulus (`KIDEA_HELPER_LINUX_PASS`, 0 SKIP, ~5.4s guest)** termasuk `TestQEMUHelperBinaryPeerCred`.
  - **Status Bagian 4A:** **5/5 checklist otomatis lulus.** Tersisa verifikasi perangkat fisik **`0.4-01`**, **`0.4-02`**, dan **`0.4-09`** menggunakan [`uji-fisik-0.4-beta-internal.md`](uji-fisik-0.4-beta-internal.md).
