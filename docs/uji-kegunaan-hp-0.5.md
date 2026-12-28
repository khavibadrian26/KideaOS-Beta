# Protokol & Lembar Uji Kegunaan Ponsel Awam (`0.5-08`)

- **Tanggal dokumen:** 29 Desember 2026
- **Tiket:** `0.5-08` (Beta Publik 0.5)
- **Kriteria Lulus (DoD):** Minimal **4 dari 5 pengguna baru** (bukan developer/teknisi Linux) berhasil menghubungkan ponsel ke KideaOS dan mengunggah minimal 1 foto/berkas ke **File Saya** dalam **≤ 5 menit tanpa bantuan**, serta seluruh temuan UX utama (penghambat tugas) ditutup sebelum rilis publik.

---

## 1. Persiapan Lingkungan Uji

1. Siapkan 1 perangkat KideaOS aktif di jaringan Wi-Fi lokal (mini PC x86 atau Raspberry Pi 4/5) dalam kondisi:
   - **Skenario A (Pemilik Baru):** layar konsol menampilkan QR & kode pemilik (sebelum aktivasi), **atau**
   - **Skenario B (Anggota Keluarga/Staf):** akun pemilik sudah aktif dan sudah membuat akun `member` + menampilkan QR akses dari menu **Akses HP / Jaringan**.
2. Gunakan ponsel nyata milik peserta (kombinasi Android & iOS jika tersedia) yang tersambung ke Wi-Fi privat yang sama (bukan Wi-Fi tamu).
3. Siapkan minimal 1 berkas foto/video uji (5–50 MB) di galeri ponsel peserta.
4. Siapkan *stopwatch* dan formulir pencatatan di bawah.

---

## 2. Aturan Fasilitator (Wajib Dipatuhi)

- **Jangan memberi petunjuk langkah demi langkah** sebelum peserta benar-benar menyerah atau melewati batas 5 menit.
- Minta peserta berbicara keras (*think-aloud*): *"Katakan apa yang Anda lihat, apa yang Anda cari, dan bagian mana yang membingungkan."*
- Catat secara khusus apakah peserta terhenti pada:
  1. Memindai QR / mengetik URL HTTPS lokal.
  2. Peringatan sertifikat TLS lokal di browser ponsel (Chrome/Safari).
  3. Memasukkan kode pemilik / login pertama.
  4. Menemukan menu **File Saya** dan tombol **Unggah**.
  5. Memahami apakah unggahan sudah benar-benar selesai dan tersimpan.

---

## 3. Tugas Peserta (Dibacakan Apa Adanya)

> *"Bayangkan perangkat ini baru dipasang di rumah/kantor Anda. Menggunakan ponsel Anda sendiri, silakan hubungkan ponsel ke server KideaOS ini lalu simpan satu foto uji ke dalam folder penyimpanan."*

---

## 4. Tabel Pencatatan Hasil (5 Peserta)

| Peserta | Profil Singkat (Awam/Kantor/Keluarga) | Perangkat & Browser HP | Skenario (`Pemilik`/`Anggota`) | Durasi Sampai Berkas Terunggah | Bantuan Diperlukan? (`Ya`/`Tidak`) | Lulus ≤ 5 Menit Tanpa Bantuan? | Hambatan Utama yang Teramati |
|---|---|---|---|---|---|---|---|
| **P1** | — | — | — | — | — | `[ ]` | — |
| **P2** | — | — | — | — | — | `[ ]` | — |
| **P3** | — | — | — | — | — | `[ ]` | — |
| **P4** | — | — | — | — | — | `[ ]` | — |
| **P5** | — | — | — | — | — | `[ ]` | — |

**Ringkasan Kelulusan:** `___ / 5` peserta lulus tanpa bantuan dalam ≤ 5 menit *(syarat lulus: ≥ 4 / 5)*.

---

## 5. Daftar Temuan UX & Rencana Perbaikan

| ID UX | Titik Hambatan (QR / TLS / Login / Upload / Lainnya) | Jumlah Peserta Terdampak | Perbaikan UI / Copy yang Diusulkan | Status |
|---|---|---|---|---|
| `UX-01` | — | — | — | `[ ]` |
