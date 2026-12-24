#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Deterministically pack kidead/internal/apps/bundled/* into bundled_assets.zip."""
from __future__ import annotations

import argparse
import io
import pathlib
import sys
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
BUNDLED_DIR = ROOT / "kidead" / "internal" / "apps" / "bundled"
OUTPUT_ZIP = ROOT / "kidead" / "internal" / "apps" / "bundled_assets.zip"
FIXED_ZIP_TIME = (2026, 1, 1, 0, 0, 0)


def build_zip_bytes() -> tuple[bytes, int, int]:
    if not BUNDLED_DIR.is_dir():
        raise SystemExit(f"ERROR: Bundled directory not found: {BUNDLED_DIR}")
    files = sorted((p for p in BUNDLED_DIR.iterdir() if p.is_file()), key=lambda p: p.name)
    if not files:
        raise SystemExit(f"ERROR: No files found in {BUNDLED_DIR}")
    raw_total = 0
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, mode="w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        for p in files:
            data = p.read_bytes()
            raw_total += len(data)
            info = zipfile.ZipInfo(filename=p.name, date_time=FIXED_ZIP_TIME)
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            zf.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    return buf.getvalue(), len(files), raw_total


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Verify bundled_assets.zip is up to date")
    args = parser.parse_args()

    data, count, raw_total = build_zip_bytes()
    if args.check:
        if not OUTPUT_ZIP.is_file():
            print(f"ERROR: {OUTPUT_ZIP} missing. Run python scripts/pack-bundled-apps.py", file=sys.stderr)
            return 1
        if OUTPUT_ZIP.read_bytes() != data:
            print(f"ERROR: {OUTPUT_ZIP} is out of date. Run python scripts/pack-bundled-apps.py", file=sys.stderr)
            return 1
        saved = raw_total - len(data)
        pct = (saved / raw_total * 100.0) if raw_total else 0.0
        print(f"BUNDLED_ZIP_OK: {count} files, {raw_total:,} -> {len(data):,} B (-{saved:,} B / -{pct:.1f}%)")
        return 0

    OUTPUT_ZIP.write_bytes(data)
    saved = raw_total - len(data)
    pct = (saved / raw_total * 100.0) if raw_total else 0.0
    print(f"Wrote {OUTPUT_ZIP} ({count} files, {raw_total:,} -> {len(data):,} B, -{saved:,} B / -{pct:.1f}%)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
