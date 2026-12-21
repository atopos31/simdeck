# SimDeck

Modern pure-Go eSIM (GSMA SGP.22) manager and Starlink-inspired live cellular link telemetry dashboard for ZTE F50 / MU300 / U30 Air / V50 OpenWrt (`mu300-linux`) devices.

## Highlights

- **Pure Go SGP.22 Protocol Stack (`pkg/euicc`)**: 1-to-1 modern Go (`go 1.26.1`) translation of `estkme-group/lpac`'s `libeuicc` (`derutil`, `hexutil`, `tostr`, `es8p`, `es9p`, `es9p_errors`, `es10a`, `es10b`, `es10c`, `es10c_ex`, `es11`, plus high-level `DownloadProfile` / `ProcessNotification` / `DiscoverProfiles` orchestration). Uses zero CGO and only the Go standard library (`iter.Seq2`, `context.Context`, `encoding/json`, `crypto/sha256`, `net/http`).
- **Native `mu300-atd` IPC & Telemetry (`pkg/mu300`)**: Speaks directly to `mu300-atd`'s lock-protected FIFO & atomic answer-file protocol (`/run/mu300-at*`) without spawning shells or touching `/dev/stty_nr*`. Includes `AT+CCHO`/`AT+CGLA`/`AT+CCHC` APDU transport, eSTK Multi-SE (`SE0`/`SE1`) AID targeting, LTE/5G NR serving & neighbor cell RF parsing (`AT+SPENGMD` / `AT+SPQ5GNCELLEX`), `sipa_eth0` live throughput, thermal sensors, and `AT+COPS` carrier scanning/selection.
- **Starlink-Inspired Mission Control UI (`web/`)**: Built with React 19, TypeScript, Vite 6, Tailwind CSS v4, and shadcn/ui (Radix primitives), embedded into the single static Go binary via `embed.FS`. Features a live animated **F50 Terminal ↔ Serving Base Station + Neighbor Cell Radar** topology, real-time SSE throughput sparkline, eSIM profile management, streaming SGP.22 installation progress, and notification reporting.
- **Single-Binary OpenWrt Packaging (`packaging/openwrt/`)**: Ships as an OpenWrt `aarch64_generic` `.apk` (OpenWrt 25.x) and `.ipk` (OpenWrt 24.x) package with `procd` service, UCI config (`/etc/config/simdeck`), and LuCI menu entry (`Modem -> SimDeck eSIM`).

## Quick Start

### Run Locally in Demo Mode (macOS / Linux)

```bash
cd web && pnpm install && pnpm run build && cd ..
go run ./cmd/simdeck -demo -listen :8090
# Open http://localhost:8090
```

### Build Static `linux/arm64` Binary & OpenWrt Package

```bash
make test
make all
# Outputs:
#   dist/simdeck-linux-arm64
#   dist/simdeck_0.1.0-1_aarch64_generic.ipk
```

### Hardware Read-Only Probe on ZTE F50 (`mu300-linux`)

```bash
simdeck probe
```

### Install on OpenWrt 25.x (`apk`) or 24.x (`opkg`)

```sh
# OpenWrt 25.x (e.g. mu300-linux F50)
apk add --allow-untrusted simdeck-0.1.0-r1-aarch64_generic.apk

# OpenWrt 24.x
opkg install simdeck_0.1.0-1_aarch64_generic.ipk
```

Then open `http://192.168.77.1:8090` (or **LuCI → Modem → SimDeck eSIM**).

## Project Layout

- [`pkg/euicc/`](pkg/euicc) — Pure-Go 1-to-1 SGP.22 LPA core (importable library)
- [`pkg/mu300/`](pkg/mu300) — `mu300-atd` IPC client, AT APDU transport, Unisoc RF/net/thermal telemetry
- [`cmd/simdeck/`](cmd/simdeck) — HTTP/SSE server, CLI `probe` subcommand, embedded SPA
- [`web/`](web) — React 19 + TypeScript + Tailwind CSS v4 + shadcn/ui Starlink UI
- [`packaging/openwrt/`](packaging/openwrt) — `procd` init script, UCI config, LuCI view, OpenWrt `Makefile` & packager
