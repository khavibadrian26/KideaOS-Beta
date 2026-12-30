#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS RK3588 ARM64 board image builder invariants and bash dry-run."""
from __future__ import annotations

import pathlib
import re
import shutil
import struct
import subprocess
import sys
import tempfile

RK_DIR = pathlib.Path(__file__).resolve().parent
ROOT = RK_DIR.parent.parent.parent

LF_FILES = (
    "boards.env",
    "build-rk3588-image.sh",
    "README.md",
    "test-rk3588-builder.py",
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
        p = RK_DIR / name
        if not p.is_file():
            raise AssertionError(f"Missing required RK3588 file: {p}")
        if b"\r\n" in p.read_bytes():
            raise AssertionError(f"CRLF detected in {p}; Unix LF is required")

    env_text = (RK_DIR / "boards.env").read_text(encoding="utf-8")
    for prefix in ("ORANGEPI5", "ROCK5B"):
        url_m = re.search(rf'^RK3588_{prefix}_URL="([^"]+)"$', env_text, re.MULTILINE)
        sha_m = re.search(rf'^RK3588_{prefix}_SHA256="([0-9a-f]{{64}})"$', env_text, re.MULTILINE)
        if not url_m or not url_m.group(1).startswith("https://"):
            raise AssertionError(f"boards.env missing HTTPS RK3588_{prefix}_URL")
        if not sha_m:
            raise AssertionError(f"boards.env missing 64-hex RK3588_{prefix}_SHA256")

    builder_text = (RK_DIR / "build-rk3588-image.sh").read_text(encoding="utf-8")
    if "SupplementaryGroups=docker" in builder_text:
        raise AssertionError("build-rk3588-image.sh must not reference SupplementaryGroups=docker")


def check_bash_dry_run() -> None:
    if sys.platform == "win32" or not shutil.which("bash"):
        print("==> Skipping bash -n / --dry-run on non-POSIX host (verified in WSL2/CI Linux)")
        return

    run_cmd(["bash", "-n", str(RK_DIR / "build-rk3588-image.sh")])
    packager = str(ROOT / "scripts" / "package-release.py")
    with tempfile.TemporaryDirectory(prefix="kidea-rk3588-test-") as tmp:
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
                "--built-at", "2026-12-29T00:00:00Z",
                "--kidead", str(kbin),
                "--helper", str(hbin),
                "--web-dist", str(web_dist),
                "--systemd-dir", str(ROOT / "iso"),
                "--installer", str(ROOT / "scripts" / "install-kidea.sh"),
                "--output", str(out_tar),
            ])

        arm_tar = tdir / "kidea-os-linux-arm64.tar.gz"
        amd_tar = tdir / "kidea-os-linux-amd64.tar.gz"

        for board in ("orangepi5", "rock-5b"):
            res = run_cmd(["bash", str(RK_DIR / "build-rk3588-image.sh"), "--board", board, "--dry-run", "--archive", str(arm_tar)])
            if f"RK3588_DRY_RUN_OK: board={board}" not in res.stdout:
                raise AssertionError(f"Missing RK3588_DRY_RUN_OK for {board}:\n{res.stdout}")

        # Negative tests: amd64 tarball & unknown board must be rejected.
        run_cmd(["bash", str(RK_DIR / "build-rk3588-image.sh"), "--board", "orangepi5", "--dry-run", "--archive", str(amd_tar)], expect_ok=False)
        run_cmd(["bash", str(RK_DIR / "build-rk3588-image.sh"), "--board", "unknown-board", "--dry-run", "--archive", str(arm_tar)], expect_ok=False)


def main() -> int:
    check_static_invariants()
    check_bash_dry_run()
    print("RK3588_BUILDER_CHECKS_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
