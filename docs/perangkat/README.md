# Matriks kompatibilitas perangkat KideaOS

Tujuh target Tier 1 dijadwalkan untuk pengujian setiap rilis. Seluruh hasil di bawah menunggu Fase Uji Fisik Terpadu. Ganti nama target generik dengan model, revisi papan atau model host VM saat perangkat tersedia.

| Target Tier 1 | Arsitektur KideaOS | Pasang | Reboot dan data bertahan | Login dari HP | SMB dari klien LAN | Disk USB | Backup dan restore | RAM idle (MiB) | Daya idle (W) | Rilis, tanggal, bukti |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Mini PC x86, UEFI | amd64 | — | — | — | — | — | — | — | — | — |
| PC atau server x86, BIOS lama | amd64 | — | — | — | — | — | — | — | — | — |
| Raspberry Pi 4, RAM 8 GB, SSD USB | arm64 | — | — | — | — | — | — | — | — | — |
| Raspberry Pi 5, SSD USB | arm64 | — | — | — | — | — | — | — | — | — |
| Papan RK3588 | arm64 | — | — | — | — | — | — | — | — | — |
| VM Hyper-V, Windows Pro dengan switch eksternal | amd64 atau arm64 sesuai host | — | — | — | — | — | — | — | — | — |
| VM macOS, Apple Silicon | arm64 | — | — | — | — | — | — | — | — | — |

**Cara mengisi.** Tanda **—** berarti belum diuji. Isi hasil fungsi dengan **Lulus**, **Gagal** atau **Tidak berlaku** beserta alasannya. Untuk hasil per model dan arsitektur yang berbeda, tambahkan baris. Tautkan catatan uji yang memuat tanggal, versi dan commit, nama image, firmware atau versi OS host, media pemasangan, serta temuan yang perlu ditindaklanjuti.

Gunakan berkas uji yang sama untuk memeriksa persistensi setelah reboot, baca/tulis SMB dari perangkat kedua, dan kecocokan isi setelah restore. Periksa pemasangan dan akses disk USB sesuai kemampuan host. Untuk pengukuran idle, catat layanan yang aktif, RAM yang digunakan dan alat ukur daya. Pada VM, bedakan RAM tamu dari pembacaan watt seluruh host.

Tier 0 diperuntukkan bagi perangkat referensi **KideaNAS**. Detail model dan alur pemasangannya menunggu keterangan tim perusahaan. Tier 2 mencatat hasil komunitas per model. Tier 3 mendapat dukungan upaya terbaik.

## Katalog aplikasi dan arsitektur

`GET /api/apps` memakai arsitektur daemon pada server, termasuk arsitektur tamu Linux dalam VM. Entri katalog yang deklarasi `architectures`-nya tidak cocok disembunyikan. Jika sudah terpasang, entri tersebut tetap muncul dengan `installed: true` dan `archCompatible: false`. Di UI, buka **Aplikasi Terpasang** untuk mengelolanya. Jumlah dan kategori pada `/api/appstore/status` merujuk pada katalog yang cocok untuk host.

Filter menggunakan metadata image dalam katalog bawaan atau manifes repositori tersinkron. Untuk manifes lama tanpa deklarasi arsitektur, parser memakai nilai bawaan `amd64` dan `arm64`. Lihat [matriks 10 aplikasi inti](../matriks-uji-10-aplikasi-inti.md) untuk hasil uji alur aplikasi dan [lembar uji fisik 0.4](../uji-fisik-0.4-beta-internal.md) untuk prosedur USB, SMB dan pemulihan.
