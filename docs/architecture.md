# Architecture

## Product boundary

SkillWire converts repository evidence into typed, component- and environment-aware engineering capabilities. The CLI, static renderers, MCP server, drift checker, and verification subsystem all consume the same domain model.

It is not a skill package manager, generic coding agent, multi-agent orchestrator, deployment engine, or skill compiler.

## Core flow

```text
Repository evidence
        ↓
Deterministic analyzers
        ↓
Repository model
        ↓
Capability candidates
        ↓
Resolution engine
  ├── component scope
  ├── environment scope
  ├── authority precedence
  └── project overrides
        ↓
RepositoryCapability contracts
        ├── CLI
        ├── static renderers
        ├── read-only MCP
        └── drift checker

Explicit verification only
        ↓
ExecutionBackend
        ↓
LocalBackend (controlled, NOT isolated)
```

## Repository evidence

The repository scanner fingerprints only files that can influence capability resolution: manifests, locks, tool configuration, task runners, GitHub Actions, and supported agent instruction files. Ordinary source edits therefore do not automatically create capability drift.

Analyzers are deterministic and standard-library-only in v0.1.

## Domain separation

SkillWire keeps these concepts independent:

1. **Resolution** — `resolved`, `ambiguous`, or `unsupported`.
2. **Authority** — why one repository source outranks another.
3. **Verification** — `unverified`, `verified`, `failed`, or `stale`.

An explicit override can be authoritative and still unverified. A previously verified command becomes stale if its resolution or provenance evidence changes.

## Candidate safety

Commands are executable/argument vectors. Text requiring shell interpretation is not turned into an executable candidate. This is a representational safety boundary, not a sandbox.

## Persistence

Generated capability state is committed in `.skillwire/capabilities.lock.json`. The wire format is normalized and component-grouped to avoid repeated unsupported tuples, paths, evidence, and resolved-candidate diagnostics while reconstructing the same rich in-memory capability model on load. Human overrides live separately in `.skillwire/overrides.yaml`.

`inspect` is read-only. `refresh` updates the committed resolution artifact without executing repository commands. `check` independently reconstructs current state and compares it with the lock.

## Verification

`execution.Backend` keeps repository resolution independent of process execution. The MVP `LocalBackend` directly invokes vectors with `os/exec`, enforces a repository-root working-directory boundary, uses a filtered inherited environment, resolves working-directory symlinks before the final repository containment check, and supports timeout/cancellation with bounded stdout/stderr capture plus truncation metadata.

It provides no filesystem, process, or network isolation.

## Agent Skills integration

Profiles bind three existing upstream skills to SkillWire capability requirements. Skill discovery uses explicit paths first, then best-effort `gh skill list` metadata, then known host directories. GitHub CLI preview JSON parsing is intentionally tolerant; unsupported shapes degrade to fallback discovery.

## MCP

MCP is a read-only transport over the capability engine. The server offers five tools and no execution endpoint. Static exports remain the reliability floor when MCP is unavailable or unused: `--write` installs at consumer-native repository paths, and large repositories receive bounded summaries with explicit CLI fallback instructions. SkillWire-managed blocks in `AGENTS.md`/`CLAUDE.md` are excluded from repository-evidence hashing and documentation-command discovery, while surrounding user-authored content remains evidence; export drift is tracked independently.

## Drift

`check` compares current deterministic resolution with persisted state, validates profile fingerprints, and validates generated exports. Its default path never enters `ExecutionBackend`. `check --verify` is an explicit second phase and runs only when static drift is clean.

## Benchmark

The benchmark harness consumes a strict manifest of exact-SHA public repositories and reviewed expectations. Tier 1 resolution-only benchmarking is the default and executes no repository command. `--prepare` creates managed exact-SHA checkouts, refuses existing targets, verifies `HEAD^{commit}` resolves to the required commit object, requires exact SHA equality, and rejects dirty worktrees before scoring.

Reviewed tuples are classified independently (`correct`, `wrong_status`, `wrong_command`, `tuple_missing`). Headline resolution metrics are resolution accuracy, reviewed ambiguity rate, override requirement rate, and time to first useful capability (mean/p50/p95); raw capability ambiguity remains a separate diagnostic. Tier 2 execution is explicit and uses the same approval/non-isolation boundaries as verification, including installation/CI gates and `input_required` skipping for parameterized capabilities. Raw manifests/results have versioned JSON schemas, and the canonical GitHub Actions workflow records environment metadata and uploads unedited evidence artifacts.
