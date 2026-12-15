#!/usr/bin/env python3
"""Add SPDX-License-Identifier: Apache-2.0 headers to project Go and TS/TSX files.

Idempotent and safe:
- Skips generated files, vendored directories, node_modules, build outputs, and iso/.
- Preserves existing line endings (LF or CRLF) and Go //go:build constraints.
- Supports --check for CI/local verification without modifying files.
"""
from __future__ import annotations

import argparse
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
SPDX_TAG = "SPDX-License-Identifier:"
SPDX_LINE = "// SPDX-License-Identifier: Apache-2.0"

EXCLUDED_DIRS = {
    ".git",
    ".venv",
    "__pycache__",
    "dist",
    "dist-linux",
    "iso",
    "kidea-data",
    "kidea-preview-data",
    "node_modules",
    "vendor",
}


def has_excluded_part(path: pathlib.Path) -> bool:
    rel_parts = path.relative_to(ROOT).parts[:-1]
    return any(part in EXCLUDED_DIRS for part in rel_parts)


def collect_targets() -> list[pathlib.Path]:
    targets: list[pathlib.Path] = []
    go_root = ROOT / "kidead"
    if go_root.is_dir():
        for path in go_root.rglob("*.go"):
            if not has_excluded_part(path):
                targets.append(path)

    web_src = ROOT / "web" / "src"
    if web_src.is_dir():
        for ext in ("*.ts", "*.tsx"):
            for path in web_src.rglob(ext):
                if not has_excluded_part(path):
                    targets.append(path)

    vite_cfg = ROOT / "web" / "vite.config.ts"
    if vite_cfg.is_file():
        targets.append(vite_cfg)

    return sorted(set(targets))


def is_generated_file(head_lines: list[str]) -> bool:
    head = "\n".join(head_lines[:10])
    if "Code generated" in head and "DO NOT EDIT" in head:
        return True
    low = head.lower()
    return "@generated" in low or "auto-generated" in low


def has_spdx_header(head_lines: list[str]) -> bool:
    return any(SPDX_TAG in line for line in head_lines[:5])


def build_updated_content(text: str, nl: str) -> str:
    bom = "\ufeff" if text.startswith("\ufeff") else ""
    body = text[len(bom) :]
    first_line = body.splitlines()[0] if body else ""
    if first_line.startswith(("//go:build", "// +build")):
        prefix = f"{SPDX_LINE}{nl}{nl}"
    elif first_line.startswith(("/*", "//")):
        prefix = f"{SPDX_LINE}{nl}"
    else:
        prefix = f"{SPDX_LINE}{nl}{nl}"
    return f"{bom}{prefix}{body}"


def process_files(check_only: bool) -> int:
    targets = collect_targets()
    updated: list[pathlib.Path] = []
    missing: list[pathlib.Path] = []
    skipped_generated = 0
    skipped_existing = 0

    for path in targets:
        raw = path.read_bytes()
        text = raw.decode("utf-8")
        nl = "\r\n" if b"\r\n" in raw else "\n"
        lines = text.lstrip("\ufeff").splitlines()

        if is_generated_file(lines):
            skipped_generated += 1
            continue
        if has_spdx_header(lines):
            skipped_existing += 1
            continue

        if check_only:
            missing.append(path)
            continue

        new_text = build_updated_content(text, nl)
        path.write_bytes(new_text.encode("utf-8"))
        updated.append(path)

    if check_only:
        if missing:
            print(f"Missing {SPDX_LINE} in {len(missing)} file(s):", file=sys.stderr)
            for path in missing:
                print(f"  - {path.relative_to(ROOT).as_posix()}", file=sys.stderr)
            return 1
        print(
            f"SPDX check passed: {skipped_existing} source file(s) covered "
            f"(skipped generated: {skipped_generated})."
        )
        return 0

    print(
        f"Updated: {len(updated)} | Already compliant: {skipped_existing} | "
        f"Skipped generated: {skipped_generated} | Total scanned: {len(targets)}"
    )
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify all non-generated project source files carry an SPDX header without writing.",
    )
    args = parser.parse_args()
    return process_files(check_only=args.check)


if __name__ == "__main__":
    raise SystemExit(main())
