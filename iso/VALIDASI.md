# KIDEA OS 0.3.0 Alpha — Hasil validasi 14 Desember 2026

## Rilis ISO awal

ISO amd64 berukuran 809.828.352 byte. SHA-256 `f4982970d79499ae2c1b15629afc735e54f1cb226260121ba1e414dcd9d19371`.

- Sumber Debian 13.8 amd64 netinst cocok dengan checksum resmi. Berkas KIDEA dan menu hasil remaster diekstrak kembali lalu dibandingkan dengan input build.
- QEMU BIOS dan UEFI mencapai pemilihan bahasa melalui menu Install KIDEA OS. Tangkapan layar tersedia di folder ini.
- Instalasi BIOS ke virtio kosong 10 GiB memakai kernel dan initrd Debian serta ISO KIDEA sebagai media. Pengujian menambahkan jawaban otomatis untuk VM ke initrd di RAM, termasuk DNS, partisi dan akun Linux. ISO distribusi tidak memuat jawaban otomatis tersebut. Instalasi interaktif penuh dan instalasi UEFI ke disk belum diuji.
- Setelah melepas ISO, VM melakukan boot dari disk dan memperoleh IP melalui DHCP. HTTPS pada port 8088 menampilkan halaman web dan menolak permintaan metrik anonim dengan 401.
- Kode konsol dapat mengaktifkan pemilik. Setelah QEMU ditutup dan dijalankan kembali dengan disk yang sama, sidik jari TLS tetap sama, setupRequired bernilai false dan login pemilik mengembalikan metrik versi 0.3.0. Permintaan pemadaman ACPI dari QEMU sempat timeout. Pemadaman fisik belum tervalidasi.
- Pengujian klien HTTP mencakup permintaan dengan identitas browser mobile dan pemeriksaan metadata viewport. Pemindaian QR, rendering browser smartphone, USB fisik, Secure Boot dan mini PC fisik belum diuji.
- Uji Go lintas paket, typecheck TypeScript dan build Vite lulus. Layanan dasar berjalan dengan akun kidea-svc. Docker, SMB, NFS serta backup data produksi di luar validasi ini.

## Pengembangan transfer biner setelah rilis ISO

Pada 14 Desember 2026, SHA-256 ISO lokal diperiksa ulang dan cocok dengan nilai di atas. Fitur transfer diuji terpisah. Paket `dev/KIDEA-0.3.0-transfer-dev-debian-amd64.tar.gz` berukuran 7.417.794 byte. SHA-256 `2462d8dae811c2e4ad838a80fbf1b4821be791bf12c6dc5c43694c9de1b404a4`. Sebanyak 116 berkas diekstrak ulang dan masing-masing dibandingkan dengan masukan build.

| Lingkungan | Hasil |
| --- | --- |
| Go 1.27.4 di Windows amd64 | `go test -count=1 ./...` dan `go vet ./...` lulus. Dengan `KIDEA_LARGE_TRANSFER=1`, unggah melalui HTTPS, restart proses daemon, login ulang dan unduh 536.870.929 byte menghasilkan SHA-256 yang sama, `92930ae9c77043b83ea460e3b36d3849939384895a3c99510e08d4ce76b609ff`. Uji symlink dilewati di Windows karena izin OS. |
| Linux amd64 di QEMU | Uji storage lulus termasuk symlink, tabrakan nama saat dua unggahan berlangsung, berkas kosong, jalur tidak valid, aliran terputus, pembatalan, ukuran berlebih berdasarkan panjang yang dinyatakan, dan perlindungan editor. |
| Daemon paket Debian di QEMU | `node iso/test-storage-linux.mjs --bundle` memeriksa checksum, mengambil daemon dan index.html dari arsip, lalu menjalankan daemon dua kali di RAM. Aktivasi, login, restart daemon dan transfer 4.194.321 byte lulus. SHA-256 `f919902a988057d2eca42c14ce3555e37d4679945cf9c95ac0a0b4872466fb8d` cocok dengan data sumber. |
| HTTP pada daemon Go | PUT, HEAD dan GET ditolak untuk anonim (401) dan viewer (403). Sesi admin dapat mengunggah (201), mengunduh (200), meminta rentang (206), serta menerima penolakan nama duplikat (409) dan tipe konten salah (415). |
| Web dan preview Node | TypeScript dan build Vite lulus. `node tests/preview-transfer.mjs` lulus dengan data sementara. Chrome desktop dalam bingkai 390 × 844 menampilkan pintasan File Saya, folder Media, tombol Unggah dan Unduh, nama Unicode dan pesan penolakan editor untuk berkas besar. |

QEMU memakai kernel dan initrd installer, loopback, tanpa disk dan tanpa NIC eksternal. Restart daemon menggunakan direktori sementara yang sama. Pengujian ini belum mencakup instalasi paket oleh systemd, batas memori unit layanan, boot ulang mini PC, transfer melalui Wi-Fi, pemilih berkas pada ponsel, interaksi pembatalan di browser, maupun unggahan penuh 8 GiB. Gunakan [panduan uji fisik](PANDUAN.md#uji-transfer-di-mini-pc).

## Pengembangan kapasitas volume, O_TMPFILE, dan inventaris mount

Paket uji [dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz](dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz) dibuat pada 14 Desember 2026 dengan ukuran **7.427.220 byte** dan SHA-256 `bb8de4defd2cf580d801a3098a2a58f71eab21840b61c5f6a35cc5eb7ef50681`. Sebanyak **116 berkas** diekstrak ulang oleh `iso/build-dev.mjs` dan seluruh SHA-256 hasil ekstraksi cocok dengan masukan build.

| Lingkungan | Hasil |
| --- | --- |
| Go di Windows amd64 | `go vet ./...` (target Windows dan cross-compile `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`) lulus. `go test -count=1 ./...` di luar pembatasan sandbox hard-link lulus penuh pada seluruh paket (`kidead`, `internal/apps`, `internal/auth`, `internal/storage`, `internal/system`). Uji `KIDEA_LARGE_TRANSFER=1` (512 MiB) tidak dijalankan ulang pada putaran ini. |
| Linux amd64 di QEMU (`node iso/test-storage-linux.mjs --bundle`) | Checksum paket `bb8de4defd2cf580d801a3098a2a58f71eab21840b61c5f6a35cc5eb7ef50681` terverifikasi dan daemon dijalankan dari arsip paket Debian tanpa tes yang dilewati (`SKIP` = 0). `storage.test` lulus termasuk `TestTransferRejectsSymlink`, `TestBindMountByID`, `TestInterruptedAnonymousUpload` (`O_TMPFILE`), `TestDestinationCapacity` (`tmpfs` `/tmp` `100.663.296` byte, `reserveBytes` `5.033.164`, `uploadBytes` `95.617.844`), `TestUploadReservations`, `TestCapacityLostDuringTransfer`, dan `TestUnknownAndReadOnlyVolume`. `system.test` lulus (`TestInventory`, `TestInventoryMountTree`). `TestHTTPSOnboarding` mencatat `HTTP 507 pada volume uji 96 MiB`, lalu transfer 4.194.321 byte + restart daemon + verifikasi SHA-256 `f919902a988057d2eca42c14ce3555e37d4679945cf9c95ac0a0b4872466fb8d` lulus (`KIDEA_LINUX_PASS`). |
| Web dan preview Node | `tsc --noEmit` dan `vite build` lulus. `node tests/preview-transfer.mjs` lulus (`PASS preview: unggah, konflik, HEAD, Range, editor, SHA-256, jalur NAS`), termasuk verifikasi `nasVolume` pada `/api/storage/overview` dan `volume` pada `/api/storage/files?path=/Media`. Endpoint `http://localhost:8088` terverifikasi mengembalikan metadata volume NTFS host. |

Cakupan yang **belum teruji**: instalasi ke mini PC fisik, boot/pemadaman listrik fisik, UI browser langsung atas komponen `VolumeCapacityBanner` dan pohon `physicalDrives`, pemindaian QR serta browser ponsel fisik, maupun integrasi layanan SMB/NFS/Docker dan backup produksi.
