# ADR 0003: Model uncertainty as a domain outcome

- Status: Accepted
- Date: 2026-08-06

## Decision

Resolution may be `resolved`, `ambiguous`, or `unsupported`. Ambiguous and
unsupported results are not returned as operational errors.

## Rationale

SkillWire's product promise depends on refusing to turn insufficient evidence
into a confident command. Operational errors remain reserved for failures such
as unreadable files, invalid configuration, or internal invariant violations.
