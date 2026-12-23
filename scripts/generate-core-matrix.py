#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Generate and validate KideaOS verification_index.json for the 10 curated core apps."""
from __future__ import annotations

import argparse
import hashlib
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
CATALOG_PATH = ROOT / "kidead" / "internal" / "apps" / "bundled" / "catalog.json"
REPORTS_DIR = ROOT / "catalog" / "reports"
OUTPUT_PATH = ROOT / "kidead" / "internal" / "apps" / "bundled" / "verification_index.json"

CORE_APP_IDS = [
    "memos",
    "syncthing",
    "pairdrop",
    "homebox",
    "ntfy",
    "adguard",
    "beszel",
    "pocket-id",
    "caddy",
    "adminer",
]

DIGEST_RE = re.compile(r"^[A-Za-z0-9./_-]+:[\w.-]+@sha256:[0-9a-f]{64}$")


def compose_sha256(compose_yaml: str) -> str:
    return hashlib.sha256(compose_yaml.encode("utf-8")).hexdigest()


def build_index() -> dict:
    catalog_data = json.loads(CATALOG_PATH.read_text(encoding="utf-8"))
    apps = catalog_data.get("apps", [])
    by_id = {a["id"]: a for a in apps}

    missing_core = [cid for cid in CORE_APP_IDS if cid not in by_id]
    if missing_core:
        raise SystemExit(f"ERROR: Core app(s) missing from catalog.json: {missing_core}")

    records: dict[str, dict] = {}
    core_errors: list[str] = []

    for app in sorted(apps, key=lambda item: item["id"]):
        app_id = app["id"]
        is_core = app_id in CORE_APP_IDS
        image = app.get("image", "")
        compose_yaml = app.get("composeYaml", "")
        manifest = compose_sha256(compose_yaml)
        archs = sorted(set(app.get("architectures") or []))

        report_path = REPORTS_DIR / f"{app_id}.json"
        service_readiness = "unverified"
        user_flow_status = "pending-e2e"
        verified_archs: list[str] = []
        scanned_at = ""
        high = 0
        critical = 0
        targets = 0
        response = ""

        if report_path.is_file():
            rep = json.loads(report_path.read_text(encoding="utf-8"))
            rep_manifest = rep.get("manifest", "")
            rep_image = rep.get("image", "")
            rep_ready = bool(rep.get("ready"))
            scan = rep.get("scan") or {}
            high = int(scan.get("HIGH", 0))
            critical = int(scan.get("CRITICAL", 0))
            targets = int(rep.get("targets", 0))
            scanned_at = str(rep.get("scannedAt") or "")
            response = str(rep.get("response") or "")

            if rep_ready and rep_manifest == manifest and rep_image == image:
                service_readiness = "verified-smoke"
                rep_arch = rep.get("arch")
                if isinstance(rep_arch, str) and rep_arch:
                    verified_archs = [rep_arch]
                elif isinstance(rep.get("verifiedArchs"), list):
                    verified_archs = sorted(set(str(x) for x in rep["verifiedArchs"]))
                if rep.get("userFlowVerified") is True and {"amd64", "arm64"}.issubset(set(verified_archs)):
                    user_flow_status = "verified"

        if is_core:
            if not DIGEST_RE.match(image):
                core_errors.append(f"{app_id}: image is not digest-pinned ({image})")
            if not {"amd64", "arm64"}.issubset(set(archs)):
                core_errors.append(f"{app_id}: missing amd64/arm64 architecture support ({archs})")
            if service_readiness != "verified-smoke":
                core_errors.append(f"{app_id}: report missing, not ready, or manifest/image mismatch")
            if critical != 0:
                core_errors.append(f"{app_id}: CRITICAL vulnerability count is {critical} (must be 0)")

        records[app_id] = {
            "coreTier": is_core,
            "templateOrigin": "kidea-curated",
            "serviceReadiness": service_readiness,
            "userFlowStatus": user_flow_status,
            "verifiedArchs": verified_archs,
            "manifestSha256": manifest,
            "scannedAt": scanned_at,
            "high": high,
            "critical": critical,
            "targets": targets,
            "response": response,
        }

    if core_errors:
        raise SystemExit("ERROR: Core 10 validation failed:\n  - " + "\n  - ".join(core_errors))

    return {
        "schemaVersion": 1,
        "coreAppIds": CORE_APP_IDS,
        "apps": records,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Verify verification_index.json is up to date without writing")
    args = parser.parse_args()

    index = build_index()
    rendered = json.dumps(index, indent=2, ensure_ascii=False) + "\n"

    if args.check:
        if not OUTPUT_PATH.is_file():
            print(f"ERROR: {OUTPUT_PATH} does not exist. Run scripts/generate-core-matrix.py", file=sys.stderr)
            return 1
        existing = OUTPUT_PATH.read_text(encoding="utf-8")
        if existing != rendered:
            print(f"ERROR: {OUTPUT_PATH} is out of date. Run scripts/generate-core-matrix.py", file=sys.stderr)
            return 1
        core_smoke = sum(1 for cid in CORE_APP_IDS if index["apps"][cid]["serviceReadiness"] == "verified-smoke")
        print(f"CORE_MATRIX_OK: {len(CORE_APP_IDS)} core apps valid (0 CRITICAL, {core_smoke}/10 smoke-verified, {len(index['apps'])} total indexed)")
        return 0

    OUTPUT_PATH.write_text(rendered, encoding="utf-8", newline="\n")
    print(f"Wrote {OUTPUT_PATH} ({len(CORE_APP_IDS)} core apps, {len(index['apps'])} total indexed)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
