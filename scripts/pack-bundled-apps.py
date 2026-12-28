#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Deterministically pack kidead/internal/apps/bundled/* into bundled_assets.zip."""
from __future__ import annotations

import argparse
import hashlib
import io
import pathlib
import sys
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
BUNDLED_DIR = ROOT / "kidead" / "internal" / "apps" / "bundled"
OUTPUT_ZIP = ROOT / "kidead" / "internal" / "apps" / "bundled_assets.zip"
FIXED_ZIP_TIME = (2026, 1, 1, 0, 0, 0)
TEXT_EXTENSIONS = {".json", ".svg"}


def read_normalized_bytes(path: pathlib.Path) -> bytes:
    raw = path.read_bytes()
    if path.suffix.lower() in TEXT_EXTENSIONS:
        return raw.replace(b"\r\n", b"\n")
    return raw


def source_entries() -> list[tuple[str, bytes]]:
    if not BUNDLED_DIR.is_dir():
        raise SystemExit(f"ERROR: Bundled directory not found: {BUNDLED_DIR}")
    files = sorted((p for p in BUNDLED_DIR.iterdir() if p.is_file()), key=lambda p: p.name)
    if not files:
        raise SystemExit(f"ERROR: No files found in {BUNDLED_DIR}")
    return [(p.name, read_normalized_bytes(p)) for p in files]


def build_zip_bytes(entries: list[tuple[str, bytes]]) -> tuple[bytes, int]:
    raw_total = 0
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, mode="w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        for name, data in entries:
            raw_total += len(data)
            info = zipfile.ZipInfo(filename=name, date_time=FIXED_ZIP_TIME)
            info.create_system = 3  # Unix, consistent across Windows/macOS/Linux
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            zf.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    return buf.getvalue(), raw_total


def check_zip_matches(entries: list[tuple[str, bytes]]) -> tuple[int, int, int]:
    if not OUTPUT_ZIP.is_file():
        raise SystemExit(f"ERROR: {OUTPUT_ZIP} missing. Run python scripts/pack-bundled-apps.py")
    expected = {name: hashlib.sha256(data).hexdigest() for name, data in entries}
    raw_total = sum(len(data) for _, data in entries)
    actual: dict[str, str] = {}
    with zipfile.ZipFile(OUTPUT_ZIP, mode="r") as zf:
        for name in zf.namelist():
            actual[name] = hashlib.sha256(zf.read(name)).hexdigest()
    if actual != expected:
        missing = sorted(set(expected) - set(actual))
        extra = sorted(set(actual) - set(expected))
        changed = sorted(k for k in (set(expected) & set(actual)) if expected[k] != actual[k])
        raise SystemExit(
            f"ERROR: {OUTPUT_ZIP} is out of date "
            f"(missing={len(missing)}, extra={len(extra)}, changed={len(changed)}). "
            "Run python scripts/pack-bundled-apps.py"
        )
    return len(entries), raw_total, OUTPUT_ZIP.stat().st_size


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Verify bundled_assets.zip matches bundled/* contents")
    args = parser.parse_args()

    entries = source_entries()
    if args.check:
        count, raw_total, zip_size = check_zip_matches(entries)
        saved = raw_total - zip_size
        pct = (saved / raw_total * 100.0) if raw_total else 0.0
        print(f"BUNDLED_ZIP_OK: {count} files, {raw_total:,} -> {zip_size:,} B (-{saved:,} B / -{pct:.1f}%)")
        return 0

    data, raw_total = build_zip_bytes(entries)
    OUTPUT_ZIP.write_bytes(data)
    saved = raw_total - len(data)
    pct = (saved / raw_total * 100.0) if raw_total else 0.0
    print(f"Wrote {OUTPUT_ZIP} ({len(entries)} files, {raw_total:,} -> {len(data):,} B, -{saved:,} B / -{pct:.1f}%)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
