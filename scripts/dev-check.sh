#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "==> 1/5 go vet ./..."
(cd "$ROOT/kidead" && go vet ./...)

echo "==> 2/5 go test -count=1 ./..."
(cd "$ROOT/kidead" && go test -count=1 ./...)

echo "==> 3/5 tsc --noEmit"
(cd "$ROOT/web" && node node_modules/typescript/bin/tsc --noEmit)

echo "==> 4/5 vite build"
(cd "$ROOT/web" && node node_modules/vite/bin/vite.js build)

echo "==> 5/5 preview-transfer.mjs"
(cd "$ROOT" && node tests/preview-transfer.mjs)

echo "ALL DEV CHECKS PASSED"
