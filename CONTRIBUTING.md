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
- `pkg/score` — the quality score (pure function; tune weights here).
- `pkg/engine` — orchestration.
- `internal/cli`, `internal/render` — CLI and output.

## Common tasks

- **Implement or improve an OS provider** → read
  [docs/adding-a-platform.md](docs/adding-a-platform.md). Parse against fixtures
  in `testdata/`; keep `Scan` passive (never disconnect the user).
- **Tune or extend scoring** → edit `pkg/score`, add a `Reason`, add a test.

## Decisions

Load-bearing decisions are recorded as ADRs in `docs/adr/`. If you change one,
add a new ADR that supersedes it rather than editing history.

## Pull requests

- Keep changes focused; one concern per PR.
- `go test ./...` and `go vet ./...` must pass.
- New behaviour needs a test (the `mock` provider makes this easy).
