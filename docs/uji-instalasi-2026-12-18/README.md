# Seberapa mudah memasang dan memakai KideaOS?

**18 Desember 2026 · KideaOS 0.3.0 Alpha · Audit teknis untuk pengembangan**

**Kesimpulan untuk pemilik server.** Begitu server sudah siap, tugas harian seperti membuka folder dan mengunggah berkas cukup mudah. Pengguna yang mulai dari komputer kosong masih perlu menguasai pembuatan USB, menu boot, pemilihan disk dan pemeriksaan sertifikat. Pengguna yang mengandalkan tautan publik dalam panduan bahkan bisa berhenti sebelum memperoleh installer.

Untuk uji coba saat ini, jalur yang paling praktis adalah satu server Debian dengan paket KIDEA lokal terbaru yang disiapkan teknisi. Pemilik kemudian membuat akun sendiri dan menggunakan browser di komputer atau HP. Bila pemilik ingin memasang sendiri dari USB, gunakan SSD kosong khusus uji dan [panduan ISO](../../iso/PANDUAN.md). Periksa dahulu fitur yang termasuk dalam ISO tersebut.

Penilaian ini berdasarkan percobaan teknis dan pemeriksaan antarmuka. Belum ada peserta awam yang diobservasi. Waktu pengujian otomatis tidak mengukur kecepatan belajar manusia.

## 1. Jalur yang tersedia untuk enam OS

**Mudah** berarti langkah di layar cukup setelah alamat server dan koneksi tepercaya tersedia. **Sedang** memerlukan bantuan awal atau perintah terminal yang sudah disiapkan. **Sulit** melibatkan beberapa keputusan teknis atau pemulihan manual. **Belum dinilai** berarti bukti belum memadai untuk menyimpulkan pengalaman pengguna pada perangkat itu.

| Sistem | Memasang komponen server | Memakai KideaOS sesudah server siap | Bukti dan batas |
|---|---|---|---|
| Windows 11 | **Sulit dari nol.** Peluncur mengharapkan Ubuntu WSL2, systemd, Docker dan KIDEA sudah ada. | **Mudah dari PC yang sama** pada konfigurasi yang diuji. Akses dari HP ke WSL masih memerlukan penyiapan jaringan. | Windows 11 Pro Education, peluncur nyata dan Chrome. Belum menguji pemasangan WSL dari Windows kosong. |
| Linux | **Sedang** dengan paket yang sesuai dan APT sehat. **Sulit** saat harus memperbaiki sumber paket. | **Mudah** lewat browser setelah sertifikat dipercaya. | Pemasangan ke Debian 13.8 amd64 di VM, Chromium di Ubuntu 26.04.1 WSL2 dan uji daemon ARM64 dengan emulasi. Belum mewakili semua distribusi. |
| macOS | **Sulit** jika Mac harus menjalankan server. Jalur yang masuk akal adalah VM Linux sesuai arsitektur. Tidak ada installer server macOS dalam proyek. | Login, folder dan unggah berhasil pada profil desktop WebKit. Unduhan HTTPS perlu diuji di Safari asli. | WebKit di Windows dengan profil Desktop Safari. Mac Intel, Apple Silicon dan pemasangan ke Dock belum diuji. |
| Android | Tidak tersedia paket server Android. | Login dan transfer mudah pada simulasi sentuh. Pilihan pemasangan aplikasi web bergantung pada browser dan sertifikat. | Chrome di Windows dengan profil Pixel 7. Kamera, pemilih berkas Android dan ikon layar utama belum diuji. |
| iOS | Tidak tersedia paket server iOS. | Login dan unggah berhasil pada profil iPhone. Pengunduhan ke app File perlu verifikasi. | WebKit di Windows dengan profil iPhone 13. Belum menjalankan Safari iOS atau memasang ikon di iPhone. |
| HarmonyOS | Tidak tersedia paket server HarmonyOS. | **Belum dinilai di perangkat asli.** Gunakan browser sebagai jalur percobaan. | Chrome dengan layar sentuh sempit dan penanda HarmonyOS sintetis hanya menguji tata letak serta pilihan panduan. Mesin browser Huawei dan HarmonyOS NEXT belum diuji. |

Kode pembungkus desktop dalam [panduan desktop](../../desktop/README.md) masih berupa instruksi pengembangan Tauri. Menambahkan ikon web ke Dock atau layar utama tetap memerlukan koneksi ke server. Ketersediaan biner Linux ARM64 sendiri tidak membuktikan dukungan macOS atau sistem ponsel.

## 2. Pengalaman pemasangan dari nol

### Mengambil installer

Pada akses tanpa login dari lingkungan uji, tujuh permintaan GET menghasilkan HTTP 404. Permintaan mencakup [skrip di README](https://raw.githubusercontent.com/khavibadrian26/KideaOS-Beta/main/scripts/install-kidea.sh), [metadata rilis terbaru](https://api.github.com/repos/khavibadrian26/KideaOS-Beta/releases/latest), kedua arsip Linux dan kedua checksum di jalur `releases/latest/download/`, serta nama ISO lokal pada jalur yang sama. URL ISO tersebut adalah kandidat yang diperiksa. [Workflow rilis](../../.github/workflows/release.yml) saat ini mencantumkan paket Linux dan checksum, tanpa ISO.

Hasil ini hanya memastikan pengguna anonim tidak dapat memperoleh berkas dari alamat yang diuji saat audit. Penyebabnya bisa berupa hak akses, lokasi, atau ketersediaan rilis. Seluruh uji berikutnya memakai berkas lokal.

### Server kosong Intel/AMD

| Percobaan | Hasil yang diamati |
|---|---|
| Boot USB virtual UEFI, 1.024 MiB RAM | ISO asli tanpa modifikasi mencapai menu bahasa. Memilih Bahasa Indonesia menampilkan [halaman lokasi dalam Bahasa Indonesia](usb-indonesia.png). Uji ini berhenti di pilihan lokasi. |
| Boot USB virtual UEFI, 544 MiB RAM | Installer menampilkan [peringatan memori rendah](usb-ram-rendah.png) dan menyatakan proses akan berlanjut dalam bahasa Inggris. Dua titik uji ini tidak menetapkan syarat RAM minimum. |
| Pemasangan UEFI pada disk kosong | QEMU 10.2.1 dengan KVM, OVMF, 2 vCPU, RAM 896 MiB dan disk virtual 12 GiB. Proses installer sampai mati memakan **244,5 detik** dalam satu percobaan otomatis. |
| Menyalakan tanpa ISO | Debian 13.8 boot dalam UEFI. Layanan KIDEA dan konsol aktif. Akses metrik anonim mendapat 401. Aktivasi pemilik, login dan pembacaan metrik mendapat 200. Setelah dimatikan dan dinyalakan lagi, sertifikat tetap sama, akun dapat login dan aktivasi tidak diminta lagi. |

Uji pemasangan penuh menggunakan kernel dan initrd installer Debian yang dimuat langsung, ISO sebagai media, jawaban otomatis sementara untuk partisi, jaringan, akun serta akses SSH uji. Mirror jaringan dilewati dalam pengujian ISO. USB virtual dan pemasangan penuh diuji terpisah. Belum ada pengukuran dari penulisan USB fisik sampai login manusia. Secure Boot dan perangkat keras asli belum diuji.

Pengguna awam perlu mengenali akun Linux untuk perawatan dan akun pemilik untuk dashboard. Kesalahan paling mahal adalah memilih disk yang berisi data. Opsi memakai seluruh disk dapat menghapus isinya. Gunakan SSD uji kosong dan lepaskan disk data lain sebelum mencoba.

### Perbedaan media yang sama-sama bernomor 0.3.0

| Fitur | ISO awal lokal | Paket Linux hasil build terbaru |
|---|---|---|
| Dashboard HTTPS dan aktivasi | Lulus | Lulus |
| Manifest aplikasi web dan service worker | Kedua URL mengembalikan HTML 511 byte yang sama ukurannya dengan halaman utama, meskipun status HTTP 200. | Manifest JSON 1.987 byte dan JavaScript 3.500 byte dilayani dengan tipe yang benar. |
| Docker dan Samba | Keduanya tidak aktif di VM ISO. Versi awal media juga tidak menyertakan biner helper baru. | Docker, Compose, Samba, helper dan daemon tersedia usai pemasangan berhasil. |
| Transfer biner baru | [Panduan versi awal](../../iso/PANDUAN.md) menyatakan fitur belum termasuk. | Unggah 65.553 byte mendapat 201. Unduh mendapat 200 dan isinya identik. |

**Dampaknya**, pemilik yang memilih USB karena paling mudah justru menerima kemampuan lebih terbatas. Versi di layar saja belum cukup untuk mengetahui fitur yang tersedia. ISO Alpen tidak diuji ulang pada audit ini.

### Paket Linux di Debian bersih

1. VM kedua memakai Debian 13.8 amd64 UEFI tanpa KIDEA. Instalasi awal Debian melewati mirror. Sumber APT masih memuat CD-ROM. Saya menambahkan mirror jaringan yang valid dan membiarkan entri CD-ROM untuk menguji kondisi setelah media dilepas.
2. Installer standar dengan arsip lokal lolos checksum. Perintah APT berhenti setelah 7 detik dengan kode 100 akibat sumber CD-ROM. Akun layanan dan biner sudah dibuat, sedangkan keempat layanan belum aktif.
3. Setelah entri CD-ROM dinonaktifkan **di VM uji** dan mirror tetap tersedia, menjalankan ulang perintah yang sama terdeteksi sebagai upgrade. Percobaan kedua berhasil dalam **76 detik**. Angka ini mengecualikan pemasangan Debian, perbaikan APT dan aktivasi. Kecepatan jaringan dan cache juga memengaruhi hasil.
4. Login dan pemeriksaan API menunjukkan Docker tersedia, 183 entri katalog, dan Samba terpasang serta berjalan. Setelah VM dimatikan dan dinyalakan lagi, keempat layanan aktif, sertifikat tetap sama, akun bisa login, dan berkas 65.553 byte yang diunduh kembali identik dengan sumber. Status layanan belum membuktikan pemasangan tiap aplikasi atau akses share dari komputer kedua.

Pada ARM64, checksum serta simulasi skrip lolos. Biner daemon ARM64 dari arsip dapat dijalankan dengan QEMU user-mode di Linux amd64. Batas awal sekitar 10 detik untuk menunggu kode aktivasi terlalu singkat dalam emulasi. Setelah batas diperpanjang, aktivasi, login, transfer dan pintasan lulus. Instalasi systemd ARM64 dan boot perangkat ARM asli belum diuji.

### Windows dan akses HP

Peluncur [start-kidea.ps1](../../start-kidea.ps1) selesai sekitar 0,92 detik dengan kedua layanan **sudah aktif**. Waktu itu mengukur pemeriksaan kesiapan. WSL memakai NAT. Listener Windows di port 8088 hanya terlihat pada `127.0.0.1` dan `::1`. Alamat `localhost` di HP menunjuk ke HP itu sendiri. Lihat [penjelasan jaringan WSL dari Microsoft](https://learn.microsoft.com/en-us/windows/wsl/networking).

Peluncur memeriksa HTTP, sedangkan [installer Linux](../../scripts/install-kidea.sh) menggunakan HTTPS secara default. Saat HTTP diarahkan ke daemon HTTPS di lingkungan uji, server menolak protokol tersebut. Sebaliknya, saat daemon uji memakai HTTP saja, [konsol](../../kidead/firstboot.go) tetap menampilkan pesan menunggu HTTPS. Dalam mode HTTPS, konsol menampilkan URL, kode pemilik dan sidik jari sertifikat. Pemindaian kamera fisik belum diuji.

## 3. Penggunaan sehari-hari dari browser

Pengujian memakai daemon asli dari paket terbaru dengan data kosong terpisah untuk setiap profil. Server uji hanya mendengarkan di loopback. Saya menguji verifikasi sertifikat normal lebih dahulu. **Semua profil HTTPS menolak sertifikat bawaan** pada konfigurasi awal. Agar fungsi lain bisa diperiksa, hanya konteks browser otomatis terisolasi yang kemudian menerima sertifikat uji. Saya tidak mengubah kepercayaan sertifikat sistem. Untuk pemakaian nyata, cocokkan identitas server dengan konsol dan siapkan sertifikat tepercaya sebelum mengirim kredensial.

| Klien yang dijalankan | Aktivasi, keluar dan login ulang | Unggah ke Media | Unduh lewat tombol | Panduan pasang yang muncul |
|---|---|---|---|---|
| Chrome Windows, 1.366 × 768 | Lulus | 201 | Identik | Android |
| Chromium Ubuntu WSL2, 1.280 × 720 | Lulus | 201 | Identik | Android |
| WebKit desktop, 1.280 × 720 | Lulus | 201 | Belum terkonfirmasi via HTTPS | Android |
| Chrome profil Pixel 7, 412 × 839 | Lulus | 201 | Identik | Android |
| WebKit profil iPhone 13, 390 × 664 | Lulus | 201 | Belum terkonfirmasi via HTTPS | iPhone |
| Chrome sentuh generik, 360 × 640 | Lulus | 201 | Identik | Android, termasuk dengan penanda HarmonyOS sintetis |

Setiap profil menjalankan alur dengan satu berkas acak **65.553 byte**. Keempat pintasan URL menuju File Saya, App Store, Cadangan dan Jaringan membuka rute yang benar. Gambar QR termuat pada panel jaringan. Membuka rute aplikasi belum membuktikan fungsinya. Lihat [hasil per browser](hasil-browser.json) serta [penjelasan cakupan emulasi Playwright](https://playwright.dev/docs/emulation).

### Bagian yang mudah

- Setelah aktivasi, pengguna langsung masuk ke mode sederhana. Dari beranda, tiga tindakan membuka pemilih berkas melalui **File Saya → Media → Unggah**. Setelah memilih berkas, unggahan dimulai otomatis.
- Pada keenam ukuran uji, tidak ditemukan luapan horizontal halaman saat aktivasi dan di beranda. Pada 360 × 640, formulir perlu gulir vertikal 58 piksel dan tombol aktivasi setinggi 32 piksel. Keyboard virtual asli belum diuji.
- Pada profil sentuh, akun pemilik sudah dipilih saat membuat folder. Dengan helper sengaja dipisahkan, panduan menjelaskan bahwa SMB belum terhubung. Pembuatan berkas contoh lokal berhasil. Ketika akun yang sama masuk di konteks desktop baru, progres **3 dari 5** dan folder yang dibuat tetap terlihat. Pengujian berhenti sebelum konfirmasi manual dari klien SMB kedua.

| Formulir awal pada simulasi Android | Beranda setelah masuk | Hasil unggah pada simulasi iPhone |
|---|---|---|
| [![Formulir aktivasi kosong](aktivasi.png)](aktivasi.png) | [![Mode sederhana](beranda.png)](beranda.png) | [![Berkas uji di folder Media](unggahan-webkit.png)](unggahan-webkit.png) |

### Hambatan yang bisa diulang

1. **Pemasangan aplikasi web.** Chrome melaporkan kesalahan SSL saat mendaftarkan `/sw.js`, walaupun halaman uji sudah bisa dibuka. Pemeriksaan ulang registrasi menegaskan penyebab SSL. Kontrol HTTP di loopback berhasil mengaktifkan service worker. [Kode registrasi](../../web/src/utils/pwa.ts) menelan kesalahan tersebut, sehingga pengguna tidak mengetahui penyebabnya. Lolos memuat manifest atau service worker saja belum membuktikan ikon benar-benar terpasang. Lihat [syarat aplikasi web menurut MDN](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable).
2. **Unduh pada WebKit.** Dalam dua percobaan per profil, WebKit desktop dan iPhone tidak melaporkan unduhan tombol dalam 9 detik lewat HTTPS lokal. Pada uji ulang, permintaan langsung dari halaman ke tautan yang sama mendapat 200, jumlah byte benar dan SHA-256 cocok. Kontrol WebKit iPhone di HTTP loopback berhasil mengunduh lewat tombol. Masalah dapat terkait sertifikat, mesin atau alat uji. Belum ada dasar menyebut Safari asli gagal. HTTP loopback hanya dipakai sebagai kontrol diagnostik.
3. **Tujuan penyimpanan.** Di WSL, lima volume mendapat label “Pilihan Utama”, termasuk satu volume bertanda disk sistem. [Langkah kedua panduan](../../web/src/components/SetupWizardView.tsx) mengambil entri pertama berkapasitas positif. Direktori berkas ditentukan [backend NAS](../../kidead/internal/storage/nas.go) di bawah direktori data. Tombol “Gunakan penyimpanan ini” dapat membuat orang mengira lokasi simpan sudah dipindahkan. Tidak ada pemformatan disk dalam percobaan.
4. **Instruksi pemasangan salah sasaran.** [Panel akses HP](../../web/src/components/ui/RemoteAccessPanel.tsx) memberi petunjuk iPhone/iPad atau Android ketika prompt tidak tersedia. Mac, Windows, Linux dan profil non-iOS lain juga melihat Android. Pengguna perlu dibantu membedakan pemasangan di perangkat ini dari menghubungkan HP lain.

### Cara paling singkat memakai server yang sudah siap

Sambungkan perangkat ke jaringan privat yang sama. Buka alamat HTTPS server dari QR atau konsol, periksa identitasnya dan buat akun pemilik sekali saja. Perangkat berikutnya cukup login. Coba unggah satu berkas uji, lalu unduh dan buka dari perangkat lain. Akses browser sudah cukup untuk pekerjaan ini. Penambahan ikon bersifat opsional.

| Perangkat | Opsi yang didokumentasikan penyedia platform |
|---|---|
| Android | Di Chrome, pilih opsi instalasi bila tersedia. Ikuti [panduan Chrome](https://support.google.com/chrome/answer/9658361?co=GENIE.Platform%3DAndroid&hl=id). |
| iPhone | Di Safari gunakan Bagikan → Tambahkan ke Layar Utama → Buka sebagai App Web sesuai [panduan Apple untuk iPhone](https://support.apple.com/id-id/guide/iphone/iphea86e5236/ios). |
| Mac | Safari di macOS Sonoma 14 atau lebih baru menyediakan Tambahkan ke Dock sesuai [panduan Apple untuk Mac](https://support.apple.com/id-id/104996). |
| HarmonyOS | Huawei mendokumentasikan [pintasan ke layar utama pada HarmonyOS 5 ke atas](https://consumer.huawei.com/cn/support/content/zh-cn16032141/) dan [panduan menurut versi sistem](https://consumer.huawei.com/cn/support/content/zh-cn00448896/). Keberhasilan pintasan KideaOS di perangkat Huawei masih harus diuji. |

## 4. Prioritas pengembangan dan syarat lulus yang diusulkan

| Urutan | Perubahan | Bukti sebelum dinyatakan siap |
|---|---|---|
| P0 · Distribusi | Buat satu halaman “Server kosong”, “Sudah ada Linux”, “Hubungkan perangkat”. Terapkan nomor build unik di ISO, paket dan dashboard. | Dari jaringan tanpa login, unduh ISO, dua paket, skrip dan checksum. Cocokkan hash, versi dan daftar fitur. Uji konten manifest dan JavaScript, jangan hanya memeriksa status 200. |
| P0 · Instalasi | Periksa APT, sumber media tidak aktif, jaringan, disk dan port sebelum menyalin program. Beri pilihan memperbaiki dan mengulangi. | Ulangi kasus CD-ROM, jaringan putus dan port terpakai. Kegagalan harus memberi alasan dan langkah perbaikan. Tidak ada sisa pemasangan yang keliru dianggap upgrade. |
| P0 · Akses pertama | Selaraskan protokol Windows, konsol dan daemon. Sediakan alur verifikasi server yang dipahami pemilik, jalur HTTPS tepercaya dan diagnostik QR. | Dari komputer dan HP kedua, buka alamat yang benar tanpa melewati peringatan TLS. Aktivasi sekali, lalu pastikan login berhasil setelah reboot. |
| P1 · Penyimpanan | Tampilkan volume yang benar-benar menampung data. Jika belum bisa dipindah, ubah tindakan menjadi “Saya sudah memeriksa kapasitas”. | Dengan dua disk berbeda, tampilkan satu target yang tepat. Cocokkan lokasi berkas hasil unggahan dengan volume yang dijelaskan. |
| P1 · Akses dari HP | Pisahkan “Pasang di perangkat ini” dan “Hubungkan HP”. Beri petunjuk sesuai kemampuan browser dan penyebab kegagalan. | Di Android, iPhone, Mac dan Huawei asli, pindai QR, tambahkan ikon atau pintasan, buka ulang, login, unggah foto dan unduh ke penyimpanan lokal. Catat versi perangkat dan browser. |
| P1 · Panduan pemula | Pertahankan progres lintas perangkat. Bedakan folder yang baru disimpan dari share yang bisa diakses. | Dari komputer kedua, buka share dengan akun yang diizinkan, periksa penolakan akun lain, lalu pulihkan berkas contoh. |

**Uji dengan pengguna awam berikutnya.** Usulan awal adalah lima peserta yang belum pernah memasang server. Berikan dua tugas terpisah, yaitu menyiapkan mesin uji kosong dan menghubungkan HP ke server siap pakai. Catat waktu, bantuan, salah pilih disk, peringatan sertifikat, hasil unduh dan login ulang. Target awal untuk jalur HP adalah sedikitnya 4 dari 5 peserta berhasil tanpa bantuan dalam 5 menit. Untuk jalur server, jangan loloskan instalasi yang menghapus disk keliru atau meminta peserta mengabaikan ketidakcocokan sertifikat. Ini target pilot, belum menjadi hasil uji manusia.

## 5. Identitas pengujian

- ISO awal `KIDEA-OS-0.3.0-amd64.iso`, SHA-256 `f4982970d79499ae2c1b15629afc735e54f1cb226260121ba1e414dcd9d19371`.
- Paket uji dibuat dari `2a5972c3affd` beserta perubahan lokal pada saat audit. Tiap arsip lulus verifikasi internal 132 berkas dan simulasi installer.
- SHA-256 paket amd64 `594392f16ef60910bb60a5cf01d4a7cd22f637a59413c51c3ba9b4107ade21d9`.
- SHA-256 paket arm64 `63bfbd510ed92fe1549140a7196db2a4faced3d41beb0955c6f78bb9bc2112a6`.
- Playwright 1.66.0, Chrome Windows 159.0.8154.60, Chromium Linux 160.0.8195.19, WebKit Windows 27.2. Profil layar dan hasil setiap langkah tercatat di [hasil-browser.json](hasil-browser.json). Nama profil Safari di data menunjuk simulasi WebKit.
- Seluruh perubahan instalasi dilakukan di VM sementara. Audit tidak mengganti ISO, paket distribusi, konfigurasi sertifikat sistem, data pemilik atau layanan KIDEA aktif.
