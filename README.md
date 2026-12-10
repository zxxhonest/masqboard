# MasqBoard

[简体中文](./README.cn.md) | English

**MasqBoard** is a lightweight, zero-database **Web Management & Monitoring Console for Dnsmasq**, built with **Golang + Vue 3**. It compiles into a single self-contained binary for systemd-based Linux hosts (Ubuntu / Debian), safely patches `/etc/dnsmasq.conf`, and monitors real-time DNS latency, cache hit rate, and DHCP leases via `journald`.

![dashboard](dashboard.png)

---

## Features

- **Zero Database, Single Binary**: Vue 3 frontend assets are embedded via Go `embed.FS`. `/etc/dnsmasq.conf` is the single source of truth for configuration, while metrics and recent query logs live in bounded memory (automatically warmed up from `journald` on startup).
- **Lossless Partial Config Editing**: Preserves comments, blank lines, and unmanaged directives in `/etc/dnsmasq.conf`. UI changes are staged first, previewed as a diff, and applied in one click: **Mutex + `flock` → in-place patch → `dnsmasq --test` validation → `.bak` backup → atomic `rename` → service restart**.
- **Dashboard & Latency Analytics**:
  - Response distribution (Cached, Local Rules, Upstream, NXDOMAIN, Blocked, Failed/Timeout).
  - Query latency histogram and `P50 / P95 / P99` percentiles (via `journald` microsecond timestamps + `log-queries=extra` serial pairing).
  - QPS & cache hit-rate trends, Top domains, Top clients (enriched with DHCP hostnames), upstream performance comparison, and Top NXDOMAIN queries.
- **DNS & DHCP Management**:
  - Upstream DNS servers (`server=`) with per-domain routing and one-click latency probing.
  - Static records & domain blocking (`host-record`, `address`, `cname`, `0.0.0.0` block).
  - DHCP address pools (`dhcp-range`), static IP bindings (`dhcp-host`, with one-click pin from active leases), DHCP options (`dhcp-option`), and live lease viewer.
- **Query Logs & Live Tail**: Multi-filter search over the in-memory ring buffer plus real-time WebSocket streaming (`/api/v1/logs/stream`) and quick pin/block actions.
- **Service Control & Diagnostics**: `systemd` start/stop/restart, `SIGHUP` reload & cache flush, raw config editor with `.bak` rollback, and a built-in DNS lookup diagnostic tool.
- **Bilingual UI**: Instant English / Chinese switching in the top bar.
- **`--mock` Mode**: Run locally without Dnsmasq or `systemd` using simulated config, leases, and live query traffic.

---

## Prerequisites (Production)

To enable microsecond latency and cache hit-rate statistics:

1. Enable extended query logging: `log-queries=extra` (can be toggled under **DNS Configuration → General & Security**).
2. Keep logging routed to `systemd-journald` (do **not** set `log-facility` to a standalone file path).

---

## Quick Start (Mock Mode)

Requirements: Go 1.21+, Node.js 18+.

```bash
# 1. Build frontend assets
cd web
npm install
npm run build
cd ..

# 2. Run server in mock mode
go run ./cmd/server --mock --listen 127.0.0.1:18080
```

Open `http://127.0.0.1:18080` in your browser.

---

## Build & Deploy on Ubuntu / Debian

```bash
# Build frontend and cross-compile Linux binary
cd web && npm install && npm run build && cd ..
GOOS=linux GOARCH=amd64 go build -o masqboard ./cmd/server

# Install binary & systemd service on target host
sudo install -m 0755 masqboard /usr/local/bin/masqboard
sudo cp deploy/masqboard.service /etc/systemd/system/masqboard.service
sudo systemctl daemon-reload
sudo systemctl enable --now masqboard
```

---

## CLI Flags & Environment Variables

| Flag | Env Var | Default | Description |
| :--- | :--- | :--- | :--- |
| `--listen` | `MASQBOARD_LISTEN` | `:8080` | HTTP listen address |
| `--conf` | `MASQBOARD_CONF` | `/etc/dnsmasq.conf` | Path to `dnsmasq.conf` |
| `--lease-file` | `MASQBOARD_LEASES` | `/var/lib/misc/dnsmasq.leases` | Fallback path to `dnsmasq.leases` |
| `--lock-file` | `MASQBOARD_LOCK` | `/run/masqboard.lock` | File lock path for config writes |
| `--dnsmasq-bin` | `DNSMASQ_BIN` | `dnsmasq` | Path to `dnsmasq` binary (`--test`) |
| `--service` | `DNSMASQ_SERVICE` | `dnsmasq` | `systemd` unit name |
| `--mock` | `MASQBOARD_MOCK` | `false` (`true` on Windows) | Enable mock mode |
| `--warmup` | - | `24h` | `journald` lookback window on startup |
| `--ring-size` | - | `50000` | In-memory query log ring buffer size |
| `--password` | `MASQBOARD_PASSWORD` | `""` | Optional admin password |

---

## License

Released under the [MIT License](./LICENSE). Feel free to copy, modify, and use it in any personal or commercial project.
