# roamr

[![Release](https://img.shields.io/github/v/release/sourabh-khot65/roamr?sort=semver)](https://github.com/sourabh-khot65/roamr/releases/latest)
[![CI](https://github.com/sourabh-khot65/roamr/actions/workflows/ci.yml/badge.svg)](https://github.com/sourabh-khot65/roamr/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/sourabh-khot65/roamr.svg)](https://pkg.go.dev/github.com/sourabh-khot65/roamr)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Find the best WiFi network for where you are — instantly, without dropping your connection.**

In an office (or home) with several WiFi networks, the *best* one changes as you
move, and "best" is not just signal bars — a network can show full bars and
still be slow (crowded 2.4 GHz, old WiFi standard, congested channel). `roamr`
reads everything your OS already knows about every nearby **saved** network,
scores them for real-world quality, explains *why*, and tells you which to use.

> **Status: v0.1.0 — live on macOS.** Install today:
> `brew install --cask sourabh-khot65/tap/roamr`. The engine, scorer, CLI, and
> demo are done, and the **macOS** provider reads live WiFi data. **Linux** is
> implemented but not yet verified on real hardware (preview); **Windows** has
> no provider yet. No Mac? Try `--demo`.

## Install

**macOS (recommended)** — via Homebrew. The cask strips the quarantine
attribute on install, so the binary runs without the Gatekeeper warning a
browser download would trigger:

```sh
brew install --cask sourabh-khot65/tap/roamr
```

**Any platform** — download a binary from the [latest release](https://github.com/sourabh-khot65/roamr/releases/latest),
or build from source with Go 1.26+:

```sh
go install github.com/sourabh-khot65/roamr/cmd/roamr@latest
```

> **macOS raw-download note:** binaries downloaded from the Releases page (rather
> than via Homebrew) are unsigned, so Gatekeeper quarantines them. Clear it once
> with `xattr -d com.apple.quarantine ./roamr`. Homebrew installs are not
> affected. Developer-ID notarization is planned but out of scope for v0.x.

> **Linux is preview:** the `nmcli` provider is implemented and fixture-tested
> but not yet exercised on real hardware. Windows has no provider yet.

## Quick start

Once installed, try the built-in demo (no WiFi hardware needed):

```sh
roamr --demo --why          # or, from source: go run ./cmd/roamr --demo --why
```

```
✓ You're on Office-5G — the best here.

▸ Office-5G             ▀▀▀▀▀  96%  5GHz   ax    score  95
      - strong signal (-52 dBm)
      - channel is clear
      - 12 ms to gateway, stable
  Office-Guest          ▀▀▀▀▁  74%  5GHz   ac    score  83
      - channel is clear
  Office-Backup         ▀▀▁▁▁  36%  5GHz   ac    score  70
      - weak signal (-82 dBm)
      - channel is clear
  Office-2G             ▀▀▀▀▀ 100%  2.4GHz n     score  65
      - strong signal (-48 dBm)
      - 2.4 GHz — slower, more interference
      - WiFi 4 — older, slower standard
```

Note how **Office-2G has 100% signal but ranks last** — exactly the trap roamr
is built to catch.

## Commands

| Command | Does |
|---|---|
| `roamr` | recommend the best known network here (default) |
| `roamr current` | diagnose the network you're on (incl. latency/jitter) |
| `roamr list` | list known networks and their scores |
| `roamr watch` | sample continuously; suggest a switch only when one is *durably* better |
| `roamr speedtest` | measure real download throughput of the network you're on |
| `roamr connect <ssid>` | switch to a network |

Flags: `--why` (explain scores), `--json` (machine-readable), `--demo` (no hardware),
`--interval` / `--samples` (for `watch`).

`watch` smooths each network's score over time (EMA) and only flags a switch
when a challenger beats your current network by a clear margin for several
consecutive samples — so the recommendation never flaps on signal noise or
2.4/5 GHz band-steering.

## How it works

Passive, never-disconnect scoring across signal, band, channel congestion, WiFi
standard and (for the current network) live latency. See
[docs/architecture.md](docs/architecture.md). Platform support is a single
pluggable seam — see [docs/adding-a-platform.md](docs/adding-a-platform.md).

## Platforms

| OS | Provider | Status |
|---|---|---|
| macOS | signed CoreWLAN helper via `macwifi` ([ADR-0002](docs/adr/0002-macos-scanning-via-macwifi.md)) | **working** (Apple Silicon, macOS 13+) |
| Windows | `netsh wlan` | stub |
| Linux | `nmcli` (NetworkManager) | **implemented** (fixture-tested; pending on-device check) |

macOS needs Location permission to read WiFi details (granted to the embedded
helper on first run); **no paid Apple account is required to build or run
roamr** (see ADR-0002). The `macwifi` dependency requires **Go 1.26+** and
targets **Apple Silicon**; macOS does not report PHY mode, so that scoring
signal is skipped there.

## Development

```sh
go build ./...   # build everything
go test ./...    # run tests (no WiFi hardware needed)
go vet ./...
```

## License

MIT — see [LICENSE](LICENSE).
