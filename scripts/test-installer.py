#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verification tests for KIDEA OS multi-arch packager and Linux installer."""
from __future__ import annotations

import hashlib
import json
import pathlib
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent

LF_REQUIRED_FILES = (
    "scripts/install-kidea.sh",
    "scripts/build-all.sh",
    "scripts/dev-check.sh",
    "scripts/package-release.py",
    "scripts/test-installer.py",
    "scripts/test-preflight.sh",
    "iso/install.sh",
    "iso/install-target.sh",
    "iso/build-iso.sh",
    "iso/install-debian.sh",
    "iso/kidead.service",
    "iso/kidea-helper.service",
    "iso/kidea-console.service",
)


def make_synthetic_elf(e_machine: int) -> bytes:
    # Minimal 64-byte little-endian ELF64 header
    header = bytearray(64)
    header[0:4] = b"\x7fELF"
    header[4] = 2  # EI_CLASS = ELFCLASS64
    header[5] = 1  # EI_DATA = ELFDATA2LSB
    header[6] = 1  # EI_VERSION = EV_CURRENT
    struct.pack_into("<H", header, 16, 2)           # e_type = ET_EXEC
    struct.pack_into("<H", header, 18, e_machine)   # e_machine
    struct.pack_into("<I", header, 20, 1)           # e_version
    return bytes(header) + b"\x00" * 32


def check_lf_line_endings() -> None:
    for rel in LF_REQUIRED_FILES:
        p = ROOT / rel
        if not p.is_file():
            raise AssertionError(f"Expected file missing: {rel}")
        raw = p.read_bytes()
        if b"\r\n" in raw:
            raise AssertionError(f"CRLF detected in {rel}; Unix LF is required")


def check_installer_static_safety() -> None:
    inst = ROOT / "scripts/install-kidea.sh"
    text = inst.read_text(encoding="utf-8")
    if not text.startswith("#!/usr/bin/env bash\n# SPDX-License-Identifier: Apache-2.0\n"):
        raise AssertionError("install-kidea.sh missing expected bash shebang or SPDX header")
    if "set -euo pipefail" not in text:
        raise AssertionError("install-kidea.sh missing set -euo pipefail")

    required_tokens = (
        "--version",
        "--repo",
        "--release-url",
        "--tarball",
        "--from-dir",
        "--sha256",
        "--skip-checksum",
        "--port",
        "--http",
        "--no-docker",
        "--strict",
        "--no-samba",
        "--appdata-dir",
        "--arch",
        "--dry-run",
        "--uninstall",
        "--purge-data",
        "--yes",
        "amd64:62|arm64:183",
    )
    for tok in required_tokens:
        if tok not in text:
            raise AssertionError(f"install-kidea.sh missing required flag/check: {tok}")

    for banned in ("sh -c ", "bash -c ", "eval ", "SupplementaryGroups=docker"):
        if banned in text:
            raise AssertionError(f"Disallowed pattern {banned!r} in install-kidea.sh")

    kidead_unit = (ROOT / "iso/kidead.service").read_text(encoding="utf-8")
    if "SupplementaryGroups=docker" in kidead_unit:
        raise AssertionError("iso/kidead.service must not grant SupplementaryGroups=docker")

    debian_inst = (ROOT / "iso/install-debian.sh").read_text(encoding="utf-8")
    if "amd64|arm64" not in debian_inst:
        raise AssertionError("iso/install-debian.sh must support both amd64 and arm64")


def run_cmd(cmd: list[str], expect_ok: bool = True) -> subprocess.CompletedProcess[str]:
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if expect_ok and proc.returncode != 0:
        raise AssertionError(
            f"Command failed unexpectedly ({proc.returncode}): {' '.join(cmd)}\n"
            f"STDOUT:\n{proc.stdout}\nSTDERR:\n{proc.stderr}"
        )
    if not expect_ok and proc.returncode == 0:
        raise AssertionError(
            f"Command succeeded unexpectedly (expected failure): {' '.join(cmd)}\n"
            f"STDOUT:\n{proc.stdout}"
        )
    return proc


def check_packager_and_bash_dry_run() -> None:
    packager = str(ROOT / "scripts/package-release.py")
    installer = ROOT / "scripts/install-kidea.sh"
    systemd_dir = ROOT / "iso"

    with tempfile.TemporaryDirectory(prefix="kidea-pkg-test-") as tmp:
        tdir = pathlib.Path(tmp)
        web_dist = tdir / "web-dist"
        web_dist.mkdir()
        (web_dist / "index.html").write_text("<!doctype html><title>KIDEA</title>\n", encoding="utf-8")

        amd_bin = tdir / "kidead-amd64"
        amd_helper = tdir / "kidea-helper-amd64"
        arm_bin = tdir / "kidead-arm64"
        arm_helper = tdir / "kidea-helper-arm64"
        amd_elf = make_synthetic_elf(62)
        arm_elf = make_synthetic_elf(183)
        amd_bin.write_bytes(amd_elf)
        amd_helper.write_bytes(amd_elf)
        arm_bin.write_bytes(arm_elf)
        arm_helper.write_bytes(arm_elf)

        amd_tar = tdir / "kidea-os-linux-amd64.tar.gz"
        arm_tar = tdir / "kidea-os-linux-arm64.tar.gz"

        for arch, kbin, hbin, out_tar in (
            ("amd64", amd_bin, amd_helper, amd_tar),
            ("arm64", arm_bin, arm_helper, arm_tar),
        ):
            run_cmd(
                [
                    sys.executable,
                    packager,
                    "--arch", arch,
                    "--version", "0.3.0-test",
                    "--commit", "deadbeef1234",
                    "--commit-full", "deadbeef1234" * 3 + "dead",
                    "--dirty", "false",
                    "--built-at", "2026-12-18T00:00:00Z",
                    "--kidead", str(kbin),
                    "--helper", str(hbin),
                    "--web-dist", str(web_dist),
                    "--systemd-dir", str(systemd_dir),
                    "--installer", str(installer),
                    "--output", str(out_tar),
                ],
                expect_ok=True,
            )
            sha_file = pathlib.Path(f"{out_tar}.sha256")
            if not out_tar.is_file() or not sha_file.is_file():
                raise AssertionError(f"Missing packaged archive or .sha256 for {arch}")
            expected_sha = hashlib.sha256(out_tar.read_bytes()).hexdigest()
            if expected_sha not in sha_file.read_text(encoding="utf-8"):
                raise AssertionError(f".sha256 digest mismatch for {out_tar.name}")

            with tarfile.open(out_tar, "r:gz") as tar:
                m_file = tar.extractfile("kidea-os/manifest.json")
                if m_file is None:
                    raise AssertionError("Missing manifest.json in packaged archive")
                manifest = json.loads(m_file.read().decode("utf-8"))
                if manifest.get("target") != f"linux/{arch}":
                    raise AssertionError(f"Unexpected manifest target: {manifest.get('target')}")
                for exe in ("kidea-os/kidead", "kidea-os/kidea-helper", "kidea-os/install-kidea.sh"):
                    if (tar.getmember(exe).mode & 0o777) != 0o755:
                        raise AssertionError(f"Expected 0755 mode for {exe}")

        # Negative check: mismatched ELF architecture must be rejected
        run_cmd(
            [
                sys.executable,
                packager,
                "--arch", "arm64",
                "--version", "0.3.0-test",
                "--commit", "deadbeef1234",
                "--commit-full", "deadbeef1234" * 3 + "dead",
                "--dirty", "false",
                "--built-at", "2026-12-18T00:00:00Z",
                "--kidead", str(amd_bin),
                "--helper", str(amd_helper),
                "--web-dist", str(web_dist),
                "--systemd-dir", str(systemd_dir),
                "--installer", str(installer),
                "--output", str(tdir / "mismatch.tar.gz"),
            ],
            expect_ok=False,
        )

        # Negative check: non-ELF payload must be rejected
        bad_bin = tdir / "not-elf"
        bad_bin.write_bytes(b"#!/bin/sh\necho nope\n")
        run_cmd(
            [
                sys.executable,
                packager,
                "--arch", "amd64",
                "--version", "0.3.0-test",
                "--commit", "deadbeef1234",
                "--commit-full", "deadbeef1234" * 3 + "dead",
                "--dirty", "false",
                "--built-at", "2026-12-18T00:00:00Z",
                "--kidead", str(bad_bin),
                "--helper", str(amd_helper),
                "--web-dist", str(web_dist),
                "--systemd-dir", str(systemd_dir),
                "--installer", str(installer),
                "--output", str(tdir / "nonelf.tar.gz"),
            ],
            expect_ok=False,
        )

        if sys.platform != "win32" and shutil.which("bash"):
            run_cmd(["bash", "-n", str(installer)], expect_ok=True)
            run_cmd(["sh", "-n", str(ROOT / "iso/install-debian.sh")], expect_ok=True)
            run_cmd(["sh", "-n", str(ROOT / "iso/install.sh")])
            run_cmd(["bash", "-n", str(ROOT / "iso/install-target.sh")])
            run_cmd(["bash", str(ROOT / "scripts/test-preflight.sh")])

            help_out = run_cmd(["bash", str(installer), "--help"], expect_ok=True)
            if "--dry-run" not in help_out.stdout or "--strict" not in help_out.stdout:
                raise AssertionError("--help output missing expected options")

            dry_amd = run_cmd(
                ["bash", str(installer), "--dry-run", "--arch", "amd64", "--tarball", str(amd_tar)],
                expect_ok=True,
            )
            if "20-docker-appstore.conf" not in dry_amd.stdout or "amd64" not in dry_amd.stdout:
                raise AssertionError("Unexpected --dry-run amd64 output")

            dry_arm = run_cmd(
                ["bash", str(installer), "--dry-run", "--arch", "arm64", "--tarball", str(arm_tar)],
                expect_ok=True,
            )
            if "arm64" not in dry_arm.stdout:
                raise AssertionError("Unexpected --dry-run arm64 output")

            dry_strict = run_cmd(
                [
                    "bash", str(installer), "--dry-run", "--arch", "arm64",
                    "--strict", "--no-samba", "--http", "--port", "9090", "--tarball", str(arm_tar),
                ],
                expect_ok=True,
            )
            if "9090" not in dry_strict.stdout or "Mode Ketat (--strict)" not in dry_strict.stdout:
                raise AssertionError("Unexpected --dry-run --strict output")

            dry_url = run_cmd(
                ["bash", str(installer), "--dry-run", "--arch", "arm64", "--version", "v0.3.0"],
                expect_ok=True,
            )
            expected_url = "https://github.com/khavibadrian26/KideaOS-Beta/releases/download/v0.3.0/kidea-os-linux-arm64.tar.gz"
            if expected_url not in dry_url.stdout:
                raise AssertionError(f"Expected download URL missing from dry-run: {dry_url.stdout}")

            dry_uninst = run_cmd(["bash", str(installer), "--dry-run", "--uninstall"], expect_ok=True)
            if "DIPERTAHANKAN: /var/lib/kidea" not in dry_uninst.stdout:
                raise AssertionError("Uninstall dry-run must indicate /var/lib/kidea preservation")

            # Negative checks in Linux bash
            run_cmd(
                ["bash", str(installer), "--dry-run", "--arch", "arm64", "--tarball", str(amd_tar)],
                expect_ok=False,
            )
            run_cmd(["bash", str(installer), "--arch", "arm64"], expect_ok=False)
            run_cmd(["bash", str(installer), "--dry-run", "--uninstall", "--purge-data"], expect_ok=False)
        else:
            print("==> Skipping native bash --dry-run subprocess checks on win32 host (run inside WSL2/CI Linux)")


def main() -> int:
    check_lf_line_endings()
    check_installer_static_safety()
    check_packager_and_bash_dry_run()
    print("INSTALLER & PACKAGER CHECKS PASSED")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
