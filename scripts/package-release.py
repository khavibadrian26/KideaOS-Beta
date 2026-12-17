#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Deterministic multi-architecture Linux release packager for KIDEA OS.

Creates kidea-os-linux-<arch>.tar.gz + .sha256 with POSIX permissions (0755/0644),
LF-normalized shell/systemd files, ELF architecture validation, internal SHA256SUMS,
and archive self-verification.
"""
from __future__ import annotations

import argparse
from datetime import datetime, timezone
import gzip
import hashlib
import io
import json
import pathlib
import struct
import sys
import tarfile

EXPECTED_ELF_MACHINE = {
    "amd64": 62,   # EM_X86_64
    "arm64": 183,  # EM_AARCH64
}

REQUIRED_SYSTEMD_UNITS = (
    "kidead.service",
    "kidea-helper.service",
    "kidea-console.service",
)


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(description="Package a KIDEA OS Linux release tarball")
    p.add_argument("--arch", required=True, choices=sorted(EXPECTED_ELF_MACHINE.keys()))
    p.add_argument("--version", required=True)
    p.add_argument("--commit", required=True)
    p.add_argument("--commit-full", required=True)
    p.add_argument("--dirty", required=True, choices=("true", "false"))
    p.add_argument("--built-at", required=True)
    p.add_argument("--kidead", required=True, type=pathlib.Path)
    p.add_argument("--helper", required=True, type=pathlib.Path)
    p.add_argument("--web-dist", required=True, type=pathlib.Path)
    p.add_argument("--systemd-dir", required=True, type=pathlib.Path)
    p.add_argument("--installer", required=True, type=pathlib.Path)
    p.add_argument("--output", required=True, type=pathlib.Path)
    return p.parse_args()


def parse_built_at_epoch(built_at: str) -> int:
    try:
        dt = datetime.fromisoformat(built_at.replace("Z", "+00:00"))
        return max(0, int(dt.astimezone(timezone.utc).timestamp()))
    except ValueError as exc:
        raise ValueError(f"Invalid --built-at ISO8601 timestamp {built_at!r}: {exc}") from exc


def validate_elf_bytes(data: bytes, arch: str, label: str) -> None:
    if len(data) < 20 or data[:4] != b"\x7fELF":
        raise ValueError(f"{label} is not a valid Linux ELF binary")
    # Expect little-endian 64-bit ELF (EI_DATA=1)
    if data[5] != 1:
        raise ValueError(f"{label} must be little-endian ELF (got EI_DATA={data[5]})")
    machine = struct.unpack("<H", data[18:20])[0]
    expected = EXPECTED_ELF_MACHINE[arch]
    if machine != expected:
        raise ValueError(
            f"{label} ELF machine mismatch for linux/{arch}: expected e_machine={expected}, got {machine}"
        )


def normalize_lf(raw: bytes) -> bytes:
    return raw.replace(b"\r\n", b"\n")


def add_dir_entry(tar: tarfile.TarFile, arcname: str, mtime: int) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.type = tarfile.DIRTYPE
    info.mode = 0o755
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = mtime
    tar.addfile(info)


def add_file_entry(tar: tarfile.TarFile, arcname: str, data: bytes, mode: int, mtime: int) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.type = tarfile.REGTYPE
    info.mode = mode
    info.size = len(data)
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = mtime
    tar.addfile(info, io.BytesIO(data))


def verify_archive(output_path: pathlib.Path, arch: str) -> tuple[int, str]:
    required_exec = {
        "kidea-os/kidead",
        "kidea-os/kidea-helper",
        "kidea-os/install-kidea.sh",
    }
    required_files = required_exec | {
        "kidea-os/VERSION",
        "kidea-os/systemd/kidead.service",
        "kidea-os/systemd/kidea-helper.service",
        "kidea-os/systemd/kidea-console.service",
        "kidea-os/web/index.html",
        "kidea-os/manifest.json",
        "kidea-os/SHA256SUMS",
    }

    contents: dict[str, bytes] = {}
    with tarfile.open(output_path, "r:gz") as tar:
        members = tar.getmembers()
        member_map = {m.name: m for m in members}
        missing = sorted(required_files - set(member_map.keys()))
        if missing:
            raise ValueError(f"Tarball verification failed; missing members: {missing}")

        for exe in sorted(required_exec):
            mode = member_map[exe].mode & 0o777
            if mode != 0o755:
                raise ValueError(f"Tarball member {exe} expected mode 0755, got {oct(mode)}")

        for m in members:
            if m.isfile():
                extracted = tar.extractfile(m)
                if extracted is None:
                    raise ValueError(f"Failed to read tarball member {m.name}")
                contents[m.name] = extracted.read()

    validate_elf_bytes(contents["kidea-os/kidead"], arch, "archived kidead")
    validate_elf_bytes(contents["kidea-os/kidea-helper"], arch, "archived kidea-helper")

    sums_text = contents["kidea-os/SHA256SUMS"].decode("utf-8")
    checked = 0
    for line in sums_text.splitlines():
        if not line.strip():
            continue
        expected_sha, rel_path = line.split("  ", 1)
        member_name = f"kidea-os/{rel_path}"
        if member_name not in contents:
            raise ValueError(f"SHA256SUMS references missing file {member_name}")
        actual_sha = hashlib.sha256(contents[member_name]).hexdigest()
        if actual_sha != expected_sha:
            raise ValueError(f"SHA256SUMS mismatch for {member_name}: {actual_sha} != {expected_sha}")
        checked += 1

    if checked == 0:
        raise ValueError("SHA256SUMS inside archive is empty")

    archive_sha = hashlib.sha256(output_path.read_bytes()).hexdigest()
    return checked, archive_sha


def package_release(args: argparse.Namespace) -> None:
    for p in (args.kidead, args.helper, args.installer):
        if not p.is_file():
            raise FileNotFoundError(f"Required input file not found: {p}")
    if not args.web_dist.is_dir() or not (args.web_dist / "index.html").is_file():
        raise FileNotFoundError(f"Invalid --web-dist directory (missing index.html): {args.web_dist}")
    for unit in REQUIRED_SYSTEMD_UNITS:
        if not (args.systemd_dir / unit).is_file():
            raise FileNotFoundError(f"Missing systemd unit in {args.systemd_dir}: {unit}")

    mtime = parse_built_at_epoch(args.built_at)

    kidead_bytes = args.kidead.read_bytes()
    helper_bytes = args.helper.read_bytes()
    validate_elf_bytes(kidead_bytes, args.arch, str(args.kidead))
    validate_elf_bytes(helper_bytes, args.arch, str(args.helper))

    # Map relative path under kidea-os/ -> (bytes, mode)
    file_entries: dict[str, tuple[bytes, int]] = {
        "VERSION": (f"{args.version.strip()}\n".encode("utf-8"), 0o644),
        "kidead": (kidead_bytes, 0o755),
        "kidea-helper": (helper_bytes, 0o755),
        "install-kidea.sh": (normalize_lf(args.installer.read_bytes()), 0o755),
    }

    for unit in REQUIRED_SYSTEMD_UNITS:
        unit_bytes = normalize_lf((args.systemd_dir / unit).read_bytes())
        file_entries[f"systemd/{unit}"] = (unit_bytes, 0o644)

    for src in sorted(args.web_dist.rglob("*")):
        if src.is_file():
            rel_web = src.relative_to(args.web_dist).as_posix()
            file_entries[f"web/{rel_web}"] = (src.read_bytes(), 0o644)

    manifest_records = []
    for rel_path in sorted(file_entries.keys()):
        data, _mode = file_entries[rel_path]
        manifest_records.append(
            {
                "path": rel_path,
                "sizeBytes": len(data),
                "sha256": hashlib.sha256(data).hexdigest(),
            }
        )

    manifest_obj = {
        "product": "KIDEA OS",
        "version": args.version,
        "commit": args.commit,
        "commitFull": args.commit_full,
        "dirty": args.dirty == "true",
        "builtAt": args.built_at,
        "target": f"linux/{args.arch}",
        "artifacts": manifest_records,
    }
    manifest_bytes = (json.dumps(manifest_obj, indent=2) + "\n").encode("utf-8")
    file_entries["manifest.json"] = (manifest_bytes, 0o644)

    sum_lines = []
    for rel_path in sorted(file_entries.keys()):
        data, _mode = file_entries[rel_path]
        sum_lines.append(f"{hashlib.sha256(data).hexdigest()}  {rel_path}")
    sums_bytes = ("\n".join(sum_lines) + "\n").encode("utf-8")
    file_entries["SHA256SUMS"] = (sums_bytes, 0o644)

    dir_paths = {"kidea-os"}
    for rel_path in file_entries.keys():
        parts = pathlib.PurePosixPath(rel_path).parts[:-1]
        cur = "kidea-os"
        for part in parts:
            cur = f"{cur}/{part}"
            dir_paths.add(cur)

    args.output.parent.mkdir(parents=True, exist_ok=True)
    tmp_output = args.output.with_name(f".{args.output.name}.tmp")
    with open(tmp_output, "wb") as raw_out:
        with gzip.GzipFile(filename="", mode="wb", fileobj=raw_out, mtime=mtime) as gz:
            with tarfile.open(fileobj=gz, mode="w") as tar:
                for d in sorted(dir_paths):
                    add_dir_entry(tar, d, mtime)
                for rel_path in sorted(file_entries.keys()):
                    data, mode = file_entries[rel_path]
                    add_file_entry(tar, f"kidea-os/{rel_path}", data, mode, mtime)
    tmp_output.replace(args.output)

    checked, archive_sha = verify_archive(args.output, args.arch)
    sha_file = pathlib.Path(f"{args.output}.sha256")
    sha_file.write_text(f"{archive_sha}  {args.output.name}\n", encoding="utf-8", newline="\n")
    print(f"==> Packaged {args.output.name} (linux/{args.arch}, {checked} verified files, sha256={archive_sha[:12]}...)")


def main() -> int:
    try:
        args = parse_args()
        package_release(args)
        return 0
    except Exception as exc:
        print(f"package-release error: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
