#!/bin/sh
# Runs inside debian-installer after the user has selected and confirmed a target.
set -eu
cd /cdrom/kidea
test -f /target/etc/debian_version
test -s web/index.html
test -s kidead
test -s kidea-helper
mkdir -p /target/usr/local/bin /target/opt/kidea/web /target/etc/systemd/system/multi-user.target.wants
cp kidead /target/usr/local/bin/kidead
chmod 0755 /target/usr/local/bin/kidead
cp kidea-helper /target/usr/local/bin/kidea-helper
chmod 0755 /target/usr/local/bin/kidea-helper
cp -R web/. /target/opt/kidea/web/
in-target chmod -R a+rX /opt/kidea/web
in-target /usr/sbin/useradd --system --user-group --home-dir /var/lib/kidea --shell /usr/sbin/nologin kidea-svc
in-target install -d -m 0700 -o kidea-svc -g kidea-svc /var/lib/kidea /var/lib/kidea/nas-storage
if [ ! -e /target/nas ] && [ ! -L /target/nas ]; then
  ln -s /var/lib/kidea/nas-storage /target/nas
fi
for unit in kidea-helper.service kidead.service kidea-console.service; do
  cp "$unit" "/target/etc/systemd/system/$unit"
  chmod 0644 "/target/etc/systemd/system/$unit"
  ln -sf "../$unit" "/target/etc/systemd/system/multi-user.target.wants/$unit"
done
ln -sf /dev/null /target/etc/systemd/system/getty@tty1.service
# Keep a login console available even when the machine has no graphical desktop.
mkdir -p /target/etc/systemd/system/getty.target.wants
ln -sf /usr/lib/systemd/system/getty@.service /target/etc/systemd/system/getty.target.wants/getty@tty2.service
echo 'KIDEA OS 0.3.0' > /target/etc/kidea-release
