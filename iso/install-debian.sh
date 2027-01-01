#!/bin/sh
# Local installer for a freshly installed Debian amd64 or arm64 host, without repartitioning.
set -eu
cd "$(dirname "$0")"
test "$(id -u)" = 0 || { echo "Run with sudo" >&2; exit 1; }
test -f /etc/debian_version
case "$(dpkg --print-architecture)" in
  amd64|arm64) ;;
  *) echo "Arsitektur tidak didukung (butuh amd64 atau arm64)." >&2; exit 1 ;;
esac
test -d /run/systemd/system
test -s web/index.html
test -s kidead
test -s kidea-helper
if [ -e /var/lib/kidea ] || [ -e /usr/local/bin/kidead ] || [ -e /usr/local/bin/kidea-helper ] || [ -e /etc/systemd/system/kidead.service ] || [ -e /etc/systemd/system/kidea-helper.service ] || getent passwd kidea-svc >/dev/null; then
  echo "Existing KIDEA installation or service user detected. Aborting." >&2
  exit 1
fi
useradd --system --user-group --home-dir /var/lib/kidea --shell /usr/sbin/nologin kidea-svc
install -d -o kidea-svc -g kidea-svc -m 0700 /var/lib/kidea /var/lib/kidea/nas-storage /var/lib/kidea/apps /var/lib/kidea/system-updates
install -d -o root -g root -m 0755 /mnt/kidea-usb /mnt/kidea-pool /etc/exports.d
install -D -m 0755 kidead /usr/local/bin/kidead
install -D -m 0755 kidea-helper /usr/local/bin/kidea-helper
install -d /opt/kidea/web
cp -R web/. /opt/kidea/web/
chmod -R a+rX /opt/kidea/web
VER="$(cat VERSION 2>/dev/null | tr -d '[:space:]' || echo unknown)"
printf 'KIDEA OS %s\nVERSION=%s\n' "$VER" "$VER" > /etc/kidea-release
chmod 0644 /etc/kidea-release
install -m 0644 kidea-helper.service /etc/systemd/system/
install -m 0644 kidead.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable kidea-helper.service
systemctl start kidea-helper.service || echo "Peringatan: kidea-helper gagal dijalankan; kidead tetap dilanjutkan." >&2
systemctl enable --now kidead.service
echo "Use Ctrl+C to close the QR screen. KIDEA will keep running."
exec runuser -u kidea-svc -- /usr/local/bin/kidead --console --data-dir /var/lib/kidea
