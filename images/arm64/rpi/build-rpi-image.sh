#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Build a ready-to-boot KideaOS ARM64 image for Raspberry Pi 4 & 5 from a pinned Debian 13 base.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
# shellcheck source=images/arm64/rpi/base-image.env
source "$SCRIPT_DIR/base-image.env"

ARCHIVE="$ROOT/dist-linux/kidea-os-linux-arm64.tar.gz"
OUTPUT=""
BASE_IMAGE=""
WORK_DIR=""
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: build-rpi-image.sh [options]

Options:
  --archive <path>     Path to kidea-os-linux-arm64.tar.gz (default: dist-linux/kidea-os-linux-arm64.tar.gz)
  --output <path>      Output .img.xz path (default: images/arm64/rpi/KIDEA-OS-<ver>-<sha>-rpi-arm64.img.xz)
  --base-image <path>  Optional cached upstream Raspberry Pi OS Lite arm64 .img.xz
  --work-dir <path>    Optional working directory
  --dry-run            Validate inputs, arm64 archive, and print build plan without root/loop mounts
  --help               Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --archive) ARCHIVE="${2:-}"; shift 2 ;;
    --output) OUTPUT="${2:-}"; shift 2 ;;
    --base-image) BASE_IMAGE="${2:-}"; shift 2 ;;
    --work-dir) WORK_DIR="${2:-}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --help|-h) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

PYTHON_BIN="$(command -v python3 || command -v python || true)"
[[ -n "$PYTHON_BIN" ]] || { echo "python3 or python is required" >&2; exit 1; }
[[ -f "$ARCHIVE" ]] || { echo "ARM64 archive not found: $ARCHIVE" >&2; exit 1; }
[[ -f "${ARCHIVE}.sha256" ]] || { echo "Checksum sidecar missing: ${ARCHIVE}.sha256" >&2; exit 1; }

for req in kidea-expand-rootfs.sh kidea-expand-rootfs.service kidea-firstboot.service kidea-firstboot.example.json; do
  [[ -f "$SCRIPT_DIR/$req" ]] || { echo "Missing required RPi asset: $SCRIPT_DIR/$req" >&2; exit 1; }
done

META_OUT="$("$PYTHON_BIN" - "$ROOT" "$ARCHIVE" <<'PY'
import json, pathlib, runpy, sys, tarfile

root = pathlib.Path(sys.argv[1])
archive = pathlib.Path(sys.argv[2])
verify_archive = runpy.run_path(str(root / "scripts" / "package-release.py"))["verify_archive"]
count, checksum = verify_archive(archive, "arm64")
sidecar = pathlib.Path(str(archive) + ".sha256").read_text(encoding="utf-8").split()[0]
if sidecar != checksum:
    raise SystemExit(f"Archive checksum mismatch: sidecar={sidecar} != actual={checksum}")
with tarfile.open(archive, "r:gz") as tar:
    manifest = json.loads(tar.extractfile("kidea-os/manifest.json").read().decode("utf-8"))
if manifest.get("target") != "linux/arm64":
    raise SystemExit(f"Expected linux/arm64 manifest target, got {manifest.get('target')}")
print(f"{manifest['version']}|{manifest['commit']}|{manifest['builtAt']}|{checksum}|{count}")
PY
)"

IFS='|' read -r VERSION COMMIT BUILT_AT ARCHIVE_SHA FILE_COUNT <<< "$META_OUT"
if [[ -z "$OUTPUT" ]]; then
  OUTPUT="$SCRIPT_DIR/KIDEA-OS-${VERSION}-${ARCHIVE_SHA:0:12}-rpi-arm64.img.xz"
fi

echo "==> Verified arm64 bundle: version=${VERSION} commit=${COMMIT} files=${FILE_COUNT} sha256=${ARCHIVE_SHA:0:12}..."
echo "==> Base image: ${RPI_BASE_FILENAME} (sha256=${RPI_BASE_SHA256:0:12}...)"
echo "==> Output image: ${OUTPUT}"

if (( DRY_RUN )); then
  echo "DRY_RUN_OK: ready to build Raspberry Pi 4/5 arm64 image -> ${OUTPUT}"
  exit 0
fi

[[ "$(id -u)" -eq 0 ]] || { echo "Real image build requires root privileges (use sudo)." >&2; exit 1; }
for tool in xz losetup parted resize2fs e2fsck mount umount truncate sha256sum tar; do
  command -v "$tool" >/dev/null 2>&1 || { echo "Missing required Linux tool: $tool" >&2; exit 1; }
done

TMP_DIR=""
if [[ -n "$WORK_DIR" ]]; then
  mkdir -p "$WORK_DIR"
  TMP_DIR="$WORK_DIR"
else
  TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/kidea-rpi-build.XXXXXX")"
fi

LOOP_DEV=""
MNT_ROOT="$TMP_DIR/mnt-root"
MNT_BOOT="$TMP_DIR/mnt-boot"

cleanup() {
  set +e
  if mountpoint -q "$MNT_BOOT" 2>/dev/null; then umount "$MNT_BOOT"; fi
  if mountpoint -q "$MNT_ROOT" 2>/dev/null; then umount "$MNT_ROOT"; fi
  if [[ -n "$LOOP_DEV" ]]; then losetup -d "$LOOP_DEV"; fi
  if [[ -z "$WORK_DIR" && -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then rm -rf "$TMP_DIR"; fi
}
trap cleanup EXIT

if [[ -z "$BASE_IMAGE" ]]; then
  BASE_IMAGE="$SCRIPT_DIR/$RPI_BASE_FILENAME"
  if [[ ! -f "$BASE_IMAGE" ]]; then
    echo "==> Downloading pinned Raspberry Pi OS Lite arm64 base image..."
    curl -fSL --retry 3 --retry-delay 2 -o "${BASE_IMAGE}.part" "$RPI_BASE_URL"
    mv "${BASE_IMAGE}.part" "$BASE_IMAGE"
  fi
fi

echo "${RPI_BASE_SHA256}  ${BASE_IMAGE}" | sha256sum -c -

RAW_IMG="$TMP_DIR/kidea-rpi.img"
echo "==> Decompressing base image and adding ${RPI_EXTRA_MB} MiB headroom..."
xz -dc "$BASE_IMAGE" > "$RAW_IMG"
truncate -s "+${RPI_EXTRA_MB}M" "$RAW_IMG"
parted -s -f "$RAW_IMG" resizepart 2 100%

LOOP_DEV="$(losetup -fP --show "$RAW_IMG")"
partprobe "$LOOP_DEV" >/dev/null 2>&1 || true
udevadm settle --timeout=10 >/dev/null 2>&1 || sleep 2
BOOT_PART="${LOOP_DEV}p1"
ROOT_PART="${LOOP_DEV}p2"

e2fsck -f -p "$ROOT_PART" || rc=$?
if [[ "${rc:-0}" -gt 1 ]]; then
  echo "e2fsck returned fatal status ${rc}" >&2
  exit "$rc"
fi
resize2fs "$ROOT_PART"

if command -v fatlabel >/dev/null 2>&1; then
  fatlabel "$BOOT_PART" KIDEA-BOOT || true
fi

mkdir -p "$MNT_ROOT" "$MNT_BOOT"
mount "$ROOT_PART" "$MNT_ROOT"
mount "$BOOT_PART" "$MNT_BOOT"

echo "==> Installing KideaOS arm64 payload into Raspberry Pi rootfs..."
EXTRACT_DIR="$TMP_DIR/payload"
mkdir -p "$EXTRACT_DIR"
tar -xzf "$ARCHIVE" -C "$EXTRACT_DIR"
BUNDLE="$EXTRACT_DIR/kidea-os"

install -d -m 0755 "$MNT_ROOT/usr/local/bin" "$MNT_ROOT/usr/local/sbin" "$MNT_ROOT/opt/kidea/web" "$MNT_ROOT/etc/systemd/system"
install -m 0755 "$BUNDLE/kidead" "$MNT_ROOT/usr/local/bin/kidead"
install -m 0755 "$BUNDLE/kidea-helper" "$MNT_ROOT/usr/local/bin/kidea-helper"
cp -a "$BUNDLE/web/." "$MNT_ROOT/opt/kidea/web/"

for unit in kidead.service kidea-helper.service kidea-console.service; do
  install -m 0644 "$BUNDLE/systemd/$unit" "$MNT_ROOT/etc/systemd/system/$unit"
done
install -m 0644 "$SCRIPT_DIR/kidea-expand-rootfs.service" "$MNT_ROOT/etc/systemd/system/kidea-expand-rootfs.service"
install -m 0644 "$SCRIPT_DIR/kidea-firstboot.service" "$MNT_ROOT/etc/systemd/system/kidea-firstboot.service"
install -m 0755 "$SCRIPT_DIR/kidea-expand-rootfs.sh" "$MNT_ROOT/usr/local/sbin/kidea-expand-rootfs.sh"

# Create kidea-svc system user natively inside target rootfs without requiring QEMU chroot.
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

# Place example firstboot file on KIDEA-BOOT FAT partition (never pre-populate active credentials).
install -m 0644 "$SCRIPT_DIR/kidea-firstboot.example.json" "$MNT_BOOT/kidea-firstboot.example.json"

cat > "$MNT_ROOT/etc/kidea-release" <<EOF
KIDEA OS ${VERSION}
VERSION=${VERSION}
BUILD_COMMIT=${COMMIT}
COMMIT=${COMMIT}
BUILD_TIME=${BUILT_AT}
BUILT_AT=${BUILT_AT}
Commit ${COMMIT}
BuildTime ${BUILT_AT}
Target linux/arm64
Profil Image Raspberry Pi 4/5
EOF
chmod 0644 "$MNT_ROOT/etc/kidea-release"

sync
umount "$MNT_BOOT"
umount "$MNT_ROOT"
losetup -d "$LOOP_DEV"
LOOP_DEV=""

EXTRACT_SIZE="$(stat -c %s "$RAW_IMG")"
EXTRACT_SHA256="$(sha256sum "$RAW_IMG" | awk '{print $1}')"

mkdir -p "$(dirname "$OUTPUT")"
echo "==> Compressing raw image (${EXTRACT_SIZE} bytes) to ${OUTPUT}..."
xz -T0 -6 -c "$RAW_IMG" > "${OUTPUT}.tmp"
mv "${OUTPUT}.tmp" "$OUTPUT"

DOWNLOAD_SIZE="$(stat -c %s "$OUTPUT")"
DOWNLOAD_SHA256="$(sha256sum "$OUTPUT" | awk '{print $1}')"
printf '%s  %s\n' "$DOWNLOAD_SHA256" "$(basename "$OUTPUT")" > "${OUTPUT}.sha256"

"$PYTHON_BIN" - "${OUTPUT}.meta.json" "$VERSION" "$COMMIT" "$BUILT_AT" "$(basename "$OUTPUT")" "$EXTRACT_SIZE" "$EXTRACT_SHA256" "$DOWNLOAD_SIZE" "$DOWNLOAD_SHA256" <<'PY'
import json, pathlib, sys
out, ver, commit, built, fname, ex_sz, ex_sha, dl_sz, dl_sha = sys.argv[1:]
meta = {
    "product": "KIDEA OS",
    "board": "rpi4-rpi5",
    "arch": "arm64",
    "version": ver,
    "commit": commit,
    "builtAt": built,
    "filename": fname,
    "extractSize": int(ex_sz),
    "extractSha256": ex_sha,
    "downloadSize": int(dl_sz),
    "downloadSha256": dl_sha,
    "devices": ["pi4-64bit", "pi5-64bit"],
    "initFormat": "none",
}
pathlib.Path(out).write_text(json.dumps(meta, indent=2) + "\n", encoding="utf-8", newline="\n")
PY

echo "==> Done: ${OUTPUT} (download=${DOWNLOAD_SIZE} B sha256=${DOWNLOAD_SHA256:0:12}..., extract=${EXTRACT_SIZE} B sha256=${EXTRACT_SHA256:0:12}...)"
