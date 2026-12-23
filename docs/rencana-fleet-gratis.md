# Rencana Teknis & Backlog Multi-Server — Kidea Fleet (100% Gratis · Apache-2.0)

- **Tanggal dokumen:** 24 Desember 2026
- **Cabang:** `tahap-2-nas-smb`
- **Lisensi:** Penuh [Apache-2.0](../LICENSE) — **tanpa paywall, tanpa token lisensi, tanpa payment gateway, dan tanpa batas jumlah server**
- **Referensi utama:** [Rencana 0.4 Beta Internal](rencana-0.4-beta-internal.md) · [Rencana Multi-Platform 0.5–0.7](rencana-multiplatform-0.5-0.7.md) · [Audit Kompetitif 2026-12-21](audit-kompetitif-2026-12-21.md) · [Arsitektur](../ARCHITECTURE.md)
- **Prasyarat mulai:** Jangan mulai eksekusi kode produksi `FL-*` sebelum seluruh P0 pada 0.4 (`0.4-01`, `0.4-02`, `0.4-09`) dan isolasi hak akses Docker/luar LAN pada 0.5 selesai (sesuai temuan audit P0 akses luar LAN dan P2 Fleet).

---

## Panduan Lanjut untuk AI Agent Berikutnya (Handoff)

1. **Baca status terkini:** Periksa tabel **Backlog Implementasi (`FL-01` s.d. `FL-06`)** dan bagian **Log Progres & Catatan Handoff** di bawah, lalu jalankan `git status` dan `git diff --stat`.
2. **Kerjakan berurutan:** Pastikan prasyarat 0.4 & fondasi keamanan 0.5 terpenuhi. Ubah status `[ ]` → `[/]` saat mulai, dan `[x]` hanya setelah DoD serta verifikasi lulus.
3. **Perintah verifikasi rutin:**
   - **Backend Go** (dari `kidead/`): `go test -count=1 ./...` dan `go vet ./...`
   - **Frontend** (dari `web/`): `npx tsc --noEmit` dan `npm run build`
4. **Aturan fitur gratis:** Jangan menambahkan pembatasan kuota server, *paywall*, kunci lisensi, atau kode privat tertutup untuk fitur multi-server. Seluruh pengelolaan multi-server berada di repositori publik `KideaOS-Beta` (Apache-2.0).

---

## 1. Prinsip Arsitektur (100% Gratis, Self-Hosted, Tanpa Batas Server)

- **Seluruh kode di repo publik `KideaOS-Beta` (Apache-2.0):** pengguna bebas mengelola 2, 10, maupun ratusan server sesuai kapasitas perangkat keras mereka sendiri.
- **Model Hub + Agent (*self-hosted*):**
  - **1 server KideaOS sebagai Fleet Hub** (dijalankan di salah satu mini PC/server pengguna sendiri).
  - **Server lain menjalankan `kidea-agent`** yang ringan dan hanya membuka koneksi **outbound-only** (TLS/mTLS) menuju Fleet Hub.
- **Lintas jaringan tanpa biaya relay:**
  - Di LAN lokal, node terhubung langsung ke IP/hostname Fleet Hub.
  - Untuk multi-cabang di balik NAT/CGNAT (IndiHome, Biznet, Starlink), manfaatkan integrasi **Tailscale / WireGuard** yang sudah tersedia di KideaOS — tidak perlu menyewa server relay berbayar maupun membuka port router ke internet publik.

---

## 2. Workstream & Backlog Implementasi (`FL-01` s.d. `FL-06`)

> **Konvensi status:** `[ ]` Belum mulai · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi

| Status | ID | Tugas | Lokasi Utama | Kriteria Selesai (DoD) |
|---|---|---|---|---|
| [ ] | **FL-01** | Protokol *enrollment* token sekali pakai + kredensial per node (mTLS/token unik) + heartbeat tiap 30 detik (`online` / `degraded` / `offline` ≤ 90s / `recovered`) | `kidead/internal/fleet/`, `kidead/cmd/kidea-agent` | 2 node fisik/VM sungguhan melaporkan `online`; putus jaringan terdeteksi `offline` ≤ 90 detik; pulih otomatis ke `recovered`/`online` saat tersambung kembali (menutup syarat audit P2). |
| [ ] | **FL-02** | Skrip installer agen nyata di `/api/fleet/install-agent.sh` (mengganti stub v0.2) + unit `kidea-agent.service` (`systemd`, *least-privilege*) | `kidead/main.go`, `iso/kidea-agent.service` | Pemasangan agen pada server Debian/Ubuntu/ARM64 bersih berjalan lewat perintah 1-baris dari UI dan otomatis aktif setelah reboot. |
| [ ] | **FL-03** | Penyimpanan riwayat status/metrik node & notifikasi insiden terpusat (node offline, disk SMART kritis, backup gagal) terhubung ke `kidead/internal/notify/` | `kidead/internal/fleet/`, `kidead/internal/notify/` | Saat node uji offline, SMART kritis, atau backup gagal, notifikasi terkirim dari Fleet Hub dan tercatat di riwayat insiden. |
| [ ] | **FL-04** | Aksi terpusat lintas node dengan audit log (picu backup, restart aplikasi, *rolling update* bertahap yang berhenti otomatis bila node pertama gagal) | `kidead/internal/fleet/`, `kidead/main.go` | Aksi batch tereksekusi pada beberapa node dengan jejak audit lengkap; simulasi gagal pada node pertama menghentikan gelombang update berikutnya. |
| [ ] | **FL-05** | Pembaruan UI **Servers / Fleet** (status real-time, filter grup/cabang, tombol tambah node dengan perintah 1-baris, detail kesehatan & riwayat tiap node) | `web/src/components/ServersView.tsx`, `web/src/api.ts`, `web/src/types.ts` | Pengguna dapat menambah, memfilter, memantau, dan memicu aksi pada banyak node langsung dari dashboard (tanpa batas jumlah server). |
| [ ] | **FL-06** | Uji integrasi & pilot multi-node (minimal 2–3 node nyata di LAN & lewat Tailscale selama 7–14 hari) | `docs/` | Seluruh alur `online`, `offline`, `recovered`, notifikasi insiden, dan aksi batch lulus dan terdokumentasi. |

---

## 3. Gerbang Lulus

- [ ] Seluruh P0 0.4 (`0.4-01`, `0.4-02`, `0.4-09`) dan isolasi akses Docker/luar LAN 0.5 telah selesai.
- [ ] `FL-01` s.d. `FL-05` lulus DoD, `go test -count=1 ./...`, `go vet ./...`, `tsc --noEmit`, dan `npm run build`.
- [ ] `FL-06` lulus uji 2–3 node nyata (LAN + Tailscale) selama 7–14 hari tanpa insiden kehilangan data atau akses tanpa izin.

---

## 4. Log Progres & Catatan Handoff

### Template Entri
```markdown
- **Tanggal / Agent:** YYYY-MM-DD
- **Tiket:** FL-XX (status: `[x]` atau `[/]`)
- **Ringkasan perubahan:** daftar berkas dan inti perubahan
- **Hasil tes & verifikasi:** perintah/uji yang dijalankan dan hasilnya
- **Catatan / Langkah berikutnya:** posisi terakhir dan tiket selanjutnya
```

### Riwayat Progres
- **2026-12-24 · Revisi Keputusan Produk:** Rencana langganan berbayar (*Kidea Fleet Pro*) dihapus atas permintaan pemilik proyek. Pengelolaan banyak server ditetapkan **100% gratis & open-source (Apache-2.0)** tanpa batas jumlah server menggunakan arsitektur *self-hosted* Hub + `kidea-agent` (LAN dan/atau Tailscale/WireGuard). Belum ada kode produksi diubah.
