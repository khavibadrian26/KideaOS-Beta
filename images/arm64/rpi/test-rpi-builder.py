#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS Raspberry Pi 4/5 ARM64 image builder scripts, units, and dry-run flow."""
from __future__ import annotations

import hashlib
import json
import pathlib
import re
import shutil
import struct
import subprocess
import sys
import tempfile

RPI_DIR = pathlib.Path(__file__).resolve().parent
ROOT = RPI_DIR.parent.parent.parent

LF_FILES = (
    "base-image.env",
    "build-rpi-image.sh",
    "kidea-expand-rootfs.sh",
    "kidea-expand-rootfs.service",
    "kidea-firstboot.service",
    "kidea-firstboot.example.json",
    "README.md",
    "test-rpi-builder.py",
)


def make_synthetic_elf(e_machine: int) -> bytes:
    header = bytearray(64)
    header[0:4] = b"\x7fELF"
    header[4] = 2
    header[5] = 1
    header[6] = 1
    struct.pack_into("<H", header, 16, 2)
    struct.pack_into("<H", header, 18, e_machine)
    struct.pack_into("<I", header, 20, 1)
    return bytes(header) + b"\x00" * 32


def run_cmd(cmd: list[str], expect_ok: bool = True) -> subprocess.CompletedProcess[str]:
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if expect_ok and proc.returncode != 0:
        raise AssertionError(f"Command failed ({proc.returncode}): {cmd}\nSTDOUT:\n{proc.stdout}\nSTDERR:\n{proc.stderr}")
    if not expect_ok and proc.returncode == 0:
        raise AssertionError(f"Command succeeded unexpectedly: {cmd}\nSTDOUT:\n{proc.stdout}")
    return proc


def check_static_invariants() -> None:
    for name in LF_FILES:
        p = RPI_DIR / name
        if not p.is_file():
            raise AssertionError(f"Missing required RPi file: {p}")
        if b"\r\n" in p.read_bytes():
            raise AssertionError(f"CRLF detected in {p}; Unix LF is required")

    env_text = (RPI_DIR / "base-image.env").read_text(encoding="utf-8")
    url_m = re.search(r'^RPI_BASE_URL="([^"]+)"$', env_text, re.MULTILINE)
    sha_m = re.search(r'^RPI_BASE_SHA256="([0-9a-f]{64})"$', env_text, re.MULTILINE)
    if not url_m or not url_m.group(1).startswith("https://"):
        raise AssertionError("base-image.env must define HTTPS RPI_BASE_URL")
    if not sha_m:
        raise AssertionError("base-image.env must define 64-hex RPI_BASE_SHA256")

    example = json.loads((RPI_DIR / "kidea-firstboot.example.json").read_text(encoding="utf-8"))
    if example.get("schemaVersion") != 1 or not example.get("hostname") or not example.get("timezone"):
        raise AssertionError("kidea-firstboot.example.json missing core fields")

    expand_unit = (RPI_DIR / "kidea-expand-rootfs.service").read_text(encoding="utf-8")
    firstboot_unit = (RPI_DIR / "kidea-firstboot.service").read_text(encoding="utf-8")
    builder_text = (RPI_DIR / "build-rpi-image.sh").read_text(encoding="utf-8")

    if "Before=local-fs.target kidea-firstboot.service kidead.service" not in expand_unit:
        raise AssertionError("kidea-expand-rootfs.service must run before kidea-firstboot.service and kidead.service")
    if "After=local-fs.target kidea-expand-rootfs.service" not in firstboot_unit or "Before=kidead.service" not in firstboot_unit:
        raise AssertionError("kidea-firstboot.service ordering invalid")
    if "--apply-firstboot" not in firstboot_unit or "chown -R kidea-svc:kidea-svc /var/lib/kidea" not in firstboot_unit:
        raise AssertionError("kidea-firstboot.service must run --apply-firstboot and fix /var/lib/kidea ownership")
    for text in (expand_unit, firstboot_unit, builder_text):
        if "SupplementaryGroups=docker" in text:
            raise AssertionError("SupplementaryGroups=docker must not appear in RPi builder or units")


def check_bash_dry_run() -> None:
    if sys.platform == "win32" or not shutil.which("bash"):
        print("==> Skipping bash -n / --dry-run on non-POSIX host (verified in WSL2/CI Linux)")
        return

    run_cmd(["bash", "-n", str(RPI_DIR / "build-rpi-image.sh")])
    run_cmd(["bash", "-n", str(RPI_DIR / "kidea-expand-rootfs.sh")])

    packager = str(ROOT / "scripts" / "package-release.py")
    with tempfile.TemporaryDirectory(prefix="kidea-rpi-test-") as tmp:
        tdir = pathlib.Path(tmp)
        web_dist = tdir / "web-dist"
        web_dist.mkdir()
        (web_dist / "index.html").write_text("<!doctype html><title>KIDEA</title>\n", encoding="utf-8")

        for arch, e_machine in (("arm64", 183), ("amd64", 62)):
            kbin = tdir / f"kidead-{arch}"
            hbin = tdir / f"kidea-helper-{arch}"
            elf = make_synthetic_elf(e_machine)
            kbin.write_bytes(elf)
            hbin.write_bytes(elf)
            out_tar = tdir / f"kidea-os-linux-{arch}.tar.gz"
            run_cmd([
                sys.executable, packager,
                "--arch", arch,
                "--version", "0.4.0-beta.1",
                "--commit", "deadbeef1234",
                "--commit-full", "deadbeef1234" * 3 + "dead",
                "--dirty", "false",
                "--built-at", "2026-12-25T00:00:00Z",
                "--kidead", str(kbin),
                "--helper", str(hbin),
                "--web-dist", str(web_dist),
                "--systemd-dir", str(ROOT / "iso"),
                "--installer", str(ROOT / "scripts" / "install-kidea.sh"),
                "--output", str(out_tar),
            ])

        arm_tar = tdir / "kidea-os-linux-arm64.tar.gz"
        amd_tar = tdir / "kidea-os-linux-amd64.tar.gz"

        dry = run_cmd(["bash", str(RPI_DIR / "build-rpi-image.sh"), "--dry-run", "--archive", str(arm_tar)])
        if "DRY_RUN_OK" not in dry.stdout:
            raise AssertionError(f"Expected DRY_RUN_OK in output:\n{dry.stdout}")

        # Negative test: amd64 tarball must be rejected by arm64 RPi builder.
        run_cmd(["bash", str(RPI_DIR / "build-rpi-image.sh"), "--dry-run", "--archive", str(amd_tar)], expect_ok=False)

        # Negative test: corrupted checksum sidecar must be rejected.
        sha_path = pathlib.Path(f"{arm_tar}.sha256")
        sha_path.write_text(f"{'0' * 64}  {arm_tar.name}\n", encoding="utf-8")
        run_cmd(["bash", str(RPI_DIR / "build-rpi-image.sh"), "--dry-run", "--archive", str(arm_tar)], expect_ok=False)


def main() -> int:
    check_static_invariants()
    check_bash_dry_run()
    print("RPI_BUILDER_CHECKS_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
