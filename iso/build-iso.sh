#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
base=debian-13.8.0-amd64-netinst.iso
if [[ ! -f "$base" ]]; then
  curl --fail --location --retry 2 -o "$base" "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/$base"
fi
(cd ../web && npm ci && npm run build)
VERSION="$(tr -d '[:space:]' < ../VERSION 2>/dev/null || echo 0.3.0)"
COMMIT="$(git rev-parse --short=12 HEAD 2>/dev/null || echo dev)"
LDFLAGS="-s -w -X kidead/internal/buildinfo.Version=${VERSION} -X kidead/internal/buildinfo.Commit=${COMMIT}"
(cd ../kidead && go test ./... && \
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="$LDFLAGS" -o ../iso/kidead-v0.3.0-amd64 . && \
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="$LDFLAGS" -o ../iso/kidea-helper-v0.3.0-amd64 ./cmd/kidea-helper)
python3 bundle.py
python3 make-installer.py
