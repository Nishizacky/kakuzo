#!/bin/sh
# Build kz as a single static binary (no external dependencies).
set -e

CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o kz .
mkdir -p dist
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
    os=${target%/*}
    arch=${target#*/}
    ext=""
    if [ "$os" = "windows" ]; then ext=".exe"; fi
    GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
        -o "dist/kz-${os}-${arch}${ext}" .
done
ls -lh kz dist/
