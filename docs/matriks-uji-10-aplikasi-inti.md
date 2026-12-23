# Matriks Uji 10 Aplikasi Inti KideaOS (`amd64` & `arm64`)

- **Tanggal kurasi:** 24 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Indeks verifikasi:** [`kidead/internal/apps/bundled/verification_index.json`](../kidead/internal/apps/bundled/verification_index.json)
- **Validator & generator:** [`scripts/generate-core-matrix.py`](../scripts/generate-core-matrix.py)
- **Referensi rencana:** [Rencana 0.5 Beta Publik](rencana-0.5-beta-publik.md) (`0.5-04`)

---

## 1. Definisi Tiga Label Terpisah

Setiap aplikasi pada API `/api/apps` dan antarmuka Kidea App Store menampilkan **tiga label independen** agar pengguna dan teknisi tidak mencampuradukkan asal templat dengan bukti uji:

1. **Asal templat (`templateOrigin`):**
   - `kidea-curated` — Kurasi Kidea (`bundled/catalog.json`, seluruhnya di-pin ke digest `@sha256:`).
   - `builtin` — Bawaan kode Go (`defaultCatalog`).
   - `custom` — Compose kustom yang dibuat pengguna.
2. **Kesiapan layanan (`serviceReadiness`):**
   - `verified-smoke` — Laporan di `catalog/reports/<id>.json` ada, `ready: true`, hash `manifest` cocok dengan SHA-256 `composeYaml`, dan `image` cocok persis.
   - `unverified` — Belum ada laporan smoke yang cocok untuk digest & manifest saat ini.
3. **Alur pengguna (`userFlowStatus`):**
   - `verified` — Telah lulus pasang, pakai & tulis data, reboot, update, rollback, serta verifikasi data pada perangkat `amd64` **dan** `arm64` nyata.
   - `pending-e2e` — Menunggu pelaksanaan uji alur penuh di perangkat nyata.

---

## 2. Daftar 10 Aplikasi Inti Terkurasi

Kriteria seleksi: mendukung `amd64` & `arm64`, image di-pin digest `@sha256:`, lolos kebijakan keamanan `helperproto.ValidateComposePolicy`, `ready: true` pada smoke test yang cocok manifest, ringan (`~128 MB` estimasi RAM), dan **`0 CRITICAL`** pada pemindaian Trivy 15 Desember 2026.

| # | ID | Nama | Kategori | Image Digest (`@sha256:`) | Arsitektur | Smoke HTTP | Trivy (`CRIT / HIGH`) | Tanggal Scan |
|---|---|---|---|---|---|---|---|---|
| 1 | `memos` | Memos | Produktivitas | `neosmemo/memos:26.11.3@sha256:544d36b5f2a0747addb16e320bd601fddf626e29d71ddcbd371c3443c2636274` | `amd64`, `arm64` | `200` | `0 / 1` | 2026-12-15 |
| 2 | `syncthing` | Syncthing | Storage | `syncthing/syncthing:2.2.0@sha256:49a99e4b6c1304ecd7b726a0fc04c6481a51aa47b5b1cecfb7b595f2ef4f9078` | `amd64`, `arm64` | `200` | `0 / 1` | 2026-12-15 |
| 3 | `pairdrop` | PairDrop | Storage | `ghcr.io/schlagmichdoch/pairdrop:v1.11.3@sha256:14f2f9da12c7c26708b0077ca1c425a2bef799c333408baf0540ca4d7a9f0205` | `amd64`, `arm64` | `200` | `0 / 7` | 2026-12-15 |
| 4 | `homebox` | Homebox | Produktivitas | `ghcr.io/sysadminsmedia/homebox:0.27.1@sha256:9d0b64776c694f018c0ca06faf52105a33ca376024f46bb58e6ab0e2b728bb61` | `amd64`, `arm64` | `200` | `0 / 5` | 2026-12-15 |
| 5 | `ntfy` | ntfy | Jaringan | `binwiederhier/ntfy:v2.38.4@sha256:921f9adcb8687d2e72904519b572f7dafdcba51fc37984d0df5466c88ec15559` | `amd64`, `arm64` | `200` | `0 / 0` | 2026-12-15 |
| 6 | `adguard` | AdGuard Home | Jaringan | `adguard/adguardhome:v1.0.2@sha256:bf07bd1fcdc47c4b5878897442d77ff8ed103de9cbe65c6b1d868829bf86d152` | `amd64`, `arm64` | `302` | `0 / 3` | 2026-12-15 |
| 7 | `beszel` | Beszel | Monitoring | `henrygd/beszel:0.21.2@sha256:b0be90bd4aee2993fde763032a5098ce4386fba43cfe5031ec017b8d9e8c97a2` | `amd64`, `arm64` | `200` | `0 / 0` | 2026-12-15 |
| 8 | `pocket-id` | Pocket ID | Identitas | `ghcr.io/pocket-id/pocket-id:v3.1.0@sha256:89d9e93bd17d938421e803efa8b36053586718e261dcb4417be010abb823d958` | `amd64`, `arm64` | `302` | `0 / 0` | 2026-12-15 |
| 9 | `caddy` | Caddy | Web | `caddy:2.11.9@sha256:ba5419d52b77fc3e52d78418342ed27f009d9d36dbae790d12a5dfbbde1b4ab7` | `amd64`, `arm64` | `200` | `0 / 6` | 2026-12-15 |
| 10 | `adminer` | Adminer | Database | `adminer:6.3.2@sha256:e015fdd6b4fbe785851f034c5fa1455faa44cfea66904580cc101a9a24b918e1` | `amd64`, `arm64` | `200` | `0 / 0` | 2026-12-15 |

> Catatan keamanan: temuan `HIGH` di atas perlu ditinjau kontekstual per pemindaian ulang berkala sebelum promosi 1.0 Stabil. Seluruh 10 aplikasi inti saat ini mencatat **`0 CRITICAL`**.

---

## 3. Matriks Uji Alur Pengguna Per Arsitektur (Perangkat Nyata)

### 3A. Host `amd64` (mini PC x86_64 Debian 13)

| ID | Pasang | Pakai & Tulis Data | Reboot | Update | Rollback | Verifikasi Data | Hasil |
|---|---|---|---|---|---|---|---|
| `memos` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `syncthing` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `pairdrop` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `homebox` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `ntfy` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `adguard` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `beszel` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `pocket-id` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `caddy` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `adminer` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |

### 3B. Host `arm64` (Raspberry Pi 4/5 / SBC ARM64)

| ID | Pasang | Pakai & Tulis Data | Reboot | Update | Rollback | Verifikasi Data | Hasil |
|---|---|---|---|---|---|---|---|
| `memos` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `syncthing` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `pairdrop` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `homebox` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `ntfy` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `adguard` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `beszel` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `pocket-id` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `caddy` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |
| `adminer` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | `[ ]` | Belum diuji |

---

## 4. Perintah Uji & Sinkronisasi Indeks

Jalankan pada host Linux yang memiliki Docker Engine dan Trivy lokal:

```bash
# Smoke test & pemindaian Trivy khusus 10 aplikasi inti
python3 tests/catalog-verify.py /path/ke/trivy-root --core-only

# Regenerasi & validasi indeks tersemat
python3 scripts/generate-core-matrix.py
python3 scripts/generate-core-matrix.py --check
```
