# Contributing to roamr

Thanks for helping! roamr is designed so most contributions are *additive* and
isolated.

## Getting started

```sh
go build ./...
go test ./...
go vet ./...
go run ./cmd/roamr --demo --why
```

No WiFi hardware is needed for development — the `mock` provider and `testdata/`
fixtures cover it.

## Where things live

- `pkg/model` — shared types (no dependencies).
- `pkg/provider` — the platform seam. **Most OS work happens here.**
- `pkg/provider/internal/sys` — the `Runner` seam every OS command goes through
  (`exec` in production, a fake in tests). This is why providers are testable
  with no radio: inject a scripted `Runner` and assert on the parsed result.
- `pkg/score` — the quality score (pure function; tune weights here).
- `pkg/engine` — orchestration, plus the `Sampler` (EMA smoothing + durable-switch
  detection for `watch`).
- `internal/cli`, `internal/render` — CLI and output.

## Common tasks

- **Implement or improve an OS provider** → read
  [docs/adding-a-platform.md](docs/adding-a-platform.md). Parse against fixtures
  in `testdata/`; keep `Scan` passive (never disconnect the user).
- **Tune or extend scoring** → edit `pkg/score`, add a `Reason`, add a test.

## Decisions

Load-bearing decisions are recorded as ADRs in `docs/adr/`. If you change one,
add a new ADR that supersedes it rather than editing history.

## Releasing

Releases are cut by GoReleaser from a version tag — no manual binary building:

```sh
git tag -a v0.2.0 -m "roamr v0.2.0"
git push origin v0.2.0
```

The `Release` workflow (`.github/workflows/release.yml`) cross-compiles all six
targets, drafts a GitHub Release with archives + checksums, and pushes an updated
Homebrew cask to the `homebrew-tap` repo. The version is stamped into the binary
via `-ldflags "-X main.version=..."` and surfaced by `roamr --version`. Review
and publish the draft, then verify with
`brew install --cask sourabh-khot65/tap/roamr`. Pushing the cask requires the
`HOMEBREW_TAP_TOKEN` secret (a PAT with `contents:write` on the tap repo).

## Pull requests

- Keep changes focused; one concern per PR.
- `go test ./...` and `go vet ./...` must pass.
- New behaviour needs a test (the `mock` provider makes this easy).
