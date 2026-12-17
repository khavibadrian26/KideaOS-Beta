# KideaOS Linux Release Bundle (`dist-linux/`)

## Isi Paket
- `kidea-os-linux-amd64.tar.gz` (+ `.sha256`) — Arsip rilis siap pasang untuk server/mini PC **Linux `amd64`** (`x86_64`)
- `kidea-os-linux-arm64.tar.gz` (+ `.sha256`) — Arsip rilis siap pasang untuk server/SBC **Linux `arm64`** (`aarch64`, mis. Raspberry Pi 4/5 & Armbian)
- `linux-amd64/kidead` & `linux-amd64/kidea-helper` — Binary statis `CGO_ENABLED=0` untuk `linux/amd64`
- `linux-arm64/kidead` & `linux-arm64/kidea-helper` — Binary statis `CGO_ENABLED=0` untuk `linux/arm64`
- `kidead`, `kidea-helper`, `web/dist/` — Salinan flat `linux/amd64` & frontend produksi untuk kompatibilitas peluncur WSL2 lokal
- `test-kidea-linux.sh` — Skrip uji E2E otomatis untuk **5 skenario Docker Engine nyata** (Unix LF)
- `SHA256SUMS` & `manifest.json` — Checksum integritas SHA-256 dan metadata build

## Cara Memasang di Server / SBC Linux

Menggunakan arsip rilis multi-arsitektur dengan [`scripts/install-kidea.sh`](../scripts/install-kidea.sh):

```bash
# Untuk PC / Server x86_64:
sha256sum -c kidea-os-linux-amd64.tar.gz.sha256
sudo bash ../scripts/install-kidea.sh --tarball ./kidea-os-linux-amd64.tar.gz

# Untuk ARM64 (Raspberry Pi 4/5 64-bit, Orange Pi, Armbian):
sha256sum -c kidea-os-linux-arm64.tar.gz.sha256
sudo bash ../scripts/install-kidea.sh --tarball ./kidea-os-linux-arm64.tar.gz
```

Lihat opsi lengkap (`--strict`, `--no-docker`, `--no-samba`, `--http`, `--dry-run`, `--uninstall`) di [docs/install-linux.md](../docs/install-linux.md).

## Cara Menjalankan Pengujian E2E Docker di VM Linux

```bash
chmod +x kidead test-kidea-linux.sh
./test-kidea-linux.sh
```

Opsional:
- Override folder AppData uji: `KIDEA_APPDATA_DIR=/DATA/AppData ./test-kidea-linux.sh`
- Override aplikasi uji (default `uptime-kuma`): `KIDEA_E2E_APP=nginx-proxy ./test-kidea-linux.sh`
- Override port HTTP uji (default `18088`): `KIDEA_TEST_PORT=19088 ./test-kidea-linux.sh`
