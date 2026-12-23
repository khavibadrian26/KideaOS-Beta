# Rencana Teknis & Bisnis — Kidea Fleet Pro (Multi-Server Berlangganan)

- **Tanggal dokumen:** 24 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Referensi utama:** [Rencana 0.4 Beta Internal](rencana-0.4-beta-internal.md) · [Rencana Multi-Platform 0.5–0.7](rencana-multiplatform-0.5-0.7.md) · [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Arsitektur](../ARCHITECTURE.md) · [Lisensi](../LICENSE)
- **Prasyarat mulai:** Jangan mulai eksekusi kode produksi `FP-*` sebelum seluruh P0 pada 0.4 (`0.4-01`, `0.4-02`, `0.4-09`) dan isolasi hak akses jarak jauh/Docker pada 0.5 selesai (sesuai temuan audit P0 akses luar LAN dan P2 Fleet). *Pengecualian:* riset/spike non-produksi seperti `FP-01`.

---

## Panduan Lanjut untuk AI Agent Berikutnya (Handoff)

1. **Baca status terkini:** Periksa tabel **Backlog Implementasi (`FP-01` s.d. `FP-10`)** dan bagian **Log Progres & Catatan Handoff** di bawah, lalu jalankan `git status` dan `git diff --stat`.
2. **Kerjakan berurutan:** Pastikan prasyarat 0.4 & fondasi 0.5 terpenuhi sebelum mengubah kode produksi. Ubah status `[ ]` → `[/]` saat mulai, dan `[x]` hanya setelah kriteria selesai (DoD) serta verifikasi lulus.
3. **Perintah verifikasi rutin:**
   - **Backend Go** (dari `kidead/`): `go test -count=1 ./...` dan `go vet ./...`
   - **Frontend** (dari `web/`): `npx tsc --noEmit` dan `npm run build`
4. **Aturan ketat pemisahan Open-Core:**
   - **Jangan pernah** menyimpan kunci privat Ed25519, kredensial merchant Midtrans/Xendit, atau kode kontrol plane komersial ke dalam repositori publik `KideaOS-Beta` (Apache-2.0).

---

## 1. Model Paket, Harga, & Kebijakan Perlindungan Pelanggan

| Paket | Harga | Batas Server | Cakupan Fitur |
|---|---|---|---|
| **Gratis (KideaOS Core · Apache-2.0)** | Rp 0 | **1 server** | NAS, SMB, Docker App Store, backup/restore lokal, diagnostik lokal, HTTPS bawaan. |
| **Kidea Fleet Pro** | **Rp 150.000 / bulan** atau **Rp 1.200.000 / tahun** *(hemat Rp 600.000/tahun ≈ 33%)* | **Hingga 10 server** dalam 1 organisasi | Dashboard terpusat multi-server, heartbeat & alerting real-time, relay anti-CGNAT, aksi batch (backup/update/restart), audit log terpusat. |
| **Add-on / Enterprise** | Sesuai penawaran | **> 10 server** | Penambahan kuota per blok 5/10 server atau kontrak khusus untuk MSP dan jaringan cabang besar. |

### Prinsip Non-Destruktif saat Langganan Berakhir
- **Tidak pernah menyandera data:** ketika langganan kedaluwarsa, sistem **tidak boleh** mengunci data, mematikan layanan NAS/SMB, menghentikan kontainer aplikasi, atau memblokir pemulihan cadangan lokal di server mana pun.
- **Grace period 7 hari:** sangat penting untuk metode pembayaran non-auto-debit di Indonesia (QRIS/Virtual Account). Pengingat perpanjangan dikirim otomatis pada **H-7, H-3, H-1, H+1, dan H+5**.
- **Degradasi aman ke read-only multi-node:** setelah *grace period* berakhir, panel Fleet tetap mengizinkan pembacaan status terakhir dan akses lokal langsung ke masing-masing server (tetap gratis), namun penambahan node baru, *relay proxy* jarak jauh, dan aksi orkestrasi massal dibekukan hingga diperpanjang.

---

## 2. Arsitektur Open-Core & Proteksi Komersial

### Pemisahan Repositori & Lisensi
- **Repo publik `KideaOS-Beta` (Apache-2.0):** tetap memuat `kidead`, `kidea-helper`, `web/`, dan konektor **`kidea-agent`** (open-source sehingga pengguna dan auditor keamanan dapat memverifikasi agen yang berjalan di server mereka).
- **Repo privat komersial (mis. `kidea-fleet-cloud` / `kidea-license-service`):** memuat **Fleet Control Plane (`fleet-hub`)**, **Reverse-Tunnel Relay anti-CGNAT**, **Billing & Webhook API (Midtrans/Xendit)**, serta **Ed25519 License Authority**.

### Workstream FP-A · Protokol Agen & Heartbeat (`kidea-agent`)
- Mengganti *stub* `/api/fleet/install-agent.sh` dan daftar statis di [`kidead/internal/fleet/fleet.go`](../kidead/internal/fleet/fleet.go) dengan alur *enrollment* menggunakan token sekali pakai + sertifikat klien mTLS (atau token bertanda tangan Ed25519) per node.
- Koneksi bersifat **outbound-only** (WebSocket/gRPC di atas TLS 1.3 atau overlay WireGuard/Tailscale) dari node ke `fleet-hub`, sehingga berjalan normal di balik NAT/CGNAT (IndiHome, Biznet, Starlink) tanpa membuka port router.
- Heartbeat setiap **30 detik** (CPU, RAM, kapasitas disk, status SMART, status backup terakhir, versi KideaOS, daftar aplikasi terpasang) dengan transisi status `online` → `degraded` → `offline` (>90 detik tanpa heartbeat) → `recovered`.

### Workstream FP-B · Fleet Control Plane & Orkestrasi Multi-Node (Repo Komersial)
- Inventaris terpusat (filter berdasarkan klien, cabang, region, status), pengelompokan server/tag, serta notifikasi insiden terpusat (Telegram/WhatsApp/Email/Webhook).
- Aksi batch teraudit: picu backup lintas server, *rolling update* bertahap (berhenti otomatis bila node pertama gagal), dan terowongan akses UI/diagnostik tiap node terautentikasi dengan RBAC per organisasi dan peran teknisi.

### Workstream FP-C · Lisensi Kriptografis Ed25519 (Cloud & Self-Hosted)
- Format token lisensi bertanda tangan **Ed25519**:
  ```json
  {
    "orgId": "org_...",
    "plan": "fleet_pro",
    "maxNodes": 10,
    "issuedAt": "2026-12-24T00:00:00Z",
    "expiresAt": "2027-12-24T00:00:00Z",
    "graceUntil": "2027-12-31T00:00:00Z",
    "features": ["heartbeat", "alerts", "relay", "batch_ops"],
    "sig": "<base64-ed25519-signature>"
  }
  ```
- Instans `kidea-fleet-hub` *self-hosted* memverifikasi tanda tangan dengan **public key** tertanam (tetap berfungsi offline selama masa aktif + *grace period* 7 hari, dan menyegarkan token otomatis ketika terhubung ke internet).
- Kuota `maxNodes` (10 server untuk Pro) ditegakkan di `fleet-hub` serta di sisi server untuk layanan Cloud Relay.

### Workstream FP-D · Billing & Payment Gateway Indonesia (Midtrans / Xendit)
- Evaluasi biaya transaksi pada spike `FP-01` (perkiraan umum: QRIS ~0,7%, Virtual Account ~Rp 4.000, kartu kredit ~2,9% + Rp 2.000, serta dukungan recurring/subscription API).
- **Alur pembayaran:** pilih paket (`Rp 150.000/bln` atau `Rp 1.200.000/thn`) → buat invoice/snap token → terima webhook dengan verifikasi tanda tangan (`signature_key` Midtrans / `x-callback-token` Xendit) dan **idempotensi** → aktifkan/perpanjang langganan & terbitkan token Ed25519 baru → kirim bukti bayar & faktur PDF (siapkan kolom PPN/NPWP bila diperlukan).
- **Siklus perpanjangan non-auto-debit (QRIS/VA):** penjadwal membuat invoice perpanjangan otomatis dan mengirimkan pengingat H-7, H-3, H-1, H+1, dan H+5.

---

## 3. Backlog Implementasi (`FP-01` s.d. `FP-10`)

> **Konvensi status:** `[ ]` Belum mulai · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi

| Status | ID | Fase | Tugas | Lokasi / Repo | Kriteria Selesai (DoD) |
|---|---|---|---|---|---|
| [ ] | **FP-01** | Spike | Evaluasi Midtrans vs Xendit (biaya, recurring, webhook, syarat badan usaha) + desain skema DB billing/lisensi | `docs/` | Dokumen keputusan arsitektur & gateway tersimpan. |
| [ ] | **FP-02** | Fondasi Open-Source | Protokol enrollment & heartbeat `kidea-agent` (outbound TLS, mTLS/token per node, status `online`/`offline`/`recovered`) | `kidead/internal/fleet/`, `kidead/cmd/kidea-agent` | 2 node fisik/VM sungguhan melaporkan online, putus jaringan terdeteksi offline ≤ 90 detik, dan pulih otomatis saat tersambung kembali (menutup syarat audit P2). |
| [ ] | **FP-03** | Komersial | `kidea-fleet-hub` API + penyimpanan status/event multi-node + RBAC organisasi/teknisi | Repo privat `kidea-fleet-cloud` | Multi-organisasi terisolasi penuh; metrik & event beberapa node tercatat real-time. |
| [ ] | **FP-04** | Komersial | Layanan **Ed25519 License Authority** + verifikator lisensi (`maxNodes=10`, grace period 7 hari, degradasi aman read-only) | Repo privat `kidea-fleet-cloud` | Token valid diterima offline/online; token kedaluwarsa melewati grace period turun ke read-only tanpa mengganggu server lokal; kuota >10 node ditolak rapi. |
| [ ] | **FP-05** | Komersial | Integrasi **Billing API & Webhook Midtrans/Xendit** (paket Rp 150.000/bln & Rp 1.200.000/thn, QRIS/VA/e-Wallet/Kartu, idempotensi, pengingat H-7/H-3/H-1) | Repo privat `kidea-fleet-cloud` | Transaksi sandbox berhasil menerbitkan/memperpanjang lisensi; duplikasi webhook tidak menggandakan masa aktif. |
| [ ] | **FP-06** | Komersial | Reverse-tunnel relay anti-CGNAT agar admin dapat membuka UI/diagnostik tiap node cabang tanpa buka port router | Repo privat `kidea-fleet-cloud` | Admin dapat mengakses node di balik NAT/CGNAT secara aman melalui sesi terautentikasi dan diaudit. |
| [ ] | **FP-07** | UI | Halaman **Fleet & Langganan** di `web/` (kuota `X / 10 server`, status paket & jatuh tempo, tombol perpanjang/upgrade, skrip enrollment nyata) | `web/src/` | Pengguna dapat melihat status paket, kuota node, dan menambahkan server baru tanpa alur manual yang membingungkan. |
| [ ] | **FP-08** | Orkestrasi | Aksi batch multi-node teraudit (picu backup serentak, alerting SMART/offline/backup gagal, *rolling update* bertahap) | `kidea-fleet-cloud` & `kidea-agent` | Aksi batch berjalan dengan audit log lengkap dan *rolling update* berhenti otomatis bila node pertama gagal. |
| [ ] | **FP-09** | Self-Hosted Pro | Kemasan kontainer/paket `kidea-fleet-hub` *self-hosted* dengan aktivasi kunci lisensi Ed25519 + panduan instalasi | Repo privat + `docs/` | Instans *self-hosted* dapat diaktifkan dengan kunci Ed25519 dan mengelola hingga 10 server tanpa koneksi cloud terus-menerus. |
| [ ] | **FP-10** | Gerbang Pilot | Uji pilot ≥ 10 server pada 2–3 klien berbeda selama 14 hari + uji siklus pembayaran sandbox & produksi | `docs/` | Seluruh alur beli, perpanjang, gagal bayar, grace period, degradasi read-only (tanpa mengganggu NAS), dan reaktivasi lulus tanpa insiden kritis. |

---

## 4. Pertanyaan Terbuka (Keputusan Bisnis)

- Badan hukum & perpajakan: status PT/CV/perorangan untuk pendaftaran merchant Midtrans/Xendit, serta apakah harga **Rp 150.000** / **Rp 1.200.000** sudah termasuk PPN atau belum.
- Lokasi region cloud `fleet-hub` & relay (mis. Jakarta atau Singapura) untuk latensi terbaik ke ISP Indonesia.
- Kebijakan *free trial* (mis. uji coba 14 hari Fleet Pro tanpa kartu kredit).
- Skema harga add-on di atas 10 server (mis. Rp 15.000/server/bulan atau paket blok 25/50 server).

---

## 5. Gerbang Lulus Fleet Pro

- [ ] Seluruh P0 0.4 (`0.4-01`, `0.4-02`, `0.4-09`) dan pembatasan akses Docker/jarak jauh 0.5 sudah selesai.
- [ ] `FP-01` s.d. `FP-09` lulus DoD dan verifikasi keamanan (tidak ada kunci privat atau kredensial payment gateway di repo publik).
- [ ] `FP-10` lulus pilot 14 hari pada ≥ 10 server serta seluruh siklus billing (aktif, perpanjang, gagal bayar, *grace period* 7 hari, degradasi aman *read-only*, dan reaktivasi).

---

## 6. Log Progres & Catatan Handoff

### Template Entri
```markdown
- **Tanggal / Agent:** YYYY-MM-DD
- **Tiket:** FP-XX (status: `[x]` atau `[/]`)
- **Ringkasan perubahan:** daftar berkas/repo dan inti perubahan
- **Hasil tes & verifikasi:** perintah/uji yang dijalankan dan hasilnya
- **Catatan / Langkah berikutnya:** posisi terakhir dan tiket selanjutnya
```

### Riwayat Progres
- **2026-12-24 · Perencanaan:** Keputusan model bisnis & arsitektur ditetapkan — Open-Core (KideaOS 1 server gratis Apache-2.0; **Kidea Fleet Pro** Rp 150.000/bulan atau Rp 1.200.000/tahun hingga 10 server, opsi cloud + self-hosted berlisensi Ed25519, payment gateway Midtrans/Xendit). Dikerjakan setelah P0 0.4 dan fondasi keamanan 0.5 selesai. Belum ada kode produksi diubah.
