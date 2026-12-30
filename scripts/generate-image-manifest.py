#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate KideaOS images.json manifest and Raspberry Pi Imager V4 custom os_list JSON."""
from __future__ import annotations

import argparse
import hashlib
import json
import pathlib
import re
import sys

DEFAULT_ICON_URL = "https://raw.githubusercontent.com/khavibadrian26/KideaOS-Beta/main/web/public/android-chrome-192x192.png"
DEFAULT_IMAGER_VERSION = "1.9.6"
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
VALID_INIT_FORMATS = {"none", "systemd", "cloudinit", "cloudinit-rpi", "rpi-preseed"}


def sha256_file(path: pathlib.Path) -> tuple[int, str]:
    h = hashlib.sha256()
    size = 0
    with path.open("rb") as f:
        while True:
            chunk = f.read(1024 * 1024)
            if not chunk:
                break
            h.update(chunk)
            size += len(chunk)
    return size, h.hexdigest()


def parse_release_date(built_at: str) -> str:
    m = re.match(r"^(\d{4}-\d{2}-\d{2})", built_at.strip())
    if not m:
        raise ValueError(f"Invalid --built-at date prefix: {built_at!r}")
    return m.group(1)


def join_url(base_url: str, filename: str) -> str:
    return base_url.rstrip("/") + "/" + filename.lstrip("/")


def validate_images_manifest(data: dict) -> None:
    if data.get("schemaVersion") != 1 or data.get("product") != "KIDEA OS":
        raise ValueError("images.json missing valid schemaVersion/product")
    for key in ("version", "commit", "builtAt"):
        if not isinstance(data.get(key), str) or not data[key].strip():
            raise ValueError(f"images.json missing required field {key!r}")
    images = data.get("images")
    if not isinstance(images, list) or len(images) == 0:
        raise ValueError("images.json must contain at least one image entry")
    for idx, item in enumerate(images):
        for req in ("id", "name", "board", "arch", "kind", "format", "tier", "url", "sha256", "version", "commit"):
            val = item.get(req)
            if not isinstance(val, str) or not val.strip():
                raise ValueError(f"images[{idx}] missing required string field {req!r}")
        if not item["url"].startswith("https://"):
            raise ValueError(f"images[{idx}].url must use https://: {item['url']!r}")
        if not SHA256_RE.match(item["sha256"]):
            raise ValueError(f"images[{idx}].sha256 is not valid 64-hex: {item['sha256']!r}")
        if not isinstance(item.get("sizeBytes"), int) or item["sizeBytes"] <= 0:
            raise ValueError(f"images[{idx}].sizeBytes must be positive integer")
        if "extractSha256" in item:
            if not SHA256_RE.match(str(item["extractSha256"])):
                raise ValueError(f"images[{idx}].extractSha256 is not valid 64-hex")
            if not isinstance(item.get("extractSizeBytes"), int) or item["extractSizeBytes"] <= 0:
                raise ValueError(f"images[{idx}].extractSizeBytes must be positive integer")


def validate_rpi_imager_repo(data: dict) -> None:
    imager = data.get("imager")
    if not isinstance(imager, dict) or not str(imager.get("url", "")).startswith("https://"):
        raise ValueError("rpi-imager-os-list.json missing valid imager metadata")
    os_list = data.get("os_list")
    if not isinstance(os_list, list) or len(os_list) == 0:
        raise ValueError("rpi-imager-os-list.json must contain at least one os_list entry")
    for idx, entry in enumerate(os_list):
        for req in ("name", "description", "url", "icon", "release_date", "extract_sha256", "image_download_sha256", "init_format"):
            val = entry.get(req)
            if not isinstance(val, str) or not val.strip():
                raise ValueError(f"os_list[{idx}] missing required field {req!r}")
        if not entry["url"].startswith("https://") or not entry["icon"].startswith("https://"):
            raise ValueError(f"os_list[{idx}] url/icon must use https://")
        if not DATE_RE.match(entry["release_date"]):
            raise ValueError(f"os_list[{idx}].release_date must be YYYY-MM-DD")
        if not SHA256_RE.match(entry["extract_sha256"]):
            raise ValueError(f"os_list[{idx}].extract_sha256 must be 64-hex")
        if not SHA256_RE.match(entry["image_download_sha256"]):
            raise ValueError(f"os_list[{idx}].image_download_sha256 must be 64-hex")
        if not isinstance(entry.get("extract_size"), int) or entry["extract_size"] <= 0:
            raise ValueError(f"os_list[{idx}].extract_size must be positive integer")
        if not isinstance(entry.get("image_download_size"), int) or entry["image_download_size"] <= 0:
            raise ValueError(f"os_list[{idx}].image_download_size must be positive integer")
        if entry["init_format"] not in VALID_INIT_FORMATS:
            raise ValueError(f"os_list[{idx}].init_format invalid: {entry['init_format']!r}")
        devices = entry.get("devices")
        if not isinstance(devices, list) or len(devices) == 0 or not all(isinstance(d, str) and d.strip() for d in devices):
            raise ValueError(f"os_list[{idx}].devices must be a non-empty list of device IDs")


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--version", required=True)
    p.add_argument("--commit", required=True)
    p.add_argument("--built-at", required=True, help="ISO-8601 UTC timestamp, e.g. 2026-12-25T00:00:00Z")
    p.add_argument("--base-url", required=True, help="HTTPS release download base URL")
    p.add_argument("--icon-url", default=DEFAULT_ICON_URL, help="HTTPS icon URL for Raspberry Pi Imager")
    p.add_argument("--iso", type=pathlib.Path, help="Path to x86_64 hybrid installer ISO")
    p.add_argument("--iso-arm64", type=pathlib.Path, help="Path to generic arm64 UEFI installer ISO")
    p.add_argument("--rpi-image", type=pathlib.Path, help="Path to Raspberry Pi 4/5 .img.xz")
    p.add_argument("--rpi-meta", type=pathlib.Path, help="Path to .meta.json produced by build-rpi-image.sh")
    p.add_argument("--rk3588-orangepi5", type=pathlib.Path, help="Path to RK3588 Orange Pi 5 .img.xz")
    p.add_argument("--rk3588-rock5b", type=pathlib.Path, help="Path to RK3588 Radxa Rock 5B .img.xz")
    p.add_argument("--tarball-amd64", type=pathlib.Path, help="Path to kidea-os-linux-amd64.tar.gz")
    p.add_argument("--tarball-arm64", type=pathlib.Path, help="Path to kidea-os-linux-arm64.tar.gz")
    p.add_argument("--vm-hyperv-amd64", type=pathlib.Path, help="Path to Hyper-V amd64 .vhdx.xz VM image")
    p.add_argument("--vm-hyperv-arm64", type=pathlib.Path, help="Path to Hyper-V arm64 .vhdx.xz VM image")
    p.add_argument("--vm-vz-arm64", type=pathlib.Path, help="Path to Apple Virtualization.framework arm64 .img.xz VM image")
    p.add_argument("--output-images", required=True, type=pathlib.Path, help="Output path for images.json")
    p.add_argument("--output-rpi-repo", type=pathlib.Path, help="Output path for rpi-imager-os-list.json")
    p.add_argument("--validate", action="store_true", help="Strictly validate generated JSON outputs")
    return p.parse_args()


def main() -> int:
    args = parse_args()
    release_date = parse_release_date(args.built_at)
    images: list[dict] = []
    rpi_os_list: list[dict] = []

    if args.iso is not None:
        if not args.iso.is_file():
            raise SystemExit(f"ISO not found: {args.iso}")
        size_bytes, digest = sha256_file(args.iso)
        images.append({
            "id": "x86_64-hybrid-iso",
            "name": f"KideaOS {args.version} Installer ISO (x86_64 UEFI + BIOS)",
            "board": "x86_64-generic",
            "arch": "amd64",
            "kind": "iso",
            "format": "iso-hybrid",
            "tier": "tier-1",
            "url": join_url(args.base_url, args.iso.name),
            "sizeBytes": size_bytes,
            "sha256": digest,
            "version": args.version,
            "commit": args.commit,
            "recommendedMedia": "USB Flash Drive (min. 2 GB) via Rufus DD / balenaEtcher / Kidea Imager",
            "notes": "Pemilihan disk dan konfirmasi penghapusan partisi tetap interaktif.",
        })

    if args.iso_arm64 is not None:
        if not args.iso_arm64.is_file():
            raise SystemExit(f"ARM64 ISO not found: {args.iso_arm64}")
        size_bytes, digest = sha256_file(args.iso_arm64)
        images.append({
            "id": "arm64-uefi-iso",
            "name": f"KideaOS {args.version} Installer ISO (ARM64 UEFI Generik)",
            "board": "arm64-uefi-generic",
            "arch": "arm64",
            "kind": "iso",
            "format": "iso-uefi",
            "tier": "tier-1",
            "url": join_url(args.base_url, args.iso_arm64.name),
            "sizeBytes": size_bytes,
            "sha256": digest,
            "version": args.version,
            "commit": args.commit,
            "recommendedMedia": "USB Flash Drive (server/SBC ARM64 UEFI) atau virtual CD/USB pada VM ARM64 UEFI",
            "notes": "Berbasis Debian 13.8.0 arm64 netinst UEFI; pemilihan disk tetap interaktif.",
        })

    if args.rpi_image is not None:
        if not args.rpi_image.is_file():
            raise SystemExit(f"Raspberry Pi image not found: {args.rpi_image}")
        meta_path = args.rpi_meta or pathlib.Path(f"{args.rpi_image}.meta.json")
        if not meta_path.is_file():
            raise SystemExit(f"Raspberry Pi metadata not found: {meta_path}")
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        dl_size, dl_sha = sha256_file(args.rpi_image)
        if meta.get("downloadSha256") and meta["downloadSha256"] != dl_sha:
            raise SystemExit(f"RPi image downloadSha256 mismatch: meta={meta['downloadSha256']} actual={dl_sha}")
        if meta.get("downloadSize") and int(meta["downloadSize"]) != dl_size:
            raise SystemExit(f"RPi image downloadSize mismatch: meta={meta['downloadSize']} actual={dl_size}")
        extract_size = int(meta["extractSize"])
        extract_sha = str(meta["extractSha256"])
        devices = list(meta.get("devices") or ["pi4-64bit", "pi5-64bit"])
        init_format = str(meta.get("initFormat") or "none")
        img_url = join_url(args.base_url, args.rpi_image.name)

        images.append({
            "id": "rpi4-rpi5-arm64",
            "name": f"KideaOS {args.version} Raspberry Pi 4 & 5 (ARM64)",
            "board": "rpi4-rpi5",
            "arch": "arm64",
            "kind": "disk-image",
            "format": "img.xz",
            "tier": "tier-1",
            "url": img_url,
            "sizeBytes": dl_size,
            "sha256": dl_sha,
            "extractSizeBytes": extract_size,
            "extractSha256": extract_sha,
            "version": args.version,
            "commit": args.commit,
            "devices": devices,
            "recommendedMedia": "SSD USB 3.0 (disarankan) atau kartu microSD A2 min. 16 GB",
            "notes": "Rootfs diperluas otomatis saat boot pertama; mendukung kidea-firstboot.json di partisi KIDEA-BOOT.",
        })

        rpi_os_list.append({
            "name": f"KideaOS {args.version} (Raspberry Pi 4 & 5 · 64-bit)",
            "description": (
                "OS NAS & Server pribadi berbahasa Indonesia siap boot. "
                "Disarankan menggunakan SSD USB dibanding kartu microSD; mendukung kidea-firstboot.json di partisi KIDEA-BOOT dan aktivasi QR."
            ),
            "icon": args.icon_url,
            "url": img_url,
            "extract_size": extract_size,
            "extract_sha256": extract_sha,
            "image_download_size": dl_size,
            "image_download_sha256": dl_sha,
            "release_date": release_date,
            "init_format": init_format,
            "devices": devices,
        })

    for arch, tar_path in (("amd64", args.tarball_amd64), ("arm64", args.tarball_arm64)):
        if tar_path is None:
            continue
        if not tar_path.is_file():
            raise SystemExit(f"Linux tarball ({arch}) not found: {tar_path}")
        size_bytes, digest = sha256_file(tar_path)
        images.append({
            "id": f"linux-package-{arch}",
            "name": f"KideaOS {args.version} Paket Linux ({arch})",
            "board": f"linux-{arch}",
            "arch": arch,
            "kind": "linux-package",
            "format": "tar.gz",
            "tier": "tier-1",
            "url": join_url(args.base_url, tar_path.name),
            "sizeBytes": size_bytes,
            "sha256": digest,
            "version": args.version,
            "commit": args.commit,
            "recommendedMedia": "Debian 12/13 atau Ubuntu Server yang sudah terpasang",
            "notes": "Dipasang lewat scripts/install-kidea.sh tanpa mengubah partisi disk.",
        })

    vm_specs = (
        (
            args.vm_hyperv_amd64,
            "vm-hyperv-amd64",
            f"KideaOS {args.version} VM Hyper-V (Windows amd64)",
            "vm-hyperv",
            "amd64",
            "vhdx.xz",
            "Windows 10/11 Pro/Enterprise/Edu Hyper-V (External Virtual Switch)",
            "Mode VM (vm-desktop): server pribadi di PC; layanan berhenti saat PC tidur/mati; tanpa SMART/RAID fisik.",
        ),
        (
            args.vm_hyperv_arm64,
            "vm-hyperv-arm64",
            f"KideaOS {args.version} VM Hyper-V (Windows arm64)",
            "vm-hyperv",
            "arm64",
            "vhdx.xz",
            "Windows 11 ARM64 Pro Hyper-V (External Virtual Switch)",
            "Mode VM (vm-desktop): server pribadi di PC; layanan berhenti saat PC tidur/mati; tanpa SMART/RAID fisik.",
        ),
        (
            args.vm_vz_arm64,
            "vm-vz-arm64",
            f"KideaOS {args.version} VM macOS Apple Silicon (VZ arm64)",
            "vm-apple-vz",
            "arm64",
            "img.xz",
            "macOS 13+ Apple Silicon (Virtualization.framework / Lima)",
            "Mode VM (vm-desktop): server pribadi di Mac; layanan berhenti saat Mac tidur/mati; tanpa SMART/RAID fisik.",
        ),
    )
    for vm_path, vm_id, vm_name, board, arch, fmt, media, notes in vm_specs:
        if vm_path is None:
            continue
        if not vm_path.is_file():
            raise SystemExit(f"VM image ({vm_id}) not found: {vm_path}")
        meta_path = pathlib.Path(f"{vm_path}.meta.json")
        if not meta_path.is_file():
            raise SystemExit(f"VM image metadata not found: {meta_path}")
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        dl_size, dl_sha = sha256_file(vm_path)
        if meta.get("downloadSha256") and meta["downloadSha256"] != dl_sha:
            raise SystemExit(f"VM {vm_id} downloadSha256 mismatch: meta={meta['downloadSha256']} actual={dl_sha}")
        if meta.get("downloadSize") and int(meta["downloadSize"]) != dl_size:
            raise SystemExit(f"VM {vm_id} downloadSize mismatch: meta={meta['downloadSize']} actual={dl_size}")
        images.append({
            "id": vm_id,
            "name": vm_name,
            "board": board,
            "arch": arch,
            "kind": "vm-image",
            "format": fmt,
            "tier": "tier-1",
            "url": join_url(args.base_url, vm_path.name),
            "sizeBytes": dl_size,
            "sha256": dl_sha,
            "extractSizeBytes": int(meta["extractSize"]),
            "extractSha256": str(meta["extractSha256"]),
            "version": args.version,
            "commit": args.commit,
            "recommendedMedia": media,
            "notes": notes,
        })

    rk_specs = (
        (
            args.rk3588_orangepi5,
            "rk3588-orangepi5-arm64",
            f"KideaOS {args.version} Orange Pi 5 (RK3588S ARM64)",
            "rk3588-orangepi5",
            "SSD NVMe M.2 / eMMC (disarankan) atau kartu microSD A2 min. 16 GB",
        ),
        (
            args.rk3588_rock5b,
            "rk3588-rock5b-arm64",
            f"KideaOS {args.version} Radxa Rock 5B (RK3588 ARM64)",
            "rk3588-rock-5b",
            "SSD NVMe M.2 / eMMC (disarankan) atau kartu microSD A2 min. 16 GB",
        ),
    )
    for rk_path, rk_id, rk_name, board, media in rk_specs:
        if rk_path is None:
            continue
        if not rk_path.is_file():
            raise SystemExit(f"RK3588 image ({rk_id}) not found: {rk_path}")
        meta_path = pathlib.Path(f"{rk_path}.meta.json")
        if not meta_path.is_file():
            raise SystemExit(f"RK3588 metadata not found: {meta_path}")
        meta = json.loads(meta_path.read_text(encoding="utf-8"))
        dl_size, dl_sha = sha256_file(rk_path)
        if meta.get("downloadSha256") and meta["downloadSha256"] != dl_sha:
            raise SystemExit(f"RK3588 {rk_id} downloadSha256 mismatch")
        if meta.get("downloadSize") and int(meta["downloadSize"]) != dl_size:
            raise SystemExit(f"RK3588 {rk_id} downloadSize mismatch")
        images.append({
            "id": rk_id,
            "name": rk_name,
            "board": board,
            "arch": "arm64",
            "kind": "disk-image",
            "format": "img.xz",
            "tier": "tier-1",
            "url": join_url(args.base_url, rk_path.name),
            "sizeBytes": dl_size,
            "sha256": dl_sha,
            "extractSizeBytes": int(meta["extractSize"]),
            "extractSha256": str(meta["extractSha256"]),
            "version": args.version,
            "commit": args.commit,
            "recommendedMedia": media,
            "notes": "Berbasis Debian 13 Trixie Armbian minimal (kernel 6.18); rootfs diperluas otomatis & konsol QR aktif.",
        })

    manifest = {
        "schemaVersion": 1,
        "product": "KIDEA OS",
        "version": args.version,
        "commit": args.commit,
        "builtAt": args.built_at,
        "images": images,
    }
    if args.validate:
        validate_images_manifest(manifest)

    args.output_images.parent.mkdir(parents=True, exist_ok=True)
    args.output_images.write_text(json.dumps(manifest, indent=2, ensure_ascii=False) + "\n", encoding="utf-8", newline="\n")
    print(f"Wrote {args.output_images} ({len(images)} entries)")

    if args.output_rpi_repo is not None:
        if not rpi_os_list:
            raise SystemExit("--output-rpi-repo requires --rpi-image so os_list is non-empty")
        rpi_repo = {
            "imager": {
                "latest_version": DEFAULT_IMAGER_VERSION,
                "url": "https://www.raspberrypi.com/software/",
            },
            "os_list": rpi_os_list,
        }
        if args.validate:
            validate_rpi_imager_repo(rpi_repo)
        args.output_rpi_repo.parent.mkdir(parents=True, exist_ok=True)
        args.output_rpi_repo.write_text(json.dumps(rpi_repo, indent=2, ensure_ascii=False) + "\n", encoding="utf-8", newline="\n")
        print(f"Wrote {args.output_rpi_repo} ({len(rpi_os_list)} Raspberry Pi Imager entries)")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
