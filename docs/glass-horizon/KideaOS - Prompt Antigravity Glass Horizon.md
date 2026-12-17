# KideaOS · Glass Horizon

**Prompt final untuk Antigravity**  
KideaOS · Khavi Badrian · 2026

## 1. Tujuan dan batas perubahan

Implementasikan penyempurnaan antarmuka KideaOS di repositori yang tersedia. Bantu pemilik NAS mengetahui kesehatan perangkat, menyelesaikan satu langkah berikutnya, menemukan file dan memahami apakah cadangannya dapat dipulihkan. Berikan administrator tampilan teknis yang mudah dipindai.

Buka [KideaOS - Glass Horizon.html](<./KideaOS - Glass Horizon.html>) sebagai acuan tata letak, hierarki, navigasi, dan interaksi. Coba kedua mode, Panduan Setup, Tampilan, serta dock pada layar sempit. HTML ini memakai data contoh dan hanya memvisualisasikan sebagian fitur. Gunakan data, rute, hak akses, dan komponen aplikasi asli saat implementasi. Jangan menyalin nama pengguna, angka metrik, status simulasi, aset base64, atau penyimpanan preferensi demo ke aplikasi.

- Batasi perubahan pada frontend di `web/`, pengujian UI, dan dokumentasi terkait. Pertahankan React, TypeScript, Vite, Tailwind, serta peran Go. Jangan mengubah API, autentikasi, otorisasi, layanan Debian, Samba, Docker, konfigurasi host, atau data NAS.
- Pertahankan seluruh fitur dan rute, termasuk halaman yang tidak muncul di prototipe. Pertahankan login, aktivasi, tema terang dan gelap, logo resmi, favicon, serta identitas KideaOS.
- Periksa status Git dan perubahan lokal sebelum menyunting. Lindungi pekerjaan pengguna. Jangan melakukan reset, commit, push, atau deploy tanpa instruksi terpisah.
- Jika informasi atau kemampuan backend belum cukup, tampilkan keadaan yang jujur, catat keterbatasannya dan lanjutkan pekerjaan UI yang aman. Jangan membuat klaim keberhasilan atau menambah endpoint.

## 2. Audit sebelum menyunting

1. Petakan `NavPage` di `web/src/types.ts`, pengelolaan mode, sesi, jendela dan navigasi di `App.tsx`, serta akses admin dan viewer. Periksa juga sidebar, dock, palet perintah dan kedua jalur membuka File serta Pengaturan.
2. Telusuri `utils/setupStore.ts`, `utils/runtimeMode.ts`, `utils/wallpaperStore.ts`, `utils/wallpaperAdaptive.ts` dan respons API yang benar-benar tersedia. Catat perbedaan status antarlayar, terutama saat demo, data belum termuat dan koneksi terputus.
3. Ambil tangkapan layar awal Beranda, Area Lanjutan, File Saya dan dock HP. Catat ukuran JavaScript awal terkompresi gzip untuk build produksi, permintaan aset, dan rekaman performa saat menggulir. Gunakan data uji, rute, viewport, browser dan kondisi cache yang sama saat membandingkan hasil akhir.

## 3. Sistem visual

Gunakan bahasa Indonesia yang singkat dan alami. Ambil inspirasi dari kejernihan kaca dan navigasi desktop macOS. Pertahankan karakter KideaOS. Hindari logo Apple, ikon sistem Apple, tombol jendela tiga warna dan tiruan Finder.

| Elemen | Arahan |
|---|---|
| Warna | Arang kebiruan, biru es, aksen biru untuk aksi utama. Gunakan token semantik untuk latar, teks, batas, fokus, sukses, peringatan dan kesalahan di kedua tema. |
| Tipografi | Roboto lokal. Judul Beranda 36–44 px di desktop dan 26–32 px di HP. Isi 14–16 px. Gunakan angka tabular untuk metrik, waktu dan kapasitas. |
| Tata letak | Spasi utama 8, 16, dan 24 px. Radius panel 16–20 px. Utamakan ruang kosong, hierarki judul dan garis pemisah tipis. Hindari kartu bertumpuk. |
| Kaca | Batasi pada bar atas, panel sambutan dan dock. Kepekatan harus menjaga keterbacaan. Daftar file, izin, grafik, formulir dan dialog memakai latar lebih solid. |
| Ikon | Gunakan satu keluarga SVG dari `lucide-react` yang sudah terpasang. Ikon dekoratif disembunyikan dari pembaca layar. Tombol ikon memiliki nama aksesibel. |
| Aset | Gunakan logo dan wallpaper lokal. [21st Icons](https://news.21st.dev/blog/introducing-icons) dan [pola baris aksi Item](https://21st.dev/%40shadcn/components/item/icon) hanya referensi. Jika mengadopsi kode atau aset, periksa lisensi per sumber, simpan lokal dan dokumentasikan atribusinya. |

## 4. Navigasi bersama

- Buat bar atas tipis berisi identitas KideaOS, akses pencarian, Tampilan, dan kontrol akun sesuai izin. Pertahankan pemilih host, notifikasi dan palet perintah `Ctrl/Cmd + K`. Perpindahan mode hanya tersedia untuk akun yang berhak. Mode Sederhana tetap menjadi titik masuk pemula.
- Pertahankan `aria-label="Dock cepat KIDEA"`. Tampilkan label, latar atau penanda bentuk untuk item aktif, serta pembeda halaman aktif, jendela terbuka dan jendela diminimalkan. Jaga navigasi panah, Home, End, Enter dan fokus keyboard. Semua menu dapat ditutup dengan Escape dan mengembalikan fokus ke pemicu.
- Di HP, tampilkan maksimal lima tujuan termasuk **Lainnya**. Gunakan **Beranda · File Saya · Berbagi · Cadangan · Lainnya** untuk Mode Sederhana dan **Ringkasan · Aplikasi · Storage · Monitoring · Lainnya** untuk Area Lanjutan. Sesuaikan dengan izin. Jangan memasukkan ikon keenam ketika halaman lain aktif. Tandai Lainnya dan tujuan yang dipilih di dalamnya.
- Letakkan semua tujuan lain yang diizinkan dan akses ke jendela diminimalkan di Lainnya. Jaga area sentuh utama minimal 44 × 44 px, `safe-area-inset-bottom`, serta ruang bawah konten dan fokus agar tombol terakhir dapat dijangkau.
- Gunakan mekanisme navigasi aplikasi yang sudah ada. Bila riwayat belum tersedia, sinkronkan mode dan halaman yang sah melalui hash atau History API secara ringan. Kembali/Maju harus memulihkan tujuan tanpa membuat entri berulang. Saat memuat ulang, validasi sesi dan izin dahulu. Gunakan Beranda yang diizinkan bila tujuan tidak sah. Jangan menaruh token, nama file pribadi atau data sensitif di URL.
- Perpindahan halaman dan mode dalam sesi tidak boleh membatalkan antrean transfer, menghapus draf, atau merusak pengelola jendela. Jangan menjanjikan transfer tetap berjalan setelah tab dimuat ulang bila mekanismenya belum ada.

## 5. Mode Sederhana dan alur utama

### Beranda

Gunakan wallpaper statis, satu panel sambutan berisi status perangkat, kapasitas disk, progres dan **satu aksi utama** yang konkret. Sediakan tiga pintasan kontekstual ke File Saya, Berbagi dan Cadangan untuk pemilik. Sesuaikan konten untuk viewer. Jika semua prasyarat selesai, arahkan pengguna ke tugas berguna seperti membuka file. Bila offline, prioritaskan status koneksi dan Coba lagi. Gunakan ilustrasi NAS ringan bila membantu, tanpa menyiratkan model perangkat tertentu.

### Panduan Setup dan progres

Gunakan satu fungsi turunan yang mengembalikan status tiap tahap, jumlah selesai, prasyarat pertama yang belum terpenuhi dan aksi berikutnya. Pakai fungsi yang sama di Beranda, sidebar, Panduan Setup, File Saya, Berbagi, Cadangan dan App Store. Ambil bukti dari data perangkat yang tersedia. Bedakan hasil sistem, konfirmasi pengguna, catatan lokal, simulasi dan keadaan belum diketahui. Jangan menganggap `currentStep`, keberadaan akun, atau status lokal saja sebagai bukti pemeriksaan perangkat.

Pertahankan lima tahap panduan. Pecah keputusan di dalam tahap jika diperlukan tanpa mengubah operasi bisnis.

| Tahap | Bukti dan perilaku yang diharapkan |
|---|---|
| 1. Akun pemilik | Kenali pemilik yang sudah sah. Hormati jalur instalasi yang didukung tanpa meminta akun kedua. |
| 2. Perangkat | Tunjukkan hasil pemeriksaan disk dan konfirmasi yang diperlukan. Jangan melakukan format otomatis. |
| 3. Folder dan berbagi | Bedakan folder sudah dibuat, konfigurasi berbagi aktif dan pengguna yang diizinkan. Bila berbagi gagal setelah folder berhasil dibuat, lanjutkan dari sublangkah yang gagal. |
| 4. Uji akses | Pisahkan hasil membuat atau membaca file contoh lokal dari konfirmasi membuka lewat perangkat lain. Sebutkan siapa yang mengonfirmasi. Jangan menyamakan kedua bukti. |
| 5. Cadangan | Tampilkan hasil menyalin dan uji pemulihan secara terpisah. Status lokasi fisik cadangan harus mandiri. Gunakan tujuan uji yang aman tanpa menimpa file asli. |

Semua tombol **lanjutkan setup** menuju prasyarat pertama yang belum terpenuhi. Tombol navigasi biasa tetap membuka tujuan yang dipilih. Pengguna dapat meninjau tahap sebelumnya. Terangkan akibat setiap aksi sebelum dijalankan. Saat prasyarat tidak tersedia dalam demo, jelaskan keterbatasannya dan izinkan pratinjau tahap berikutnya dengan label simulasi. Jangan meneruskan progres demo sebagai bukti keberhasilan pada perangkat nyata.

### File Saya, Berbagi dan Cadangan

- **File Saya** memiliki breadcrumb, daftar, status pemuatan, kegagalan dan aksi coba lagi. Bedakan root awal yang belum disiapkan, subfolder kosong, hasil pencarian kosong dan akses ditolak. Folder kosong biasa menawarkan tindakan yang sesuai izin tanpa mengulang setup.
- **Folder sistem** harus dikenali melalui penanda atau daftar jalur resmi yang dapat diverifikasi. Jangan menebak dari nama atau menganggap setiap folder bawaan sebagai folder sistem. Di Mode Sederhana sembunyikan Hapus untuk folder yang dilindungi di halaman File Saya dan jendela Files. Jika status perlindungan folder root meragukan, tahan aksi destruktif itu dan laporkan kekurangan kontrak data. Pembatasan tampilan tidak menjamin perlindungan server.
- **Berbagi** menjelaskan folder, akun, hak baca atau edit, dan cara mengaksesnya. Jika API hanya memberikan teks akses, tampilkan informasi tersebut dengan jelas dan tandai hak yang belum dapat dipastikan. Jangan mengarang izin atau alamat jaringan aktif.
- **Cadangan** menampilkan tiga hasil terpisah untuk salinan, lokasi perangkat berbeda dan keberhasilan pemulihan. Jalur folder berbeda saja tidak membuktikan perangkat berbeda. Pertahankan akses administrator ke kontrol teknis melalui bagian Lanjutan.

### App Store dan Bantuan

Pisahkan tiga informasi independen di App Store. Tunjukkan lingkungan **Demo / Live / Belum diketahui**, koneksi dan data **Memuat / Tersedia / Kosong / Gagal / Offline**, serta **Docker tersedia / Tidak tersedia / Belum diketahui**. Jangan menyimpulkan demo dari `dockerAvailable === false`. Linux tanpa Docker tetap dapat menjadi lingkungan live. Tandai instalasi simulasi pada daftar, detail dan progres. Pertahankan konfirmasi aksi, dan jangan menawarkan aksi yang tidak didukung.

Gunakan bahasa awam pada Bantuan. Beri tautan langsung ke tugas yang diizinkan, langkah pemecahan masalah dan penjelasan singkat untuk istilah teknis.

## 6. Area Lanjutan

- Bangun ruang administrasi yang lebih padat dengan latar solid. Batasi wallpaper pada aksen header atau area latar yang tidak mengganggu data. Gunakan token, ikon dan tipografi yang sama dengan Mode Sederhana.
- Pertahankan sidebar yang dapat diringkas di desktop. Di layar sempit gunakan drawer yang dapat dioperasikan dengan keyboard. Kelompokkan tujuan menurut fungsi dan pertahankan akses ke semua halaman, termasuk server, jaringan, kontainer, diagnostik, log, pengguna, terminal dan pengaturan.
- Utamakan identitas host, kesehatan sistem, koneksi dan waktu pembaruan terakhir. Tampilkan CPU, RAM, lalu lintas jaringan, penggunaan disk, aplikasi dan aktivitas terbaru. Grafik memiliki satuan, rentang waktu, nilai teks dan alternatif saat data tidak tersedia. Bedakan nilai nol dari metrik yang tidak didukung. Tandai data lama ketika koneksi terputus.
- Sediakan tabel yang tetap terbaca, kolom penting di layar sempit dan detail tambahan yang dapat dibuka. Pertahankan filter, peringatan, validasi dan konfirmasi tindakan sensitif. Jangan menampilkan halaman admin melalui URL atau pintasan bagi pengguna tanpa izin.

## 7. Personalisasi, aksesibilitas dan performa

- Pertahankan Fajar Alpen, Danau Pinus, Aurora Nordland, Gurun Senja dan Tokyo Tengah Malam, pilihan foto pribadi, kecerahan, kontras adaptif dan reset. Foto pribadi diproses dan disimpan hanya di browser. Jelaskan jika penyimpanan lokal gagal. Jangan mengirim foto ke server, analitik atau layanan luar.
- Sediakan **Kurangi transparansi** dan **Kurangi gerakan**. Simpan pilihan secara lokal dan terapkan konsisten setelah navigasi dan muat ulang. Hormati preferensi sistem. Jika salah satu sumber meminta pengurangan efek, gunakan tampilan yang lebih ringan untuk efek tersebut.
- Kontras teks normal minimal 4,5:1. Uji fokus yang jelas, nama aksesibel, urutan tab, pembaca layar untuk status penting dan dialog, serta zoom 200%. Jangan menyampaikan status hanya melalui warna.
- Maksimal tiga permukaan blur aktif sekaligus di desktop. Hindari blur bersarang. Di HP turunkan sekitar 8 px atau gunakan latar solid. Berikan fallback solid saat blur tidak didukung. Hindari neon, parallax, video latar, animasi wallpaper, filter atau bayangan.
- Gunakan CSS untuk hover dan fokus. Jika diperlukan, gunakan `IntersectionObserver` untuk maksimal dua elemen dekoratif di Beranda, sekali, dengan opacity dan translateY 4–6 px selama 140–180 ms. Konten dan aksi utama harus langsung tersedia meski efek gagal. Matikan efek masuk saat gerakan dikurangi.
- Gunakan CSS dan API browser bawaan. Jangan tambahkan AOS atau pustaka animasi untuk kebutuhan ini. Pertahankan pemuatan halaman secara lazy. Muat hanya wallpaper aktif dan thumbnail saat diperlukan. Tanpa CDN saat runtime.
- Target tambahan JavaScript awal **≤ 10 KB gzip** terhadap build awal pada rute yang sama, termasuk chunk yang dimuat saat pembukaan. Ukur ukuran HTML, CSS dan aset secara terpisah. Bila melampaui batas, sederhanakan dan ukur kembali.

## 8. Pelaksanaan dan verifikasi

Kerjakan berurutan dari audit, token dan navigasi, Beranda dan progres, halaman kerja, Area Lanjutan, lalu personalisasi dan pengujian. Manfaatkan komponen yang sudah ada. Hindari penulisan ulang menyeluruh.

**Lingkungan uji** — periksa konfigurasi aktual sebelum menjalankan. Pada konfigurasi Windows saat ini, `8088` adalah layanan utama KideaOS di WSL2, `8089` adalah preview Windows, dan `5173` adalah Vite. Proxy bawaan Vite mengarah ke `8088`. Jangan menguji operasi tulis melalui proxy tersebut. Gunakan fixture terisolasi dengan data sementara. Jangan menyentuh data pengguna, mengaktifkan layanan nyata atau menjalankan operasi disk, instalasi dan penghapusan sungguhan.

Gunakan perintah pemeriksaan yang tersedia di repositori. Dari root proyek di PowerShell, periksa dependensi dan jalankan langkah relevan di lingkungan uji yang aman.

```powershell
Set-Location web
npm.cmd run build
.\node_modules\.bin\tsc.cmd --noEmit
Set-Location ..\kidead
go test -count=1 ./...
go vet ./...
Set-Location ..
node tests/preview-transfer.mjs
node tests/preview-transfer.mjs --ui
```

Perintah terakhir membuka fixture interaktif di port acak dengan data sementara. Gunakan alamat yang dicetak dan hentikan setelah pemeriksaan. Cakupan tes transfer terbatas. Tambahkan pemeriksaan visual dan interaksi berikut. Jalankan lint atau tes frontend tambahan hanya jika skripnya tersedia.

| Skenario | Kriteria lulus |
|---|---|
| 320, 390, 768, 1024 dan 1440 px | Tidak ada konten utama terpotong, dock menutupi aksi atau halaman bergulir horizontal. Periksa kedua mode. |
| Admin, viewer, sesi berakhir | Hak akses konsisten melalui dock, pencarian, sidebar, URL langsung dan riwayat. |
| Setup baru, parsial, lengkap dan demo | Seluruh indikator sepakat. Folder sudah ada dengan berbagi gagal tidak dianggap selesai. Simulasi dibedakan secara eksplisit. |
| Berbagi dan cadangan | File lokal, akses jarak jauh, salinan, perangkat terpisah dan pemulihan memiliki bukti masing-masing. |
| Demo, live tanpa Docker, offline, data kosong dan gagal | Pesan dan aksi sesuai kondisi. Data yang tidak diketahui tidak disajikan sebagai nol atau sukses. |
| Navigasi dan jendela | Uji keyboard, kembali, maju, muat ulang, pergantian mode, draf, transfer, minimalkan dan pulihkan jendela. |
| Tampilan | Uji kedua tema, wallpaper terang dan gelap, foto sendiri, reset, penyimpanan gagal, fallback solid, gerakan dikurangi dan kontras. |

## 9. Hasil yang harus dilaporkan

Sertakan URL preview yang benar-benar diuji, daftar perubahan, tangkapan layar sebelum dan sesudah untuk desktop dan HP, hasil perintah dan pengujian aktual, perbandingan ukuran gzip dan performa scroll, serta keputusan tentang AOS. Pisahkan pemeriksaan lulus, gagal, terblokir dan belum diuji. Laporkan kebutuhan backend secara terpisah. Jangan mengklaim kemampuan layanan nyata berdasarkan demo.

