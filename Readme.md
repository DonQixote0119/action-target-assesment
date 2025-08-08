ActionTarget - Realtime Host Monitor
====================================

Overview
--------

ActionTarget is a lightweight Go service that pings one or more hosts on a configurable interval and serves a realtime dashboard over HTTP displaying latency and packet-loss metrics. It uses ICMP echo (via go-ping) and Server-Sent Events (SSE) to stream live updates to the browser.

Why Go and this design?
-----------------------

- Uses Go for performance, static binaries, and strong concurrency primitives (goroutines) to monitor many hosts efficiently.
- ICMP handled by `github.com/go-ping/ping` supporting unprivileged mode; systemd unit grants CAP_NET_RAW when needed.
- SSE for simplicity and compatibility (no WebSocket handshake, works behind most proxies) while providing realtime updates.
- Assets are embedded into the binary for a single-file deploy and simple `systemd` service.

Features
--------

- Realtime metrics: last RTT, average/min/max RTT, sent/received count, packet loss, online/offline state and last state change.
- Configurable via flags or YAML config file.
- Attractive dashboard with charts and status cards.
- Systemd unit for daemonization.

Quick start
-----------

Build and run:

```bash
make tidy build
./bin/actiontarget -hosts=1.1.1.1,8.8.8.8,example.com -port=8080 -interval=1s
```

Then open `http://localhost:8080`.

Command-line flags
------------------

- `-hosts`: comma-separated list of hosts/IPs to monitor
- `-port`: HTTP port for dashboard (default 8080)
- `-bind`: bind address (default `0.0.0.0`; use `127.0.0.1` for localhost-only)
- `-interval`: ping interval (e.g. `500ms`, `1s`)
- `-timeout`: per-ping timeout (default 2s)
- `-history`: window size for recent stats (currently used for packet loss calc baseline)
- `-up-threshold`: mark host UP if at least this many recent successes in window (default 3)
- `-down-threshold`: mark host DOWN if at least this many recent failures in window (default 3)
- `-config`: optional YAML config file

YAML config example
-------------------

```yaml
hosts: ["1.1.1.1", "8.8.8.8", "example.com"]
port: 8080
interval: 1s
timeout: 2s
history: 200
```

Run as a service (systemd)
--------------------------

```bash
make install
sudo useradd -r -s /usr/sbin/nologin actiontarget || true
sudo make service
sudo systemctl enable --now actiontarget
```

Security notes
--------------

- The service attempts unprivileged ICMP first. For raw ICMP, the systemd unit sets `CAP_NET_RAW`. Consider setting the binary capability instead: `sudo setcap cap_net_raw+ep /usr/local/bin/actiontarget`.
- The HTTP UI binds to `:8080` by default; use firewalling as needed.

Testing
-------

```bash
make test
```

Project layout
--------------

- `cmd/actiontarget`: main program and flag/config parsing
- `internal/monitor`: ping loop and metrics aggregation
- `internal/server`: embedded web UI, JSON and SSE endpoints
- `web`: static assets (embedded)
- `deploy`: systemd unit file


