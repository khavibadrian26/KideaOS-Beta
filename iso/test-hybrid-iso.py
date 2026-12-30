#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS ISO configuration invariants (amd64 & arm64) and optional ISO metadata."""
from __future__ import annotations

import argparse
import pathlib
import runpy

ISO_DIR = pathlib.Path(__file__).resolve().parent
LF_FILES = (
    "preseed.cfg",
    "boot-grub.cfg",
    "boot-grub-arm64.cfg",
    "boot-bios.cfg",
    "build-iso.sh",
    "install.sh",
    "install-target.sh",
    "make-installer.py",
    "test-menu.py",
    "test-hybrid-iso.py",
)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--iso", type=pathlib.Path, help="Optional ISO path to inspect with xorriso")
    parser.add_argument("--arch", choices=("amd64", "arm64"), default="amd64", help="Architecture for --iso check")
    args = parser.parse_args()

    for name in LF_FILES:
        p = ISO_DIR / name
        if not p.is_file():
            raise SystemExit(f"ERROR: Missing ISO file: {p}")
        if b"\r\n" in p.read_bytes():
            raise SystemExit(f"ERROR: CRLF detected in {p}; Unix LF is required")

    maker = runpy.run_path(str(ISO_DIR / "make-installer.py"))
    preseed_text = (ISO_DIR / "preseed.cfg").read_text(encoding="utf-8")
    maker["check_preseed_interactive"](preseed_text)

    for menu_name in ("boot-grub.cfg", "boot-grub-arm64.cfg", "boot-bios.cfg"):
        menu_text = (ISO_DIR / menu_name).read_text(encoding="utf-8")
        if "akses admin Docker" in menu_text:
            raise SystemExit(f"ERROR: Stale Docker admin label found in {menu_name}")
        if "pilih disk manual" not in menu_text.lower():
            raise SystemExit(f"ERROR: Missing manual disk selection guidance in {menu_name}")
        if "Docker terisolasi via helper" not in menu_text:
            raise SystemExit(f"ERROR: Missing isolated helper App Store label in {menu_name}")

    arm64_grub = (ISO_DIR / "boot-grub-arm64.cfg").read_text(encoding="utf-8")
    if "/install.a64/vmlinuz" not in arm64_grub or "/install.a64/initrd.gz" not in arm64_grub:
        raise SystemExit("ERROR: boot-grub-arm64.cfg must reference Debian arm64 /install.a64 kernel & initrd")

    # Negative check: forbidden auto-wipe preseed key must be rejected.
    try:
        maker["check_preseed_interactive"]("d-i partman/confirm boolean true\n")
    except SystemExit:
        pass
    else:
        raise SystemExit("ERROR: check_preseed_interactive failed to reject auto-wipe key")

    if args.iso is not None:
        info = maker["verify_hybrid_usb_iso"](args.iso.resolve(), arch=args.arch)
        print(f"HYBRID_USB_ISO_OK ({args.arch}): {args.iso} ({info['sizeBytes']} bytes, {info['mbrSignature']})")
    else:
        print("HYBRID_ISO_CONFIG_OK: amd64+arm64 preseed interactive, menus updated, LF verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
