# Lembar Panduan & Pencatatan Uji Fisik — KideaOS 0.4 Beta Internal

- **Kandidat rilis:** [`v0.4.0-beta.1`](https://github.com/khavibadrian26/KideaOS-Beta/releases/tag/v0.4.0-beta.1) *(prerelease)*
- **Cakupan tiket:** `0.4-01`, `0.4-02`, dan `0.4-09`
- **Referensi:** [Rencana 0.4 Beta Internal](rencana-0.4-beta-internal.md) · [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Panduan Aktivasi & Mini PC](../iso/PANDUAN.md)

> **Catatan:** Jangan jalankan uji ini pada satu-satunya salinan data penting. Gunakan perangkat uji dan media cadangan terpisah.

---

## 0. Artefak & Verifikasi Awal

Unduh langsung dari halaman rilis [`v0.4.0-beta.1`](https://github.com/khavibadrian26/KideaOS-Beta/releases/tag/v0.4.0-beta.1):

- **ISO `amd64` (UEFI/BIOS):** `KIDEA-OS-0.4.0-beta.1-56130f01d2db-amd64.iso` + `.sha256`
- **Paket Linux `amd64`:** `kidea-os-linux-amd64.tar.gz` + `.sha256`
- **Paket Linux `arm64`:** `kidea-os-linux-arm64.tar.gz` + `.sha256`
- **Skrip installer & identitas:** `install-kidea.sh`, `manifest.json`, `SHA256SUMS`

Perintah verifikasi checksum & pemasangan paket di Linux (`amd64`/`arm64`):

```bash
sha256sum -c KIDEA-OS-0.4.0-beta.1-56130f01d2db-amd64.iso.sha256
# atau untuk paket Linux (ARM64 / Debian):
curl -fsSL https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.4.0-beta.1/install-kidea.sh -o install-kidea.sh &&
  sudo bash ./install-kidea.sh --version v0.4.0-beta.1
```

---

## 1. Uji Izin Tulis USB & Proteksi Media Eksternal (`0.4-01` & `0.4-02`)

**Tujuan:** memastikan `kidead.service` (`User=kidea-svc`, `ProtectSystem=strict`, `ReadWritePaths=-/mnt/kidea-usb`) benar-benar bisa menulis ke volume USB terpasang, menolak partisi kedua pada disk fisik yang sama, menerima disk fisik berbeda, dan berhenti tanpa menulis ke disk sistem saat USB dicabut.

### Langkah uji
1. Periksa unit aktif di host Linux:
   ```bash
   systemctl show -p ProtectSystem,ReadWritePaths,User kidead.service
   ```
   Pastikan `User=kidea-svc`, `ProtectSystem=strict`, dan `/mnt/kidea-usb` tercantum pada `ReadWritePaths`.
2. **Skenario A — 2 partisi pada 1 SSD yang sama:** arahkan tugas backup dengan opsi **Wajibkan disk fisik terpisah** ke partisi kedua pada SSD sistem. Tugas harus **ditolak** dan tidak membuat arsip.
3. **Skenario B — Disk fisik kedua (USB / SATA eksternal):** pasang lewat menu **Storage & Disk → Pasang USB**, lalu buat jadwal backup ke `/mnt/kidea-usb/<label>/kidea-backups` dengan opsi wajib disk terpisah dan ikatan UUID aktif. Jalankan backup dan pastikan berhasil menulis arsip + `.recovery.json`.
4. **Skenario C — Cabut USB fisik:** lepas USB melalui **Lepas USB** (atau cabut fisik pada perangkat uji), lalu jalankan ulang tugas yang sama. Pastikan tugas **gagal** secara eksplisit dan periksa tidak ada folder/berkas baru di `/mnt/kidea-usb/<label>`.

### Tabel bukti `0.4-01` & `0.4-02`

| Skenario | Hasil diharapkan | Hasil aktual | Bukti (log / path / screenshot) | Status |
|---|---|---|---|---|
| `kidead.service` tulis & hapus di `/mnt/kidea-usb/<vol>` | Berhasil sebagai `kidea-svc` dengan `ProtectSystem=strict` | | | [ ] |
| 2 partisi pada 1 SSD (`requireExternalDisk=true`) | Ditolak, 0 byte tertulis | | | [ ] |
| Disk fisik kedua (UUID cocok) | Berhasil (arsip + `.recovery.json` v2) | | | [ ] |
| USB dicabut (`requireExternalDisk=true`) | Gagal eksplisit, tidak membuat direktori di disk sistem | | | [ ] |

---

## 2. Uji Instalasi Bersih & Identitas Build (`0.4-09`)

**Syarat lulus:** 3× pemasangan bersih ISO pada mini PC UEFI + 1× pemasangan paket Linux pada papan ARM64 fisik. Cocokkan identitas build di menu **Settings** dashboard dan `/etc/kidea-release` dengan `manifest.json` rilis `v0.4.0-beta.1`.

### Tabel bukti instalasi

| Unit uji | Model perangkat | Firmware / Secure Boot | Checksum ISO/tarball cocok | Identitas build (`Version` / `Commit`) cocok | Waktu setup (boot → login HP) | Reboot & berkas tetap ada | Status |
|---|---|---|---|---|---|---|---|
| Mini PC UEFI #1 | | | [ ] | [ ] | | [ ] | [ ] |
| Mini PC UEFI #2 | | | [ ] | [ ] | | [ ] | [ ] |
| Mini PC UEFI #3 | | | [ ] | [ ] | | [ ] | [ ] |
| ARM64 fisik #1 | | N/A (paket Linux) | [ ] | [ ] | | [ ] | [ ] |

---

## 3. Uji Pemulihan Disk Sistem 10 GiB ≤ 60 Menit (`0.4-09`)

**Syarat lulus:** putuskan akses ke disk sistem lama, pulihkan cadangan **10 GiB** berumur **≤ 24 jam** ke mesin bersih dalam **≤ 60 menit** tanpa terminal, cocokkan SHA-256 berkas, login dengan akun pemilik lama, periksa izin share SMB dari klien kedua, dan buka data di dalam aplikasi ber-database yang dipulihkan.

### Langkah uji
1. Pada mesin sumber, siapkan dataset **10 GiB** (mis. `/Documents` + berkas uji biner dengan daftar SHA-256 tercatat), minimal 1 share SMB berizin, dan 1 aplikasi ber-database terpasang berisi data nyata.
2. Buat & jalankan tugas backup **Bawaan KideaOS** (terenkripsi atau polos) ke USB eksternal dengan opsi:
   - Folder sumber (`10 GiB`)
   - **Sertakan akun, share SMB, pengaturan, dan konfigurasi aplikasi** (`includeSystemState`)
   - Pilih minimal 1 aplikasi ber-database (`includeApps`)
   Catat waktu selesai backup (umur cadangan saat dipulihkan wajib **≤ 24 jam**).
3. Lepas/putuskan akses ke disk sistem lama, lalu pasang KideaOS `v0.4.0-beta.1` bersih pada disk pengganti dan pasang USB cadangan.
4. Dari browser **ponsel**, buka layar aktivasi → pilih tab **Pulihkan dari cadangan** → masukkan `Kode aktivasi server` → klik **Deteksi media USB** → pilih folder & arsip manifest **v2** → tinjau ringkasan cakupan → masukkan kata sandi cadangan → klik **Pulihkan server penuh**. Mulai stopwatch saat tombol ditekan dan hentikan setelah seluruh verifikasi di bawah selesai.
5. Verifikasi pasca-pulih:
   - Login kembali menggunakan **nama akun & kata sandi pemilik dari server lama** (pastikan kode aktivasi lama tidak berlaku lagi).
   - Atur ulang sandi SMB untuk akun yang dilaporkan pada catatan pasca-pulih, lalu uji akses share SMB (baca/tulis & penolakan tanpa izin) dari **klien kedua**.
   - Buka aplikasi ber-database yang dipulihkan dan pastikan data transaksi/dokumen masih utuh.
   - Bandingkan `sha256sum` berkas sampel/dataset 10 GiB dengan checksum sumber.

### Tabel bukti pemulihan disk sistem

| Parameter | Target | Hasil aktual | Catatan | Status |
|---|---|---|---|---|
| Ukuran dataset NAS | 10 GiB | | | [ ] |
| Umur cadangan saat restore | ≤ 24 jam | | | [ ] |
| Durasi pemulihan penuh | ≤ 60 menit | | | [ ] |
| Kecocokan SHA-256 berkas | 100% cocok | | | [ ] |
| Login akun pemilik lama | Berhasil | | | [ ] |
| Kode aktivasi lama pasca-restore | Ditolak (`401`) | | | [ ] |
| Akses & izin share SMB dari klien kedua | Sesuai izin | | | [ ] |
| Data basis data aplikasi terbuka utuh | Utuh & terbaca | | Nama aplikasi: | [ ] |

---

## 4. Ringkasan Keputusan Gerbang Lulus 0.4

- [ ] Seluruh tabel Bagian 1 (`0.4-01`, `0.4-02`) lulus tanpa pengecualian.
- [ ] Seluruh baris Bagian 2 (3× UEFI + 1× ARM64) lulus.
- [ ] Seluruh parameter Bagian 3 (10 GiB, ≤ 24 jam, ≤ 60 menit) lulus.
- [ ] Tanggal penguji & nama penguji: `YYYY-MM-DD / ...`
- Setelah seluruh kotak tercentang, perbarui status `0.4-01`, `0.4-02`, dan `0.4-09` menjadi `[x]` di [rencana-0.4-beta-internal.md](rencana-0.4-beta-internal.md).
