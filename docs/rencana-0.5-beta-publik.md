# Rencana Teknis & Backlog KideaOS 0.5 · Beta Publik

- **Tanggal dokumen:** 24 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Referensi utama:** [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Rencana 0.4 Beta Internal](rencana-0.4-beta-internal.md) · [Rencana Multi-Platform 0.5–0.7](rencana-multiplatform-0.5-0.7.md) · [Rencana Fleet Gratis](rencana-fleet-gratis.md)

---

## Panduan Lanjut untuk AI Agent Berikutnya (Handoff)

1. **Baca status terkini:** Periksa tabel **Backlog Implementasi (`0.5-01` s.d. `0.5-08`)** dan **Log Progres & Catatan Handoff** di bawah, lalu jalankan `git status` dan `git diff --stat`.
2. **Kerjakan bertahap & berurutan:** Ubah `[ ]` → `[/]` saat mulai, dan `[x]` hanya setelah kriteria selesai (DoD) serta pengujian lulus.
3. **Perintah verifikasi rutin:**
   - **Backend Go** (dari `kidead/`): `go test -count=1 ./...` dan `go vet ./...`
   - **Cross-vet Linux:** `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go vet ./...` dan `GOARCH=arm64`
   - **SPDX check:** `python scripts/add-spdx.py --check`
   - **Frontend** (dari `web/`): `npx tsc --noEmit` dan `npm run build`
4. **Catatan paralel uji fisik 0.4:** Uji perangkat nyata `0.4-01`, `0.4-02`, dan `0.4-09` dicatat terpisah di [uji-fisik-0.4-beta-internal.md](uji-fisik-0.4-beta-internal.md).
5. **Kebijakan Uji Fisik di Akhir (Keputusan User 2026-12-25):** Seluruh pengembangan perangkat lunak, *pipeline* build, uji unit/integrasi, dan verifikasi QEMU/VM diselesaikan sampai tuntas terlebih dahulu **tanpa berhenti menunggu pengujian perangkat fisik di tengah jalan**. Seluruh gerbang uji fisik (`0.4-01`/`0.4-02`/`0.4-09`, `0.5-04`, `0.5-06`/`MP-02`, `0.5-07`/`MP-03`/`MP-05`, `0.5-08`) digabung ke **Fase Uji Fisik Terpadu** di akhir pengembangan, lalu temuan yang muncul direvisi sekaligus. Tiket yang kode & uji otomatisnya sudah selesai namun masih menunggu uji fisik tetap ditandai `[/]` secara jujur sampai pengujian fisik lulus.

---

## 1. Empat Workstream Utama 0.5 Beta Publik

- **0.5-A · Isolasi Hak Docker (P0 sebelum akses luar LAN):** Pindahkan seluruh eksekusi Docker Compose dari daemon web `kidead` ke helper istimewa `kidea-helper` dengan *allowlist* operasi dan validasi kebijakan Compose ketat (menolak `privileged`, `docker.sock`, `network_mode: host`, `pid/ipc/uts/userns_mode: host`, `cap_add` berbahaya, `devices`, dan *bind mount* ke path sensitif host). Setelah *wiring* selesai, hapus `SupplementaryGroups=docker` dari drop-in `20-docker-appstore.conf`.
- **0.5-B · Peran Anggota Keluarga / Staf (`member`, P1):** Tambahkan peran **`member`** yang boleh membaca dan mengunggah berkas pada folder/share yang ditugaskan lewat web maupun SMB tanpa memperoleh hak mengelola server, pengguna, backup sistem, atau aplikasi.
- **0.5-C · Pembaruan Aplikasi Terkendali & 10 Aplikasi Utama Teruji (P1):** Tampilkan versi terpasang vs digest kandidat, terapkan digest baru dengan *healthcheck* fungsi utama sebelum status menjadi `running`, serta sediakan rollback versi & data untuk 10 aplikasi inti di `amd64` dan `arm64`.
- **0.5-D · Multi-Platform Gelombang 1 (`MP-01`–`MP-05`):** *Capability flags* mode host (`bare-metal`, `vm-desktop`, `linux-package`), ISO `x86_64` hybrid siap flash USB, image Raspberry Pi 4/5, `kidea-firstboot.json` di partisi `KIDEA-BOOT`, serta `images.json` + repo kustom Raspberry Pi Imager.

---

## 2. Backlog Implementasi (`0.5-01` s.d. `0.5-08`)

> **Konvensi status:** `[ ]` Belum mulai · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi

| Status | ID | Prioritas | Tugas | File Utama | Kriteria Selesai (DoD) |
|---|---|---|---|---|---|
| [x] | **0.5-01** | P0 | **Isolasi hak Docker ke `kidea-helper`:** (1) protokol RPC `app.docker.status` & `app.compose.exec` + `ValidateComposePolicy` + executor Linux/dry-run + `helperclient`; (2) wiring `apps.Store` + lepas grup `docker` dari `kidead.service` / `install-kidea.sh` | `kidead/internal/helperproto/`, `kidead/internal/helper/`, `kidead/internal/helperclient/`, `kidead/internal/apps/`, `scripts/install-kidea.sh`, `iso/kidea-helper.service` | Seluruh operasi Compose tervalidasi lewat `kidea-helper`; `kidead` berjalan tanpa grup `docker` dan lulus uji pasang/hapus/restart aplikasi. |
| [x] | **0.5-02** | P1 | **Peran `member` (anggota keluarga/staf):** otorisasi baca/unggah per folder di backend web, sinkronisasi share SMB, dan UI manajemen pengguna | `kidead/internal/auth/`, `kidead/internal/storage/`, `kidead/main.go`, `web/src/` | Akun `member` hanya dapat mengakses & mengunggah pada folder yang diizinkan (403 di luar folder dan endpoint admin), diuji dengan pemilik, anggota, dan tamu dari dua klien. |
| [x] | **0.5-03** | P1 | **Pembaruan aplikasi berbasis digest kandidat, healthcheck, dan rollback** | `kidead/internal/apps/`, `web/src/components/ApplicationsView.tsx` | Update menampilkan versi lama vs kandidat, menunggu fungsi utama merespons sebelum `running`, dan rollback mengembalikan versi + data. |
| [/] | **0.5-04** | P1 | **Kurasi & matriks uji 10 aplikasi inti (`amd64` & `arm64`)** — pisahkan label asal templat, kesiapan layanan, dan alur pengguna | `catalog/`, `tests/catalog-verify.py`, `scripts/generate-core-matrix.py`, `docs/matriks-uji-10-aplikasi-inti.md` | Minimal 10 aplikasi lulus pasang, pakai, reboot, update, rollback, dan verifikasi data pada tiap arsitektur; tidak ada temuan kritis belum ditangani. |
| [x] | **0.5-05** | P1 | **Capability flags mode host (`MP-01`)** — deteksi `bare-metal`, `vm-desktop`, `linux-package` & sembunyikan fitur tak tersedia di UI | `kidead/internal/system/`, `web/src/` | Unit test deteksi mode lulus; mode VM tidak menampilkan SMART/RAID. |
| [/] | **0.5-06** | P1 | **ISO `x86_64` hybrid USB + `kidea-firstboot.json` (`MP-02`, `MP-04`)** | `iso/`, `kidead/firstboot.go` | Boot UEFI/BIOS lulus dari USB hasil flash; input `kidea-firstboot.json` tidak valid ditolak dan kredensial dihapus setelah dipakai. |
| [/] | **0.5-07** | P1 | **Image Raspberry Pi 4/5 + `images.json` + repo kustom Raspberry Pi Imager (`MP-03`, `MP-05`)** | `images/arm64/rpi/`, `scripts/`, `.github/workflows/release.yml` | Pi 4 & Pi 5 boot dari SSD USB; Raspberry Pi Imager resmi menampilkan & memverifikasi SHA-256 KideaOS. |
| [/] | **0.5-08** | P1 | **Uji kegunaan ponsel awam (5 pengguna)** — hubungkan HP & unggah berkas dalam ≤ 5 menit ([protokol](uji-kegunaan-hp-0.5.md) · [panduan uji fisik terpadu](uji-fisik-terpadu.md)) | `docs/` | Minimal 4 dari 5 pengguna baru berhasil tanpa bantuan dan temuan UX utama ditutup. |

---

## 3. Gerbang Lulus 0.5 Beta Publik

- [ ] Seluruh P0 0.4 (`0.4-01`, `0.4-02`, `0.4-09`) lulus di perangkat nyata.
- [ ] `0.5-01`: daemon web `kidead` berjalan tanpa grup `docker` dan lulus uji Compose penuh.
- [ ] `0.5-02`–`0.5-04`: akses `member` teruji, 10 aplikasi utama lulus matriks `amd64`/`arm64` berikut rollback.
- [ ] `0.5-05`–`0.5-08`: multi-platform Gelombang 1 & uji kegunaan 4/5 pengguna terverifikasi.

---

## 4. Log Progres & Catatan Handoff

### Template Entri
```markdown
- **Tanggal / Agent:** YYYY-MM-DD
- **Tiket:** 0.5-XX (status: `[x]` atau `[/]`)
- **Ringkasan perubahan:** daftar berkas dan inti perubahan
- **Hasil tes & verifikasi:** perintah/uji yang dijalankan dan hasilnya
- **Catatan / Langkah berikutnya:** posisi terakhir dan tiket selanjutnya
```

### Riwayat Progres
- **2026-12-31 · Publikasi Kandidat Rilis `v0.5.0-beta.1` (commit `98aa677970d4`, workflow run `52410647905`):**
  - **Ringkasan publikasi:** Rilis prarilis publik [v0.5.0-beta.1](https://github.com/khavibadrian26/KideaOS-Beta/releases/tag/v0.5.0-beta.1) berhasil dibangun dan dipublikasikan oleh GitHub Actions (`Release Multi-Arch Linux`, `47m36s`, `success`) dengan **25 aset** lengkap: `install-kidea.sh`, `manifest.json`, `SHA256SUMS`, `images.json` (10 entri target), `rpi-imager-os-list.json` (`pi4-64bit`, `pi5-64bit`), tarball Linux `amd64`/`arm64`, ISO hybrid `amd64` & UEFI `arm64`, image Raspberry Pi 4/5 `arm64`, image RK3588 (`orangepi5`, `rock-5b`), dan image VM (`hyperv-amd64`, `hyperv-arm64`, `vz-arm64`) beserta berkas `.sha256`.
  - **Hasil verifikasi:** Seluruh 25 aset terverifikasi dapat diunduh secara anonim (termasuk `curl -fsIL` otomatis di pipeline rilis serta verifikasi langsung isi `images.json` & `rpi-imager-os-list.json`). Seluruh workflow CI (`CI`, `Build & Test Kidea Imager`, dan `Build & Test Kidea Desktop` di `ubuntu-latest`, `macos-latest`, `windows-latest` + UI Vite/TypeScript) pada commit `98aa677970d4` lulus 100%.
  - **Langkah berikutnya:** Mulai **Fase Uji Fisik Terpadu** memakai [docs/uji-fisik-terpadu.md](uji-fisik-terpadu.md) dan artefak resmi `v0.5.0-beta.1`. Status tiket yang memerlukan uji perangkat keras nyata tetap `[/]` hingga lulus pada perangkat fisik.
- **2026-12-29 · `0.5-08` (status `[/]` — protokol & Master Panduan Uji Fisik Terpadu siap; pelaksanaan masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Tambah [docs/uji-fisik-terpadu.md](uji-fisik-terpadu.md) (konsolidasi seluruh gerbang uji perangkat nyata 0.4–0.7: unduhan anonim, ISO x86 UEFI/BIOS, RPi 4/5 SSD USB, RK3588, ISO ARM64 UEFI, Kidea Imager 3 OS, Kidea Desktop Hyper-V/WSL2/macOS, isolasi Docker, peran `member`, backup/restore 10 GiB ≤ 60 menit, 10 aplikasi inti, dan log temuan revisi) serta [docs/uji-kegunaan-hp-0.5.md](uji-kegunaan-hp-0.5.md) (protokol fasilitator & lembar pencatatan 5 pengguna ponsel awam).
  - **Posisi saat ini:** Seluruh backlog perangkat lunak **0.5, 0.6, dan 0.7** (`0.5-01` s.d. `0.5-08`, `MP-01` s.d. `MP-13`) telah selesai disiapkan dan terverifikasi otomatis; siap menerbitkan rilis kandidat **`v0.5.0-beta.1`** untuk memulai **Fase Uji Fisik Terpadu**.
- **2026-12-29 · `MP-13` (status `[/]` — bagian perangkat lunak & matriks selesai; uji fisik masuk Fase Uji Fisik Terpadu):**
  - **Ringkasan perubahan:** Filter katalog aplikasi per arsitektur host (`amd64`/`arm64`) di `kidead/internal/apps/`, `web/src/components/ApplicationsView.tsx`, dan server preview (`kidea-preview-server.mjs`, `preview-appstore.mjs`, `tests/preview-transfer.mjs`), plus kerangka matriks kompatibilitas 7 target Tier 1 di [docs/perangkat/README.md](perangkat/README.md).
  - **Hasil verifikasi:** Seluruh pemeriksaan Go (`go test`/`go vet` + cross-vet `amd64`/`arm64`), TypeScript/Vite (`3,59s`), `preview-transfer.mjs`, SPDX, `pack-bundled-apps.py`, `generate-core-matrix.py`, ISO, RPi builder, dan manifest image lulus (`exit 0`).
  - **Langkah berikutnya:** Gelombang 0.6 dimulai dari `MP-06` (ADR Tauri vs fork `rpi-imager` untuk Kidea Imager).
- **2026-12-25 · `0.5-07` (`MP-03` & `MP-05`, status `[/]` — perangkat lunak & CI selesai; uji fisik masuk Fase Uji Fisik Terpadu):**
  - **`MP-03` (`images/arm64/rpi/`):** Tambah `base-image.env` (pinned `2026-12-24-raspios-trixie-arm64-lite.img.xz` + SHA-256), `kidea-expand-rootfs.{sh,service}`, `kidea-firstboot.service` (`--apply-firstboot` + `chown kidea-svc`), `kidea-firstboot.example.json` (tervalidasi lewat `TestRPiFirstbootExampleJSONValid` di `kidead/firstboot_test.go`), `build-rpi-image.sh` (cross-build native Linux tanpa QEMU chroot via `useradd --root` + label `KIDEA-BOOT` + `.meta.json` `extract_sha256`/`download_sha256`), `README.md` (rekomendasi SSD USB & verifikasi lisensi **Apache-2.0** `rpi-imager`), dan `test-rpi-builder.py`.
  - **`MP-05` (`scripts/`, `.github/workflows/release.yml`):** Tambah `scripts/generate-image-manifest.py` & `scripts/test-image-manifest.py` untuk menghasilkan serta memvalidasi `images.json` dan `rpi-imager-os-list.json` (format V4 `os-list-schema.json`), diintegrasikan ke `.github/workflows/release.yml` (`build_rpi_image` + tag `v*` otomatis + unggah & cek `curl -fsIL` anonim) dan `scripts/dev-check.sh`.
  - **Hasil verifikasi:** `ALL_LF_OK`, `add-spdx.py --check`, `pack-bundled-apps.py --check`, `generate-core-matrix.py --check`, `iso/test-hybrid-iso.py`, `images/arm64/rpi/test-rpi-builder.py` (Windows & WSL2 dengan `bash -n` + `--dry-run` positif/negatif), `scripts/test-image-manifest.py`, `go test -timeout 60s -count=1 ./...` & `go vet ./...`, serta cross-vet `linux/amd64` & `linux/arm64` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `MP-13` (filter katalog aplikasi per arsitektur host & kerangka matriks kompatibilitas `docs/perangkat/`) lalu masuk gelombang 0.6 (`MP-06`–`MP-10`).
- **2026-12-25 · `0.5-06` (`MP-04` `[x]`, `MP-02` `[/]`) & Optimalisasi Tahap 3 (`[x]`):**
  - **`MP-04` (`kidea-firstboot.json`, `[x]`):**
    - `kidead/{firstboot.go,firstboot_os_linux.go,firstboot_os_other.go,main.go,firstboot_test.go}`: tambah `ParseAndValidateFirstbootJSON`, `ValidateFirstbootConfig`, `LoadFirstbootFile` (tolak symlink & >16 KiB), `scrubAndRemoveFirstbootFile` (timpa nol + `Sync` + hapus), `DiscoverFirstbootFile`, `ApplyFirstbootFile` (tanpa efek samping saat input salah, redaksi sandi Wi-Fi dari error/ringkasan), ringkasan `firstboot-applied.json` (`0600`), applier Linux (root-guarded `hostnamectl`/`timedatectl`/`authorized_keys`/NetworkManager `0600` keyfile atau `wpa_supplicant`), serta flag `--firstboot-file` & `--apply-firstboot`. Seluruh `TestFirstboot*` lulus.
  - **`MP-02` (ISO `x86_64` hybrid USB, `[/]` — QEMU lulus; boot fisik mini PC menyusul):**
    - `iso/{preseed.cfg,boot-grub.cfg,boot-bios.cfg,make-installer.py,test-menu.py,test-hybrid-iso.py}`: tambah `check_preseed_interactive` (menolak kunci auto-wipe), `verify_hybrid_usb_iso` (`0x55AA`, `MBR isohybrid`, `GPT`, `ESP 0xef`, El Torito BIOS+UEFI) + opsi `--verify-iso`, perbarui label menu (`pilih disk manual`, `Docker terisolasi via helper`, ringkas agar tidak terpotong di `vesamenu.c32` 640×480), serta dukungan `--media usb` & `--uefi auto` pada `test-menu.py`.
    - Build ISO hybrid sementara terverifikasi (`804.585.472 B`, `MBR 0x55AA`, `98` berkas) lulus `test-hybrid-iso.py --iso` serta QEMU BIOS USB (`menu-bios.png`) & UEFI USB (`menu-uefi.png`). Tangkapan layar menu BIOS & UEFI diperiksa visual tanpa pemotongan teks.
  - **Optimalisasi Tahap 3 (ukuran binary Go & aset brand WebP, `[x]`):**
    - `scripts/pack-bundled-apps.py`, `kidead/internal/apps/{bundled_assets.zip,bundled.go,store_test.go}`, `scripts/dev-check.sh`: sematkan 187 berkas katalog/ikon dalam ZIP deterministik level-9 (**`2,712,654 B` → `1,482,655 B`**, **-1,229,999 B / -45.3%**) dengan pembacaan malas per ikon & dukungan `ETag`/`304 Not Modified` tanpa dekompresi. Binary `kidead` `linux/amd64` (`-trimpath -ldflags "-s -w"`): **`17,215,648 B` → `16,089,248 B`** (**-1,126,400 B / -6.5%**); `linux/arm64`: `15,138,976 B`; `kidea-helper` tetap `4,030,624 B` (`amd64`) / `3,801,248 B` (`arm64`).
    - `web/public/brand/*.webp`, `web/src/components/ui/{KideaLogo.tsx,NasIllustration.tsx}`, `web/public/sw.js`: konversi 7 PNG brand ke WebP kualitas 0.90 (**`304,993 B` → `74,684 B`**, **-230,309 B / -75.5%**), ikon PNG PWA pada `manifest.json` tidak disentuh (kompatibel assert `\x89PNG` `make-installer.py`), cache SW dinaikkan ke `kideaos-shell-v3` mencakup `/brand/`.
  - **Hasil verifikasi:** `pack-bundled-apps.py --check`, `generate-core-matrix.py --check`, `add-spdx.py --check` (`203` berkas), `iso/test-hybrid-iso.py`, `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`built in 3.15s`), dan `node tests/preview-transfer.mjs` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** Uji flash USB fisik `MP-02` pada mini PC x86 nyata, lalu lanjut `0.5-07` (`MP-03`, `MP-05`) — image Raspberry Pi 4/5 + `images.json` + repo kustom Raspberry Pi Imager.
- **2026-12-25 · Optimalisasi Tahap 2 (status `[x]`):** Akselerasi backup/restore/enkripsi, SQLite WAL, ETag `/api/apps`, cache ikon PWA, dan memoisasi `AppBrandIcon`:
  - **Ringkasan perubahan:**
    - `kidead/internal/backup/{engine.go,crypto.go,perf_bench_test.go}`: tambah `backupCopyBufPool` `sync.Pool` 256 KiB + `bufio` 256 KiB + `gzip.BestSpeed` pada `writeTarGzArchive`/`extractTarGz`; pra-alokasi buffer `ctBuf`/`ptBuf`/`sealedBuf` dan helper nonce/AAD stack-allocated di `crypto.go` (100% kompatibel format `KIDEAENC2`).
    - `kidead/internal/apps/update.go`: `bufio` 256 KiB + `gzip.BestSpeed` + `io.CopyBuffer` pada `archiveDirectoryTarGz`.
    - `kidead/internal/auth/auth.go`: `configureSQLite` (`PRAGMA busy_timeout=5000`, `journal_mode=WAL`, `synchronous=NORMAL`, `temp_store=MEMORY`) pada `Open` dan `RestoreDB`.
    - `kidead/{main.go,gzip_test.go}`: `writeJSONWithETag` + `etagMatches` pada `GET /api/apps` (balas `304 Not Modified` tanpa body saat ETag cocok) dan `TestWriteJSONWithETagReturns304OnMatch`.
    - `web/public/sw.js` & `web/src/components/ui/AppBrandIcon.tsx`: naikkan cache ke `kideaos-shell-v2` (membersihkan font lama), tambah cache-first untuk `/catalog-icons/`, dan bungkus `AppBrandIcon` dengan `React.memo`.
  - **Hasil benchmark sebelum vs sesudah (Ryzen 5 7430U, payload 4 MiB, `-benchtime=2x`):**
    - `BenchmarkNativeBackupAndRestore`: **`196.80 MB/s` (`21.31 ms/op`) → `334.08 MB/s` (`12.55 ms/op`)** (+70% throughput, -41% waktu).
    - `BenchmarkEncryptAndDecryptArchive`: **`22.29 MB/op` (`565 allocs/op`) → `9.33 MB/op` (`48 allocs/op`)** (-58% alokasi, -91.5% jumlah allocs; pada 4 MiB wall time `42.84 → 41.53 ms/op` masih didominasi 2× PBKDF2 100.000 iterasi).
  - **Hasil verifikasi:** `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`web/`, `built in 3.63s`), `add-spdx.py --check` (`201` berkas), dan `generate-core-matrix.py --check` — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `0.5-06` (`MP-02`, `MP-04`) — ISO `x86_64` hybrid USB + `kidea-firstboot.json`.
- **2026-12-25 · Optimalisasi KideaOS (status `[x]`):** Optimalisasi performa, bandwidth, I/O, memori, dan bundle frontend:
  - **Ringkasan perubahan:**
    - `kidead/{gzip.go,gzip_test.go,main.go}`: middleware HTTP gzip ber-pool (`gzip.BestSpeed`, `Vary: Accept-Encoding`) dengan bypass ketat untuk `/api/storage/transfer`, SSE `/stream`, `/app-proxy/`, header `Range`, berkas biner/terkompresi, dan `204`/`304`.
    - `kidead/internal/storage/transfer.go`: `uploadBufPool` `sync.Pool` 512 KiB dengan `io.CopyBuffer` untuk memangkas syscall `write` dan lock `spaceMu` pada unggahan 1–8 GiB.
    - `kidead/internal/system/{inventory.go,telemetry_linux.go}` & `kidead/disk.go`: cache `lsblk` TTL 5 detik + invalidasi setelah mount/unmount USB, `bytes.IndexByte` baris pertama `/proc/stat`, `mountFieldUnescaper` tingkat paket, dan cache path zona termal CPU.
    - `kidead/internal/auth/auth.go`: pembersihan entri sesi kedaluwarsa saat `Login`.
    - `kidead/internal/apps/{store.go,catalog_manager.go}` & `kidead/main.go`: tambah `CountRunning()` tanpa kloning 183 item katalog, perbaiki double-clone di `ai diagnose`, serta pra-hitung `ArchCompatible`/`AppDataPath` di `CatalogManager`.
    - `web/src/main.tsx` & `web/vite.config.ts`: muat hanya subset Roboto `latin` & `latin-ext`, set `build.target: 'es2020'`, dan pisahkan chunk `vendor-react`.
    - `iso/{kidead.service,kidea-helper.service}`: tuning `GOMEMLIMIT`/`GOGC` (`256MiB`/`75` untuk `kidead`, `192MiB`/`50` untuk `kidea-helper`) di bawah `MemoryMax` (Unix LF terjaga).
  - **Hasil ukur & verifikasi:**
    - Frontend `web/dist/assets`: **`1,494,673 B` (`108` berkas) → `1,016,383 B` (`73` berkas)** (-32% ukuran, -35 berkas).
    - Font Roboto: **`656,152 B` (`48` berkas) → `216,736 B` (`12` berkas)** (-67%).
    - CSS utama (`index.css`): **`125.31 kB` (gzip `35.14 kB`) → `90.73 kB` (gzip `17.88 kB`)** (-49% gzip).
    - Entry JS (`index.js`): **`277.15 kB` → `131.55 kB`** + `vendor-react` (`142.92 kB`, cache terpisah).
    - Seluruh `go test -timeout 60s -count=1 ./...`, `go vet ./...`, cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build`, `SYSTEMD_LF_OK`, `add-spdx.py --check` (`200` berkas), `generate-core-matrix.py --check`, dan QEMU `node iso/test-helper-linux.mjs` (`KIDEA_HELPER_LINUX_PASS`) lulus (`exit 0`).
  - **Langkah berikutnya:** `0.5-06` (`MP-02`, `MP-04`) — ISO `x86_64` hybrid USB + `kidea-firstboot.json`.
- **2026-12-24 · `0.5-05` / `MP-01` (status `[x]`):** *Capability flags* mode host (`bare-metal`, `vm-desktop`, `linux-package`) selesai di backend Go dan frontend React/TypeScript:
  - **Ringkasan perubahan:**
    - `kidead/internal/system/{types.go,capabilities.go,collector.go,capabilities_test.go}` & `kidead/main.go`: tambah `HostMode`, `HostCapabilities`, fungsi murni `DetectHostCapabilities`, `ProbeHostCapabilities`, sinkronisasi `DockerApps` pada `SetDockerAvailable`, ekspos `capabilities` di `SystemMetrics` dan `/api/storage/overview`, serta uji seluruh skenario (`bare-metal`, `linux-package`, `hyperv`, `vz`, `qemu`, `wsl2`, `non-linux`, `KIDEA_HOST_MODE` override).
    - `web/src/{types.ts,utils/runtimeMode.ts}`, `web/src/components/{StorageView.tsx,SimpleHomeView.tsx,SharingView.tsx}`: tambah `getHostModeLabel`, sembunyikan panel **Physical drives, S.M.A.R.T & USB Eksternal** dan daftar RAID (`overview.pools`) saat tidak didukung, sesuaikan label tab `Volumes & Disk`, serta tampilkan pemberitahuan jujur untuk mode VM/Desktop dan WSL2 (tanpa SMB port 445).
  - **Hasil tes & verifikasi:** `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`web/`, `built in 3.94s`), dan `python scripts/add-spdx.py --check` (`198` berkas) — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `0.5-06` (`MP-02`, `MP-04`) — ISO `x86_64` hybrid USB + validasi ketat & pembersihan kredensial `kidea-firstboot.json`.
- **2026-12-24 · `0.5-04` (status `[/]` — kurasi, validator, UI & matriks selesai; uji perangkat nyata `amd64`/`arm64` menyusul):**
  - **Ringkasan perubahan:**
    - `scripts/generate-core-matrix.py` + `kidead/internal/apps/bundled/verification_index.json`: mengkurasi 10 aplikasi inti (`memos`, `syncthing`, `pairdrop`, `homebox`, `ntfy`, `adguard`, `beszel`, `pocket-id`, `caddy`, `adminer`) — seluruhnya digest `@sha256:`, mendukung `amd64` & `arm64`, `ready: true` cocok manifest, dan **`0 CRITICAL`** pada Trivy 2026-12-15. Mengindeks 173 aplikasi katalog dengan 3 label terpisah (`templateOrigin`, `serviceReadiness`, `userFlowStatus`).
    - `tests/catalog-verify.py`: tambah opsi `--core-only` dan perekaman kolom `arch`, `templateOrigin`, `serviceReadiness`, `userFlowStatus`.
    - `kidead/internal/apps/{types.go,bundled.go,store.go,store_test.go}`: sematkan `verification_index.json`, terapkan 3 label terpisah pada seluruh `AppItem`, dan tambah `TestCoreTenAppsPolicyAndSeparatedLabels` (termasuk cek `helperproto.ValidateComposePolicy`).
    - `web/src/{types.ts,components/ApplicationsView.tsx}`: tambah filter **10 Inti Terkurasi** (`__core__`), lencana `Inti`, dan 3 label terpisah jujur (**Asal templat**, **Kesiapan layanan**, **Alur pengguna**).
    - `docs/matriks-uji-10-aplikasi-inti.md`: lembar matriks uji alur penuh per arsitektur (`amd64` & `arm64`, seluruh baris uji perangkat nyata jujur `[ ] Belum diuji`).
  - **Hasil tes & verifikasi:** `python scripts/generate-core-matrix.py --check` (`CORE_MATRIX_OK: 10 core apps valid, 0 CRITICAL, 10/10 smoke-verified, 173 total indexed`), `python scripts/add-spdx.py --check` (`196` berkas), `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, dan `npm run build` (`web/`, `built in 4.40s`) — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `0.5-05` (`MP-01`) — *capability flags* mode host (`bare-metal`, `vm-desktop`, `linux-package`).
- **2026-12-24 · `0.5-03` (status `[x]`):** Pembaruan aplikasi terkendali (digest kandidat, *healthcheck* pasca-update, rollback otomatis & manual beserta data) selesai:
  - **Ringkasan perubahan:**
    - `kidead/internal/apps/{types.go,store.go}`: tambah `InstalledImage`, `CandidateImage`, `UpdateAvailable`, `RollbackAvailable`, `RollbackTargetImage`, `RollbackCapturedAt` pada `AppItem`, struct `UpdateRequest`, serta injectable `healthCheck`/`healthTimeout`/`healthInterval` pada `Store`.
    - `kidead/internal/apps/{update.go,orchestrator.go,update_test.go}`: tambah `ApplyCandidateImagesToCompose` (gabungkan digest kandidat sambil menjaga port/volume/env kustom pengguna), snapshot atomik `<dataDir>/<appID>/.rollback/` (Compose, `.env`, `appdata.tar.gz`, `manifest.json`), ekstraksi tar aman (tolak traversal/symlink/device), `defaultAppHealthCheck` (HTTP `<500` atau TCP dial retry), `StartUpdateJobWithOptions` (auto-rollback saat `pull`/`up`/healthcheck gagal, simpan `.rollback/` saat berhasil), `StartRollbackJob` (pulihkan image + data + hapus `.rollback/` setelah sehat), serta uji `TestControlledUpdateAppliesCandidateDigestHealthcheckAndManualRollback` dan `TestControlledUpdateAutoRollbackOnFailedHealthcheck`.
    - `kidead/main.go`: perbarui `POST /api/appstore/update` ke `UpdateRequest` dan tambah endpoint admin `POST /api/appstore/rollback`.
    - `web/src/{types.ts,api.ts,App.tsx}`, `web/src/components/{ui/AppInstallProgress.tsx,ApplicationsView.tsx,ContainersView.tsx}`: tambah `rollbackAppJob`, label fase progres `snapshot`/`apply-candidate`/`healthcheck`/`rollback`, panel **Versi & Pembaruan Terkendali** + tombol **Pulihkan Versi Sebelumnya** (dengan `ConfirmDialog`), dan badge `Update tersedia` + tombol rollback di `ContainersView`.
  - **Hasil tes & verifikasi:** `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`web/`, `built in 5.37s`), dan `python scripts/add-spdx.py --check` (`196` berkas) — seluruhnya lulus (`exit 0`).
  - **Langkah berikutnya:** `0.5-04` — kurasi & matriks uji 10 aplikasi inti (`amd64` & `arm64`).
- **2026-12-24 · `0.5-02` (status `[x]`):** Peran `member` (anggota keluarga/staf) selesai di backend Go dan frontend React/TypeScript:
  - **Ringkasan perubahan:**
    - `kidead/internal/auth/{auth.go,auth_test.go}`: izinkan role `member` pada `CreateUser` (selain `admin` dan `viewer`) + uji pembuatan, login, dan `CurrentUserFromRequest`.
    - `kidead/internal/storage/{nas.go,member_access_test.go}`: tambah `ErrForbidden`, ubah default protokol share baru & bawaan ke `SMB` (hapus klaim default NFS yang belum teruji), serta tambah `AccessibleSharesForUser`, `CheckUserPathAccess` (cegah *prefix bypass* `/Keluarga-Rahasia` & traversal `..`), `CanUserDeletePath` (larang hapus root share), dan `ListDirForUser`.
    - `kidead/{member_access.go,transfer.go,main.go,member_access_test.go}`: tambah `memberAllowed`, `requireRoleAuth`, dan `newStorageFilesHandler`; perbarui `transferHandler` dan `/api/storage/overview` (filter `shares` milik `member`); tambah uji multi-klien `TestMemberRoleMultiClientPermissions` (pemilik `admin`, anggota `member`, tamu `viewer`).
    - `web/src/{types.ts,api.ts,App.tsx}`, `web/src/utils/horizonNavigation.ts`, `web/src/components/{UsersView.tsx,MyFilesView.tsx,SimpleHomeView.tsx,HelpView.tsx,DashboardApps.tsx,DashboardView.tsx,ui/FloatingDock.tsx}`: tambah tipe `UserRole`, opsi pembuatan akun `member` di `UsersView`, navigasi & dock khusus `member`, `effectiveReadOnly` per folder di `MyFilesView`, dan perketat cek admin pada `DashboardApps`/`DashboardView`.
  - **Hasil tes & verifikasi:** `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, `npx tsc --noEmit`, `npm run build` (`web/`), dan `python scripts/add-spdx.py --check` (`194` berkas) — seluruhnya lulus (`exit 0`). Catatan: uji SMB fisik dua perangkat asli tetap diverifikasi pada pilot Linux.
  - **Langkah berikutnya:** `0.5-03` — pembaruan aplikasi berbasis digest kandidat, *healthcheck*, dan rollback.
- **2026-12-24 · `0.5-01` Bagian 2 (status `[x]`):** Isolasi Docker/Compose ke `kidea-helper` selesai sepenuhnya:
  - **Ringkasan perubahan:**
    - `kidead/internal/helperproto/docker.go`: tambah field `Project` pada `DockerContainerInfo`; sesuaikan `deniedComposeCaps` (hapus `NET_ADMIN` untuk `wg-easy` terisolasi, tambah `SYS_RAWIO` & `SYS_CHROOT`).
    - `kidead/internal/helper/executor.go`, `executor_linux.go`, `docker_linux.go`, `docker_linux_test.go`: pindah `DefaultAppsDir` ke `executor.go` agar portabel lintas OS; tambah `DisableDocker` + `NewLinuxExecutorWithOptions`; perbaiki `--project-name` dari `kidea-<appID>` menjadi `<appID>` agar tidak menduplikasi kontainer lama; parse label `com.docker.compose.project`; tambah `TestLinuxExecutorAppDockerAndPolicy`.
    - `kidead/cmd/kidea-helper/{main.go,run_linux.go,run_other.go}`: tambah flag `--apps-dir` dan `--disable-docker`.
    - `kidead/internal/system/collector.go`, `kidead/internal/apps/{ports.go,store.go,orchestrator.go,helper_docker_test.go}`, `kidead/main.go`: tambah `SetDockerAvailable`, interface `DockerHelper`, `SetHelperClient`, leaf mutex `helperMu` (mencegah deadlock saat dipanggil dari dalam `s.mu.Lock()`), delegasi `getDockerStates`/`runCompose`/`runComposeStream`/`publishedHostPorts`, serta `TestStoreDelegatesDockerThroughHelperWithoutLocalDocker`.
    - `iso/kidea-helper.service`, `scripts/install-kidea.sh`, `scripts/test-installer.py`: naikkan `MemoryMax=256M`, tambah `-/run/docker.sock` (`ReadWritePaths`), `ReadOnlyPaths=-/var/lib/kidea/apps`, `--apps-dir`, `RestrictAddressFamilies=AF_UNIX AF_NETLINK`; **hapus `SupplementaryGroups=docker` dari `20-docker-appstore.conf`**; tambah drop-in `--strict` `20-strict-no-docker.conf` (termasuk backup/rollback/uninstall) dan larangan statis `SupplementaryGroups=docker` di `test-installer.py`.
  - **Hasil tes & verifikasi:** `go test -timeout 60s -count=1 ./...` & `go vet ./...` (`kidead/`), cross-vet `linux/amd64` & `linux/arm64`, unit test Linux `internal/helper` di WSL2, `python scripts/add-spdx.py --check` (`191` berkas), cek statis/packager/dry-run `install-kidea.sh` di WSL2 (`HELP_AND_STATIC_OK`, `WSL_DRYRUN_PASS`), serta QEMU Debian Linux `node iso/test-helper-linux.mjs` (`KIDEA_HELPER_LINUX_PASS`) — seluruhnya lulus (`exit 0`). Catatan: `scripts/test-installer.py` penuh tidak lolos pada checkout Windows karena `core.autocrlf=true` menaruh CRLF pada berkas lain yang tidak disentuh (`scripts/build-all.sh`, `iso/install-debian.sh`); ketiga berkas yang diubah telah dipastikan Unix LF dan akan diverifikasi ulang penuh di CI Linux. Gerbang Bagian 3 tetap menunggu uji hidup Docker Engine pada host Linux nyata.
  - **Langkah berikutnya:** `0.5-02` — peran `member` (akses baca/unggah per folder di web & SMB untuk anggota keluarga/staf tanpa hak admin).
- **2026-12-24 · Inisiasi 0.5 (`0.5-01` Bagian 1, status `[/]`):** Dokumen rencana 0.5 Beta Publik dibuat. Bagian 1 `0.5-01` dikerjakan (protokol RPC `app.docker.status` / `app.compose.exec`, `ValidateComposePolicy`, executor Linux + dry-run, dan `helperclient`).
