# THIRD-PARTY NOTICES — KIDEA OS

Dokumen ini dihasilkan otomatis oleh `scripts/generate-notices.py` sebagai inventaris komponen pihak ketiga beserta status **kompatibilitasnya terhadap lisensi proyek Apache-2.0** (Hak Cipta © 2026 Mhd. Khavi Badrian).
Modul atau paket yang lisensinya belum dapat diverifikasi dari berkas lisensi lokal/lockfile ditandai secara eksplisit sebagai **`TIDAK PASTI`**.

## Ringkasan Kompatibilitas Apache-2.0

| Lapisan Dependensi | Total | Kompatibel Penuh | Kompatibel (Dengan Catatan) | TIDAK KOMPATIBEL | TIDAK PASTI |
|---|---:|---:|---:|---:|---:|
| Backend Go (`kidead/`) | 15 | 15 | 0 | 0 | 0 |
| Frontend npm (`web/`) | 163 | 149 | 14 | 0 | 0 |

> **Catatan Upstream `NOTICE`:** Modul Go berlisensi Apache-2.0 (`github.com/tetratelabs/wazero` — Copyright 2020-2023 wazero authors, dan `gopkg.in/yaml.v3` — Copyright 2011-2016 Canonical Ltd.) membawa berkas `NOTICE` upstream yang wajib dipertahankan pemberitahuannya saat redistribusi biner/sumber sesuai Klausul 4(d) Apache-2.0.

---

## 1. Dependensi Backend Go (`kidead/go.mod` & `go list -m all`)

Total modul terdeteksi oleh `go list -m all`: **15** (`0` berstatus `TIDAK PASTI`).

| Modul Go | Versi | Status `go.mod` | Lisensi | Kompatibilitas Apache-2.0 | Sumber Verifikasi |
|---|---|---|---|---|---|
| `github.com/ncruces/go-sqlite3` | `v0.25.2` | direct | **MIT** | Kompatibel | `LICENSE` |
| `github.com/skip2/go-qrcode` | `v0.0.0-20200617195104-da1b6568686e` | direct | **MIT** | Kompatibel | `LICENSE` |
| `golang.org/x/sys` | `v0.33.0` | direct | **BSD-3-Clause** | Kompatibel | `LICENSE` |
| `github.com/dchest/siphash` | `v1.2.3` | indirect / transitif | **CC0-1.0** | Kompatibel | `LICENSE` |
| `github.com/google/uuid` | `v1.6.0` | indirect / transitif | **BSD-3-Clause** | Kompatibel | `LICENSE` |
| `github.com/ncruces/julianday` | `v1.0.0` | indirect / transitif | **MIT** | Kompatibel | `LICENSE` |
| `github.com/ncruces/sort` | `v0.1.5` | indirect / transitif | **MIT-0** | Kompatibel | `LICENSE` |
| `github.com/psanford/httpreadat` | `v0.1.0` | indirect / transitif | **MIT** | Kompatibel | `LICENSE` |
| `github.com/tetratelabs/wazero` | `v1.9.0` | indirect / transitif | **Apache-2.0** | Kompatibel | `LICENSE + NOTICE` |
| `golang.org/x/crypto` | `v0.38.0` | indirect / transitif | **BSD-3-Clause** | Kompatibel | `LICENSE` |
| `golang.org/x/sync` | `v0.14.0` | indirect / transitif | **BSD-3-Clause** | Kompatibel | `LICENSE` |
| `golang.org/x/text` | `v0.25.0` | indirect / transitif | **BSD-3-Clause** | Kompatibel | `LICENSE` |
| `gopkg.in/check.v1` | `v0.0.0-20161208181325-20d25e280405` | indirect / transitif | **BSD-2-Clause** | Kompatibel | `LICENSE` |
| `gopkg.in/yaml.v3` | `v3.0.1` | indirect / transitif | **MIT AND Apache-2.0** | Kompatibel | `LICENSE + NOTICE` |
| `lukechampine.com/adiantum` | `v1.1.1` | indirect / transitif | **MIT** | Kompatibel | `LICENSE` |

---

## 2. Dependensi Frontend npm (`web/package.json` & `web/package-lock.json`)

- Total paket npm di `web/package-lock.json`: **163** (`0` berstatus `TIDAK PASTI`).
- Ringkasan distribusi lisensi npm: `MIT` (137), `MPL-2.0` (12), `ISC` (6), `Apache-2.0` (3), `0BSD` (1), `BSD-3-Clause` (1), `BlueOak-1.0.0` (1), `CC-BY-4.0` (1), `OFL-1.1` (1)

### 2.1 Dependensi Langsung (`dependencies` & `devDependencies`)

| Paket npm | Versi Terkunci | Kategori | Lisensi SPDX | Kompatibilitas Apache-2.0 |
|---|---|---|---|---|
| `@fontsource/roboto` | `5.3.1` | dependencies | **OFL-1.1** | Kompatibel (Catatan: lisensi font; boleh dibundel sebagai web font, tidak boleh menjual font terpisah) |
| `@tailwindcss/vite` | `4.3.5` | devDependencies | **MIT** | Kompatibel |
| `@types/react` | `18.3.32` | devDependencies | **MIT** | Kompatibel |
| `@types/react-dom` | `18.3.7` | devDependencies | **MIT** | Kompatibel |
| `@vitejs/plugin-react` | `4.7.0` | devDependencies | **MIT** | Kompatibel |
| `lucide-react` | `0.469.0` | dependencies | **ISC** | Kompatibel |
| `react` | `18.3.1` | dependencies | **MIT** | Kompatibel |
| `react-dom` | `18.3.1` | dependencies | **MIT** | Kompatibel |
| `tailwindcss` | `4.3.5` | devDependencies | **MIT** | Kompatibel |
| `typescript` | `5.9.3` | devDependencies | **Apache-2.0** | Kompatibel |
| `vite` | `6.4.6` | devDependencies | **MIT** | Kompatibel |

### 2.2 Seluruh Paket npm Terkunci (`web/package-lock.json`)

<details>
<summary>Lihat daftar lengkap 163 paket npm beserta lisensi dan kompatibilitas Apache-2.0</summary>

| Paket npm | Versi | Lingkup | Lisensi SPDX | Kompatibilitas Apache-2.0 |
|---|---|---|---|---|
| `@fontsource/roboto` | `5.3.1` | dependencies | OFL-1.1 | Kompatibel (Catatan: lisensi font; boleh dibundel sebagai web font, tidak boleh menjual font terpisah) |
| `@tailwindcss/vite` | `4.3.5` | devDependencies | MIT | Kompatibel |
| `@types/react` | `18.3.32` | devDependencies | MIT | Kompatibel |
| `@types/react-dom` | `18.3.7` | devDependencies | MIT | Kompatibel |
| `@vitejs/plugin-react` | `4.7.0` | devDependencies | MIT | Kompatibel |
| `lucide-react` | `0.469.0` | dependencies | ISC | Kompatibel |
| `react` | `18.3.1` | dependencies | MIT | Kompatibel |
| `react-dom` | `18.3.1` | dependencies | MIT | Kompatibel |
| `tailwindcss` | `4.3.5` | devDependencies | MIT | Kompatibel |
| `typescript` | `5.9.3` | devDependencies | Apache-2.0 | Kompatibel |
| `vite` | `6.4.6` | devDependencies | MIT | Kompatibel |
| `@babel/code-frame` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/compat-data` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/core` | `7.29.19` | dev/transitive | MIT | Kompatibel |
| `@babel/generator` | `7.29.19` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-compilation-targets` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-globals` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-module-imports` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-module-transforms` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-plugin-utils` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-string-parser` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-validator-identifier` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helper-validator-option` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/helpers` | `7.29.19` | dev/transitive | MIT | Kompatibel |
| `@babel/parser` | `7.29.19` | dev/transitive | MIT | Kompatibel |
| `@babel/plugin-transform-react-jsx-self` | `7.29.7` | dev/transitive | MIT | Kompatibel |
| `@babel/plugin-transform-react-jsx-source` | `7.29.7` | dev/transitive | MIT | Kompatibel |
| `@babel/template` | `7.29.17` | dev/transitive | MIT | Kompatibel |
| `@babel/traverse` | `7.29.18` | dev/transitive | MIT | Kompatibel |
| `@babel/types` | `7.29.18` | dev/transitive | MIT | Kompatibel |
| `@emnapi/core` | `1.11.3` | dev/transitive | MIT | Kompatibel |
| `@emnapi/runtime` | `1.11.3` | dev/transitive | MIT | Kompatibel |
| `@emnapi/wasi-threads` | `1.2.3` | dev/transitive | MIT | Kompatibel |
| `@esbuild/aix-ppc64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/android-arm` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/android-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/android-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/darwin-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/darwin-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/freebsd-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/freebsd-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-arm` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-ia32` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-loong64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-mips64el` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-ppc64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-riscv64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-s390x` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/linux-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/netbsd-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/netbsd-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/openbsd-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/openbsd-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/openharmony-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/sunos-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/win32-arm64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/win32-ia32` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@esbuild/win32-x64` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `@jridgewell/gen-mapping` | `0.3.13` | dev/transitive | MIT | Kompatibel |
| `@jridgewell/remapping` | `2.3.5` | dev/transitive | MIT | Kompatibel |
| `@jridgewell/resolve-uri` | `3.1.3` | dev/transitive | MIT | Kompatibel |
| `@jridgewell/sourcemap-codec` | `1.6.0` | dev/transitive | MIT | Kompatibel |
| `@jridgewell/trace-mapping` | `0.3.31` | dev/transitive | MIT | Kompatibel |
| `@napi-rs/wasm-runtime` | `1.2.2` | dev/transitive | MIT | Kompatibel |
| `@rolldown/pluginutils` | `1.0.0-beta.27` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-android-arm-eabi` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-android-arm64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-android-x64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-darwin-arm64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-darwin-x64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-freebsd-arm64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-freebsd-x64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-arm-gnueabihf` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-arm-musleabihf` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-arm64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-arm64-musl` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-loong64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-loong64-musl` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-ppc64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-ppc64-musl` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-riscv64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-riscv64-musl` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-s390x-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-x64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-linux-x64-musl` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-openbsd-x64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-openharmony-arm64` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-win32-arm64-msvc` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-win32-ia32-msvc` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-win32-x64-gnu` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@rollup/rollup-win32-x64-msvc` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/node` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-android-arm64` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-darwin-arm64` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-darwin-x64` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-freebsd-x64` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-linux-arm-gnueabihf` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-linux-arm64-gnu` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-linux-arm64-musl` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-linux-x64-gnu` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-linux-x64-musl` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-wasm32-wasi` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-win32-arm64-msvc` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tailwindcss/oxide-win32-x64-msvc` | `4.3.5` | dev/transitive | MIT | Kompatibel |
| `@tybys/wasm-util` | `0.10.3` | dev/transitive | MIT | Kompatibel |
| `@types/babel__core` | `7.20.5` | dev/transitive | MIT | Kompatibel |
| `@types/babel__generator` | `7.27.1` | dev/transitive | MIT | Kompatibel |
| `@types/babel__template` | `7.4.4` | dev/transitive | MIT | Kompatibel |
| `@types/babel__traverse` | `7.28.0` | dev/transitive | MIT | Kompatibel |
| `@types/estree` | `1.0.11` | dev/transitive | MIT | Kompatibel |
| `@types/prop-types` | `15.7.15` | dev/transitive | MIT | Kompatibel |
| `baseline-browser-mapping` | `2.11.44` | dev/transitive | Apache-2.0 | Kompatibel |
| `browserslist` | `4.29.6` | dev/transitive | MIT | Kompatibel |
| `caniuse-lite` | `1.0.30001832` | dev/transitive | CC-BY-4.0 | Kompatibel (Catatan: wajib atribusi; dev/transitive/data build-time) |
| `convert-source-map` | `2.0.0` | dev/transitive | MIT | Kompatibel |
| `csstype` | `3.2.4` | dev/transitive | MIT | Kompatibel |
| `debug` | `4.4.3` | dev/transitive | MIT | Kompatibel |
| `detect-libc` | `2.1.2` | dev/transitive | Apache-2.0 | Kompatibel |
| `electron-to-chromium` | `1.5.506` | dev/transitive | ISC | Kompatibel |
| `enhanced-resolve` | `5.27.2` | dev/transitive | MIT | Kompatibel |
| `esbuild` | `0.25.12` | dev/transitive | MIT | Kompatibel |
| `escalade` | `3.2.0` | dev/transitive | MIT | Kompatibel |
| `fdir` | `6.5.0` | dev/transitive | MIT | Kompatibel |
| `fsevents` | `2.3.3` | dev/transitive | MIT | Kompatibel |
| `gensync` | `1.0.0-beta.2` | dev/transitive | MIT | Kompatibel |
| `graceful-fs` | `4.2.12` | dev/transitive | BlueOak-1.0.0 | Kompatibel |
| `jiti` | `2.7.0` | dev/transitive | MIT | Kompatibel |
| `js-tokens` | `4.0.0` | runtime/transitive | MIT | Kompatibel |
| `jsesc` | `3.1.0` | dev/transitive | MIT | Kompatibel |
| `json5` | `2.2.3` | dev/transitive | MIT | Kompatibel |
| `lightningcss` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-android-arm64` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-darwin-arm64` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-darwin-x64` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-freebsd-x64` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-linux-arm-gnueabihf` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-linux-arm64-gnu` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-linux-arm64-musl` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-linux-x64-gnu` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-linux-x64-musl` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-win32-arm64-msvc` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `lightningcss-win32-x64-msvc` | `1.33.0` | dev/transitive | MPL-2.0 | Kompatibel (Catatan: weak copyleft per-berkas; dev/transitive/build-time) |
| `loose-envify` | `1.4.0` | runtime/transitive | MIT | Kompatibel |
| `lru-cache` | `5.1.1` | dev/transitive | ISC | Kompatibel |
| `magic-string` | `1.4.5` | dev/transitive | MIT | Kompatibel |
| `ms` | `2.1.3` | dev/transitive | MIT | Kompatibel |
| `nanoid` | `3.3.20` | dev/transitive | MIT | Kompatibel |
| `node-releases` | `2.0.69` | dev/transitive | MIT | Kompatibel |
| `picocolors` | `1.1.1` | dev/transitive | ISC | Kompatibel |
| `picomatch` | `4.0.7` | dev/transitive | MIT | Kompatibel |
| `postcss` | `8.5.35` | dev/transitive | MIT | Kompatibel |
| `react-refresh` | `0.17.0` | dev/transitive | MIT | Kompatibel |
| `rollup` | `4.70.2` | dev/transitive | MIT | Kompatibel |
| `scheduler` | `0.23.2` | runtime/transitive | MIT | Kompatibel |
| `semver` | `6.3.2` | dev/transitive | ISC | Kompatibel |
| `source-map-js` | `1.3.0` | dev/transitive | BSD-3-Clause | Kompatibel |
| `tapable` | `2.3.6` | dev/transitive | MIT | Kompatibel |
| `tinyglobby` | `0.2.17` | dev/transitive | MIT | Kompatibel |
| `tslib` | `2.8.1` | dev/transitive | 0BSD | Kompatibel |
| `update-browserslist-db` | `1.4.0` | dev/transitive | MIT | Kompatibel |
| `yallist` | `3.1.1` | dev/transitive | ISC | Kompatibel |

</details>

---

## 3. Wallpaper Bawaan (`web/public/wallpapers/`)

Seluruh foto wallpaper bawaan berasal dari Pexels dan disimpan lokal agar berfungsi offline (referensi: `web/src/utils/wallpaperStore.ts`, lisensi: https://www.pexels.com/license/).

| Nama Preset | Berkas Lokal | Pembuat | Sumber | Lisensi |
|---|---|---|---|---|
| Fajar Alpen | `/wallpapers/fajar-alpen.jpg` | Francesco Ungaro | https://www.pexels.com/photo/photo-of-snow-capped-mountains-during-dawn-2835436/ | Pexels License |
| Danau Pinus | `/wallpapers/danau-pinus.jpg` | Photo Collections | https://www.pexels.com/photo/dark-dawn-environment-evening-214109/ | Pexels License |
| Aurora Nordland | `/wallpapers/aurora-nordland.jpg` | stein egil liland | https://www.pexels.com/photo/green-aurora-lights-over-snow-covered-mountain-during-night-time-10903696/ | Pexels License |
| Gurun Senja | `/wallpapers/gurun-senja.jpg` | Mo Eid | https://www.pexels.com/photo/aerial-view-of-desert-sand-dunes-at-sunset-28902496/ | Pexels License |
| Tokyo Tengah Malam | `/wallpapers/tokyo-tengah-malam.jpg` | Rhys Abel | https://www.pexels.com/photo/tokyo-city-skyline-at-night-aerial-view-31148079/ | Pexels License |

---

## 4. Risiko Merek Dagang & Logo Katalog Aplikasi (`kidead/internal/apps/bundled/*`)

> **Peringatan Risiko Merek Dagang (Trademark & Brand Assets):**
> Direktori `kidead/internal/apps/bundled/` meng-embed ikon/logo resmi aplikasi pihak ketiga ke dalam binary `kidead` via `//go:embed bundled/*` (`kidead/internal/apps/bundled.go`).
> Logo dan nama produk umumnya dilindungi hak merek dagang (*trademark*) masing-masing pemilik proyek/perusahaan dan **tidak otomatis tercakup** oleh lisensi Apache-2.0 maupun lisensi kode aplikasi terkait. Analisis risiko dan opsi penanganannya didokumentasikan di `docs/logo-policy.md` serta `TRADEMARKS.md` Bagian 3.

Total entri sumber logo di `catalog/sources.json`: **153** aplikasi.

<details>
<summary>Lihat daftar 153 aplikasi katalog dan URL sumber logo resminya</summary>

| App ID | Situs Resmi | URL Sumber Logo | Rujukan Rilis |
|---|---|---|---|
| `actual` | https://actualbudget.org | https://actualbudget.org/img/favicon.ico | https://github.com/actualbudget/actual/releases/tag/v26.12.0 |
| `adguard` | https://adguard.com | https://st2.adguardcdn.com/favicons/adguard/favicon.ico | https://hub.docker.com/v2/repositories/adguard/adguardhome/tags/latest |
| `adminer` | https://www.adminer.org | https://www.adminer.org/apple-touch-icon.png | https://github.com/vrana/adminer/releases/tag/v6.3.2 |
| `alertmanager` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/alertmanager/tags/latest |
| `apprise` | https://appriseit.com | https://appriseit.com/apple-touch-icon.png | https://hub.docker.com/v2/repositories/caronc/apprise/tags/latest |
| `audiobookshelf` | https://www.audiobookshelf.org | https://audiobookshelf.org/img/favicon.ico | https://github.com/advplyr/audiobookshelf/releases/tag/v2.39.0 |
| `bentopdf` | https://www.bentopdf.com | https://www.bentopdf.com/images/apple-touch-icon.png | https://hub.docker.com/v2/repositories/bentopdf/bentopdf/tags/latest |
| `beszel` | https://beszel.dev | https://beszel.dev/icon.svg | https://hub.docker.com/v2/repositories/henrygd/beszel/tags/latest |
| `blackbox-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/blackbox-exporter/tags/latest |
| `caddy` | https://caddyserver.com | https://caddyserver.com/resources/images/favicon.png?v=fef9d0c | https://hub.docker.com/v2/repositories/library/caddy/tags/latest |
| `cadence` | https://temporal.io | https://temporal.io/apple-touch-icon.png | https://hub.docker.com/v2/repositories/temporalio/ui/tags/latest |
| `cassandra` | https://cassandra.apache.org | https://cassandra.apache.org/assets/img/favicon.ico | https://hub.docker.com/v2/repositories/library/cassandra/tags/latest |
| `changedetection` | https://changedetection.io | https://changedetection.io/themes/cdio/assets/images/favicons/apple-touch-icon.png | https://hub.docker.com/v2/repositories/dgtlmoon/changedetection.io/tags/latest |
| `clickhouse` | https://clickhouse.com | https://clickhouse.com/apple-icon.png?apple-icon.18ftzencg_4sl.png | https://hub.docker.com/v2/repositories/clickhouse/clickhouse-server/tags/latest |
| `cloudbeaver` | https://dbeaver.com | https://raw.githubusercontent.com/dbeaver/cloudbeaver/devel/webapp/packages/core-app/public/favicon.png | https://hub.docker.com/v2/repositories/dbeaver/cloudbeaver/tags/latest |
| `code-server` | https://coder.com | https://coder.com/favicon.svg | https://hub.docker.com/v2/repositories/codercom/code-server/tags/latest |
| `consul-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/consul-exporter/tags/latest |
| `couchdb` | https://couchdb.apache.org | https://couchdb.apache.org/apple-touch-icon.png?v=rM3dEe7aPK | https://hub.docker.com/v2/repositories/library/couchdb/tags/latest |
| `cyberchef` | https://gchq.github.io/CyberChef | https://gchq.github.io/CyberChef/assets/aecc661b69309290f600.ico | https://github.com/gchq/CyberChef/releases/tag/v11.7.0 |
| `dashy` | https://dashy.to | https://dashy.to/img/dashy.png | https://github.com/Lissy93/dashy/releases/tag/4.10.0 |
| `drawio` | https://www.drawio.com | https://www.drawio.com/favicon.ico | https://hub.docker.com/v2/repositories/jgraph/drawio/tags/latest |
| `drupal` | https://www.drupal.org | https://new.drupal.org/core/misc/favicon.ico | https://hub.docker.com/v2/repositories/library/drupal/tags/latest |
| `dumbassets` | https://dumbware.io | https://raw.githubusercontent.com/DumbWareio/DumbAssets/main/public/assets/dumbassets.png | https://hub.docker.com/v2/repositories/dumbwareio/dumbassets/tags/latest |
| `dumbpad` | https://dumbware.io | https://raw.githubusercontent.com/DumbWareio/DumbPad/main/public/Assets/dumbpad.png | https://hub.docker.com/v2/repositories/dumbwareio/dumbpad/tags/latest |
| `echo-server` | https://ealenn.github.io/Echo-Server | https://ealenn.github.io/Echo-Server/favicon.ico | https://github.com/Ealenn/Echo-Server/releases/tag/0.9.2 |
| `element` | https://element.io | https://element.io/assets-32bb636196f91ed59d7a49190e26b42c/5ef25c0d30ee3108da4c25e9/5f0e1754953989c7b1ecff5d_favicon.png | https://hub.docker.com/v2/repositories/vectorim/element-web/tags/latest |
| `emqx` | https://www.emqx.com | https://www.emqx.com/favicon/apple-touch-icon.png | https://hub.docker.com/v2/repositories/emqx/emqx/tags/latest |
| `esphome` | https://esphome.io | https://esphome.io/apple-touch-icon.png | https://github.com/esphome/esphome/releases/tag/2026.11.3 |
| `etherpad` | https://etherpad.org | https://etherpad.org/favicon.ico | https://hub.docker.com/v2/repositories/etherpad/etherpad/tags/latest |
| `filebrowser` | https://filebrowser.org | https://raw.githubusercontent.com/filebrowser/filebrowser/master/docs/static/favicon.png | https://hub.docker.com/v2/repositories/filebrowser/filebrowser/tags/latest |
| `flatnotes` | https://flatnotes.io | https://raw.githubusercontent.com/Dullage/flatnotes/develop/client/assets/favicon-32x32.png | https://hub.docker.com/v2/repositories/dullage/flatnotes/tags/latest |
| `forgejo-alt` | https://gogs.io | https://gogs.io/mintlify-assets/_mintlify/favicons/unknwon/QW55vOu9whFz9uXZ/_generated/favicon/apple-touch-icon.png | https://hub.docker.com/v2/repositories/gogs/gogs/tags/latest |
| `freshping` | https://kener.ing | https://kener.ing/logo96.png | https://hub.docker.com/v2/repositories/rajnandan1/kener/tags/latest |
| `freshrss` | https://freshrss.org | https://freshrss.org/favicon.ico | https://hub.docker.com/v2/repositories/freshrss/freshrss/tags/latest |
| `gitea` | https://about.gitea.com | https://about.gitea.com/gitea.svg | https://hub.docker.com/v2/repositories/gitea/gitea/tags/latest |
| `gotenberg` | https://gotenberg.dev | https://gotenberg.dev/img/apple-touch-icon.png | https://hub.docker.com/v2/repositories/gotenberg/gotenberg/tags/latest |
| `gotify` | https://gotify.net | https://gotify.net/img/favicon.png | https://hub.docker.com/v2/repositories/gotify/server/tags/latest |
| `grafana` | https://grafana.com | https://grafana.com/favicon.ico?67f0da79a12facce | https://hub.docker.com/v2/repositories/grafana/grafana/tags/latest |
| `grafana-pyroscope` | https://grafana.com | https://grafana.com/favicon.ico?67f0da79a12facce | https://hub.docker.com/v2/repositories/grafana/pyroscope/tags/latest |
| `gramps` | https://www.grampsweb.org | https://www.grampsweb.org/favicon.ico | https://github.com/gramps-project/gramps-web/releases/tag/v26.12.0 |
| `graphite-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/graphite-exporter/tags/latest |
| `homarr` | https://homarr.dev | https://homarr.dev/img/favicon.png | https://github.com/homarr-labs/homarr/releases/tag/v2.16.0 |
| `homeassistant` | https://www.home-assistant.io | https://www.home-assistant.io/images/favicon.svg | https://github.com/home-assistant/core/releases/tag/2026.12.2 |
| `homebox` | https://homebox.software | https://homebox.software/favicon.svg | https://github.com/sysadminsmedia/homebox/releases/tag/v0.27.1 |
| `homepage` | https://gethomepage.dev | https://gethomepage.dev/assets/favicon.ico | https://github.com/gethomepage/homepage/releases/tag/v2.10.0 |
| `homer` | https://homer-demo.netlify.app | https://homer-demo.netlify.app/favicon.ico | https://hub.docker.com/v2/repositories/b4bz/homer/tags/latest |
| `httpd` | https://httpd.apache.org | https://httpd.apache.org/favicon.ico | https://hub.docker.com/v2/repositories/library/httpd/tags/latest |
| `inbucket` | https://inbucket.org | https://inbucket.org/images/favicon.png | https://hub.docker.com/v2/repositories/inbucket/inbucket/tags/latest |
| `influx-chronograf` | https://www.influxdata.com | https://www.influxdata.com/images/logos/cubo.svg | https://hub.docker.com/v2/repositories/library/chronograf/tags/latest |
| `influx-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/influxdb-exporter/tags/latest |
| `influxdb` | https://www.influxdata.com | https://www.influxdata.com/images/logos/cubo.svg | https://hub.docker.com/v2/repositories/library/influxdb/tags/latest |
| `it-tools` | https://it-tools.tech | https://it-tools.tech/apple-touch-icon.png | https://github.com/CorentinTh/it-tools/releases/tag/v2024.10.22-7ca5933 |
| `itdog` | https://omnitools.app | https://omnitools.app/apple-touch-icon.png | https://github.com/iib0011/omni-tools/releases/tag/v0.7.0 |
| `jaeger` | https://www.jaegertracing.io | https://www.jaegertracing.io/favicons/apple-touch-icon-180x180.png | https://hub.docker.com/v2/repositories/jaegertracing/jaeger/tags/latest |
| `jellyfin` | https://jellyfin.org | https://jellyfin.org/images/favicon.ico | https://hub.docker.com/v2/repositories/jellyfin/jellyfin/tags/latest |
| `jellyseerr` | https://seerr.dev | https://seerr.dev/favicon.ico | https://github.com/seerr-team/seerr/releases/tag/v3.5.2 |
| `jenkins` | https://www.jenkins.io | https://www.jenkins.io/apple-touch-icon.png | https://hub.docker.com/v2/repositories/jenkins/jenkins/tags/latest |
| `jetty` | https://jetty.org | https://jetty.org/_/img/favicon.ico | https://hub.docker.com/v2/repositories/library/jetty/tags/latest |
| `json-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prometheuscommunity/json-exporter/tags/latest |
| `kapacitor` | https://www.influxdata.com | https://www.influxdata.com/images/logos/cubo.svg | https://hub.docker.com/v2/repositories/library/kapacitor/tags/latest |
| `karakeep` | https://karakeep.app | https://karakeep.com/icons/apple-icon.png | https://github.com/karakeep-app/karakeep/releases/tag/v0.36.0 |
| `kavita` | https://www.kavitareader.com | https://www.kavitareader.com/assets/icons/favicon.ico | https://hub.docker.com/v2/repositories/jvmilazz0/kavita/tags/latest |
| `kitchenowl` | https://kitchenowl.org | https://kitchenowl.org/favicon.png | https://hub.docker.com/v2/repositories/tombursch/kitchenowl/tags/latest |
| `komga` | https://komga.org | https://komga.org/img/favicon.ico | https://hub.docker.com/v2/repositories/gotson/komga/tags/latest |
| `linkding` | https://linkding.link | https://linkding.link/favicon.svg | https://hub.docker.com/v2/repositories/sissbruecker/linkding/tags/latest |
| `linkstack` | https://linkstack.org | https://linkstack.org/wp-content/uploads/2023/04/linkstack-1.svg | https://github.com/LinkStackOrg/LinkStack/releases/tag/v4.8.8 |
| `loki` | https://grafana.com | https://raw.githubusercontent.com/grafana/loki/main/docs/sources/logo.png | https://github.com/grafana/loki/releases/tag/v3.7.11 |
| `mailcatcher` | https://mailcatcher.me | https://mailcatcher.me/favicon.png | https://hub.docker.com/v2/repositories/sj26/mailcatcher/tags/latest |
| `maildev` | https://maildev.github.io/maildev | https://maildev.github.io/maildev/icon.svg | https://hub.docker.com/v2/repositories/maildev/maildev/tags/latest |
| `mailpit` | https://mailpit.axllent.org | https://mailpit.axllent.org/favicons/apple-touch-icon.png | https://hub.docker.com/v2/repositories/axllent/mailpit/tags/latest |
| `mariadb` | https://mariadb.org | https://mariadb.org/wp-content/uploads/2026/11/cropped-mariaDB_icon-32x32.png | https://hub.docker.com/v2/repositories/library/mariadb/tags/latest |
| `mealie` | https://mealie.io | https://mealie.io/assets/img/favicon.png | https://github.com/mealie-recipes/mealie/releases/tag/v3.33.0 |
| `mediawiki` | https://www.mediawiki.org | https://www.mediawiki.org/static/apple-touch/mediawiki.png | https://hub.docker.com/v2/repositories/library/mediawiki/tags/latest |
| `meilisearch` | https://www.meilisearch.com | https://www.meilisearch.com/favicon.ico | https://hub.docker.com/v2/repositories/getmeili/meilisearch/tags/latest |
| `memcached-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/memcached-exporter/tags/latest |
| `memos` | https://www.usememos.com | https://usememos.com/brand/apple-touch-icon.png?v=celadon | https://github.com/usememos/memos/releases/tag/26.11.3 |
| `metabase` | https://www.metabase.com | https://www.metabase.com/images/favicon.svg | https://hub.docker.com/v2/repositories/metabase/metabase/tags/latest |
| `metube` | https://metube.dev | https://metube.dev/favicon.png | https://hub.docker.com/v2/repositories/alexta69/metube/tags/latest |
| `microbin` | https://microbin.eu | https://microbin.eu/img/favicon.ico | https://hub.docker.com/v2/repositories/danielszabo99/microbin/tags/latest |
| `mockserver` | https://www.mock-server.com | https://www.mock-server.com/apple-touch-icon.png | https://hub.docker.com/v2/repositories/mockserver/mockserver/tags/latest |
| `mongo` | https://www.mongodb.com | https://www.mongodb.com/favicon.ico | https://hub.docker.com/v2/repositories/library/mongo/tags/latest |
| `music` | https://www.music-assistant.io | https://www.music-assistant.io/favicon.svg | https://github.com/music-assistant/server/releases/tag/2.10.16 |
| `mysql` | https://www.mysql.com | https://www.mysql.com/favicon.ico | https://hub.docker.com/v2/repositories/library/mysql/tags/latest |
| `n8n` | https://n8n.io | https://n8n.io/favicon.ico | https://hub.docker.com/v2/repositories/n8nio/n8n/tags/latest |
| `nats` | https://nats.io | https://nats.io/favicon.ico | https://hub.docker.com/v2/repositories/library/nats/tags/latest |
| `navidrome` | https://www.navidrome.org | https://www.navidrome.org/favicons/apple-icon-57x57.png | https://hub.docker.com/v2/repositories/deluan/navidrome/tags/latest |
| `neo4j` | https://neo4j.com | https://neo4j.com/apple-touch-icon.png?v=bOXynyJWa61 | https://hub.docker.com/v2/repositories/library/neo4j/tags/latest |
| `nextcloud` | https://nextcloud.com | https://nextcloud.com/c/uploads/2022/03/favicon.png | https://hub.docker.com/v2/repositories/library/nextcloud/tags/latest |
| `nginx` | https://nginx.org | https://nginx.org/favicon.ico | https://hub.docker.com/v2/repositories/library/nginx/tags/latest |
| `nginx-exporter` | https://nginx.org | https://nginx.org/favicon.ico | https://hub.docker.com/v2/repositories/nginx/nginx-prometheus-exporter/tags/latest |
| `nginx-proxy` | https://nginxproxymanager.com | https://nginxproxymanager.com/icon.png | https://hub.docker.com/v2/repositories/jc21/nginx-proxy-manager/tags/latest |
| `nocodb` | https://nocodb.com | https://nocodb.com/favicon.ico | https://hub.docker.com/v2/repositories/nocodb/nocodb/tags/latest |
| `node-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/node-exporter/tags/latest |
| `nodered` | https://nodered.org | https://nodered.org/favicon.ico | https://hub.docker.com/v2/repositories/nodered/node-red/tags/latest |
| `ntfy` | https://ntfy.sh | https://ntfy.sh/_site/images/favicon.ico | https://hub.docker.com/v2/repositories/binwiederhier/ntfy/tags/latest |
| `octoprint` | https://octoprint.org | https://octoprint.org/apple-touch-icon.png | https://hub.docker.com/v2/repositories/octoprint/octoprint/tags/latest |
| `ollama` | https://ollama.com | https://ollama.com/public/apple-touch-icon.png | https://hub.docker.com/v2/repositories/ollama/ollama/tags/latest |
| `openhab` | https://www.openhab.org | https://www.openhab.org/apple-icon.png | https://hub.docker.com/v2/repositories/openhab/openhab/tags/latest |
| `otel` | https://opentelemetry.io | https://opentelemetry.io/apple-touch-icon.png | https://hub.docker.com/v2/repositories/otel/opentelemetry-collector/tags/latest |
| `pairdrop` | https://pairdrop.net | https://pairdrop.net/images/apple-touch-icon.png | https://github.com/schlagmichdoch/PairDrop/releases/tag/v1.11.3 |
| `pdf-ding` | https://pdfding.com | https://pdfding.com/assets/images/favicon.svg | https://hub.docker.com/v2/repositories/mrmn/pdfding/tags/latest |
| `pgadmin` | https://www.pgadmin.org | https://www.pgadmin.org/static/COMPILED/assets/img/favicon.ico | https://hub.docker.com/v2/repositories/dpage/pgadmin4/tags/latest |
| `phpmyadmin` | https://www.phpmyadmin.net | https://www.phpmyadmin.net/static/favicon.ico | https://hub.docker.com/v2/repositories/library/phpmyadmin/tags/latest |
| `plantuml` | https://plantuml.com | https://plantuml.com/favicon.ico | https://hub.docker.com/v2/repositories/plantuml/plantuml-server/tags/latest |
| `pocket-id` | https://pocket-id.org | https://pocket-id.org/apple-touch-icon.png | https://github.com/pocket-id/pocket-id/releases/tag/v3.1.0 |
| `postgres` | https://www.postgresql.org | https://www.postgresql.org/favicon.ico | https://hub.docker.com/v2/repositories/library/postgres/tags/latest |
| `postgres-exporter` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prometheuscommunity/postgres-exporter/tags/latest |
| `prometheus` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/prometheus/tags/latest |
| `pushgateway` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://github.com/prometheus/pushgateway/releases/tag/v1.11.4 |
| `qdrant` | https://qdrant.tech | https://qdrant.tech/favicon/apple-touch-icon.png | https://hub.docker.com/v2/repositories/qdrant/qdrant/tags/latest |
| `rabbitmq` | https://www.rabbitmq.com | https://www.rabbitmq.com/img/rabbitmq-logo.svg | https://hub.docker.com/v2/repositories/library/rabbitmq/tags/latest |
| `redis` | https://redis.io | https://redis.io/apple-icon.png?apple-icon.0oi7qb05iiq_i.png | https://hub.docker.com/v2/repositories/library/redis/tags/latest |
| `redisinsight` | https://redis.io | https://redis.io/apple-icon.png?apple-icon.0oi7qb05iiq_i.png | https://hub.docker.com/v2/repositories/redis/redisinsight/tags/latest |
| `redmine` | https://www.redmine.org | https://www.redmine.org/assets/favicon-0e291875.ico | https://hub.docker.com/v2/repositories/library/redmine/tags/latest |
| `redoc` | https://redocly.com | https://redocly.com/content-assets/favicon-ee3a8093b78e05cb.ico | https://hub.docker.com/v2/repositories/redocly/redoc/tags/latest |
| `roundcube` | https://roundcube.net | https://roundcube.net/favicon.ico | https://hub.docker.com/v2/repositories/roundcube/roundcubemail/tags/latest |
| `rustfs` | https://rustfs.com | https://rustfs.com/apple-touch-icon.png | https://hub.docker.com/v2/repositories/rustfs/rustfs/tags/latest |
| `seaweedfs` | https://seaweedfs.com | https://seaweedfs.com/apple-touch-icon.png | https://hub.docker.com/v2/repositories/chrislusf/seaweedfs/tags/latest |
| `sftpgo` | https://sftpgo.com | https://sftpgo.com/assets/img/apple-touch-icon.png | https://hub.docker.com/v2/repositories/drakkan/sftpgo/tags/latest |
| `shiori` | https://go-shiori.github.io/shiori | https://go-shiori.github.io/shiori/assets/images/favicon.png | https://github.com/go-shiori/shiori/releases/tag/v1.8.0 |
| `shlink` | https://shlink.io | https://getshlink.org/favicon.svg | https://hub.docker.com/v2/repositories/shlinkio/shlink/tags/latest |
| `shlink-web` | https://app.shlink.io | https://app.shlink.io/favicon.svg | https://hub.docker.com/v2/repositories/shlinkio/shlink-web-client/tags/latest |
| `silverbullet` | https://silverbullet.md | https://silverbullet.md/apple-touch-icon.png | https://github.com/silverbulletmd/silverbullet/releases/tag/3.0.1 |
| `snmp` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/snmp-exporter/tags/latest |
| `speedtest-alt` | https://myspeed.dev | https://myspeed.dev/assets/img/favicon.ico | https://hub.docker.com/v2/repositories/germannewsmaker/myspeed/tags/latest |
| `statping` | https://statping-ng.github.io | https://statping-ng.github.io/assets/favicon/apple-icon-57x57.png | https://github.com/statping-ng/statping-ng/releases/tag/v0.93.0 |
| `statsd` | https://prometheus.io | https://prometheus.io/icon.svg?7aa022e51797bcef | https://hub.docker.com/v2/repositories/prom/statsd-exporter/tags/latest |
| `stirling-pdf` | https://www.stirlingpdf.com | https://www.stirling.com/_ploy_static/favicon-874a82dd54d88d64c82788cd5748e1d189b33cb071e8aa4719f50c03a7d38a63.png | https://hub.docker.com/v2/repositories/stirlingtools/stirling-pdf/tags/latest |
| `stirling-sign` | https://www.docuseal.com | https://www.docuseal.com/apple-icon-180x180.png | https://hub.docker.com/v2/repositories/docuseal/docuseal/tags/latest |
| `swagger` | https://swagger.io | https://swagger.io/swagger_fav.png | https://hub.docker.com/v2/repositories/swaggerapi/swagger-ui/tags/latest |
| `swagger-editor` | https://swagger.io | https://swagger.io/swagger_fav.png | https://hub.docker.com/v2/repositories/swaggerapi/swagger-editor/tags/latest |
| `syncthing` | https://syncthing.net | https://syncthing.net/img/favicons/apple-touch-icon-57x57.png | https://hub.docker.com/v2/repositories/syncthing/syncthing/tags/latest |
| `synesthesia` | https://gokapi.readthedocs.io | https://raw.githubusercontent.com/Forceu/Gokapi/master/internal/webserver/web/static/defaultFavicon.png | https://github.com/Forceu/Gokapi/releases/tag/v2.2.4 |
| `technitium` | https://technitium.com | https://technitium.com/favicon.ico | https://hub.docker.com/v2/repositories/technitium/dns-server/tags/latest |
| `traefik` | https://traefik.io | https://traefik.io/favicon.svg | https://hub.docker.com/v2/repositories/library/traefik/tags/latest |
| `trilium` | https://triliumnotes.org | https://triliumnotes.org/assets/favicon-BI5VJBD3.ico | https://hub.docker.com/v2/repositories/triliumnext/trilium/tags/latest |
| `typesense` | https://typesense.org | https://typesense.org/favicon.png | https://github.com/typesense/typesense/releases/tag/v30.2 |
| `uptime-kuma` | https://uptimekuma.org | https://raw.githubusercontent.com/louislam/uptime-kuma/2.5.13/public/icon-192x192.png | https://github.com/louislam/uptime-kuma/releases/tag/2.5.13 |
| `valkey` | https://valkey.io | https://valkey.io/img/favicon/apple-touch-icon.png | https://hub.docker.com/v2/repositories/valkey/valkey/tags/latest |
| `vaultwarden` | https://vaultwarden.discourse.group | https://raw.githubusercontent.com/dani-garcia/vaultwarden/1.37.5/src/static/images/vaultwarden-icon.png | https://hub.docker.com/v2/repositories/vaultwarden/server/tags/latest |
| `verdaccio` | https://verdaccio.org | https://www.verdaccio.org/img/logo/uk/verdaccio-tiny-uk-no-bg.svg | https://hub.docker.com/v2/repositories/verdaccio/verdaccio/tags/latest |
| `victoriametrics` | https://victoriametrics.com | https://victoriametrics.com/icons/safari-pinned-tab.svg | https://hub.docker.com/v2/repositories/victoriametrics/victoria-metrics/tags/latest |
| `vikunja` | https://vikunja.io | https://vikunja.io/favicon.svg | https://hub.docker.com/v2/repositories/vikunja/vikunja/tags/latest |
| `vlogs` | https://victoriametrics.com | https://victoriametrics.com/icons/safari-pinned-tab.svg | https://hub.docker.com/v2/repositories/victoriametrics/victoria-logs/tags/latest |
| `vtraces` | https://victoriametrics.com | https://victoriametrics.com/icons/safari-pinned-tab.svg | https://hub.docker.com/v2/repositories/victoriametrics/victoria-traces/tags/latest |
| `wakapi` | https://wakapi.dev | https://wakapi.dev/assets/images/icon.svg | https://github.com/muety/wakapi/releases/tag/2.19.1 |
| `wallos` | https://wallosapp.com | https://wallosapp.com/images/icon/favicon.ico | https://hub.docker.com/v2/repositories/bellamy/wallos/tags/latest |
| `wg-easy` | https://wg-easy.github.io/wg-easy | https://raw.githubusercontent.com/wg-easy/wg-easy/v15.5.0/src/public/apple-touch-icon.png | https://github.com/wg-easy/wg-easy/releases/tag/v15.5.0 |
| `whoami` | https://traefik.io | https://traefik.io/favicon.svg | https://hub.docker.com/v2/repositories/traefik/whoami/tags/latest |
| `wiremock` | https://wiremock.org | https://www.wiremock.io/apple-touch-icon.png | https://hub.docker.com/v2/repositories/wiremock/wiremock/tags/latest |
| `zigbee2mqtt` | https://www.zigbee2mqtt.io | https://www.zigbee2mqtt.io/apple-touch-icon.png | https://github.com/Koenkk/zigbee2mqtt/releases/tag/2.14.4 |
| `zipkin` | https://zipkin.io | https://zipkin.io/public/favicon.ico | https://hub.docker.com/v2/repositories/openzipkin/zipkin/tags/latest |
| `zookeeper` | https://zookeeper.apache.org | https://zookeeper.apache.org/favicon.ico | https://hub.docker.com/v2/repositories/library/zookeeper/tags/latest |

</details>

---

## 5. Alat Build Eksternal & Basis ISO (Tidak Di-commit ke Git)

Alat berikut dipakai secara lokal saat membangun dan menguji ISO Debian (lihat `iso/tools/README.md` serta catatan teknis kewajiban distribusi di `docs/distribution-notes.md`), dan sengaja dikecualikan dari repositori Git:

| Komponen | Versi Terpasang Lokal | Lisensi | Catatan Kepatuhan |
|---|---|---|---|
| **Debian 13.8.0 amd64 netinst ISO** | `13.8.0` | Debian Free Software Guidelines (GPL, LGPL, MIT, BSD, dll.) | Jika ISO turunan didistribusikan ke publik, kewajiban *Corresponding Source* paket GPL/LGPL Debian berlaku (lihat `docs/distribution-notes.md`). |
| **QEMU** (`iso/tools/qemu/`) | `11.1.93` | GPL-2.0-or-later / LGPL (lihat `iso/tools/qemu/COPYING`) | Hanya alat uji lokal; jangan dibundel ke produk komersial tertutup tanpa kepatuhan GPL/LGPL. |
| **xorriso** (`iso/tools/usr/bin/xorriso.exe`) | `1.5.8.2-1` (MSYS2) | **GPL-3.0-or-later** | Hanya alat build ISO; jangan didistribusikan ulang tanpa sumber padanan GPLv3. |
| **7-Zip** (`iso/tools/7zip/`) | `26.06` | GNU LGPL + pembatasan kode unRAR | Alat bantu ekstraksi lokal di Windows. |
