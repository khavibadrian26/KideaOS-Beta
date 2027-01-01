#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Verify KideaOS public-release readiness invariants and synchronize versions."""

from __future__ import annotations

import argparse
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

SEMVER_FULL_RE = re.compile(r"^(\d+\.\d+\.\d+)(?:-[0-9A-Za-z.-]+)?$")
SEMVER_NUMERIC_RE = re.compile(r"^\d+\.\d+\.\d+$")

TAURI_JSON_FILES = [
    "imager/src-tauri/tauri.conf.json",
    "desktop/src-tauri/tauri.conf.json",
    "imager/ui/package.json",
    "desktop/ui/package.json",
]

CARGO_TOML_FILES = [
    "imager/Cargo.toml",
    "desktop/Cargo.toml",
    "imager/src-tauri/Cargo.toml",
    "desktop/src-tauri/Cargo.toml",
]

INSTALLERS_AND_BUILDERS = [
    "scripts/install-kidea.sh",
    "iso/install-debian.sh",
    "images/arm64/rpi/build-rpi-image.sh",
    "images/arm64/rk3588/build-rk3588-image.sh",
    "images/vm/build-vm-image.sh",
]

REQUIRED_BOOT1_MARKERS = [
    "/var/lib/kidea/apps",
    "/var/lib/kidea/system-updates",
    "/mnt/kidea-usb",
    "/mnt/kidea-pool",
    "/etc/exports.d",
    "VERSION=",
]

REQUIRED_OS_PACKAGES = [
    "nfs-kernel-server",
    "mdadm",
    "btrfs-progs",
    "smartmontools",
    "restic",
    "rclone",
]


def read_text(rel: str) -> str:
    return (ROOT / rel).read_text(encoding="utf-8")


def write_text_lf(rel: str, content: str) -> None:
    p = ROOT / rel
    with p.open("w", encoding="utf-8", newline="\n") as fh:
        fh.write(content.replace("\r\n", "\n"))


def parse_cargo_version(text: str) -> str | None:
    m = re.search(r'(?m)^version\s*=\s*"([^"]+)"', text)
    return m.group(1) if m else None


def replace_cargo_version(text: str, new_ver: str) -> str:
    updated, count = re.subn(
        r'(?m)^(version\s*=\s*")([^"]+)(")',
        rf'\g<1>{new_ver}\g<3>',
        text,
        count=1,
    )
    if count != 1:
        raise ValueError("unable to locate version field in Cargo.toml")
    return updated


def set_version(full_ver: str) -> None:
    m = SEMVER_FULL_RE.match(full_ver.strip())
    if not m:
        raise SystemExit(
            f"ERROR: versi tidak valid {full_ver!r}; gunakan format X.Y.Z atau X.Y.Z-beta.1"
        )
    full = full_ver.strip()
    base = m.group(1)

    write_text_lf("VERSION", full + "\n")

    web_pkg = json.loads(read_text("web/package.json"))
    web_pkg["version"] = full
    write_text_lf("web/package.json", json.dumps(web_pkg, indent=2) + "\n")

    for rel in TAURI_JSON_FILES:
        data = json.loads(read_text(rel))
        data["version"] = base
        write_text_lf(rel, json.dumps(data, indent=2) + "\n")

    for rel in CARGO_TOML_FILES:
        write_text_lf(rel, replace_cargo_version(read_text(rel), base))

    print(f"Updated VERSION & web/package.json -> {full}, Tauri/Cargo/UI -> {base}")


def check_readiness() -> int:
    errors: list[str] = []

    # 1. Version parity + WiX 3-part numeric semver
    ver_raw = read_text("VERSION").strip()
    m = SEMVER_FULL_RE.match(ver_raw)
    if not m:
        errors.append(f"VERSION tidak sesuai format semver: {ver_raw!r}")
        base_ver = ""
    else:
        base_ver = m.group(1)

    web_ver = str(json.loads(read_text("web/package.json")).get("version", ""))
    if web_ver not in {ver_raw, base_ver}:
        errors.append(f"web/package.json version={web_ver!r} tidak cocok dengan VERSION={ver_raw!r}")

    for rel in TAURI_JSON_FILES:
        v = str(json.loads(read_text(rel)).get("version", ""))
        if not SEMVER_NUMERIC_RE.match(v):
            errors.append(f"{rel} version={v!r} harus X.Y.Z numerik (syarat WiX MSI)")
        elif base_ver and v != base_ver:
            errors.append(f"{rel} version={v!r} tidak cocok dengan basis VERSION ({base_ver!r})")

    for rel in CARGO_TOML_FILES:
        v = parse_cargo_version(read_text(rel)) or ""
        if not SEMVER_NUMERIC_RE.match(v):
            errors.append(f"{rel} version={v!r} harus X.Y.Z numerik")
        elif base_ver and v != base_ver:
            errors.append(f"{rel} version={v!r} tidak cocok dengan basis VERSION ({base_ver!r})")

    # 2. Systemd ProtectSystem=strict boot-1 directories, /etc/kidea-release & OS package parity
    for rel in INSTALLERS_AND_BUILDERS:
        txt = read_text(rel)
        for marker in REQUIRED_BOOT1_MARKERS:
            if marker not in txt:
                errors.append(f"{rel} belum mencantumkan {marker!r} untuk ProtectSystem=strict / kidea-release")

    kidead_unit = read_text("iso/kidead.service")
    if "-/mnt/kidea-pool" not in kidead_unit:
        errors.append("iso/kidead.service belum mencantumkan -/mnt/kidea-pool pada ReadWritePaths")

    for rel in ("iso/preseed.cfg", "scripts/install-kidea.sh"):
        txt = read_text(rel)
        for pkg in REQUIRED_OS_PACKAGES:
            if pkg not in txt:
                errors.append(f"{rel} belum mencantumkan paket OS {pkg!r}")

    # 3. Full-server backup & restore completeness
    recovery_go = read_text("kidead/internal/backup/recovery.go")
    for cfg in ("shares.json", "settings.json", "ai_config.json", "fleet.json", "notifications.json", "remote.json"):
        if f'"{cfg}"' not in recovery_go:
            errors.append(f"kidead/internal/backup/recovery.go belum menyertakan {cfg!r} pada systemStateConfigFiles")

    # 4. Zero-secret diagnostic support bundle
    bundle_path = ROOT / "kidead/support_bundle.go"
    if not bundle_path.is_file():
        errors.append("kidead/support_bundle.go tidak ditemukan")
    else:
        btxt = bundle_path.read_text(encoding="utf-8")
        if "func ScrubDiagnosticText(" not in btxt or "func newSupportBundleHandler(" not in btxt:
            errors.append("kidead/support_bundle.go tidak lengkap (ScrubDiagnosticText / newSupportBundleHandler)")
    if "/api/system/support-bundle" not in read_text("kidead/main.go"):
        errors.append("kidead/main.go belum mendaftarkan endpoint /api/system/support-bundle")

    # 5. CI release workflow triggers (avoid push.tags + push.paths trap)
    for wf in (".github/workflows/imager.yml", ".github/workflows/desktop.yml"):
        wtxt = read_text(wf)
        if re.search(r"(?m)^\s+tags:\s*$", wtxt):
            errors.append(f"{wf} masih memakai push.tags bersama push.paths (gagal terpicu saat tag rilis)")
        if "types: [published]" not in wtxt:
            errors.append(f"{wf} belum memakai trigger release: types: [published]")
        if "concurrency:" not in wtxt:
            errors.append(f"{wf} belum memiliki konfigurasi concurrency")
        if "ref: ${{ github.event.release.tag_name || inputs.release_tag || '' }}" not in wtxt:
            errors.append(f"{wf} belum melakukan checkout ref tag rilis pada actions/checkout@v4")

    if errors:
        print("RELEASE READINESS CHECK FAILED:", file=sys.stderr)
        for item in errors:
            print(f"  - {item}", file=sys.stderr)
        return 1

    print(
        f"RELEASE READINESS OK (VERSION={ver_raw}, Tauri/Cargo={base_ver}, "
        f"5 installers/builders, full-state backup, scrubbed support bundle, CI release workflows)"
    )
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="KideaOS release readiness validator")
    parser.add_argument("--check", action="store_true", help="Validate all release invariants (default)")
    parser.add_argument("--set-version", metavar="VERSION", help="Synchronize VERSION, web, Tauri & Cargo versions")
    args = parser.parse_args()

    if args.set_version:
        set_version(args.set_version)
    return check_readiness()


if __name__ == "__main__":
    raise SystemExit(main())
