# Testing

## Required local validation

```bash
make check
make test-race
make build
make cross-build
```

`make check` runs formatting validation, `go vet`, and the full test suite with `CGO_ENABLED=0`.

## Coverage strategy

SkillWire tests contracts and behavior rather than only happy-path parsing:

- domain invariants and strict JSON decoding;
- canonical lock ordering;
- platform-neutral repository-relative path rejection;
- structured-command parsing and shell-metacharacter rejection;
- Python and Node/TypeScript fixture analysis;
- pnpm monorepo component scoping;
- active-CI precedence and rejected alternatives;
- typed ambiguity for equally authoritative CI commands;
- external pytest/Ruff/pyright/Vitest/ESLint/TypeScript config detection;
- state initialization and stale-verification propagation;
- explicit override precedence;
- local backend repository-root boundary and non-isolation metadata;
- defensive GitHub CLI skill JSON parsing;
- skill-profile fingerprint drift;
- deterministic static exports;
- read-only MCP tool inventory;
- non-executing static drift checking;
- strict benchmark manifest decoding and exact 40-character pins;
- real Git commit-object verification, exact-SHA matching, and clean-worktree enforcement;
- exact-SHA benchmark checkout preparation with overwrite refusal;
- reviewed benchmark classifications plus ambiguity/override/time-to-first-useful metrics;
- resolution-only Tier 1 guarantees and parameterized-capability execution skipping;
- CLI lifecycle and safety gates.

Fixtures live in `testdata/repositories/` and contract fixtures in `testdata/contracts/`. Named repository fixtures are active regression-test inputs rather than directory placeholders: `python-poetry-basic`, `node-npm-basic`, `mixed-monorepo`, and `explicit-override` are read directly by discovery/CLI regression tests covering Poetry, npm, mixed Python+Node component scoping, and override precedence/restoration.

## Public benchmark

The test suite does not substitute for empirical public evidence. The repository ships a canonical 20-repository exact-SHA manifest, reviewed expectations, a smaller execution subset, and `.github/workflows/benchmark.yml`. Public accuracy/execution claims must come from the raw artifacts produced by a completed workflow run against those exact external commits. See `benchmark/README.md`.
