# KIDEA OS 0.3.0 Alpha — Mini PC dan smartphone

## Pilihan A — USB untuk mini PC kosong

Installer menggunakan Debian 13.8 netinst amd64. Gunakan komputer Intel atau AMD 64-bit, kabel LAN ke router dengan DHCP, keyboard, monitor, flashdisk kosong minimal 2 GB dan SSD uji kosong. Sediakan koneksi internet untuk paket Debian. Jangan gunakan perangkat ARM. Cadangkan semua data penting dan lepaskan drive data lain sebelum memulai.

1. Unduh ISO beserta berkas .sha256. Di PowerShell jalankan `Get-FileHash .\KIDEA-OS-0.3.0-amd64.iso` dan cocokkan dengan isi berkas .sha256.
2. Tulis ISO ke USB dengan Rufus dalam mode DD jika ditanya. Isi flashdisk akan terhapus.
3. Boot mini PC lewat USB. Pilih **Install KIDEA OS 0.3.0**. Pilih bahasa, keyboard, jaringan dan zona waktu. Sambungkan LAN terlebih dahulu.
4. Buat akun Linux untuk perawatan. Pilih nama selain kidea-svc. Akun ini berbeda dari pemilik dashboard.
5. Pilih disk berdasarkan model dan kapasitas. Untuk disk kosong, pilih partisi terpandu dan satu partisi data utama. Opsi seluruh disk menghapus isinya. Periksa ulang ringkasan partisi sebelum mengonfirmasi. Batalkan jika ragu.
6. Pilih mirror Debian yang dapat diakses. Installer menyalin KIDEA dari USB pada tahap akhir. Jika ada pesan kegagalan preseed atau perintah akhir, jangan anggap instalasi selesai.
7. Pasang GRUB pada disk sistem, cabut USB saat diminta lalu reboot. Tunggu server menerima IP. Konsol pertama menampilkan QR. Gunakan Ctrl+Alt+F2 untuk login Linux atau Ctrl+Alt+F1 untuk kembali.

## Pilihan B — Debian amd64 yang sudah terpasang

Paket ini untuk Debian bersih dengan systemd dan tanpa instalasi KIDEA sebelumnya. Jalur ini tidak mengubah partisi dan tidak mengganti konsol login. Salin arsip dan checksum ke Debian, lalu jalankan dari folder yang sama.

```sh
sha256sum -c KIDEA-0.3.0-debian-amd64.tar.gz.sha256
tar -xzf KIDEA-0.3.0-debian-amd64.tar.gz
sudo sh kidea/install-debian.sh
```

Lanjutkan hanya jika checksum cocok. Tekan Ctrl+C untuk menutup layar QR setelah aktivasi. Untuk menampilkan QR lagi, jalankan `sudo -u kidea-svc /usr/local/bin/kidead --console --data-dir /var/lib/kidea`.

## Aktivasi ponsel

1. Sambungkan Android, iPhone, atau perangkat HarmonyOS ke Wi-Fi privat pada LAN yang sama. Jaringan tamu sering mengisolasi perangkat.
2. Pindai QR dengan kamera atau ketik alamat layar lengkap di browser, misalnya `https://192.168.1.100:8088`. Gunakan alamat mini PC Anda sendiri. QR hanya berisi URL.
3. Server membuat sertifikat lokal unik. Peramban dapat memperingatkan bahwa penerbitnya tidak dipercaya. Cocokkan SHA-256 sertifikat dengan layar fisik lewat detail sertifikat di perangkat tepercaya. Jika detail tidak tersedia, gunakan komputer tepercaya untuk verifikasi dan siapkan sertifikat tepercaya sebelum mengirim kredensial. Jangan abaikan ketidakcocokan.
4. Masukkan kode pemilik pada layar, buat nama akun 3–48 karakter ASCII dan kata sandi unik. Kode berubah saat layanan diulang sebelum aktivasi. Sesudah aktivasi gunakan akun yang sama di perangkat lain.
5. Coba buka dashboard dan Storage, keluar dan masuk kembali. Restart mini PC lalu pastikan akun dan data uji tetap tersedia sebelum memindahkan data penting. Gunakan reservasi DHCP agar alamat IP stabil.

## Uji transfer di mini PC

Fitur ini ada di [paket pengembangan Debian amd64](dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz) dan [berkas checksum](dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz.sha256). ISO dan arsip rilis awal di atas belum memuatnya. Paket ini sudah mencakup transfer biner streaming, `O_TMPFILE` di Linux, serta pemeriksaan kapasitas volume siap unggah (`507`/`503`/`403` read-only), dan dapat diuji tanpa instalasi permanen termasuk pada mini PC yang sudah menjalankan KIDEA. Gunakan data uji dan jaringan privat.

Salin kedua berkas ke direktori kosong milik akun Linux biasa. Periksa checksum sebelum mengekstrak. Jika hasilnya gagal, jangan lanjutkan.

```sh
umask 077
sha256sum -c KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz.sha256 &&
  tar -xzf KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz &&
  chmod 700 kidea/kidead
```

Jalankan dari direktori yang sama. Pastikan `uji-data` belum ada pada percobaan pertama. Port 18088 dan direktori ini memisahkan pengujian dari layanan 8088 serta `/var/lib/kidea`.

```sh
umask 077
mkdir -p ./uji-data
./kidea/kidead --https --port 18088 --web-dir ./kidea/web --data-dir ./uji-data
```

Biarkan proses berjalan. Dari terminal kedua di direktori yang sama, tampilkan QR, kode pemilik dan sidik jari sertifikat.

```sh
./kidea/kidead --console --port 18088 --data-dir ./uji-data
```

1. Ikuti langkah aktivasi ponsel dengan URL dari konsol uji. Gunakan jendela privat terpisah jika layanan utama memakai alamat IP yang sama. Pastikan alamat menggunakan port **18088** dan sidik jari cocok sebelum masuk.
2. Di **File Saya → Media → Unggah**, pilih foto dan video uji. Pastikan ruang disk cukup. Biarkan tab aktif. Buka **Rincian berkas dan SHA-256** setelah selesai.
3. Unggah ulang nama yang sama. Harus muncul pesan konflik dan salinan pertama tetap utuh. Batalkan unggahan lain sebelum selesai, lalu muat ulang daftar. Berkas parsial tidak boleh muncul.
4. Hentikan konsol dan daemon uji dengan Ctrl+C di masing-masing terminal. Jalankan kembali kedua perintah dengan direktori data yang sama. Pastikan sidik jari tetap, aktivasi tidak diminta lagi, dan akun pemilik bisa masuk. Ulangi setelah reboot mini PC untuk memeriksa persistensi fisik.
5. Tekan ikon **Unduh** untuk mengambil berkas dari folder Media. Bandingkan SHA-256 berkas asli, nilai yang ditampilkan saat unggahan selesai, dan berkas hasil unduhan. Di Linux gunakan `sha256sum` dan di Windows gunakan `Get-FileHash`. Catat ukuran, hasil, model mini PC dan browser ponsel tanpa menyertakan kode aktivasi, kata sandi atau kunci privat.

Untuk instalasi permanen pada **Debian uji bersih** dengan systemd, jalankan `sudo sh kidea/install-debian.sh` setelah verifikasi dan ekstraksi di atas. Jalur ini memakai port 8088 dan akun layanan sendiri. Data percobaan di `uji-data` tetap terpisah. Installer menolak instalasi KIDEA yang sudah ada.

## Diagnostik lokal

```sh
hostname -I
systemctl status kidead
sudo journalctl -u kidead -b --no-pager -n 40
sudo cat /var/lib/kidea/activation-code
sudo openssl x509 -in /var/lib/kidea/server.pem -noout -fingerprint -sha256
```

Berkas kode hanya ada sebelum aktivasi. Jangan membagikan server.pem karena di dalamnya terdapat kunci privat. Setelah mengganti alamat IP, sertifikat lama mungkin tidak cocok. Jangan membuka port 8088 langsung ke internet.

## Batas versi

Dashboard berbasis web. Installer dasar tidak mengaktifkan akses Docker, Samba atau NFS. Daemon memakai akun layanan terbatas, tanpa akses root atau grup docker. Integrasi disk lanjutan dan backup otomatis belum siap. Gunakan data uji. Jangan mengandalkan status backup pada dashboard sebagai bukti cadangan.
