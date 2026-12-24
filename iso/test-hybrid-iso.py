#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS ISO configuration invariants and optional hybrid USB ISO metadata."""
from __future__ import annotations

import argparse
import pathlib
import runpy
import sys

ISO_DIR = pathlib.Path(__file__).resolve().parent
LF_FILES = (
    "preseed.cfg",
    "boot-grub.cfg",
    "boot-bios.cfg",
    "install.sh",
    "install-target.sh",
    "make-installer.py",
    "test-menu.py",
    "test-hybrid-iso.py",
)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--iso", type=pathlib.Path, help="Optional hybrid ISO path to inspect with xorriso")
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

    for menu_name in ("boot-grub.cfg", "boot-bios.cfg"):
        menu_text = (ISO_DIR / menu_name).read_text(encoding="utf-8")
        if "akses admin Docker" in menu_text:
            raise SystemExit(f"ERROR: Stale Docker admin label found in {menu_name}")
        if "pilih disk manual" not in menu_text.lower():
            raise SystemExit(f"ERROR: Missing manual disk selection guidance in {menu_name}")
        if "Docker terisolasi via helper" not in menu_text:
            raise SystemExit(f"ERROR: Missing isolated helper App Store label in {menu_name}")

    # Negative check: forbidden auto-wipe preseed key must be rejected.
    try:
        maker["check_preseed_interactive"]("d-i partman/confirm boolean true\n")
    except SystemExit:
        pass
    else:
        raise SystemExit("ERROR: check_preseed_interactive failed to reject auto-wipe key")

    if args.iso is not None:
        info = maker["verify_hybrid_usb_iso"](args.iso.resolve())
        print(f"HYBRID_USB_ISO_OK: {args.iso} ({info['sizeBytes']} bytes, MBR {info['mbrSignature']})")
    else:
        print("HYBRID_ISO_CONFIG_OK: preseed interactive, menus updated, LF verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
