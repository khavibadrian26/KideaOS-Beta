# Kidea Imager (`MP-07`)

Aplikasi desktop lintas OS (**Windows, macOS, Linux**) berbasis **Tauri v2 (Rust + TypeScript/React)** sesuai [ADR MP-06](../docs/adr-mp06-kidea-imager.md) untuk menulis image resmi KideaOS ke media boot eksternal/removable dengan 5 pagar pengaman anti-hapus disk sistem host.

## Struktur Modul
- `imager/core/` (`kidea-imager-core`): parser `images.json`, kebijakan pemblokiran disk sistem host (`DevicePolicy`), integrasi host nyata (`host.rs` — enumerasi disk Windows PowerShell / Linux `lsblk` / macOS `diskutil+plutil`, pengunduh HTTPS terverifikasi SHA-256, pembersihan nol `job.json`, dan elevasi sidecar UAC/`osascript`/`pkexec`), validator `kidea-firstboot.json` (selaras dengan `kidead/firstboot.go`), serta penulis raw + dekompresi `.xz` + verifikasi baca ulang `SHA-256`.
- `imager/writer-helper/` (`kidea-imager-writer`): binary sidecar minimal yang dijalankan hanya saat fase penulisan dengan re-probe perangkat otoritatif dari OS (*anti-TOCTOU* & anti-spoofing), dukungan `--probe-devices`, `--dry-run`, dan `--result-out <result.json>`.
- `imager/src-tauri/`: shell Tauri v2 (`kidea-imager`) beserta ikon RGBA/ICO/ICNS, `capabilities/default.json`, dan bundling `externalBin` untuk `kidea-imager-writer`.
- `imager/ui/`: antarmuka React + TypeScript Bahasa Indonesia yang terhubung langsung ke backend Tauri (memuat `images.json` resmi, memindai USB removable, ekspor `kidea-firstboot.json`, simulasi aman *dry-run*, serta konfirmasi ganda ketik `HAPUS`).

## Pengujian Lokal & Pemaketan Installer
```bash
# 1. Verifikasi ikon RGBA/ICO/ICNS Tauri:
python scripts/generate-tauri-icons.py --check

# 2. Uji unit inti Rust & helper writer (Windows GNU/MSVC, macOS, Linux):
cd imager && cargo test --workspace

# 3. Stage sidecar kidea-imager-writer untuk target host aktif:
python scripts/stage-tauri-sidecar.py --app imager

# 4. Smoke test enumerasi perangkat aman (disk sistem host tidak pernah muncul):
./imager/target/release/kidea-imager-writer --probe-devices

# 5. Uji typecheck & build UI:
cd imager/ui && npm ci && npx tsc --noEmit && npm run build
```

Workflow [`.github/workflows/imager.yml`](../.github/workflows/imager.yml) otomatis membangun installer siap unduh untuk 3 OS:
- **Windows:** `Kidea-Imager-<ver>-windows-x64-setup.exe` (NSIS) & `.msi` (WiX) + `.sha256`
- **macOS:** `Kidea-Imager-<ver>-macos-arm64.dmg` + `.sha256`
- **Linux:** `Kidea-Imager-<ver>-linux-amd64.deb` & `.AppImage` + `.sha256`

## Penandatanganan Kode
- **Windows:** Authenticode (OV/EV atau Azure Trusted Signing) saat rahasia penandatanganan dikonfigurasi di CI.
- **macOS:** Apple Developer ID + notarisasi `notarytool` saat rahasia Apple dikonfigurasi di CI.
- Sebelum sertifikat komersial tersedia, rilis mencantumkan `.sha256` dan peringatan jujur terkait SmartScreen/Gatekeeper (`xattr -cr` pada macOS).
