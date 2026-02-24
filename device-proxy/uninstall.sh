#!/bin/bash
set -euo pipefail

# reasonlayer uninstaller

# Require root
if [ "$(id -u)" -ne 0 ]; then
    echo "Error: uninstaller must be run as root" >&2
    echo "Usage: sudo bash uninstall.sh" >&2
    exit 1
fi

echo "Uninstalling reasonlayer..."

# Run reasonlayer uninstall (removes service, CA, firewall, user, config)
if command -v reasonlayer &>/dev/null; then
    reasonlayer uninstall
else
    echo "Warning: reasonlayer binary not found, skipping uninstall command" >&2
fi

# Remove binary
echo "Removing binary..."
rm -f /usr/local/bin/reasonlayer

echo "reasonlayer uninstalled successfully."
