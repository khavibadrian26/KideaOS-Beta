# Image KideaOS ARM64 untuk Papan RK3588 (`Orange Pi 5` & `Radxa Rock 5B`)

Image siap boot ini dirancang untuk papan SBC berbasis Rockchip **RK3588 / RK3588S** (`arm64`), berbasis image minimal Debian 13 Trixie Armbian (*mainline kernel 6.18.65*) yang checksum SHA-256-nya dipatok di `boards.env`.

| Profil `--board` | Papan Target | Media Disarankan |
|---|---|---|
| `orangepi5` | Orange Pi 5 (RK3588S) | **SSD NVMe M.2** atau eMMC / SSD USB |
| `rock-5b` | Radxa Rock 5B (RK3588) | **SSD NVMe M.2** atau eMMC |

> **Rekomendasi media:** Untuk keandalan NAS, Docker, dan SQLite WAL, gunakan **SSD NVMe M.2** (boot SPI flash + NVMe) atau **eMMC** alih-alih kartu microSD.

---

## Cara Build Lokal (Linux)

```bash
# Dry-run validasi tanpa root:
bash images/arm64/rk3588/build-rk3588-image.sh --board orangepi5 --dry-run
bash images/arm64/rk3588/build-rk3588-image.sh --board rock-5b --dry-run

# Build penuh (memerlukan sudo di Linux):
sudo bash images/arm64/rk3588/build-rk3588-image.sh --board orangepi5
sudo bash images/arm64/rk3588/build-rk3588-image.sh --board rock-5b
```

## Transparansi Lisensi
- **Kode KideaOS & skrip builder ini:** **Apache-2.0**.
- **Image dasar Armbian & kernel Linux:** kerangka build Armbian berlisensi **GPL-2.0**, paket userspace Debian mengikuti lisensi *upstream* masing-masing (GPL/LGPL/MIT/BSD), dan firmware/bootloader vendor Rockchip mengikuti ketentuan distribusi Rockchip/upstream.
