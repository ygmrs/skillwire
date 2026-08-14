# SkillWire public benchmark

The benchmark is launch evidence for SkillWire's repository-resolution behavior. It complements, rather than replaces, fixture/unit tests.

## Canonical benchmark inputs

`public-repositories.json` is the v0.1 Tier 1 manifest. It contains **20 public repositories**, exact 40-character commit SHAs, and human-reviewed capability expectations. `public-repositories.review.md` records the review basis. `public-execution-subset.json` is the smaller Tier 2 execution subset.

`public-repositories.template.json` remains only as a starting point for custom benchmark campaigns.

A publishable checkout must satisfy all of these invariants before SkillWire scores it:

1. the manifest is strict JSON and rejects unknown fields;
2. every target has an exact 40-character hexadecimal commit SHA;
3. Git must resolve `HEAD^{commit}` to an actual commit object;
4. the resolved SHA must exactly match the manifest;
5. the worktree must be clean, including untracked files.

`--prepare` creates managed checkouts at the exact pins and refuses to overwrite existing target directories.

## Tier 1: resolution only

Tier 1 never executes repository-defined commands:

```bash
skillwire benchmark \
  --manifest benchmark/public-repositories.json \
  --repos-dir /tmp/skillwire-public-20 \
  --prepare \
  --output benchmark/results/public-20-resolution.json
```

The raw result reports the required launch metrics separately:

- **resolution accuracy** — reviewed expectations classified `correct` / all reviewed expectations;
- **ambiguity rate** — reviewed expectations whose actual status is `ambiguous` / all reviewed expectations;
- **override requirement rate** — reviewed capabilities expected to resolve automatically but classified incorrectly / reviewed capabilities expected to resolve;
- **time to first useful capability** — discovery+resolution latency until SkillWire can return at least one resolved local capability, summarized as mean/p50/p95;
- **capability ambiguity rate** — an additional diagnostic over every discovered capability tuple.

Reviewed resolution classifications are:

```text
correct
wrong_status
wrong_command
tuple_missing
```

Repository-level errors are preserved in raw results rather than removed from the denominator or silently skipped.

## Tier 2: explicit execution

Tier 2 uses a smaller reviewed subset and the same non-isolated `LocalBackend` safety gates as normal verification:

```bash
skillwire benchmark \
  --manifest benchmark/public-execution-subset.json \
  --repos-dir /tmp/skillwire-public-execution \
  --prepare \
  --execute \
  --yes \
  --allow-install \
  --output benchmark/results/public-execution-subset.json
```

Execution classifications are:

```text
verified_success
resolution_wrong
environment_missing
baseline_project_failure
dependency_installation_required
ambiguous
unsupported
execution_prohibited
input_required
```

`input_required` is an explicit non-execution classification for parameterized capabilities such as `test.focused`; bulk benchmarking never substitutes placeholders for required inputs. CI-scoped commands are excluded unless `--allow-ci-context` is explicitly supplied. Dependency installation requires `--allow-install`.

Execution success is reported only among eligible attempted resolutions (`verified_success`, `environment_missing`, `baseline_project_failure`) and is never merged with resolution accuracy.

## Reproducible GitHub run

`.github/workflows/benchmark.yml` is the canonical public-run workflow. It can be dispatched manually and:

- builds the current SkillWire revision;
- prepares exact pinned clean checkouts;
- runs Tier 1 over all 20 repositories;
- runs Tier 2 over the reviewed execution subset;
- records runner/tool versions;
- uploads the exact manifests, human-readable summaries, environment record, and raw result JSON as workflow artifacts.

The versioned schemas are `schemas/benchmark-manifest.schema.json` and `schemas/benchmark-result.schema.json`.

## Evidence policy

Do not invent, pre-compute from fixtures, or hand-edit empirical result JSON. A release may ship the exact-SHA manifests, reviewed expectations, schemas, and reproducible workflow. Public accuracy/execution claims must come from artifacts produced by a completed benchmark run against those exact external commits. See `benchmark/results/README.md`.
