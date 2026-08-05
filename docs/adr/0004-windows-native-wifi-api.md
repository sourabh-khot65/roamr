# ADR-0004: Windows WiFi scanning via the native WLAN API, not netsh

- Status: Accepted
- Date: 2026-08-04

## Context

The Windows provider must feed roamr's scorer real per-network data: BSSID,
RSSI, band, channel, PHY mode and security, refreshed as the user moves. Two
ways to read this on Windows:

- **A. `netsh wlan` CLI.** Shell out to `netsh wlan show networks mode=bssid`,
  `show profiles`, `show interfaces` and parse the text. Zero dependencies and
  trivial to prototype. Two problems, one of them disqualifying for roamr:
  - **Stale scans.** `netsh wlan show networks` returns *cached* BSSID/signal
    data — values do not change for ~60 s even as you physically move. netsh
    exposes no way to force a fresh scan (the only workaround, disable/enable the
    adapter, needs admin, takes seconds, and drops the connection). roamr's whole
    premise is "the best network changes as you move," and `watch` samples every
    few seconds; stale data makes the smoothed ranking average frozen numbers.
  - **Locale-fragility.** netsh field labels (`Signal`, `Radio type`, `Band`)
    and `ping`'s `time=` token are localised, so parsing assumes an English
    install.
- **B. Native WLAN API (`wlanapi.dll`).** Microsoft's first-party interface.
  `WlanScan` **forces a fresh scan** (driver flushes and rescans, ≤4 s per the
  Windows logo requirement). `WlanGetNetworkBssList` returns **structs** —
  `lRssi` (real dBm), `ulChCenterFrequency` (kHz → band + channel), PHY-type
  enum — so there is no text to parse and nothing to localise. Reached from Go
  via the standard-library `syscall` package: **no cgo, no new dependency.**

## Decision

Implement the Windows provider on the **native WLAN API (Path B)**:

- `Scan` → `WlanScan` (fresh scan) then `WlanGetNetworkBssList`.
- `KnownNetworks` → `WlanGetProfileList`.
- `Current` → `WlanQueryInterface(current_connection)` for the live link, plus a
  gateway ping for latency/jitter (the WLAN API has no latency signal).

The syscall bindings are hand-rolled against the documented C layouts rather
than taking a third-party wrapper: the one Go wrapper found (`rozmansi/wlanapi`,
MIT) is archived, and we only need a handful of calls.

netsh is **rejected**, not kept as a fallback: its stale-scan behaviour defeats
`watch`, which is the feature the Windows provider most needs to get right.

## Consequences

- Fresh, structured, locale-independent scan data — the richest of the three
  providers (real per-BSS dBm rather than a quality percentage).
- The syscall layer is **Windows-only** (`//go:build windows`) and calls into
  `unsafe`; a non-Windows stub returning `ErrUnsupported` keeps the package
  building on the Linux/macOS CI matrix.
- **Verification gap.** This was authored without a Windows machine. The pure
  decoders (signal→dBm, PHY-enum→label, frequency→band/channel, BSS→model) are
  fully unit-tested and run on CI everywhere; the binary cross-compiles for
  `windows/amd64` and `windows/arm64`; but the syscall marshalling (struct
  offsets, `WlanScan` timing) is **unverified on real hardware**. The provider
  ships as **preview**, the same status as Linux, until confirmed on-device.
- Adds up to ~4 s latency to a `Scan`: after `WlanScan` the provider waits a
  fixed `scanWait` (the driver's 4 s completion guarantee) before reading the
  BSS list. Registering for the `wlan_notification_acm_scan_complete`
  notification to return as soon as the scan finishes is deferred as future
  work; the fixed wait is simpler and stays within the guarantee.
