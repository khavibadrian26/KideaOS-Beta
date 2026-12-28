#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Unit tests for scripts/generate-image-manifest.py and Raspberry Pi Imager V4 schema."""
from __future__ import annotations

import hashlib
import json
import lzma
import pathlib
import runpy
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
GEN_SCRIPT = ROOT / "scripts" / "generate-image-manifest.py"


def main() -> int:
    mod = runpy.run_path(str(GEN_SCRIPT))
    validate_images = mod["validate_images_manifest"]
    validate_rpi = mod["validate_rpi_imager_repo"]

    with tempfile.TemporaryDirectory(prefix="kidea-img-manifest-test-") as tmp:
        tdir = pathlib.Path(tmp)
        iso_file = tdir / "KIDEA-OS-0.4.0-beta.1-abc123456789-amd64.iso"
        iso_file.write_bytes(b"ISO-PAYLOAD" * 64)
        iso_arm64_file = tdir / "KIDEA-OS-0.4.0-beta.1-abc123456789-arm64.iso"
        iso_arm64_file.write_bytes(b"ISO-ARM64-UEFI" * 64)

        tar_amd = tdir / "kidea-os-linux-amd64.tar.gz"
        tar_amd.write_bytes(b"AMD64-TAR" * 32)
        tar_arm = tdir / "kidea-os-linux-arm64.tar.gz"
        tar_arm.write_bytes(b"ARM64-TAR" * 32)

        raw_img_bytes = b"KIDEA-RPI-RAW-IMAGE-SECTOR-" * 1024
        extract_sha = hashlib.sha256(raw_img_bytes).hexdigest()
        rpi_xz = tdir / "KIDEA-OS-0.4.0-beta.1-abc123456789-rpi-arm64.img.xz"
        xz_bytes = lzma.compress(raw_img_bytes)
        rpi_xz.write_bytes(xz_bytes)
        dl_sha = hashlib.sha256(xz_bytes).hexdigest()

        rpi_meta = tdir / f"{rpi_xz.name}.meta.json"
        rpi_meta.write_text(json.dumps({
            "version": "0.4.0-beta.1",
            "commit": "abc123456789",
            "builtAt": "2026-12-25T01:55:00Z",
            "filename": rpi_xz.name,
            "extractSize": len(raw_img_bytes),
            "extractSha256": extract_sha,
            "downloadSize": len(xz_bytes),
            "downloadSha256": dl_sha,
            "devices": ["pi4-64bit", "pi5-64bit"],
            "initFormat": "none",
        }), encoding="utf-8")

        out_images = tdir / "images.json"
        out_rpi = tdir / "rpi-imager-os-list.json"

        vm_files = {}
        vm_extract_shas = {}
        for key, fname, payload in (
            ("hyperv-amd64", "KIDEA-OS-0.4.0-beta.1-abc123456789-vm-hyperv-amd64.vhdx.xz", b"vhdxfile-AMD64-" * 256),
            ("hyperv-arm64", "KIDEA-OS-0.4.0-beta.1-abc123456789-vm-hyperv-arm64.vhdx.xz", b"vhdxfile-ARM64-" * 256),
            ("vz-arm64", "KIDEA-OS-0.4.0-beta.1-abc123456789-vm-vz-arm64.img.xz", b"VZ-RAW-ARM64-" * 256),
        ):
            p = tdir / fname
            comp = lzma.compress(payload)
            p.write_bytes(comp)
            ex_sha = hashlib.sha256(payload).hexdigest()
            dl_vsha = hashlib.sha256(comp).hexdigest()
            pathlib.Path(f"{p}.meta.json").write_text(json.dumps({
                "target": key,
                "extractSize": len(payload),
                "extractSha256": ex_sha,
                "downloadSize": len(comp),
                "downloadSha256": dl_vsha,
            }), encoding="utf-8")
            vm_files[key] = p
            vm_extract_shas[key] = ex_sha

        rk_files = {}
        rk_extract_shas = {}
        for key, fname, payload in (
            ("orangepi5", "KIDEA-OS-0.4.0-beta.1-abc123456789-rk3588-orangepi5-arm64.img.xz", b"RK3588-OPI5-" * 256),
            ("rock5b", "KIDEA-OS-0.4.0-beta.1-abc123456789-rk3588-rock-5b-arm64.img.xz", b"RK3588-ROCK5B-" * 256),
        ):
            p = tdir / fname
            comp = lzma.compress(payload)
            p.write_bytes(comp)
            ex_sha = hashlib.sha256(payload).hexdigest()
            dl_rsha = hashlib.sha256(comp).hexdigest()
            pathlib.Path(f"{p}.meta.json").write_text(json.dumps({
                "board": key,
                "extractSize": len(payload),
                "extractSha256": ex_sha,
                "downloadSize": len(comp),
                "downloadSha256": dl_rsha,
            }), encoding="utf-8")
            rk_files[key] = p
            rk_extract_shas[key] = ex_sha

        proc = subprocess.run([
            sys.executable, str(GEN_SCRIPT),
            "--version", "0.4.0-beta.1",
            "--commit", "abc123456789",
            "--built-at", "2026-12-25T01:55:00Z",
            "--base-url", "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.4.0-beta.1",
            "--iso", str(iso_file),
            "--iso-arm64", str(iso_arm64_file),
            "--rpi-image", str(rpi_xz),
            "--rpi-meta", str(rpi_meta),
            "--rk3588-orangepi5", str(rk_files["orangepi5"]),
            "--rk3588-rock5b", str(rk_files["rock5b"]),
            "--tarball-amd64", str(tar_amd),
            "--tarball-arm64", str(tar_arm),
            "--vm-hyperv-amd64", str(vm_files["hyperv-amd64"]),
            "--vm-hyperv-arm64", str(vm_files["hyperv-arm64"]),
            "--vm-vz-arm64", str(vm_files["vz-arm64"]),
            "--output-images", str(out_images),
            "--output-rpi-repo", str(out_rpi),
            "--validate",
        ], capture_output=True, text=True)
        if proc.returncode != 0:
            raise AssertionError(f"Generator failed:\nSTDOUT:\n{proc.stdout}\nSTDERR:\n{proc.stderr}")

        images_data = json.loads(out_images.read_text(encoding="utf-8"))
        rpi_data = json.loads(out_rpi.read_text(encoding="utf-8"))

        if len(images_data["images"]) != 10:
            raise AssertionError(f"Expected 10 entries in images.json, got {len(images_data['images'])}")
        by_id = {x["id"]: x for x in images_data["images"]}
        if by_id["x86_64-hybrid-iso"]["sha256"] != hashlib.sha256(iso_file.read_bytes()).hexdigest():
            raise AssertionError("ISO sha256 mismatch in images.json")
        if by_id["arm64-uefi-iso"]["sha256"] != hashlib.sha256(iso_arm64_file.read_bytes()).hexdigest():
            raise AssertionError("ARM64 ISO sha256 mismatch in images.json")
        if by_id["rpi4-rpi5-arm64"]["extractSha256"] != extract_sha:
            raise AssertionError("RPi extractSha256 mismatch in images.json")
        for key in ("hyperv-amd64", "hyperv-arm64", "vz-arm64"):
            vm_entry = by_id[f"vm-{key}"]
            if vm_entry["kind"] != "vm-image" or vm_entry["extractSha256"] != vm_extract_shas[key]:
                raise AssertionError(f"VM entry mismatch for vm-{key}: {vm_entry}")
        for key in ("orangepi5", "rock5b"):
            rk_entry = by_id[f"rk3588-{key}-arm64"]
            if rk_entry["kind"] != "disk-image" or rk_entry["extractSha256"] != rk_extract_shas[key]:
                raise AssertionError(f"RK3588 entry mismatch for rk3588-{key}-arm64: {rk_entry}")

        entry = rpi_data["os_list"][0]
        decompressed = lzma.decompress(rpi_xz.read_bytes())
        if entry["extract_sha256"] != hashlib.sha256(decompressed).hexdigest():
            raise AssertionError("RPi Imager extract_sha256 mismatch against actual lzma.decompress output")
        if entry["image_download_sha256"] != dl_sha or entry["image_download_size"] != len(xz_bytes):
            raise AssertionError("RPi Imager download size/hash mismatch")
        if entry["devices"] != ["pi4-64bit", "pi5-64bit"] or entry["init_format"] != "none":
            raise AssertionError(f"Unexpected RPi Imager devices/init_format: {entry}")
        if entry["release_date"] != "2026-12-25":
            raise AssertionError(f"Unexpected release_date: {entry['release_date']}")

        # Negative validation checks
        bad_rpi = json.loads(json.dumps(rpi_data))
        bad_rpi["os_list"][0]["devices"] = []
        try:
            validate_rpi(bad_rpi)
        except ValueError:
            pass
        else:
            raise AssertionError("Expected empty devices list to fail validation")

        bad_url = json.loads(json.dumps(images_data))
        bad_url["images"][0]["url"] = "http://insecure.example/image.iso"
        try:
            validate_images(bad_url)
        except ValueError:
            pass
        else:
            raise AssertionError("Expected non-HTTPS URL to fail validation")

        bad_sha = json.loads(json.dumps(rpi_data))
        bad_sha["os_list"][0]["extract_sha256"] = "not-a-sha256"
        try:
            validate_rpi(bad_sha)
        except ValueError:
            pass
        else:
            raise AssertionError("Expected invalid extract_sha256 to fail validation")

    print("IMAGE_MANIFEST_AND_RPI_REPO_TESTS_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
