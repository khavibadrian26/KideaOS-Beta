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

# Do not rely on installer utilities handling archive permissions or bash.
dir=$(mktemp -d /target/var/tmp/kidea-iso.XXXXXX)
trap 'rm -rf "$dir"' EXIT
cp kidea-os-linux-amd64.tar.gz kidea-os-linux-amd64.tar.gz.sha256 install-target.sh "$dir/"
in-target /bin/bash "${dir#/target}/install-target.sh" "$mode"
