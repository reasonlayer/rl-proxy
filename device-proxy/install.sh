#!/bin/bash
set -euo pipefail

# reasonlayer installer
# Usage:
#   curl -fsSL https://install.reasonlayer.com/reasonlayer | bash -s -- --proxy-token TOKEN
#   curl -fsSL https://install.reasonlayer.com/reasonlayer | bash -s -- --version 0.1.2 --proxy-token TOKEN

DOWNLOAD_BASE="${DOWNLOAD_BASE:-https://install.reasonlayer.com/reasonlayer}"
INSTALL_DIR="/usr/local/bin"
DEFAULT_CONVEX_URL="https://api.reasonlayer.com"

# Parse arguments
CONVEX_URL="$DEFAULT_CONVEX_URL"
PROXY_TOKEN=""
OPENCLAW_HOME=""
VERSION=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --convex-url)
            CONVEX_URL="$2"
            shift 2
            ;;
        --proxy-token)
            PROXY_TOKEN="$2"
            shift 2
            ;;
        --openclaw-home)
            OPENCLAW_HOME="$2"
            shift 2
            ;;
        --version)
            VERSION="$2"
            shift 2
            ;;
        *)
            echo "Unknown argument: $1" >&2
            exit 1
            ;;
    esac
done

if [ -z "$PROXY_TOKEN" ]; then
    echo "Error: --proxy-token is required" >&2
    exit 1
fi

# Resolve release channel path
if [ -n "$VERSION" ]; then
    VERSION="${VERSION#v}"
    if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "Error: --version must be semver (e.g. 0.1.2 or v0.1.2)" >&2
        exit 1
    fi
    DOWNLOAD_BASE="${DOWNLOAD_BASE}/v${VERSION}"
fi

# Detect OS and architecture
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH="amd64" ;;
    aarch64) ARCH="arm64" ;;
    arm64)   ARCH="arm64" ;;
    *)
        echo "Error: unsupported architecture: $ARCH" >&2
        exit 1
        ;;
esac

case "$OS" in
    linux|darwin) ;;
    *)
        echo "Error: unsupported OS: $OS" >&2
        exit 1
        ;;
esac

echo "Detected: ${OS}/${ARCH}"

# Require root
if [ "$(id -u)" -ne 0 ]; then
    echo "Error: installer must be run as root" >&2
    echo "Usage: curl -fsSL ... | sudo bash -s -- --proxy-token TOKEN" >&2
    exit 1
fi

# Create temp directory
TMPDIR=$(mktemp -d)
trap "rm -rf $TMPDIR" EXIT

BINARY_NAME="reasonlayer-${OS}-${ARCH}"
CHECKSUM_NAME="${BINARY_NAME}.sha256"

# Download binary and checksum
echo "Downloading ${BINARY_NAME}..."
curl -fsSL "${DOWNLOAD_BASE}/${BINARY_NAME}" -o "${TMPDIR}/${BINARY_NAME}"
curl -fsSL "${DOWNLOAD_BASE}/${CHECKSUM_NAME}" -o "${TMPDIR}/${CHECKSUM_NAME}"

# Verify checksum
echo "Verifying checksum..."
cd "$TMPDIR"
if command -v sha256sum &>/dev/null; then
    sha256sum -c "${CHECKSUM_NAME}"
elif command -v shasum &>/dev/null; then
    shasum -a 256 -c "${CHECKSUM_NAME}"
else
    echo "Warning: no sha256sum or shasum found, skipping checksum verification" >&2
fi
cd - >/dev/null

# Install binary
mkdir -p "${INSTALL_DIR}"
echo "Installing to ${INSTALL_DIR}/reasonlayer..."
install -m 0755 "${TMPDIR}/${BINARY_NAME}" "${INSTALL_DIR}/reasonlayer"

# Run reasonlayer install
echo "Running reasonlayer install..."
INSTALL_ARGS=(--convex-url "$CONVEX_URL" --proxy-token "$PROXY_TOKEN")
if [ -n "$OPENCLAW_HOME" ]; then
    INSTALL_ARGS+=(--openclaw-home "$OPENCLAW_HOME")
fi

reasonlayer install "${INSTALL_ARGS[@]}"

echo ""
echo "reasonlayer installed successfully!"
echo "Next steps:"
echo "1) Restart OpenClaw Gateway so it loads NODE_EXTRA_CA_CERTS."
echo "2) Start proxy interception: sudo reasonlayer start"
echo "3) Check status: reasonlayer status"
