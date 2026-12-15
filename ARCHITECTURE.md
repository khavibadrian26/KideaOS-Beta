# Arsitektur Sistem — KIDEA (Khavi Infrastructure Deployment & Automation)

## Visi Produk
**KIDEA** (*Infrastructure Starts with an Idea*) adalah platform manajemen server & infrastruktur Linux yang menggabungkan presisi administrasi sistem enterprise dengan kemudahan operasional:
- **KIDEA Control:** Antarmuka administrasi dengan pendekatan *Enterprise Minimalism* (Dark & Light theme, informasi padat, tanpa dekorasi berlebih).
- **KIDEA Server (`kidead`):** Daemon Go dengan SQLite tertanam untuk akun, telemetri sistem dan penyimpanan berkas. Inventaris disk Linux menggunakan `lsblk`.
- **KIDEA OS v0.3.0 Alpha:** Installer berbasis Debian 13.8 netinst amd64. Daemon dijalankan oleh systemd sebagai `kidea-svc` dengan `MemoryMax=384M`. Docker, Samba, NFS dan pencadangan otomatis masih memerlukan integrasi terpisah.

## 4 Lapisan Arsitektur

```text
+-----------------------------------------------------------------------+
|  LAYER 4: KIDEA Control (Web UI + Opsional Tauri Desktop)             |
|  - Overview: Dashboard, Activity                                      |
|  - Infrastructure: Servers, Storage, Network, Containers              |
|  - Operations: Applications, Backups                                  |
|  - Observability: Monitoring, Logs, Diagnostics                       |
|  - Security & System: Users & Permissions, Terminal, Settings         |
+-----------------------------------+-----------------------------------+
                                    | REST + SSE (/api/system/stream)
+-----------------------------------v-----------------------------------+
|  LAYER 3: KIDEA Diagnostics Engine                                    |
|  - Built-in Rules Engine (Memory, Storage, Services, Fleet)           |
|  - Optional Cloud LLM (Gemini / OpenAI-Compatible) & Local Ollama     |
+-----------------------------------+-----------------------------------+
                                    |
+-----------------------------------v-----------------------------------+
|  LAYER 2: KIDEA Server Core (`kidead` — Go Static Binary)             |
|  - Real Telemetry (/proc, statfs, Kernel32, iphlpapi GetIfTable)      |
|  - Storage & NAS Manager (Disks, Pools, SMB/NFS config, File Browser) |
|  - Container & App Store Engine (Docker Compose v1/v2)                |
|  - Fleet Hub & Auth/RBAC (SQLite, PBKDF2-SHA256, HttpOnly sessions)   |
+-----------------------------------+-----------------------------------+
                                    |
+-----------------------------------v-----------------------------------+
|  LAYER 1: KIDEA OS (Debian 13.8 netinst amd64)                        |
|  - systemd, kidea-svc, /var/lib/kidea, HTTPS 8088                     |
|  - Konsol aktivasi dan QR URL LAN pada instalasi ISO                  |
+-----------------------------------------------------------------------+
```

## Jalur transfer dalam pengembangan

React mengirim objek `File` melalui `XMLHttpRequest` satu per satu. Antrean berada di atas tampilan halaman dan jendela agar navigasi internal tidak membatalkan transfer. Unduhan memakai tautan langsung agar peramban dapat menulis ke disk tanpa menampung seluruh berkas dalam JavaScript. UI menampilkan kapasitas ruang siap unggah (`uploadBytes`) serta status volume (`VolumeCapacityBanner`) pada **File Saya**, jendela **Files**, dan **Storage** (termasuk pohon partisi/LVM/RAID dari `lsblk --tree`).

Daemon memeriksa sesi admin sebelum membuka jalur relatif terhadap `nas-storage`. Sebelum menerima aliran `PUT /api/storage/transfer`, daemon memeriksa volume tujuan (`volume.go`), menyisakan ruang pengaman sebesar `min(5%, 512 MiB)` (`reserveBytes`), menolak volume read-only (`403`) atau ruang tidak cukup (`507`) atau kapasitas yang gagal diperiksa (`503`), serta memesan ruang berjalan per `deviceId` (dan mengecek ulang tiap 4 MiB selama transfer). Pada Linux (`volume_linux.go`), detail mount point, filesystem, dan device dibaca dari `/proc/self/fdinfo` dan `/proc/self/mountinfo` agar bind mount di namespace systemd tetap dikenali.

Untuk mencegah berkas sisa akibat proses berhenti mendadak, `publish_linux.go` membuat inode anonim `O_TMPFILE` dengan izin `0600` yang otomatis dilepas kernel apabila proses mati sebelum tuntas, lalu menerbitkannya dengan `linkat` setelah sinkronisasi dan perhitungan SHA-256 selesai. Pada filesystem atau sistem operasi yang tidak mendukung `O_TMPFILE` (`publish_other.go`), transfer menulis ke berkas sementara `.kidea-upload-*` (disembunyikan dari daftar) sebelum di-hard-link ke nama akhir tanpa menimpa berkas lama.

`GET` dan `HEAD` menggunakan `http.ServeContent` untuk ukuran dan rentang byte. Editor JSON terpisah membatasi pembacaan teks hingga 128 KiB dan menolak UTF-8 tidak valid serta byte nol. Metadata SMB/NFS di `shares.json` belum mengatur layanan pada host. Preview Node berjalan hanya di loopback dan menggunakan penyimpanan terpisah serta pemeriksaan kapasitas `fs.statfsSync`.
