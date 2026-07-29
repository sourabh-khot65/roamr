# ADR-0002: macOS WiFi scanning via the macwifi signed helper

- Status: Accepted
- Date: 2026-06-16

## Context

roamr's quality score needs real per-network data: BSSID, band, channel,
PHY mode and security. On macOS 14.4+ this is hard:

- Apple **removed** the `airport` CLI that older tools (e.g. schollz/wifiscan)
  relied on.
- `wdutil info` **redacts BSSIDs**, even with `sudo`.
- CoreWLAN returns real BSSIDs **only** to an application that is
  Developer-ID-signed, notarized, and granted **Location Services** permission.

This signing requirement is an Apple platform rule, independent of language.
Windows (`netsh`) and Linux (`nmcli`) have no equivalent gate.

Two ways to satisfy it:

- **A.** Depend on [`github.com/jaisonerick/macwifi`](https://github.com/jaisonerick/macwifi),
  which embeds its **own** signed + notarized Swift/CoreWLAN helper (MIT).
  We get modern-macOS scan data with **no Apple Developer account of our own**.
- **B.** Write and ship our own Swift helper. Requires the **Apple Developer
  Program ($99/year)** for a Developer ID certificate and notarization in CI.

## Decision

For v1, take **Path A**: depend on `macwifi` for the macOS provider. Treat
Path B as a documented escape hatch if the dependency becomes unmaintained, its
helper signature is revoked, or we need data it does not expose.

Note: signing **roamr itself** (to remove the one-time "unidentified developer"
Gatekeeper warning on the *whole app*) is a separate, **optional** concern that
also costs $99/year. It is polish for non-technical users, not required for the
tool to function, and is explicitly **out of scope for v1** — we document the
"right-click → Open" workaround instead.

## Consequences

- **$0** to build, run and distribute a *functioning* v1 on all three platforms.
- macOS scan correctness depends on an external library's signed helper and its
  maintenance — accepted risk, mitigated by the Path B escape hatch.
- The `darwin` provider currently ships as a compiling stub returning
  `ErrUnsupported`; wiring in `macwifi` is a tracked follow-up task.
- Verify `macwifi`'s license (MIT) and helper notarization status before adding
  it to `go.mod`.

## Update (2026-07, post-v0.1.0)

The two follow-ups above are done: the `darwin` provider is fully implemented on
`macwifi` (no longer a stub) and shipped in v0.1.0, and `macwifi` (MIT) is in
`go.mod`. The decision stands as Accepted; the stub note above is retained as
historical context.
