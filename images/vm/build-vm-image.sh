#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Build KideaOS VM appliance images for Hyper-V (VHDX amd64/arm64) and Apple Virtualization.framework (raw arm64).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=images/vm/base-images.env
source "$SCRIPT_DIR/base-images.env"

TARGET=""
ARCHIVE=""
OUTPUT=""
BASE_IMAGE=""
WORK_DIR=""
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: build-vm-image.sh --target <hyperv-amd64|hyperv-arm64|vz-arm64> [options]

Options:
  --target <name>      Required VM target: hyperv-amd64, hyperv-arm64, or vz-arm64
  --archive <path>     Path to kidea-os-linux-<arch>.tar.gz (auto-selected by target if omitted)
  --output <path>      Output compressed image path (.vhdx.xz or .img.xz)
  --base-image <path>  Optional cached upstream Debian 13 generic .raw image
  --work-dir <path>    Optional working directory
  --dry-run            Validate target, archive ELF/checksum, and print build plan without root/loop mounts
  --help               Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --target) TARGET="${2:-}"; shift 2 ;;
    --archive) ARCHIVE="${2:-}"; shift 2 ;;
    --output) OUTPUT="${2:-}"; shift 2 ;;
    --base-image) BASE_IMAGE="${2:-}"; shift 2 ;;
    --work-dir) WORK_DIR="${2:-}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --help|-h) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

case "$TARGET" in
  hyperv-amd64)
    ARCH="amd64"
    HYPERVISOR="hyperv"
    FORMAT="vhdx"
    OUT_EXT="vhdx.xz"
    BASE_URL="$VM_BASE_AMD64_URL"
    BASE_FILENAME="$VM_BASE_AMD64_FILENAME"
    BASE_SHA512="$VM_BASE_AMD64_SHA512"
    ;;
  hyperv-arm64)
    ARCH="arm64"
    HYPERVISOR="hyperv"
    FORMAT="vhdx"
    OUT_EXT="vhdx.xz"
    BASE_URL="$VM_BASE_ARM64_URL"
    BASE_FILENAME="$VM_BASE_ARM64_FILENAME"
    BASE_SHA512="$VM_BASE_ARM64_SHA512"
    ;;
  vz-arm64)
    ARCH="arm64"
    HYPERVISOR="apple-vz"
    FORMAT="raw"
    OUT_EXT="img.xz"
    BASE_URL="$VM_BASE_ARM64_URL"
    BASE_FILENAME="$VM_BASE_ARM64_FILENAME"
    BASE_SHA512="$VM_BASE_ARM64_SHA512"
    ;;
  *)
    echo "Unsupported or missing --target: '${TARGET}' (expected: hyperv-amd64, hyperv-arm64, vz-arm64)" >&2
    usage >&2
    exit 1
    ;;
esac

if [[ -z "$ARCHIVE" ]]; then
  ARCHIVE="$ROOT/dist-linux/kidea-os-linux-${ARCH}.tar.gz"
fi

PYTHON_BIN="$(command -v python3 || command -v python || true)"
[[ -n "$PYTHON_BIN" ]] || { echo "python3 or python is required" >&2; exit 1; }
[[ -f "$ARCHIVE" ]] || { echo "Release archive not found: $ARCHIVE" >&2; exit 1; }
[[ -f "${ARCHIVE}.sha256" ]] || { echo "Checksum sidecar missing: ${ARCHIVE}.sha256" >&2; exit 1; }
[[ -f "$SCRIPT_DIR/kidea-vm-mode.conf" ]] || { echo "Missing kidea-vm-mode.conf" >&2; exit 1; }

RPI_SHARED="$ROOT/images/arm64/rpi"
for shared in kidea-expand-rootfs.sh kidea-expand-rootfs.service kidea-firstboot.service; do
  [[ -f "$RPI_SHARED/$shared" ]] || { echo "Missing shared boot asset: $RPI_SHARED/$shared" >&2; exit 1; }
done

META_OUT="$("$PYTHON_BIN" - "$ROOT" "$ARCHIVE" "$ARCH" <<'PY'
import json, pathlib, runpy, sys, tarfile

root = pathlib.Path(sys.argv[1])
archive = pathlib.Path(sys.argv[2])
arch = sys.argv[3]
verify_archive = runpy.run_path(str(root / "scripts" / "package-release.py"))["verify_archive"]
count, checksum = verify_archive(archive, arch)
sidecar = pathlib.Path(str(archive) + ".sha256").read_text(encoding="utf-8").split()[0]
if sidecar != checksum:
    raise SystemExit(f"Archive checksum mismatch: sidecar={sidecar} != actual={checksum}")
with tarfile.open(archive, "r:gz") as tar:
    manifest = json.loads(tar.extractfile("kidea-os/manifest.json").read().decode("utf-8"))
expected_target = f"linux/{arch}"
if manifest.get("target") != expected_target:
    raise SystemExit(f"Expected {expected_target} manifest target, got {manifest.get('target')}")
print(f"{manifest['version']}|{manifest['commit']}|{manifest['builtAt']}|{checksum}|{count}")
PY
)"

IFS='|' read -r VERSION COMMIT BUILT_AT ARCHIVE_SHA FILE_COUNT <<< "$META_OUT"
if [[ -z "$OUTPUT" ]]; then
  OUTPUT="$SCRIPT_DIR/KIDEA-OS-${VERSION}-${ARCHIVE_SHA:0:12}-vm-${TARGET}.${OUT_EXT}"
fi

echo "==> Verified linux/${ARCH} bundle: version=${VERSION} commit=${COMMIT} files=${FILE_COUNT} sha256=${ARCHIVE_SHA:0:12}..."
echo "==> VM target=${TARGET} hypervisor=${HYPERVISOR} format=${FORMAT} disk=${VM_DISK_SIZE_GB}G"
echo "==> Base image: ${BASE_FILENAME} (sha512=${BASE_SHA512:0:12}...)"
echo "==> Output image: ${OUTPUT}"

if (( DRY_RUN )); then
  echo "VM_DRY_RUN_OK: target=${TARGET} arch=${ARCH} format=${FORMAT} -> ${OUTPUT}"
  exit 0
fi

[[ "$(id -u)" -eq 0 ]] || { echo "Real VM image build requires root privileges (use sudo)." >&2; exit 1; }
for tool in losetup lsblk parted resize2fs e2fsck mount umount truncate sha256sum sha512sum tar xz; do
  command -v "$tool" >/dev/null 2>&1 || { echo "Missing required Linux tool: $tool" >&2; exit 1; }
done
if [[ "$FORMAT" == "vhdx" ]]; then
  command -v qemu-img >/dev/null 2>&1 || { echo "qemu-img (qemu-utils) is required to build Hyper-V VHDX images" >&2; exit 1; }
fi

TMP_DIR=""
if [[ -n "$WORK_DIR" ]]; then
  mkdir -p "$WORK_DIR"
  TMP_DIR="$WORK_DIR"
else
  TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/kidea-vm-build.XXXXXX")"
fi

LOOP_DEV=""
MNT_ROOT="$TMP_DIR/mnt-root"

cleanup() {
  set +e
  if mountpoint -q "$MNT_ROOT" 2>/dev/null; then umount "$MNT_ROOT"; fi
  if [[ -n "$LOOP_DEV" ]]; then losetup -d "$LOOP_DEV"; fi
  if [[ -z "$WORK_DIR" && -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then rm -rf "$TMP_DIR"; fi
}
trap cleanup EXIT

if [[ -z "$BASE_IMAGE" ]]; then
  BASE_IMAGE="$SCRIPT_DIR/$BASE_FILENAME"
  if [[ ! -f "$BASE_IMAGE" ]]; then
    echo "==> Downloading pinned Debian 13 generic ${ARCH} raw image..."
    curl -fSL --retry 3 --retry-delay 2 -o "${BASE_IMAGE}.part" "$BASE_URL"
    mv "${BASE_IMAGE}.part" "$BASE_IMAGE"
  fi
fi

echo "${BASE_SHA512}  ${BASE_IMAGE}" | sha512sum -c -

RAW_IMG="$TMP_DIR/kidea-vm-${TARGET}.raw"
cp --sparse=auto "$BASE_IMAGE" "$RAW_IMG"
truncate -s "${VM_DISK_SIZE_GB}G" "$RAW_IMG"

if command -v sgdisk >/dev/null 2>&1; then
  sgdisk -e "$RAW_IMG" >/dev/null 2>&1 || true
fi

LOOP_DEV="$(losetup -fP --show "$RAW_IMG")"
partprobe "$LOOP_DEV" >/dev/null 2>&1 || true
udevadm settle --timeout=10 >/dev/null 2>&1 || sleep 2

ROOT_PART=""
for p in "${LOOP_DEV}"p*; do
  [[ -b "$p" ]] || continue
  fstype="$(blkid -o value -s TYPE "$p" 2>/dev/null || true)"
  if [[ "$fstype" == "ext4" ]]; then
    ROOT_PART="$p"
    break
  fi
done
if [[ -z "$ROOT_PART" || ! -b "$ROOT_PART" ]]; then
  echo "Failed to locate ext4 rootfs partition inside $RAW_IMG" >&2
  blkid "${LOOP_DEV}"p* >&2 || true
  parted -s "$LOOP_DEV" print >&2 || true
  exit 1
fi
ROOT_PART_NUM="${ROOT_PART##*p}"
if [[ -n "$ROOT_PART_NUM" ]]; then
  parted -s -f "$LOOP_DEV" resizepart "$ROOT_PART_NUM" 100% || true
  partprobe "$LOOP_DEV" >/dev/null 2>&1 || true
  udevadm settle --timeout=10 >/dev/null 2>&1 || sleep 1
fi

e2fsck -f -p "$ROOT_PART" || rc=$?
if [[ "${rc:-0}" -gt 1 ]]; then
  echo "e2fsck returned fatal status ${rc}" >&2
  exit "$rc"
fi
resize2fs "$ROOT_PART"

mkdir -p "$MNT_ROOT"
mount "$ROOT_PART" "$MNT_ROOT"

echo "==> Installing KideaOS linux/${ARCH} payload into VM rootfs (${TARGET})..."
EXTRACT_DIR="$TMP_DIR/payload"
mkdir -p "$EXTRACT_DIR"
tar -xzf "$ARCHIVE" -C "$EXTRACT_DIR"
BUNDLE="$EXTRACT_DIR/kidea-os"

install -d -m 0755 \
  "$MNT_ROOT/usr/local/bin" \
  "$MNT_ROOT/usr/local/sbin" \
  "$MNT_ROOT/opt/kidea/web" \
  "$MNT_ROOT/etc/systemd/system" \
  "$MNT_ROOT/etc/systemd/system/kidead.service.d"

install -m 0755 "$BUNDLE/kidead" "$MNT_ROOT/usr/local/bin/kidead"
install -m 0755 "$BUNDLE/kidea-helper" "$MNT_ROOT/usr/local/bin/kidea-helper"
cp -a "$BUNDLE/web/." "$MNT_ROOT/opt/kidea/web/"

for unit in kidead.service kidea-helper.service kidea-console.service; do
  install -m 0644 "$BUNDLE/systemd/$unit" "$MNT_ROOT/etc/systemd/system/$unit"
done
install -m 0644 "$SCRIPT_DIR/kidea-vm-mode.conf" "$MNT_ROOT/etc/systemd/system/kidead.service.d/10-vm-mode.conf"
install -m 0644 "$RPI_SHARED/kidea-expand-rootfs.service" "$MNT_ROOT/etc/systemd/system/kidea-expand-rootfs.service"
install -m 0644 "$RPI_SHARED/kidea-firstboot.service" "$MNT_ROOT/etc/systemd/system/kidea-firstboot.service"
install -m 0755 "$RPI_SHARED/kidea-expand-rootfs.sh" "$MNT_ROOT/usr/local/sbin/kidea-expand-rootfs.sh"

if ! grep -q '^kidea-svc:' "$MNT_ROOT/etc/group"; then
  groupadd --root "$MNT_ROOT" --system kidea-svc
fi
if ! grep -q '^kidea-svc:' "$MNT_ROOT/etc/passwd"; then
  useradd --root "$MNT_ROOT" --system --no-create-home --gid kidea-svc --home-dir /var/lib/kidea --shell /usr/sbin/nologin kidea-svc
fi

KIDEA_UID="$(awk -F: '$1=="kidea-svc"{print $3}' "$MNT_ROOT/etc/passwd")"
KIDEA_GID="$(awk -F: '$1=="kidea-svc"{print $4}' "$MNT_ROOT/etc/group")"
install -d -m 0700 -o "$KIDEA_UID" -g "$KIDEA_GID" \
  "$MNT_ROOT/var/lib/kidea" \
  "$MNT_ROOT/var/lib/kidea/nas-storage" \
  "$MNT_ROOT/var/lib/kidea/apps" \
  "$MNT_ROOT/var/lib/kidea/system-updates"
install -d -m 0755 \
  "$MNT_ROOT/mnt/kidea-usb" \
  "$MNT_ROOT/mnt/kidea-pool" \
  "$MNT_ROOT/etc/exports.d"

WANTS="$MNT_ROOT/etc/systemd/system/multi-user.target.wants"
mkdir -p "$WANTS"
for unit in kidea-expand-rootfs.service kidea-firstboot.service kidea-helper.service kidead.service kidea-console.service; do
  ln -sf "/etc/systemd/system/$unit" "$WANTS/$unit"
done
ln -sf /dev/null "$MNT_ROOT/etc/systemd/system/getty@tty1.service"
mkdir -p "$MNT_ROOT/etc/systemd/system/getty.target.wants"
ln -sf /lib/systemd/system/getty@.service "$MNT_ROOT/etc/systemd/system/getty.target.wants/getty@tty2.service"

cat > "$MNT_ROOT/etc/kidea-release" <<EOF
KIDEA OS ${VERSION}
VERSION=${VERSION}
BUILD_COMMIT=${COMMIT}
COMMIT=${COMMIT}
BUILD_TIME=${BUILT_AT}
BUILT_AT=${BUILT_AT}
Commit ${COMMIT}
BuildTime ${BUILT_AT}
Target linux/${ARCH}
Profil VM ${TARGET} (${HYPERVISOR})
EOF
chmod 0644 "$MNT_ROOT/etc/kidea-release"

sync
umount "$MNT_ROOT"
losetup -d "$LOOP_DEV"
LOOP_DEV=""

UNCOMPRESSED_IMG="$RAW_IMG"
if [[ "$FORMAT" == "vhdx" ]]; then
  VHDX_IMG="$TMP_DIR/kidea-vm-${TARGET}.vhdx"
  echo "==> Converting raw disk image to dynamic Hyper-V VHDX..."
  qemu-img convert -f raw -O vhdx -o subformat=dynamic,block_size=1M "$RAW_IMG" "$VHDX_IMG"
  UNCOMPRESSED_IMG="$VHDX_IMG"
fi

EXTRACT_SIZE="$(stat -c %s "$UNCOMPRESSED_IMG")"
EXTRACT_SHA256="$(sha256sum "$UNCOMPRESSED_IMG" | awk '{print $1}')"

mkdir -p "$(dirname "$OUTPUT")"
echo "==> Compressing ${FORMAT} image (${EXTRACT_SIZE} bytes) to ${OUTPUT}..."
xz -T0 -6 -c "$UNCOMPRESSED_IMG" > "${OUTPUT}.tmp"
mv "${OUTPUT}.tmp" "$OUTPUT"

DOWNLOAD_SIZE="$(stat -c %s "$OUTPUT")"
DOWNLOAD_SHA256="$(sha256sum "$OUTPUT" | awk '{print $1}')"
printf '%s  %s\n' "$DOWNLOAD_SHA256" "$(basename "$OUTPUT")" > "${OUTPUT}.sha256"

"$PYTHON_BIN" - "${OUTPUT}.meta.json" "$TARGET" "$HYPERVISOR" "$ARCH" "$FORMAT" "$VERSION" "$COMMIT" "$BUILT_AT" "$(basename "$OUTPUT")" "$EXTRACT_SIZE" "$EXTRACT_SHA256" "$DOWNLOAD_SIZE" "$DOWNLOAD_SHA256" <<'PY'
import json, pathlib, sys
out, target, hv, arch, fmt, ver, commit, built, fname, ex_sz, ex_sha, dl_sz, dl_sha = sys.argv[1:]
meta = {
    "product": "KIDEA OS",
    "target": target,
    "hypervisor": hv,
    "arch": arch,
    "format": fmt,
    "version": ver,
    "commit": commit,
    "builtAt": built,
    "filename": fname,
    "extractSize": int(ex_sz),
    "extractSha256": ex_sha,
    "downloadSize": int(dl_sz),
    "downloadSha256": dl_sha,
}
pathlib.Path(out).write_text(json.dumps(meta, indent=2) + "\n", encoding="utf-8", newline="\n")
PY

echo "==> Done: ${OUTPUT} (download=${DOWNLOAD_SIZE} B sha256=${DOWNLOAD_SHA256:0:12}..., extract=${EXTRACT_SIZE} B sha256=${EXTRACT_SHA256:0:12}...)"
