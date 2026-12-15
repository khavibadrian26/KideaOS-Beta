# Panduan Kontribusi — KIDEA OS

Terima kasih telah tertarik berkontribusi pada proyek **KIDEA OS** (`KIDEA Server` dan `KIDEA Control`).

## 1. Lisensi Kontribusi (Inbound = Outbound)

- Proyek ini mengadopsi **Apache License 2.0** (lihat [LICENSE](LICENSE) dan [NOTICE](NOTICE)).
- **Tanpa CLA:** Anda tidak perlu menandatangani *Contributor License Agreement* terpisah.
- Sesuai **Klausul 5 (*Submission of Contributions*)** pada Apache License 2.0, setiap kontribusi (Pull Request, patch, kode, atau dokumentasi) yang Anda kirimkan ke repositori ini secara otomatis dilisensikan di bawah **Apache-2.0** oleh Anda kepada pemilik proyek dan penerima berikutnya.
- Pastikan Anda berhak mengirimkan kode tersebut dan tidak memasukkan potongan kode dari proyek lain dengan lisensi yang tidak kompatibel (misalnya GPL/AGPL tanpa persetujuan arsitektur terpisah).

## 2. Merek Dagang

Kontribusi kode di bawah Apache-2.0 tidak memberikan hak penggunaan atas nama **KIDEA**, **KIDEA OS**, **KIDEA Control**, maupun logo proyek. Detail kebijakan merek tersedia di [TRADEMARKS.md](TRADEMARKS.md).

## 3. Alur Pull Request

1. **Buat cabang baru** dari `main` dengan nama yang deskriptif (contoh: `fix/storage-quota-check` atau `docs/update-iso-guide`).
2. **Jaga commit tetap kecil dan fokus** per satu topik perubahan.
3. **Header SPDX untuk berkas baru:** Untuk berkas sumber Go (`kidead/**/*.go`) atau TypeScript/TSX (`web/src/**/*.{ts,tsx}`), jalankan skrip berikut agar header `// SPDX-License-Identifier: Apache-2.0` terpasang konsisten:
   ```bash
   python scripts/add-spdx.py
   ```
4. **Jalankan seluruh pemeriksaan lokal sebelum membuka PR:**
   - Windows (PowerShell):
     ```powershell
     .\scripts\dev-check.ps1
     ```
   - Linux / macOS:
     ```bash
     bash scripts/dev-check.sh
     ```
   - Pastikan pemeriksaan SPDX juga lolos:
     ```bash
     python scripts/add-spdx.py --check
     ```
5. **Jangan menyertakan data sensitif atau artefak build:** Pastikan berkas data uji (`kidea-data/`, `kidea-preview-data/`), rahasia (`users.json`, `*.key`, `.env`), `node_modules/`, maupun biner hasil build (`dist-linux/`, `*.iso`) tidak ikut ter-commit.
6. **Buka Pull Request** ke `main` dengan menyertakan:
   - Ringkasan masalah/perubahan dan alasan desainnya.
   - Daftar berkas utama yang berubah.
   - Langkah pengujian manual serta hasil pemeriksaan `dev-check` yang sudah dijalankan.
