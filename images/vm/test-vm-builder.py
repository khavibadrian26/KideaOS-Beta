#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS VM image builder invariants, VHDX conversion via qemu-img, and bash dry-run."""
from __future__ import annotations

import pathlib
import re
import shutil
import struct
import subprocess
import sys
import tempfile

VM_DIR = pathlib.Path(__file__).resolve().parent
ROOT = VM_DIR.parent.parent

LF_FILES = (
    "base-images.env",
    "kidea-vm-mode.conf",
    "build-vm-image.sh",
    "README.md",
    "test-vm-builder.py",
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


def resolve_qemu_img() -> str | None:
    found = shutil.which("qemu-img")
    if found:
        return found
    if sys.platform == "win32":
        bundled = ROOT / "iso" / "tools" / "qemu" / "qemu-img.exe"
        if bundled.is_file():
            return str(bundled)
    return None


def check_static_invariants() -> None:
    for name in LF_FILES:
        p = VM_DIR / name
        if not p.is_file():
            raise AssertionError(f"Missing required VM file: {p}")
        if b"\r\n" in p.read_bytes():
            raise AssertionError(f"CRLF detected in {p}; Unix LF is required")

    env_text = (VM_DIR / "base-images.env").read_text(encoding="utf-8")
    for arch in ("AMD64", "ARM64"):
        url_m = re.search(rf'^VM_BASE_{arch}_URL="([^"]+)"$', env_text, re.MULTILINE)
        sha_m = re.search(rf'^VM_BASE_{arch}_SHA512="([0-9a-f]{{128}})"$', env_text, re.MULTILINE)
        if not url_m or not url_m.group(1).startswith("https://"):
            raise AssertionError(f"base-images.env missing HTTPS VM_BASE_{arch}_URL")
        if not sha_m:
            raise AssertionError(f"base-images.env missing 128-hex VM_BASE_{arch}_SHA512")

    vm_conf = (VM_DIR / "kidea-vm-mode.conf").read_text(encoding="utf-8")
    if "Environment=KIDEA_HOST_MODE=vm-desktop" not in vm_conf:
        raise AssertionError("kidea-vm-mode.conf must set Environment=KIDEA_HOST_MODE=vm-desktop")

    builder_text = (VM_DIR / "build-vm-image.sh").read_text(encoding="utf-8")
    if "SupplementaryGroups=docker" in builder_text:
        raise AssertionError("build-vm-image.sh must not reference SupplementaryGroups=docker")
    if "subformat=dynamic,block_size=1M" not in builder_text:
        raise AssertionError("build-vm-image.sh must create dynamic 1M-aligned VHDX for Hyper-V")


def check_vhdx_conversion() -> None:
    qemu_img = resolve_qemu_img()
    if not qemu_img:
        print("==> Skipping qemu-img VHDX smoke check (qemu-img not installed on this host)")
        return
    with tempfile.TemporaryDirectory(prefix="kidea-vhdx-smoke-") as tmp:
        tdir = pathlib.Path(tmp)
        raw_img = tdir / "sample.raw"
        vhdx_img = tdir / "sample.vhdx"
        raw_img.write_bytes(b"\x00" * (2 * 1024 * 1024))
        run_cmd([qemu_img, "convert", "-f", "raw", "-O", "vhdx", "-o", "subformat=dynamic,block_size=1M", str(raw_img), str(vhdx_img)])
        if not vhdx_img.is_file() or vhdx_img.read_bytes()[:8] != b"vhdxfile":
            raise AssertionError("Converted VHDX missing 'vhdxfile' signature")
        print(f"==> VHDX conversion smoke test OK ({vhdx_img.stat().st_size} bytes)")


def check_bash_dry_run() -> None:
    if sys.platform == "win32" or not shutil.which("bash"):
        print("==> Skipping bash -n / --dry-run on non-POSIX host (verified in WSL2/CI Linux)")
        return

    run_cmd(["bash", "-n", str(VM_DIR / "build-vm-image.sh")])
    packager = str(ROOT / "scripts" / "package-release.py")
    with tempfile.TemporaryDirectory(prefix="kidea-vm-test-") as tmp:
        tdir = pathlib.Path(tmp)
        web_dist = tdir / "web-dist"
        web_dist.mkdir()
        (web_dist / "index.html").write_text("<!doctype html><title>KIDEA</title>\n", encoding="utf-8")

        for arch, e_machine in (("amd64", 62), ("arm64", 183)):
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
                "--built-at", "2026-12-29T00:00:00Z",
                "--kidead", str(kbin),
                "--helper", str(hbin),
                "--web-dist", str(web_dist),
                "--systemd-dir", str(ROOT / "iso"),
                "--installer", str(ROOT / "scripts" / "install-kidea.sh"),
                "--output", str(out_tar),
            ])

        amd_tar = tdir / "kidea-os-linux-amd64.tar.gz"
        arm_tar = tdir / "kidea-os-linux-arm64.tar.gz"

        for target, tar_path in (
            ("hyperv-amd64", amd_tar),
            ("hyperv-arm64", arm_tar),
            ("vz-arm64", arm_tar),
        ):
            res = run_cmd(["bash", str(VM_DIR / "build-vm-image.sh"), "--target", target, "--dry-run", "--archive", str(tar_path)])
            if f"VM_DRY_RUN_OK: target={target}" not in res.stdout:
                raise AssertionError(f"Missing VM_DRY_RUN_OK for {target}:\n{res.stdout}")

        # Negative tests: mismatched arch & invalid target must fail.
        run_cmd(["bash", str(VM_DIR / "build-vm-image.sh"), "--target", "hyperv-amd64", "--dry-run", "--archive", str(arm_tar)], expect_ok=False)
        run_cmd(["bash", str(VM_DIR / "build-vm-image.sh"), "--target", "vz-arm64", "--dry-run", "--archive", str(amd_tar)], expect_ok=False)
        run_cmd(["bash", str(VM_DIR / "build-vm-image.sh"), "--target", "vmware-x86", "--dry-run", "--archive", str(amd_tar)], expect_ok=False)


def main() -> int:
    check_static_invariants()
    check_vhdx_conversion()
    check_bash_dry_run()
    print("VM_BUILDER_CHECKS_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
