# ADR-0003: Standard library for the v1 CLI (Cobra deferred)

- Status: Accepted
- Date: 2026-06-16

## Context

roamr is a multi-command CLI (recommend / current / list / connect). Cobra is
the conventional choice for extensible Go CLIs (used by `gh`, `kubectl`) and
brings subcommands, help and completion. The standard library `flag` package
has zero dependencies and keeps the scaffold building offline.

## Decision

Use the **standard library only** for the v1 scaffold. Command dispatch lives in
`internal/cli` behind a single `Run([]string) int` entry point, so adopting
Cobra later is a localized change that does not touch the engine or providers.

## Consequences

- Zero third-party dependencies in v1; the repo builds with no network access.
- We hand-roll subcommand dispatch and help text (minor cost).
- Revisit and likely adopt Cobra when we add shell completion or many more
  commands; that would supersede this ADR.
