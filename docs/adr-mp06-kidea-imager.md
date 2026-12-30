# ADR MP-06 · Pemilihan Arsitektur Kidea Imager (Tauri v2 Rust vs Fork `rpi-imager`)

- **Tanggal:** 29 Desember 2026
- **Status:** Disetujui (`MP-06` selesai; selaras dengan keputusan arsitektur **Go + TypeScript/React + Rust/Tauri**)
- **Tiket:** `MP-06` (prasyarat langsung untuk `MP-07` Kidea Imager fase 2)
- **Referensi:** [Rencana Multi-Platform 0.5–0.7](rencana-multiplatform-0.5-0.7.md) · [Arsitektur](../ARCHITECTURE.md) · [Builder RPi 4/5](../images/arm64/rpi/README.md)

---

## 1. Konteks & Tujuan

KideaOS membutuhkan aplikasi desktop **Kidea Imager** (Windows `x64`/`arm64`, macOS universal, Linux AppImage/deb) untuk memudahkan pengguna rumahan dan teknisi memasang KideaOS ke media boot (USB flash drive, SSD USB, atau kartu microSD) bagi mini PC x86, Raspberry Pi 4/5, papan RK3588, server ARM64, dan kelak perangkat referensi KideaNAS.

Alur wajib Kidea Imager:
1. Memilih target perangkat & membaca daftar image dari `images.json` (GitHub Release).
2. Mengunduh image dengan verifikasi `SHA-256` *streaming* (termasuk verifikasi `extract_sha256` saat dekompresi `.img.xz`).
3. Menampilkan **hanya disk removable/eksternal** secara default dan **tidak pernah menawarkan disk sistem host**.
4. Menulis image secara raw ke media target melalui helper ber-elevasi, lalu **membaca ulang (read-back)** untuk memastikan integritas.
5. Menulis konfigurasi awal opsional `kidea-firstboot.json` (divalidasi sesuai skema ketat `kidead/firstboot.go`) ke partisi FAT `KIDEA-BOOT`.

Dua kandidat utama dievaluasi:
- **Opsi A:** Membangun **Kidea Imager** dengan **Tauri v2** (backend **Rust** + UI **TypeScript/React**).
- **Opsi B:** Melakukan *fork* terhadap **`raspberrypi/rpi-imager`** (C++ / Qt 6 / QML).

---

## 2. Matriks Perbandingan Teknis

| Kriteria | Opsi A · Tauri v2 (Rust + TypeScript/React) | Opsi B · Fork `rpi-imager` (C++ / Qt 6) |
|---|---|---|
| **Lisensi** | **Apache-2.0 / MIT** (Tauri, crate Rust, React, Tailwind). 100% selaras dengan lisensi **Apache-2.0** KideaOS tanpa kerumitan LGPL. | Kode `rpi-imager` berlisensi **Apache-2.0**, namun bergantung pada **Qt 6** (LGPLv3 / GPLv3 / komersial). Distribusi biner statis atau bundel installer perlu kehati-hatian kepatuhan LGPLv3 (*relinking*). |
| **Ukuran installer** | **~5–12 MB** (memakai WebView bawaan OS: WebView2 Windows, WKWebView macOS, WebKitGTK Linux). | **~25–50 MB** per platform karena membundel runtime Qt 6, QML, dan pustaka C++. |
| **Dukungan multi-target KideaOS** | Bebas dirancang untuk seluruh target KideaOS (`x86_64` ISO hybrid, RPi 4/5 `.img.xz`, RK3588, ARM64 ISO, dan profil KideaNAS di masa depan) dari satu `images.json`. | Arsitektur UI dan daftar perangkat terikat kuat pada ekosistem Raspberry Pi (`os_list`, `init_format` RPi OS); perlu modifikasi berat untuk ISO x86/RK3588 dan `kidea-firstboot.json`. |
| **Helper elevasi & keamanan disk** | Pemisahan bersih antara UI tak berhak istimewa dan binary kecil `kidea-imager-writer` (Rust) yang hanya menerima parameter tervalidasi. Logika blokir disk sistem dapat diuji unit lintas OS di crate murni. | Sudah memiliki implementasi penulisan disk matang di C++, namun menjaga sinkronisasi *upstream* sambil memodifikasi logika keamanan & *firstboot* KideaOS rawan konflik *merge*. |
| **Berbagi kode & UX dengan KideaOS** | Berbagi langsung stack **TypeScript + React + Tailwind v4**, aset `web/public/brand/*.webp`, gaya Bahasa Indonesia, dan pola desain yang sama dengan dashboard `web/` serta **Kidea Desktop** (`MP-09`/`MP-10`). | Memerlukan pemeliharaan stack terpisah (C++17/20, CMake, QML/Qt Quick) yang berbeda total dari stack KideaOS lainnya. |
| **Pipeline CI lintas OS** | Build otomatis lewat `cargo` + `tauri-action` di GitHub Actions (`windows-latest`, `macos-latest`, `ubuntu-latest`) dengan manajemen dependensi terpatok (`Cargo.lock`). | Memerlukan instalasi SDK Qt 6 per OS pada runner CI, waktu build lebih lama, dan konfigurasi CMake lintas OS lebih rapuh. |

---

## 3. Keputusan

**Dipilih: Opsi A — Tauri v2 (backend Rust + frontend TypeScript/React)** untuk **Kidea Imager (`MP-07`)**.

- **Fase 1 (`MP-05`) tetap dipertahankan:** berkas `rpi-imager-os-list.json` tetap diterbitkan di setiap rilis agar pengguna Raspberry Pi yang sudah memasang Raspberry Pi Imager resmi tetap dapat mem-flash KideaOS segera lewat `rpi-imager --repo <URL>`.
- **Fase 2 (`MP-07`) memakai Tauri v2 + Rust:** menyatukan stack aplikasi desktop KideaOS (baik **Kidea Imager** maupun **Kidea Desktop**) di atas fondasi yang sama: **Rust/Tauri + TypeScript/React**, sementara daemon NAS/server tetap **Go**.

---

## 4. Rancangan Keamanan & Arsitektur `imager/` (Acuan Implementasi `MP-07`)

### 4.1 Pemisahan Modul
1. **`imager/core` (crate Rust murni, bebas ketergantungan GUI):**
   - Parser & validator `images.json` (HTTPS wajib, SHA-256 64-hex, kecocokan arsitektur/papan).
   - **Kebijakan filter disk (`DevicePolicy`):** aturan deterministik yang menolak disk sistem host dan dapat diuji unit secara menyeluruh di Windows, macOS, dan Linux tanpa menyentuh perangkat fisik.
   - Generator & validator `kidea-firstboot.json` yang mematuhi kontrak validasi ketat identik dengan `kidead/firstboot.go` (hostname RFC 1123 bukan `localhost`, zona waktu IANA tanpa `..`, allowlist kunci SSH tanpa opsi perintah, Wi-Fi SSID/WPA/kode negara, batas 16 KiB).
   - *Streaming* pengunduh + dekompresor `.xz` + penghitung SHA-256 (unduhan & hasil ekstraksi).
2. **`imager/writer-helper` (binary Rust minimal ber-elevasi):**
   - Dijalankan hanya saat fase tulis dimulai, lewat mekanisme resmi OS:
     - **Windows:** elevasi UAC (`ShellExecuteW` / manifest `requireAdministrator`), buka `\\.\PhysicalDriveN`, kunci & *dismount* volume terkait (`FSCTL_LOCK_VOLUME`, `FSCTL_DISMOUNT_VOLUME`), bersihkan tabel partisi, tulis ber-buffer sejajar sektor, lalu baca ulang.
     - **macOS:** elevasi via `osascript` / privileged helper (`SMAppService` setelah penandatanganan), `diskutil unmountDisk`, tulis ke raw device `/dev/rdiskN`, lalu baca ulang.
     - **Linux:** elevasi via `pkexec` (Polkit policy) atau `sudo`, verifikasi `/sys/block/<dev>/removable` / transport USB, pastikan seluruh partisi tidak ter-mount, tulis dengan `O_EXCL` + `fsync`, lalu baca ulang.
3. **`imager/src-tauri` & `imager/ui`:**
   - Shell Tauri v2 yang menjembatani UI React/TypeScript Bahasa Indonesia dengan `imager/core` dan `imager/writer-helper`.
   - Tidak pernah menjalankan proses GUI utama sebagai root/Administrator.

### 4.2 Lima Pagar Pengaman Wajib (Anti-Hapus Disk Sistem)
1. **Daftar default hanya media removable/eksternal:** disk internal SATA/NVMe sistem, disk yang memuat mount root (`/`, `C:\`, `/System/Volumes/Data`), partisi EFI host, dan partisi swap/pagefile **selalu disaring keluar secara keras di backend Rust** (bukan sekadar disembunyikan di UI).
2. **Penolakan berlapis di `writer-helper`:** sebelum membuka handle tulis, `writer-helper` memeriksa ulang sendiri apakah target adalah disk sistem host (mencegah manipulasi IPC/TOCTOU).
3. **Pencocokan identitas media:** helper mencocokkan ID perangkat + ukuran byte tepat sebelum menulis agar pergantian nomor disk mendadak (*USB replug*) dibatalkan.
4. **Konfirmasi eksplisit ganda di UI:** tampilkan model, kapasitas, bus/jalur perangkat, dan peringatan penghapusan seluruh data sebelum memicu elevasi.
5. **Verifikasi baca ulang (read-back SHA-256):** setelah penulisan selesai dan *flush/sync*, baca kembali jumlah byte yang ditulis dari perangkat dan cocokkan SHA-256 dengan `extract_sha256` (atau `sha256` untuk ISO).

---

## 5. Penandatanganan Kode & Distribusi

- **Windows:** Authenticode (OV/EV atau Azure Trusted Signing) untuk menghilangkan blokir SmartScreen.
- **macOS:** Apple Developer ID Application + notarisasi `xcrun notarytool` + *stapling* agar Gatekeeper tidak memblokir.
- **Linux:** AppImage + paket `.deb` dengan `SHA256SUMS` (dan tanda tangan GPG/Cosign opsional).
- **Mitigasi pra-sertifikat:** selama anggaran sertifikat Windows/macOS belum disetujui (lihat **Pertanyaan Terbuka** di `rencana-multiplatform-0.5-0.7.md`), rilis pra-stabil wajib mendokumentasikan secara jujur peringatan SmartScreen/Gatekeeper serta cara memverifikasi `SHA256SUMS`.

---

## 6. Konsekuensi

- **Positif:** satu bahasa backend desktop (Rust) dan satu stack UI (TypeScript/React) untuk **Kidea Imager** dan **Kidea Desktop**, binary ramping, lisensi bersih Apache-2.0, serta pagar pengaman disk sistem dapat diuji unit secara ketat di CI.
- **Risiko yang diterima & mitigasinya:** penulisan raw disk lintas 3 OS harus diimplementasikan dan diuji cermat pada `imager/writer-helper` (dimitigasi dengan memisahkan logika validasi & *dry-run* ke `imager/core` yang diuji penuh di CI, lalu uji tulis USB fisik pada 3 OS di **Fase Uji Fisik Terpadu**).
