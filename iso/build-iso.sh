#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
cd "$(dirname "$0")"
if [[ "${1:-}" == --use-package ]]; then
  shift
else
  bash ../scripts/build-all.sh --arch amd64
fi
base=debian-13.8.0-amd64-netinst.iso
if [[ ! -f "$base" ]]; then
  tmp="$(mktemp ./debian-netinst.XXXXXXXX)"
  trap 'rm -f "$tmp"' EXIT
  for source in current archive/13.8.0; do
    if curl -fSL --retry 2 -o "$tmp" "https://cdimage.debian.org/debian-cd/$source/amd64/iso-cd/$base" &&
      echo "3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e  $tmp" | sha256sum -c -; then
      mv "$tmp" "$base"
      break
    fi
  done
  [[ -f "$base" ]] || { echo "Debian 13.8.0 amd64 belum tersedia atau checksum salah." >&2; exit 1; }
fi
python3 make-installer.py "$@"
