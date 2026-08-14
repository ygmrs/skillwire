# Changelog

All notable changes to SkillWire are documented here.

## [Unreleased]

### Added

- Pure-Go SkillWire CLI and versioned repository-capability contracts.
- Deterministic Python and Node/TypeScript repository discovery.
- uv, Poetry, npm, and pnpm detection.
- GitHub Actions, task-runner, package/build-config, documentation, convention, and override candidate authorities.
- Six semantic capabilities: `deps.install`, `test.all`, `test.focused`, `lint`, `typecheck`, and `build`.
- Component- and environment-aware resolution with typed ambiguity and rejected alternatives.
- Reviewable `.skillwire/` project state with deterministic, normalized capability-lock serialization and live detailed candidate diagnostics.
- `init`, `inspect`, `refresh`, `components`, `resolve`, and `explain` workflows.
- First-class structured project overrides.
- Explicit `LocalBackend` verification with no isolation claim, approval gates, bounded timeout/cancellation (including inherited output-pipe handling), run logs, and stale verification records.
- Defensive installed-skill discovery and three `addyosmani/agent-skills` integration profiles.
- Claude, Cursor, and `AGENTS.md`-style static exports.
- Read-only MCP stdio server with five capability tools and no execution endpoint.
- Non-executing `skillwire check` drift detection plus explicit `--verify` mode.
- Reproducible two-tier public benchmark harness with a canonical 20-repository exact-SHA manifest, 40 reviewed expectations, and a reviewed execution subset.
- Benchmark `--prepare` exact-checkout workflow, strict manifest/result schemas, resolution classifications, ambiguity/override/time-to-first-useful metrics, and raw evidence artifacts.
- Manual GitHub Actions public-benchmark workflow with environment capture and Tier 1/Tier 2 artifact publication.
- Adversarial fixture coverage for monorepos, conflicting CI commands, external tool configs, cross-platform path validation, serialization determinism, and execution safety boundaries.
- Cross-platform CI and release configuration for Linux, macOS, and Windows on amd64/arm64.

### Fixed

- Hardened GitHub Actions classification so unrelated commands such as `echo test` cannot become authoritative test/build/lint capabilities; CI matching is executable/script-aware and component scoping honors root working directories, package filters, and package-manager directory options.
- Treat explicit/inherited Yarn and Bun package-manager evidence as unsupported instead of fabricating npm commands.
- Enforced declared workspace membership, deterministic unique component IDs, and root/nested monorepo CI association.
- Skip parameterized capabilities during bulk `check --verify` and benchmark execution when no concrete inputs are available.
- Bounded local stdout/stderr capture to 1 MiB per stream with truncation and total-byte metadata.
- Made local working-directory containment symlink-aware.
- Changed `export --write` to install/update `CLAUDE.md`, `.cursor/rules/skillwire.mdc`, or `AGENTS.md`, preserving managed user documents and bounding large-monorepo instruction output.
- Normalized the committed capability-lock wire format; a dense 200-component synthetic pnpm workspace remains below 1 MB while legacy array-form locks remain readable.
- Made benchmark Git pinning strict: full SHA syntax is required, `HEAD^{commit}` must resolve to a real commit object, exact SHA mismatch and dirty worktrees are fatal, and unknown manifest fields are rejected.
- Made `.skillwire/skillwire.yaml` reject unknown, misspelled, duplicate, and structurally invalid project-config fields.

### Security

- Commands remain structured executable/argument vectors rather than shell strings.
- Compound shell syntax found in repository text is not converted to executable candidates.
- Persisted working directories use platform-neutral repository-relative validation.
- Verification defaults to local scope; noninteractive CI and dependency-install execution require explicit opt-in flags.
