#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Build and stage Tauri v2 externalBin sidecars with the active Rust host target triple."""
from __future__ import annotations

import argparse
import os
import pathlib
import shutil
import stat
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

APP_CONFIG = {
    "imager": {
        "workspace": ROOT / "imager",
        "package": "kidea-imager-writer",
        "bin_name": "kidea-imager-writer",
        "dest_dir": ROOT / "imager" / "src-tauri" / "binaries",
    },
    "desktop": {
        "workspace": ROOT / "desktop",
        "package": "kidea-desktop-ctl",
        "bin_name": "kidea-desktop-ctl",
        "dest_dir": ROOT / "desktop" / "src-tauri" / "binaries",
    },
}


def detect_host_triple() -> str:
    out = subprocess.check_output(["rustc", "-vV"], text=True)
    for line in out.splitlines():
        if line.startswith("host:"):
            triple = line.split(":", 1)[1].strip()
            if triple:
                return triple
    raise RuntimeError("Could not detect Rust host triple from `rustc -vV`")


def stage_one(app: str, target_triple: str) -> None:
    cfg = APP_CONFIG[app]
    workspace: pathlib.Path = cfg["workspace"]
    package: str = cfg["package"]
    bin_name: str = cfg["bin_name"]
    dest_dir: pathlib.Path = cfg["dest_dir"]

    print(f"==> Building {package} (--release) for {target_triple}...")
    subprocess.run(
        ["cargo", "build", "--release", "-p", package],
        cwd=str(workspace),
        check=True,
    )

    ext = ".exe" if "windows" in target_triple else ""
    src = workspace / "target" / "release" / f"{bin_name}{ext}"
    if not src.is_file():
        raise FileNotFoundError(f"Built sidecar binary not found: {src}")

    dest_dir.mkdir(parents=True, exist_ok=True)
    dest = dest_dir / f"{bin_name}-{target_triple}{ext}"
    shutil.copy2(src, dest)
    if os.name != "nt":
        dest.chmod(dest.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)

    size = dest.stat().st_size
    if size < 100_000:
        raise RuntimeError(f"Staged sidecar unexpectedly small ({size} bytes): {dest}")
    print(f"STAGED_SIDECAR_OK: {dest} ({size:,} bytes)")


def main() -> int:
    parser = argparse.ArgumentParser(description="Build and stage Tauri v2 sidecars")
    parser.add_argument(
        "--app",
        choices=("imager", "desktop", "all"),
        default="all",
        help="Which Tauri app sidecar(s) to stage",
    )
    parser.add_argument(
        "--target",
        default="",
        help="Explicit Rust target triple (defaults to active `rustc -vV` host)",
    )
    args = parser.parse_args()
    triple = args.target.strip() or detect_host_triple()
    apps = ("imager", "desktop") if args.app == "all" else (args.app,)
    for app in apps:
        stage_one(app, triple)
    return 0


if __name__ == "__main__":
    sys.exit(main())
