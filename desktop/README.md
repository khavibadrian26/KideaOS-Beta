# Kidea Desktop (`MP-09`, `MP-10`, `MP-12`)

Aplikasi host desktop lintas OS berbasis **Tauri v2 (Rust + TypeScript/React)** yang menjalankan image VM Linux KideaOS sebagai **server pribadi di PC/Mac**.

## Backend yang Didukung
| Platform | Backend | Target Image | SMB Port 445 |
|---|---|---|---|
| Windows 10/11 Pro, Enterprise, Edu (`MP-09`) | **Hyper-V** (Generation 2 UEFI + External Virtual Switch) | `vm-hyperv-amd64` / `vm-hyperv-arm64` | Ya, via IP LAN VM |
| Windows Home (`MP-12`) | **Mode Ringan WSL2** (`wsl --import` + `systemd=true` + `networkingMode=mirrored`) | `linux-package-amd64` / `arm64` | **Tidak** (akses browser/WebDAV) |
| macOS 13+ Apple Silicon (`MP-10`) | **Apple Virtualization.framework** via **Lima** (`vmType: vz`, Apache-2.0) | `vm-vz-arm64` | Ya bila `socket_vmnet` aktif |
| macOS 13+ Intel (`MP-12`) | **Lima** (`vmType: qemu`, HVF) | `vm-hyperv-amd64` | Ya bila `socket_vmnet` aktif |

## Struktur Modul
- `desktop/core/` (`kidea-desktop-core`): deteksi backend host nyata (`host.rs` — Hyper-V `vmms`/`Get-VM`, switch eksternal, WSL2 UTF-16LE/UTF-8, Lima/`socket_vmnet`), pengunduh & dekompresi `.vhdx.xz` terverifikasi SHA-256, eksekusi lifecycle *start/stop/backup*, validasi URL dashboard, serta penyimpanan state atomik.
- `desktop/cli/` (`kidea-desktop-ctl`): binary sidecar CLI (`--probe`, `--status`, `--switches`, `--start [--dry-run]`, `--stop [--dry-run]`, `--backup [--dry-run]`).
- `desktop/src-tauri/`: shell Tauri v2 (`kidea-desktop`) beserta ikon RGBA/ICO/ICNS, `capabilities/default.json`, dan bundling `externalBin` untuk `kidea-desktop-ctl`.
- `desktop/ui/`: antarmuka React + TypeScript Bahasa Indonesia yang terhubung langsung ke backend Tauri (deteksi host otomatis, pemilih External Switch Hyper-V, simulasi rencana *dry-run*, nyalakan/hentikan/cadangkan VM, dan pembukaan dashboard).

## Pengujian Lokal & Pemaketan Installer
```bash
python scripts/generate-tauri-icons.py --check
cd desktop && cargo test --workspace
python scripts/stage-tauri-sidecar.py --app desktop
./desktop/target/release/kidea-desktop-ctl --probe
./desktop/target/release/kidea-desktop-ctl --status
cd desktop/ui && npm ci && npx tsc --noEmit && npm run build
```

Workflow [`.github/workflows/desktop.yml`](../.github/workflows/desktop.yml) otomatis membangun installer siap unduh untuk 3 OS:
- **Windows:** `Kidea-Desktop-<ver>-windows-x64-setup.exe` (NSIS) & `.msi` (WiX) + `.sha256`
- **macOS:** `Kidea-Desktop-<ver>-macos-arm64.dmg` + `.sha256`
- **Linux:** `Kidea-Desktop-<ver>-linux-amd64.deb` & `.AppImage` + `.sha256`
