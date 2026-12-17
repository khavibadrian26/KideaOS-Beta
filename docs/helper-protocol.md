# Protokol & Arsitektur `kidea-helper` — KIDEA OS

`kidea-helper` adalah proses pendamping kecil berhak akses tinggi (*privileged helper*) yang memisahkan operasi sistem root dari daemon utama `kidead`. Dengan pemisahan ini, `kidead` tetap berjalan sebagai pengguna tak berhak istimewa `kidea-svc` dengan *hardening* systemd ketat.

---

## 1. Arsitektur & Pemisahan Komponen

| Komponen | Lokasi Kode | Pengguna / Hak Akses | Peran |
|---|---|---|---|
| **Protokol & Validator Skema** | [protocol.go](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/kidead/internal/helperproto/protocol.go) · [smb.go](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/kidead/internal/helperproto/smb.go) | Lintas platform (library) | Definisi konstanta aksi, amplop JSON, pembatasan ukuran 16 KiB, `DisallowUnknownFields`, validasi *allowlist* persis untuk layanan, daya, dan skema SMB. |
| **Inti Helper & Executor** | `kidead/internal/helper/` | Root (`User=root`, `Group=kidea-svc`) | Otentikasi peer `SO_PEERCRED`, batas konkurensi, *rate limiter*, pencatatan audit, dan eksekutor `/usr/bin/systemctl` serta utilitas Samba (`testparm`, `smbpasswd`, `useradd`, `userdel`, `pdbedit`) tanpa shell. |
| **Binary CLI Helper** | `kidead/cmd/kidea-helper/` | Root via systemd (`kidea-helper.service`) | Entrypoint `/usr/local/bin/kidea-helper` dengan flag produksi/development (`--socket`, `--allow-uid`, `--group`, `--nas-root`, `--dry-run`, `--version`). |
| **Klien Unix Socket** | [client.go](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/kidead/internal/helperclient/client.go) | `kidea-svc` (dipakai `kidead`) | Klien RPC bertipe untuk `kidead` dengan timeout koneksi pendek dan error jelas (`helper tidak tersedia`) saat soket tidak aktif. |
| **Endpoint API Daya** | [power.go](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/kidead/power.go) | Admin terotentikasi + re-auth | `GET`/`POST /api/system/power`, mewajibkan peran `admin` dan verifikasi ulang kata sandi (`VerifyPassword`) dengan *rate limit* login bersama. |

Alur komunikasi:

```text
Browser Admin --HTTPS--> kidead (uid: kidea-svc) --Unix Socket (/run/kidea/helper.sock)--> kidea-helper (uid: root) --execve(/usr/bin/systemctl)--> systemd
                            |
                            +--> Cek role admin + VerifyPassword + rate limit
```

---

## 2. Spesifikasi Unix Socket & Verifikasi `SO_PEERCRED`

- **Direktori socket:** `/run/kidea` (diciptakan systemd via `RuntimeDirectory=kidea` maupun oleh `ListenUnixSocket` dengan mode **`0750`**, pemilik **`root:kidea-svc`**).
- **File socket:** `/run/kidea/helper.sock` (mode **`0660`**, pemilik **`root:kidea-svc`**; dibuat dengan `umask 0117` atomik lalu dipertegas dengan `chmod`/`chown`).
- **Perlindungan berkas palsu:** Sebelum menghapus *stale socket*, helper memeriksa `Lstat` dan hanya menghapus jika bertipe `os.ModeSocket`.
- **Verifikasi Kredensial Kernel (`SO_PEERCRED`):**
  - Izin file `0660 root:kidea-svc` saja bukan pengaman tunggal (misalnya bila ada user lain yang tergabung dalam grup `kidea-svc`).
  - Pada **setiap** koneksi masuk, `LinuxPeerCredGetter` memanggil `getsockopt(..., SOL_SOCKET, SO_PEERCRED)` untuk membaca `UID`, `GID`, dan `PID` proses pemanggil langsung dari kernel Linux.
  - Secara default di mode produksi, **hanya UID `kidea-svc` dan UID `0` (`root`)** yang diizinkan.
  - Koneksi dari UID lain langsung mencatat entri audit `action="auth.reject"` beserta `peerUid`/`peerPid` dan **langsung ditutup tanpa membaca request maupun mengirim balasan**.

---

## 3. Protokol Wire JSON & Pembatasan Sumber Daya

- **Satu request per koneksi:** Klien mengirim 1 objek JSON, menutup sisi tulis (`CloseWrite` / half-close EOF), membaca 1 objek JSON respons (`\n`), lalu koneksi ditutup.
- **Batas ukuran request:** Maksimum **16 KiB (`16384` byte)** per request via `io.LimitReader` (mengakomodasi hingga 32 entri share SMB tervalidasi).
- **Skema ketat:** Memakai `json.NewDecoder` dengan `DisallowUnknownFields()`, serta menolak data tambahan setelah objek JSON pertama.
- **Timeout:** `IOTimeout = 5 detik` (read/write deadline) dan `ActionTimeout = 15 detik` (konteks eksekusi aksi).
- **Konkurensi:** Maksimal **4 koneksi bersamaan** melalui semaphore berkapasitas 4; permintaan ke-5 saat seluruh slot terisi langsung ditolak dengan error sibuk.
- **Rate Limit:** Sliding window per `peerUid` (default **20 permintaan per 10 detik**).
- **Klien saat helper mati (`helperclient`):** Mengembalikan `ErrUnavailable` (`"helper tidak tersedia"`) dengan dial timeout 2 detik (dan probe status 500–750 ms) tanpa mematikan `kidead`.

### Format Request & Respons

Request:
```json
{"action":"helper.ping"}
```
```json
{"action":"service.restart","params":{"unit":"kidead"}}
```

Respons sukses:
```json
{"ok":true,"data":{"version":"0.3.0","commit":"abc123def456","serverTime":"2026-12-15T12:00:00Z"}}
```

Respons gagal:
```json
{"ok":false,"error":"unit layanan tidak diizinkan: hanya 'kidead' atau 'smbd' yang didukung"}
```

---

## 4. Daftar Allowlist Aksi

Hanya aksi terstruktur berikut yang diterima (di luar daftar ini otomatis ditolak):

| Aksi (`action`) | Parameter (`params`) | Perilaku & Eksekusi Nyata Linux |
|---|---|---|
| `helper.ping` | Kosong / `{}` | Mengembalikan `version`, `commit` (`internal/buildinfo`), dan `serverTime` UTC. |
| `system.info.privileged` | Kosong / `{}` | Read-only check melalui jalur helper: `version`, `commit`, `uptimeSeconds` (`/proc/uptime`), `runningAsRoot`, dan `effectiveUid`. |
| `power.reboot` | Kosong / `{}` | Memverifikasi `/usr/bin/systemctl`, menjadwalkan `/usr/bin/systemctl reboot` dengan jeda **2 detik** (`scheduled: true, delaySeconds: 2`) agar respons HTTP sempat terkirim ke browser. |
| `power.shutdown` | Kosong / `{}` | Memverifikasi `/usr/bin/systemctl`, menjadwalkan `/usr/bin/systemctl poweroff` dengan jeda **2 detik**. |
| `service.restart` | `{"unit":"kidead"}` atau `{"unit":"smbd"}` | Pencocokan **string persis** (tanpa regex/spasi/uppercase). Memeriksa `LoadState` via `/usr/bin/systemctl show -p LoadState --value <unit>.service`; jika `not-found`/`masked`, mengembalikan error jelas bahwa layanan belum terpasang. Untuk `kidead`, restart dijadwalkan dengan jeda **1 detik** agar respons HTTP terkirim sebelum `SIGTERM`. |
| `smb.status` | Kosong / `{}` | Memeriksa `/usr/sbin/smbd`, status aktif `smbd.service`, daftar share pada `/etc/samba/kidea-shares.conf`, serta daftar pengguna terkelola (`kidea-smb-*`) dari `/usr/bin/pdbedit -L` (tanpa rahasia). |
| `smb.sync` | `{"shares":[...]}` (maks. 32 share) | Memvalidasi nama/ID/path/allowedUsers (share aktif wajib memiliki >= 1 `allowedUsers`, path dibatasi ketat ke dalam `--nas-root` tanpa `..` atau symlink escape), menulis `/etc/samba/kidea-shares.conf` (`guest ok = no`, `force user = kidea-svc`, `follow symlinks = no`, `wide links = no`), memetakan akun di `/etc/samba/kidea-users.map`, memastikan `username map` + `include` di `/etc/samba/smb.conf`, menguji lewat `/usr/bin/testparm -s` dengan *rollback* atomik jika gagal, lalu menjalankan `systemctl reload-or-restart smbd.service`. |
| `smb.user.set` | `{"username":"...","password":"..."}` | Panjang username maks. 22 karakter (`a-z0-9._-`) agar `kidea-smb-<username>` muat di batas 32 karakter `useradd` Linux; panjang sandi 8–128 karakter tanpa NUL/CR/LF. Membuat akun sistem terisolasi `kidea-smb-<username>` (`--system --no-create-home --shell /usr/sbin/nologin`), menyalurkan kata sandi **hanya melalui stdin** `/usr/bin/smbpasswd -a -s` (tidak pernah lewat argumen CLI atau log), mengaktifkan akun, dan memperbarui `/etc/samba/kidea-users.map`. |
| `smb.user.remove` | `{"username":"..."}` | Hanya menerima akun terkelola berawalan `kidea-smb-`; menghapus entri Samba (`/usr/bin/smbpasswd -x`), menghapus akun nologin (`/usr/sbin/userdel` tanpa `-r`), dan memperbarui `/etc/samba/kidea-users.map`. |
| `disk.smart` | `{"device":"sda"}` | Memeriksa kesehatan disk (S.M.A.R.T) secara read-only melalui `/usr/sbin/smartctl --json=c -i -A -H /dev/<device>`. Nama perangkat divalidasi ketat (`^[a-z0-9]{2,16}$`). Jika disk virtual / perangkat tidak mendukung S.M.A.R.T, mengembalikan `status: "unsupported"` / `"unavailable"` (tidak pernah memalsukan sehat). |
| `disk.usb.mount` | `{"device":"sdb1","label":"..."}` | Memverifikasi lewat `lsblk --json` bahwa perangkat adalah partisi USB/lepas-pasang ber-filesystem aman (`ext4`, `exfat`, `vfat`, `ntfs`, `ntfs3`, `btrfs`, `xfs`) dan **bukan** disk sistem (`/`, `/boot`, `/usr`, `/var`, dll.), lalu memasang dengan `nosuid,nodev,noexec` ke `/mnt/kidea-usb/<label>`. |
| `disk.usb.unmount` | `{"mountPoint":"/mnt/kidea-usb/..."}` | Memverifikasi `mountPoint` berada tepat satu level di bawah `/mnt/kidea-usb` tanpa traversal/symlink lalu menjalankan `/usr/bin/umount` dan membersihkan direktori kosong. |
| `remote.tailscale.status` | Kosong / `{}` | Membaca status Tailscale secara read-only melalui `/usr/bin/tailscale status --json` (status terpasang, berjalan, IP Tailnet, MagicDNS, atau `authUrl` bila butuh login). |
| `remote.tailscale.up` | `{"authKey":"tskey-auth-...","hostname":"...","acceptDns":true}` (opsional) | Memvalidasi `authKey` & `hostname` ketat tanpa karakter shell, lalu menjalankan `/usr/bin/tailscale up --timeout=8s`. `authKey` tidak pernah dicatat di audit log maupun error. |
| `remote.tailscale.down` | Kosong / `{}` | Memutuskan koneksi node Tailscale melalui `/usr/bin/tailscale down`. |

Semua pemanggilan proses luar di `LinuxExecutor`:
- Menggunakan `exec.CommandContext` dengan path absolut (`/usr/bin/systemctl`, `/usr/bin/testparm`, `/usr/bin/smbpasswd`, `/usr/bin/pdbedit`, `/usr/sbin/useradd`, `/usr/sbin/userdel`, `/usr/sbin/smartctl`, `/usr/bin/lsblk`, `/usr/bin/mount`, `/usr/bin/umount`, `/usr/bin/tailscale`) dan larik argumen terpisah.
- **Tidak pernah** memanggil shell (`/bin/sh -c`) dan **tidak pernah** melakukan interpolasi string perintah.
- Menetapkan environment bersih (`PATH=/usr/sbin:/usr/bin:/sbin:/bin`, `LANG=C.UTF-8`, `LC_ALL=C.UTF-8`).
- Kata sandi SMB dan `authKey` Tailscale **tidak pernah** dicatat di `AuditEntry.ParamSummary` maupun pesan error.

---

## 5. Hardening Unit Systemd & Penjelasan Capability

Berkas unit: [iso/kidea-helper.service](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/iso/kidea-helper.service) dan [iso/kidead.service](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/iso/kidead.service).

### Mengapa Memakai `CapabilityBoundingSet=CAP_CHOWN CAP_FOWNER CAP_DAC_OVERRIDE CAP_SYS_ADMIN CAP_SYS_RAWIO`?

| Capability / Direktif | Alasan Teknis (Tahap 1 & Tahap 2 NAS/SMB/SMART/USB) |
|---|---|
| **`CAP_CHOWN`** | Memungkinkan proses helper mengatur kepemilikan `/run/kidea`, soket `/run/kidea/helper.sock` (`root:kidea-svc`), serta direktori share baru di `--nas-root` ke `kidea-svc:kidea-svc`. |
| **`CAP_FOWNER`** | Memungkinkan penetapan mode izin berkas `0750` pada direktori socket, `0660` pada Unix socket, dan izin `0770` pada folder share walaupun pemiliknya berubah. |
| **`CAP_DAC_OVERRIDE`** | Diperlukan saat proses `kidea-helper` (`User=root`) membuat atau memeriksa direktori share baru di dalam `/var/lib/kidea/nas-storage` (induk `/var/lib/kidea` memakai mode ketat `0700` milik `kidea-svc`). |
| **`CAP_SYS_ADMIN` & `CAP_SYS_RAWIO` + `PrivateDevices=false`** | Diperlukan sejak Tahap 2 untuk membaca telemetri S.M.A.R.T ATA/NVMe (`/dev/sd*`, `/dev/nvme*` via `smartctl`) dan memasang/melepas media USB eksternal secara aman ke `/mnt/kidea-usb/<nama>` (`mount`/`umount`). Tanpa `PrivateDevices=false`, node perangkat blok host tidak terlihat di namespace unit. |
| **`ReadWritePaths=/etc -/var/lib/samba -/var/cache/samba -/var/lib/kidea/nas-storage -/mnt/kidea-usb`** | Di bawah `ProtectSystem=strict`, `/etc` dan `/var/lib` default-nya *read-only*. `/etc` dibuka untuk `useradd`/`userdel` dan konfigurasi `/etc/samba/*`; awalan `-` pada `/var/lib/samba`, `/var/cache/samba`, `/var/lib/kidea/nas-storage`, dan `/mnt/kidea-usb` memastikan systemd tidak gagal start (`226/NAMESPACE`) jika direktori belum ada. |
| **Mengapa Capability Lain Tetap Ditolak** | Capability jaringan dan pengambilalihan akun seperti `CAP_NET_ADMIN`, `CAP_SYS_MODULE`, `CAP_SYS_PTRACE`, `CAP_SETUID`, dan `CAP_SETGID` tetap tidak diberikan. |
| **`AmbientCapabilities=` (kosong)** | Proses helper maupun anak proses `/usr/bin/systemctl` tidak mewariskan ambient capability apa pun. |
| **`NoNewPrivileges=true`** | Mencegah eskalasi lewat setuid binary atau file capabilities apa pun jika proses dikompromikan. |
| **`ProtectSystem=strict` + `ProtectHome=true`** | Seluruh sistem berkas (`/usr`, `/etc`, `/home`, dll.) *read-only* atau tersembunyi; hanya `/run/kidea` yang terbuka untuk menulis soket berkat `RuntimeDirectory=kidea`. |
| **`RestrictAddressFamilies=AF_UNIX`** | Menutup seluruh akses jaringan IPv4/IPv6/raw socket; helper hanya bisa berkomunikasi lokal via Unix socket. |
| **`MemoryDenyWriteExecute=true`, `LockPersonality=true`, `ProtectControlGroups=true`, `ProtectClock=true`, `ProtectHostname=true`, `ProtectKernel*`, `PrivateDevices=true`, `PrivateTmp=true`, `RestrictNamespaces=true`** | Memperkecil permukaan serangan kernel/memori untuk biner Go statis yang tidak melakukan JIT. |
| **Urutan & Ketergantungan `kidead.service`** | `kidea-helper.service` memakai `Before=kidead.service`, sedangkan `kidead.service` memakai `After=... kidea-helper.service` dan `Wants=... kidea-helper.service` (bukan `Requires=`), sehingga **`kidead` tetap berjalan melayani NAS/dashboard walau helper gagal start**. |

---

## 6. Mode Pengembangan & Audit Log

### Flag CLI `kidea-helper`

- `--socket <path>` (default `/run/kidea/helper.sock`, atau `KIDEA_HELPER_SOCKET`)
- `--allow-uid <uid[,uid...]>` (opsional untuk development; membatasi UID peer `SO_PEERCRED`)
- `--group <nama_grup>` (default `kidea-svc`)
- `--nas-root <path>` (default `/var/lib/kidea/nas-storage`, atau `KIDEA_NAS_ROOT`; membatasi target path share SMB)
- `--dry-run` (default `false`; hanya mencatat audit & mengembalikan respons simulasi tanpa menyentuh `/usr/bin/systemctl` atau `/etc/samba`)
- `--version` (mencetak versi dan commit hash dari `internal/buildinfo`)

### Audit (`AuditLogger`)

Setiap koneksi/permintaan dicatat sebagai 1 baris JSON terstruktur ke `stderr` (otomatis masuk ke `systemd-journald` saat dijalankan oleh `kidea-helper.service`):

```json
{"timestamp":"2026-12-15T12:00:00Z","peerUid":999,"peerPid":412,"action":"service.restart","paramSummary":"unit=kidead","ok":true,"durationMs":1}
```

- Password **tidak pernah** dikirim ke helper ataupun dicatat ke audit/log.
- Antarmuka `AuditLogger` siap diganti implementasinya ke tabel SQLite pada tahap selanjutnya tanpa mengubah logika dispatcher.

---

## 7. Model Ancaman Singkat: Apa yang Terjadi Jika `kidead` Dibobol?

Asumsikan penyerang berhasil mengeksekusi kode arbiter di dalam proses **`kidead`** (sebagai user `kidea-svc`):

1. **Batas langsung dari isolasi akun:**
   - Karena `kidead` berjalan sebagai `kidea-svc` (bukan `root`, tidak masuk grup `docker`, dengan `ProtectSystem=strict`, `NoNewPrivileges=true`), penyerang **tidak otomatis menjadi `root`**, tidak bisa mengedit `/etc`, tidak bisa memasang paket APT/binary di `/usr`, dan tidak bisa mengakses langsung `/run/systemd/private`.
2. **Batas pada sisi `kidea-helper`:**
   - Penyerang yang sudah mengontrol `kidead` memang memiliki `UID == kidea-svc`, sehingga dapat terhubung ke `/run/kidea/helper.sock`.
   - Namun penyerang **hanya** bisa memanggil 4 kelompok aksi tetap (`helper.ping`, `system.info.privileged`, `power.reboot`/`shutdown`, dan `service.restart` untuk `kidead` atau `smbd`).
   - Penyerang **tidak dapat** mengeksekusi perintah shell bebas, memodifikasi unit systemd lain, membaca `/etc/shadow`, maupun memanfaatkan argumen injeksi (`DisallowUnknownFields()`, batas 4 KiB, validasi string persis, `execve` langsung tanpa shell).
   - Semua panggilan terekam di journald (`StderrAuditLogger`) dengan UID/PID/timestamp dan dibatasi oleh *rate limiter* + batas konkurensi 4 koneksi.
3. **Batas pada sisi HTTP API (`/api/system/power`):**
   - Jika penyerang hanya mencuri sesi browser `viewer` atau menemukan bug otorisasi ringan di frontend, aksi daya ditolak oleh middleware `admin` **dan** kewajiban re-autentikasi kata sandi `admin` (`VerifyPassword`) dengan *rate limit* bersama `auth.Manager`.
4. **Risiko tersisa (untuk kewaspadaan):**
   - Jika seluruh proses `kidead` dikompromikan dengan RCE sebagai `kidea-svc`, penyerang tetap dapat memicu **Denial of Service** (me-reboot atau mematikan host server lewat `kidea-helper`, atau me-restart `smbd`/`kidead`). Karena itu, keamanan input pada `kidead`, HTTPS, dan segmentasi jaringan tetap penting dan perlu diaudit berkala.

---

## 8. Cara Menambah Aksi Baru Secara Aman (Tahap Berikutnya)

Ikuti urutan ini saat menambah aksi baru (misalnya konfigurasi Samba atau firewall di Tahap 2+):

1. **Tetapkan kontrak di `internal/helperproto/protocol.go`:**
   - Tambahkan konstanta nama aksi dan struct parameter bertipe khusus.
   - Validasi di `DecodeAndValidateRequest()` menggunakan `DisallowUnknownFields()`, batas panjang ketat, dan *allowlist* karakter/nilai eksak — **jangan pernah menerima argumen CLI bebas**.
2. **Perbarui `Executor` (`internal/helper/executor.go`):**
   - Tambahkan metode bertipe pada `interface Executor`, implementasi simulasi aman pada `DryRunExecutor`, dan implementasi nyata Linux di `executor_linux.go` dengan path binary absolut (`/usr/sbin/...`), env bersih, dan `exec.CommandContext` tanpa shell.
3. **Sambungkan di `Handler.HandleConn` (`dispatcher.go`) & `AuditEntry`:**
   - Pastikan `SummarizeParams()` hanya mencatat ringkasan non-sensitif (jangan catat password/token/kunci).
4. **Tambahkan metode klien di `internal/helperclient/client.go`.**
5. **Tulis unit test lengkap:**
   - Wajib gunakan **executor palsu** dan **pengambil kredensial palsu** (uji kasus valid, injeksi karakter/spasi/newline, field tak dikenal, batas ukuran, dan audit log).
6. **Tinjau `iso/kidea-helper.service`:**
   - Jika aksi baru kelak memodifikasi berkas tertentu (mis. `/etc/samba/smb.conf`) atau butuh capability/address family baru, tambahkan `ReadWritePaths=` dan capability seminimal mungkin serta catat alasannya di dokumen ini.

---

## 9. Panduan Uji Manual di VM QEMU (Terpisah dari Mesin Pengembangan)

1. **Uji otomatis kernel Linux & `SO_PEERCRED` (RAM-only QEMU, aman & cepat):**
   ```powershell
   node iso/test-helper-linux.mjs
   ```
   Skrip ini mem-boot kernel Debian installer di QEMU tanpa disk & tanpa jaringan, lalu menjalankan test unit `SO_PEERCRED` dan binary `kidea-helper --dry-run` dengan UID `999` (`kidea-svc`, diizinkan) vs UID `1001` (non-`kidea-svc` meskipun grup `999`, ditolak).

2. **Uji instalasi ISO penuh & reboot nyata dalam VM QEMU berdisk virtual (`qcow2`):**
   - Bangun ISO di mesin Linux/WSL2 yang memiliki `xorriso` & tools build:
     ```bash
     bash iso/build-iso.sh
     ```
   - Jalankan VM QEMU dari ISO dengan disk virtual terisolasi (lihat skrip [iso/test-helper-vm.sh](file:///c:/Users/Digitalisasi/.gemini/antigravity/scratch/kidea/iso/test-helper-vm.sh)):
     ```bash
     bash iso/test-helper-vm.sh iso/KIDEA-OS-0.3.0-amd64.iso
     ```
   - Selesaikan instalasi Debian/KIDEA OS ke disk virtual `qcow2`, lalu boot VM dari disk tersebut (port `18088` host -> `8088` VM, port `18022` host -> `22` VM).
   - Buka `https://localhost:18088`, masukkan kode aktivasi dari konsol VM (`/var/lib/kidea/activation-code`), lalu buat akun `admin`.
   - **Verifikasi status systemd di VM:**
     ```bash
     systemctl status kidea-helper kidead
     ls -ld /run/kidea && ls -l /run/kidea/helper.sock
     ```
     Harus tampil `drwxr-x--- root kidea-svc /run/kidea` dan `srw-rw---- root kidea-svc /run/kidea/helper.sock`.
   - **Verifikasi penolakan user non-`kidea-svc` di VM:**
     Jalankan koneksi langsung ke socket sebagai pengguna biasa di VM (mis. via Python `socket.AF_UNIX` dari akun non-root):
     ```bash
     python3 -c 'import socket; s=socket.socket(socket.AF_UNIX); s.connect("/run/kidea/helper.sock"); s.sendall(b"{\"action\":\"helper.ping\"}"); s.shutdown(socket.SHUT_WR); print("resp:", repr(s.recv(4096)))'
     ```
     Jika user bukan anggota grup `kidea-svc`, muncul `PermissionError` (izin filesystem `0660`). Jika user diuji dimasukkan sementara ke grup `kidea-svc`, `recv()` mengembalikan `b''` (ditutup langsung oleh `SO_PEERCRED`) dan `journalctl -u kidea-helper` mencatat `"action":"auth.reject"`.
   - **Verifikasi password salah vs benar dari UI Admin:**
     1. Buka menu profil di pojok kanan atas (`TopBar`) -> klik **Reboot Host Server** -> klik **Lanjutkan** -> masukkan password salah -> wajib ditolak (`Password admin salah.`), VM tidak reboot, dan percobaan berulang memicu *rate limit* (`429`).
     2. Masukkan password admin yang benar -> dialog menampilkan konfirmasi -> dalam ~2 detik VM QEMU **benar-benar melakukan reboot** sementara `journalctl -u kidea-helper` dan log operasional mencatat eksekusi tanpa password.
   - **Verifikasi SMB nyata di VM (Tahap 2, dengan `samba` terpasang dari ISO):**
     1. Pastikan status layanan SMB hidup di VM: `systemctl status smbd kidea-helper` dan cek `GET /api/storage/overview` (`smbStatus.helperAvailable=true`, `installed=true`, `running=true`).
     2. Dari UI Admin (`Berbagi Folder` -> **Kata Sandi Akses Folder (SMB)**), atur kata sandi SMB pengguna (min. 8 karakter); pastikan tidak ada kata sandi yang tercetak di `journalctl -u kidea-helper` maupun log operasional KIDEA.
     3. Buat share `Keluarga` hanya untuk pengguna tertentu lalu klik sinkronkan; verifikasi isi `/etc/samba/kidea-shares.conf`, `/etc/samba/kidea-users.map`, dan `testparm -s`.
     4. Uji akses dari host/perangkat kedua memakai `smbclient` atau Windows Explorer dengan username KIDEA + kata sandi SMB yang diizinkan (wajib berhasil baca/tulis) serta akun tidak diizinkan atau guest anonim (wajib ditolak `NT_STATUS_ACCESS_DENIED` / `NT_STATUS_LOGON_FAILURE`).
