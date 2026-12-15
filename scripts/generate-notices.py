#!/usr/bin/env python3
"""Generate THIRD_PARTY_NOTICES.md from go.mod/go list, web/package-lock.json,
wallpaperStore.ts, catalog/sources.json, and external iso/tools metadata.
"""
from __future__ import annotations

import json
import pathlib
import re
import subprocess

ROOT = pathlib.Path(__file__).resolve().parent.parent

PERMISSIVE_APACHE2_COMPAT = {
    "MIT",
    "MIT-0",
    "APACHE-2.0",
    "MIT AND APACHE-2.0",
    "BSD-3-CLAUSE",
    "BSD-2-CLAUSE",
    "ISC",
    "0BSD",
    "CC0-1.0",
    "BLUEOAK-1.0.0",
}


def detect_go_license(mod_dir: str | None) -> tuple[str, str]:
    if not mod_dir:
        return "TIDAK PASTI", "Modul tidak terunduh di cache Go lokal"
    p = pathlib.Path(mod_dir)
    if not p.exists():
        return "TIDAK PASTI", "Direktori modul tidak tersedia"

    has_notice = any(
        c.is_file() and c.name.lower().startswith("notice") for c in p.iterdir()
    )

    for candidate in sorted(p.iterdir()):
        name_l = candidate.name.lower()
        if not ("licen" in name_l or "copying" in name_l or "unlicen" in name_l):
            continue
        if not candidate.is_file():
            continue
        text = candidate.read_text(encoding="utf-8", errors="ignore")
        low = text.lower()
        evidence = f"{candidate.name} + NOTICE" if has_notice else candidate.name

        if "mit no attribution" in low:
            return "MIT-0", evidence
        if "cc0 1.0 universal" in low or "creative commons zero" in low:
            return "CC0-1.0", evidence
        if "gnu affero general public license" in low:
            return "AGPL-3.0+", evidence
        if "gnu lesser general public license" in low:
            return "LGPL", evidence
        if "gnu general public license" in low:
            return "GPL", evidence

        has_mit = (
            "permission is hereby granted, free of charge" in low
            or "mit license" in low
        )
        has_apache = "apache license" in low and "2.0" in low
        has_bsd3 = (
            "redistribution and use in source and binary forms" in low
            and "neither the name" in low
        )
        has_bsd2 = (
            "redistribution and use in source and binary forms" in low
            and "neither the name" not in low
        )
        has_isc = (
            "permission to use, copy, modify, and/or distribute this software" in low
        )
        has_mpl2 = "mozilla public license" in low and "2.0" in low

        if has_mit and has_apache:
            return "MIT AND Apache-2.0", evidence
        if has_apache:
            return "Apache-2.0", evidence
        if has_mit:
            return "MIT", evidence
        if has_bsd3:
            return "BSD-3-Clause", evidence
        if has_bsd2:
            return "BSD-2-Clause", evidence
        if has_isc:
            return "ISC", evidence
        if has_mpl2:
            return "MPL-2.0", evidence
        return "TIDAK PASTI", evidence

    return "TIDAK PASTI", "File LICENSE tidak ditemukan"


def assess_apache2_compat(lic: str, scope: str = "") -> tuple[str, str]:
    norm = lic.strip().upper()
    if norm in PERMISSIVE_APACHE2_COMPAT:
        return "compatible", "Kompatibel"
    if norm == "OFL-1.1":
        return (
            "compatible_note",
            "Kompatibel (Catatan: lisensi font; boleh dibundel sebagai web font, tidak boleh menjual font terpisah)",
        )
    if norm == "MPL-2.0":
        tag = f"{scope}/build-time" if scope else "weak copyleft per-berkas"
        return (
            "compatible_note",
            f"Kompatibel (Catatan: weak copyleft per-berkas; {tag})",
        )
    if norm == "CC-BY-4.0":
        tag = f"{scope}/data build-time" if scope else "data"
        return (
            "compatible_note",
            f"Kompatibel (Catatan: wajib atribusi; {tag})",
        )
    if any(k in norm for k in ("AGPL", "GPL", "LGPL")):
        return "incompatible", "TIDAK KOMPATIBEL / perlu tinjauan"
    return "uncertain", "TIDAK PASTI (perlu verifikasi manual)"


def load_go_modules() -> list[dict]:
    raw = subprocess.check_output(
        ["go", "list", "-m", "-json", "all"],
        cwd=ROOT / "kidead",
        text=True,
        encoding="utf-8",
    )
    dec = json.JSONDecoder()
    idx = 0
    rows: list[dict] = []
    while idx < len(raw):
        while idx < len(raw) and raw[idx].isspace():
            idx += 1
        if idx >= len(raw):
            break
        obj, idx = dec.raw_decode(raw, idx)
        if obj.get("Main"):
            continue
        lic, evidence = detect_go_license(obj.get("Dir"))
        compat_kind, compat_label = assess_apache2_compat(lic, scope="Go module")
        rows.append(
            {
                "path": obj.get("Path", ""),
                "version": obj.get("Version") or "-",
                "indirect": bool(obj.get("Indirect", False)),
                "license": lic,
                "evidence": evidence,
                "compat_kind": compat_kind,
                "compat_label": compat_label,
            }
        )
    return sorted(rows, key=lambda r: (r["indirect"], r["path"]))


def load_npm_packages() -> tuple[dict[str, str], list[dict]]:
    pkg_json = json.loads((ROOT / "web" / "package.json").read_text(encoding="utf-8"))
    direct: dict[str, str] = {}
    for sec in ("dependencies", "devDependencies"):
        for k in (pkg_json.get(sec) or {}).keys():
            direct[k] = sec

    lock = json.loads((ROOT / "web" / "package-lock.json").read_text(encoding="utf-8"))
    rows: list[dict] = []
    for key, info in (lock.get("packages") or {}).items():
        if not key or not key.startswith("node_modules/"):
            continue
        name = key.split("node_modules/")[-1]
        lic = info.get("license")
        if isinstance(lic, list):
            lic_str = ", ".join(str(x) for x in lic) or "TIDAK PASTI"
        elif isinstance(lic, dict):
            lic_str = str(lic.get("type") or "TIDAK PASTI")
        elif isinstance(lic, str) and lic.strip():
            lic_str = lic.strip()
        else:
            lic_str = "TIDAK PASTI"
        scope = direct.get(name, "dev/transitive" if info.get("dev") else "runtime/transitive")
        compat_kind, compat_label = assess_apache2_compat(lic_str, scope=scope)
        rows.append(
            {
                "name": name,
                "version": info.get("version") or "-",
                "license": lic_str,
                "scope": scope,
                "compat_kind": compat_kind,
                "compat_label": compat_label,
            }
        )
    rows.sort(key=lambda r: (r["scope"] not in ("dependencies", "devDependencies"), r["name"]))
    return direct, rows


def load_wallpapers() -> list[dict]:
    src = (ROOT / "web" / "src" / "utils" / "wallpaperStore.ts").read_text(encoding="utf-8")
    pattern = re.compile(
        r"id:\s*'([^']+)'.*?name:\s*'([^']+)'.*?src:\s*'([^']+)'.*?author:\s*'([^']+)'.*?sourceUrl:\s*(?:\n\s*)?'([^']+)'",
        re.S,
    )
    items = []
    for m in pattern.finditer(src):
        items.append(
            {
                "id": m.group(1),
                "name": m.group(2),
                "src": m.group(3),
                "author": m.group(4),
                "sourceUrl": m.group(5),
            }
        )
    return items


def load_catalog_logos() -> list[dict]:
    sources_path = ROOT / "catalog" / "sources.json"
    if not sources_path.exists():
        return []
    data = json.loads(sources_path.read_text(encoding="utf-8"))
    out = []
    for app_id in sorted(data):
        entry = data[app_id] or {}
        out.append(
            {
                "id": app_id,
                "website": entry.get("website") or "-",
                "logo": entry.get("logo") or "-",
                "release": entry.get("release") or "-",
            }
        )
    return out


def summarize_compat(rows: list[dict]) -> dict[str, int]:
    counts = {"compatible": 0, "compatible_note": 0, "incompatible": 0, "uncertain": 0}
    for row in rows:
        counts[row["compat_kind"]] = counts.get(row["compat_kind"], 0) + 1
    return counts


def build_markdown() -> str:
    go_mods = load_go_modules()
    _, npm_pkgs = load_npm_packages()
    wallpapers = load_wallpapers()
    logos = load_catalog_logos()

    npm_direct = [p for p in npm_pkgs if p["scope"] in ("dependencies", "devDependencies")]
    npm_uncertain = sum(1 for p in npm_pkgs if p["license"] == "TIDAK PASTI")
    go_uncertain = sum(1 for m in go_mods if m["license"] == "TIDAK PASTI")

    go_compat = summarize_compat(go_mods)
    npm_compat = summarize_compat(npm_pkgs)

    npm_lic_summary: dict[str, int] = {}
    for p in npm_pkgs:
        npm_lic_summary[p["license"]] = npm_lic_summary.get(p["license"], 0) + 1

    lines: list[str] = [
        "# THIRD-PARTY NOTICES — KIDEA OS",
        "",
        "Dokumen ini dihasilkan otomatis oleh `scripts/generate-notices.py` sebagai inventaris komponen pihak ketiga beserta status **kompatibilitasnya terhadap lisensi proyek Apache-2.0** (Hak Cipta © 2026 Mhd. Khavi Badrian).",
        "Modul atau paket yang lisensinya belum dapat diverifikasi dari berkas lisensi lokal/lockfile ditandai secara eksplisit sebagai **`TIDAK PASTI`**.",
        "",
        "## Ringkasan Kompatibilitas Apache-2.0",
        "",
        "| Lapisan Dependensi | Total | Kompatibel Penuh | Kompatibel (Dengan Catatan) | TIDAK KOMPATIBEL | TIDAK PASTI |",
        "|---|---:|---:|---:|---:|---:|",
        f"| Backend Go (`kidead/`) | {len(go_mods)} | {go_compat['compatible']} | {go_compat['compatible_note']} | {go_compat['incompatible']} | {go_compat['uncertain']} |",
        f"| Frontend npm (`web/`) | {len(npm_pkgs)} | {npm_compat['compatible']} | {npm_compat['compatible_note']} | {npm_compat['incompatible']} | {npm_compat['uncertain']} |",
        "",
        "> **Catatan Upstream `NOTICE`:** Modul Go berlisensi Apache-2.0 (`github.com/tetratelabs/wazero` — Copyright 2020-2023 wazero authors, dan `gopkg.in/yaml.v3` — Copyright 2011-2016 Canonical Ltd.) membawa berkas `NOTICE` upstream yang wajib dipertahankan pemberitahuannya saat redistribusi biner/sumber sesuai Klausul 4(d) Apache-2.0.",
        "",
        "---",
        "",
        "## 1. Dependensi Backend Go (`kidead/go.mod` & `go list -m all`)",
        "",
        f"Total modul terdeteksi oleh `go list -m all`: **{len(go_mods)}** (`{go_uncertain}` berstatus `TIDAK PASTI`).",
        "",
        "| Modul Go | Versi | Status `go.mod` | Lisensi | Kompatibilitas Apache-2.0 | Sumber Verifikasi |",
        "|---|---|---|---|---|---|",
    ]
    for m in go_mods:
        kind = "indirect / transitif" if m["indirect"] else "direct"
        lines.append(
            f"| `{m['path']}` | `{m['version']}` | {kind} | **{m['license']}** | {m['compat_label']} | `{m['evidence']}` |"
        )

    lines.extend(
        [
            "",
            "---",
            "",
            "## 2. Dependensi Frontend npm (`web/package.json` & `web/package-lock.json`)",
            "",
            f"- Total paket npm di `web/package-lock.json`: **{len(npm_pkgs)}** (`{npm_uncertain}` berstatus `TIDAK PASTI`).",
            "- Ringkasan distribusi lisensi npm: "
            + ", ".join(
                f"`{k}` ({v})"
                for k, v in sorted(npm_lic_summary.items(), key=lambda x: (-x[1], x[0]))
            ),
            "",
            "### 2.1 Dependensi Langsung (`dependencies` & `devDependencies`)",
            "",
            "| Paket npm | Versi Terkunci | Kategori | Lisensi SPDX | Kompatibilitas Apache-2.0 |",
            "|---|---|---|---|---|",
        ]
    )
    for p in npm_direct:
        lines.append(
            f"| `{p['name']}` | `{p['version']}` | {p['scope']} | **{p['license']}** | {p['compat_label']} |"
        )

    lines.extend(
        [
            "",
            "### 2.2 Seluruh Paket npm Terkunci (`web/package-lock.json`)",
            "",
            "<details>",
            f"<summary>Lihat daftar lengkap {len(npm_pkgs)} paket npm beserta lisensi dan kompatibilitas Apache-2.0</summary>",
            "",
            "| Paket npm | Versi | Lingkup | Lisensi SPDX | Kompatibilitas Apache-2.0 |",
            "|---|---|---|---|---|",
        ]
    )
    for p in npm_pkgs:
        lines.append(
            f"| `{p['name']}` | `{p['version']}` | {p['scope']} | {p['license']} | {p['compat_label']} |"
        )
    lines.extend(["", "</details>", "", "---", ""])

    lines.extend(
        [
            "## 3. Wallpaper Bawaan (`web/public/wallpapers/`)",
            "",
            "Seluruh foto wallpaper bawaan berasal dari Pexels dan disimpan lokal agar berfungsi offline (referensi: `web/src/utils/wallpaperStore.ts`, lisensi: https://www.pexels.com/license/).",
            "",
            "| Nama Preset | Berkas Lokal | Pembuat | Sumber | Lisensi |",
            "|---|---|---|---|---|",
        ]
    )
    for w in wallpapers:
        lines.append(
            f"| {w['name']} | `{w['src']}` | {w['author']} | {w['sourceUrl']} | Pexels License |"
        )

    lines.extend(
        [
            "",
            "---",
            "",
            "## 4. Risiko Merek Dagang & Logo Katalog Aplikasi (`kidead/internal/apps/bundled/*`)",
            "",
            "> **Peringatan Risiko Merek Dagang (Trademark & Brand Assets):**",
            "> Direktori `kidead/internal/apps/bundled/` meng-embed ikon/logo resmi aplikasi pihak ketiga ke dalam binary `kidead` via `//go:embed bundled/*` (`kidead/internal/apps/bundled.go`).",
            "> Logo dan nama produk umumnya dilindungi hak merek dagang (*trademark*) masing-masing pemilik proyek/perusahaan dan **tidak otomatis tercakup** oleh lisensi Apache-2.0 maupun lisensi kode aplikasi terkait. Analisis risiko dan opsi penanganannya didokumentasikan di `docs/logo-policy.md` serta `TRADEMARKS.md` Bagian 3.",
            "",
            f"Total entri sumber logo di `catalog/sources.json`: **{len(logos)}** aplikasi.",
            "",
            "<details>",
            f"<summary>Lihat daftar {len(logos)} aplikasi katalog dan URL sumber logo resminya</summary>",
            "",
            "| App ID | Situs Resmi | URL Sumber Logo | Rujukan Rilis |",
            "|---|---|---|---|",
        ]
    )
    for item in logos:
        lines.append(
            f"| `{item['id']}` | {item['website']} | {item['logo']} | {item['release']} |"
        )
    lines.extend(["", "</details>", "", "---", ""])

    lines.extend(
        [
            "## 5. Alat Build Eksternal & Basis ISO (Tidak Di-commit ke Git)",
            "",
            "Alat berikut dipakai secara lokal saat membangun dan menguji ISO Debian (lihat `iso/tools/README.md` serta catatan teknis kewajiban distribusi di `docs/distribution-notes.md`), dan sengaja dikecualikan dari repositori Git:",
            "",
            "| Komponen | Versi Terpasang Lokal | Lisensi | Catatan Kepatuhan |",
            "|---|---|---|---|",
            "| **Debian 13.8.0 amd64 netinst ISO** | `13.8.0` | Debian Free Software Guidelines (GPL, LGPL, MIT, BSD, dll.) | Jika ISO turunan didistribusikan ke publik, kewajiban *Corresponding Source* paket GPL/LGPL Debian berlaku (lihat `docs/distribution-notes.md`). |",
            "| **QEMU** (`iso/tools/qemu/`) | `11.1.93` | GPL-2.0-or-later / LGPL (lihat `iso/tools/qemu/COPYING`) | Hanya alat uji lokal; jangan dibundel ke produk komersial tertutup tanpa kepatuhan GPL/LGPL. |",
            "| **xorriso** (`iso/tools/usr/bin/xorriso.exe`) | `1.5.8.2-1` (MSYS2) | **GPL-3.0-or-later** | Hanya alat build ISO; jangan didistribusikan ulang tanpa sumber padanan GPLv3. |",
            "| **7-Zip** (`iso/tools/7zip/`) | `26.06` | GNU LGPL + pembatasan kode unRAR | Alat bantu ekstraksi lokal di Windows. |",
            "",
        ]
    )
    return "\n".join(lines)


def main() -> None:
    out = ROOT / "THIRD_PARTY_NOTICES.md"
    out.write_text(build_markdown(), encoding="utf-8", newline="\n")
    print(f"Wrote {out}")


if __name__ == "__main__":
    main()
