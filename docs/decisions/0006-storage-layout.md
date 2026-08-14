# ADR 0006: Commit capability locks, ignore execution data

- Status: Accepted
- Date: 2026-08-06

## Decision

Commit `skillwire.yaml`, `overrides.yaml`, `capabilities.lock.json`, and
`profiles.lock.json`. Ignore `.skillwire/runs/` and `.skillwire/cache/`.

## Rationale

Capability changes must be visible in pull requests and available to static CI
checks. Raw output and caches are local, volatile, and potentially sensitive.
