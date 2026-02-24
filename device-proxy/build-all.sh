#!/bin/bash
set -euo pipefail

# Cross-compile reasonlayer for all supported platforms

PLATFORMS=(
    "linux/amd64"
    "linux/arm64"
    "darwin/amd64"
    "darwin/arm64"
)

VERSION="${VERSION:-dev}"
LDFLAGS="-s -w -X main.Version=${VERSION}"

for PLATFORM in "${PLATFORMS[@]}"; do
    OS="${PLATFORM%/*}"
    ARCH="${PLATFORM#*/}"
    OUTPUT="reasonlayer-${OS}-${ARCH}"

    echo "Building ${OUTPUT}..."
    CGO_ENABLED=0 GOOS="$OS" GOARCH="$ARCH" go build -ldflags "$LDFLAGS" -o "$OUTPUT" .

    # Generate checksum
    if command -v sha256sum &>/dev/null; then
        sha256sum "$OUTPUT" > "${OUTPUT}.sha256"
    elif command -v shasum &>/dev/null; then
        shasum -a 256 "$OUTPUT" > "${OUTPUT}.sha256"
    fi

    echo "  -> ${OUTPUT} + ${OUTPUT}.sha256"
done

echo "Done. Built ${#PLATFORMS[@]} binaries."
