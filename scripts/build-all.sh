#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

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

echo "==> Building KIDEA OS v${VERSION} (${COMMIT_SHORT}, dirty=${DIRTY})"

if [[ ! -d "$ROOT/web/node_modules" ]]; then
  echo "==> Installing frontend dependencies (npm ci)..."
  (cd "$ROOT/web" && npm ci)
fi

echo "==> Typechecking and building web UI..."
(cd "$ROOT/web" && node node_modules/typescript/bin/tsc --noEmit && node node_modules/vite/bin/vite.js build)

DIST_DIR="$ROOT/dist-linux"
mkdir -p "$DIST_DIR"
LDFLAGS="-s -w -X kidead/internal/buildinfo.Version=${VERSION} -X kidead/internal/buildinfo.Commit=${COMMIT_SHORT} -X kidead/internal/buildinfo.BuildTime=${BUILT_AT}"

echo "==> Building dist-linux/kidead and dist-linux/kidea-helper (linux/amd64, CGO_ENABLED=0)..."
(cd "$ROOT/kidead" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$DIST_DIR/kidead" .)
(cd "$ROOT/kidead" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$DIST_DIR/kidea-helper" ./cmd/kidea-helper)
chmod +x "$DIST_DIR/kidead" "$DIST_DIR/kidea-helper"

rm -rf "$DIST_DIR/web/dist"
mkdir -p "$DIST_DIR/web"
cp -R "$ROOT/web/dist" "$DIST_DIR/web/dist"

export KIDEA_VERSION="$VERSION" KIDEA_COMMIT="$COMMIT_SHORT" KIDEA_COMMIT_FULL="$COMMIT_FULL" KIDEA_DIRTY="$DIRTY" KIDEA_BUILT_AT="$BUILT_AT"
python3 - <<'PY'
import hashlib, json, os, pathlib

dist = pathlib.Path("dist-linux")
files = []
for fixed in ("kidead", "kidea-helper", "README.md", "test-kidea-linux.sh"):
    p = dist / fixed
    if p.is_file():
        files.append(p)
files.extend(p for p in (dist / "web" / "dist").rglob("*") if p.is_file())

records = []
for p in files:
    rel = p.relative_to(dist).as_posix()
    sha = hashlib.sha256(p.read_bytes()).hexdigest()
    records.append({"path": rel, "sizeBytes": p.stat().st_size, "sha256": sha})
records.sort(key=lambda r: r["path"])

(dist / "SHA256SUMS").write_text(
    "\n".join(f"{r['sha256']}  {r['path']}" for r in records) + "\n",
    encoding="utf-8",
    newline="\n",
)
manifest = {
    "product": "KIDEA OS",
    "version": os.environ["KIDEA_VERSION"],
    "commit": os.environ["KIDEA_COMMIT"],
    "commitFull": os.environ["KIDEA_COMMIT_FULL"],
    "dirty": os.environ["KIDEA_DIRTY"] == "true",
    "builtAt": os.environ["KIDEA_BUILT_AT"],
    "target": "linux/amd64",
    "artifacts": records,
}
(dist / "manifest.json").write_text(
    json.dumps(manifest, indent=2) + "\n",
    encoding="utf-8",
    newline="\n",
)
print(f"==> Done: dist-linux/kidead + dist-linux/kidea-helper + {len(records)} checksummed files written to dist-linux/manifest.json & SHA256SUMS")
PY
