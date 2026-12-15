# KideaOS Linux Release Bundle (`dist-linux/`)

## Isi Paket
- `kidead` — Binary daemon Go statis untuk Linux x86_64 (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64`)
- `web/dist/` — Frontend produksi KideaOS (`React + Vite + Tailwind`)
- `test-kidea-linux.sh` — Skrip uji E2E otomatis untuk **5 skenario Docker Engine nyata** (Unix LF)
- `SHA256SUMS` — Checksum integritas SHA-256

## Cara Menjalankan di VM / Server Linux (dengan Docker Engine & Compose v2)

```bash
chmod +x kidead test-kidea-linux.sh
./test-kidea-linux.sh
```

Opsional:
- Override folder AppData uji: `KIDEA_APPDATA_DIR=/DATA/AppData ./test-kidea-linux.sh`
- Override aplikasi uji (default `uptime-kuma`): `KIDEA_E2E_APP=nginx-proxy ./test-kidea-linux.sh`
- Override port HTTP uji (default `18088`): `KIDEA_TEST_PORT=19088 ./test-kidea-linux.sh`
