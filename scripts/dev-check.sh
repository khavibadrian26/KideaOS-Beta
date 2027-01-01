#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PYTHON_BIN="$(command -v python3 || command -v python)"

echo "==> 1/8 go vet ./..."
(cd "$ROOT/kidead" && go vet ./...)

echo "==> 2/8 linux/amd64 & linux/arm64 go vet + compile check"
tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT
for target_arch in amd64 arm64; do
  (
    cd "$ROOT/kidead" &&
    CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go vet ./... &&
    CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -o "$tmp_dir/kidead-${target_arch}" . &&
    CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -o "$tmp_dir/kidea-helper-${target_arch}" ./cmd/kidea-helper
  )
done

echo "==> 3/8 go test -count=1 ./..."
(cd "$ROOT/kidead" && go test -count=1 ./...)

echo "==> 4/8 SPDX header, bundled assets & multi-platform checks"
(cd "$ROOT" && "$PYTHON_BIN" scripts/add-spdx.py --check && "$PYTHON_BIN" scripts/pack-bundled-apps.py --check && "$PYTHON_BIN" scripts/generate-core-matrix.py --check && "$PYTHON_BIN" iso/test-hybrid-iso.py && "$PYTHON_BIN" images/arm64/rpi/test-rpi-builder.py && "$PYTHON_BIN" images/arm64/rk3588/test-rk3588-builder.py && "$PYTHON_BIN" images/vm/test-vm-builder.py && "$PYTHON_BIN" scripts/test-image-manifest.py && "$PYTHON_BIN" scripts/release-readiness.py --check)

echo "==> 5/8 tsc --noEmit"
(cd "$ROOT/web" && node node_modules/typescript/bin/tsc --noEmit)

echo "==> 6/8 vite build"
(cd "$ROOT/web" && node node_modules/vite/bin/vite.js build)

echo "==> 7/8 preview-transfer.mjs"
(cd "$ROOT" && node tests/preview-transfer.mjs)

echo "==> 8/8 test-installer.py"
(cd "$ROOT" && "$PYTHON_BIN" scripts/test-installer.py)

echo "ALL DEV CHECKS PASSED"
