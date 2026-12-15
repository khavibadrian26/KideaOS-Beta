# KIDEA Desktop Client (Windows `.exe` & macOS `.dmg`)

Untuk membungkus **KIDEA Control** (`web/`) menjadi aplikasi desktop ringan menggunakan **Tauri**:

1. Instal **Rust** (`rustup`) dan **Tauri CLI**:
   ```bash
   npm install -D @tauri-apps/cli
   ```
2. Inisialisasi Tauri di folder `web/`:
   ```bash
   npx tauri init --app-name "KIDEA Control" --window-title "KIDEA Control — Infrastructure Management" --dist-dir dist --dev-url http://localhost:5173
   ```
3. Build installer native Windows (`.msi`/`.exe`) atau macOS (`.dmg`):
   ```bash
   npx tauri build
   ```
Aplikasi desktop ini dapat terhubung ke **KIDEA Server** di jaringan lokal (`http://kidea.local:8088`) maupun ke KIDEA Hub jarak jauh.
