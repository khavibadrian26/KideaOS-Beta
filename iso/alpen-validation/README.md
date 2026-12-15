# KIDEA OS 0.3.0 Alpha — Alpen

Pengujian pada 14 Desember 2026 memakai QEMU 11.1.93, emulasi TCG amd64, 2 vCPU dan RAM 1.536 MiB untuk VM instalasi. Build ini mempertahankan versi daemon 0.3.0 dan memakai antarmuka Alpen pada Mode Sederhana.

## Media

[ISO Alpen](../KIDEA-OS-0.3.0-Alpen-amd64.iso) berukuran 809.828.352 byte. [SHA-256](../KIDEA-OS-0.3.0-Alpen-amd64.iso.sha256) yang dihitung ulang cocok dengan hasil build.

```text
1291d48ca6b96deb1f23fd77ccaf5495c1ed7a49456b8f8ee4899e943af3554c
```

Skrip build memeriksa hash ISO sumber Debian 13.8 amd64. Setelah remaster, semua 114 berkas di /kidea dan dua konfigurasi menu boot diekstrak ulang dan cocok dengan input. Checksum ISO rilis awal tetap sama. Pengujian Go pada host Windows lulus.

## Hasil QEMU

| Pemeriksaan | Hasil |
| --- | --- |
| [BIOS](menu-bios.png) | Menu Install KIDEA OS membuka [pemilihan bahasa](installer-bios.png). |
| [UEFI dengan OVMF](menu-uefi.png) | Menu GRUB membuka [pemilihan bahasa](installer-uefi.png). |
| Instalasi BIOS | Instalasi ke disk virtio QCOW2 kosong 10 GiB selesai. Installer mematikan VM dan QEMU keluar dengan kode 0. Pemeriksaan qemu-img tidak menemukan kesalahan. |
| Boot dari disk | Tanpa ISO, VM memuat Linux 6.12.117+deb13-amd64 dan memperoleh alamat DHCP. HTTPS aktif pada port 8088. Seluruh 105 berkas frontend yang dilayani VM identik dengan web/dist. |
| [Aktivasi pemilik](activation.png) | Instalasi baru meminta aktivasi. Permintaan metrik anonim menerima HTTP 401. Aktivasi dan login lewat Chrome berhasil. Metrik setelah login mengembalikan HTTP 200 dan versi 0.3.0. |
| [Alpen desktop](alpen-desktop.png) | Chrome 1440 × 1000 menampilkan delapan pintasan satu baris dan tiga panel status. |
| [Alpen layar sempit](alpen-mobile.png) | Chrome 390 × 1080 menampilkan dua baris berisi empat pintasan dan panel bertumpuk. Tidak ada luapan horizontal halaman pada kedua ukuran. |
| Navigasi dan transfer | Pencarian File Saya menyisakan satu pintasan. File Saya, kembali ke beranda, dan Area Lanjutan berhasil dibuka. Unggah dan unduh melalui API dengan sesi pemilik berhasil. Isi 65.536 byte cocok. |

## Batas pengujian

Uji boot optik memakai ISO langsung. Uji instalasi otomatis BIOS memakai kernel dan initrd yang diekstrak dari ISO Alpen, dengan jawaban khusus VM ditambahkan ke initrd uji. ISO distribusi tetap meminta pilihan disk dan konfirmasi partisi. Uji aplikasi memakai disk virtual dalam mode snapshot dan penerusan HTTPS hanya di localhost. Akun dan data uji bersifat sementara.

Instalasi penuh UEFI, Secure Boot, USB fisik, mini PC fisik, dan browser ponsel fisik belum diuji. Tampilan sempit merupakan simulasi ukuran layar di Chrome desktop.

**Pemadaman ACPI belum lulus.** Setelah pengujian antarmuka, VM yang menjalankan sistem terpasang tidak mati dalam 90 detik setelah perintah system_powerdown. QEMU ditutup melalui monitor dan perubahan disk sementara dibuang. Pemadaman otomatis installer sebelumnya berhasil.
