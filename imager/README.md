# Kidea Imager (`MP-07`)

Aplikasi desktop lintas OS (**Windows, macOS, Linux**) berbasis **Tauri v2 (Rust + TypeScript/React)** sesuai [ADR MP-06](../docs/adr-mp06-kidea-imager.md) untuk menulis image resmi KideaOS ke media boot eksternal/removable dengan 5 pagar pengaman anti-hapus disk sistem host.

## Struktur Modul
- `imager/core/` (`kidea-imager-core`): parser `images.json`, kebijakan pemblokiran disk sistem host (`DevicePolicy`), validator `kidea-firstboot.json` (selaras dengan `kidead/firstboot.go`), serta penulis raw + dekompresi `.xz` + verifikasi baca ulang `SHA-256`.
- `imager/writer-helper/` (`kidea-imager-writer`): binary helper minimal yang dijalankan hanya saat fase penulisan dengan validasi ulang identitas perangkat (*anti-TOCTOU*) dan mode `--dry-run`.
- `imager/src-tauri/`: shell Tauri v2 yang menjembatani UI tak berhak istimewa dengan `kidea-imager-core`.
- `imager/ui/`: antarmuka React + TypeScript Bahasa Indonesia dengan konfirmasi ganda sebelum menghapus media.

## Pengujian Lokal
```bash
# Uji unit inti Rust & helper writer (Windows GNU / macOS / Linux):
cd imager && cargo test --workspace

# Uji typecheck & build UI:
cd imager/ui && npm ci && npx tsc --noEmit && npm run build
```

## Penandatanganan Kode
- **Windows:** Authenticode (OV/EV atau Azure Trusted Signing) saat variabel rahasia penandatanganan dikonfigurasi pada CI.
- **macOS:** Apple Developer ID + notarisasi `notarytool` saat rahasia Apple dikonfigurasi pada CI.
- Sebelum sertifikat komersial tersedia, rilis mencantumkan `SHA256SUMS` dan peringatan jujur terkait SmartScreen/Gatekeeper.
