#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
cd "$(dirname "$0")"

ARCH="amd64"
USE_PACKAGE=0
EXTRA_ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --use-package) USE_PACKAGE=1; shift ;;
    --arch) ARCH="${2:-}"; shift 2 ;;
    --arch=*) ARCH="${1#*=}"; shift ;;
    *) EXTRA_ARGS+=("$1"); shift ;;
  esac
done

case "$ARCH" in
  amd64)
    base="debian-13.8.0-amd64-netinst.iso"
    expected_sha="3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e"
    ;;
  arm64)
    base="debian-13.8.0-arm64-netinst.iso"
    expected_sha="f4e05f67b5c74e3ff7b24c2a8f889960f9eb31fe0c1ac8513d27d5656958b6b3"
    ;;
  *)
    echo "Arsitektur tidak didukung: $ARCH (harus amd64 atau arm64)" >&2
    exit 1
    ;;
esac

if (( ! USE_PACKAGE )); then
  bash ../scripts/build-all.sh --arch "$ARCH"
fi

if [[ ! -f "$base" ]]; then
  tmp="$(mktemp ./debian-netinst.XXXXXXXX)"
  trap 'rm -f "$tmp"' EXIT
  for source in current archive/13.8.0; do
    if curl -fSL --retry 2 -o "$tmp" "https://cdimage.debian.org/debian-cd/$source/$ARCH/iso-cd/$base" &&
      echo "${expected_sha}  $tmp" | sha256sum -c -; then
      mv "$tmp" "$base"
      break
    fi
  done
  [[ -f "$base" ]] || { echo "Debian 13.8.0 ${ARCH} belum tersedia atau checksum salah." >&2; exit 1; }
fi

python3 make-installer.py --arch "$ARCH" "${EXTRA_ARGS[@]}"
