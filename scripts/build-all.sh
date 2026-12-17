#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ARCH_ARG="all"
SKIP_WEB_INSTALL=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch)
      ARCH_ARG="${2:-}"
      shift 2
      ;;
    --arch=*)
      ARCH_ARG="${1#*=}"
      shift
      ;;
    --skip-web-install)
      SKIP_WEB_INSTALL=1
      shift
      ;;
    *)
      echo "Unknown option: $1 (supported: --arch all|amd64|arm64, --skip-web-install)" >&2
      exit 1
      ;;
  esac
done

case "$ARCH_ARG" in
  all) TARGET_ARCHES=("amd64" "arm64") ;;
  amd64|arm64) TARGET_ARCHES=("$ARCH_ARG") ;;
  *)
    echo "Unsupported --arch: $ARCH_ARG (expected: all, amd64, arm64)" >&2
    exit 1
    ;;
esac

PYTHON_BIN="$(command -v python3 || command -v python || true)"
if [[ -z "$PYTHON_BIN" ]]; then
  echo "python3 or python is required to package release archives." >&2
  exit 1
fi

VERSION="$(tr -d '[:space:]' < "$ROOT/VERSION")"
if [[ -z "$VERSION" ]]; then
  echo "VERSION file is empty" >&2
  exit 1
fi

COMMIT_SHORT="$(git rev-parse --short=12 HEAD)"
COMMIT_FULL="$(git rev-parse HEAD)"
DIRTY=false
if [[ -n "$(git status --porcelain)" ]]; then
  DIRTY=true
fi
BUILT_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "==> Building KIDEA OS v${VERSION} (${COMMIT_SHORT}, dirty=${DIRTY}, arches=${TARGET_ARCHES[*]})"

if [[ "$SKIP_WEB_INSTALL" -eq 0 && ! -d "$ROOT/web/node_modules" ]]; then
  echo "==> Installing frontend dependencies (npm ci)..."
  (cd "$ROOT/web" && npm ci)
fi

echo "==> Typechecking and building web UI..."
(cd "$ROOT/web" && node node_modules/typescript/bin/tsc --noEmit && node node_modules/vite/bin/vite.js build)

DIST_DIR="$ROOT/dist-linux"
mkdir -p "$DIST_DIR"
rm -rf "$DIST_DIR/web/dist"
mkdir -p "$DIST_DIR/web"
cp -R "$ROOT/web/dist" "$DIST_DIR/web/dist"

LDFLAGS="-s -w -X kidead/internal/buildinfo.Version=${VERSION} -X kidead/internal/buildinfo.Commit=${COMMIT_SHORT} -X kidead/internal/buildinfo.BuildTime=${BUILT_AT}"

for target_arch in "${TARGET_ARCHES[@]}"; do
  arch_dir="$DIST_DIR/linux-${target_arch}"
  mkdir -p "$arch_dir"
  echo "==> Building linux/${target_arch} binaries (CGO_ENABLED=0)..."
  (cd "$ROOT/kidead" && CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -ldflags "$LDFLAGS" -o "$arch_dir/kidead" .)
  (cd "$ROOT/kidead" && CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -ldflags "$LDFLAGS" -o "$arch_dir/kidea-helper" ./cmd/kidea-helper)
  chmod +x "$arch_dir/kidead" "$arch_dir/kidea-helper"

  "$PYTHON_BIN" "$ROOT/scripts/package-release.py" \
    --arch "$target_arch" \
    --version "$VERSION" \
    --commit "$COMMIT_SHORT" \
    --commit-full "$COMMIT_FULL" \
    --dirty "$DIRTY" \
    --built-at "$BUILT_AT" \
    --kidead "$arch_dir/kidead" \
    --helper "$arch_dir/kidea-helper" \
    --web-dist "$DIST_DIR/web/dist" \
    --systemd-dir "$ROOT/iso" \
    --installer "$ROOT/scripts/install-kidea.sh" \
    --output "$DIST_DIR/kidea-os-linux-${target_arch}.tar.gz"

  if [[ "$target_arch" == "amd64" ]]; then
    cp -f "$arch_dir/kidead" "$DIST_DIR/kidead"
    cp -f "$arch_dir/kidea-helper" "$DIST_DIR/kidea-helper"
    chmod +x "$DIST_DIR/kidead" "$DIST_DIR/kidea-helper"
  fi
done

export KIDEA_VERSION="$VERSION" KIDEA_COMMIT="$COMMIT_SHORT" KIDEA_COMMIT_FULL="$COMMIT_FULL" KIDEA_DIRTY="$DIRTY" KIDEA_BUILT_AT="$BUILT_AT" KIDEA_ARCHES="${TARGET_ARCHES[*]}"
"$PYTHON_BIN" - <<'PY'
import hashlib, json, os, pathlib

dist = pathlib.Path("dist-linux")
arches = os.environ["KIDEA_ARCHES"].split()
files = []
fixed_names = ["README.md", "test-kidea-linux.sh"]
if "amd64" in arches:
    fixed_names.extend(["kidead", "kidea-helper"])
for fixed in fixed_names:
    p = dist / fixed
    if p.is_file():
        files.append(p)
for arch in arches:
    for rel in (
        f"linux-{arch}/kidead",
        f"linux-{arch}/kidea-helper",
        f"kidea-os-linux-{arch}.tar.gz",
        f"kidea-os-linux-{arch}.tar.gz.sha256",
    ):
        p = dist / rel
        if p.is_file():
            files.append(p)
files.extend(p for p in (dist / "web" / "dist").rglob("*") if p.is_file())

records = []
seen = set()
for p in files:
    rel = p.relative_to(dist).as_posix()
    if rel in seen:
        continue
    seen.add(rel)
    sha = hashlib.sha256(p.read_bytes()).hexdigest()
    records.append({"path": rel, "sizeBytes": p.stat().st_size, "sha256": sha})
records.sort(key=lambda r: r["path"])

(dist / "SHA256SUMS").write_text(
    "\n".join(f"{r['sha256']}  {r['path']}" for r in records) + "\n",
    encoding="utf-8",
    newline="\n",
)
target_labels = [f"linux/{a}" for a in arches]
manifest = {
    "product": "KIDEA OS",
    "version": os.environ["KIDEA_VERSION"],
    "commit": os.environ["KIDEA_COMMIT"],
    "commitFull": os.environ["KIDEA_COMMIT_FULL"],
    "dirty": os.environ["KIDEA_DIRTY"] == "true",
    "builtAt": os.environ["KIDEA_BUILT_AT"],
    "target": ",".join(target_labels),
    "targets": target_labels,
    "artifacts": records,
}
(dist / "manifest.json").write_text(
    json.dumps(manifest, indent=2) + "\n",
    encoding="utf-8",
    newline="\n",
)
print(f"==> Done: built {target_labels} + {len(records)} checksummed artifacts written to dist-linux/manifest.json & SHA256SUMS")
PY
