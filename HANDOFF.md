# KIDEA OS — lanjutan di Antigravity

Gunakan bahasa Indonesia. Buka folder ini sebagai root proyek. Baca README.md, ARCHITECTURE.md, iso/PANDUAN.md dan iso/VALIDASI.md. Periksa kondisi file terbaru sebelum mengubah kode. Folder `kidea` ini merupakan root Git bersama Antigravity dan Codex.

## Glass Horizon di Windows dan WSL2 · 16 Desember 2026

- Antigravity dan Codex menggunakan checkout yang sama di `C:\Users\Digitalisasi\.gemini\antigravity\scratch\kidea` pada cabang `tahap-2-nas-smb`. Perubahan lokal frontend ada di `web/src/`. Periksa juga file baru yang belum masuk Git. [Prompt final](<docs/glass-horizon/KideaOS - Prompt Antigravity Glass Horizon.md>) dan [acuan HTML](<docs/glass-horizon/KideaOS - Glass Horizon.html>) tersedia di proyek.
- [Beranda Sederhana](http://localhost:8088/#simple/dashboard) dan [Ringkasan Lanjutan](http://localhost:8088/#advanced/dashboard) dilayani oleh `kidead.service` di Ubuntu WSL2. Akses Lanjutan memerlukan hak admin. Docker dan layanan Go yang sudah ada tetap berjalan. Frontend tidak memerlukan Vite atau Node saat digunakan.
- Build dari `web/dist/` sudah disalin ke `/home/kidea_os/dist-linux/web/dist/` di Ubuntu. Seluruh 113 file cocok berdasarkan SHA-256. HTTP menyajikan `index-BDehlGY3.js`, `index-QaB_VNOo.css` dan favicon yang sama dengan build lokal. Cadangan frontend sebelumnya ada di `/home/kidea_os/dist-linux/web/before-glass-horizon.0taOW7E3/dist/`. Aset versi lama tetap tersedia untuk tab yang masih terbuka.
- Sinkronisasi ini berlaku untuk build tanggal tersebut. Sesudah perubahan frontend berikutnya, jalankan pemeriksaan TypeScript dan `npm.cmd run build` di `web/`, lalu salin hasilnya ke direktori web WSL di atas. Salin aset sebelum mengganti `index.html`. Layanan WSL membaca salinan terpisah. Paket distribusi Windows, ISO, biner Go, API dan data NAS tidak diubah.
- Dock desktop berukuran 565 × 72 px, tinggi 65 px pada layar pendek dan 68 px di HP dengan lima tujuan. Antarmuka membedakan progres demo dan live, akses viewer dan admin, serta salinan dan uji pemulihan. Belum ada penanda folder sistem pada `FileItem`, sehingga Mode Sederhana menyembunyikan Hapus untuk folder tingkat teratas.

## Status terakhir

- v0.3.0 Alpha berbasis Debian 13.8 amd64. Installer ada di iso/KIDEA-OS-0.3.0-amd64.iso bersama checksum. Build menggunakan iso/make-installer.py dan xorriso.
- Backend Go ada di kidead/, UI React TypeScript di web/. Layanan kidea-svc menyajikan HTTPS port 8088 dengan sertifikat lokal. Konsol menampilkan QR alamat LAN dan kode aktivasi satu kali. Akun disimpan di SQLite.
- QEMU berhasil membuka installer BIOS dan UEFI. Instalasi otomatis khusus VM melalui BIOS, boot dari disk, aktivasi dan login ulang lulus. Pemadaman ACPI sempat timeout. Belum ada bukti tes mini PC fisik, instalasi UEFI penuh, Secure Boot, pemindaian QR atau browser ponsel fisik.
- Di Windows, `.\start-kidea.ps1` menjalankan layanan yang sudah terpasang di Ubuntu WSL2 pada port 8088. Opsi `-Preview` menjalankan simulasi Node terpisah pada port 8089. Jaga data pengguna di `kidea-data/` dan `kidea-preview-data/`.

## Progres setelah ISO v0.3.0 — 14 Desember 2026

- Transfer biner streaming serta pemeriksaan kapasitas volume, `O_TMPFILE` di Linux, dan inventaris pohon mount disk kini tersedia di kode sumber, preview Node, UI React, dan paket uji `iso/dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz`. ISO dan paket rilis awal tetap utuh. Versi yang ditampilkan daemon masih `0.3.0`. Jangan menyatakan `v0.4.0` sudah dirilis.
- Daemon Go melayani `PUT/GET/HEAD /api/storage/transfer` khusus admin (`kidead/transfer.go`, `kidead/internal/storage/transfer.go`, `volume.go`, `volume_linux.go`, `volume_windows.go`, `publish_linux.go`, `publish_other.go`, `nas.go`). Unggah maksimal 8 GiB per berkas, tanpa penimpaan, memesan kapasitas per `deviceId` setelah menyisakan ruang pengaman (`min(5%, 512 MiB)`), memakai `O_TMPFILE` di Linux sebelum `linkat` (dengan fallback `.kidea-upload-*`), membaca detail bind mount via `/proc/self/fdinfo` dan `/proc/self/mountinfo`, serta mengembalikan HTTP `507` (ruang penuh), `503` (kapasitas tak terbaca), atau `403` (read-only). Editor teks tetap menolak berkas lebih dari 128 KiB, UTF-8 tidak valid, dan byte nol.
- Inventaris disk Linux di `kidead/internal/system/inventory.go` menggunakan `lsblk --tree` untuk menyertakan partisi, LVM/RAID, `maj:min`, `fstype`, dan `mountpoints`.
- UI React (`web/src/components/ui/FileTransfers.tsx`, `MyFilesView.tsx`, `FilesWindowContent.tsx`, `StorageView.tsx`, `api.ts`) menampilkan informasi ruang siap unggah (`VolumeCapacityBanner`), menonaktifkan unggahan ketika kapasitas tak terbaca / penuh / read-only, merender cabang blok/mount pada Storage, dan mempertahankan pesan error `403`/`503`/`507` dari server. Navigasi internal tidak menghentikan unggahan; penutupan tab atau logout menghentikan antrean.
- Uji Windows (`go test -count=1 ./...`, `node tests/preview-transfer.mjs`) dan uji Linux di QEMU (`node iso/test-storage-linux.mjs --bundle` termasuk `O_TMPFILE`, bind-mount ID, pohon `lsblk`, dan HTTP `507` pada volume `tmpfs` 96 MiB) seluruhnya lulus. Lihat `iso/VALIDASI.md` untuk cakupan dan pengecualian.

## Langkah berikut yang disarankan

Prioritas pertama adalah menuntaskan validasi fisik mini PC dan smartphone. Ikuti `iso/PANDUAN.md` bagian uji transfer, termasuk port uji `18088`. Catat koneksi LAN, verifikasi sertifikat, aktivasi melalui QR, unggahan beberapa berkas, pembatalan, integritas setelah reboot, serta instalasi UEFI dan pemadaman fisik. Jangan mencampur hasil uji ISO lama dengan paket pengembangan `storage-dev`.

Untuk v0.4.0, lanjutkan pengelolaan SMB/NFS aktual dengan izin terbatas (daemon & UI berbagi masih membaca metadata `shares.json`), aktivasi Docker terukur, serta backup produksi terjadwal.

Untuk verifikasi, jalankan `npm.cmd run build` dan `node_modules/.bin/tsc.cmd --noEmit` di `web/`, lalu `go test -count=1 ./...` dan `go vet ./...` di `kidead/` (catatan Windows: tes hard-link perlu berjalan di luar pembatasan sandbox `CreateHardLink`). Di root, gunakan `node tests/preview-transfer.mjs`, `node iso/build-dev.mjs`, dan `node iso/test-storage-linux.mjs --bundle`. Persyaratan ada di `README.md`.
