# ADR 0004: Keep the MVP pure Go and disable cgo

- Status: Accepted
- Date: 2026-08-06

## Decision

The MVP must compile and test with `CGO_ENABLED=0`. Dependencies requiring cgo
are prohibited unless a later ADR demonstrates that no practical pure-Go
alternative exists.

## Rationale

SkillWire's distribution advantage depends on reproducible cross-platform
binaries without target C toolchains.
