#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Universal KIDEA OS Linux Installer (amd64 & arm64)
# Supports Debian 12+, Ubuntu 22.04+, Raspberry Pi OS (64-bit), and Armbian.
set -euo pipefail

KIDEA_REPO="${KIDEA_REPO:-khavibadrian26/KideaOS-Beta}"
KIDEA_VERSION="${KIDEA_VERSION:-latest}"
KIDEA_RELEASE_URL="${KIDEA_RELEASE_URL:-}"
KIDEA_PORT="${KIDEA_PORT:-8088}"
KIDEA_APPDATA_DIR="${KIDEA_APPDATA_DIR:-/DATA/AppData}"

INSTALL_DOCKER=1
STRICT_SECURITY=0
INSTALL_SAMBA=1
USE_HTTPS=1
DRY_RUN=0
UNINSTALL=0
PURGE_DATA=0
ASSUME_YES=0
TARBALL_PATH=""
FROM_DIR=""
SHA256_EXPECTED=""
SKIP_CHECKSUM=0
ARCH_OVERRIDE=""

WORK_DIR=""
BACKUP_DIR=""
ROLLBACK_ARMED=0
WAS_UPGRADE=0
RESOLVED_VERSION=""
BUNDLE_DIR=""
BIN_KIDEAD=""
BIN_HELPER=""
WEB_DIR=""
SYSTEMD_DIR=""

log() {
  printf '[kidea-install] %s\n' "$*"
}

warn() {
  printf '[kidea-install] PERINGATAN: %s\n' "$*" >&2
}

die() {
  printf '[kidea-install] GAGAL: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Installer Resmi KIDEA OS untuk Linux (amd64 & arm64)

Pemakaian:
  curl -fsSL https://github.com/khavibadrian26/KideaOS-Beta/releases/latest/download/install-kidea.sh -o install-kidea.sh &&
    sudo bash ./install-kidea.sh
  sudo bash install-kidea.sh [opsi]

Opsi Sumber Paket:
  --version <vX.Y.Z|latest>   Versi rilis GitHub (default: latest)
  --repo <owner/repo>         Repositori GitHub (default: khavibadrian26/KideaOS-Beta)
  --release-url <url>         URL dasar unduhan kustom (berisi kidea-os-linux-<arch>.tar.gz)
  --tarball <path>            Arsip KIDEA lokal, dependensi dapat memerlukan APT
  --from-dir <dir>            Pasang dari direktori build lokal (mis. dist-linux)
  --sha256 <hex>              Hash SHA-256 yang diharapkan untuk arsip tarball
  --skip-checksum             Lewati verifikasi SHA-256 arsip (tidak disarankan)

Opsi Konfigurasi & Keamanan:
  --port <1-65535>            Port web/API KIDEA Control (default: 8088)
  --http                      Jalankan HTTP biasa tanpa --https
  --appdata-dir <path>        Direktori data aplikasi Docker (default: /DATA/AppData)
  --no-docker                 Jangan pasang Docker Engine atau aktifkan akses App Store
  --strict                    Least-privilege ketat: nonaktifkan akses Docker App Store di kidea-helper
  --no-samba                  Jangan pasang atau aktifkan Samba (smbd)

Opsi Operasional:
  --dry-run                   Tampilkan rencana instalasi/pencabutan tanpa mengubah sistem
  --arch <amd64|arm64>        Simulasi arsitektur target (hanya berlaku bersama --dry-run)
  --uninstall                 Hapus layanan dan biner KIDEA (data /var/lib/kidea dipertahankan)
  --purge-data                Hapus juga /var/lib/kidea & AppData saat --uninstall --yes
  --yes, -y                   Konfirmasi otomatis untuk aksi berisiko (--purge-data)
  --help, -h                  Tampilkan bantuan ini
EOF
}

normalize_arch() {
  local raw="${1:-}"
  case "$(printf '%s' "$raw" | tr '[:upper:]' '[:lower:]')" in
    amd64|x86_64|x64)
      printf 'amd64'
      ;;
    arm64|aarch64|armv8l|armv8)
      printf 'arm64'
      ;;
    *)
      return 1
      ;;
  esac
}

require_arg() {
  local flag="$1"
  local val="${2:-}"
  if [[ -z "$val" || "$val" == --* ]]; then
    die "Opsi $flag membutuhkan nilai."
  fi
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --version)
        require_arg "$1" "${2:-}"
        KIDEA_VERSION="$2"
        shift 2
        ;;
      --version=*)
        KIDEA_VERSION="${1#*=}"
        shift
        ;;
      --repo)
        require_arg "$1" "${2:-}"
        KIDEA_REPO="$2"
        shift 2
        ;;
      --repo=*)
        KIDEA_REPO="${1#*=}"
        shift
        ;;
      --release-url)
        require_arg "$1" "${2:-}"
        KIDEA_RELEASE_URL="$2"
        shift 2
        ;;
      --release-url=*)
        KIDEA_RELEASE_URL="${1#*=}"
        shift
        ;;
      --tarball)
        require_arg "$1" "${2:-}"
        TARBALL_PATH="$2"
        shift 2
        ;;
      --tarball=*)
        TARBALL_PATH="${1#*=}"
        shift
        ;;
      --from-dir)
        require_arg "$1" "${2:-}"
        FROM_DIR="$2"
        shift 2
        ;;
      --from-dir=*)
        FROM_DIR="${1#*=}"
        shift
        ;;
      --sha256)
        require_arg "$1" "${2:-}"
        SHA256_EXPECTED="$2"
        shift 2
        ;;
      --sha256=*)
        SHA256_EXPECTED="${1#*=}"
        shift
        ;;
      --skip-checksum)
        SKIP_CHECKSUM=1
        shift
        ;;
      --port)
        require_arg "$1" "${2:-}"
        KIDEA_PORT="$2"
        shift 2
        ;;
      --port=*)
        KIDEA_PORT="${1#*=}"
        shift
        ;;
      --http)
        USE_HTTPS=0
        shift
        ;;
      --no-docker)
        INSTALL_DOCKER=0
        shift
        ;;
      --strict)
        STRICT_SECURITY=1
        shift
        ;;
      --no-samba)
        INSTALL_SAMBA=0
        shift
        ;;
      --appdata-dir)
        require_arg "$1" "${2:-}"
        KIDEA_APPDATA_DIR="$2"
        shift 2
        ;;
      --appdata-dir=*)
        KIDEA_APPDATA_DIR="${1#*=}"
        shift
        ;;
      --arch)
        require_arg "$1" "${2:-}"
        ARCH_OVERRIDE="$2"
        shift 2
        ;;
      --arch=*)
        ARCH_OVERRIDE="${1#*=}"
        shift
        ;;
      --dry-run)
        DRY_RUN=1
        shift
        ;;
      --uninstall)
        UNINSTALL=1
        shift
        ;;
      --purge-data)
        PURGE_DATA=1
        shift
        ;;
      --yes|-y)
        ASSUME_YES=1
        shift
        ;;
      --help|-h)
        usage
        exit 0
        ;;
      *)
        die "Opsi tidak dikenal: $1 (jalankan dengan --help untuk bantuan)"
        ;;
    esac
  done
}

validate_inputs() {
  if [[ -n "$TARBALL_PATH" && -n "$FROM_DIR" ]]; then
    die "Pilih salah satu antara --tarball atau --from-dir, bukan keduanya."
  fi

  if ! [[ "$KIDEA_PORT" =~ ^[0-9]+$ ]] || (( KIDEA_PORT < 1 || KIDEA_PORT > 65535 )); then
    die "Port tidak valid: '$KIDEA_PORT'. Gunakan angka 1 sampai 65535."
  fi

  if [[ -z "$KIDEA_APPDATA_DIR" || "$KIDEA_APPDATA_DIR" != /* ]]; then
    die "--appdata-dir harus berupa path absolut (mis. /DATA/AppData), dapat: '$KIDEA_APPDATA_DIR'"
  fi
  if [[ "$KIDEA_APPDATA_DIR" =~ [[:space:]] ]] || [[ "$KIDEA_APPDATA_DIR" == *".."* ]]; then
    die "--appdata-dir tidak boleh mengandung spasi atau segmen '..': '$KIDEA_APPDATA_DIR'"
  fi
  KIDEA_APPDATA_DIR="${KIDEA_APPDATA_DIR%/}"
  [[ -z "$KIDEA_APPDATA_DIR" ]] && KIDEA_APPDATA_DIR="/"
  case "$KIDEA_APPDATA_DIR" in
    /|/etc|/usr|/var|/home|/root|/bin|/sbin|/lib|/lib64|/boot|/dev|/proc|/sys|/run|/opt|/srv|/mnt|/media|/tmp)
      die "--appdata-dir tidak boleh menunjuk direktori sistem '$KIDEA_APPDATA_DIR'."
      ;;
  esac

  if [[ -n "$SHA256_EXPECTED" ]]; then
    SHA256_EXPECTED="$(printf '%s' "$SHA256_EXPECTED" | tr '[:upper:]' '[:lower:]')"
    if ! [[ "$SHA256_EXPECTED" =~ ^[0-9a-f]{64}$ ]]; then
      die "--sha256 harus berupa 64 karakter hex yang valid."
    fi
  fi

  if [[ -n "$ARCH_OVERRIDE" ]]; then
    if [[ "$DRY_RUN" -ne 1 ]]; then
      die "Opsi --arch hanya boleh dipakai bersama --dry-run untuk simulasi."
    fi
    if ! ARCH_OVERRIDE="$(normalize_arch "$ARCH_OVERRIDE")"; then
      die "Arsitektur --arch tidak didukung: '$ARCH_OVERRIDE' (gunakan amd64 atau arm64)."
    fi
  fi

  if [[ "$PURGE_DATA" -eq 1 ]]; then
    if [[ "$UNINSTALL" -ne 1 || "$ASSUME_YES" -ne 1 ]]; then
      die "--purge-data hanya dapat digunakan bersama --uninstall dan --yes."
    fi
  fi
}

detect_arch() {
  if [[ -n "$ARCH_OVERRIDE" ]]; then
    printf '%s' "$ARCH_OVERRIDE"
    return 0
  fi

  local raw=""
  if command -v dpkg >/dev/null 2>&1; then
    raw="$(dpkg --print-architecture 2>/dev/null || true)"
  fi
  if [[ -z "$raw" ]]; then
    raw="$(uname -m)"
  fi

  local norm=""
  if ! norm="$(normalize_arch "$raw")"; then
    die "Arsitektur '$raw' tidak didukung. KideaOS membutuhkan Linux 64-bit (amd64/x86_64 atau arm64/aarch64)."
  fi
  printf '%s' "$norm"
}

read_os_field() {
  local key="$1"
  if [[ ! -f /etc/os-release ]]; then
    return 0
  fi
  awk -F= -v k="$key" '$1 == k { val=$2; gsub(/^["'\'']|["'\'']$/, "", val); print val; exit }' /etc/os-release
}

detect_os() {
  if [[ ! -f /etc/os-release ]]; then
    if [[ "$DRY_RUN" -eq 1 ]]; then
      OS_ID="unknown"
      OS_ID_LIKE="debian"
      OS_PRETTY="Unknown (--dry-run)"
      OS_CODENAME="bookworm"
      return 0
    fi
    die "/etc/os-release tidak ditemukan. OS tidak dikenali."
  fi

  OS_ID="$(read_os_field ID | tr '[:upper:]' '[:lower:]')"
  OS_ID_LIKE="$(read_os_field ID_LIKE | tr '[:upper:]' '[:lower:]')"
  OS_PRETTY="$(read_os_field PRETTY_NAME)"
  OS_CODENAME="$(read_os_field VERSION_CODENAME | tr '[:upper:]' '[:lower:]')"
  OS_UBUNTU_CODENAME="$(read_os_field UBUNTU_CODENAME | tr '[:upper:]' '[:lower:]')"
  OS_DEBIAN_CODENAME="$(read_os_field DEBIAN_CODENAME | tr '[:upper:]' '[:lower:]')"

  local supported=0
  case "$OS_ID" in
    debian|ubuntu|raspbian|armbian|linuxmint|pop)
      supported=1
      ;;
  esac
  if [[ "$supported" -eq 0 ]]; then
    if [[ " $OS_ID_LIKE " == *" debian "* || " $OS_ID_LIKE " == *" ubuntu "* ]]; then
      supported=1
    fi
  fi
  if [[ "$supported" -eq 0 ]]; then
    if [[ "$DRY_RUN" -eq 1 ]]; then
      warn "Distro '${OS_PRETTY:-$OS_ID}' bukan keluarga Debian/Ubuntu."
    else
      die "Distro '${OS_PRETTY:-$OS_ID}' belum didukung. Gunakan Debian 12+, Ubuntu 22.04+, Raspberry Pi OS (64-bit), atau Armbian."
    fi
  fi
}

cleanup() {
  local status=$?
  trap - EXIT
  if (( status != 0 && ROLLBACK_ARMED == 1 )); then
    restore_backup
  fi
  if [[ -n "$WORK_DIR" && -d "$WORK_DIR" ]]; then
    rm -rf "$WORK_DIR"
  fi
  exit "$status"
}

restore_backup() {
  if [[ "$ROLLBACK_ARMED" -ne 1 || -z "$BACKUP_DIR" || ! -d "$BACKUP_DIR" ]]; then
    return 0
  fi
  ROLLBACK_ARMED=0
  warn "Mengembalikan berkas KIDEA sebelum pemasangan ini. Data pengguna tetap disimpan."
  systemctl stop kidead.service >/dev/null 2>&1 || true
  systemctl stop kidea-helper.service >/dev/null 2>&1 || true
  for unit in kidead.service kidea-helper.service; do
    if [[ ! -f "$BACKUP_DIR/$unit" ]]; then
      systemctl disable "$unit" >/dev/null 2>&1 || true
    fi
  done

  if [[ -f "$BACKUP_DIR/kidead" ]]; then
    install -D -m 0755 "$BACKUP_DIR/kidead" /usr/local/bin/kidead || true
  else
    rm -f /usr/local/bin/kidead || true
  fi
  if [[ -f "$BACKUP_DIR/kidea-helper" ]]; then
    install -D -m 0755 "$BACKUP_DIR/kidea-helper" /usr/local/bin/kidea-helper || true
  else
    rm -f /usr/local/bin/kidea-helper || true
  fi

  if [[ -d "$BACKUP_DIR/web" ]]; then
    rm -rf /opt/kidea/web
    mkdir -p /opt/kidea/web
    cp -a "$BACKUP_DIR/web/." /opt/kidea/web/ || true
    chmod -R a+rX /opt/kidea/web || true
  else
    rm -rf /opt/kidea/web
  fi

  for unit in kidead.service kidea-helper.service; do
    if [[ -f "$BACKUP_DIR/$unit" ]]; then
      install -m 0644 "$BACKUP_DIR/$unit" "/etc/systemd/system/$unit" || true
    else
      rm -f "/etc/systemd/system/$unit" || true
    fi
  done

  for dropin in 10-config.conf 20-docker-appstore.conf; do
    if [[ -f "$BACKUP_DIR/$dropin" ]]; then
      mkdir -p /etc/systemd/system/kidead.service.d
      install -m 0644 "$BACKUP_DIR/$dropin" "/etc/systemd/system/kidead.service.d/$dropin" || true
    else
      rm -f "/etc/systemd/system/kidead.service.d/$dropin" || true
    fi
  done
  if [[ -f "$BACKUP_DIR/helper-20-strict-no-docker.conf" ]]; then
    mkdir -p /etc/systemd/system/kidea-helper.service.d
    install -m 0644 "$BACKUP_DIR/helper-20-strict-no-docker.conf" /etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf || true
  else
    rm -f /etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf || true
  fi

  if [[ -f "$BACKUP_DIR/kidea-release" ]]; then
    cp -f "$BACKUP_DIR/kidea-release" /etc/kidea-release || true
  else
    rm -f /etc/kidea-release || true
  fi

  systemctl daemon-reload >/dev/null 2>&1 || true
  if [[ -f /etc/systemd/system/kidea-helper.service ]]; then
    systemctl restart kidea-helper.service >/dev/null 2>&1 || true
  fi
  if [[ -f /etc/systemd/system/kidead.service ]]; then
    systemctl restart kidead.service >/dev/null 2>&1 || true
  fi
}

check_listener() {
  local listeners pid
  if ! command -v ss >/dev/null; then
    if (( DRY_RUN )); then return; fi
    die "Pasang iproute2 untuk memeriksa apakah port $KIDEA_PORT tersedia."
  fi
  listeners="$(ss -H -ltnp "sport = :${KIDEA_PORT}")" || die "Gagal memeriksa port $KIDEA_PORT."
  [[ -n "$listeners" ]] || return 0
  if (( DRY_RUN )); then
    warn "Port $KIDEA_PORT sedang digunakan. Saat pemasangan hanya layanan kidead yang dikelola systemd dapat menggunakan port ini."
    return 0
  fi
  pid="$(systemctl show -p MainPID --value kidead.service 2>/dev/null || true)"
  if [[ "$pid" =~ ^[1-9][0-9]*$ ]] && ! grep -qvF "pid=$pid," <<<"$listeners"; then
    return 0
  fi
  die "Port $KIDEA_PORT sudah dipakai layanan lain. Pilih port kosong dengan --port, misalnya --port 8089."
}

run_preflight() {
  ARCH="$(detect_arch)"
  detect_os

  if [[ "$DRY_RUN" -eq 0 ]]; then
    if [[ "$(id -u)" -ne 0 ]]; then
      die "Installer harus dijalankan sebagai root (gunakan sudo). Untuk simulasi, jalankan dengan --dry-run."
    fi
    if [[ ! -d /run/systemd/system ]]; then
      die "systemd tidak aktif (/run/systemd/system tidak ditemukan). KideaOS memerlukan Linux berbasis systemd."
    fi
  fi

  if (( ! UNINSTALL )); then
    check_listener
    if (( ! DRY_RUN )); then
      local avail_mb
      avail_mb="$(df -Pm / | awk 'NR==2 {print $4}')"
      [[ "$avail_mb" =~ ^[0-9]+$ ]] || die "Ruang kosong pada / tidak dapat diperiksa."
      (( avail_mb >= 300 )) || die "Tersisa $avail_mb MiB pada /. Siapkan minimal 300 MiB untuk KIDEA dan ruang tambahan untuk Docker dan Samba."
    fi
  fi
}

resolve_download_url() {
  local arch="$1"
  local filename="kidea-os-linux-${arch}.tar.gz"
  if [[ -n "$KIDEA_RELEASE_URL" ]]; then
    printf '%s/%s' "${KIDEA_RELEASE_URL%/}" "$filename"
  elif [[ "$KIDEA_VERSION" == "latest" ]]; then
    printf 'https://github.com/%s/releases/latest/download/%s' "$KIDEA_REPO" "$filename"
  else
    printf 'https://github.com/%s/releases/download/%s/%s' "$KIDEA_REPO" "$KIDEA_VERSION" "$filename"
  fi
}

download_file() {
  local url="$1"
  local dest="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --connect-timeout 15 -o "$dest" "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -q --tries=3 --timeout=15 -O "$dest" "$url"
  else
    die "curl maupun wget tidak tersedia untuk mengunduh rilis."
  fi
}

verify_file_sha256() {
  local file="$1"
  local expected="$2"
  if ! command -v sha256sum >/dev/null 2>&1; then
    die "Perintah sha256sum tidak ditemukan."
  fi
  local actual
  actual="$(sha256sum "$file" | awk '{print tolower($1)}')"
  expected="$(printf '%s' "$expected" | tr '[:upper:]' '[:lower:]')"
  if [[ "$actual" != "$expected" ]]; then
    die "Checksum SHA-256 tidak cocok untuk ${file}! Diharapkan: ${expected}, Aktual: ${actual}"
  fi
}

extract_hash_from_file() {
  local sum_file="$1"
  awk 'NF >= 1 { print tolower($1); exit }' "$sum_file"
}

verify_elf_arch() {
  local bin_path="$1"
  local expected_arch="$2"
  if [[ ! -s "$bin_path" ]]; then
    die "Binary kosong atau tidak ditemukan: $bin_path"
  fi
  local magic
  magic="$(od -An -v -t x1 -N 4 "$bin_path" | tr -d '[:space:]')"
  if [[ "$magic" != "7f454c46" ]]; then
    die "File bukan binary ELF Linux yang valid: $bin_path (header=$magic)"
  fi
  local machine
  machine="$(od -An -v -t u2 -j 18 -N 2 "$bin_path" | tr -d '[:space:]')"
  case "${expected_arch}:${machine}" in
    amd64:62|arm64:183)
      ;;
    *)
      die "Arsitektur ELF binary ${bin_path} tidak cocok dengan host '${expected_arch}' (e_machine=${machine})."
      ;;
  esac
}

locate_bundle_layout() {
  local root_dir="$1"
  local arch="$2"

  if [[ -d "$root_dir/kidea-os" ]]; then
    BUNDLE_DIR="$root_dir/kidea-os"
  else
    BUNDLE_DIR="$root_dir"
  fi

  if [[ -s "$BUNDLE_DIR/SHA256SUMS" && "$SKIP_CHECKSUM" -eq 0 ]]; then
    if command -v sha256sum >/dev/null 2>&1; then
      if [[ -n "$FROM_DIR" ]]; then
        log "Melewati pengecekan penuh SHA256SUMS direktori pengembangan (--from-dir)..."
      else
        log "Memverifikasi integritas internal SHA256SUMS..."
        (cd "$BUNDLE_DIR" && sha256sum -c SHA256SUMS >/dev/null)
      fi
    fi
  fi

  if [[ -f "$BUNDLE_DIR/kidead" ]]; then
    BIN_KIDEAD="$BUNDLE_DIR/kidead"
    BIN_HELPER="$BUNDLE_DIR/kidea-helper"
  elif [[ -f "$BUNDLE_DIR/linux-${arch}/kidead" ]]; then
    BIN_KIDEAD="$BUNDLE_DIR/linux-${arch}/kidead"
    BIN_HELPER="$BUNDLE_DIR/linux-${arch}/kidea-helper"
  else
    die "Binary kidead untuk ${arch} tidak ditemukan di ${BUNDLE_DIR}."
  fi

  if [[ -f "$BUNDLE_DIR/web/index.html" ]]; then
    WEB_DIR="$BUNDLE_DIR/web"
  elif [[ -f "$BUNDLE_DIR/web/dist/index.html" ]]; then
    WEB_DIR="$BUNDLE_DIR/web/dist"
  else
    die "Frontend Web UI (index.html) tidak ditemukan di ${BUNDLE_DIR}/web."
  fi

  local repo_root=""
  if [[ -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]:-}" ]]; then
    repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  fi

  if [[ -d "$BUNDLE_DIR/systemd" && -f "$BUNDLE_DIR/systemd/kidead.service" ]]; then
    SYSTEMD_DIR="$BUNDLE_DIR/systemd"
  elif [[ -n "$repo_root" && -f "$repo_root/iso/kidead.service" ]]; then
    SYSTEMD_DIR="$repo_root/iso"
  else
    die "Unit systemd (kidead.service & kidea-helper.service) tidak ditemukan dalam paket."
  fi

  test -s "$BIN_KIDEAD" || die "File kidead kosong: $BIN_KIDEAD"
  test -s "$BIN_HELPER" || die "File kidea-helper kosong: $BIN_HELPER"
  test -s "$WEB_DIR/index.html" || die "File web/index.html kosong."
  test -s "$SYSTEMD_DIR/kidead.service" || die "File kidead.service tidak ditemukan."
  test -s "$SYSTEMD_DIR/kidea-helper.service" || die "File kidea-helper.service tidak ditemukan."

  verify_elf_arch "$BIN_KIDEAD" "$arch"
  verify_elf_arch "$BIN_HELPER" "$arch"

  if [[ -s "$BUNDLE_DIR/VERSION" ]]; then
    RESOLVED_VERSION="$(tr -d '[:space:]' < "$BUNDLE_DIR/VERSION")"
  elif [[ -n "$repo_root" && -s "$repo_root/VERSION" ]]; then
    RESOLVED_VERSION="$(tr -d '[:space:]' < "$repo_root/VERSION")"
  else
    RESOLVED_VERSION="$KIDEA_VERSION"
  fi
}

prepare_bundle() {
  WORK_DIR="$(mktemp -d /tmp/kidea-install.XXXXXX)"
  BACKUP_DIR="$WORK_DIR/backup"

  if [[ -n "$FROM_DIR" ]]; then
    [[ -d "$FROM_DIR" ]] || die "Direktori --from-dir tidak ditemukan: $FROM_DIR"
    locate_bundle_layout "$FROM_DIR" "$ARCH"
    return 0
  fi

  local archive_file=""
  if [[ -n "$TARBALL_PATH" ]]; then
    [[ -f "$TARBALL_PATH" ]] || die "File --tarball tidak ditemukan: $TARBALL_PATH"
    archive_file="$TARBALL_PATH"
    if [[ "$SKIP_CHECKSUM" -eq 0 ]]; then
      if [[ -n "$SHA256_EXPECTED" ]]; then
        log "Memverifikasi checksum tarball terhadap --sha256..."
        verify_file_sha256 "$archive_file" "$SHA256_EXPECTED"
      elif [[ -f "${archive_file}.sha256" ]]; then
        local sibling_hash
        sibling_hash="$(extract_hash_from_file "${archive_file}.sha256")"
        [[ -n "$sibling_hash" ]] || die "Berkas ${archive_file}.sha256 kosong."
        log "Memverifikasi checksum tarball menggunakan ${archive_file}.sha256..."
        verify_file_sha256 "$archive_file" "$sibling_hash"
      else
        warn "Berkas .sha256 eksternal tidak ditemukan untuk ${archive_file}; memverifikasi SHA256SUMS internal setelah ekstraksi."
      fi
    fi
  else
    local url
    url="$(resolve_download_url "$ARCH")"
    archive_file="$WORK_DIR/kidea-os-linux-${ARCH}.tar.gz"
    local sum_file="${archive_file}.sha256"
    log "Mengunduh paket KIDEA OS (${ARCH}) dari: $url"
    download_file "$url" "$archive_file" || die "Paket tidak dapat diunduh. Periksa jaringan dan akses rilis, atau gunakan --tarball dengan paket lokal dan checksum."
    if [[ "$SKIP_CHECKSUM" -eq 0 ]]; then
      if [[ -n "$SHA256_EXPECTED" ]]; then
        log "Memverifikasi checksum unduhan terhadap --sha256..."
        verify_file_sha256 "$archive_file" "$SHA256_EXPECTED"
      else
        log "Mengunduh checksum SHA-256: ${url}.sha256"
        if ! download_file "${url}.sha256" "$sum_file"; then
          die "Berkas checksum .sha256 tidak tersedia. Periksa rilis atau gunakan --sha256 dengan hash resmi."
        fi
        local expected_hash
        expected_hash="$(extract_hash_from_file "$sum_file")"
        [[ -n "$expected_hash" ]] || die "Isi berkas .sha256 kosong."
        verify_file_sha256 "$archive_file" "$expected_hash"
      fi
    fi
  fi

  mkdir -p "$WORK_DIR/extract"
  tar -xzf "$archive_file" -C "$WORK_DIR/extract"
  locate_bundle_layout "$WORK_DIR/extract" "$ARCH"
}

print_dry_run_plan() {
  local mode="Instalasi Baru / Upgrade"
  if [[ "$UNINSTALL" -eq 1 ]]; then
    mode="Uninstall (Pencabutan Layanan)"
  fi

  local resolved_source=""
  if [[ -n "$FROM_DIR" ]]; then
    resolved_source="direktori lokal: ${FROM_DIR}"
  elif [[ -n "$TARBALL_PATH" ]]; then
    resolved_source="tarball lokal: ${TARBALL_PATH}"
  else
    resolved_source="$(resolve_download_url "$ARCH")"
  fi

  cat <<EOF
================================================================
  KIDEA OS Installer — Mode Simulasi (--dry-run)
  Tidak ada perubahan yang dilakukan pada sistem Anda.
================================================================
Mode             : ${mode}
OS Terdeteksi    : ${OS_PRETTY:-$OS_ID} (id=${OS_ID}, codename=${OS_CODENAME:-none})
Arsitektur Target: ${ARCH}
Sumber Paket     : ${resolved_source}
EOF

  if [[ "$UNINSTALL" -eq 1 ]]; then
    cat <<EOF
Aksi Uninstall:
  1. Hentikan dan nonaktifkan: kidead.service, kidea-helper.service
  2. Hapus binary: /usr/local/bin/kidead, /usr/local/bin/kidea-helper
  3. Hapus Web UI: /opt/kidea/web
  4. Hapus unit & drop-in: /etc/systemd/system/kidead.service(.d), kidea-helper.service, /etc/kidea-release
  5. Data pengguna: $(if [[ "$PURGE_DATA" -eq 1 ]]; then printf 'DIHAPUS (--purge-data --yes): /var/lib/kidea & %s' "$KIDEA_APPDATA_DIR"; else printf 'DIPERTAHANKAN: /var/lib/kidea & %s' "$KIDEA_APPDATA_DIR"; fi)
EOF
    return 0
  fi

  if [[ -n "$TARBALL_PATH" || -n "$FROM_DIR" ]]; then
    prepare_bundle
    log "Verifikasi paket offline & ELF ${ARCH} sukses (versi paket: ${RESOLVED_VERSION})."
  fi

  cat <<EOF
Rencana Instalasi:
  - Port & Protokol : ${KIDEA_PORT} ($(if [[ "$USE_HTTPS" -eq 1 ]]; then printf 'HTTPS (self-signed lokal)'; else printf 'HTTP (--http)'; fi))
  - User Layanan    : kidea-svc (/var/lib/kidea, /var/lib/kidea/nas-storage)
  - Binary          : /usr/local/bin/kidead, /usr/local/bin/kidea-helper
  - Web UI          : /opt/kidea/web
  - Docker Engine   : $(if [[ "$INSTALL_DOCKER" -eq 1 ]]; then printf 'Pasang otomatis (APT Docker/Debian) + Compose v2'; else printf 'Dilewati (--no-docker)'; fi)
  - Izin App Store  : $(if [[ "$INSTALL_DOCKER" -eq 1 && "$STRICT_SECURITY" -eq 0 ]]; then printf 'Aktif terisolasi via kidea-helper + 20-docker-appstore.conf (tanpa grup docker; AppData: %s)' "$KIDEA_APPDATA_DIR"; elif [[ "$STRICT_SECURITY" -eq 1 ]]; then printf 'Mode Ketat (--strict): kidea-svc tanpa grup docker & Docker App Store dinonaktifkan di kidea-helper'; else printf 'Tidak aktif (--no-docker)'; fi)
  - Samba (smbd)    : $(if [[ "$INSTALL_SAMBA" -eq 1 ]]; then printf 'Pasang & aktifkan smbd.service untuk Berbagi Folder'; else printf 'Dilewati (--no-samba)'; fi)
  - TTY Console     : Tidak mengubah getty@tty1.service
================================================================
EOF
}

backup_existing_install() {
  mkdir -p "$BACKUP_DIR"
  if [[ -e /usr/local/bin/kidead ]]; then
    WAS_UPGRADE=1
    cp -a /usr/local/bin/kidead "$BACKUP_DIR/kidead"
  fi
  if [[ -e /usr/local/bin/kidea-helper ]]; then
    cp -a /usr/local/bin/kidea-helper "$BACKUP_DIR/kidea-helper"
  fi
  if [[ -d /opt/kidea/web ]]; then
    mkdir -p "$BACKUP_DIR/web"
    cp -a /opt/kidea/web/. "$BACKUP_DIR/web/"
  fi
  for unit in kidead.service kidea-helper.service; do
    if [[ -f "/etc/systemd/system/$unit" ]]; then
      cp -a "/etc/systemd/system/$unit" "$BACKUP_DIR/$unit"
    fi
  done
  for dropin in 10-config.conf 20-docker-appstore.conf; do
    if [[ -f "/etc/systemd/system/kidead.service.d/$dropin" ]]; then
      cp -a "/etc/systemd/system/kidead.service.d/$dropin" "$BACKUP_DIR/$dropin"
    fi
  done
  if [[ -f /etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf ]]; then
    cp -a /etc/systemd/system/kidea-helper.service.d/20-strict-no-docker.conf "$BACKUP_DIR/helper-20-strict-no-docker.conf"
  fi
  if [[ -f /etc/kidea-release ]]; then
    cp -a /etc/kidea-release "$BACKUP_DIR/kidea-release"
  fi
  ROLLBACK_ARMED=1
}

ensure_service_user_and_dirs() {
  if ! getent passwd kidea-svc >/dev/null 2>&1; then
    log "Membuat user sistem terbatas kidea-svc..."
    useradd --system --user-group --home-dir /var/lib/kidea --shell /usr/sbin/nologin kidea-svc
  fi

  install -d -o kidea-svc -g kidea-svc -m 0700 /var/lib/kidea /var/lib/kidea/nas-storage /var/lib/kidea/apps /var/lib/kidea/system-updates
  install -d -o root -g root -m 0755 /mnt/kidea-usb /mnt/kidea-pool /opt/kidea /etc/exports.d
  if [[ ! -e /nas && ! -L /nas ]]; then
    ln -s /var/lib/kidea/nas-storage /nas
  fi
}

apt_update_once() {
  if [[ "${APT_UPDATED:-0}" -eq 0 ]]; then
    command -v apt-get >/dev/null || die "APT diperlukan untuk memasang dependensi yang belum tersedia."
    log "Memeriksa sumber paket APT sebelum mengubah instalasi KIDEA..."
    if ! DEBIAN_FRONTEND=noninteractive apt-get -o APT::Update::Error-Mode=any update -y 2>&1 | tee "$WORK_DIR/apt-update.log"; then
      if grep -qi 'cdrom:' "$WORK_DIR/apt-update.log"; then
        die "APT masih menggunakan CD-ROM. Nonaktifkan sumber cdrom: yang tidak tersedia di /etc/apt/sources.list atau /etc/apt/sources.list.d/, aktifkan mirror jaringan, lalu jalankan sudo apt-get update dan ulangi pemasangan. Berkas KIDEA belum diubah."
      fi
      die "APT gagal memperbarui daftar paket. Periksa koneksi dan sumber paket, jalankan sudo apt-get update, lalu ulangi pemasangan. Berkas KIDEA belum diubah."
    fi
    APT_UPDATED=1
  fi
}

install_docker_engine() {
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    log "Docker Engine dan Docker Compose v2 sudah terpasang."
  else
    log "Memasang Docker Engine dan Docker Compose v2 untuk ${ARCH}..."
    apt_update_once
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates curl gnupg

    local repo_flavor=""
    local codename=""
    if [[ "$OS_ID" == "ubuntu" || -n "${OS_UBUNTU_CODENAME:-}" ]]; then
      repo_flavor="ubuntu"
      codename="${OS_UBUNTU_CODENAME:-$OS_CODENAME}"
    else
      repo_flavor="debian"
      codename="${OS_DEBIAN_CODENAME:-$OS_CODENAME}"
    fi

    local repo_ok=0
    if [[ -n "$codename" ]]; then
      install -d -m 0755 /etc/apt/keyrings
      if curl -fsSL "https://download.docker.com/linux/${repo_flavor}/gpg" | gpg --dearmor --yes -o /etc/apt/keyrings/docker.gpg; then
        chmod a+r /etc/apt/keyrings/docker.gpg
        cat > /etc/apt/sources.list.d/docker.list <<EOF
deb [arch=${ARCH} signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/${repo_flavor} ${codename} stable
EOF
        if DEBIAN_FRONTEND=noninteractive apt-get update -y; then
          if DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin; then
            repo_ok=1
          fi
        fi
      fi
    fi

    if [[ "$repo_ok" -eq 0 ]]; then
      warn "Repositori resmi Docker gagal untuk codename '${codename:-unknown}'. Mencoba paket distro docker.io..."
      rm -f /etc/apt/sources.list.d/docker.list
      apt-get update -y
      DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends docker.io
      local plugin
      for plugin in docker-compose-v2 docker-compose-plugin docker-compose; do
        if DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "$plugin" && docker compose version >/dev/null 2>&1; then break; fi
      done
    fi
  fi

  if ! getent group docker >/dev/null 2>&1; then
    groupadd --system docker
  fi
  systemctl enable --now docker.service
  docker compose version >/dev/null 2>&1 || die "Docker Compose v2 atau lebih baru diperlukan. Periksa docker compose version atau gunakan --no-docker."
  systemctl is-active --quiet docker.service || die "Docker belum aktif. Periksa systemctl status docker."
}

install_samba_service() {
  if [[ -x /usr/sbin/smbd && -x /usr/bin/smbpasswd ]]; then
    log "Samba (smbd) sudah terpasang."
  else
    log "Memasang Samba (smbd) untuk layanan Berbagi Folder..."
    apt_update_once
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends samba
  fi

  systemctl enable --now smbd.service
  systemctl is-active --quiet smbd.service || die "Samba belum aktif. Periksa systemctl status smbd."
}

install_storage_and_backup_tools() {
  log "Memeriksa alat penyimpanan & cadangan opsional (SMART, NFS, RAID/Btrfs, Restic, Rclone)..."
  apt_update_once
  local pkg
  for pkg in smartmontools nfs-kernel-server mdadm btrfs-progs restic rclone; do
    if ! dpkg -s "$pkg" >/dev/null 2>&1; then
      if ! DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "$pkg"; then
        warn "Paket opsional '${pkg}' tidak tersedia di repositori ini; melewati."
      fi
    fi
  done
  install -d -m 0755 /etc/exports.d
  if systemctl list-unit-files nfs-server.service >/dev/null 2>&1; then
    systemctl enable --now nfs-server.service >/dev/null 2>&1 || warn "Layanan nfs-server belum aktif di kernel ini."
  fi
}

prepare_samba_files() {
  install -d -m 0755 /etc/samba
  if [[ ! -f /etc/samba/kidea-shares.conf ]]; then
    printf '# Managed by kidea-helper (KIDEA OS).\n' > /etc/samba/kidea-shares.conf
    chmod 0644 /etc/samba/kidea-shares.conf
  fi
  if [[ ! -f /etc/samba/kidea-users.map ]]; then
    printf '# Managed by kidea-helper (KIDEA OS).\n' > /etc/samba/kidea-users.map
    chmod 0644 /etc/samba/kidea-users.map
  fi

}

configure_systemd_dropins() {
  local dropin_dir="/etc/systemd/system/kidead.service.d"
  mkdir -p "$dropin_dir"

  if [[ "$USE_HTTPS" -eq 0 || "$KIDEA_PORT" -ne 8088 ]]; then
    local https_flag=""
    if [[ "$USE_HTTPS" -eq 1 ]]; then
      https_flag=" --https"
    fi
    cat > "${dropin_dir}/10-config.conf" <<EOF
# Managed by install-kidea.sh
[Service]
ExecStart=
ExecStart=/usr/local/bin/kidead${https_flag} --port ${KIDEA_PORT} --data-dir /var/lib/kidea --web-dir /opt/kidea/web
EOF
    chmod 0644 "${dropin_dir}/10-config.conf"
  else
    rm -f "${dropin_dir}/10-config.conf"
  fi

  local helper_dropin_dir="/etc/systemd/system/kidea-helper.service.d"
  mkdir -p "$helper_dropin_dir"

  if [[ "$INSTALL_DOCKER" -eq 1 && "$STRICT_SECURITY" -eq 0 ]]; then
    mkdir -p "$KIDEA_APPDATA_DIR"
    chown kidea-svc:kidea-svc "$KIDEA_APPDATA_DIR"
    chmod 0755 "$KIDEA_APPDATA_DIR"
    rm -f "${helper_dropin_dir}/20-strict-no-docker.conf"
    cat > "${dropin_dir}/20-docker-appstore.conf" <<EOF
# Managed by install-kidea.sh — configures AppData access for Kidea App Store.
# Security: kidea-svc runs WITHOUT the docker group; Compose execution is
# isolated inside kidea-helper with allowlisted operations and policy checks.
[Service]
ReadWritePaths=${KIDEA_APPDATA_DIR}
Environment=KIDEA_APPDATA_DIR=${KIDEA_APPDATA_DIR}
EOF
    chmod 0644 "${dropin_dir}/20-docker-appstore.conf"
    log "App Store aktif terisolasi via kidea-helper (drop-in 20-docker-appstore.conf; kidea-svc berjalan tanpa grup docker)."
  else
    rm -f "${dropin_dir}/20-docker-appstore.conf"
    if [[ "$STRICT_SECURITY" -eq 1 ]]; then
      cat > "${helper_dropin_dir}/20-strict-no-docker.conf" <<EOF
# Managed by install-kidea.sh — disables Docker/Compose RPC inside kidea-helper (--strict).
[Service]
ExecStart=
ExecStart=/usr/local/bin/kidea-helper --socket /run/kidea/helper.sock --group kidea-svc --nas-root /var/lib/kidea/nas-storage --apps-dir /var/lib/kidea/apps --disable-docker
EOF
      chmod 0644 "${helper_dropin_dir}/20-strict-no-docker.conf"
      log "Mode keamanan ketat (--strict) aktif: kidea-svc tanpa grup docker dan Docker App Store dinonaktifkan di kidea-helper."
    else
      rm -f "${helper_dropin_dir}/20-strict-no-docker.conf"
    fi
  fi
}

wait_for_kidead_health() {
  local proto="https"
  if [[ "$USE_HTTPS" -eq 0 ]]; then
    proto="http"
  fi
  local probe_url="${proto}://127.0.0.1:${KIDEA_PORT}/api/auth/status"

  local i
  for i in $(seq 1 15); do
    if systemctl is-active --quiet kidead.service; then
      if command -v curl >/dev/null 2>&1; then
        if curl -ksSf --max-time 2 "$probe_url" >/dev/null 2>&1; then
          return 0
        fi
      else
        return 0
      fi
    fi
    sleep 1
  done
  return 1
}

install_payload() {
  ensure_service_user_and_dirs
  if (( INSTALL_SAMBA )); then prepare_samba_files; fi
  install -D -m 0755 "$BIN_KIDEAD" /usr/local/bin/kidead
  install -D -m 0755 "$BIN_HELPER" /usr/local/bin/kidea-helper

  install -d /opt/kidea
  rm -rf /opt/kidea/web.new
  mkdir -p /opt/kidea/web.new
  cp -a "$WEB_DIR/." /opt/kidea/web.new/
  chmod -R a+rX /opt/kidea/web.new
  rm -rf /opt/kidea/web
  mv /opt/kidea/web.new /opt/kidea/web

  install -m 0644 "$SYSTEMD_DIR/kidea-helper.service" /etc/systemd/system/kidea-helper.service
  install -m 0644 "$SYSTEMD_DIR/kidead.service" /etc/systemd/system/kidead.service
  local build_commit="" build_time=""
  if [[ -n "$BUNDLE_DIR" && -f "$BUNDLE_DIR/manifest.json" ]]; then
    build_commit="$(sed -n 's/.*"commit"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$BUNDLE_DIR/manifest.json" | head -n 1)"
    build_time="$(sed -n 's/.*"builtAt"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$BUNDLE_DIR/manifest.json" | head -n 1)"
  fi
  {
    printf 'KIDEA OS %s\n' "${RESOLVED_VERSION:-unknown}"
    printf 'VERSION=%s\n' "${RESOLVED_VERSION:-unknown}"
    if [[ -n "$build_commit" ]]; then
      printf 'BUILD_COMMIT=%s\n' "$build_commit"
      printf 'COMMIT=%s\n' "$build_commit"
    fi
    if [[ -n "$build_time" ]]; then
      printf 'BUILD_TIME=%s\n' "$build_time"
      printf 'BUILT_AT=%s\n' "$build_time"
    fi
  } > /etc/kidea-release

  configure_systemd_dropins
}

perform_install() {
  prepare_bundle
  # APT may fail on a stale CD-ROM source, a missing mirror or a network outage.
  # Keep the existing services and all KIDEA files untouched until dependencies are ready.
  if [[ "$INSTALL_DOCKER" -eq 1 ]]; then
    install_docker_engine
  else
    log "Pemasangan Docker dilewati (--no-docker)."
  fi

  if [[ "$INSTALL_SAMBA" -eq 1 ]]; then
    install_samba_service
    install_storage_and_backup_tools
  else
    log "Pemasangan Samba dilewati (--no-samba)."
  fi

  check_listener
  backup_existing_install
  if (( WAS_UPGRADE )); then
    log "Memperbarui KIDEA OS. Data /var/lib/kidea dipertahankan."
  else
    log "Memasang KIDEA OS v${RESOLVED_VERSION} (${ARCH})..."
  fi
  systemctl stop kidead.service >/dev/null 2>&1 || true
  systemctl stop kidea-helper.service >/dev/null 2>&1 || true
  install_payload

  systemctl daemon-reload
  systemctl enable kidea-helper.service >/dev/null
  systemctl restart kidea-helper.service || warn "kidea-helper.service gagal dijalankan; kidead tetap dilanjutkan."

  systemctl enable kidead.service >/dev/null
  systemctl restart kidead.service

  if ! wait_for_kidead_health; then
    warn "Pemeriksaan kesehatan kidead gagal setelah instalasi/upgrade! Log terakhir:"
    journalctl -u kidead -n 25 --no-pager >&2 || true
    restore_backup
    die "kidead tidak merespons di port ${KIDEA_PORT}. Perubahan sebelumnya telah dipulihkan jika tersedia."
  fi

  ROLLBACK_ARMED=0
  print_install_summary
}

print_install_summary() {
  local proto="https" console_flag=""
  if [[ "$USE_HTTPS" -eq 0 ]]; then
    proto="http"
    console_flag=" --console-http"
  fi
  local lan_ip
  lan_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  [[ -z "$lan_ip" ]] && lan_ip="<IP-SERVER>"

  local st_kidead st_helper st_docker st_samba
  st_kidead="$(systemctl is-active kidead.service 2>/dev/null || echo unknown)"
  st_helper="$(systemctl is-active kidea-helper.service 2>/dev/null || echo unknown)"
  st_docker="$(systemctl is-active docker.service 2>/dev/null || echo not-installed)"
  st_samba="$(systemctl is-active smbd.service 2>/dev/null || echo not-installed)"

  cat <<EOF

================================================================
  KIDEA OS berhasil terpasang! (v${RESOLVED_VERSION} · ${ARCH})
================================================================
Akses Web Dashboard : ${proto}://${lan_ip}:${KIDEA_PORT}
Status Layanan      :
  - kidead          : ${st_kidead}
  - kidea-helper    : ${st_helper}
  - docker          : ${st_docker}
  - smbd (Samba)    : ${st_samba}

Aktivasi Pertama Kali:
EOF
  if [[ -f /var/lib/kidea/activation-code ]]; then
    printf '  Kode aktivasi satu kali: %s\n' "$(cat /var/lib/kidea/activation-code 2>/dev/null || echo '<jalankan sudo cat /var/lib/kidea/activation-code>')"
  else
    printf '  Jika ini perangkat baru, lihat kode aktivasi lewat:\n'
    printf '    sudo cat /var/lib/kidea/activation-code\n'
  fi
  cat <<EOF
  Tampilkan QR & alamat LAN di terminal:
    sudo runuser -u kidea-svc -- /usr/local/bin/kidead --console${console_flag} --data-dir /var/lib/kidea --port ${KIDEA_PORT}

Keamanan Jaringan:
  - Jangan ekspos port ${KIDEA_PORT} langsung ke internet publik.
  - Gunakan jaringan LAN lokal atau VPN (Tailscale / WireGuard) untuk akses jarak jauh.
================================================================
EOF
}

perform_uninstall() {
  log "Menghentikan dan menonaktifkan layanan KIDEA OS..."
  systemctl stop kidead.service >/dev/null 2>&1 || true
  systemctl disable kidead.service >/dev/null 2>&1 || true
  systemctl stop kidea-helper.service >/dev/null 2>&1 || true
  systemctl disable kidea-helper.service >/dev/null 2>&1 || true

  rm -f /usr/local/bin/kidead /usr/local/bin/kidea-helper
  rm -rf /opt/kidea/web
  rmdir /opt/kidea 2>/dev/null || true
  rm -rf /etc/systemd/system/kidead.service.d /etc/systemd/system/kidea-helper.service.d
  rm -f /etc/systemd/system/kidead.service /etc/systemd/system/kidea-helper.service /etc/kidea-release
  systemctl daemon-reload

  if [[ "$PURGE_DATA" -eq 1 && "$ASSUME_YES" -eq 1 ]]; then
    warn "Menghapus data KIDEA di /var/lib/kidea dan ${KIDEA_APPDATA_DIR} sesuai --purge-data --yes..."
    rm -rf /var/lib/kidea "$KIDEA_APPDATA_DIR"
    if [[ -L /nas ]]; then
      rm -f /nas
    fi
    if getent passwd kidea-svc >/dev/null 2>&1; then
      userdel kidea-svc >/dev/null 2>&1 || true
    fi
  else
    log "Data pengguna dan AppData di /var/lib/kidea serta ${KIDEA_APPDATA_DIR} tetap dipertahankan."
  fi
  log "Uninstall KIDEA OS selesai."
}

main() {
  parse_args "$@"
  validate_inputs
  run_preflight

  if [[ "$DRY_RUN" -eq 1 ]]; then
    print_dry_run_plan
    exit 0
  fi

  if [[ "$UNINSTALL" -eq 1 ]]; then
    perform_uninstall
    exit 0
  fi

  perform_install
}

# Debian Installer reuses only the payload functions inside its offline target.
if [[ -z "${BASH_SOURCE[0]:-}" || "${BASH_SOURCE[0]}" == "$0" ]]; then
  trap cleanup EXIT
  main "$@"
fi
