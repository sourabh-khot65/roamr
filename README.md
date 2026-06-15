# roamr

**Find the best WiFi network for where you are — instantly, without dropping your connection.**

In an office (or home) with several WiFi networks, the *best* one changes as you
move, and "best" is not just signal bars — a network can show full bars and
still be slow (crowded 2.4 GHz, old WiFi standard, congested channel). `roamr`
reads everything your OS already knows about every nearby **saved** network,
scores them for real-world quality, explains *why*, and tells you which to use.

> Status: **early scaffold.** The engine, scorer, CLI and demo work today.
> Real per-OS WiFi providers are stubs being filled in — try `--demo` now.

## Quick start

```sh
go run ./cmd/roamr --demo --why
```

```
✓ You're on Office-5G — already the best here.

* Office-5G      ▀▀▀▀▀  96%  5GHz   ax         score 95
      - strong signal (-52 dBm)
      - channel is clear
      - 12 ms to gateway, stable
  Office-2G      ▀▀▀▀▀ 100%  2.4GHz n          score 65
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
| `roamr connect <ssid>` | switch to a network |

Flags: `--why` (explain scores), `--json` (machine-readable), `--demo` (no hardware).

## How it works

Passive, never-disconnect scoring across signal, band, channel congestion, WiFi
standard and (for the current network) live latency. See
[docs/architecture.md](docs/architecture.md). Platform support is a single
pluggable seam — see [docs/adding-a-platform.md](docs/adding-a-platform.md).

## Platforms

| OS | Provider | Status |
|---|---|---|
| macOS | signed CoreWLAN helper via `macwifi` ([ADR-0002](docs/adr/0002-macos-scanning-via-macwifi.md)) | stub |
| Windows | `netsh wlan` | stub |
| Linux | `nmcli` (NetworkManager) | stub |

macOS needs Location permission to read WiFi details; **no paid Apple account is
required to build or run roamr** (see ADR-0002).

## Development

```sh
go build ./...   # build everything
go test ./...    # run tests (no WiFi hardware needed)
go vet ./...
```

## License

MIT — see [LICENSE](LICENSE).
