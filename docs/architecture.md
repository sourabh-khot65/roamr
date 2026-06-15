# roamr architecture

roamr recommends the best WiFi network for **where you are right now**, across
macOS, Windows and Linux, without ever disconnecting you. This document explains
how the code is organised and why.

## Design principles

1. **The core never knows what OS it is on.** All platform-specific code hides
   behind one interface (`provider.NetworkProvider`). Adding an OS adds a folder;
   it does not change the core.
2. **Gather ≠ score ≠ present.** Three independent layers evolve separately.
3. **Providers may be partial.** Each reports `Capabilities`; the scorer skips
   signals a platform cannot supply and redistributes their weight, instead of
   inventing data.
4. **Everything is testable without WiFi.** A `mock` provider drives tests, CI
   (no wireless card) and `roamr --demo`.
5. **Library-first.** The engine is an importable package; the CLI is just one
   consumer. A future GUI/menubar/daemon reuses it unchanged.

## Layers

```
cmd/roamr            entry point (main)
  └─ internal/cli    command dispatch (recommend/current/list/connect)
       └─ internal/render   table | json | --why
            └─ pkg/engine   orchestrate: scan -> enrich -> score -> rank
                 ├─ pkg/score    weighted quality score + reasons (pure fn)
                 ├─ pkg/model    shared types (no deps)
                 └─ pkg/provider PLATFORM SEAM
                      ├─ darwin/  (macwifi signed helper — see ADR-0002)
                      ├─ windows/ (netsh wlan)
                      ├─ linux/   (nmcli; iw fallback)
                      └─ mock/    (fixtures)
```

Data flows one way down (CLI → engine → provider → OS) and results back up. Only
the provider layer and `pkg/provider/internal/sys` touch the operating system.

## The provider seam

```go
type NetworkProvider interface {
    Scan(ctx) ([]Network, error)          // passive; never disconnects
    KnownNetworks(ctx) ([]SavedNetwork, error)
    Current(ctx) (*Network, error)        // live link metrics where supported
    Connect(ctx, ssid) error              // may be ErrUnsupported
    Capabilities() Capabilities
}
```

`Default()` is selected by build tag (`provider_darwin.go`, `_windows.go`,
`_linux.go`, `_other.go`), so each binary contains only its own OS code.

## The score

`score.Score(Network, Capabilities) Score` is a pure function — a normalised,
weighted blend of signal (0.30), band (0.20), channel congestion (0.20),
PHY/standard (0.15) and live latency/jitter (0.15, current network only). Every
contributing signal can emit a human "reason", which is what powers `--why` and
distinguishes roamr from signal-only tools. Weights live in one place and are
easy to tune; see `pkg/score/score_test.go` for the behavioural guarantees.

## Prior art we drew on

- `schollz/wifiscan` — clean scan/parse split; but `airport`-based, broken on
  modern macOS, RSSI-only.
- `jaisonerick/macwifi` — modern macOS scanning via an embedded signed helper
  (ADR-0002).
- `emoacht/Wifinian` — Windows auto-switch UX reference.
- `theojulienne/go-wireless` — Linux `iw`/wpa_supplicant fallback.

## Roadmap (post-v1)

Background watcher with notify-to-switch, guardrailed auto-switch, learned
speed history keyed by WiFi fingerprint (indoor "location"), profiles
(Calls vs Downloads), code signing for friction-free installs.
