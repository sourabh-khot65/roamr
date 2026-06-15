# ADR-0001: Record architecture decisions

- Status: Accepted
- Date: 2026-06-16

## Context

roamr is intended to be an extensible, open-source, cross-platform project that
contributors and future maintainers will work on. Decisions about platform
support, dependencies and structure have non-obvious trade-offs (cost,
maintenance, OS constraints) that are easy to forget or re-litigate.

## Decision

We keep lightweight Architecture Decision Records (ADRs) in `docs/adr/`, one
file per significant decision, using a short MADR-style format (Context /
Decision / Consequences). Numbering is sequential. ADRs are immutable once
Accepted; to change a decision we add a new ADR that supersedes the old one.

## Consequences

- New contributors can read *why* the codebase is the way it is.
- Reversing a decision is explicit and traceable.
- Small ongoing cost: write an ADR when a decision is load-bearing.
