# rl-proxy

A device-level HTTPS proxy for [OpenClaw](https://openclaw.dev). Intercepts all outbound HTTPS traffic, audits it against your Reasonlayer policy, and optionally resolves credentials inline — without requiring changes to individual applications.

## How it works

After installation, the proxy:

1. Installs a system CA certificate so it can decrypt TLS traffic
2. Redirects all outbound port-443 traffic to itself via firewall rules (pf on macOS, iptables on Linux)
3. Inspects each request, records an audit event, and applies domain-based allow/deny rules from your Reasonlayer account
4. Forwards the request to the real destination (re-encrypted with the original server's certificate)

The proxy runs as an unprivileged system user. Only the initial installation and firewall setup require root.

## Requirements

- **macOS** 12+ or **Linux** (Debian/Ubuntu recommended)
- **OpenClaw Gateway** running on the same machine
- A **Reasonlayer proxy token** (from your Reasonlayer dashboard)
- Linux only: `ca-certificates` and `iptables` packages

## Quick install

```bash
curl -fsSL https://install.reasonlayer.com/reasonlayer | sudo bash -s -- --proxy-token YOUR_TOKEN
```

The installer will:
- Download and verify the `reasonlayer` binary for your platform
- Generate a local CA certificate and install it into the system trust store
- Configure firewall rules to redirect HTTPS traffic
- Inject `NODE_EXTRA_CA_CERTS` into your OpenClaw Gateway service so it trusts the proxy CA

### Options

| Flag | Description |
|------|-------------|
| `--proxy-token TOKEN` | **(Required)** Your Reasonlayer proxy token |
| `--convex-url URL` | Override the API base URL (default: `https://api.reasonlayer.com`) |
| `--openclaw-home PATH` | Override the OpenClaw state directory (auto-detected by default) |
| `--version 0.1.8` | Pin a specific release version |

## After install

The proxy is **intentionally kept stopped** after installation. OpenClaw must reload its environment to pick up the new `NODE_EXTRA_CA_CERTS` before traffic interception begins — otherwise OpenClaw's HTTPS requests will fail with certificate errors.

**1. Restart OpenClaw Gateway**

macOS:
```bash
openclaw gateway restart
```

Linux (system service):
```bash
sudo systemctl daemon-reload
sudo systemctl restart openclaw-gateway
```

Linux (user service):
```bash
systemctl --user daemon-reload
systemctl --user restart openclaw-gateway
```

**2. Start the proxy**

```bash
sudo reasonlayer start
```

`reasonlayer start` verifies that OpenClaw has the correct CA path loaded before enabling interception.

**3. Confirm it's running**

```bash
reasonlayer status
```

## Commands

| Command | Requires root | Description |
|---------|:---:|-------------|
| `reasonlayer start` | Yes | Enable traffic interception (after OpenClaw restart) |
| `reasonlayer status` | No | Show proxy, firewall, and CA status |
| `reasonlayer logs [-f]` | No | View proxy logs (follow with `-f`) |
| `reasonlayer sync` | Yes | Trigger an immediate domain-rules sync from Reasonlayer |
| `reasonlayer update` | Yes | Update the binary to the latest release |
| `reasonlayer uninstall` | Yes | Remove everything (service, CA, firewall rules) |
| `reasonlayer version` | No | Print the installed version |

## Configuration

The config file is written automatically during installation. You should not need to edit it manually.

| Platform | Path |
|----------|------|
| macOS | `/Library/Application Support/reasonlayer/config.json` |
| Linux | `/etc/reasonlayer/config.json` |

Key fields:

```json
{
  "convex_site_url": "https://api.reasonlayer.com",
  "transparent_port": 18443,
  "health_port": 18080,
  "body_size_limit": 10485760,
  "resolve_timeout": 5,
  "cert_cache_size": 200,
  "audit_flush_secs": 5,
  "domain_rules_poll_secs": 30
}
```

The health endpoint is available at `http://127.0.0.1:18080/healthz`.

## Uninstall

```bash
sudo reasonlayer uninstall
```

This removes the service, CA certificate, firewall rules, system user, and cleans `NODE_EXTRA_CA_CERTS` from your shell config.

## Building from source

Requires Go 1.22+.

**Build for the current platform:**

```bash
cd device-proxy
go build -o reasonlayer .
```

**Cross-compile all platforms:**

```bash
cd device-proxy
bash build-all.sh
```

Outputs: `reasonlayer-linux-amd64`, `reasonlayer-linux-arm64`, `reasonlayer-darwin-amd64`, `reasonlayer-darwin-arm64` (each with a `.sha256` checksum).

Set `VERSION` to embed a version string:

```bash
VERSION=0.1.8 bash build-all.sh
```

## Repository structure

```
rl-proxy/
├── device-proxy/       # Main proxy daemon (the `reasonlayer` binary)
│   ├── main.go         # Command dispatcher
│   ├── cmd_run.go      # Proxy service logic
│   ├── cmd_install.go  # Installation (CA, firewall, service, OpenClaw integration)
│   ├── cmd_start.go    # Start with OpenClaw CA verification
│   ├── cmd_uninstall.go
│   ├── config.go       # Config file handling
│   ├── service_darwin.go / service_linux.go
│   ├── firewall_darwin.go / firewall_linux.go
│   ├── catrust_darwin.go / catrust_linux.go
│   ├── helper_darwin.go   # Privileged pf helper (macOS)
│   ├── install.sh         # One-line installer script
│   ├── build-all.sh       # Cross-compile script
│   └── release.json       # Current version
└── credential-proxy/   # Standalone credential-scanning proxy (internal)
```

## How firewall interception works

**macOS**: Uses `pf` (packet filter). Installation adds an anchor to `/etc/pf.conf` and writes rules to `/etc/pf.anchors/com.reasonlayer.proxy` that redirect port 443 → transparent proxy port. The proxy user (`_reasonlayerproxy`) is excluded from redirection to prevent routing loops.

**Linux**: Uses `iptables`. Creates a `RL_DEVICEPROXY` chain in the `nat` table. Packets sent by the proxy process are excluded via `SO_MARK` (mark `1337`) to prevent loops.

## License

MIT
