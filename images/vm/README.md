# Image VM KideaOS (Hyper-V Windows & Apple Virtualization.framework macOS)

Direktori ini membangun image appliance VM Linux Debian 13 (Trixie) siap boot untuk **Kidea Desktop** (`MP-09` & `MP-10`):

| Target | Format | Arsitektur | Hypervisor |
|---|---|---|---|
| `hyperv-amd64` | `.vhdx.xz` (VHDX dinamis, Generation 2 UEFI) | `amd64` | Windows 10/11 Pro/Enterprise/Edu Hyper-V |
| `hyperv-arm64` | `.vhdx.xz` (VHDX dinamis, Generation 2 UEFI) | `arm64` | Windows 11 ARM64 Pro Hyper-V |
| `vz-arm64` | `.img.xz` (raw GPT UEFI) | `arm64` | macOS 13+ Apple Silicon (Virtualization.framework / Lima) |

> **Posisi produk mode VM:** Image ini diposisikan sebagai **server pribadi di PC**, bukan pengganti NAS 24/7. Saat PC/Mac tidur atau dimatikan, layanan KideaOS ikut berhenti. Unit `kidead.service` di dalam image VM menyetel `KIDEA_HOST_MODE=vm-desktop` sehingga UI secara jujur menyembunyikan panel S.M.A.R.T., RAID, dan passthrough USB fisik.

---

## Catatan Jaringan & Port 445 (SMB)

- **Windows Hyper-V:** Sambungkan VM ke **External Virtual Switch** agar VM memperoleh alamat IP LAN tersendiri. Dengan begitu, SMB KideaOS dapat diakses di port 445 pada IP VM tanpa bentrok dengan layanan SMB bawaan Windows host.
- **macOS Apple Silicon:** Gunakan jaringan *bridged* (atau `socket_vmnet` via Lima) untuk akses LAN langsung, atau *port forwarding* untuk akses web (`https://localhost:8088`).

---

## Menjalankan Build Lokal (Linux)

```bash
# Dry-run validasi tanpa root:
bash images/vm/build-vm-image.sh --target hyperv-amd64 --dry-run
bash images/vm/build-vm-image.sh --target hyperv-arm64 --dry-run
bash images/vm/build-vm-image.sh --target vz-arm64 --dry-run

# Build penuh (memerlukan sudo + qemu-utils di Linux):
sudo bash images/vm/build-vm-image.sh --target hyperv-amd64
sudo bash images/vm/build-vm-image.sh --target vz-arm64
```
