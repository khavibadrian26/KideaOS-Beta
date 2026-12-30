#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Expand KideaOS rootfs partition to fill the USB SSD or SD card on first boot.
set -euo pipefail

MARKER="/var/lib/kidea/.rootfs-expanded"
if [[ -f "$MARKER" ]]; then
  exit 0
fi

ROOT_DEV="$(findmnt -n -o SOURCE /)"
if [[ -z "$ROOT_DEV" || ! -b "$ROOT_DEV" ]]; then
  echo "kidea-expand-rootfs: root device tidak valid: ${ROOT_DEV:-kosong}" >&2
  exit 1
fi

DISK_NAME="$(lsblk -no PKNAME "$ROOT_DEV" 2>/dev/null | head -n1 | tr -d '[:space:]')"
PART_NUM="$(lsblk -no PARTN "$ROOT_DEV" 2>/dev/null | head -n1 | tr -d '[:space:]')"

if [[ -z "$DISK_NAME" || -z "$PART_NUM" ]]; then
  case "$ROOT_DEV" in
    /dev/nvme*p[0-9]*|/dev/mmcblk*p[0-9]*)
      DISK_NAME="$(basename "${ROOT_DEV%p*}")"
      PART_NUM="${ROOT_DEV##*p}"
      ;;
    /dev/sd*[0-9]|/dev/vd*[0-9])
      PART_NUM="${ROOT_DEV##*[!0-9]}"
      DISK_NAME="$(basename "${ROOT_DEV%"$PART_NUM"}")"
      ;;
  esac
fi

if [[ -z "$DISK_NAME" || -z "$PART_NUM" || ! -b "/dev/$DISK_NAME" ]]; then
  echo "kidea-expand-rootfs: gagal memetakan disk induk untuk $ROOT_DEV" >&2
  exit 1
fi

DISK_DEV="/dev/$DISK_NAME"
echo "kidea-expand-rootfs: memperluas partisi ${ROOT_DEV} (disk=${DISK_DEV}, part=${PART_NUM})..."

if command -v sgdisk >/dev/null 2>&1; then
  if blkid -o value -s PTTYPE "$DISK_DEV" 2>/dev/null | grep -qx "gpt"; then
    sgdisk -e "$DISK_DEV" || true
  fi
fi

if command -v growpart >/dev/null 2>&1; then
  growpart "$DISK_DEV" "$PART_NUM" || rc=$?
  if [[ "${rc:-0}" -ne 0 && "${rc:-0}" -ne 1 ]]; then
    exit "$rc"
  fi
elif command -v parted >/dev/null 2>&1; then
  parted -s -f "$DISK_DEV" ---pretend-input-tty resizepart "$PART_NUM" 100% >/dev/null 2>&1 || \
    parted -s -f "$DISK_DEV" resizepart "$PART_NUM" 100%
else
  echo "kidea-expand-rootfs: growpart atau parted tidak tersedia" >&2
  exit 1
fi

if command -v partprobe >/dev/null 2>&1; then
  partprobe "$DISK_DEV" || true
fi

resize2fs "$ROOT_DEV"

mkdir -p /var/lib/kidea
date -u +%Y-%m-%dT%H:%M:%SZ > "$MARKER"
if id kidea-svc >/dev/null 2>&1; then
  chown kidea-svc:kidea-svc "$MARKER"
fi
echo "kidea-expand-rootfs: selesai memperluas ${ROOT_DEV}."
