#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Debian Installer runs this only after the user has confirmed partitioning.
set -eu
cd /cdrom/kidea
test -f /target/etc/debian_version
mode=nas
for option in $(cat /proc/cmdline); do
  case "$option" in
    kidea.mode=apps) mode=apps ;;
    kidea.mode=basic) mode=basic ;;
  esac
done

archive=""
for candidate in kidea-os-linux-amd64.tar.gz kidea-os-linux-arm64.tar.gz; do
  if [ -f "$candidate" ] && [ -f "${candidate}.sha256" ]; then
    archive="$candidate"
    break
  fi
done
test -n "$archive"

# Do not rely on installer utilities handling archive permissions or bash.
dir=$(mktemp -d /target/var/tmp/kidea-iso.XXXXXX)
trap 'rm -rf "$dir"' EXIT
cp "$archive" "${archive}.sha256" install-target.sh "$dir/"
in-target /bin/bash "${dir#/target}/install-target.sh" "$mode"
