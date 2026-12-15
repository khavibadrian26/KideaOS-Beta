# Kebijakan Logo Katalog Aplikasi — KIDEA OS

> **Status Dokumen:** Dokumentasi desain dan analisis risiko saja. **Belum ada perubahan kode atau implementasi** yang dijalankan pada tahap ini (`tahap-0-rekayasa`).

---

## 1. Kondisi Saat Ini di Repositori

Berdasarkan implementasi aktual di kode:

- **Aset Ter-embed (`kidead/internal/apps/bundled.go` & `kidead/internal/apps/bundled/`):**
  - Direktori `kidead/internal/apps/bundled/` memuat **156 berkas ikon/logo** aplikasi pihak ketiga ditambah `catalog.json` (**143 aplikasi** terdefinisi di `apps`; total ukuran aset ter-embed sekitar **2,18 MB**).
  - Seluruh direktori tersebut di-embed ke dalam binary `kidead` melalui direktif `//go:embed bundled/*` (`kidead/internal/apps/bundled.go`).
  - Endpoint `ServeIcon` melayani berkas di jalur `/catalog-icons/*` (`.svg`, `.png`, `.ico`) dengan header keamanan `X-Content-Type-Options: nosniff` dan `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox`.
- **Registri Sumber (`catalog/sources.json`):**
  - Menyimpan **153 entri** rujukan situs resmi, URL sumber logo, dan rujukan rilis untuk aplikasi katalog.
- **Komponen UI (`web/src/components/ui/AppBrandIcon.tsx`):**
  - Merender gambar dari `iconUrl` (`/catalog-icons/...`) dan menyediakan fallback SVG/ikon per `appId` bila `iconUrl` gagal dimuat.

---

## 2. Ringkasan Risiko

Meng-embed dan mendistribusikan ulang logo penerbit pihak ketiga secara langsung di dalam repositori Git, binary `kidead`, serta image ISO menimbulkan beberapa risiko:

1. **Risiko Merek Dagang (*Trademark*) dan Hak Cipta Aset Visual:**
   - Lisensi open-source kode sumber aplikasi (seperti MIT, Apache-2.0, atau GPL) **umumnya tidak mencakup** izin redistribusi bebas atas logo, ikon merek, atau aset identitas komersial penerbit (terutama untuk distribusi komersial, kemasan NAS/hardware siap pakai, maupun ISO publik).
   - Sebagian proyek mensyaratkan izin tertulis atau membatasi modifikasi serta penggabungan logo dengan merek produk lain (lihat juga `TRADEMARKS.md` Bagian 3 dan `THIRD_PARTY_NOTICES.md` Bagian 4).
2. **Pembengkakan Repositori dan Artefak Build:**
   - Penambahan ratusan ikon PNG/SVG ke `//go:embed` meningkatkan ukuran binary `kidead`, tarball Debian, dan image ISO setiap kali ada rilis baru.
3. **Pembaruan Logo yang Tertinggal:**
   - Logo yang ter-embed statis cepat menjadi usang saat proyek hulu melakukan *rebranding* dan memaksa pembaruan binary `kidead` hanya untuk mengganti ikon.

---

## 3. Perbandingan Opsi Penanganan (Tanpa Implementasi Sekarang)

Berikut dua opsi arsitektur untuk menggantikan pola embed statis di masa mendatang:

### Opsi A — Fetch Saat Dibutuhkan dengan Cache Lokal (*On-Demand Fetch + Local Cache*)

- **Cara Kerja:**
  - `catalog.json` tidak lagi meng-embed berkas PNG/SVG pihak ketiga ke dalam repositori maupun binary `kidead`; hanya menyimpan metadata aplikasi dan `iconUrl` resmi yang terverifikasi (atau di-resolve saat administrator membuka App Store).
  - Saat UI meminta ikon aplikasi, `kidead` (atau mekanisme sinkronisasi katalog) mengunduh aset ikon dari URL resmi dan menyimpannya ke cache disk lokal (mis. `/var/lib/kidea/cache/icons/` atau subdirektori di `AppData`), lalu menyajikan ulang dari cache agar halaman tetap cepat dan bekerja saat koneksi tidak stabil.
  - Jika perangkat beroperasi 100% *air-gapped* / offline sebelum ikon ter-cache, UI otomatis jatuh ke ikon inisial/kategori generik.
- **Persyaratan Keamanan Wajib jika Dipilih:**
  - **Allowlist URL Ketat & Anti-SSRF:** hanya izinkan unduhan dari daftar URL/host HTTPS resmi yang terkurasi di `catalog/sources.json`, blokir pengalihan HTTP ke IP privat/loopback/link-local (`127.0.0.0/8`, `10.0.0.0/8`, `169.254.0.0/16`, dll.).
  - **Batas Ukuran & Validasi MIME:** batasi ukuran file (mis. maks 256 KiB), validasi *magic bytes*/Content-Type, dan pertahankan header `Content-Security-Policy: ... sandbox` + `X-Content-Type-Options: nosniff` untuk SVG.
  - **Integritas & Privasi:** jangan membocorkan telemetri pengguna/hostname ke server penerbit saat mengunduh ikon; lakukan fetch terpusat melalui daemon server, bukan langsung dari browser admin ke banyak domain eksternal.
- **Kelebihan:**
  - Repositori Git dan binary `kidead` tidak lagi membawa serta mendistribusikan ulang file logo pihak ketiga.
  - Pengguna tetap melihat identitas visual aplikasi yang familiar ketika NAS terhubung ke internet (sekali unduh, tersimpan lokal).
- **Kekurangan:**
  - Pada instalasi offline total sejak awal, ikon asli tidak tersedia tanpa paket aset tambahan.
  - Membutuhkan kode *fetcher*, cache invalidation, proteksi SSRF, dan penanganan URL upstream yang mati/berubah (*link rot*).

### Opsi B — Ikon Generik dengan Nama Aplikasi

- **Cara Kerja:**
  - Menghapus seluruh aset logo pihak ketiga (`kidead/internal/apps/bundled/*.png|svg|ico` dan inline brand SVG di `AppBrandIcon.tsx`).
  - Menampilkan **ikon kategori generik** (mis. menggunakan set ikon garis `lucide-react` berlisensi ISC yang sudah dipakai oleh `web/`) atau **badge monogram 1–2 huruf dengan warna netral/konsisten per kategori**, dipasangkan dengan **nama resmi aplikasi** dalam teks biasa (penggunaan nominatif deskriptif).
- **Kelebihan:**
  - **Menghilangkan risiko redistribusi aset logo/hak cipta visual secara tuntas** pada repositori, binary, dan ISO, baik untuk rilis open-source maupun produk NAS komersial.
  - **100% offline-ready** tanpa ketergantungan jaringan eksternal, tanpa risiko SSRF atau SVG pihak ketiga, dan tanpa pemeliharaan URL gambar upstream.
  - Binary `kidead` menyusut signifikan (~2,1 MB berkurang) dan konsistensi visual antarmuka KIDEA tetap terjaga.
- **Kekurangan:**
  - Pengguna pemula yang mengandalkan pengenalan visual logo merek aplikasi (seperti logo Jellyfin, Nextcloud, atau Pi-hole) mungkin membutuhkan waktu sedikit lebih lama untuk memindai daftar App Store dibanding jika memakai logo asli.

---

## 4. Ringkasan Perbandingan

| Aspek | Kondisi Saat Ini (`//go:embed`) | Opsi A: Fetch + Cache Lokal | Opsi B: Ikon Generik + Nama |
|---|---|---|---|
| Risiko redistribusi file logo di repo/ISO | Tinggi (semua ikon di-embed) | Rendah–Sedang (tidak dibundel di rilis, tetapi tetap di-cache oleh node) | **Sangat Rendah / Nol** |
| Pengenalan visual untuk pemula | Tinggi | Tinggi (bila online saat awal) | Sedang (berbasis nama + kategori) |
| Kinerja saat 100% offline (*air-gapped*) | Lengkap | Butuh fallback generik bila belum ter-cache | **Lengkap secara bawaan** |
| Ukuran binary `kidead` | +~2,1 MB | Minimal | **Minimal** |
| Kompleksitas implementasi & keamanan | Sederhana (sudah ada CSP sandbox) | Perlu SSRF guard, allowlist, & TTL cache | **Sederhana (komponen UI saja)** |

---

## 5. Status & Tindak Lanjut

Implementasi belum diubah pada tahap ini. Pemilihan antara **Opsi A**, **Opsi B**, atau pendekatan bertahap (misalnya Opsi B sebagai default aman di binary + Opsi A opsional jika pengguna mengaktifkan pengunduhan metadata online) menunggu keputusan pemilik proyek.
