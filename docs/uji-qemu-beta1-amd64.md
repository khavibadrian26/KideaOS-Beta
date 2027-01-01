# Uji ISO KideaOS 0.5.0-beta.1 amd64 di QEMU

Uji pada 1 Januari 2027 menggunakan ISO rilis `KIDEA-OS-0.5.0-beta.1-39b12fc78cfd-amd64.iso` sebagai CD-ROM. SHA-256 ISO adalah `8f996bff9a0fe554e71d02dcdaff79434f5a727765ce3d8ed15823684725d8a9`. Paket Linux yang tertanam cocok dengan checksum di ISO dan mencantumkan commit `98aa677970d4` pada manifest.

| Pemeriksaan | Hasil |
| --- | --- |
| Boot BIOS dan UEFI | Kedua VM menampilkan menu rilis. Setelah menekan Enter pada entri pertama, keduanya masuk ke Debian Installer. Dengan RAM 768 MiB, installer menampilkan pemberitahuan mode memori rendah. |
| Instalasi profil Dasar | VM BIOS terpisah memakai RAM 1 GiB dan satu disk virtio kosong 10 GiB. Uji memuat kernel dan initrd dari ISO, menambahkan jawaban otomatis pada initrd uji, dan memakai profil Dasar dari media tanpa mirror. Installer memasang GRUB lalu mematikan VM. |
| Boot BIOS dari disk | VM dinyalakan kembali dengan disk hasil instalasi dan ISO dilepas. Dashboard HTTPS mengembalikan HTTP 200 dan halaman memuat metadata viewport. |
| Aktivasi dan akses awal | Status autentikasi mengembalikan HTTP 200 dengan `setupRequired=true` dan sesi anonim. Permintaan anonim ke `/api/system/metrics` mendapat HTTP 401. |

Klien mengakses port yang diteruskan ke loopback host dengan sertifikat lokal VM. Instalasi penuh UEFI, profil NAS dan App Store, serta pengujian perangkat fisik masih terbuka.
