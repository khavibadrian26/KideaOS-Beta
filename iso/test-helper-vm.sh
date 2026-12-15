#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Jalankan VM QEMU terisolasi dengan disk virtual untuk menguji instalasi ISO KIDEA OS
# dan menguji aksi reboot/shutdown nyata dari UI tanpa menyentuh komputer pengembangan.
set -euo pipefail

ISO_PATH="${1:-$(cd "$(dirname "$0")" && pwd)/KIDEA-OS-0.3.0-amd64.iso}"
WORK_DIR="${KIDEA_VM_DIR:-/tmp/kidea-helper-vm}"
DISK_PATH="${WORK_DIR}/kidea-vm.qcow2"
QEMU_BIN="${QEMU:-qemu-system-x86_64}"

mkdir -p "$WORK_DIR"

if [[ ! -f "$DISK_PATH" ]]; then
  echo "==> Membuat disk virtual terisolasi 12G di $DISK_PATH..."
  qemu-img create -f qcow2 "$DISK_PATH" 12G
  echo "==> Booting dari ISO installer ($ISO_PATH)..."
  echo "    Setelah instalasi selesai dan reboot ke disk, hentikan VM atau langsung lanjutkan."
  exec "$QEMU_BIN" \
    -m 2048 \
    -smp 2 \
    -drive "file=${DISK_PATH},format=qcow2,if=virtio" \
    -cdrom "$ISO_PATH" \
    -boot once=d \
    -nic "user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:18088-:8088,hostfwd=tcp:127.0.0.1:18022-:22"
else
  echo "==> Booting VM KIDEA OS dari disk terpasang ($DISK_PATH)..."
  echo "    Web UI: https://127.0.0.1:18088 | SSH (jika aktif): ssh -p 18022 <user>@127.0.0.1"
  exec "$QEMU_BIN" \
    -m 2048 \
    -smp 2 \
    -drive "file=${DISK_PATH},format=qcow2,if=virtio" \
    -nic "user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:18088-:8088,hostfwd=tcp:127.0.0.1:18022-:22"
fi
