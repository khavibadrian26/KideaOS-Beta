# Kidea Desktop (`MP-09`, `MP-10`, `MP-12`)

Aplikasi host desktop lintas OS berbasis **Tauri v2 (Rust + TypeScript/React)** yang menjalankan image VM Linux KideaOS sebagai **server pribadi di PC/Mac**.

## Backend yang Didukung
| Platform | Backend | Target Image | SMB Port 445 |
|---|---|---|---|
| Windows 10/11 Pro, Enterprise, Edu (`MP-09`) | **Hyper-V** (Generation 2 UEFI + External Virtual Switch) | `vm-hyperv-amd64` / `vm-hyperv-arm64` | Ya, via IP LAN VM |
| Windows Home (`MP-12`) | **Mode Ringan WSL2** (`wsl --import` + `systemd=true` + `networkingMode=mirrored`) | `linux-package-amd64` / `arm64` | **Tidak** (akses browser/WebDAV) |
| macOS 13+ Apple Silicon (`MP-10`) | **Apple Virtualization.framework** via **Lima** (`vmType: vz`, Apache-2.0) | `vm-vz-arm64` | Ya bila `socket_vmnet` aktif |
| macOS 13+ Intel (`MP-12`) | **Lima** (`vmType: qemu`, HVF) | `vm-hyperv-amd64` | Ya bila `socket_vmnet` aktif |

## Pengujian Lokal
```bash
cd desktop && cargo test --workspace
cd desktop/ui && npm install && npx tsc --noEmit && npm run build
```
