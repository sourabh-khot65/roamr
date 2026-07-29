# Security

## Reporting a vulnerability

Please report security issues privately via GitHub's **[private vulnerability
reporting](https://github.com/sourabh-khot65/roamr/security/advisories/new)**
(the "Report a vulnerability" button under the repository's Security tab) rather
than opening a public issue. You'll get an acknowledgement and a fix or
mitigation plan before any public disclosure.

## Supply-chain posture

roamr is deliberately dependency-lean: **one** direct dependency and **zero**
transitive ones. Fewer moving parts means a smaller attack surface.

| | |
|---|---|
| Direct dependencies | 1 (`github.com/jaisonerick/macwifi`) |
| Transitive dependencies | 0 |
| Module integrity | pinned in `go.sum`; verified by the Go checksum database |

### The one dependency: `macwifi`

`macwifi` is how roamr reads live WiFi data on macOS 14.4+ (which removed the
`airport` tool). It is unusual in that it **embeds a prebuilt helper binary**
that is extracted and executed on the user's machine, so it warrants scrutiny.
It was audited at `v1.0.0` (2026-07); the findings:

- **Signed:** the embedded helper carries a valid Developer-ID Application
  signature (`Jaison dos Reis`, Team `3WP9U888B7`) chaining to the Apple Root CA.
- **Notarized:** `spctl` reports `accepted, source=Notarized Developer ID` —
  Apple has scanned the helper and stapled approval.
- **No external network:** the Go code opens only a **loopback** socket
  (`127.0.0.1`) to talk to the helper it launches; it makes no outbound
  connections and performs no uploads.
- **Pinned:** `go.sum` fixes the module hash, so a tampered re-publish of the
  same version fails the build.

**Residual risk** is sustainability, not malice: a single maintainer and low
adoption mean a future macOS change could go unpatched. This is mitigated by
(a) the `NetworkProvider` seam, which isolates `macwifi` to `pkg/provider/darwin`
so it can be swapped without touching the rest of roamr, and (b) the Path B
fallback documented in
[ADR-0002](docs/adr/0002-macos-scanning-via-macwifi.md).

### Verifying `macwifi` on a version bump

Any bump to a new `macwifi` version accepts a **new embedded binary** — treat it
as a security event and re-verify before merging:

```sh
MW="$(go env GOMODCACHE)/github.com/jaisonerick/macwifi@<version>"
codesign -dv --verbose=2 "$MW/embedded/WifiScanner.app"   # expect Developer ID + Apple Root CA
spctl -a -vv -t exec "$MW/embedded/WifiScanner.app"       # expect: accepted, Notarized Developer ID
```

## Distribution integrity

Released binaries are unsigned (no paid Apple Developer account); the Homebrew
cask strips the quarantine attribute so they run without a Gatekeeper prompt.
Every release ships a `checksums.txt`; verify a manual download against it.
Developer-ID notarization of roamr's own binary is planned but out of scope for
v0.x.
