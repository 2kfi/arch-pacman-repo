# pacman-cache

A multi-architecture, high-performance Pacman Cache and Proxy server written in Go.

It acts as a drop-in caching proxy for Arch Linux (`x86_64`) and Arch Linux ARM (`aarch64`, `armv7h`, etc.) repositories, saving WAN bandwidth by caching immutable `.pkg.tar.zst` packages locally. It includes built-in protection against the thundering herd problem, SQLite-based deduplication across architectures, and transparent repository proxying.

## Features

- **Multi-Architecture Deduplication**: Automatically shares physical files between architectures (e.g. `any` packages) using SHA256 Content-Addressable Storage (CAS).
- **Thundering Herd Protection**: Uses `singleflight` request coalescing. If 20 machines request the same uncached package, only 1 upstream download happens while streaming bytes simultaneously to all 20 clients.
- **Failover Mirroring**: Specify fallback mirrors per architecture. If the primary upstream mirror goes offline, the proxy seamlessly fails over to the next mirror.
- **Data Integrity**: Enforces SHA256 hashing during the byte stream. Incomplete or corrupted downloads are never cached.
- **Signatures & Partial Downloads**: Fully supports `.sig` signature verification and HTTP `206 Partial Content` (Range requests) for download resumption and parallel downloading.
- **Prometheus Metrics**: Built-in `/metrics` endpoint to monitor WAN bytes saved and active streams.
- **Custom Unsynced Packages**: Drop custom packages into `data/unsynced/`, and a background chron job will atomically move them and rebuild the local repo via `repo-add`.

## Quick Start

Create your configuration:

```bash
cp .env.example .env
```

Start the multi-arch container using Docker Compose:

```bash
docker compose up -d --build
```

### Client Setup

On your Arch Linux client machines, edit `/etc/pacman.d/mirrorlist` to place your new cache server at the very top:

```ini
Server = http://<server-ip>:8080/$arch/$repo
```

Fallback upstream mirrors are defined in the server's `.env` configuration file, so you do not need to configure them on every client.

## Environment Variables

| Variable | Description | Default |
| --- | --- | --- |
| `PORT` | Listening port for the proxy server | `8080` |
| `ENABLED_ARCHES` | Comma-separated list of active architectures | `x86_64,aarch64,armv7h` |
| `MIRRORS_X86_64` | Upstream mirrors for x86_64 | `https://geo.mirror.pkgbuild.com,...` |
| `MIRRORS_AARCH64`| Upstream mirrors for aarch64 | `http://mirror.archlinuxarm.org,...` |
| `DATA_DIR` | Directory to store the SQLite DB and cache files | `/app/data` |
| `SYNC_CRON` | Cron schedule to process custom packages in `unsynced/` | `@every 1h` |

## Metrics

Exposed Prometheus metrics (`GET /metrics`):
- `pacman_cache_hits_total`
- `pacman_cache_misses_total`
- `pacman_bytes_served_from_cache_total` (WAN Bandwidth Saved)
- `pacman_bytes_downloaded_upstream_total`
- `pacman_active_streams`
