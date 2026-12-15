#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "==> 1/7 go vet ./..."
(cd "$ROOT/kidead" && go vet ./...)

echo "==> 2/7 linux/amd64 go vet & kidea-helper compile check"
tmp_helper="$(mktemp)"
trap 'rm -f "$tmp_helper"' EXIT
(cd "$ROOT/kidead" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go vet ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$tmp_helper" ./cmd/kidea-helper)

echo "==> 3/7 go test -count=1 ./..."
(cd "$ROOT/kidead" && go test -count=1 ./...)

echo "==> 4/7 SPDX header check"
(cd "$ROOT" && python3 scripts/add-spdx.py --check)

echo "==> 5/7 tsc --noEmit"
(cd "$ROOT/web" && node node_modules/typescript/bin/tsc --noEmit)

echo "==> 6/7 vite build"
(cd "$ROOT/web" && node node_modules/vite/bin/vite.js build)

echo "==> 7/7 preview-transfer.mjs"
(cd "$ROOT" && node tests/preview-transfer.mjs)

echo "ALL DEV CHECKS PASSED"
