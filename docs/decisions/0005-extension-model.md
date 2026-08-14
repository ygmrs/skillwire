# ADR 0005: Use declarative and subprocess adapters

- Status: Accepted
- Date: 2026-08-06

## Decision

Do not use Go's native plugin package. Support future extensions through:

1. declarative adapter manifests; and
2. versioned JSON communication with external subprocess adapters.

External adapters may enhance resolution quality but may not be required for a
capability advertised as core support.
