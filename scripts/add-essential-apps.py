# SPDX-License-Identifier: Apache-2.0
"""Additively resolve, verify, and bundle 25 essential self-hosted apps into KideaOS."""

from __future__ import annotations

import concurrent.futures
import hashlib
import html.parser
import json
import re
import sys
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parent.parent
BUNDLED_DIR = ROOT / "kidead" / "internal" / "apps" / "bundled"
CATALOG_PATH = BUNDLED_DIR / "catalog.json"
SOURCES_PATH = ROOT / "catalog" / "sources.json"

STABLE_TAG_RE = re.compile(r"^v?\d+(?:\.\d+)+(-[a-z0-9]+)?$")
FULL_IMAGE_RE = re.compile(r"^[^:]+:v?[0-9]+(\.[0-9]+)+(-[a-z0-9]+)?@sha256:[0-9a-f]{64}$")
UNSTABLE_RE = re.compile(r"alpha|beta|rc|nightly|dev|canary|snapshot|test|dirty|pr-", re.I)

COMMON_SERVICE_TAIL = """    restart: unless-stopped
    security_opt:
      - no-new-privileges:true
    pids_limit: {pids_limit}
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
"""

SVG_DANGEROUS_RE = re.compile(
    br"<(?:script|foreignObject|iframe|image|!entity)|\son\w+=|(?:href|src)=[\"'](?!#)|@import|url\(\s*[^#]|javascript:",
    re.I,
)


class LinkIconParser(html.parser.HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.urls: list[str] = []

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        if tag.lower() != "link":
            return
        attr_map = {k.lower(): (v or "") for k, v in attrs}
        rel = attr_map.get("rel", "").lower()
        href = attr_map.get("href", "").strip()
        if "icon" in rel and href:
            self.urls.append(href)


def http_get(url: str, headers: dict[str, str] | None = None, limit: int = 4_000_000, timeout: int = 20) -> tuple[bytes, str, Any]:
    req = urllib.request.Request(
        url,
        headers={"User-Agent": "KideaCatalog/1.0 (+https://github.com/khavibadrian26/KideaOS-Beta)", **(headers or {})},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.read(limit), resp.url, resp.headers


def http_json(url: str, headers: dict[str, str] | None = None) -> Any:
    raw, _, _ = http_get(url, headers=headers)
    return json.loads(raw.decode("utf-8"))


def normalize_tag_candidate(raw_tag: str) -> list[str]:
    clean = urllib.parse.unquote(raw_tag.strip())
    if "/" in clean:
        clean = clean.rsplit("/", 1)[-1]
    clean = re.sub(r"^version[-_]", "", clean, flags=re.I)
    if not clean or UNSTABLE_RE.search(clean):
        return []
    out: list[str] = []
    for cand in (clean, clean.lstrip("v"), "v" + clean.lstrip("v")):
        if STABLE_TAG_RE.match(cand) and cand not in out:
            out.append(cand)
    return out


def semver_sort_key(tag: str) -> tuple[tuple[int, ...], int, int]:
    base, _, suffix = tag.lstrip("v").partition("-")
    nums = tuple(int(p) for p in base.split(".") if p.isdigit())
    # Prefer plain semver over suffixed, else alpine/apache over obscure suffixes
    no_suffix = 1 if not suffix else 0
    pref_suffix = 1 if suffix in ("alpine", "apache", "lts") else 0
    return (nums, no_suffix, pref_suffix)


def latest_github_release(gh_repo: str) -> tuple[str, str]:
    if not gh_repo:
        return "", ""
    # Try GitHub API first, fall back to redirect inspection
    api_url = f"https://api.github.com/repos/{gh_repo}/releases/latest"
    try:
        doc = http_json(api_url, headers={"Accept": "application/vnd.github+json"})
        tag = str(doc.get("tag_name") or "").strip()
        html_url = str(doc.get("html_url") or f"https://github.com/{gh_repo}/releases/tag/{tag}")
        if tag:
            return tag, html_url
    except Exception:
        pass
    try:
        _, final_url, _ = http_get(f"https://github.com/{gh_repo}/releases/latest", limit=65536)
        if "/tag/" in final_url:
            tag = urllib.parse.unquote(final_url.split("/tag/")[-1])
            return tag, final_url
    except Exception:
        pass
    return "", f"https://github.com/{gh_repo}/releases"


def resolve_docker_hub(repo: str, gh_repo: str = "", preferred_suffix: str = "") -> dict[str, Any]:
    api_base = f"https://hub.docker.com/v2/repositories/{repo}/tags/"
    tags: list[dict[str, Any]] = []
    for page in (1, 2):
        try:
            res = http_json(f"{api_base}?page_size=100&page={page}")
            tags.extend(res.get("results", []))
            if not res.get("next"):
                break
        except Exception:
            break

    latest_obj = next((x for x in tags if x.get("name") == "latest"), None)
    if latest_obj is None:
        try:
            latest_obj = http_json(api_base + "latest")
        except Exception:
            latest_obj = None

    def extract_arches(tag_obj: dict[str, Any]) -> list[str]:
        imgs = tag_obj.get("images") or []
        return sorted({str(i.get("architecture", "")) for i in imgs if i.get("os") == "linux"} & {"amd64", "arm64"})

    def is_valid_obj(tag_obj: dict[str, Any] | None) -> bool:
        if not tag_obj:
            return False
        name = str(tag_obj.get("name") or "")
        digest = str(tag_obj.get("digest") or "")
        if not STABLE_TAG_RE.match(name) or UNSTABLE_RE.search(name):
            return False
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
            return False
        return "amd64" in extract_arches(tag_obj)

    chosen: dict[str, Any] | None = None
    source_url = f"https://hub.docker.com/r/{repo}/tags"

    # 1. Match latest digest if not needing a specific suffix
    if not preferred_suffix and latest_obj and latest_obj.get("digest"):
        same = [x for x in tags if is_valid_obj(x) and x.get("digest") == latest_obj.get("digest")]
        if same:
            chosen = max(same, key=lambda v: semver_sort_key(v["name"]))
            source_url = api_base + "latest"

    # 2. Try GitHub latest release tag on Docker Hub
    if chosen is None and gh_repo:
        gh_tag, gh_url = latest_github_release(gh_repo)
        cands = normalize_tag_candidate(gh_tag)
        if preferred_suffix:
            cands = [f"{c}-{preferred_suffix}" for c in cands] + cands
        for cand in cands:
            if not STABLE_TAG_RE.match(cand):
                continue
            try:
                obj = http_json(api_base + urllib.parse.quote(cand))
                if is_valid_obj(obj):
                    chosen = obj
                    source_url = gh_url
                    break
            except Exception:
                continue

    # 3. Fallback to highest valid semantic tag matching suffix preference
    if chosen is None:
        pool = [x for x in tags if is_valid_obj(x)]
        if preferred_suffix:
            suffixed = [x for x in pool if x["name"].endswith("-" + preferred_suffix)]
            if suffixed:
                pool = suffixed
        if pool:
            chosen = max(pool, key=lambda v: semver_sort_key(v["name"]))
            source_url = api_base + urllib.parse.quote(chosen["name"])

    if chosen is None:
        raise RuntimeError(f"Docker Hub: tidak ada tag stabil multi-arch untuk {repo}")

    image_prefix = repo.removeprefix("library/")
    return {
        "image_ref": f"{image_prefix}:{chosen['name']}@{chosen['digest']}",
        "tag": chosen["name"],
        "digest": chosen["digest"],
        "arch": extract_arches(chosen),
        "size": chosen.get("full_size") or 0,
        "source": source_url,
    }


def resolve_ghcr(repo_img: str, gh_repo: str = "", force_tag: str = "", allow_untagged_regex: bool = False) -> dict[str, Any]:
    tok = http_json(f"https://ghcr.io/token?service=ghcr.io&scope=repository:{repo_img}:pull")["token"]
    manifest_headers = {
        "Authorization": f"Bearer {tok}",
        "Accept": ", ".join(
            [
                "application/vnd.oci.image.index.v1+json",
                "application/vnd.docker.distribution.manifest.list.v2+json",
                "application/vnd.docker.distribution.manifest.v2+json",
                "application/vnd.oci.image.manifest.v1+json",
            ]
        ),
    }

    candidates: list[str] = []
    source_url = f"https://github.com/{gh_repo}/releases" if gh_repo else f"https://ghcr.io/{repo_img}"

    if force_tag:
        candidates = [force_tag]
    else:
        gh_tag, gh_url = latest_github_release(gh_repo)
        if gh_url:
            source_url = gh_url
        if gh_tag:
            candidates.extend(normalize_tag_candidate(gh_tag))
        try:
            tlist = http_json(
                f"https://ghcr.io/v2/{repo_img}/tags/list?n=200",
                headers={"Authorization": f"Bearer {tok}"},
            ).get("tags", [])
            semantic = [
                t for t in tlist if STABLE_TAG_RE.match(t) and not UNSTABLE_RE.search(t) and t not in candidates
            ]
            semantic.sort(key=semver_sort_key, reverse=True)
            candidates.extend(semantic[:10])
        except Exception:
            pass

    for tag in candidates:
        if not allow_untagged_regex and not STABLE_TAG_RE.match(tag):
            continue
        try:
            raw, _, hdrs = http_get(
                f"https://ghcr.io/v2/{repo_img}/manifests/{urllib.parse.quote(tag)}",
                headers=manifest_headers,
            )
            digest = (hdrs.get("Docker-Content-Digest") or "").strip()
            if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
                continue
            doc = json.loads(raw.decode("utf-8"))
            arches: list[str] = []
            if isinstance(doc.get("manifests"), list):
                arches = sorted(
                    {
                        str(m.get("platform", {}).get("architecture", ""))
                        for m in doc["manifests"]
                        if m.get("platform", {}).get("os") == "linux"
                    }
                    & {"amd64", "arm64"}
                )
            else:
                cfg_digest = doc.get("config", {}).get("digest")
                if cfg_digest:
                    cfg_raw, _, _ = http_get(
                        f"https://ghcr.io/v2/{repo_img}/blobs/{cfg_digest}",
                        headers={"Authorization": f"Bearer {tok}"},
                    )
                    cfg = json.loads(cfg_raw.decode("utf-8"))
                    arch = str(cfg.get("architecture") or "")
                    if cfg.get("os") == "linux" and arch in {"amd64", "arm64"}:
                        arches = [arch]
            if "amd64" in arches:
                return {
                    "image_ref": f"ghcr.io/{repo_img}:{tag}@{digest}",
                    "tag": tag,
                    "digest": digest,
                    "arch": arches,
                    "size": 0,
                    "source": source_url,
                }
        except Exception:
            continue

    raise RuntimeError(f"GHCR: tidak ada manifest multi-arch stabil untuk {repo_img} (kandidat: {candidates[:6]})")


def resolve_immich_postgres(immich_tag: str) -> dict[str, Any]:
    """Fetch exact postgres image tag from Immich release compose and pin its GHCR digest."""
    compose_urls = [
        f"https://raw.githubusercontent.com/immich-app/immich/{immich_tag}/docker/docker-compose.yml",
        "https://raw.githubusercontent.com/immich-app/immich/main/docker/docker-compose.yml",
    ]
    pg_tag = ""
    for url in compose_urls:
        try:
            body = http_get(url, limit=512_000)[0].decode("utf-8", "ignore")
            m = re.search(r"ghcr\.io/immich-app/postgres:([A-Za-z0-9._-]+)", body)
            if m:
                pg_tag = m.group(1)
                break
        except Exception:
            continue
    if not pg_tag:
        raise RuntimeError(f"Gagal membaca tag postgres resmi dari compose Immich ({immich_tag})")
    return resolve_ghcr("immich-app/postgres", "immich-app/immich", force_tag=pg_tag, allow_untagged_regex=True)


def validate_icon_bytes(data: bytes) -> str | None:
    if not data or len(data) > 200_000:
        return None
    if data.startswith(b"\x89PNG\r\n\x1a\n") and b"IEND" in data:
        return "png"
    if data.startswith(b"\x00\x00\x01\x00") and len(data) > 100:
        return "ico"
    head = data[:512]
    if b"<svg" in head.lower() and b"</svg>" in data.lower() and not SVG_DANGEROUS_RE.search(data):
        return "svg"
    return None


def fetch_official_icon(app_id: str, site: str, gh_icon_urls: list[str]) -> tuple[bytes, str, str]:
    icon_candidates: list[tuple[str, str]] = []  # (url, required_hostname or "")
    home = f"https://{site}/"
    try:
        html_bytes, final_home, _ = http_get(home, limit=900_000, timeout=15)
        home_host = urllib.parse.urlsplit(final_home).hostname or ""
        parser = LinkIconParser()
        parser.feed(html_bytes.decode("utf-8", "ignore"))
        ordered = sorted(
            parser.urls,
            key=lambda x: ("svg" not in x.lower(), "apple" not in x.lower(), "png" not in x.lower()),
        )
        for rel in list(dict.fromkeys(ordered + ["/apple-touch-icon.png", "/favicon.svg", "/favicon.png", "/favicon.ico"])):
            abs_url = urllib.parse.urljoin(final_home, rel)
            if abs_url.startswith("https://") and urllib.parse.urlsplit(abs_url).hostname == home_host:
                icon_candidates.append((abs_url, home_host))
    except Exception:
        pass

    for raw_url in gh_icon_urls:
        icon_candidates.append((raw_url, ""))

    seen_urls: set[str] = set()
    for url, req_host in icon_candidates:
        if url in seen_urls:
            continue
        seen_urls.add(url)
        try:
            raw, final_url, _ = http_get(url, limit=200_001, timeout=15)
            if not final_url.startswith("https://"):
                continue
            if req_host and urllib.parse.urlsplit(final_url).hostname != req_host:
                continue
            ext = validate_icon_bytes(raw)
            if ext:
                return raw, ext, final_url
        except Exception:
            continue

    raise RuntimeError(f"Ikon resmi tervalidasi tidak ditemukan untuk {app_id} ({site})")


def make_volumes_block(volumes: list[tuple[str, str]]) -> str:
    if not volumes:
        return ""
    lines = ["    volumes:"]
    for name, cpath in volumes:
        lines.append(f"      - {name}:{cpath}")
    return "\n".join(lines) + "\n"


def make_top_volumes(names: list[str]) -> str:
    if not names:
        return ""
    lines = ["volumes:"]
    for n in names:
        lines.append(f"  {n}: {{}}")
    return "\n".join(lines) + "\n"


def make_env_block(envs: list[tuple[str, str]]) -> str:
    if not envs:
        return ""
    lines = ["    environment:"]
    for k, v in envs:
        lines.append(f"      {k}: {json.dumps(v)}")
    return "\n".join(lines) + "\n"


def make_ports_block(host_port: int, bindings: list[tuple[int, int, str]]) -> str:
    lines = ["    ports:"]
    for idx, (hp_offset, cp, proto) in enumerate(bindings):
        hp = host_port + hp_offset
        suffix = f"/{proto}" if proto else ""
        lines.append(f'      - "127.0.0.1:{hp}:{cp}{suffix}"')
    return "\n".join(lines) + "\n"


def build_compose(
    spec: dict[str, Any],
    main_image: str,
    companions: dict[str, str],
) -> str:
    app_id = spec["id"]
    port = int(spec["port"])
    pids = spec.get("pids_limit", 512)
    compose = f"services:\n  app:\n    image: {main_image}\n"
    compose += COMMON_SERVICE_TAIL.format(pids_limit=pids)
    compose += make_ports_block(port, spec["ports"])
    if spec.get("command"):
        compose += f"    command: {json.dumps(spec['command'])}\n"
    if spec.get("extra_hosts"):
        compose += "    extra_hosts:\n" + "".join(f"      - {json.dumps(h)}\n" for h in spec["extra_hosts"])
    if spec.get("shm_size"):
        compose += f"    shm_size: {json.dumps(spec['shm_size'])}\n"
    if spec.get("depends_on"):
        compose += "    depends_on:\n" + "".join(f"      - {d}\n" for d in spec["depends_on"])
    if spec.get("envs"):
        resolved_envs = [(k, v.replace("{port}", str(port))) for k, v in spec["envs"]]
        compose += make_env_block(resolved_envs)
    if spec.get("volumes"):
        compose += make_volumes_block(spec["volumes"])

    all_top_vols = [v[0] for v in spec.get("volumes", [])]

    for comp in spec.get("companions", []):
        cname = comp["service"]
        cimage = companions[comp["ref"]]
        cpids = comp.get("pids_limit", 512)
        compose += f"  {cname}:\n    image: {cimage}\n"
        compose += COMMON_SERVICE_TAIL.format(pids_limit=cpids)
        if comp.get("command"):
            compose += f"    command: {json.dumps(comp['command'])}\n"
        if comp.get("shm_size"):
            compose += f"    shm_size: {json.dumps(comp['shm_size'])}\n"
        if comp.get("depends_on"):
            compose += "    depends_on:\n" + "".join(f"      - {d}\n" for d in comp["depends_on"])
        if comp.get("envs"):
            compose += make_env_block([(k, v.replace("{port}", str(port))) for k, v in comp["envs"]])
        if comp.get("volumes"):
            compose += make_volumes_block(comp["volumes"])
            for vname, _ in comp["volumes"]:
                if vname not in all_top_vols:
                    all_top_vols.append(vname)

    compose += make_top_volumes(all_top_vols)
    return compose


SECRET = "${KIDEA_SECRET:?missing secret}"
SECRET32 = "${KIDEA_SECRET_32:?missing secret32}"

# Ordered roster (ports 22550..22670, step +5)
APP_SPECS: list[dict[str, Any]] = [
    {
        "id": "immich",
        "name": "Immich",
        "category": "Media",
        "featured": True,
        "port": 22550,
        "ramEstimateMB": 1536,
        "pids_limit": 1024,
        "registry": ("ghcr", "immich-app/immich-server", "immich-app/immich", ""),
        "gh_repo": "immich-app/immich",
        "site": "immich.app",
        "developer": "Immich Project",
        "icon": "image",
        "accent": "#4250AF",
        "tagline": "Cadangan foto dan video pribadi otomatis dengan pencarian AI.",
        "ports": [(0, 2283, "tcp")],
        "depends_on": ["db", "redis", "ml"],
        "envs": [
            ("DB_HOSTNAME", "db"),
            ("DB_USERNAME", "postgres"),
            ("DB_PASSWORD", SECRET),
            ("DB_DATABASE_NAME", "immich"),
            ("REDIS_HOSTNAME", "redis"),
            ("IMMICH_MACHINE_LEARNING_URL", "http://ml:3003"),
        ],
        "volumes": [("data0", "/data")],
        "companions": [
            {
                "service": "db",
                "ref": "immich-postgres",
                "shm_size": "128mb",
                "envs": [
                    ("POSTGRES_USER", "postgres"),
                    ("POSTGRES_PASSWORD", SECRET),
                    ("POSTGRES_DB", "immich"),
                    ("POSTGRES_INITDB_ARGS", "--data-checksums"),
                ],
                "volumes": [("dbdata", "/var/lib/postgresql/data")],
            },
            {
                "service": "ml",
                "ref": "immich-ml",
                "pids_limit": 1024,
                "envs": [("MACHINE_LEARNING_MODEL_REVISION", "v2")],
                "volumes": [("mlcache", "/cache")],
            },
            {
                "service": "redis",
                "ref": "valkey",
                "volumes": [("redisdata", "/data")],
            },
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/immich-app/immich/main/web/static/favicon.png",
            "https://raw.githubusercontent.com/immich-app/immich/main/design/immich-logo.svg",
        ],
        "tips": "Akses lokal melalui localhost. Stack lengkap mencakup PostgreSQL VectorChord, Valkey, dan layanan Machine Learning Immich. Rahasia database tersimpan otomatis di apps/immich/.env.",
    },
    {
        "id": "open-webui",
        "name": "Open WebUI",
        "category": "AI",
        "featured": True,
        "port": 22555,
        "ramEstimateMB": 512,
        "registry": ("ghcr", "open-webui/open-webui", "open-webui/open-webui", ""),
        "gh_repo": "open-webui/open-webui",
        "site": "openwebui.com",
        "developer": "Open WebUI",
        "icon": "brain",
        "accent": "#10B981",
        "tagline": "Antarmuka obrolan bergaya ChatGPT untuk model Ollama lokal.",
        "ports": [(0, 8080, "tcp")],
        "extra_hosts": ["host.docker.internal:host-gateway"],
        "envs": [
            ("WEBUI_SECRET_KEY", SECRET),
            ("OLLAMA_BASE_URL", "http://host.docker.internal:11434"),
        ],
        "volumes": [("data0", "/app/backend/data")],
        "gh_icons": [
            "https://raw.githubusercontent.com/open-webui/open-webui/main/static/favicon.png",
        ],
        "tips": "Pasang aplikasi Ollama terlebih dahulu atau arahkan OLLAMA_BASE_URL ke endpoint Ollama Anda di tab Sesuaikan.",
    },
    {
        "id": "paperless-ngx",
        "name": "Paperless-ngx",
        "category": "Produktivitas",
        "featured": True,
        "port": 22560,
        "ramEstimateMB": 768,
        "registry": ("ghcr", "paperless-ngx/paperless-ngx", "paperless-ngx/paperless-ngx", ""),
        "gh_repo": "paperless-ngx/paperless-ngx",
        "site": "docs.paperless-ngx.com",
        "developer": "Paperless-ngx",
        "icon": "file-text",
        "accent": "#17541F",
        "tagline": "Arsip dokumen digital dengan OCR otomatis dan pencarian teks penuh.",
        "ports": [(0, 8000, "tcp")],
        "depends_on": ["redis"],
        "envs": [
            ("PAPERLESS_REDIS", "redis://redis:6379"),
            ("PAPERLESS_SECRET_KEY", SECRET),
            ("PAPERLESS_ADMIN_USER", "admin"),
            ("PAPERLESS_ADMIN_PASSWORD", SECRET),
            ("PAPERLESS_OCR_LANGUAGE", "ind+eng"),
            ("PAPERLESS_TIME_ZONE", "Asia/Jakarta"),
        ],
        "volumes": [
            ("data0", "/usr/src/paperless/data"),
            ("data1", "/usr/src/paperless/media"),
            ("data2", "/usr/src/paperless/export"),
            ("data3", "/usr/src/paperless/consume"),
        ],
        "companions": [
            {"service": "redis", "ref": "valkey", "volumes": [("redisdata", "/data")]},
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/dev/src-ui/src/icon-192.png",
            "https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/dev/src-ui/src/apple-touch-icon.png",
            "https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/dev/docs/assets/favicon.png",
        ],
        "tips": "Login admin awal menggunakan pengguna 'admin' dan kata sandi KIDEA_SECRET di apps/paperless-ngx/.env. Mendukung OCR Bahasa Indonesia dan Inggris.",
    },
    {
        "id": "pihole",
        "name": "Pi-hole",
        "category": "Jaringan",
        "port": 22565,
        "ramEstimateMB": 128,
        "registry": ("hub", "pihole/pihole", "pi-hole/pi-hole", ""),
        "gh_repo": "pi-hole/pi-hole",
        "site": "pi-hole.net",
        "developer": "Pi-hole LLC",
        "icon": "shield",
        "accent": "#96060C",
        "tagline": "Pemblokir iklan dan pelacak berbasis DNS untuk seluruh jaringan.",
        "ports": [(0, 80, "tcp"), (1, 53, "tcp"), (1, 53, "udp")],
        "envs": [
            ("TZ", "Asia/Jakarta"),
            ("FTLCONF_webserver_api_password", SECRET),
        ],
        "volumes": [("data0", "/etc/pihole")],
        "gh_icons": [
            "https://raw.githubusercontent.com/pi-hole/graphics/master/Vortex/Vortex_with_Wordmark.svg",
            "https://raw.githubusercontent.com/pi-hole/web/master/img/favicons/favicon-32x32.png",
        ],
        "tips": "Port tambahan 22566 (TCP/UDP) untuk layanan DNS. Kata sandi panel web tersimpan sebagai KIDEA_SECRET di apps/pihole/.env.",
    },
    {
        "id": "cloudflared",
        "name": "Cloudflare Tunnel",
        "category": "Jaringan",
        "port": 22570,
        "ramEstimateMB": 64,
        "registry": ("hub", "cloudflare/cloudflared", "cloudflare/cloudflared", ""),
        "gh_repo": "cloudflare/cloudflared",
        "site": "developers.cloudflare.com",
        "developer": "Cloudflare",
        "icon": "cloud",
        "accent": "#F38020",
        "tagline": "Akses aman ke server lokal melalui Cloudflare Zero Trust tanpa membuka port router.",
        "ports": [(0, 2000, "tcp")],
        "indexPath": "/metrics",
        "command": ["tunnel", "--metrics", "0.0.0.0:2000", "--no-autoupdate", "run"],
        "envs": [("TUNNEL_TOKEN", "")],
        "gh_icons": [
            "https://www.cloudflare.com/favicon.ico",
            "https://dash.cloudflare.com/favicon.ico",
        ],
        "tips": "Tempelkan TUNNEL_TOKEN dari dasbor Cloudflare Zero Trust pada tab Sesuaikan sebelum menjalankan tunnel.",
    },
    {
        "id": "headscale",
        "name": "Headscale",
        "category": "Jaringan",
        "port": 22575,
        "ramEstimateMB": 96,
        "registry": ("hub", "headscale/headscale", "juanfont/headscale", ""),
        "gh_repo": "juanfont/headscale",
        "site": "headscale.net",
        "developer": "Juan Font",
        "icon": "network",
        "accent": "#3B82F6",
        "tagline": "Server kontrol jaringan mesh WireGuard/Tailscale yang dihosting mandiri.",
        "ports": [(0, 8080, "tcp")],
        "command": ["serve"],
        "volumes": [("data0", "/etc/headscale"), ("data1", "/var/lib/headscale")],
        "gh_icons": [
            "https://raw.githubusercontent.com/juanfont/headscale/main/docs/assets/logo/headscale3-dots.png",
            "https://raw.githubusercontent.com/juanfont/headscale/main/docs/assets/favicon.png",
        ],
        "tips": "Siapkan berkas config.yaml pada volume data0 (/etc/headscale) sebelum mendaftarkan klien perangkat.",
    },
    {
        "id": "backrest",
        "name": "Backrest",
        "category": "Storage",
        "featured": True,
        "port": 22580,
        "ramEstimateMB": 128,
        "registry": ("hub", "garethgeorge/backrest", "garethgeorge/backrest", ""),
        "gh_repo": "garethgeorge/backrest",
        "site": "garethgeorge.github.io/backrest",
        "developer": "Gareth George",
        "icon": "hard-drive",
        "accent": "#0EA5E9",
        "tagline": "Antarmuka web untuk pencadangan terenkripsi dan retensi berbasis Restic.",
        "ports": [(0, 9898, "tcp")],
        "envs": [
            ("BACKREST_DATA", "/data"),
            ("BACKREST_PORT", "0.0.0.0:9898"),
            ("TZ", "Asia/Jakarta"),
        ],
        "volumes": [("data0", "/data"), ("data1", "/config"), ("data2", "/cache")],
        "gh_icons": [
            "https://raw.githubusercontent.com/garethgeorge/backrest/main/cmd/backrest/icon.png",
            "https://raw.githubusercontent.com/garethgeorge/backrest/main/build/darwin/icon.png",
        ],
        "tips": "Tambahkan mount folder NAS yang ingin dicadangkan pada tab Sesuaikan agar Backrest dapat membuat snapshot terenkripsi secara terjadwal.",
    },
    {
        "id": "kopia",
        "name": "Kopia Backup",
        "category": "Storage",
        "port": 22585,
        "ramEstimateMB": 160,
        "registry": ("hub", "kopia/kopia", "kopia/kopia", ""),
        "gh_repo": "kopia/kopia",
        "site": "kopia.io",
        "developer": "Kopia Project",
        "icon": "archive",
        "accent": "#2563EB",
        "tagline": "Mesin snapshot dan pencadangan deduplikasi terenkripsi cepat.",
        "ports": [(0, 51515, "tcp")],
        "command": [
            "server",
            "start",
            "--disable-csrf-token-checks",
            "--insecure",
            "--address=0.0.0.0:51515",
            "--server-username=admin",
            f"--server-password={SECRET}",
        ],
        "volumes": [
            ("data0", "/app/config"),
            ("data1", "/app/cache"),
            ("data2", "/app/logs"),
            ("data3", "/repository"),
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/kopia/kopia/master/icons/kopia.svg",
            "https://raw.githubusercontent.com/kopia/kopia/master/icons/kopia.png",
        ],
        "tips": "Masuk dengan pengguna 'admin' dan kata sandi KIDEA_SECRET di apps/kopia/.env. Pasangkan folder sumber melalui tab Sesuaikan.",
    },
    {
        "id": "duplicati",
        "name": "Duplicati",
        "category": "Storage",
        "port": 22590,
        "ramEstimateMB": 256,
        "registry": ("hub", "duplicati/duplicati", "duplicati/duplicati", ""),
        "gh_repo": "duplicati/duplicati",
        "site": "duplicati.com",
        "developer": "Duplicati",
        "icon": "hard-drive",
        "accent": "#3B82F6",
        "tagline": "Jadwalkan pencadangan terenkripsi AES-256 ke disk lokal maupun cloud.",
        "ports": [(0, 8200, "tcp")],
        "envs": [
            ("SETTINGS_ENCRYPTION_KEY", SECRET),
            ("DUPLICATI__WEBSERVICE_PASSWORD", SECRET),
            ("TZ", "Asia/Jakarta"),
        ],
        "volumes": [("data0", "/data"), ("data1", "/backups")],
        "gh_icons": [
            "https://raw.githubusercontent.com/duplicati/duplicati/master/Assets/application%20icon/application_icon.svg",
            "https://raw.githubusercontent.com/duplicati/duplicati/master/Assets/application%20icon/application_icon.ico",
            "https://duplicati.com/favicon.ico",
        ],
        "tips": "Gunakan kata sandi KIDEA_SECRET di apps/duplicati/.env untuk membuka antarmuka web Duplicati.",
    },
    {
        "id": "garage",
        "name": "Garage S3",
        "category": "Storage",
        "port": 22595,
        "ramEstimateMB": 128,
        "registry": ("hub", "dxflrs/garage", "Deuxfleurs/garage", ""),
        "gh_repo": "Deuxfleurs/garage",
        "site": "garagehq.deuxfleurs.fr",
        "developer": "Deuxfleurs",
        "icon": "database",
        "accent": "#D97706",
        "tagline": "Penyimpanan objek terdistribusi kompatibel S3 yang sangat hemat RAM.",
        "ports": [(0, 3900, "tcp"), (1, 3903, "tcp")],
        "volumes": [("data0", "/var/lib/garage/meta"), ("data1", "/var/lib/garage/data")],
        "gh_icons": [
            "https://garagehq.deuxfleurs.fr/favicon.ico",
        ],
        "tips": "Port 22595 melayani API S3 dan port 22596 untuk Admin API. Siapkan berkas garage.toml sebelum menginisialisasi klaster.",
    },
    {
        "id": "go2rtc",
        "name": "go2rtc",
        "category": "CCTV",
        "port": 22600,
        "ramEstimateMB": 64,
        "registry": ("hub", "alexxit/go2rtc", "AlexxIT/go2rtc", ""),
        "gh_repo": "AlexxIT/go2rtc",
        "site": "github.com/AlexxIT/go2rtc",
        "developer": "AlexxIT",
        "icon": "video",
        "accent": "#0EA5E9",
        "tagline": "Restream kamera CCTV RTSP ke WebRTC, MSE, dan HomeKit berlatensi sangat rendah.",
        "ports": [(0, 1984, "tcp"), (1, 8554, "tcp"), (2, 8555, "tcp"), (2, 8555, "udp")],
        "volumes": [("data0", "/config")],
        "gh_icons": [
            "https://raw.githubusercontent.com/AlexxIT/go2rtc/master/www/favicon.ico",
        ],
        "tips": "Port Web UI di 22600, RTSP restream di 22601, dan WebRTC di 22602. Tambahkan URL RTSP kamera melalui antarmuka web go2rtc.",
    },
    {
        "id": "mosquitto",
        "name": "Eclipse Mosquitto",
        "category": "IoT",
        "scheme": "tcp",
        "port": 22605,
        "ramEstimateMB": 48,
        "registry": ("hub", "library/eclipse-mosquitto", "eclipse-mosquitto/mosquitto", "alpine"),
        "gh_repo": "eclipse-mosquitto/mosquitto",
        "site": "mosquitto.org",
        "developer": "Docker Official Images",
        "icon": "cpu",
        "accent": "#3C5280",
        "tagline": "Broker MQTT ringan standar industri untuk sensor IoT dan Home Assistant.",
        "ports": [(0, 1883, "tcp")],
        "command": ["mosquitto", "-c", "/mosquitto-no-auth.conf"],
        "volumes": [("data0", "/mosquitto/data"), ("data1", "/mosquitto/log")],
        "gh_icons": [
            "https://mosquitto.org/images/mosquitto-logo-only.svg",
            "https://mosquitto.org/favicon.ico",
        ],
        "tips": "Layanan TCP MQTT berjalan di port 22605 (localhost). Aktifkan autentikasi mosquitto.conf bila dibuka ke jaringan LAN.",
    },
    {
        "id": "calibre-web",
        "name": "Calibre-Web",
        "category": "Media",
        "port": 22610,
        "ramEstimateMB": 192,
        "registry": ("hub", "linuxserver/calibre-web", "janeczku/calibre-web", ""),
        "gh_repo": "janeczku/calibre-web",
        "site": "docs.linuxserver.io",
        "developer": "LinuxServer.io",
        "icon": "book-open",
        "accent": "#475569",
        "tagline": "Perpustakaan web modern untuk membaca dan mengelola koleksi e-book EPUB/PDF.",
        "ports": [(0, 8083, "tcp")],
        "envs": [("PUID", "1000"), ("PGID", "1000"), ("TZ", "Asia/Jakarta")],
        "volumes": [("data0", "/config"), ("data1", "/books")],
        "gh_icons": [
            "https://raw.githubusercontent.com/janeczku/calibre-web/master/cps/static/favicon.ico",
        ],
        "tips": "Pastikan berkas metadata.db dari pustaka Calibre tersedia pada volume /books.",
    },
    {
        "id": "qbittorrent",
        "name": "qBittorrent",
        "category": "Media",
        "port": 22615,
        "ramEstimateMB": 192,
        "registry": ("hub", "linuxserver/qbittorrent", "qbittorrent/qBittorrent", ""),
        "gh_repo": "qbittorrent/qBittorrent",
        "site": "www.qbittorrent.org",
        "developer": "LinuxServer.io",
        "icon": "download",
        "accent": "#2F67BA",
        "tagline": "Manajer unduhan BitTorrent cepat dengan antarmuka web penuh.",
        "ports": [(0, 8080, "tcp")],
        "envs": [("PUID", "1000"), ("PGID", "1000"), ("TZ", "Asia/Jakarta"), ("WEBUI_PORT", "8080")],
        "volumes": [("data0", "/config"), ("data1", "/downloads")],
        "gh_icons": [
            "https://raw.githubusercontent.com/qbittorrent/qBittorrent/master/src/icons/qbittorrent-tray.svg",
            "https://www.qbittorrent.org/favicon.ico",
        ],
        "tips": "Periksa log kontainer saat peluncuran pertama untuk melihat kata sandi sementara antarmuka web.",
    },
    {
        "id": "librespeed",
        "name": "LibreSpeed",
        "category": "Jaringan",
        "port": 22620,
        "ramEstimateMB": 64,
        "registry": ("hub", "linuxserver/librespeed", "librespeed/speedtest", ""),
        "gh_repo": "librespeed/speedtest",
        "site": "librespeed.org",
        "developer": "LinuxServer.io",
        "icon": "gauge",
        "accent": "#0284C7",
        "tagline": "Uji kecepatan jaringan lokal (LAN/Wi-Fi ke NAS) langsung lewat browser.",
        "ports": [(0, 80, "tcp")],
        "envs": [("PUID", "1000"), ("PGID", "1000"), ("TZ", "Asia/Jakarta")],
        "volumes": [("data0", "/config")],
        "gh_icons": [
            "https://raw.githubusercontent.com/librespeed/speedtest/master/favicon.ico",
        ],
        "tips": "Jalankan tes dari perangkat klien pada LAN untuk memverifikasi throughput kabel dan Wi-Fi menuju server NAS.",
    },
    {
        "id": "glances",
        "name": "Glances",
        "category": "Monitoring",
        "port": 22625,
        "ramEstimateMB": 96,
        "registry": ("hub", "nicolargo/glances", "nicolargo/glances", ""),
        "gh_repo": "nicolargo/glances",
        "site": "nicolargo.github.io/glances",
        "developer": "Nicolas Hennion",
        "icon": "activity",
        "accent": "#16A34A",
        "tagline": "Monitor metrik sumber daya sistem kontainer secara real-time.",
        "ports": [(0, 61208, "tcp")],
        "envs": [("GLANCES_OPT", "-w")],
        "gh_icons": [
            "https://raw.githubusercontent.com/nicolargo/glances/develop/docs/_static/glances.png",
        ],
        "tips": "Berjalan dalam mode web terisolasi tanpa eksposur soket Docker host.",
    },
    {
        "id": "gatus",
        "name": "Gatus",
        "category": "Monitoring",
        "port": 22630,
        "ramEstimateMB": 64,
        "registry": ("hub", "twinproduction/gatus", "TwiN/gatus", ""),
        "gh_repo": "TwiN/gatus",
        "site": "gatus.io",
        "developer": "TwiN",
        "icon": "heart-pulse",
        "accent": "#10B981",
        "tagline": "Dasbor status kesehatan layanan otomatis berbasis konfigurasi YAML.",
        "ports": [(0, 8080, "tcp")],
        "volumes": [("data0", "/data")],
        "gh_icons": [
            "https://raw.githubusercontent.com/TwiN/gatus/master/web/static/favicon-32x32.png",
        ],
        "tips": "Sesuaikan daftar endpoint yang dipantau melalui berkas config.yaml.",
    },
    {
        "id": "wordpress",
        "name": "WordPress",
        "category": "CMS",
        "port": 22635,
        "ramEstimateMB": 384,
        "registry": ("hub", "library/wordpress", "WordPress/WordPress", "apache"),
        "gh_repo": "WordPress/WordPress",
        "site": "wordpress.org",
        "developer": "Docker Official Images",
        "icon": "globe",
        "accent": "#21759B",
        "tagline": "Bangun situs web, profil bisnis, dan blog dengan database MariaDB terintegrasi.",
        "ports": [(0, 80, "tcp")],
        "depends_on": ["db"],
        "envs": [
            ("WORDPRESS_DB_HOST", "db"),
            ("WORDPRESS_DB_USER", "wordpress"),
            ("WORDPRESS_DB_PASSWORD", SECRET),
            ("WORDPRESS_DB_NAME", "wordpress"),
        ],
        "volumes": [("data0", "/var/www/html")],
        "companions": [
            {
                "service": "db",
                "ref": "mariadb",
                "envs": [
                    ("MARIADB_ROOT_PASSWORD", SECRET),
                    ("MARIADB_DATABASE", "wordpress"),
                    ("MARIADB_USER", "wordpress"),
                    ("MARIADB_PASSWORD", SECRET),
                ],
                "volumes": [("dbdata", "/var/lib/mysql")],
            },
        ],
        "gh_icons": [
            "https://s.w.org/favicon.ico",
            "https://raw.githubusercontent.com/WordPress/WordPress/master/wp-includes/images/w-logo-blue.png",
        ],
        "tips": "Sudah dipaketkan bersama MariaDB dan kata sandi unik otomatis. Selesaikan wizard instalasi di browser setelah kontainer siap.",
    },
    {
        "id": "ghost",
        "name": "Ghost",
        "category": "CMS",
        "port": 22640,
        "ramEstimateMB": 384,
        "registry": ("hub", "library/ghost", "TryGhost/Ghost", "alpine"),
        "gh_repo": "TryGhost/Ghost",
        "site": "ghost.org",
        "developer": "Docker Official Images",
        "icon": "pen-tool",
        "accent": "#15171A",
        "tagline": "Platform publikasi artikel dan buletin modern yang cepat.",
        "ports": [(0, 2368, "tcp")],
        "depends_on": ["db"],
        "envs": [
            ("url", "http://localhost:{port}"),
            ("database__client", "mysql"),
            ("database__connection__host", "db"),
            ("database__connection__user", "ghost"),
            ("database__connection__password", SECRET),
            ("database__connection__database", "ghost"),
        ],
        "volumes": [("data0", "/var/lib/ghost/content")],
        "companions": [
            {
                "service": "db",
                "ref": "mysql",
                "envs": [
                    ("MYSQL_ROOT_PASSWORD", SECRET),
                    ("MYSQL_DATABASE", "ghost"),
                    ("MYSQL_USER", "ghost"),
                    ("MYSQL_PASSWORD", SECRET),
                ],
                "volumes": [("dbdata", "/var/lib/mysql")],
            },
        ],
        "gh_icons": [
            "https://ghost.org/favicon.ico",
        ],
        "tips": "Buka http://localhost:22640/ghost untuk membuat akun penulis pertama setelah MySQL selesai inisialisasi.",
    },
    {
        "id": "bookstack",
        "name": "BookStack",
        "category": "Produktivitas",
        "port": 22645,
        "ramEstimateMB": 384,
        "registry": ("hub", "linuxserver/bookstack", "BookStackApp/BookStack", ""),
        "gh_repo": "BookStackApp/BookStack",
        "site": "www.bookstackapp.com",
        "developer": "LinuxServer.io",
        "icon": "book",
        "accent": "#0288D1",
        "tagline": "Wiki dan dokumentasi SOP tim yang terstruktur dan ramah pemula.",
        "ports": [(0, 80, "tcp")],
        "depends_on": ["db"],
        "envs": [
            ("PUID", "1000"),
            ("PGID", "1000"),
            ("TZ", "Asia/Jakarta"),
            ("APP_URL", "http://localhost:{port}"),
            ("APP_KEY", SECRET32),
            ("DB_HOST", "db"),
            ("DB_PORT", "3306"),
            ("DB_USERNAME", "bookstack"),
            ("DB_PASSWORD", SECRET),
            ("DB_DATABASE", "bookstack"),
        ],
        "volumes": [("data0", "/config")],
        "companions": [
            {
                "service": "db",
                "ref": "mariadb",
                "envs": [
                    ("MARIADB_ROOT_PASSWORD", SECRET),
                    ("MARIADB_DATABASE", "bookstack"),
                    ("MARIADB_USER", "bookstack"),
                    ("MARIADB_PASSWORD", SECRET),
                ],
                "volumes": [("dbdata", "/var/lib/mysql")],
            },
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/BookStackApp/BookStack/development/public/icon-180.png",
            "https://www.bookstackapp.com/images/logo.svg",
        ],
        "tips": "Login bawaan pertama BookStack: admin@admin.com / password — segera ganti kata sandi setelah masuk. APP_KEY 32-karakter dibuat otomatis.",
    },
    {
        "id": "docmost",
        "name": "Docmost",
        "category": "Produktivitas",
        "port": 22650,
        "ramEstimateMB": 512,
        "registry": ("hub", "docmost/docmost", "docmost/docmost", ""),
        "gh_repo": "docmost/docmost",
        "site": "docmost.com",
        "developer": "Docmost",
        "icon": "file-text",
        "accent": "#2563EB",
        "tagline": "Ruang kerja dokumentasi dan basis pengetahuan tim bergaya Notion.",
        "ports": [(0, 3000, "tcp")],
        "depends_on": ["db", "redis"],
        "envs": [
            ("APP_URL", "http://localhost:{port}"),
            ("APP_SECRET", SECRET),
            ("DATABASE_URL", f"postgresql://docmost:{SECRET}@db:5432/docmost?schema=public"),
            ("REDIS_URL", "redis://redis:6379"),
        ],
        "volumes": [("data0", "/app/data/storage")],
        "companions": [
            {
                "service": "db",
                "ref": "postgres",
                "envs": [
                    ("POSTGRES_USER", "docmost"),
                    ("POSTGRES_PASSWORD", SECRET),
                    ("POSTGRES_DB", "docmost"),
                ],
                "volumes": [("dbdata", "/var/lib/postgresql")],
            },
            {
                "service": "redis",
                "ref": "valkey",
                "volumes": [("redisdata", "/data")],
            },
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/docmost/docmost/main/apps/client/public/icons/app-icon-192x192.png",
            "https://raw.githubusercontent.com/docmost/docmost/main/apps/client/public/icons/favicon-32x32.png",
            "https://docmost.com/favicon.ico",
        ],
        "tips": "Sudah menyertakan PostgreSQL dan Valkey. Buat ruang kerja pertama langsung melalui browser.",
    },
    {
        "id": "odoo",
        "name": "Odoo Community",
        "category": "Produktivitas",
        "port": 22655,
        "ramEstimateMB": 1024,
        "pids_limit": 1024,
        "registry": ("hub", "library/odoo", "odoo/odoo", ""),
        "gh_repo": "odoo/odoo",
        "site": "www.odoo.com",
        "developer": "Docker Official Images",
        "icon": "briefcase",
        "accent": "#714B67",
        "tagline": "Suite ERP, CRM, inventaris, dan POS terpadu untuk UMKM dan kantor.",
        "ports": [(0, 8069, "tcp")],
        "depends_on": ["db"],
        "envs": [
            ("HOST", "db"),
            ("USER", "odoo"),
            ("PASSWORD", SECRET),
        ],
        "volumes": [("data0", "/var/lib/odoo")],
        "companions": [
            {
                "service": "db",
                "ref": "postgres",
                "envs": [
                    ("POSTGRES_USER", "odoo"),
                    ("POSTGRES_PASSWORD", SECRET),
                    ("POSTGRES_DB", "postgres"),
                ],
                "volumes": [("dbdata", "/var/lib/postgresql")],
            },
        ],
        "gh_icons": [
            "https://www.odoo.com/favicon.ico",
        ],
        "tips": "Database PostgreSQL sudah dikonfigurasi otomatis. Siapkan database awal Odoo saat membuka antarmuka web pertama kali.",
    },
    {
        "id": "authentik",
        "name": "Authentik",
        "category": "Identitas",
        "port": 22660,
        "ramEstimateMB": 1024,
        "pids_limit": 1024,
        "registry": ("ghcr", "goauthentik/server", "goauthentik/authentik", ""),
        "gh_repo": "goauthentik/authentik",
        "site": "goauthentik.io",
        "developer": "Authentik Security",
        "icon": "key-round",
        "accent": "#FD4B2D",
        "tagline": "Penyedia identitas SSO, OIDC, SAML, dan 2FA terpusat untuk aplikasi tim.",
        "ports": [(0, 9000, "tcp")],
        "indexPath": "/if/flow/initial-setup/",
        "command": ["server"],
        "shm_size": "512mb",
        "depends_on": ["db"],
        "envs": [
            ("AUTHENTIK_SECRET_KEY", SECRET),
            ("AUTHENTIK_POSTGRESQL__HOST", "db"),
            ("AUTHENTIK_POSTGRESQL__USER", "authentik"),
            ("AUTHENTIK_POSTGRESQL__NAME", "authentik"),
            ("AUTHENTIK_POSTGRESQL__PASSWORD", SECRET),
        ],
        "volumes": [("data0", "/data"), ("data1", "/templates")],
        "companions": [
            {
                "service": "db",
                "ref": "postgres",
                "envs": [
                    ("POSTGRES_USER", "authentik"),
                    ("POSTGRES_PASSWORD", SECRET),
                    ("POSTGRES_DB", "authentik"),
                ],
                "volumes": [("dbdata", "/var/lib/postgresql")],
            },
            {
                "service": "worker",
                "ref": "self",
                "pids_limit": 1024,
                "command": ["worker"],
                "shm_size": "512mb",
                "depends_on": ["db"],
                "envs": [
                    ("AUTHENTIK_SECRET_KEY", SECRET),
                    ("AUTHENTIK_POSTGRESQL__HOST", "db"),
                    ("AUTHENTIK_POSTGRESQL__USER", "authentik"),
                    ("AUTHENTIK_POSTGRESQL__NAME", "authentik"),
                    ("AUTHENTIK_POSTGRESQL__PASSWORD", SECRET),
                ],
                "volumes": [("data0", "/data"), ("data1", "/templates")],
            },
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/goauthentik/authentik/main/web/icons/icon.png",
        ],
        "tips": "Buka jalur /if/flow/initial-setup/ setelah server siap untuk membuat akun administrator utama Authentik.",
    },
    {
        "id": "privatebin",
        "name": "PrivateBin",
        "category": "Produktivitas",
        "port": 22665,
        "ramEstimateMB": 64,
        "registry": ("hub", "privatebin/nginx-fpm-alpine", "PrivateBin/PrivateBin", ""),
        "gh_repo": "PrivateBin/PrivateBin",
        "site": "privatebin.info",
        "developer": "PrivateBin",
        "icon": "lock",
        "accent": "#2E7D32",
        "tagline": "Berbagi potongan teks dan kredensial sementara terenkripsi zero-knowledge.",
        "ports": [(0, 8080, "tcp")],
        "volumes": [("data0", "/srv/data")],
        "gh_icons": [
            "https://raw.githubusercontent.com/PrivateBin/PrivateBin/master/img/apple-touch-icon.png",
            "https://raw.githubusercontent.com/PrivateBin/PrivateBin/master/img/favicon.ico",
        ],
        "tips": "Semua enkripsi dilakukan di browser klien sehingga server tidak pernah membaca isi catatan.",
    },
    {
        "id": "umami",
        "name": "Umami Analytics",
        "category": "Analitik",
        "port": 22670,
        "ramEstimateMB": 256,
        "registry": ("ghcr", "umami-software/umami", "umami-software/umami", ""),
        "gh_repo": "umami-software/umami",
        "site": "umami.is",
        "developer": "Umami Software",
        "icon": "bar-chart-3",
        "accent": "#000000",
        "tagline": "Analitik kunjungan situs web yang cepat, ringan, dan ramah privasi.",
        "ports": [(0, 3000, "tcp")],
        "depends_on": ["db"],
        "envs": [
            ("APP_SECRET", SECRET),
            ("DATABASE_URL", f"postgresql://umami:{SECRET}@db:5432/umami"),
        ],
        "companions": [
            {
                "service": "db",
                "ref": "postgres",
                "envs": [
                    ("POSTGRES_USER", "umami"),
                    ("POSTGRES_PASSWORD", SECRET),
                    ("POSTGRES_DB", "umami"),
                ],
                "volumes": [("dbdata", "/var/lib/postgresql")],
            },
        ],
        "gh_icons": [
            "https://raw.githubusercontent.com/umami-software/umami/master/src/app/favicon.ico",
        ],
        "tips": "Login bawaan pertama Umami adalah admin / umami — segera ubah kata sandi pada pengaturan profil.",
    },
]


def resolve_app(spec: dict[str, Any], companion_cache: dict[str, dict[str, Any]]) -> dict[str, Any]:
    kind, repo, gh_repo, suffix = spec["registry"]
    if kind == "ghcr":
        resolved = resolve_ghcr(repo, gh_repo)
    else:
        resolved = resolve_docker_hub(repo, gh_repo, suffix)

    image_ref = resolved["image_ref"]
    if not FULL_IMAGE_RE.match(image_ref):
        raise RuntimeError(f"{spec['id']}: image ref '{image_ref}' melanggar format tag stabil terpin")

    companions: dict[str, str] = {"self": image_ref}
    for comp in spec.get("companions", []):
        ref = comp["ref"]
        if ref == "self" or ref in companions:
            continue
        if ref == "immich-ml":
            ml = resolve_ghcr("immich-app/immich-machine-learning", "immich-app/immich", force_tag=resolved["tag"])
            companions[ref] = ml["image_ref"]
        elif ref == "immich-postgres":
            pg = resolve_immich_postgres(resolved["tag"])
            companions[ref] = pg["image_ref"]
        else:
            companions[ref] = companion_cache[ref]["image_ref"]

    icon_bytes, ext, icon_src_url = fetch_official_icon(spec["id"], spec["site"], spec.get("gh_icons", []))
    icon_filename = f"{spec['id']}.{ext}"
    (BUNDLED_DIR / icon_filename).write_bytes(icon_bytes)
    icon_sha = hashlib.sha256(icon_bytes).hexdigest()

    compose_yaml = build_compose(spec, image_ref, companions)
    # Guard against forbidden host access patterns checked by store_test.go
    for forbidden in ("docker.sock", "privileged:", "network_mode:", "cap_add:", "devices:"):
        if forbidden in compose_yaml:
            raise RuntimeError(f"{spec['id']}: compose mengandung pola terlarang '{forbidden}'")

    app_entry: dict[str, Any] = {
        "id": spec["id"],
        "name": spec["name"],
        "category": spec["category"],
        "tagline": spec["tagline"],
        "description": f"{spec['tagline']} Versi {resolved['tag']}. Situs proyek: https://{spec['site']}",
        "developer": spec["developer"],
        "author": spec["gh_repo"],
        "iconUrl": f"/catalog-icons/{icon_filename}",
        "icon": spec["icon"],
        "accent": spec["accent"],
        "image": image_ref,
        "port": int(spec["port"]),
        "ramEstimateMB": int(spec["ramEstimateMB"]),
        "installed": False,
        "status": "available",
        "composeYaml": compose_yaml,
        "recentLogs": [],
        "updatedAt": "",
        "storeId": "kidea-official",
        "trustTier": "official",
        "scheme": spec.get("scheme", "http"),
        "indexPath": spec.get("indexPath", "/"),
        "architectures": resolved["arch"],
        "tipsBeforeInstall": spec["tips"],
        "beginnerTip": spec["tips"],
    }
    if spec.get("featured"):
        app_entry["featured"] = True

    source_entry = {
        "website": f"https://{spec['site']}",
        "logo": icon_src_url,
        "sha256": icon_sha,
        "release": resolved["source"],
    }
    return {"id": spec["id"], "app": app_entry, "source": source_entry, "tag": resolved["tag"], "arch": resolved["arch"]}


def main() -> int:
    catalog = json.loads(CATALOG_PATH.read_text(encoding="utf-8"))
    sources = json.loads(SOURCES_PATH.read_text(encoding="utf-8"))

    print("==> Resolving shared companion base images...")
    companion_cache = {
        "valkey": resolve_docker_hub("valkey/valkey", "valkey-io/valkey"),
        "mariadb": resolve_docker_hub("library/mariadb", "MariaDB/server"),
        "mysql": resolve_docker_hub("library/mysql", "mysql/mysql-server"),
        "postgres": resolve_docker_hub("library/postgres", "postgres/postgres", "alpine"),
    }
    for k, v in companion_cache.items():
        print(f"    companion {k}: {v['image_ref']} ({v['arch']})")

    print(f"==> Resolving {len(APP_SPECS)} essential apps...")
    results: list[dict[str, Any]] = []
    errors: list[tuple[str, str]] = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        future_map = {pool.submit(resolve_app, spec, companion_cache): spec["id"] for spec in APP_SPECS}
        for fut in concurrent.futures.as_completed(future_map):
            aid = future_map[fut]
            try:
                res = fut.result()
                results.append(res)
                print(f"    OK   {aid:16s} {res['tag']:18s} arch={res['arch']}")
            except Exception as exc:
                errors.append((aid, str(exc)))
                print(f"    FAIL {aid:16s} {exc}", file=sys.stderr)

    if errors:
        print(f"\nAborting: {len(errors)} apps failed resolution.", file=sys.stderr)
        return 1

    # Preserve APP_SPECS ordering and additively update/append without removing existing apps
    res_by_id = {r["id"]: r for r in results}
    target_ids = [s["id"] for s in APP_SPECS]
    existing_apps = [a for a in catalog.get("apps", []) if a.get("id") not in res_by_id]
    new_apps = [res_by_id[aid]["app"] for aid in target_ids]
    catalog["apps"] = existing_apps + new_apps

    for aid in target_ids:
        sources[aid] = res_by_id[aid]["source"]

    CATALOG_PATH.write_text(json.dumps(catalog, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    SOURCES_PATH.write_text(json.dumps(sources, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    print(f"\n==> Updated catalog.json: {len(existing_apps)} existing + {len(new_apps)} new = {len(catalog['apps'])} bundled apps")
    print(f"==> Updated sources.json: {len(sources)} source provenance entries")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
