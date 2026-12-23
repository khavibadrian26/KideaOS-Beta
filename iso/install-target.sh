#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Runs inside a new Debian target, without access to a running systemd.
set -euo pipefail
cd "$(dirname "$0")"
sha256sum -c kidea-os-linux-amd64.tar.gz.sha256
tar -xzf kidea-os-linux-amd64.tar.gz
source ./kidea-os/install-kidea.sh
ARCH="$(dpkg --print-architecture)"
[[ "$ARCH" == amd64 && ! -e /usr/local/bin/kidead ]] || die "Target harus Debian amd64 baru."
if getent passwd kidea-svc >/dev/null; then
  die "Nama kidea-svc dicadangkan untuk layanan. Pilih nama akun Linux lain."
fi
locate_bundle_layout "$PWD/kidea-os" "$ARCH"
case "$1" in
  basic) INSTALL_DOCKER=0; INSTALL_SAMBA=0 ;;
  nas) STRICT_SECURITY=1 ;;
  apps) STRICT_SECURITY=0 ;;
  *) die "Mode instalasi tidak dikenali." ;;
esac
if (( INSTALL_DOCKER )); then
  docker compose version >/dev/null && test -x /usr/sbin/smbd && test -x /usr/bin/smbpasswd && getent group docker >/dev/null ||
    die "Docker Compose atau Samba belum siap. Periksa koneksi dan mirror Debian, atau pilih mode Dasar."
  systemctl enable docker.service smbd.service
fi
install_payload
install -m 0644 "$SYSTEMD_DIR/kidea-console.service" /etc/systemd/system/
systemctl enable kidea-helper.service kidead.service kidea-console.service
systemctl mask getty@tty1.service
systemctl enable getty@tty2.service
printf 'Profil ISO %s\n' "$1" >> /etc/kidea-release
